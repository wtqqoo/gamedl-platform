// Package notify 是站内通知：业务模块在自己的事务里调用 Send，和业务状态一起提交；
// 用户在“消息”里查看、标记已读。以后接短信、小程序订阅消息、App 推送时，在 Config.Push 里转发。
package notify

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"common/identity"
)

// Notice 是发给一个或多个用户的同一条通知。
type Notice struct {
	UserIDs []uint64
	Kind    string // 例如 boost.delivered、withdrawal.paid，前端据此决定图标和跳转
	Title   string
	Body    string
	RefType string // 跳转目标，例如 boost_order
	RefID   uint64
}

type Notification struct {
	ID        uint64     `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	RefType   string     `json:"ref_type"`
	RefID     uint64     `json:"ref_id"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type Config struct {
	DB       *sql.DB
	Identity *identity.Module
	// Push 可选：通知写入后（事务提交前）调用，用来转发到其他渠道。应该只投递异步任务，不要直接调外部接口。
	Push func(ctx context.Context, tx *sql.Tx, n Notice) error
	Now  func() time.Time
}

type Module struct{ cfg Config }

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil || cfg.Identity == nil {
		return nil, errors.New("notify: DB and Identity are required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Module{cfg: cfg}, nil
}

// Send 在 tx 里给每个接收人写一条通知。重复的接收人只发一次，exclude 里的人不发（通常是操作人自己）。
func (m *Module) Send(ctx context.Context, tx *sql.Tx, n Notice, exclude ...uint64) error {
	ids := slices.Compact(slices.Sorted(slices.Values(n.UserIDs)))
	ids = slices.DeleteFunc(ids, func(id uint64) bool { return id == 0 || slices.Contains(exclude, id) })
	if len(ids) == 0 {
		return nil
	}
	n.UserIDs = ids
	now := m.cfg.Now().UTC()
	q := strings.Repeat("(?, ?, ?, ?, ?, ?, ?),", len(ids))
	args := make([]any, 0, 7*len(ids))
	for _, id := range ids {
		args = append(args, id, n.Kind, n.Title, n.Body, n.RefType, n.RefID, now)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO notifications (user_id, kind, title, body, ref_type, ref_id, created_at) VALUES `+q[:len(q)-1], args...); err != nil {
		return err
	}
	if m.cfg.Push != nil {
		return m.cfg.Push(ctx, tx, n)
	}
	return nil
}

// List 按时间倒序列出用户的通知；beforeID 翻页，unread 只看未读。
func (m *Module) List(ctx context.Context, userID, beforeID uint64, unread bool, limit int) ([]Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := m.cfg.DB.QueryContext(ctx, `SELECT id, kind, title, body, ref_type, ref_id, read_at, created_at FROM notifications
 WHERE user_id = ? AND (? = 0 OR id < ?) AND (? = FALSE OR read_at IS NULL) ORDER BY id DESC LIMIT ?`,
		userID, beforeID, beforeID, unread, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		var read sql.NullTime
		if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.RefType, &n.RefID, &read, &n.CreatedAt); err != nil {
			return nil, err
		}
		if read.Valid {
			n.ReadAt = &read.Time
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (m *Module) UnreadCount(ctx context.Context, userID uint64) (int, error) {
	var n int
	err := m.cfg.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE user_id = ? AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkRead 把通知标为已读；ids 为空表示全部。只会改到自己的通知。
func (m *Module) MarkRead(ctx context.Context, userID uint64, ids []uint64) error {
	q := `UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at IS NULL`
	args := []any{m.cfg.Now().UTC(), userID}
	if len(ids) > 0 {
		q += ` AND id IN (?` + strings.Repeat(",?", len(ids)-1) + `)`
		for _, id := range ids {
			args = append(args, id)
		}
	}
	_, err := m.cfg.DB.ExecContext(ctx, q, args...)
	return err
}

// RegisterRoutes 挂载（需登录）：
//
//	GET  /me/notifications?before_id=&unread=1&limit=   我的通知
//	GET  /me/notifications/unread-count                 未读数 {count}
//	POST /me/notifications/read {ids: []}               标为已读，ids 为空表示全部
func (m *Module) RegisterRoutes(r gin.IRouter) {
	g := r.Group("/me/notifications", m.cfg.Identity.Authenticate())
	g.GET("", m.handleList)
	g.GET("/unread-count", m.handleUnread)
	g.POST("/read", m.handleRead)
}

func fail(c *gin.Context, err error) {
	c.Error(err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
}

func (m *Module) handleList(c *gin.Context) {
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := m.List(c.Request.Context(), identity.PrincipalFrom(c).UserID, before, c.Query("unread") == "1", limit)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleUnread(c *gin.Context) {
	n, err := m.UnreadCount(c.Request.Context(), identity.PrincipalFrom(c).UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": n})
}

func (m *Module) handleRead(c *gin.Context) {
	var req struct {
		IDs []uint64 `json:"ids" binding:"max=200"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
			return
		}
	}
	if err := m.MarkRead(c.Request.Context(), identity.PrincipalFrom(c).UserID, req.IDs); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

//go:embed migrations/*.sql
var migrations embed.FS

const MigrationsTable = "notify_schema_migrations"

// Migrate 创建或升级通知表。要在 identity 的迁移之后调用。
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
		return fmt.Errorf("notify: migrate: %w", err)
	}
	return nil
}
