package boost

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// 平台后台“商家”列表上每个商家的经营概况：最近 N 天付款的订单数和成交额、其中退款的单数，
// 当前申诉中的单数，上架中的商品数，评分。用来一眼看出哪些商家做得好、哪些要盯着。

// TenantStats 是一个商家的概况。只返回有数据的商家，没有的前端显示为 0。
type TenantStats struct {
	TenantID    uint64  `json:"tenant_id"`
	Orders      int     `json:"orders"`        // 最近 N 天付款的订单数
	GMVCents    int64   `json:"gmv_cents"`     // 这些订单的金额
	Refunded    int     `json:"refunded"`      // 这些订单里已退款的
	Disputed    int     `json:"disputed"`      // 当前申诉中的（不限时间）
	ActiveItems int     `json:"active_items"`  // 上架中的商品
	RatingAvg   float64 `json:"rating_avg"`    // 全部评价的平均分
	RatingCount int     `json:"rating_count"`  // 评价数
	LastOrderAt *string `json:"last_order_at"` // 最近一次有人付款的时间
}

// AllTenantStats 返回所有有数据的商家的概况。days 只能是 7、30、90。
func (s *Service) AllTenantStats(ctx context.Context, days int) ([]TenantStats, error) {
	if days != 7 && days != 30 && days != 90 {
		return nil, invalid("days 只能是 7、30 或 90")
	}
	since := s.m.now().Add(-time.Duration(days) * 24 * time.Hour)
	byID := map[uint64]*TenantStats{}
	get := func(id uint64) *TenantStats {
		if byID[id] == nil {
			byID[id] = &TenantStats{TenantID: id}
		}
		return byID[id]
	}
	// 付款订单：数量、金额、退款、最近一次付款
	{
		rows, err := s.db.QueryContext(ctx, `SELECT tenant_id, COUNT(*), IFNULL(SUM(amount_cents), 0), SUM(status = 'refunded'),
			 DATE_FORMAT(MAX(paid_at), '%Y-%m-%dT%H:%i:%sZ')
			 FROM boost_orders WHERE paid_at >= ? GROUP BY tenant_id`, since)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id uint64
			var orders, refunded int
			var gmv int64
			var last string
			if err := rows.Scan(&id, &orders, &gmv, &refunded, &last); err != nil {
				rows.Close()
				return nil, err
			}
			st := get(id)
			st.Orders, st.GMVCents, st.Refunded, st.LastOrderAt = orders, gmv, refunded, &last
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	counts := []struct {
		q   string
		set func(st *TenantStats, n int)
	}{
		{`SELECT tenant_id, COUNT(*) FROM boost_orders WHERE status = 'disputed' GROUP BY tenant_id`, func(st *TenantStats, n int) { st.Disputed = n }},
		{`SELECT tenant_id, COUNT(*) FROM boost_items WHERE active GROUP BY tenant_id`, func(st *TenantStats, n int) { st.ActiveItems = n }},
	}
	for _, c := range counts {
		rows, err := s.db.QueryContext(ctx, c.q)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id uint64
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				rows.Close()
				return nil, err
			}
			c.set(get(id), n)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT tenant_id, AVG(rating), COUNT(*) FROM boost_reviews GROUP BY tenant_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uint64
		var avg float64
		var n int
		if err := rows.Scan(&id, &avg, &n); err != nil {
			return nil, err
		}
		st := get(id)
		st.RatingAvg, st.RatingCount = avg, n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]TenantStats, 0, len(byID))
	for _, st := range byID {
		out = append(out, *st)
	}
	return out, nil
}

func (m *Module) handleTenantStats(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	items, err := m.Service().AllTenantStats(c.Request.Context(), days)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"days": days, "items": items})
}
