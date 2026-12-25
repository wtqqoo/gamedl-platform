package boost

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/xuri/excelize/v2"

	"gameplatform/internal/ledger"
)

// 对账表：按北京时间的日期范围导出 Excel。商家导出自己的，平台导出全部（可以只看一个商家）。
//
//	商家：汇总、订单、资金流水、提现
//	平台：汇总、商家汇总、订单、提现
//
// 订单按付款时间算进期间；到手收入、抽佣、退款按记账时间算（订单 11 月付款 12 月完成，收入算 12 月）。

const (
	// ExportMaxDays 是一次能导出的最长天数。
	ExportMaxDays = 366
	// ExportMaxRows 是订单或流水一张表最多的行数，超过要缩短时间范围。
	ExportMaxRows = 100000
)

// ExportRange 是 [From, To) 的 UTC 时间，From、To 对应北京时间的 0 点。
type ExportRange struct {
	From, To   time.Time
	FromDay    string // 2006-01-02，北京时间，含
	ToDay      string // 含
	TenantID   uint64 // 0 是全平台
	TenantName string
}

// ParseExportRange 解析北京时间的起止日期（都含）。
func ParseExportRange(fromDay, toDay string) (ExportRange, error) {
	f, err1 := time.ParseInLocation(time.DateOnly, fromDay, ledger.CST)
	t, err2 := time.ParseInLocation(time.DateOnly, toDay, ledger.CST)
	if err1 != nil || err2 != nil {
		return ExportRange{}, fmt.Errorf("%w: 日期格式是 2006-01-02", ErrInvalid)
	}
	if t.Before(f) {
		return ExportRange{}, fmt.Errorf("%w: 结束日期不能早于开始日期", ErrInvalid)
	}
	if t.Sub(f) >= ExportMaxDays*24*time.Hour {
		return ExportRange{}, fmt.Errorf("%w: 一次最多导出 %d 天", ErrInvalid, ExportMaxDays)
	}
	return ExportRange{From: f.UTC(), To: t.AddDate(0, 0, 1).UTC(), FromDay: fromDay, ToDay: toDay}, nil
}

// ExportFilename 是下载时的文件名。
func (r ExportRange) Filename() string {
	who := "平台"
	if r.TenantID != 0 {
		who = r.TenantName
	}
	return fmt.Sprintf("对账表_%s_%s至%s.xlsx", who, r.FromDay, r.ToDay)
}

var (
	ledgerKind = map[string]string{
		"paid": "买家付款", "refund": "退款", "settle": "订单结算",
		"withdraw_request": "申请提现", "withdraw_paid": "提现到账", "withdraw_rejected": "提现驳回",
	}
	bucketName = map[string]string{
		ledger.Pending: "冻结中", ledger.Available: "可提现", ledger.Withdrawing: "提现中",
		ledger.Clearing: "平台收款", ledger.Commission: "抽佣收入",
	}
	orderStatus = map[string]string{
		StatusPendingPayment: "待支付", StatusWaiting: "待接单", StatusInProgress: "进行中", StatusDelivered: "待验收",
		StatusCompleted: "已完成", StatusDisputed: "申诉中", StatusRefunding: "退款中", StatusRefunded: "已退款",
	}
	withdrawStatus = map[string]string{
		ledger.WithdrawPending: "审核中", ledger.WithdrawPaying: "打款中", ledger.WithdrawPaid: "已到账", ledger.WithdrawRejected: "已驳回",
	}
	payeeChannel = map[string]string{ledger.PayeeAlipay: "支付宝", ledger.PayeeBank: "银行卡"}
)

func label(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return k
}

// ---------- 写表 ----------

type book struct {
	f              *excelize.File
	head, money    int
	moneyB, normal int
}

func newBook() (*book, error) {
	f := excelize.NewFile()
	b := &book{f: f}
	var err error
	if b.head, err = f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F2F3F5"}}}); err != nil {
		return nil, err
	}
	// 金额：元，两位小数，千分位
	if b.money, err = f.NewStyle(&excelize.Style{CustomNumFmt: ptr("#,##0.00")}); err != nil {
		return nil, err
	}
	if b.moneyB, err = f.NewStyle(&excelize.Style{CustomNumFmt: ptr("#,##0.00"), Font: &excelize.Font{Bold: true}}); err != nil {
		return nil, err
	}
	if b.normal, err = f.NewStyle(&excelize.Style{}); err != nil {
		return nil, err
	}
	return b, nil
}

func ptr[T any](v T) *T { return &v }

// col 是一列：表头、宽度、是否金额（分，写成元）。
type col struct {
	name  string
	width float64
	money bool
}

type sheet struct {
	b    *book
	sw   *excelize.StreamWriter
	cols []col
	row  int
}

func (b *book) sheet(name string, cols []col) (*sheet, error) {
	if _, err := b.f.NewSheet(name); err != nil {
		return nil, err
	}
	sw, err := b.f.NewStreamWriter(name)
	if err != nil {
		return nil, err
	}
	for i, c := range cols {
		if err := sw.SetColWidth(i+1, i+1, c.width); err != nil {
			return nil, err
		}
	}
	if err := sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	s := &sheet{b: b, sw: sw, cols: cols}
	head := make([]any, len(cols))
	for i, c := range cols {
		head[i] = excelize.Cell{StyleID: b.head, Value: c.name}
	}
	return s, s.raw(head)
}

func (s *sheet) raw(cells []any) error {
	s.row++
	cell, _ := excelize.CoordinatesToCellName(1, s.row)
	return s.sw.SetRow(cell, cells)
}

// add 写一行；金额列传 int64 分。
func (s *sheet) add(vals ...any) error {
	cells := make([]any, len(vals))
	for i, v := range vals {
		if i < len(s.cols) && s.cols[i].money {
			if c, ok := v.(int64); ok {
				cells[i] = excelize.Cell{StyleID: s.b.money, Value: float64(c) / 100}
				continue
			}
		}
		cells[i] = v
	}
	return s.raw(cells)
}

func (s *sheet) done() error { return s.sw.Flush() }

func bj(t time.Time) string { return t.In(ledger.CST).Format("2006-01-02 15:04:05") }

func bjNull(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return bj(t.Time)
}

// ---------- 数据 ----------

// money 是一个商家在期间内的资金数字（按记账时间）。
type money struct {
	income, commission, refund int64
}

// periodMoney 汇总期间内商家账户的结算和退款；tenantID 为 0 是所有商家，按商家分开。
func (s *Service) periodMoney(ctx context.Context, r ExportRange) (map[uint64]*money, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.owner_id, t.kind, a.bucket, SUM(e.delta_cents)
FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id JOIN ledger_txns t ON t.id = e.txn_id
WHERE a.owner_type = ? AND (? = 0 OR a.owner_id = ?) AND t.kind IN ('settle', 'refund') AND e.created_at >= ? AND e.created_at < ?
GROUP BY a.owner_id, t.kind, a.bucket`, ledger.OwnerTenant, r.TenantID, r.TenantID, r.From, r.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uint64]*money{}
	gross := map[uint64]int64{}
	for rows.Next() {
		var tid uint64
		var kind, bucket string
		var v int64
		if err := rows.Scan(&tid, &kind, &bucket, &v); err != nil {
			return nil, err
		}
		m := out[tid]
		if m == nil {
			m = &money{}
			out[tid] = m
		}
		switch {
		case kind == "settle" && bucket == ledger.Available:
			m.income += v
		case kind == "settle" && bucket == ledger.Pending:
			gross[tid] -= v
		case kind == "refund" && bucket == ledger.Pending:
			m.refund -= v
		}
	}
	for tid, g := range gross {
		out[tid].commission = g - out[tid].income
	}
	return out, rows.Err()
}

// orderTotals 是期间内付款的订单数和金额，按商家分开。
func (s *Service) orderTotals(ctx context.Context, r ExportRange) (map[uint64][2]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tenant_id, COUNT(*), COALESCE(SUM(amount_cents), 0) FROM boost_orders
WHERE paid_at >= ? AND paid_at < ? AND (? = 0 OR tenant_id = ?) GROUP BY tenant_id`, r.From, r.To, r.TenantID, r.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uint64][2]int64{}
	for rows.Next() {
		var tid uint64
		var n, gmv int64
		if err := rows.Scan(&tid, &n, &gmv); err != nil {
			return nil, err
		}
		out[tid] = [2]int64{n, gmv}
	}
	return out, rows.Err()
}

// withdrawPaid 是期间内打款完成的提现，按商家分开。
func (s *Service) withdrawPaid(ctx context.Context, r ExportRange) (map[uint64][2]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tenant_id, COUNT(*), COALESCE(SUM(amount_cents), 0) FROM withdrawals
WHERE status = ? AND reviewed_at >= ? AND reviewed_at < ? AND (? = 0 OR tenant_id = ?) GROUP BY tenant_id`,
		ledger.WithdrawPaid, r.From, r.To, r.TenantID, r.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uint64][2]int64{}
	for rows.Next() {
		var tid uint64
		var n, v int64
		if err := rows.Scan(&tid, &n, &v); err != nil {
			return nil, err
		}
		out[tid] = [2]int64{n, v}
	}
	return out, rows.Err()
}

// balancesAt 是商家三个账户在 at 时刻的余额。
func (s *Service) balancesAt(ctx context.Context, tenantID uint64, at time.Time) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.bucket, COALESCE((SELECT e.balance_after FROM ledger_entries e
 WHERE e.account_id = a.id AND e.created_at < ? ORDER BY e.id DESC LIMIT 1), 0)
FROM ledger_accounts a WHERE a.owner_type = ? AND a.owner_id = ?`, at, ledger.OwnerTenant, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var b string
		var v int64
		if err := rows.Scan(&b, &v); err != nil {
			return nil, err
		}
		out[b] = v
	}
	return out, rows.Err()
}

func (s *Service) count(ctx context.Context, q string, args ...any) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

var errTooMany = fmt.Errorf("%w: 这段时间的数据超过 %d 行，请缩短时间范围分几次导出", ErrInvalid, ExportMaxRows)

// Export 生成对账表写到 w。数据超过 ExportMaxRows 行时在写出任何内容前返回 ErrInvalid。
func (s *Service) Export(ctx context.Context, r ExportRange, w io.Writer) error {
	n, err := s.count(ctx, `SELECT COUNT(*) FROM boost_orders WHERE paid_at >= ? AND paid_at < ? AND (? = 0 OR tenant_id = ?)`, r.From, r.To, r.TenantID, r.TenantID)
	if err != nil {
		return err
	}
	if n > ExportMaxRows {
		return errTooMany
	}
	if r.TenantID != 0 {
		n, err = s.count(ctx, `SELECT COUNT(*) FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id
WHERE a.owner_type = ? AND a.owner_id = ? AND e.created_at >= ? AND e.created_at < ?`, ledger.OwnerTenant, r.TenantID, r.From, r.To)
		if err != nil {
			return err
		}
		if n > ExportMaxRows {
			return errTooMany
		}
	}

	b, err := newBook()
	if err != nil {
		return err
	}
	defer b.f.Close()
	if r.TenantID != 0 {
		err = s.exportTenantSummary(ctx, b, r)
	} else {
		err = s.exportPlatformSummary(ctx, b, r)
	}
	if err == nil {
		err = s.exportOrders(ctx, b, r)
	}
	if err == nil && r.TenantID != 0 {
		err = s.exportEntries(ctx, b, r)
	}
	if err == nil {
		err = s.exportWithdrawals(ctx, b, r)
	}
	if err != nil {
		return err
	}
	b.f.DeleteSheet("Sheet1")
	b.f.SetActiveSheet(0)
	return b.f.Write(w)
}

// summary 写汇总表：两列，项目和数值，最后是说明。
func (b *book) summary(rows [][]any, notes []string) error {
	s, err := b.sheet("汇总", []col{{"项目", 22, false}, {"数值", 20, false}, {"说明", 60, false}})
	if err != nil {
		return err
	}
	// 每行是 {项目, 数值} 或 {项目, 数值, "money" 或 "", 说明}；money 的数值是分
	for _, r := range rows {
		cells := []any{r[0], r[1], ""}
		if len(r) > 3 {
			cells[2] = r[3]
		}
		if v, ok := r[1].(int64); ok && len(r) > 2 && r[2] == "money" {
			cells[1] = excelize.Cell{StyleID: b.moneyB, Value: float64(v) / 100}
		}
		if err := s.raw(cells); err != nil {
			return err
		}
	}
	if err := s.raw([]any{}); err != nil {
		return err
	}
	for _, n := range notes {
		if err := s.raw([]any{n}); err != nil {
			return err
		}
	}
	return s.done()
}

func (s *Service) exportTenantSummary(ctx context.Context, b *book, r ExportRange) error {
	mon, err := s.periodMoney(ctx, r)
	if err != nil {
		return err
	}
	ord, err := s.orderTotals(ctx, r)
	if err != nil {
		return err
	}
	wd, err := s.withdrawPaid(ctx, r)
	if err != nil {
		return err
	}
	open, err := s.balancesAt(ctx, r.TenantID, r.From)
	if err != nil {
		return err
	}
	end := r.To
	if now := s.m.now(); now.Before(end) {
		end = now
	}
	closing, err := s.balancesAt(ctx, r.TenantID, end)
	if err != nil {
		return err
	}
	m := mon[r.TenantID]
	if m == nil {
		m = &money{}
	}
	o, w := ord[r.TenantID], wd[r.TenantID]
	return b.summary([][]any{
		{"商家", r.TenantName},
		{"期间", r.FromDay + " 至 " + r.ToDay + "（北京时间）"},
		{"导出时间", bj(s.m.now())},
		{"付款订单", o[0], "", "期间内付款的订单数"},
		{"成交额", o[1], "money", "期间内付款订单的金额"},
		{"订单结算", m.income + m.commission, "money", "期间内完成的订单，扣掉退款后的金额"},
		{"平台抽佣", m.commission, "money", "从订单结算里扣除"},
		{"到手收入", m.income, "money", "订单结算减去抽佣，进入可提现余额"},
		{"退款", m.refund, "money", "期间内退给买家的金额"},
		{"提现到账笔数", w[0]},
		{"提现到账", w[1], "money"},
		{"期初余额：冻结中", open[ledger.Pending], "money", "买家已付款、订单还没完成的钱"},
		{"期初余额：可提现", open[ledger.Available], "money"},
		{"期初余额：提现中", open[ledger.Withdrawing], "money"},
		{"期末余额：冻结中", closing[ledger.Pending], "money", "期间还没结束时是导出时的余额"},
		{"期末余额：可提现", closing[ledger.Available], "money"},
		{"期末余额：提现中", closing[ledger.Withdrawing], "money"},
	}, []string{
		"说明：金额单位是元。订单按付款时间算进期间；结算、抽佣、退款、提现按记账时间算，所以 11 月付款 12 月完成的订单，收入算在 12 月。",
		"每个账户：期初余额 + 资金流水里这个账户的变动合计 = 期末余额。",
	})
}

func (s *Service) exportPlatformSummary(ctx context.Context, b *book, r ExportRange) error {
	mon, err := s.periodMoney(ctx, r)
	if err != nil {
		return err
	}
	ord, err := s.orderTotals(ctx, r)
	if err != nil {
		return err
	}
	wd, err := s.withdrawPaid(ctx, r)
	if err != nil {
		return err
	}
	var t money
	var orders, gmv, wn, wv int64
	ids := map[uint64]bool{}
	for id, m := range mon {
		ids[id] = true
		t.income += m.income
		t.commission += m.commission
		t.refund += m.refund
	}
	for id, o := range ord {
		ids[id] = true
		orders += o[0]
		gmv += o[1]
	}
	for id, w := range wd {
		ids[id] = true
		wn += w[0]
		wv += w[1]
	}
	if err := b.summary([][]any{
		{"期间", r.FromDay + " 至 " + r.ToDay + "（北京时间）"},
		{"导出时间", bj(s.m.now())},
		{"付款订单", orders, "", "期间内付款的订单数"},
		{"成交额", gmv, "money", "期间内付款订单的金额"},
		{"抽佣收入", t.commission, "money", "期间内完成订单的抽佣"},
		{"商家到手", t.income, "money", "订单结算减去抽佣，进入商家可提现余额"},
		{"退款", t.refund, "money", "期间内退给买家的金额"},
		{"提现打款笔数", wn},
		{"提现打款", wv, "money"},
	}, []string{
		"说明：金额单位是元。订单按付款时间算进期间；结算、抽佣、退款、提现按记账时间算。各商家的数字见“商家汇总”。",
	}); err != nil {
		return err
	}

	// 商家汇总：期间内有数字的商家，按成交额排
	names, err := s.tenantNames(ctx)
	if err != nil {
		return err
	}
	type row struct {
		id uint64
		o  [2]int64
		m  money
		w  [2]int64
	}
	var list []row
	for id := range ids {
		rw := row{id: id, o: ord[id], w: wd[id]}
		if m := mon[id]; m != nil {
			rw.m = *m
		}
		list = append(list, rw)
	}
	slices.SortFunc(list, func(a, b row) int {
		if c := cmp.Compare(b.o[1], a.o[1]); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})
	sh, err := b.sheet("商家汇总", []col{{"商家", 24, false}, {"商家ID", 10, false}, {"付款订单", 10, false}, {"成交额", 14, true},
		{"平台抽佣", 14, true}, {"商家到手", 14, true}, {"退款", 14, true}, {"提现打款笔数", 12, false}, {"提现打款", 14, true}})
	if err != nil {
		return err
	}
	for _, rw := range list {
		if err := sh.add(names[rw.id], rw.id, rw.o[0], rw.o[1], rw.m.commission, rw.m.income, rw.m.refund, rw.w[0], rw.w[1]); err != nil {
			return err
		}
	}
	return sh.done()
}

func (s *Service) tenantNames(ctx context.Context) (map[uint64]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM tenants`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uint64]string{}
	for rows.Next() {
		var id uint64
		var n string
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// 订单结算拆分：从记账里取，和钱包一致
const settleOf = `(SELECT COALESCE(SUM(e.delta_cents), 0) FROM ledger_txns t JOIN ledger_entries e ON e.txn_id = t.id
 JOIN ledger_accounts a ON a.id = e.account_id WHERE t.ref_type = 'boost_order' AND t.ref_id = b.id AND t.kind = 'settle' AND a.bucket = '%s')`

func (s *Service) exportOrders(ctx context.Context, b *book, r ExportRange) error {
	platform := r.TenantID == 0
	cols := []col{{"订单号", 24, false}, {"付款时间", 20, false}}
	if platform {
		cols = append(cols, col{"商家", 20, false})
	}
	cols = append(cols, []col{{"店铺", 16, false}, {"游戏", 12, false}, {"业务", 8, false}, {"商品", 28, false}, {"区服", 10, false},
		{"起始段位", 10, false}, {"目标段位", 10, false}, {"时长（小时）", 10, false}, {"买家ID", 10, false}, {"打手", 12, false}, {"状态", 10, false}, {"订单金额", 12, true}, {"已退款", 12, true},
		{"抽佣比例", 10, false}, {"平台抽佣", 12, true}, {"商家到手", 12, true}, {"完成或退款时间", 20, false}}...)
	sh, err := b.sheet("订单", cols)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT b.order_no, b.paid_at, IFNULL(tn.name, ''), s.name, g.name, b.kind, b.title, b.server, b.from_rank, b.to_rank,
 b.steps, b.buyer_id, IFNULL(bs.nickname, ''), b.status, b.amount_cents, b.refunded_cents, b.commission_bps, `+fmt.Sprintf(settleOf, ledger.Commission)+`, `+
		fmt.Sprintf(settleOf, ledger.Available)+`, b.finished_at
FROM boost_orders b JOIN shops s ON s.id = b.shop_id JOIN games g ON g.id = b.game_id LEFT JOIN tenants tn ON tn.id = b.tenant_id
LEFT JOIN boosters bs ON bs.id = b.booster_id
WHERE b.paid_at >= ? AND b.paid_at < ? AND (? = 0 OR b.tenant_id = ?) ORDER BY b.paid_at, b.id`, r.From, r.To, r.TenantID, r.TenantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var no, tenant, shop, game, kind, title, server, from, to, booster, status string
		var steps int
		var paid time.Time
		var finished sql.NullTime
		var buyer uint64
		var amount, refunded, commission, income int64
		var bps int
		if err := rows.Scan(&no, &paid, &tenant, &shop, &game, &kind, &title, &server, &from, &to, &steps, &buyer, &booster, &status, &amount, &refunded, &bps,
			&commission, &income, &finished); err != nil {
			return err
		}
		vals := []any{no, bj(paid)}
		if platform {
			vals = append(vals, tenant)
		}
		var hours any = ""
		if kind != KindBoost && kind != KindSale {
			hours = steps
		}
		vals = append(vals, shop, game, KindName(kind), title, server, from, to, hours, buyer, booster, label(orderStatus, status), amount, refunded,
			fmt.Sprintf("%g%%", float64(bps)/100), commission, income, bjNull(finished))
		if err := sh.add(vals...); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return sh.done()
}

func (s *Service) exportEntries(ctx context.Context, b *book, r ExportRange) error {
	sh, err := b.sheet("资金流水", []col{{"时间", 20, false}, {"账户", 10, false}, {"类型", 12, false}, {"变动", 14, true},
		{"变动后余额", 14, true}, {"订单号或提现单", 24, false}, {"说明", 30, false}})
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.created_at, a.bucket, t.kind, e.delta_cents, e.balance_after, t.ref_type, t.ref_id, t.memo,
 CASE t.ref_type WHEN 'boost_order' THEN (SELECT order_no FROM boost_orders WHERE id = t.ref_id)
   WHEN 'payment_refund' THEN (SELECT o.order_no FROM payment_refunds rf JOIN payment_orders o ON o.id = rf.order_id WHERE rf.id = t.ref_id)
   ELSE '' END
FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id JOIN ledger_txns t ON t.id = e.txn_id
WHERE a.owner_type = ? AND a.owner_id = ? AND e.created_at >= ? AND e.created_at < ? ORDER BY e.id`,
		ledger.OwnerTenant, r.TenantID, r.From, r.To)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var at time.Time
		var bucket, kind, refType, memo string
		var ref sql.NullString
		var delta, after int64
		var refID uint64
		if err := rows.Scan(&at, &bucket, &kind, &delta, &after, &refType, &refID, &memo, &ref); err != nil {
			return err
		}
		refText := ref.String
		if refType == "withdrawal" {
			refText = fmt.Sprintf("提现单 %d", refID)
		}
		if err := sh.add(bj(at), label(bucketName, bucket), label(ledgerKind, kind), delta, after, refText, memo); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return sh.done()
}

func (s *Service) exportWithdrawals(ctx context.Context, b *book, r ExportRange) error {
	platform := r.TenantID == 0
	cols := []col{{"提现单", 10, false}, {"申请时间", 20, false}}
	if platform {
		cols = append(cols, col{"商家", 20, false})
	}
	cols = append(cols, []col{{"金额", 12, true}, {"状态", 10, false}, {"收款方式", 10, false}, {"收款人", 12, false}, {"收款账号", 24, false},
		{"处理时间", 20, false}, {"打款单号", 28, false}, {"申请备注", 20, false}, {"审核备注", 20, false}}...)
	sh, err := b.sheet("提现", cols)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT w.id, w.created_at, IFNULL(tn.name, ''), w.amount_cents, w.status, w.payee_channel, w.payee_name,
 w.payee_account, w.reviewed_at, w.external_ref, w.note, w.review_note
FROM withdrawals w LEFT JOIN tenants tn ON tn.id = w.tenant_id
WHERE w.created_at >= ? AND w.created_at < ? AND (? = 0 OR w.tenant_id = ?) ORDER BY w.id`, r.From, r.To, r.TenantID, r.TenantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uint64
		var at time.Time
		var reviewed sql.NullTime
		var tenant, status, channel, name, account, ext, note, rnote string
		var amount int64
		if err := rows.Scan(&id, &at, &tenant, &amount, &status, &channel, &name, &account, &reviewed, &ext, &note, &rnote); err != nil {
			return err
		}
		vals := []any{id, bj(at)}
		if platform {
			vals = append(vals, tenant)
		}
		vals = append(vals, amount, label(withdrawStatus, status), label(payeeChannel, channel), name, account, bjNull(reviewed), ext, note, rnote)
		if err := sh.add(vals...); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return sh.done()
}
