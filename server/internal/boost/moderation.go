package boost

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"
)

// 平台下架违规商品：平台管理员在“商品管理”里看到全平台的商品，可以下架并写明原因。
// 下架时把 active 置 0，已经下的订单照常进行；商家能看到原因、能修改，但不能自己重新上架，
// 改好后由平台恢复，恢复后商品仍是“未上架”，商家自己打开。

// AdminItem 是平台后台商品列表的一行。
type AdminItem struct {
	Item
	TenantName string `json:"tenant_name"`
	ShopName   string `json:"shop_name"`
	ShopSlug   string `json:"shop_slug"`
	GameName   string `json:"game_name"`
}

// AdminItemQuery 是平台商品列表的筛选：Keyword 搜标题，Status 为 active（上架中）、blocked（已下架）或空。
type AdminItemQuery struct {
	Keyword  string
	Kind     string
	Status   string
	TenantID uint64
	BeforeID uint64
	Limit    int
}

// AdminItems 按 id 倒序翻页列出全平台商品。
func (s *Service) AdminItems(ctx context.Context, q AdminItemQuery) ([]AdminItem, bool, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 20
	}
	where, args := `WHERE TRUE`, []any{}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw) + "%"
		where, args = where+` AND boost_items.title LIKE ?`, append(args, like)
	}
	if q.Kind != "" {
		if !slices.Contains(allKinds, q.Kind) {
			return nil, false, invalid("商品类型不正确")
		}
		where, args = where+` AND boost_items.kind = ?`, append(args, q.Kind)
	}
	switch q.Status {
	case "":
	case "active":
		where += ` AND boost_items.active`
	case "blocked":
		where += ` AND boost_items.blocked_at IS NOT NULL`
	default:
		return nil, false, invalid("状态不正确")
	}
	if q.TenantID != 0 {
		where, args = where+` AND boost_items.tenant_id = ?`, append(args, q.TenantID)
	}
	if q.BeforeID != 0 {
		where, args = where+` AND boost_items.id < ?`, append(args, q.BeforeID)
	}
	// itemCols 的列没带表名，所以名称用子查询取，不 JOIN
	rows, err := s.db.QueryContext(ctx, `SELECT `+itemCols+`,
		 (SELECT name FROM tenants t WHERE t.id = boost_items.tenant_id),
		 (SELECT name FROM shops sh WHERE sh.id = boost_items.shop_id), (SELECT slug FROM shops sh WHERE sh.id = boost_items.shop_id),
		 (SELECT name FROM games g WHERE g.id = boost_items.game_id)
		 FROM boost_items `+where+` ORDER BY boost_items.id DESC LIMIT ?`, append(args, q.Limit+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []AdminItem{}
	for rows.Next() {
		var a AdminItem
		it, err := scanItemWith(rows, &a.TenantName, &a.ShopName, &a.ShopSlug, &a.GameName)
		if err != nil {
			return nil, false, err
		}
		a.Item = it
		out = append(out, a)
	}
	more := len(out) > q.Limit
	if more {
		out = out[:q.Limit]
	}
	return out, more, rows.Err()
}

// BlockItem 平台下架商品。已下架的再下架只更新原因。
func (s *Service) BlockItem(ctx context.Context, itemID uint64, reason string) (Item, error) {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 2 || n > 200 {
		return Item{}, invalid("请写明下架原因，2 到 200 个字，商家能看到")
	}
	now := s.m.now()
	if _, err := s.db.ExecContext(ctx,
		`UPDATE boost_items SET active = FALSE, blocked_at = IFNULL(blocked_at, ?), blocked_reason = ?, updated_at = ? WHERE id = ?`,
		now, reason, now, itemID); err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, itemID)
}

// UnblockItem 平台恢复商品：去掉下架标记，商品仍是未上架，由商家自己打开。
func (s *Service) UnblockItem(ctx context.Context, itemID uint64) (Item, error) {
	it, err := s.GetItem(ctx, itemID)
	if err != nil {
		return Item{}, err
	}
	if !it.Blocked {
		return Item{}, invalid("这个商品没有被下架")
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE boost_items SET blocked_at = NULL, blocked_reason = '', updated_at = ? WHERE id = ?`, s.m.now(), itemID); err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, itemID)
}
