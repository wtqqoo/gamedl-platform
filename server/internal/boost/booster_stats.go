package boost

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"gameplatform/internal/ledger"
	"gameplatform/internal/market"

	"github.com/gin-gonic/gin"
)

// BoosterStat 是商家后台打手页的接单表现：最近 days 天（含今天）的完成单数、准时率、评分和申诉。
type BoosterStat struct {
	BoosterID  uint64  `json:"booster_id"`
	Nickname   string  `json:"nickname"`
	Active     int     `json:"active"`    // 现在手上的单（代练中、待验收），不按天数
	Completed  int     `json:"completed"` // 期间完成的订单
	Timed      int     `json:"timed"`     // 其中有承诺时间的代练、陪玩单
	OnTime     int     `json:"on_time"`   // 其中在承诺时间内交付的
	Reviews    int     `json:"reviews"`   // 期间收到的评价
	AvgRating  float64 `json:"avg_rating"`
	BadReviews int     `json:"bad_reviews"` // 3 星及以下
	Disputed   int     `json:"disputed"`    // 期间被买家申诉的订单
}

// BoosterStats 列出商家所有打手（含已暂停的）的接单表现，完成单数多的在前。
func (s *Service) BoosterStats(ctx context.Context, tenantID uint64, days int) ([]BoosterStat, error) {
	today := s.m.now().In(ledger.CST)
	from := time.Date(today.Year(), today.Month(), today.Day()-days+1, 0, 0, 0, 0, ledger.CST).UTC()
	rows, err := s.db.QueryContext(ctx, `SELECT bs.id, bs.nickname,
 (SELECT COUNT(*) FROM boost_orders o WHERE o.booster_id = bs.id AND o.tenant_id = bs.tenant_id AND o.status IN ('in_progress', 'delivered')),
 (SELECT COUNT(*) FROM boost_orders o WHERE o.booster_id = bs.id AND o.tenant_id = bs.tenant_id AND o.status = 'completed' AND o.finished_at >= ?) AS completed,
 (SELECT COUNT(*) FROM boost_orders o WHERE o.booster_id = bs.id AND o.tenant_id = bs.tenant_id AND o.status = 'completed' AND o.finished_at >= ?
   AND o.kind IN ('boost', 'companion') AND o.deadline_at IS NOT NULL AND o.delivered_at IS NOT NULL),
 (SELECT COUNT(*) FROM boost_orders o WHERE o.booster_id = bs.id AND o.tenant_id = bs.tenant_id AND o.status = 'completed' AND o.finished_at >= ?
   AND o.kind IN ('boost', 'companion') AND o.deadline_at IS NOT NULL AND o.delivered_at <= o.deadline_at),
 (SELECT COUNT(*) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = bs.id AND r.tenant_id = bs.tenant_id AND r.created_at >= ?),
 (SELECT IFNULL(AVG(r.rating), 0) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = bs.id AND r.tenant_id = bs.tenant_id AND r.created_at >= ?),
 (SELECT COUNT(*) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = bs.id AND r.tenant_id = bs.tenant_id AND r.created_at >= ? AND r.rating <= 3),
 (SELECT COUNT(DISTINCT e.boost_order_id) FROM boost_events e JOIN boost_orders o ON o.id = e.boost_order_id
   WHERE o.booster_id = bs.id AND o.tenant_id = bs.tenant_id AND e.type = 'disputed' AND e.created_at >= ?)
 FROM boosters bs WHERE bs.tenant_id = ? ORDER BY completed DESC, bs.id`,
		from, from, from, from, from, from, from, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BoosterStat{}
	for rows.Next() {
		var b BoosterStat
		if err := rows.Scan(&b.BoosterID, &b.Nickname, &b.Active, &b.Completed, &b.Timed, &b.OnTime,
			&b.Reviews, &b.AvgRating, &b.BadReviews, &b.Disputed); err != nil {
			return nil, err
		}
		b.AvgRating = float64(int(b.AvgRating*10+0.5)) / 10
		out = append(out, b)
	}
	return out, rows.Err()
}

func (m *Module) handleBoosterStats(c *gin.Context) {
	days := 30
	if v := c.Query("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || !slices.Contains(DashboardDays, n) {
			abort(c, http.StatusBadRequest, "days 只能是 7、30 或 90")
			return
		}
		days = n
	}
	items, err := m.Service().BoosterStats(c.Request.Context(), market.TenantFrom(c), days)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"days": days, "items": items})
}
