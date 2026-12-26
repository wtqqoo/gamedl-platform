package boost

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"gameplatform/internal/notify"
)

// 自动确认前提醒买家：交付后买家一直不确认，到 auto_accept_at 会自动确认、钱结算给商家。
// 离自动确认还剩 autoRemindBefore 时给买家发一条站内通知，提醒他验收或申诉。每笔订单只提醒一次。

const autoRemindBefore = 12 * time.Hour

func (s *Service) sweepAutoRemind(ctx context.Context, now time.Time, res *SweepResult) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, buyer_id, kind, title, auto_accept_at FROM boost_orders
 WHERE status = 'delivered' AND kind <> 'rental' AND auto_remind_at IS NULL AND auto_accept_at > ? AND auto_accept_at <= ?
 ORDER BY id LIMIT 200`, now, now.Add(autoRemindBefore))
	if err != nil {
		return err
	}
	type due struct {
		id, buyer uint64
		kind      string
		title     string
		at        time.Time
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.buyer, &d.kind, &d.title, &d.at); err != nil {
			rows.Close()
			return err
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range list {
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			r, err := tx.ExecContext(ctx, `UPDATE boost_orders SET auto_remind_at = ? WHERE id = ? AND status = 'delivered' AND auto_remind_at IS NULL`, now, d.id)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return nil // 刚被确认、申诉，或者别的实例已经提醒过
			}
			res.AutoReminded++
			return s.m.cfg.Notify.Send(ctx, tx, autoRemindNotice(d.buyer, d.id, d.kind, d.title, d.at.Sub(now)))
		})
		if err != nil {
			slog.Error("boost: auto remind", "order", d.id, "err", err)
		}
	}
	return nil
}

func autoRemindNotice(buyer, orderID uint64, kind, title string, left time.Duration) notify.Notice {
	hours := max(1, int((left+30*time.Minute)/time.Hour))
	action := "自动确认完成"
	if kind == KindSale {
		action = "自动确认收货"
	}
	return notify.Notice{
		UserIDs: []uint64{buyer}, Kind: "boost.auto_remind", Title: fmt.Sprintf("订单约 %d 小时后%s", hours, action),
		Body:    fmt.Sprintf("%s：到时钱会结算给商家。没问题可以现在确认；有问题请在这之前申请平台介入。", title),
		RefType: "boost_order", RefID: orderID,
	}
}
