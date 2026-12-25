package boost

import (
	"context"
	"strings"
)

// 商品的成交单数：买家在店铺页和市场列表里看到“已成交 N 单”，心里更有底。
// 只算已完成的订单（退款、申诉中的不算），一页商品查一次。

// attachSoldCounts 给 list 里的每个商品填上 SoldCount。item(i) 返回第 i 个元素里的商品。
func (s *Service) attachSoldCounts(ctx context.Context, n int, item func(i int) *Item) error {
	if n == 0 {
		return nil
	}
	ids := make([]any, n)
	for i := range n {
		ids[i] = item(i).ID
	}
	rows, err := s.db.QueryContext(ctx, `SELECT item_id, COUNT(*) FROM boost_orders
		 WHERE status = 'completed' AND item_id IN (?`+strings.Repeat(", ?", n-1)+`) GROUP BY item_id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	counts := map[uint64]int{}
	for rows.Next() {
		var id uint64
		var c int
		if err := rows.Scan(&id, &c); err != nil {
			return err
		}
		counts[id] = c
	}
	for i := range n {
		it := item(i)
		it.SoldCount = counts[it.ID]
	}
	return rows.Err()
}
