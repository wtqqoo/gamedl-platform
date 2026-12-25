package boost

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/market"

	"github.com/gin-gonic/gin"
)

// OrderNote 是商家给订单写的内部备注，例如“买家要求晚上 10 点后上号”“已电话沟通退款”。
// 只有本店成员看得到；管理员以上可以改。
type OrderNote struct {
	Content       string     `json:"content"`
	UpdatedByName string     `json:"updated_by_name"`
	UpdatedAt     *time.Time `json:"updated_at"`
}

// OrderNote 取订单的内部备注，没写过的内容为空。
func (s *Service) OrderNote(ctx context.Context, tenantID, orderID uint64) (OrderNote, error) {
	if err := s.ownsOrder(ctx, tenantID, orderID); err != nil {
		return OrderNote{}, err
	}
	var n OrderNote
	var at sql.NullTime
	err := s.db.QueryRowContext(ctx, `SELECT n.content, IFNULL(NULLIF(u.display_name, ''), '店铺成员'), n.updated_at
 FROM boost_order_notes n LEFT JOIN users u ON u.id = n.updated_by WHERE n.order_id = ? AND n.tenant_id = ?`, orderID, tenantID).
		Scan(&n.Content, &n.UpdatedByName, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return OrderNote{}, nil
	}
	n.UpdatedAt = timePtr(at)
	return n, err
}

// SetOrderNote 写内部备注，空字符串删除。
func (s *Service) SetOrderNote(ctx context.Context, tenantID, orderID, by uint64, content string) (OrderNote, error) {
	content = strings.TrimSpace(content)
	if utf8.RuneCountInString(content) > 500 {
		return OrderNote{}, invalid("备注最多 500 个字")
	}
	if err := s.ownsOrder(ctx, tenantID, orderID); err != nil {
		return OrderNote{}, err
	}
	var err error
	if content == "" {
		_, err = s.db.ExecContext(ctx, `DELETE FROM boost_order_notes WHERE order_id = ? AND tenant_id = ?`, orderID, tenantID)
	} else {
		_, err = s.db.ExecContext(ctx, `INSERT INTO boost_order_notes (order_id, tenant_id, content, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE content = VALUES(content), updated_by = VALUES(updated_by), updated_at = VALUES(updated_at)`,
			orderID, tenantID, content, by, s.m.now())
	}
	if err != nil {
		return OrderNote{}, err
	}
	return s.OrderNote(ctx, tenantID, orderID)
}

func (s *Service) ownsOrder(ctx context.Context, tenantID, orderID uint64) error {
	var ok bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM boost_orders WHERE id = ? AND tenant_id = ?)`, orderID, tenantID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (m *Module) handleOrderNote(c *gin.Context) {
	if id, ok := idParam(c); ok {
		n, err := m.Service().OrderNote(c.Request.Context(), market.TenantFrom(c), id)
		if err != nil {
			writeErr(c, err)
			return
		}
		c.JSON(http.StatusOK, n)
	}
}

func (m *Module) handleSetOrderNote(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if !bind(c, &req) {
		return
	}
	n, err := m.Service().SetOrderNote(c.Request.Context(), market.TenantFrom(c), id, uid(c), req.Content)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, n)
}
