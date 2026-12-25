package boost

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/contact"
	"gameplatform/internal/market"

	"github.com/gin-gonic/gin"
)

// BlockedBuyer 是商家拉黑的买家。商家看不到买家手机号，靠昵称和当时的订单认人。
type BlockedBuyer struct {
	BuyerID     uint64    `json:"buyer_id"`
	DisplayName string    `json:"display_name"`
	OrderID     uint64    `json:"order_id"`
	OrderNo     string    `json:"order_no"`
	OrderTitle  string    `json:"order_title"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

// errBlocked 是被拉黑的买家下单时看到的话：不说被拉黑，只说不接。
var errBlocked = invalid("这家店暂时不接你的订单，可以看看别的店铺")

// BlockBuyer 把商家某笔订单的买家拉黑。已经拉黑的更新备注。
func (s *Service) BlockBuyer(ctx context.Context, tenantID, orderID, by uint64, note string) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 200 {
		return invalid("备注最多 200 个字")
	}
	note, _ = contact.Mask(note)
	var buyer uint64
	if err := s.db.QueryRowContext(ctx, `SELECT buyer_id FROM boost_orders WHERE id = ? AND tenant_id = ?`, orderID, tenantID).Scan(&buyer); err != nil {
		return mapErr(err)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO blocked_buyers (tenant_id, buyer_id, order_id, note, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE note = VALUES(note)`, tenantID, buyer, orderID, note, by, s.m.now())
	return err
}

// UnblockBuyer 取消拉黑。
func (s *Service) UnblockBuyer(ctx context.Context, tenantID, buyerID uint64) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM blocked_buyers WHERE tenant_id = ? AND buyer_id = ?`, tenantID, buyerID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// BlockedBuyers 列出商家拉黑的买家，新拉黑的在前。
func (s *Service) BlockedBuyers(ctx context.Context, tenantID uint64) ([]BlockedBuyer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT k.buyer_id, IFNULL(u.display_name, ''), k.order_id, o.order_no, o.title, k.note, k.created_at
 FROM blocked_buyers k JOIN boost_orders o ON o.id = k.order_id LEFT JOIN users u ON u.id = k.buyer_id
 WHERE k.tenant_id = ? ORDER BY k.created_at DESC, k.buyer_id DESC LIMIT 500`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlockedBuyer{}
	for rows.Next() {
		var b BlockedBuyer
		if err := rows.Scan(&b.BuyerID, &b.DisplayName, &b.OrderID, &b.OrderNo, &b.OrderTitle, &b.Note, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// buyerBlocked 下单前检查：买家是否被这家商家拉黑。
func (s *Service) buyerBlocked(ctx context.Context, tenantID, buyerID uint64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM blocked_buyers WHERE tenant_id = ? AND buyer_id = ?`, tenantID, buyerID).Scan(&n)
	return n > 0, err
}

func (m *Module) handleBlockBuyer(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if c.Request.ContentLength != 0 && !bind(c, &req) {
		return
	}
	if err := m.Service().BlockBuyer(c.Request.Context(), market.TenantFrom(c), id, uid(c), req.Note); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) handleUnblockBuyer(c *gin.Context) {
	buyer, err := strconv.ParseUint(c.Param("uid"), 10, 64)
	if err != nil || buyer == 0 {
		abort(c, http.StatusNotFound, "不存在")
		return
	}
	if err := m.Service().UnblockBuyer(c.Request.Context(), market.TenantFrom(c), buyer); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) handleBlockedBuyers(c *gin.Context) {
	items, err := m.Service().BlockedBuyers(c.Request.Context(), market.TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
