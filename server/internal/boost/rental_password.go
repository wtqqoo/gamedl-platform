package boost

import (
	"context"
	"database/sql"
	"strings"
)

// 租号每次归还后，商家一般会登录改密码。改完要把新密码存回来，不然下一位租客拿到的还是旧密码登不上。
// 原来只能等押金退完、在“修改商品”里把账号整条重填；而且待验号时商品还算占用，改不了。
// UpdateRentalPassword 只换密码（账号和备注不变）。有人正在租（代练中）时不能改，免得把租客挤下线；
// 待验号、申诉中、有人在付款时都可以改，付款后看到的就是新密码。
func (s *Service) UpdateRentalPassword(ctx context.Context, tenantID, itemID uint64, password string) (Item, error) {
	if strings.TrimSpace(password) == "" || len(password) > 128 {
		return Item{}, invalid("请填写新密码，最多 128 个字符")
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var kind string
		if err := tx.QueryRowContext(ctx, `SELECT kind FROM boost_items WHERE id = ? AND tenant_id = ? FOR UPDATE`, itemID, tenantID).
			Scan(&kind); err != nil {
			return mapErr(err)
		}
		if kind != KindRental {
			return invalid("只有租号商品可以这样改密码")
		}
		var renting bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM boost_orders WHERE item_id = ? AND status = 'in_progress')`, itemID).
			Scan(&renting); err != nil {
			return err
		}
		if renting {
			return invalid("买家正在租用，等归还后再改密码")
		}
		var sealed []byte
		if err := tx.QueryRowContext(ctx, `SELECT ciphertext FROM rental_accounts WHERE item_id = ?`, itemID).Scan(&sealed); err != nil {
			return mapErr(err)
		}
		c, err := s.m.open(sealed, rentalAAD(itemID))
		if err != nil {
			return err
		}
		c.Password = password
		return s.saveRentalAccount(ctx, tx, itemID, c, s.m.now())
	})
	if err != nil {
		return Item{}, err
	}
	return s.TenantItem(ctx, tenantID, itemID)
}
