package boost

import (
	"context"
	"fmt"
)

// 没付款的订单数上限。租号、买号下单时就会占住那个账号，直到付款或 30 分钟后支付超时关闭；
// 不限的话，一个买家可以把一家店的账号全部下单不付款，别人就都租不了、买不了。
// 代练、陪玩不占库存，也一起算，免得刷出一堆没用的支付单。
const maxUnpaidOrders = 3

// checkUnpaid 在买家已有 maxUnpaidOrders 笔还能付款的订单时拒绝下单。
func (s *Service) checkUnpaid(ctx context.Context, buyerID uint64) error {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM boost_orders b JOIN payment_orders p ON p.order_no = b.order_no
 WHERE b.buyer_id = ? AND b.status = 'pending_payment' AND p.status = 'pending' AND p.expires_at > ?`, buyerID, s.m.now().UTC()).Scan(&n); err != nil {
		return err
	}
	if n >= maxUnpaidOrders {
		return invalid(fmt.Sprintf("你有 %d 笔订单还没付款，请先付款，或等它们超时自动关闭后再下单", n))
	}
	return nil
}
