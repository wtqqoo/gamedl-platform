package tenantpush

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"common/identity"

	"gameplatform/internal/market"
)

// Settings 是商家后台看到的群推送设置。
type Settings struct {
	Configured bool       `json:"configured"`
	Platform   string     `json:"platform,omitempty"`
	URLMasked  string     `json:"url_masked,omitempty"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
	Keyword    string     `json:"keyword"`
	Recent     []Push     `json:"recent"`
}

type Push struct {
	ID        uint64     `json:"id"`
	Kind      string     `json:"kind"`
	Text      string     `json:"text"`
	Status    string     `json:"status"`
	Attempts  int        `json:"attempts"`
	LastError string     `json:"last_error,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	SentAt    *time.Time `json:"sent_at,omitempty"`
}

func (m *Module) Get(ctx context.Context, tenantID uint64) (Settings, error) {
	s := Settings{Keyword: Keyword, Recent: []Push{}}
	var raw string
	var at time.Time
	err := m.cfg.DB.QueryRowContext(ctx, `SELECT url, updated_at FROM tenant_webhooks WHERE tenant_id = ?`, tenantID).Scan(&raw, &at)
	switch {
	case err == nil:
		s.Configured, s.Platform, s.URLMasked, s.UpdatedAt = true, Platform(raw), mask(raw), &at
	case !errors.Is(err, sql.ErrNoRows):
		return s, err
	}
	rows, err := m.cfg.DB.QueryContext(ctx, `SELECT id, kind, text, status, attempts, last_error, created_at, sent_at
 FROM tenant_pushes WHERE tenant_id = ? ORDER BY id DESC LIMIT 20`, tenantID)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Push
		var sent sql.NullTime
		if err := rows.Scan(&p.ID, &p.Kind, &p.Text, &p.Status, &p.Attempts, &p.LastError, &p.CreatedAt, &sent); err != nil {
			return s, err
		}
		if sent.Valid {
			p.SentAt = &sent.Time
		}
		s.Recent = append(s.Recent, p)
	}
	return s, rows.Err()
}

// testText 是保存地址和点“发测试消息”时发的内容。
const testText = prefix + "群机器人已连接。以后有新订单、买家申诉、退款和订单完成，会推送到这个群。"

// sendTest 同步发一条测试消息，失败时带上排查提示。
func (m *Module) sendTest(ctx context.Context, raw string) error {
	err := m.send(ctx, raw, testText)
	if err == nil {
		return nil
	}
	hint := ""
	switch Platform(raw) {
	case "dingtalk", "feishu":
		hint = "。请确认机器人的安全设置里加了自定义关键词“" + Keyword + "”，并且没有开启加签或 IP 白名单"
	case "wecom":
		hint = "。请确认复制的是完整的机器人地址，机器人没有被移出群"
	}
	return fmt.Errorf("%w：%v%s", errTestFailed, err, hint)
}

// Save 先发一条测试消息，发成功了才保存，避免存下一个用不了的地址。
func (m *Module) Save(ctx context.Context, tenantID, userID uint64, raw string) error {
	raw = strings.TrimSpace(raw)
	if err := m.cfg.CheckURL(raw); err != nil {
		return err
	}
	if err := m.sendTest(ctx, raw); err != nil {
		return err
	}
	_, err := m.cfg.DB.ExecContext(ctx, `INSERT INTO tenant_webhooks (tenant_id, url, updated_by, updated_at) VALUES (?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE url = VALUES(url), updated_by = VALUES(updated_by), updated_at = VALUES(updated_at)`, tenantID, raw, userID, m.now())
	return err
}

func (m *Module) Remove(ctx context.Context, tenantID uint64) error {
	_, err := m.cfg.DB.ExecContext(ctx, `DELETE FROM tenant_webhooks WHERE tenant_id = ?`, tenantID)
	return err
}

var (
	errNotSet     = errors.New("还没有设置群机器人")
	errTestFailed = errors.New("测试消息没有发出去")
)

func (m *Module) Test(ctx context.Context, tenantID uint64) error {
	var raw string
	err := m.cfg.DB.QueryRowContext(ctx, `SELECT url FROM tenant_webhooks WHERE tenant_id = ?`, tenantID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotSet
	}
	if err != nil {
		return err
	}
	return m.sendTest(ctx, raw)
}

// RegisterRoutes 挂到商家后台（管理员及以上）：
//
//	GET    /console/tenants/:tid/webhook        当前设置和最近 20 条推送记录
//	PUT    /console/tenants/:tid/webhook {url}  设置机器人地址（先发测试消息，成功才保存）
//	DELETE /console/tenants/:tid/webhook        关闭群推送
//	POST   /console/tenants/:tid/webhook/test   给已保存的地址发测试消息
func (m *Module) RegisterRoutes(r gin.IRouter) {
	mk := m.cfg.Market
	con := mk.ConsoleGroup(r)
	admin := mk.RequireTenantRole(market.RoleAdmin)
	con.GET("/webhook", admin, m.handleGet)
	con.PUT("/webhook", admin, m.handleSave)
	con.DELETE("/webhook", admin, m.handleRemove)
	con.POST("/webhook/test", admin, m.handleTest)
}

func fail(c *gin.Context, err error) {
	c.Error(err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
}

func (m *Module) handleGet(c *gin.Context) {
	s, err := m.Get(c.Request.Context(), market.TenantFrom(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, s)
}

func (m *Module) handleSave(c *gin.Context) {
	var req struct {
		URL string `json:"url" binding:"required,max=512"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "请填写机器人地址"})
		return
	}
	tid := market.TenantFrom(c)
	if err := m.Save(c.Request.Context(), tid, identity.PrincipalFrom(c).UserID, req.URL); err != nil {
		m.userErr(c, err)
		return
	}
	m.handleGet(c)
}

func (m *Module) handleRemove(c *gin.Context) {
	if err := m.Remove(c.Request.Context(), market.TenantFrom(c)); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) handleTest(c *gin.Context) {
	if err := m.Test(c.Request.Context(), market.TenantFrom(c)); err != nil {
		m.userErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// userErr：地址不对、测试消息发不出去是商家能自己处理的，原样告诉他；其他是服务器错误。
func (m *Module) userErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errNotSet):
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrBadURL), errors.Is(err, errTestFailed):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		fail(c, err)
	}
}
