package boost

import (
	"context"
	"database/sql"
)

// 商品置顶：商家把想主推的商品放到店铺页最前面。置顶时取同一店铺里最大的序号 + 1，
// 所以后置顶的排在更前；取消置顶回到 0，按发布先后排。

// itemOrder 是店铺页和商家后台的商品顺序。
const itemOrder = `sort DESC, id`

// PinItem 置顶或取消置顶租户自己的商品，返回改后的商品。
func (s *Service) PinItem(ctx context.Context, tenantID, itemID uint64, pinned bool) (Item, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var shopID uint64
		if err := tx.QueryRowContext(ctx, `SELECT shop_id FROM boost_items WHERE id = ? AND tenant_id = ? FOR UPDATE`, itemID, tenantID).
			Scan(&shopID); err != nil {
			return mapErr(err)
		}
		sort := 0
		if pinned {
			if err := tx.QueryRowContext(ctx, `SELECT IFNULL(MAX(sort), 0) + 1 FROM boost_items WHERE shop_id = ?`, shopID).Scan(&sort); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE boost_items SET sort = ?, updated_at = ? WHERE id = ?`, sort, s.m.now(), itemID)
		return err
	})
	if err != nil {
		return Item{}, err
	}
	return s.TenantItem(ctx, tenantID, itemID)
}
