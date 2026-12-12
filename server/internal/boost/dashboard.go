package boost

import (
	"context"
	"time"

	"gameplatform/internal/ledger"
)

// 平台运营看板：最近 N 天（按北京时间切日，含今天）的订单、成交额、退款、抽佣，加上当前待办。
//
// 订单和成交额按付款时间算（只算付过款的）；退款、抽佣按记账时间算，取自账本；
// 完成单数按完成时间算；提现按打款完成时间算。

// DashboardDays 是看板能选的天数。
var DashboardDays = []int{7, 30, 90}

type DashboardDay struct {
	Date            string `json:"date"`
	Orders          int    `json:"orders"`
	GMVCents        int64  `json:"gmv_cents"`
	RefundCents     int64  `json:"refund_cents"`
	CommissionCents int64  `json:"commission_cents"`
}

type DashboardTotals struct {
	Orders            int   `json:"orders"`
	GMVCents          int64 `json:"gmv_cents"`
	RefundCents       int64 `json:"refund_cents"`
	CommissionCents   int64 `json:"commission_cents"`
	Buyers            int   `json:"buyers"`    // 下单付款的买家数（去重）
	Completed         int   `json:"completed"` // 期间完成的订单
	WithdrawPaidCents int64 `json:"withdraw_paid_cents"`
	WithdrawPaidCount int   `json:"withdraw_paid_count"`
}

type DashboardTenant struct {
	TenantID uint64 `json:"tenant_id"`
	Name     string `json:"name"`
	Orders   int    `json:"orders"`
	GMVCents int64  `json:"gmv_cents"`
}

// DashboardTodo 是当前要处理的事，不受天数影响。
type DashboardTodo struct {
	Disputed           int `json:"disputed"`            // 申诉中，等平台裁定
	Waiting            int `json:"waiting"`             // 已付款没人接单
	Overdue            int `json:"overdue"`             // 代练中且已过承诺时间
	WithdrawalsPending int `json:"withdrawals_pending"` // 提现待审核
	WithdrawalsPaying  int `json:"withdrawals_paying"`  // 提现渠道打款中
}

type Dashboard struct {
	Days       int               `json:"days"`
	From       string            `json:"from"` // 起始日期（北京时间）
	To         string            `json:"to"`   // 今天
	Totals     DashboardTotals   `json:"totals"`
	Daily      []DashboardDay    `json:"daily"`
	TopTenants []DashboardTenant `json:"top_tenants"`
	Todo       DashboardTodo     `json:"todo"`
}

// Dashboard 统计最近 days 天，含今天。
func (s *Service) Dashboard(ctx context.Context, days int) (Dashboard, error) {
	now := s.m.now()
	today := now.In(ledger.CST)
	start := time.Date(today.Year(), today.Month(), today.Day()-days+1, 0, 0, 0, 0, ledger.CST)
	from := start.UTC()

	d := Dashboard{Days: days, From: start.Format(time.DateOnly), To: today.Format(time.DateOnly), TopTenants: []DashboardTenant{}}
	byDate := map[string]*DashboardDay{}
	for i := range days {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		d.Daily = append(d.Daily, DashboardDay{Date: date})
	}
	for i := range d.Daily {
		byDate[d.Daily[i].Date] = &d.Daily[i]
	}

	rows, err := s.db.QueryContext(ctx, `SELECT `+ledger.DayOf("paid_at")+` AS d, COUNT(*), SUM(amount_cents)
		FROM boost_orders WHERE paid_at >= ? GROUP BY d`, from)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var date string
		var n int
		var gmv int64
		if err := rows.Scan(&date, &n, &gmv); err != nil {
			rows.Close()
			return d, err
		}
		if day := byDate[date]; day != nil {
			day.Orders, day.GMVCents = n, gmv
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}

	st, err := s.ledger().Stats(ctx, from)
	if err != nil {
		return d, err
	}
	for date, v := range st.RefundDaily {
		if day := byDate[date]; day != nil {
			day.RefundCents = v
		}
	}
	for date, v := range st.CommissionDaily {
		if day := byDate[date]; day != nil {
			day.CommissionCents = v
		}
	}
	for _, day := range d.Daily {
		d.Totals.Orders += day.Orders
		d.Totals.GMVCents += day.GMVCents
		d.Totals.RefundCents += day.RefundCents
		d.Totals.CommissionCents += day.CommissionCents
	}
	d.Totals.WithdrawPaidCents, d.Totals.WithdrawPaidCount = st.WithdrawPaidCents, st.WithdrawPaidCount
	d.Todo.WithdrawalsPending, d.Todo.WithdrawalsPaying = st.WithdrawPending, st.WithdrawPaying

	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT buyer_id) FROM boost_orders WHERE paid_at >= ?`, from).
		Scan(&d.Totals.Buyers); err != nil {
		return d, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM boost_orders WHERE status = ? AND finished_at >= ?`,
		StatusCompleted, from).Scan(&d.Totals.Completed); err != nil {
		return d, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(status = ?), 0), COALESCE(SUM(status = ?), 0),
		COALESCE(SUM(status = ? AND deadline_at < ?), 0)
		FROM boost_orders WHERE status IN (?, ?, ?)`,
		StatusDisputed, StatusWaiting, StatusInProgress, now, StatusDisputed, StatusWaiting, StatusInProgress).
		Scan(&d.Todo.Disputed, &d.Todo.Waiting, &d.Todo.Overdue); err != nil {
		return d, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT b.tenant_id, t.name, COUNT(*), SUM(b.amount_cents) AS gmv
		FROM boost_orders b JOIN tenants t ON t.id = b.tenant_id
		WHERE b.paid_at >= ? GROUP BY b.tenant_id, t.name ORDER BY gmv DESC, b.tenant_id LIMIT 10`, from)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var t DashboardTenant
		if err := rows.Scan(&t.TenantID, &t.Name, &t.Orders, &t.GMVCents); err != nil {
			return d, err
		}
		d.TopTenants = append(d.TopTenants, t)
	}
	return d, rows.Err()
}
