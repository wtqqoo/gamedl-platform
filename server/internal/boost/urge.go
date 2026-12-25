package boost

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const (
	// UrgeAfterPaid：付款后多久没人接单才能催（商家通常要几分钟安排）。
	UrgeAfterPaid = 10 * time.Minute
	// UrgeInterval：同一笔订单两次催单的最短间隔。
	UrgeInterval = time.Hour
)

// Urge 买家催单：待接单的提醒商家，代练中、陪玩中的提醒打手和商家。租号、卖号不用催。
// 付款 10 分钟后才能催，同一笔订单一小时最多催一次。订单操作记录里留一条“买家催单”。
func (s *Service) Urge(ctx context.Context, buyerID, id uint64) (Order, error) {
	return s.step(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, "urged", Evidence{},
		func(o locked) error {
			if err := buyerOwns(buyerID, StatusWaiting, StatusInProgress)(o); err != nil {
				return err
			}
			if hasAccount(o.Kind) {
				return ErrWrongState
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			var paid, last sql.NullTime
			if err := tx.QueryRowContext(ctx, `SELECT paid_at, last_urged_at FROM boost_orders WHERE id = ?`, o.ID).Scan(&paid, &last); err != nil {
				return err
			}
			if o.Status == StatusWaiting && paid.Valid && now.Sub(paid.Time) < UrgeAfterPaid {
				return invalid("刚付款不久，商家正在安排，10 分钟后还没人接单再催吧")
			}
			if last.Valid && now.Sub(last.Time) < UrgeInterval {
				wait := UrgeInterval - now.Sub(last.Time)
				return invalid(fmt.Sprintf("刚催过了，%d 分钟后可以再催", int(wait.Minutes())+1))
			}
			_, err := tx.ExecContext(ctx, `UPDATE boost_orders SET last_urged_at = ? WHERE id = ?`, now, o.ID)
			return err
		})
}
