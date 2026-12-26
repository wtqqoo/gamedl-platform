package boost

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"gameplatform/internal/notify"
)

// 没人接单提醒：代练、陪玩订单付款后 waitRemindAfter 还没人接，提醒店铺成员（站内通知 + 群机器人），
// 让他们派单或催打手。再过一阵（AcceptTimeout，默认 24 小时）还没人接就会自动全额退款。每笔订单只提醒一次。

const waitRemindAfter = 2 * time.Hour

func (s *Service) sweepWaitRemind(ctx context.Context, now time.Time, res *SweepResult) error {
	ids, err := s.ids(ctx, `SELECT id FROM boost_orders
 WHERE status = 'waiting' AND kind IN ('boost', 'companion') AND wait_remind_at IS NULL AND paid_at <= ?
 ORDER BY id LIMIT 200`, now.Add(-waitRemindAfter))
	if err != nil {
		return err
	}
	for _, id := range ids {
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			r, err := tx.ExecContext(ctx, `UPDATE boost_orders SET wait_remind_at = ? WHERE id = ? AND status = 'waiting' AND wait_remind_at IS NULL`, now, id)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return nil // 刚被接单、退款，或者别的实例已经提醒过
			}
			res.WaitReminded++
			return s.waitRemind(ctx, tx, id, now)
		})
		if err != nil {
			slog.Error("boost: wait remind", "order", id, "err", err)
		}
	}
	return nil
}

func (s *Service) waitRemind(ctx context.Context, tx *sql.Tx, id uint64, now time.Time) error {
	var tenant uint64
	var kind, title, orderNo, shop, designated string
	var amount int64
	var paidAt time.Time
	if err := tx.QueryRowContext(ctx, `SELECT b.tenant_id, b.kind, b.title, b.order_no, b.amount_cents, b.paid_at, s.name, IFNULL(d.nickname, '')
 FROM boost_orders b JOIN shops s ON s.id = b.shop_id LEFT JOIN boosters d ON d.id = b.designated_booster_id WHERE b.id = ?`, id).
		Scan(&tenant, &kind, &title, &orderNo, &amount, &paidAt, &shop, &designated); err != nil {
		return err
	}
	waited := int(now.Sub(paidAt) / time.Hour)
	left := max(1, int((paidAt.Add(s.m.cfg.AcceptTimeout).Sub(now)+30*time.Minute)/time.Hour))
	who := boosterName(kind)
	if designated != "" {
		who = "买家点名的" + who + designated
	}
	head := fmt.Sprintf("订单付款 %d 小时还没有%s接单，约 %d 小时后会自动退款", waited, who, left)
	if s.m.cfg.Push != nil {
		text := fmt.Sprintf("%s\n店铺：%s\n订单：%s\n金额：%s\n订单号：%s", head, shop, title, yuan(amount), orderNo)
		if err := s.m.cfg.Push.Enqueue(ctx, tx, tenant, "boost.wait_remind", text); err != nil {
			return err
		}
	}
	members, err := s.m.cfg.Market.Service().ListMembers(ctx, tenant)
	if err != nil {
		return err
	}
	to := make([]uint64, 0, len(members))
	for _, mb := range members {
		to = append(to, mb.UserID)
	}
	return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
		UserIDs: to, Kind: "boost.wait_remind", Title: "订单还没人接",
		Body:    fmt.Sprintf("%s：%s。可以在后台派单，或者提醒%s接单。", title, head, boosterName(kind)),
		RefType: "boost_order", RefID: id,
	})
}
