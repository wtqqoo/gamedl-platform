package boost

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"gameplatform/internal/notify"
)

// 租号到期前提醒买家：租期到了系统会收回账号、商家随后改密码，正在打的一局可能被挤下线。
// 到期前 rentRemindBefore 给买家发一条通知，每笔订单只发一次（rent_remind_at 记着）。
// 租期本身就不到这么长的（例如租 1 小时、15 分钟后就提醒），也照样提醒一次。
const rentRemindBefore = 15 * time.Minute

// remindRentalsEnding 由 sweepRentals 在每轮 Sweep 时调用，返回这次提醒了几笔。
func (s *Service) remindRentalsEnding(ctx context.Context, now time.Time) (int, error) {
	ids, err := s.ids(ctx, `SELECT id FROM boost_orders WHERE status = 'in_progress' AND kind = 'rental' AND rent_remind_at IS NULL
 AND deadline_at > ? AND deadline_at <= ? ORDER BY id LIMIT 200`, now, now.Add(rentRemindBefore))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, `UPDATE boost_orders SET rent_remind_at = ? WHERE id = ? AND rent_remind_at IS NULL AND status = 'in_progress'`, now, id)
			if err != nil {
				return err
			}
			if k, _ := res.RowsAffected(); k == 0 {
				return nil // 别的实例已经提醒过，或者刚归还
			}
			var buyer uint64
			var title string
			var deadline time.Time
			if err := tx.QueryRowContext(ctx, `SELECT buyer_id, title, deadline_at FROM boost_orders WHERE id = ?`, id).Scan(&buyer, &title, &deadline); err != nil {
				return err
			}
			mins := int(deadline.Sub(now).Round(time.Minute) / time.Minute)
			if mins < 1 {
				mins = 1
			}
			n++
			return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
				UserIDs: []uint64{buyer}, Kind: "boost.rent_ending", Title: "租期快到了",
				Body:    fmt.Sprintf("%s，还剩约 %d 分钟。到期后账号会收回，请提前结束游戏，需要的话到期后可以再租", title, mins),
				RefType: "boost_order", RefID: id,
			})
		})
		if err != nil {
			slog.Error("boost: rent ending remind", "order", id, "err", err)
		}
	}
	if n > 0 {
		slog.Info("boost: rent ending reminded", "orders", n)
	}
	return n, nil
}
