package boost

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// 订单列表都按 id 倒序翻页：带上一页最后一条的 id（before_id）取下一页。
// 状态筛选和搜索在服务器上做，翻到多早的订单都能查到。

const (
	defaultPageSize = 30
	maxPageSize     = 100
)

// ListQuery 是订单列表的筛选和翻页参数。
type ListQuery struct {
	Statuses []string // 为空表示全部；可以传多个，例如“进行中”= waiting + in_progress
	Keyword  string   // 订单号或店铺名，包含即可
	Kind     string   // 业务：boost / companion / rental / sale，为空表示全部
	TenantID uint64   // 只给平台后台用，0 表示全部商家
	BeforeID uint64
	Limit    int
}

// OrderPage 是一页订单。Counts 是这个范围内各状态的订单数（受业务筛选影响，不受状态筛选、搜索和翻页影响），给标签页上显示数量。
type OrderPage struct {
	Items   []Order        `json:"items"`
	HasMore bool           `json:"has_more"`
	Counts  map[string]int `json:"counts"`
}

var listStatuses = map[string]bool{
	StatusPendingPayment: true, StatusWaiting: true, StatusInProgress: true, StatusDelivered: true, StatusCompleted: true,
	StatusDisputed: true, StatusRefunding: true, StatusRefunded: true, StatusClosed: true,
}

// 列表里的状态：未支付但支付单已关闭的显示为已关闭（和 orderSelect 一致）
const shownStatus = `IF(b.status = 'pending_payment' AND p.status = 'closed', 'closed', b.status)`

// parseListQuery 从 status（逗号分隔）、keyword、kind、before_id、limit 读参数。
func parseListQuery(c *gin.Context) (ListQuery, error) {
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Kind: c.Query("kind")}
	if q.Kind != "" && !slices.Contains(allKinds, q.Kind) {
		return q, invalid("不认识的业务类型 " + q.Kind)
	}
	for _, s := range strings.Split(c.Query("status"), ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if !listStatuses[s] {
			return q, invalid("不认识的订单状态 " + s)
		}
		q.Statuses = append(q.Statuses, s)
	}
	if len([]rune(q.Keyword)) > 64 {
		return q, invalid("搜索词太长")
	}
	if v := c.Query("before_id"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return q, invalid("before_id 不对")
		}
		q.BeforeID = n
	}
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return q, invalid("limit 不对")
		}
		q.Limit = n
	}
	return q, nil
}

// likeArg 把搜索词转成 LIKE 的参数，% 和 _ 按字面匹配。
func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

// page 在 scope（例如 b.buyer_id = ?）范围内按 q 取一页订单。
func (s *Service) page(ctx context.Context, scope string, scopeArgs []any, q ListQuery) (OrderPage, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}
	limit = min(limit, maxPageSize)

	where := "WHERE " + scope
	args := append([]any{}, scopeArgs...)
	if q.TenantID != 0 {
		where += " AND b.tenant_id = ?"
		args = append(args, q.TenantID)
	}
	if q.Kind != "" {
		where += " AND b.kind = ?"
		args = append(args, q.Kind)
	}
	if len(q.Statuses) > 0 {
		where += " AND " + shownStatus + " IN (?" + strings.Repeat(", ?", len(q.Statuses)-1) + ")"
		for _, st := range q.Statuses {
			args = append(args, st)
		}
	}
	if q.Keyword != "" {
		where += " AND (b.order_no LIKE ? OR s.name LIKE ?)"
		args = append(args, likeArg(q.Keyword), likeArg(q.Keyword))
	}
	if q.BeforeID != 0 {
		where += " AND b.id < ?"
		args = append(args, q.BeforeID)
	}
	items, err := s.listOrders(ctx, where+fmt.Sprintf(" ORDER BY b.id DESC LIMIT %d", limit+1), args...)
	if err != nil {
		return OrderPage{}, err
	}
	pg := OrderPage{Items: items, Counts: map[string]int{}}
	if len(items) > limit {
		pg.Items, pg.HasMore = items[:limit], true
	}

	countWhere, countArgs := "WHERE "+scope, append([]any{}, scopeArgs...)
	if q.TenantID != 0 {
		countWhere += " AND b.tenant_id = ?"
		countArgs = append(countArgs, q.TenantID)
	}
	// 选了业务时，标签页上的数量也只算这个业务
	if q.Kind != "" {
		countWhere += " AND b.kind = ?"
		countArgs = append(countArgs, q.Kind)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+shownStatus+` AS st, COUNT(*)
		FROM boost_orders b JOIN payment_orders p ON p.order_no = b.order_no `+countWhere+` GROUP BY st`, countArgs...)
	if err != nil {
		return OrderPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return OrderPage{}, err
		}
		pg.Counts[st] = n
	}
	return pg, rows.Err()
}
