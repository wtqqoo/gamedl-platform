package boost

import (
	"context"
	"database/sql"

	"common/identity"
)

// activeStatuses 是还没结束、注销会影响对方的订单状态。待支付的订单不拦，它会自动关闭。
var activeStatuses = []any{StatusWaiting, StatusInProgress, StatusDelivered, StatusDisputed, StatusRefunding}

const activeIn = `status IN (?, ?, ?, ?, ?)`

// AccountDeletionCheck 有进行中的订单（代练、陪玩、租号、买号，作为买家或打手）时不能注销。由 identity.Config.DeleteAccountCheck 调用。
func (m *Module) AccountDeletionCheck(ctx context.Context, tx *sql.Tx, u identity.User) error {
	var asBuyer, asBooster int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM boost_orders WHERE buyer_id = ? AND `+activeIn,
		append([]any{u.ID}, activeStatuses...)...).Scan(&asBuyer); err != nil {
		return err
	}
	if asBuyer > 0 {
		return identity.DeletionBlocked("你还有 %d 个进行中的订单，完成或退款后才能注销", asBuyer)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM boost_orders WHERE booster_id = (SELECT id FROM boosters WHERE user_id = ?) AND `+activeIn,
		append([]any{u.ID}, activeStatuses...)...).Scan(&asBooster); err != nil {
		return err
	}
	if asBooster > 0 {
		return identity.DeletionBlocked("你作为打手还有 %d 个进行中的订单，交付并结束后才能注销", asBooster)
	}
	return nil
}

// OnAccountDeleted 删除买家留下的游戏账号密码（进行中的订单已被拦住，待支付的留着，付款后打手还要用）。
func (m *Module) OnAccountDeleted(ctx context.Context, tx *sql.Tx, u identity.User) error {
	_, err := tx.ExecContext(ctx, `DELETE c FROM boost_credentials c JOIN boost_orders b ON b.id = c.boost_order_id
 WHERE b.buyer_id = ? AND b.status IN (?, ?, ?)`, u.ID, StatusCompleted, StatusRefunded, StatusClosed)
	return err
}
