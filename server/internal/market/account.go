package market

import (
	"context"
	"database/sql"
	"errors"

	"common/identity"
)

// AccountDeletionCheck 拦住不能自助注销的账号：平台管理员、店主。由 identity.Config.DeleteAccountCheck 调用。
func (m *Module) AccountDeletionCheck(ctx context.Context, tx *sql.Tx, u identity.User) error {
	if u.Role == PlatformAdmin {
		return identity.DeletionBlocked("平台管理员账号不能自助注销")
	}
	var shop string
	err := tx.QueryRowContext(ctx, `SELECT t.name FROM tenant_members tm JOIN tenants t ON t.id = tm.tenant_id
 WHERE tm.user_id = ? AND tm.role = ? LIMIT 1`, u.ID, string(RoleOwner)).Scan(&shop)
	if err == nil {
		return identity.DeletionBlocked("你是商家「%s」的店主，店铺还在经营，请先联系平台处理店铺后再注销", shop)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

// OnAccountDeleted 注销后移出所有商家后台，打手身份停用。由 identity.Config.OnAccountDeleted 调用。
func (m *Module) OnAccountDeleted(ctx context.Context, tx *sql.Tx, u identity.User) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM tenant_members WHERE user_id = ?`, u.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE boosters SET status = 'suspended', nickname = '已注销打手', updated_at = ? WHERE user_id = ?`,
		m.now(), u.ID)
	return err
}
