// Package audit 记后台操作日志：动钱（退款、提现、裁定）、改权限（成员、打手）、改商家设置（抽佣、暂停、商品价格、群推送）和导出数据。
//
// 用法：在 API 分组上 Use(Middleware())，放在各模块挂路由之前。中间件按 Specs 认接口，
// 请求成功（2xx）后记一条：谁、以什么身份、对哪个商家、做了什么、留下哪些请求字段。
// 业务模块不用改；新增要记的接口在 specs.go 里加一行，测试会检查路径确实存在。
package audit

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"common/identity"

	"gameplatform/internal/market"
)

type Config struct {
	DB       *sql.DB
	Identity *identity.Module
	Market   *market.Module
	// Prefix 是 API 分组的前缀，例如 /api/v1。
	Prefix string
	Now    func() time.Time
}

type Module struct {
	cfg   Config
	specs map[string]*Spec
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil || cfg.Identity == nil || cfg.Market == nil {
		return nil, errors.New("audit: DB, Identity and Market are required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	m := &Module{cfg: cfg, specs: map[string]*Spec{}}
	for i := range Specs {
		s := &Specs[i]
		m.specs[s.Method+" "+cfg.Prefix+s.Path] = s
	}
	return m, nil
}

// Covered 返回要记日志的全部接口（方法 + 完整路径），测试用来核对路由。
func (m *Module) Covered() []string {
	out := make([]string, 0, len(m.specs))
	for k := range m.specs {
		out = append(out, k)
	}
	return out
}

// ---------- 记录 ----------

// teeWriter 留下返回内容的开头，用来取新建对象的 id。
type teeWriter struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

func (w *teeWriter) Write(b []byte) (int, error) {
	if w.buf.Len() < 16<<10 {
		w.buf.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

// Middleware 记操作日志。要挂在 API 分组上、各模块路由之前。
func (m *Module) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		spec := m.specs[c.Request.Method+" "+c.FullPath()]
		if spec == nil {
			c.Next()
			return
		}
		var body []byte
		if c.Request.Body != nil && c.Request.Method != http.MethodGet {
			body, _ = io.ReadAll(c.Request.Body)
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
		}
		var tee *teeWriter
		if spec.IDFromResponse {
			tee = &teeWriter{ResponseWriter: c.Writer}
			c.Writer = tee
		}
		c.Next()
		if tee != nil {
			c.Writer = tee.ResponseWriter
		}
		if st := c.Writer.Status(); st < 200 || st >= 300 {
			return
		}
		var resp []byte
		if tee != nil {
			resp = tee.buf.Bytes()
		}
		if err := m.record(context.WithoutCancel(c.Request.Context()), c, spec, body, resp); err != nil {
			slog.Error("audit: record", "action", spec.Action, "err", err)
		}
	}
}

func (m *Module) record(ctx context.Context, c *gin.Context, spec *Spec, body, resp []byte) error {
	// 要记的接口都要登录，走到 2xx 时一定有登录身份
	pr := identity.PrincipalFrom(c)
	d := Detail{Fields: map[string]any{}}

	// 请求字段：只留列出的，打码列出的
	if len(body) > 0 && (len(spec.Fields) > 0 || len(spec.Mask) > 0) {
		var req map[string]any
		if json.Unmarshal(body, &req) == nil {
			for _, k := range spec.Fields {
				if v, ok := req[k]; ok {
					d.Fields[k] = v
				}
			}
			for _, k := range spec.Mask {
				if v, ok := req[k].(string); ok {
					d.Fields[k] = maskValue(v)
				}
			}
		}
	}
	for _, k := range spec.Query {
		if v := c.Query(k); v != "" {
			d.Fields[k] = v
		}
	}

	switch {
	case spec.IDParam != "":
		d.ID = c.Param(spec.IDParam)
	case spec.IDFromResponse:
		var r struct {
			ID json.Number `json:"id"`
		}
		if json.Unmarshal(resp, &r) == nil {
			d.ID = r.ID.String()
		}
	}

	// 商家：租户后台路径里的 > 指定参数 > 按对象查
	tenant, _ := market.TenantIfAny(c)
	if tenant == 0 && spec.TenantParam != "" {
		v := c.Param(spec.TenantParam)
		if v == "" {
			v = c.Query(spec.TenantParam)
		}
		tenant, _ = strconv.ParseUint(v, 10, 64)
	}
	if spec.Action == "tenant.create" {
		tenant, _ = strconv.ParseUint(d.ID, 10, 64)
	}
	if spec.Lookup != "" && d.ID != "" {
		var t uint64
		var ref sql.NullString
		err := m.cfg.DB.QueryRowContext(ctx, spec.Lookup, d.ID).Scan(&t, &ref)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		d.Ref = ref.String
		if tenant == 0 {
			tenant = t
		}
	}

	role := "platform"
	if r, ok := market.RoleIfAny(c); ok && pr.Role != market.PlatformAdmin {
		role = string(r)
	}
	summary := spec.Label
	if spec.Summary != nil {
		if s := spec.Summary(d); s != "" {
			summary = s
		}
	}
	var detail any
	if len(d.Fields) > 0 {
		b, _ := json.Marshal(d.Fields)
		detail = string(b)
	}
	var tid any
	if tenant != 0 {
		tid = tenant
	}
	_, err := m.cfg.DB.ExecContext(ctx, `INSERT INTO audit_logs (actor_id, actor_role, tenant_id, action, target_type, target_id, ref, summary, detail, ip, created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, pr.UserID, role, tid, spec.Action, spec.Target, d.ID, clip(d.Ref, 64), clip(summary, 500), detail,
		clip(c.ClientIP(), 64), m.cfg.Now().UTC())
	return err
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// ---------- 查询 ----------

type Log struct {
	ID         uint64          `json:"id"`
	ActorID    uint64          `json:"actor_id"`
	ActorName  string          `json:"actor_name"`
	ActorRole  string          `json:"actor_role"`
	TenantID   *uint64         `json:"tenant_id"`
	TenantName string          `json:"tenant_name,omitempty"`
	Action     string          `json:"action"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	Ref        string          `json:"ref"`
	Summary    string          `json:"summary"`
	Detail     json.RawMessage `json:"detail,omitempty"`
	IP         string          `json:"ip,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

type Query struct {
	TenantID uint64 // 0 是全部
	Action   string
	BeforeID uint64
	Limit    int
	WithIP   bool
}

// List 按时间倒序列出日志，多取一条判断还有没有下一页。
func (m *Module) List(ctx context.Context, q Query) ([]Log, bool, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	where, args := "1 = 1", []any{}
	if q.TenantID != 0 {
		where += " AND l.tenant_id = ?"
		args = append(args, q.TenantID)
	}
	if q.Action != "" {
		where += " AND l.action = ?"
		args = append(args, q.Action)
	}
	if q.BeforeID != 0 {
		where += " AND l.id < ?"
		args = append(args, q.BeforeID)
	}
	args = append(args, q.Limit+1)
	rows, err := m.cfg.DB.QueryContext(ctx, `SELECT l.id, l.actor_id, IFNULL(u.display_name, ''), IFNULL(u.phone, ''), l.actor_role, l.tenant_id,
 IFNULL(t.name, ''), l.action, l.target_type, l.target_id, l.ref, l.summary, l.detail, l.ip, l.created_at
FROM audit_logs l LEFT JOIN users u ON u.id = l.actor_id LEFT JOIN tenants t ON t.id = l.tenant_id
WHERE `+where+` ORDER BY l.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Log{}
	for rows.Next() {
		var l Log
		var name, phone string
		var tid sql.NullInt64
		var detail sql.NullString
		if err := rows.Scan(&l.ID, &l.ActorID, &name, &phone, &l.ActorRole, &tid, &l.TenantName, &l.Action, &l.TargetType, &l.TargetID,
			&l.Ref, &l.Summary, &detail, &l.IP, &l.CreatedAt); err != nil {
			return nil, false, err
		}
		l.ActorName = name
		if l.ActorName == "" && phone != "" {
			l.ActorName = maskValue(phone)
		}
		if l.ActorName == "" {
			l.ActorName = fmt.Sprintf("用户 %d", l.ActorID)
		}
		if tid.Valid {
			v := uint64(tid.Int64)
			l.TenantID = &v
		}
		if detail.Valid {
			l.Detail = json.RawMessage(detail.String)
		}
		if !q.WithIP {
			l.IP = ""
		}
		out = append(out, l)
	}
	more := len(out) > q.Limit
	if more {
		out = out[:q.Limit]
	}
	return out, more, rows.Err()
}

// RegisterRoutes 挂载：
//
//	GET /admin/audit-logs?tenant_id=&action=&before_id=&limit=      全部操作日志（平台管理员，含 IP）
//	GET /console/tenants/:tid/audit-logs?action=&before_id=&limit=  和本商家有关的操作日志（admin 及以上）
//
// 返回 {items, has_more, actions}，actions 是 action 到操作名。
func (m *Module) RegisterRoutes(r gin.IRouter) {
	adm := r.Group("/admin", m.cfg.Identity.Authenticate(), identity.RequireRole(market.PlatformAdmin))
	adm.GET("/audit-logs", func(c *gin.Context) {
		tid, _ := strconv.ParseUint(c.Query("tenant_id"), 10, 64)
		m.list(c, Query{TenantID: tid, WithIP: true})
	})
	mk := m.cfg.Market
	con := mk.ConsoleGroup(r)
	con.GET("/audit-logs", mk.RequireTenantRole(market.RoleAdmin), func(c *gin.Context) {
		m.list(c, Query{TenantID: market.TenantFrom(c)})
	})
}

func (m *Module) list(c *gin.Context, q Query) {
	q.Action = c.Query("action")
	q.BeforeID, _ = strconv.ParseUint(c.Query("before_id"), 10, 64)
	q.Limit, _ = strconv.Atoi(c.Query("limit"))
	items, more, err := m.List(c.Request.Context(), q)
	if err != nil {
		c.Error(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "has_more": more, "actions": Labels()})
}

//go:embed migrations/*.sql
var migrations embed.FS

const MigrationsTable = "audit_schema_migrations"

// Migrate 创建或升级日志表。
func Migrate(db *sql.DB) error {
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	// 用一个单独的连接迁移，做完关掉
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
		return fmt.Errorf("audit: migrate: %w", err)
	}
	return nil
}
