package boost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/ledger"
	"gameplatform/internal/notify"
)

// 打手收入和结算。只是店铺和打手之间的记账：平台照常把店铺到手收入打进店铺钱包，
// 店铺线下（微信、支付宝、银行卡）给打手打款后，在后台登记一笔结算。
//
//	店铺到手 = 实收（订单金额 - 已退款） - 平台抽佣（和分账一样四舍五入到分）
//	打手收入 = 店铺到手 × 接单时的分成比例，四舍五入到分
//
// 只有已完成的订单算收入；全额退款的订单没有收入。租号、卖号没有打手。

// ErrSettleChanged 表示店铺看到的待结算金额和结算时算出来的不一样（期间有订单完成），要刷新后再结算。
var ErrSettleChanged = errors.New("boost: unsettled amount changed")

// EarningOf 返回店铺到手和打手收入。
func EarningOf(amount, refunded int64, commissionBps, shareBps int) (income, earning int64) {
	net := amount - refunded
	if net <= 0 {
		return 0, 0
	}
	income = net - ledger.CommissionOf(net, commissionBps)
	return income, (income*int64(shareBps) + 5000) / 10000
}

// EarningOrder 是打手完成的一笔订单和这单的收入。
type EarningOrder struct {
	ID            uint64     `json:"id"`
	OrderNo       string     `json:"order_no"`
	Kind          string     `json:"kind"`
	Title         string     `json:"title"`
	AmountCents   int64      `json:"amount_cents"`  // 实收（扣掉退款）
	IncomeCents   int64      `json:"income_cents"`  // 店铺到手（再扣平台抽佣）
	ShareBps      int        `json:"share_bps"`     // 接单时的分成比例
	EarningCents  int64      `json:"earning_cents"` // 打手收入
	SettlementID  uint64     `json:"settlement_id"` // 0 表示还没结算
	FinishedAt    *time.Time `json:"finished_at"`
	BoosterID     uint64     `json:"booster_id"`
	commissionBps int
}

// BoosterEarning 是商家后台里一个打手的收入汇总。
type BoosterEarning struct {
	BoosterID       uint64     `json:"booster_id"`
	Nickname        string     `json:"nickname"`
	Status          string     `json:"status"`
	ShareBps        int        `json:"share_bps"` // 现在的比例，以后接的单按它算
	UnsettledOrders int        `json:"unsettled_orders"`
	UnsettledCents  int64      `json:"unsettled_cents"`
	SettledCents    int64      `json:"settled_cents"`
	LastSettledAt   *time.Time `json:"last_settled_at"`
}

// Settlement 是店铺给打手的一笔结算。
type Settlement struct {
	ID          uint64    `json:"id"`
	BoosterID   uint64    `json:"booster_id"`
	Nickname    string    `json:"nickname"`
	OrderCount  int       `json:"order_count"`
	AmountCents int64     `json:"amount_cents"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

const earningCols = `b.id, b.order_no, b.kind, b.title, b.amount_cents, b.refunded_cents, b.commission_bps, b.booster_share_bps,
 IFNULL(b.booster_settlement_id, 0), b.finished_at, b.booster_id`

func scanEarnings(rows *sql.Rows) ([]EarningOrder, error) {
	defer rows.Close()
	out := []EarningOrder{}
	for rows.Next() {
		var e EarningOrder
		var refunded int64
		var fin sql.NullTime
		if err := rows.Scan(&e.ID, &e.OrderNo, &e.Kind, &e.Title, &e.AmountCents, &refunded, &e.commissionBps, &e.ShareBps,
			&e.SettlementID, &fin, &e.BoosterID); err != nil {
			return nil, err
		}
		e.IncomeCents, e.EarningCents = EarningOf(e.AmountCents, refunded, e.commissionBps, e.ShareBps)
		e.AmountCents -= refunded
		e.FinishedAt = timePtr(fin)
		out = append(out, e)
	}
	return out, rows.Err()
}

// unsettledWhere 是待结算的订单：已完成、有打手、没结算。
const unsettledWhere = `b.status = 'completed' AND b.booster_id IS NOT NULL AND b.booster_settlement_id IS NULL`

// TenantEarnings 列出租户每个打手的待结算和已结算金额。
func (s *Service) TenantEarnings(ctx context.Context, tenantID uint64) ([]BoosterEarning, error) {
	bs, err := s.m.cfg.Market.Service().ListBoosters(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]BoosterEarning, 0, len(bs))
	idx := map[uint64]int{}
	for i, b := range bs {
		idx[b.ID] = i
		out = append(out, BoosterEarning{BoosterID: b.ID, Nickname: b.Nickname, Status: b.Status, ShareBps: b.ShareBps})
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+earningCols+` FROM boost_orders b WHERE b.tenant_id = ? AND `+unsettledWhere, tenantID)
	if err != nil {
		return nil, err
	}
	es, err := scanEarnings(rows)
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if i, ok := idx[e.BoosterID]; ok {
			out[i].UnsettledOrders++
			out[i].UnsettledCents += e.EarningCents
		}
	}
	srows, err := s.db.QueryContext(ctx, `SELECT booster_id, SUM(amount_cents), MAX(created_at) FROM booster_settlements WHERE tenant_id = ? GROUP BY booster_id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var bid uint64
		var sum int64
		var last time.Time
		if err := srows.Scan(&bid, &sum, &last); err != nil {
			return nil, err
		}
		if i, ok := idx[bid]; ok {
			out[i].SettledCents = sum
			last = last.UTC()
			out[i].LastSettledAt = &last
		}
	}
	return out, srows.Err()
}

// UnsettledOrders 列出打手待结算的订单（先完成的在前）。
func (s *Service) UnsettledOrders(ctx context.Context, tenantID, boosterID uint64) ([]EarningOrder, error) {
	if b, err := s.m.cfg.Market.Service().GetBooster(ctx, boosterID); err != nil || b.TenantID != tenantID {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+earningCols+` FROM boost_orders b WHERE b.tenant_id = ? AND b.booster_id = ? AND `+
		unsettledWhere+` ORDER BY b.finished_at, b.id LIMIT 1000`, tenantID, boosterID)
	if err != nil {
		return nil, err
	}
	return scanEarnings(rows)
}

// SettleInput 是登记结算的输入。ExpectedCents 是店铺页面上看到的待结算金额，和实际不一致时拒绝，免得多结或少结。
type SettleInput struct {
	BoosterID     uint64 `json:"booster_id"`
	ExpectedCents int64  `json:"expected_cents"`
	Note          string `json:"note"`
}

// Settle 把打手所有待结算的订单登记为一笔结算，并通知打手。
func (s *Service) Settle(ctx context.Context, tenantID, userID uint64, in SettleInput) (Settlement, error) {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 200 {
		return Settlement{}, invalid("备注最多 200 个字")
	}
	b, err := s.m.cfg.Market.Service().GetBooster(ctx, in.BoosterID)
	if err != nil || b.TenantID != tenantID {
		return Settlement{}, ErrNotFound
	}
	st := Settlement{BoosterID: b.ID, Nickname: b.Nickname, Note: in.Note, CreatedAt: s.m.now()}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT `+earningCols+` FROM boost_orders b WHERE b.tenant_id = ? AND b.booster_id = ? AND `+
			unsettledWhere+` FOR UPDATE`, tenantID, b.ID)
		if err != nil {
			return err
		}
		es, err := scanEarnings(rows)
		if err != nil {
			return err
		}
		if len(es) == 0 {
			return invalid("这个打手没有待结算的订单")
		}
		ids := make([]any, 0, len(es))
		for _, e := range es {
			st.AmountCents += e.EarningCents
			ids = append(ids, e.ID)
		}
		st.OrderCount = len(es)
		if st.AmountCents != in.ExpectedCents {
			return ErrSettleChanged
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO booster_settlements (tenant_id, booster_id, order_count, amount_cents, note, created_by, created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?)`, tenantID, b.ID, st.OrderCount, st.AmountCents, st.Note, userID, st.CreatedAt)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		st.ID = uint64(id)
		if _, err := tx.ExecContext(ctx, `UPDATE boost_orders SET booster_settlement_id = ? WHERE id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)`,
			append([]any{st.ID}, ids...)...); err != nil {
			return err
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: []uint64{b.UserID}, Kind: "booster.settled", Title: "店铺已给你结算",
			Body:    fmt.Sprintf("%d 单，共 %s。到账请以店铺实际打款为准", st.OrderCount, yuan(st.AmountCents)),
			RefType: "booster_settlement", RefID: st.ID,
		}, userID)
	})
	if err != nil {
		return Settlement{}, err
	}
	return st, nil
}

// Settlements 列出结算记录（新的在前）。boosterID 为 0 时列出租户全部。
func (s *Service) Settlements(ctx context.Context, tenantID, boosterID, beforeID uint64, limit int) ([]Settlement, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	where, args := `s.tenant_id = ?`, []any{tenantID}
	if boosterID != 0 {
		where, args = where+` AND s.booster_id = ?`, append(args, boosterID)
	}
	if beforeID != 0 {
		where, args = where+` AND s.id < ?`, append(args, beforeID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.booster_id, b.nickname, s.order_count, s.amount_cents, s.note, s.created_at
 FROM booster_settlements s JOIN boosters b ON b.id = s.booster_id WHERE `+where+` ORDER BY s.id DESC LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Settlement{}
	for rows.Next() {
		var st Settlement
		if err := rows.Scan(&st.ID, &st.BoosterID, &st.Nickname, &st.OrderCount, &st.AmountCents, &st.Note, &st.CreatedAt); err != nil {
			return nil, false, err
		}
		st.CreatedAt = st.CreatedAt.UTC()
		out = append(out, st)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, rows.Err()
}

// MyEarnings 是打手自己的收入：汇总、最近完成的订单和最近的结算。停用的打手也能看。
type MyEarnings struct {
	ShareBps        int            `json:"share_bps"`
	UnsettledOrders int            `json:"unsettled_orders"`
	UnsettledCents  int64          `json:"unsettled_cents"`
	SettledCents    int64          `json:"settled_cents"`
	Orders          []EarningOrder `json:"orders"`      // 最近完成的 50 单
	Settlements     []Settlement   `json:"settlements"` // 最近的 20 笔结算
	Months          []EarningMonth `json:"months"`      // 最近 6 个月（含本月，新的在前），没单的月份也有
}

// EarningMonth 是打手一个月（北京时间）完成的订单数和收入，不管结没结算。
type EarningMonth struct {
	Month        string `json:"month"` // 2026-12
	Orders       int    `json:"orders"`
	EarningCents int64  `json:"earning_cents"`
}

// earningMonths 按完成时间（北京时间）把打手最近 n 个月的收入按月汇总。每单的收入按单独四舍五入后再相加，和结算金额一致。
func (s *Service) earningMonths(ctx context.Context, boosterID uint64, n int) ([]EarningMonth, error) {
	now := s.m.now().In(ledger.CST)
	first := time.Date(now.Year(), now.Month()-time.Month(n-1), 1, 0, 0, 0, 0, ledger.CST)
	out := make([]EarningMonth, n)
	index := map[string]int{}
	for i := range out {
		m := time.Date(now.Year(), now.Month()-time.Month(i), 1, 0, 0, 0, 0, ledger.CST).Format("2006-01")
		out[i].Month, index[m] = m, i
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+earningCols+` FROM boost_orders b WHERE b.booster_id = ? AND b.status = 'completed' AND b.finished_at >= ?`,
		boosterID, first.UTC())
	if err != nil {
		return nil, err
	}
	es, err := scanEarnings(rows)
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if e.FinishedAt == nil {
			continue
		}
		if i, ok := index[e.FinishedAt.In(ledger.CST).Format("2006-01")]; ok {
			out[i].Orders++
			out[i].EarningCents += e.EarningCents
		}
	}
	return out, nil
}

func (s *Service) MyEarnings(ctx context.Context, userID uint64) (MyEarnings, error) {
	b, err := s.m.cfg.Market.Service().BoosterOfUser(ctx, userID)
	if err != nil {
		return MyEarnings{}, ErrNotBooster
	}
	out := MyEarnings{ShareBps: b.ShareBps}
	rows, err := s.db.QueryContext(ctx, `SELECT `+earningCols+` FROM boost_orders b WHERE b.booster_id = ? AND `+unsettledWhere, b.ID)
	if err != nil {
		return out, err
	}
	es, err := scanEarnings(rows)
	if err != nil {
		return out, err
	}
	for _, e := range es {
		out.UnsettledOrders++
		out.UnsettledCents += e.EarningCents
	}
	if err := s.db.QueryRowContext(ctx, `SELECT IFNULL(SUM(amount_cents), 0) FROM booster_settlements WHERE booster_id = ?`, b.ID).
		Scan(&out.SettledCents); err != nil {
		return out, err
	}
	rows, err = s.db.QueryContext(ctx, `SELECT `+earningCols+` FROM boost_orders b WHERE b.booster_id = ? AND b.status = 'completed'
 ORDER BY b.finished_at DESC, b.id DESC LIMIT 50`, b.ID)
	if err != nil {
		return out, err
	}
	if out.Orders, err = scanEarnings(rows); err != nil {
		return out, err
	}
	if out.Settlements, _, err = s.Settlements(ctx, b.TenantID, b.ID, 0, 20); err != nil {
		return out, err
	}
	out.Months, err = s.earningMonths(ctx, b.ID, 6)
	return out, err
}
