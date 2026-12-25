package boost

import (
	"context"
	"time"

	"gameplatform/internal/ledger"
)

// 运营看板：最近 N 天（按北京时间切日，含今天）的订单、成交额、退款、抽佣，加上当前待办。
// 平台看全平台；商家看自己（多了到手收入和打手排行，抽佣是被平台抽走的部分）。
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
	IncomeCents     int64  `json:"income_cents"` // 商家看板才有：订单完成后扣掉抽佣进可提现的钱
	Views           int    `json:"views"`        // 店铺页浏览数
	Visitors        int    `json:"visitors"`     // 店铺页访客数（同一访客同一店铺一天算一个）
}

type DashboardTotals struct {
	Orders            int   `json:"orders"`
	GMVCents          int64 `json:"gmv_cents"`
	RefundCents       int64 `json:"refund_cents"`
	CommissionCents   int64 `json:"commission_cents"`
	IncomeCents       int64 `json:"income_cents"`
	Buyers            int   `json:"buyers"`    // 下单付款的买家数（去重）
	Completed         int   `json:"completed"` // 期间完成的订单
	WithdrawPaidCents int64 `json:"withdraw_paid_cents"`
	WithdrawPaidCount int   `json:"withdraw_paid_count"`
	Views             int   `json:"views"`
	Visitors          int   `json:"visitors"` // 每天的访客数相加
}

type DashboardTenant struct {
	TenantID uint64 `json:"tenant_id"`
	Name     string `json:"name"`
	Orders   int    `json:"orders"`
	GMVCents int64  `json:"gmv_cents"`
}

// DashboardBooster 是商家看板里的打手排行：期间完成的订单数和实收金额（扣掉退款）。
type DashboardBooster struct {
	BoosterID   uint64 `json:"booster_id"`
	Nickname    string `json:"nickname"`
	Completed   int    `json:"completed"`
	AmountCents int64  `json:"amount_cents"`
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
	Days        int                `json:"days"`
	From        string             `json:"from"` // 起始日期（北京时间）
	To          string             `json:"to"`   // 今天
	Totals      DashboardTotals    `json:"totals"`
	Daily       []DashboardDay     `json:"daily"`
	TopTenants  []DashboardTenant  `json:"top_tenants"`  // 平台看板：成交额前 10 的商家
	TopBoosters []DashboardBooster `json:"top_boosters"` // 商家看板：完成单数前 10 的打手
	Todo        DashboardTodo      `json:"todo"`
}

// Dashboard 统计最近 days 天，含今天。tenantID 为 0 是全平台，否则只看这个商家。
func (s *Service) Dashboard(ctx context.Context, days int, tenantID uint64) (Dashboard, error) {
	now := s.m.now()
	today := now.In(ledger.CST)
	start := time.Date(today.Year(), today.Month(), today.Day()-days+1, 0, 0, 0, 0, ledger.CST)
	from := start.UTC()

	d := Dashboard{Days: days, From: start.Format(time.DateOnly), To: today.Format(time.DateOnly), TopTenants: []DashboardTenant{},
		TopBoosters: []DashboardBooster{}}
	// 只看一个商家时，所有订单查询都加上这个条件
	scope, scopeArgs := "TRUE", []any{}
	if tenantID != 0 {
		scope, scopeArgs = "tenant_id = ?", []any{tenantID}
	}
	with := func(args ...any) []any { return append(append([]any{}, scopeArgs...), args...) }
	byDate := map[string]*DashboardDay{}
	for i := range days {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		d.Daily = append(d.Daily, DashboardDay{Date: date})
	}
	for i := range d.Daily {
		byDate[d.Daily[i].Date] = &d.Daily[i]
	}

	rows, err := s.db.QueryContext(ctx, `SELECT `+ledger.DayOf("paid_at")+` AS d, COUNT(*), SUM(amount_cents)
		FROM boost_orders WHERE `+scope+` AND paid_at >= ? GROUP BY d`, with(from)...)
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

	st, err := s.ledger().Stats(ctx, tenantID, from)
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
	for date, v := range st.IncomeDaily {
		if day := byDate[date]; day != nil {
			day.IncomeCents = v
		}
	}
	visits, err := s.visitsDaily(ctx, tenantID, d.From)
	if err != nil {
		return d, err
	}
	for date, v := range visits {
		if day := byDate[date]; day != nil {
			day.Views, day.Visitors = v[0], v[1]
		}
	}
	for _, day := range d.Daily {
		d.Totals.Views += day.Views
		d.Totals.Visitors += day.Visitors
		d.Totals.Orders += day.Orders
		d.Totals.GMVCents += day.GMVCents
		d.Totals.RefundCents += day.RefundCents
		d.Totals.CommissionCents += day.CommissionCents
		d.Totals.IncomeCents += day.IncomeCents
	}
	d.Totals.WithdrawPaidCents, d.Totals.WithdrawPaidCount = st.WithdrawPaidCents, st.WithdrawPaidCount
	d.Todo.WithdrawalsPending, d.Todo.WithdrawalsPaying = st.WithdrawPending, st.WithdrawPaying

	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT buyer_id) FROM boost_orders WHERE `+scope+` AND paid_at >= ?`, with(from)...).
		Scan(&d.Totals.Buyers); err != nil {
		return d, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM boost_orders WHERE `+scope+` AND status = ? AND finished_at >= ?`,
		with(StatusCompleted, from)...).Scan(&d.Totals.Completed); err != nil {
		return d, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(status = ?), 0), COALESCE(SUM(status = ?), 0),
		COALESCE(SUM(status = ? AND deadline_at < ?), 0)
		FROM boost_orders WHERE `+scope+` AND status IN (?, ?, ?)`,
		append([]any{StatusDisputed, StatusWaiting, StatusInProgress, now}, with(StatusDisputed, StatusWaiting, StatusInProgress)...)...).
		Scan(&d.Todo.Disputed, &d.Todo.Waiting, &d.Todo.Overdue); err != nil {
		return d, err
	}

	if tenantID != 0 {
		return d, s.topBoosters(ctx, &d, tenantID, from)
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

func (s *Service) topBoosters(ctx context.Context, d *Dashboard, tenantID uint64, from time.Time) error {
	rows, err := s.db.QueryContext(ctx, `SELECT b.booster_id, bs.nickname, COUNT(*), SUM(b.amount_cents - b.refunded_cents) AS amount
		FROM boost_orders b JOIN boosters bs ON bs.id = b.booster_id
		WHERE b.tenant_id = ? AND b.status = ? AND b.finished_at >= ?
		GROUP BY b.booster_id, bs.nickname ORDER BY COUNT(*) DESC, amount DESC, b.booster_id LIMIT 10`, tenantID, StatusCompleted, from)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b DashboardBooster
		if err := rows.Scan(&b.BoosterID, &b.Nickname, &b.Completed, &b.AmountCents); err != nil {
			return err
		}
		d.TopBoosters = append(d.TopBoosters, b)
	}
	return rows.Err()
}
