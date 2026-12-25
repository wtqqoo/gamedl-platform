package boost

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"
)

// sweepOverdue 是 Sweep 里超时提醒的部分：代练、陪玩过了承诺时间还没交付的，
// 给商家成员和打手各发一次站内通知，商家配了群机器人的也推一条。只提醒，不改订单状态。
func (s *Service) sweepOverdue(ctx context.Context, now time.Time, res *SweepResult) error {
	ids, err := s.ids(ctx, `SELECT id FROM boost_orders WHERE status = 'in_progress' AND kind IN ('boost', 'companion')
 AND deadline_at <= ? AND overdue_notified_at IS NULL ORDER BY id LIMIT 200`, now)
	if err != nil {
		return err
	}
	for _, id := range ids {
		_, err := s.step(ctx, id, System, "overdue", Evidence{Note: "已超过承诺时间，系统已提醒商家和打手"},
			func(o locked) error { return inStatus(o, StatusInProgress) },
			func(tx *sql.Tx, o locked, now time.Time) error {
				r, err := tx.ExecContext(ctx, `UPDATE boost_orders SET overdue_notified_at = ? WHERE id = ? AND overdue_notified_at IS NULL`, now, o.ID)
				if err != nil {
					return err
				}
				if n, _ := r.RowsAffected(); n == 0 {
					return ErrWrongState // 别的实例刚提醒过
				}
				return nil
			})
		switch {
		case err == nil:
			res.OverdueNotified++
		case errors.Is(err, ErrWrongState):
		default:
			slog.Error("boost: overdue notice", "order", id, "err", err)
		}
	}
	return nil
}
