package boost

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/ledger"
	"gameplatform/internal/market"
)

// 店铺访客统计：买家打开店铺页时上报一次，按北京时间的日期记浏览数和访客数，商家在经营看板里看。
// 访客用买家 App 在本机生成的随机 ID 区分（没传就用 IP 和浏览器标识），存的是哈希；
// 同一访客同一店铺一天最多算 maxDailyViews 次浏览，免得刷新刷高数字。

const (
	maxDailyViews = 20
	// visitorKeepDays 是去重用的访客记录保留天数。
	visitorKeepDays = 3
)

// RecordVisit 记一次店铺访问。返回是否算作新访客（测试用）。
func (s *Service) RecordVisit(ctx context.Context, shop market.Shop, visitor string) (bool, error) {
	day := s.m.now().In(ledger.CST).Format(time.DateOnly)
	sum := sha256.Sum256([]byte(visitor))
	res, err := s.db.ExecContext(ctx, `INSERT INTO shop_visitors (shop_id, day, visitor) VALUES (?, ?, ?)
 ON DUPLICATE KEY UPDATE views = IF(views < ?, views + 1, views)`, shop.ID, day, sum[:16], maxDailyViews)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 { // 今天这位访客的浏览已经到上限
		return false, nil
	}
	fresh := n == 1
	newVisitors := 0
	if fresh {
		newVisitors = 1
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO shop_visits (shop_id, tenant_id, day, views, visitors) VALUES (?, ?, ?, 1, ?)
 ON DUPLICATE KEY UPDATE views = views + 1, visitors = visitors + ?`, shop.ID, shop.TenantID, day, newVisitors, newVisitors); err != nil {
		return false, err
	}
	if fresh {
		// 顺手清掉几天前的去重记录，每次清一点
		old := s.m.now().In(ledger.CST).AddDate(0, 0, -visitorKeepDays).Format(time.DateOnly)
		if _, err := s.db.ExecContext(ctx, `DELETE FROM shop_visitors WHERE day < ? LIMIT 200`, old); err != nil {
			return false, err
		}
	}
	return fresh, nil
}

// visitsDaily 按日期返回浏览数和访客数。tenantID 为 0 是全平台。
func (s *Service) visitsDaily(ctx context.Context, tenantID uint64, fromDay string) (map[string][2]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DATE_FORMAT(day, '%Y-%m-%d'), SUM(views), SUM(visitors) FROM shop_visits
 WHERE (? = 0 OR tenant_id = ?) AND day >= ? GROUP BY day`, tenantID, tenantID, fromDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]int{}
	for rows.Next() {
		var day string
		var v [2]int
		if err := rows.Scan(&day, &v[0], &v[1]); err != nil {
			return nil, err
		}
		out[day] = v
	}
	return out, rows.Err()
}

// POST /market/shops/:slug/visit {visitor} → 204
func (m *Module) handleShopVisit(c *gin.Context) {
	ctx := c.Request.Context()
	shop, err := m.cfg.Market.Service().PublicShop(ctx, c.Param("slug"))
	if err != nil {
		writeErr(c, mapErr(err))
		return
	}
	var in struct {
		Visitor string `json:"visitor"`
	}
	_ = c.ShouldBindJSON(&in) // 没有 body 也照样记
	visitor := strings.TrimSpace(in.Visitor)
	if len(visitor) < 8 || len(visitor) > 64 {
		visitor = "ip:" + c.ClientIP() + "|" + c.Request.UserAgent()
	}
	if _, err := m.Service().RecordVisit(ctx, shop, "v:"+visitor); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
