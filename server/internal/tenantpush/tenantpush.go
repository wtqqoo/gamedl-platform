// Package tenantpush 把订单事件推送到商家自己的群机器人（企业微信、钉钉、飞书）。
//
// 业务模块在自己的事务里调用 Enqueue，消息和业务状态一起提交；Run 在后台每隔几秒发送一批，
// 失败按 30 秒、2 分钟、10 分钟、30 分钟、2 小时重试，之后放弃。商家没设置机器人时 Enqueue 什么也不做。
package tenantpush

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"gameplatform/internal/groupbot"
	"gameplatform/internal/market"
)

// Keyword 是钉钉、飞书机器人安全设置里要加的自定义关键词，每条消息都带着它。
const Keyword = "提醒"

const prefix = "【订单" + Keyword + "】"

type Config struct {
	DB     *sql.DB
	Market *market.Module
	Now    func() time.Time
	Client *http.Client
	// CheckURL 校验商家填的地址，默认 ValidateURL（只允许三家的机器人地址）。测试里换成放行本地地址。
	CheckURL func(string) error
}

type Module struct{ cfg Config }

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil || cfg.Market == nil {
		return nil, errors.New("tenantpush: DB and Market are required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.CheckURL == nil {
		cfg.CheckURL = ValidateURL
	}
	return &Module{cfg: cfg}, nil
}

func (m *Module) now() time.Time { return m.cfg.Now().UTC() }

// ---------- 地址 ----------

var ErrBadURL = errors.New("只支持企业微信、钉钉、飞书的群机器人地址，以 https:// 开头")

// 每家机器人的域名和路径。只认这几个地址，商家填的地址不会被拿去请求别的服务器。
var platforms = []struct{ name, host, path, query string }{
	{"wecom", "qyapi.weixin.qq.com", "/cgi-bin/webhook/send", "key"},
	{"dingtalk", "oapi.dingtalk.com", "/robot/send", "access_token"},
	{"feishu", "open.feishu.cn", "/open-apis/bot/v2/hook/", ""},
	{"feishu", "open.larksuite.com", "/open-apis/bot/v2/hook/", ""},
}

// Platform 返回地址属于哪家：wecom、dingtalk、feishu，认不出来时是空字符串。
func Platform(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	for _, p := range platforms {
		if u.Host != p.host {
			continue
		}
		if p.query != "" && u.Path == p.path && u.Query().Get(p.query) != "" {
			return p.name
		}
		if p.query == "" && strings.HasPrefix(u.Path, p.path) && len(u.Path) > len(p.path) {
			return p.name
		}
	}
	return ""
}

func ValidateURL(raw string) error {
	if len(raw) > 512 || Platform(raw) == "" {
		return ErrBadURL
	}
	return nil
}

// mask 只露出平台域名和密钥最后 4 位，列表里不显示完整地址。
func mask(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	tail := raw
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return "https://" + u.Host + "/…" + tail
}

// ---------- 写入 ----------

// Enqueue 在业务事务里写一条待推送消息；商家没设置机器人时什么也不做。
func (m *Module) Enqueue(ctx context.Context, tx *sql.Tx, tenantID uint64, kind, text string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM tenant_webhooks WHERE tenant_id = ?`, tenantID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := m.now()
	_, err = tx.ExecContext(ctx, `INSERT INTO tenant_pushes (tenant_id, kind, text, next_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		tenantID, kind, clip(prefix+text, 2000), now, now)
	return err
}

// ---------- 发送 ----------

// 第 n 次失败后隔多久再试；用完就放弃。
var backoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, 2 * time.Hour}

const (
	batch = 20
	// lease 是取出一批后先把 next_at 推后的时间，发送中途进程退出时这些消息会在这之后重发。
	lease = 2 * time.Minute
	keep  = 30 * 24 * time.Hour
)

type job struct {
	id, tenant uint64
	text, url  string
	attempts   int
}

// Dispatch 发送一批到期的消息，返回发送成功的条数。多个实例同时跑也不会重复取到同一条。
func (m *Module) Dispatch(ctx context.Context) (int, error) {
	jobs, err := m.claim(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, j := range jobs {
		var sendErr error
		if j.url == "" {
			sendErr = errors.New("商家已关闭群推送")
		} else {
			sendErr = m.send(ctx, j.url, j.text)
		}
		now := m.now()
		switch {
		case sendErr == nil:
			sent++
			_, err = m.cfg.DB.ExecContext(ctx, `UPDATE tenant_pushes SET status = 'sent', attempts = attempts + 1, last_error = '', sent_at = ? WHERE id = ?`, now, j.id)
		case j.url == "" || j.attempts >= len(backoff):
			_, err = m.cfg.DB.ExecContext(ctx, `UPDATE tenant_pushes SET status = 'failed', attempts = attempts + 1, last_error = ? WHERE id = ?`, clip(sendErr.Error(), 500), j.id)
		default:
			_, err = m.cfg.DB.ExecContext(ctx, `UPDATE tenant_pushes SET attempts = attempts + 1, last_error = ?, next_at = ? WHERE id = ?`,
				clip(sendErr.Error(), 500), now.Add(backoff[j.attempts]), j.id)
		}
		if err != nil {
			return sent, err
		}
		if sendErr != nil && j.url != "" {
			slog.Warn("tenantpush: send", "tenant", j.tenant, "push", j.id, "attempt", j.attempts+1, "err", sendErr)
		}
	}
	return sent, nil
}

func (m *Module) claim(ctx context.Context) ([]job, error) {
	tx, err := m.cfg.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := m.now()
	rows, err := tx.QueryContext(ctx, `SELECT p.id, p.tenant_id, p.text, p.attempts, IFNULL(w.url, '')
 FROM tenant_pushes p LEFT JOIN tenant_webhooks w ON w.tenant_id = p.tenant_id
 WHERE p.status = 'pending' AND p.next_at <= ? ORDER BY p.id LIMIT ? FOR UPDATE OF p SKIP LOCKED`, now, batch)
	if err != nil {
		return nil, err
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.tenant, &j.text, &j.attempts, &j.url); err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, j := range jobs {
		if _, err := tx.ExecContext(ctx, `UPDATE tenant_pushes SET next_at = ? WHERE id = ?`, now.Add(lease), j.id); err != nil {
			return nil, err
		}
	}
	return jobs, tx.Commit()
}

func (m *Module) send(ctx context.Context, raw, text string) error {
	w := &groupbot.Webhook{URL: raw, Feishu: Platform(raw) == "feishu", Client: m.cfg.Client}
	err := w.Notify(ctx, text)
	// 网络错误里带着完整地址（含密钥），去掉
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("连不上机器人地址：%w", ue.Err)
	}
	return err
}

// Cleanup 删掉 30 天前的记录。
func (m *Module) Cleanup(ctx context.Context) error {
	_, err := m.cfg.DB.ExecContext(ctx, `DELETE FROM tenant_pushes WHERE created_at < ? LIMIT 5000`, m.now().Add(-keep))
	return err
}

// Run 每隔 every 发送一次到期消息，每小时清理一次旧记录，直到 ctx 结束。
func (m *Module) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	var cleaned time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for {
				n, err := m.Dispatch(ctx)
				if err != nil {
					slog.Error("tenantpush: dispatch", "err", err)
				}
				if err != nil || n < batch {
					break
				}
			}
			if time.Since(cleaned) > time.Hour {
				cleaned = time.Now()
				if err := m.Cleanup(ctx); err != nil {
					slog.Error("tenantpush: cleanup", "err", err)
				}
			}
		}
	}
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

//go:embed migrations/*.sql
var migrations embed.FS

const MigrationsTable = "tenantpush_schema_migrations"

// Migrate 创建或升级推送表。要在 identity 的迁移之后调用。
func Migrate(db *sql.DB) error {
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	// 用一个单独的连接迁移，做完关掉；WithInstance 会一直占着一个连接不还
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	drv, err := migratemysql.WithConnection(context.Background(), conn, &migratemysql.Config{MigrationsTable: MigrationsTable})
	if err != nil {
		conn.Close()
		return err
	}
	mg, err := migrate.NewWithInstance("iofs", src, "mysql", drv)
	if err != nil {
		drv.Close()
		return err
	}
	defer mg.Close()
	if err := mg.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("tenantpush: migrate: %w", err)
	}
	return nil
}
