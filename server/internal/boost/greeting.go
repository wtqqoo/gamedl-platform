package boost

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/contact"
	"gameplatform/internal/market"

	"github.com/gin-gonic/gin"
)

// GreetingMaxLen 是欢迎语的最大字数。
const GreetingMaxLen = 300

// ShopGreeting 是店铺的下单欢迎语：买家付款后自动以店铺身份发到订单消息里，
// 例如“感谢下单，打手接单后会在这里联系你，有问题随时留言”。内容为空表示不发。
type ShopGreeting struct {
	ShopID    uint64     `json:"shop_id"`
	ShopName  string     `json:"shop_name"`
	Content   string     `json:"content"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// ShopGreetings 列出商家每个店铺的欢迎语（没设置的内容为空）。
func (s *Service) ShopGreetings(ctx context.Context, tenantID uint64) ([]ShopGreeting, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT sh.id, sh.name, IFNULL(g.content, ''), g.updated_at
 FROM shops sh LEFT JOIN shop_greetings g ON g.shop_id = sh.id WHERE sh.tenant_id = ? ORDER BY sh.id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ShopGreeting{}
	for rows.Next() {
		var g ShopGreeting
		var at sql.NullTime
		if err := rows.Scan(&g.ShopID, &g.ShopName, &g.Content, &at); err != nil {
			return nil, err
		}
		g.UpdatedAt = timePtr(at)
		out = append(out, g)
	}
	return out, rows.Err()
}

// SetShopGreeting 设置店铺的欢迎语，空字符串表示不发。和店铺介绍一样不能留联系方式。
func (s *Service) SetShopGreeting(ctx context.Context, tenantID, shopID uint64, content string) (ShopGreeting, error) {
	content = strings.TrimSpace(content)
	switch {
	case utf8.RuneCountInString(content) > GreetingMaxLen:
		return ShopGreeting{}, invalid("欢迎语最多 300 个字")
	case contact.Has(content):
		return ShopGreeting{}, invalid("欢迎语里不能留手机号、微信号、QQ 号，请让买家在订单消息里沟通")
	}
	var g ShopGreeting
	if err := s.db.QueryRowContext(ctx, `SELECT id, name FROM shops WHERE id = ? AND tenant_id = ?`, shopID, tenantID).Scan(&g.ShopID, &g.ShopName); err != nil {
		return ShopGreeting{}, mapErr(err)
	}
	now := s.m.now()
	if content == "" {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM shop_greetings WHERE shop_id = ?`, shopID); err != nil {
			return ShopGreeting{}, err
		}
		return g, nil
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO shop_greetings (shop_id, tenant_id, content, updated_at) VALUES (?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE content = VALUES(content), updated_at = VALUES(updated_at)`, shopID, tenantID, content, now); err != nil {
		return ShopGreeting{}, err
	}
	g.Content, g.UpdatedAt = content, &now
	return g, nil
}

// sendGreeting 在付款的事务里把店铺欢迎语写进订单消息。不发通知：买家正停在订单页上。
// 出错只记日志，不能因为一条欢迎语让付款回滚。
func (m *Module) sendGreeting(ctx context.Context, tx *sql.Tx, orderID uint64) {
	_, err := tx.ExecContext(ctx, `INSERT INTO boost_messages (order_id, tenant_id, sender_id, sender_role, content, created_at)
 SELECT b.id, b.tenant_id, 0, ?, g.content, ? FROM boost_orders b JOIN shop_greetings g ON g.shop_id = b.shop_id WHERE b.id = ?`,
		MsgShop, m.now(), orderID)
	if err != nil {
		slog.Error("boost: shop greeting", "order", orderID, "err", err)
	}
}

func (m *Module) handleShopGreetings(c *gin.Context) {
	items, err := m.Service().ShopGreetings(c.Request.Context(), market.TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleSetShopGreeting(c *gin.Context) {
	sid, err := strconv.ParseUint(c.Param("sid"), 10, 64)
	if err != nil || sid == 0 {
		abort(c, http.StatusNotFound, "不存在")
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if !bind(c, &req) {
		return
	}
	g, err := m.Service().SetShopGreeting(c.Request.Context(), market.TenantFrom(c), sid, req.Content)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, g)
}
