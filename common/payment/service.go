package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

// Service 是商品、订单和退款的业务接口。用 Module.Service() 获取。
type Service struct {
	db *sql.DB
	m  *Module
}

type queryer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// ---------- 商品 ----------

type ProductInput struct {
	TenantID    uint64 // 0 表示全平台；只在创建时生效
	Code        string // 只在创建时生效，同一租户内唯一
	Name        string
	Description string
	PriceCents  int64
	Active      bool
}

// maxPriceCents 是单价上限（10 万元），防止误填。
const maxPriceCents = 10_000_000

func (in *ProductInput) validate() error {
	in.Code, in.Name, in.Description = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	switch {
	case in.Code == "" || len(in.Code) > 64:
		return fmt.Errorf("%w: 商品编码不能为空，最多 64 个字符", ErrInvalidProduct)
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 128:
		return fmt.Errorf("%w: 商品名称不能为空，最多 128 个字", ErrInvalidProduct)
	case utf8.RuneCountInString(in.Description) > 1000:
		return fmt.Errorf("%w: 商品介绍最多 1000 个字", ErrInvalidProduct)
	case in.PriceCents <= 0 || in.PriceCents > maxPriceCents:
		return fmt.Errorf("%w: 价格必须在 0.01 到 100000 元之间", ErrInvalidProduct)
	}
	return nil
}

const productCols = `id, IFNULL(tenant_id, 0), code, name, description, price_cents, active, created_at`

func scanProduct(r interface{ Scan(...any) error }) (Product, error) {
	var p Product
	err := r.Scan(&p.ID, &p.TenantID, &p.Code, &p.Name, &p.Description, &p.PriceCents, &p.Active, &p.CreatedAt)
	return p, mapErr(err)
}

func (s *Service) CreateProduct(ctx context.Context, in ProductInput) (uint64, error) {
	if err := in.validate(); err != nil {
		return 0, err
	}
	now := s.m.now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO payment_products (tenant_id, code, name, description, price_cents, active, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		nullID(in.TenantID), in.Code, in.Name, in.Description, in.PriceCents, in.Active, now, now)
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return uint64(id), err
}

// EnsureProduct 按（租户，编码）查找商品，不存在才创建；已存在时不改动（保留管理员的修改）。用于初始化数据。
func (s *Service) EnsureProduct(ctx context.Context, in ProductInput) (id uint64, created bool, err error) {
	id, err = s.CreateProduct(ctx, in)
	if !errors.Is(err, ErrDuplicate) {
		return id, err == nil, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT id FROM payment_products WHERE tenant_key = ? AND code = ?`, in.TenantID, in.Code).Scan(&id)
	return id, false, mapErr(err)
}

// UpdateProduct 修改名称、介绍、价格和上下架。改价不影响已下的订单。
func (s *Service) UpdateProduct(ctx context.Context, id uint64, in ProductInput) error {
	in.Code = "-" // 编码不可修改，这里只是让校验通过
	if err := in.validate(); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE payment_products SET name = ?, description = ?, price_cents = ?, active = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Description, in.PriceCents, in.Active, s.m.now(), id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.GetProduct(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) GetProduct(ctx context.Context, id uint64) (Product, error) {
	return scanProduct(s.db.QueryRowContext(ctx, `SELECT `+productCols+` FROM payment_products WHERE id = ?`, id))
}

// ListAvailableProducts 列出某租户用户能买的商品：已上架，且是全平台商品或本租户商品。
func (s *Service) ListAvailableProducts(ctx context.Context, tenantID uint64) ([]Product, error) {
	return s.listProducts(ctx, `WHERE active = TRUE AND (tenant_id IS NULL OR tenant_id = ?) ORDER BY price_cents, id`, tenantID)
}

// ListAllProducts 列出全部商品（含已下架），供平台管理。
func (s *Service) ListAllProducts(ctx context.Context) ([]Product, error) {
	return s.listProducts(ctx, `ORDER BY id`)
}

func (s *Service) listProducts(ctx context.Context, where string, args ...any) ([]Product, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+productCols+` FROM payment_products `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ---------- 订单查询 ----------

const orderCols = `o.id, o.order_no, IFNULL(o.tenant_id, 0), o.user_id, IFNULL(o.product_id, 0), o.title, o.amount_cents, o.refunded_cents, o.currency,
o.status, o.channel, IFNULL(o.channel_trade_no, ''), o.paid_at, o.closed_at, o.refunded_at, o.expires_at, o.created_at, o.metadata`

// orderSelect 带用户名和租户名；orderSelectBare 不做关联，用于 FOR UPDATE（避免锁住 users / tenants 的行）。
const (
	orderSelect = `SELECT ` + orderCols + `, u.username, u.display_name, IFNULL(t.name, '')
FROM payment_orders o JOIN users u ON u.id = o.user_id LEFT JOIN tenants t ON t.id = o.tenant_id `
	orderSelectBare = `SELECT ` + orderCols + `, '', '', '' FROM payment_orders o `
)

func scanOrder(r interface{ Scan(...any) error }) (Order, error) {
	var o Order
	var paid, closed, refunded sql.NullTime
	var meta []byte
	err := r.Scan(&o.ID, &o.OrderNo, &o.TenantID, &o.UserID, &o.ProductID, &o.Title, &o.AmountCents, &o.RefundedCents, &o.Currency,
		&o.Status, &o.Channel, &o.ChannelTradeNo, &paid, &closed, &refunded, &o.ExpiresAt, &o.CreatedAt, &meta,
		&o.Username, &o.DisplayName, &o.TenantName)
	o.PaidAt, o.ClosedAt, o.RefundedAt = timePtr(paid), timePtr(closed), timePtr(refunded)
	if len(meta) > 0 {
		o.Metadata = meta
	}
	return o, mapErr(err)
}

// GetOrder 按单号查订单。超时未付的订单在这里顺带关闭。
func (s *Service) GetOrder(ctx context.Context, orderNo string) (Order, error) {
	o, err := scanOrder(s.db.QueryRowContext(ctx, orderSelect+`WHERE o.order_no = ?`, orderNo))
	if err != nil {
		return o, err
	}
	if o.Status == StatusPending && !s.m.now().Before(o.ExpiresAt) {
		if _, err := s.CloseExpired(ctx); err != nil {
			return o, err
		}
		return scanOrder(s.db.QueryRowContext(ctx, orderSelect+`WHERE o.order_no = ?`, orderNo))
	}
	return o, nil
}

type OrderFilter struct {
	// AnyTenant 为 false 时只看 TenantID 租户的订单（0 表示不属于租户的订单）。
	AnyTenant bool
	TenantID  uint64
	UserID    uint64 // 非 0 时只看该用户的订单
	Status    string
	Keyword   string // 匹配单号、商品名、用户账号或姓名
	Page      int    // 从 1 开始
	PageSize  int    // 默认 20，最多 100
}

// ListOrders 分页列出订单，按下单时间倒序。列出前先关闭已超时的待支付订单。
func (s *Service) ListOrders(ctx context.Context, f OrderFilter) ([]Order, int64, error) {
	if _, err := s.CloseExpired(ctx); err != nil {
		return nil, 0, err
	}
	var where []string
	var args []any
	if !f.AnyTenant {
		where, args = append(where, `IFNULL(o.tenant_id, 0) = ?`), append(args, f.TenantID)
	}
	if f.UserID != 0 {
		where, args = append(where, `o.user_id = ?`), append(args, f.UserID)
	}
	if f.Status != "" {
		where, args = append(where, `o.status = ?`), append(args, f.Status)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw) + "%"
		where = append(where, `(o.order_no = ? OR o.title LIKE ? OR u.username LIKE ? OR u.display_name LIKE ?)`)
		args = append(args, kw, like, like, like)
	}
	cond := ""
	if len(where) > 0 {
		cond = "WHERE " + strings.Join(where, " AND ") + " "
	}
	var total int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM payment_orders o JOIN users u ON u.id = o.user_id `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.PageSize <= 0 {
		f.PageSize = 20
	}
	f.PageSize = min(f.PageSize, 100)
	f.Page = max(f.Page, 1)
	rows, err := s.db.QueryContext(ctx, orderSelect+cond+`ORDER BY o.id DESC LIMIT ? OFFSET ?`,
		append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func (s *Service) ListEvents(ctx context.Context, orderID uint64) ([]Event, error) {
	return listEvents(ctx, s.db, orderID)
}
func listEvents(ctx context.Context, q queryer, orderID uint64) ([]Event, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, type, channel, detail, created_at FROM payment_events WHERE order_id = ? ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Type, &e.Channel, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

const refundCols = `id, refund_no, order_id, amount_cents, reason, status, IFNULL(channel_refund_no, ''), IFNULL(operator_id, 0), created_at, finished_at`

func scanRefund(r interface{ Scan(...any) error }) (Refund, error) {
	var rf Refund
	var fin sql.NullTime
	err := r.Scan(&rf.ID, &rf.RefundNo, &rf.OrderID, &rf.AmountCents, &rf.Reason, &rf.Status, &rf.ChannelRefundNo, &rf.OperatorID, &rf.CreatedAt, &fin)
	rf.FinishedAt = timePtr(fin)
	return rf, mapErr(err)
}

func (s *Service) ListRefunds(ctx context.Context, orderID uint64) ([]Refund, error) {
	return listRefunds(ctx, s.db, orderID)
}
func listRefunds(ctx context.Context, q queryer, orderID uint64) ([]Refund, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+refundCols+` FROM payment_refunds WHERE order_id = ? ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Refund{}
	for rows.Next() {
		rf, err := scanRefund(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rf)
	}
	return out, rows.Err()
}

// OrderHistoryTx reads events and refunds from the same snapshot as a business order.
func OrderHistoryTx(ctx context.Context, tx *sql.Tx, id uint64) ([]Event, []Refund, error) {
	events, err := listEvents(ctx, tx, id)
	if err != nil {
		return nil, nil, err
	}
	refunds, err := listRefunds(ctx, tx, id)
	return events, refunds, err
}

// ---------- 下单 / 支付 / 取消 ----------

type NewOrder struct {
	UserID    uint64
	TenantID  uint64 // 用户所在租户，0 表示不属于租户
	ProductID uint64
	// Metadata 是业务自己的附加信息（JSON），例如“购买后开通哪套试卷”。只能由服务端代码填写。
	Metadata json.RawMessage
}

// CreateOrder 按商品目录的当前价格下单。商品必须已上架，且对该租户可见。
func (s *Service) CreateOrder(ctx context.Context, in NewOrder) (Order, error) {
	p, err := s.GetProduct(ctx, in.ProductID)
	if errors.Is(err, ErrNotFound) || (err == nil && (!p.Active || (p.TenantID != 0 && p.TenantID != in.TenantID))) {
		return Order{}, ErrProductUnavailable
	}
	if err != nil {
		return Order{}, err
	}
	return s.insertOrder(ctx, in.TenantID, in.UserID, p.ID, p.Name, p.PriceCents, in.Metadata,
		fmt.Sprintf("商品 %s（%s），金额 %d 分", p.Name, p.Code, p.PriceCents))
}

// CustomOrder 是金额由服务端业务代码算出、不经过商品目录的订单，例如按段位差计价的代练单。
type CustomOrder struct {
	UserID uint64 // 付款人
	// TenantID 是订单归属的租户，租户管理接口按它过滤；在交易市场里通常是卖方（商家）租户。
	// 0 表示不属于任何租户。
	TenantID    uint64
	Title       string // 展示给用户的订单标题，最多 128 个字
	AmountCents int64  // 0.01 元到 10 万元
	// Metadata 是业务自己的附加信息（JSON），例如业务订单号。只能由服务端代码填写。
	Metadata json.RawMessage
}

// CreateCustomOrder 按调用方给定的金额下单。金额必须由服务端计算，绝不能直接取客户端传来的值；
// 不提供对应的 HTTP 接口，由业务模块在自己的下单接口里调用。
func (s *Service) CreateCustomOrder(ctx context.Context, in CustomOrder) (Order, error) {
	var order Order
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		order, err = s.CreateCustomOrderTx(ctx, tx, in)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return s.GetOrder(ctx, order.OrderNo)
}

// CreateCustomOrderTx lets a business reservation and the payment order commit together.
func (s *Service) CreateCustomOrderTx(ctx context.Context, tx *sql.Tx, in CustomOrder) (Order, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.UserID == 0 {
		return Order{}, errors.New("payment: UserID is required")
	}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 128 {
		return Order{}, fmt.Errorf("%w: 订单标题不能为空，最多 128 个字", ErrInvalidOrder)
	}
	if in.AmountCents <= 0 || in.AmountCents > maxPriceCents {
		return Order{}, fmt.Errorf("%w: 金额必须在 0.01 到 100000 元之间", ErrInvalidOrder)
	}
	return s.insertOrderTx(ctx, tx, in.TenantID, in.UserID, 0, in.Title, in.AmountCents, in.Metadata, fmt.Sprintf("自定价订单 %s，金额 %d 分", in.Title, in.AmountCents))
}

func (s *Service) insertOrder(ctx context.Context, tenantID, userID, productID uint64, title string, amount int64, metadata json.RawMessage, detail string) (Order, error) {
	var o Order
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		o, err = s.insertOrderTx(ctx, tx, tenantID, userID, productID, title, amount, metadata, detail)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return s.GetOrder(ctx, o.OrderNo)
}

func (s *Service) insertOrderTx(ctx context.Context, tx *sql.Tx, tenantID, userID, productID uint64, title string, amount int64, metadata json.RawMessage, detail string) (Order, error) {
	var meta any
	if len(metadata) > 0 {
		if !json.Valid(metadata) {
			return Order{}, errors.New("payment: metadata is not valid JSON")
		}
		meta = string(metadata)
	}
	now := s.m.now()
	for range 5 { // 单号冲突（同一秒、随机数相同）时换一个重试
		orderNo := newNo("", now)
		res, err := tx.ExecContext(ctx,
			`INSERT INTO payment_orders (order_no, tenant_id, user_id, product_id, title, amount_cents, currency, status, expires_at, metadata, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, 'CNY', 'pending', ?, ?, ?, ?)`,
			orderNo, nullID(tenantID), userID, nullID(productID), title, amount, now.Add(s.m.cfg.OrderTTL), meta, now, now)
		if errors.Is(mapErr(err), ErrDuplicate) {
			continue
		}
		if err != nil {
			return Order{}, mapErr(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return Order{}, err
		}
		if err = addEvent(ctx, tx, uint64(id), "created", "", detail, now); err != nil {
			return Order{}, err
		}
		return scanOrder(tx.QueryRowContext(ctx, orderSelectBare+"WHERE o.id=?", id))
	}
	return Order{}, errors.New("payment: could not allocate order number")
}

// Pay 为待支付订单选择渠道并向渠道预下单，返回客户端拉起支付需要的参数。
// 调用方负责确认订单属于当前用户。
func (s *Service) Pay(ctx context.Context, orderNo, channel string) (Order, PrepayResult, error) {
	return s.PayWith(ctx, orderNo, channel, PrepayOptions{})
}

// PayWith 和 Pay 一样，另外带上端相关的参数（场景、用户 IP、回跳路径）。
func (s *Service) PayWith(ctx context.Context, orderNo, channel string, opt PrepayOptions) (Order, PrepayResult, error) {
	if !ValidScene(opt.Scene) || !ValidReturnPath(opt.ReturnPath) {
		return Order{}, PrepayResult{}, ErrSceneUnsupported
	}
	prov, ok := s.m.Provider(channel)
	if !ok {
		return Order{}, PrepayResult{}, ErrChannelUnavailable
	}
	var o Order
	expired := false
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if o, err = lockOrder(ctx, tx, orderNo); err != nil {
			return err
		}
		if o.Status != StatusPending {
			return ErrOrderNotPending
		}
		now := s.m.now()
		if !now.Before(o.ExpiresAt) {
			expired = true
			return s.closeOrders(ctx, tx, []uint64{o.ID}, "closed", "超时未支付，自动关闭", now)
		}
		if o.Channel != channel {
			if _, err := tx.ExecContext(ctx, `UPDATE payment_orders SET channel = ?, updated_at = ? WHERE id = ?`, channel, now, o.ID); err != nil {
				return err
			}
			o.Channel = channel
		}
		return nil
	})
	if err == nil && expired {
		err = ErrOrderExpired
	}
	if err != nil {
		return Order{}, PrepayResult{}, err
	}
	var res PrepayResult
	if sp, ok := prov.(ScenePrepayer); ok {
		res, err = sp.PrepayWith(ctx, o, opt)
	} else {
		res, err = prov.Prepay(ctx, o)
	}
	detail, _ := json.Marshal(res)
	evType := "prepay"
	if err != nil {
		evType, detail = "prepay_failed", []byte(err.Error())
	}
	if e := addEvent(ctx, s.db, o.ID, evType, channel, string(detail), s.m.now()); e != nil {
		slog.Error("payment: add event", "order", orderNo, "err", e)
	}
	if err != nil {
		if errors.Is(err, ErrSceneUnsupported) {
			return Order{}, PrepayResult{}, err
		}
		return Order{}, PrepayResult{}, fmt.Errorf("payment: prepay: %w", err)
	}
	o, err = s.GetOrder(ctx, orderNo)
	return o, res, err
}

// Cancel 关闭待支付订单。调用方负责确认订单属于当前用户。
func (s *Service) Cancel(ctx context.Context, orderNo string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		o, err := lockOrder(ctx, tx, orderNo)
		if err != nil {
			return err
		}
		if o.Status != StatusPending {
			return ErrOrderNotPending
		}
		return s.closeOrders(ctx, tx, []uint64{o.ID}, "cancelled", "用户取消", s.m.now())
	})
}

// CloseExpiredOrderTx rechecks one candidate under the order lock. A concurrent
// payment or cancellation may already have finalized it.
func (s *Service) CloseExpiredOrderTx(ctx context.Context, tx *sql.Tx, id uint64) error {
	now := s.m.now()
	var matched uint64
	err := tx.QueryRowContext(ctx, "SELECT id FROM payment_orders WHERE id=? AND status='pending' AND expires_at<=? FOR UPDATE", id, now).Scan(&matched)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.closeOrders(ctx, tx, []uint64{matched}, "closed", "超时未支付，自动关闭", now)
}

// CloseExpired 关闭所有已超时的待支付订单，返回关闭的数量。读订单时会自动调用；
// 也可以由后台任务定期调用。
func (s *Service) CloseExpired(ctx context.Context) (int, error) {
	n := 0
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.m.now()
		rows, err := tx.QueryContext(ctx,
			`SELECT id FROM payment_orders WHERE status = 'pending' AND expires_at <= ? ORDER BY id LIMIT 500 FOR UPDATE`, now)
		if err != nil {
			return err
		}
		var ids []uint64
		for rows.Next() {
			var id uint64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		n = len(ids)
		return s.closeOrders(ctx, tx, ids, "closed", "超时未支付，自动关闭", now)
	})
	return n, err
}

// ---------- 支付结果 ----------

// MarkPaid 处理渠道的支付成功通知（已验签）。幂等：同一笔交易重复通知直接返回成功，不会再次调用 OnPaid。
// 金额和订单不符时拒绝并记入流水；订单已关闭后才到账的，仍然记为已支付（钱已经收了，需要发货或退款）。
// 返回的 bool 表示这次调用是否把订单从未支付变成了已支付。
func (s *Service) MarkPaid(ctx context.Context, channel string, n Notify) (Order, bool, error) {
	var newlyPaid bool
	var bizErr error // 需要提交流水、但要返回给调用方的错误
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		o, err := lockOrder(ctx, tx, n.OrderNo)
		if err != nil {
			return err
		}
		now := s.m.now()
		raw := n.Raw
		if raw == "" {
			raw = fmt.Sprintf("trade_no=%s amount=%d", n.TradeNo, n.AmountCents)
		}
		if err := addEvent(ctx, tx, o.ID, "notify", channel, raw, now); err != nil {
			return err
		}
		switch o.Status {
		case StatusPaid, StatusPartiallyRefunded, StatusRefunded:
			if o.Channel == channel && o.ChannelTradeNo == n.TradeNo {
				return addEvent(ctx, tx, o.ID, "duplicate_notify", channel, "重复通知，已忽略", now)
			}
			bizErr = ErrTradeNoConflict
			return addEvent(ctx, tx, o.ID, "conflict_notify", channel,
				fmt.Sprintf("订单已由 %s/%s 支付，又收到 %s/%s 的支付通知，需要人工核实并退款", o.Channel, o.ChannelTradeNo, channel, n.TradeNo), now)
		}
		if n.AmountCents != o.AmountCents {
			bizErr = ErrAmountMismatch
			return addEvent(ctx, tx, o.ID, "amount_mismatch", channel,
				fmt.Sprintf("订单金额 %d 分，通知金额 %d 分，已拒绝", o.AmountCents, n.AmountCents), now)
		}
		paidAt := n.PaidAt.UTC()
		if n.PaidAt.IsZero() {
			paidAt = now
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE payment_orders SET status = 'paid', channel = ?, channel_trade_no = ?, paid_at = ?, updated_at = ? WHERE id = ?`,
			channel, n.TradeNo, paidAt, now, o.ID); err != nil {
			if errors.Is(mapErr(err), ErrDuplicate) {
				return ErrTradeNoConflict // 同一渠道交易号已用于别的订单
			}
			return err
		}
		detail := "支付成功"
		if o.Status == StatusClosed {
			detail = "订单关闭后才到账，仍记为已支付"
		}
		if err := addEvent(ctx, tx, o.ID, "paid", channel, detail, now); err != nil {
			return err
		}
		o.Status, o.Channel, o.ChannelTradeNo, o.PaidAt = StatusPaid, channel, n.TradeNo, &paidAt
		if s.m.cfg.OnPaid != nil {
			if err := s.m.cfg.OnPaid(ctx, tx, o); err != nil {
				return fmt.Errorf("payment: OnPaid: %w", err)
			}
		}
		newlyPaid = true
		return nil
	})
	if err == nil {
		err = bizErr
	}
	if err != nil {
		return Order{}, false, err
	}
	o, err := s.GetOrder(ctx, n.OrderNo)
	return o, newlyPaid, err
}

// Sync 向渠道查询待支付订单的状态，已支付则补记（回调丢失时使用）。
func (s *Service) Sync(ctx context.Context, orderNo string) (Order, error) {
	o, err := s.GetOrder(ctx, orderNo)
	if err != nil || (o.Status != StatusPending && !(o.Status == StatusClosed && s.m.cfg.SyncClosed != nil && s.m.cfg.SyncClosed(o))) || o.Channel == "" {
		return o, err
	}
	prov, ok := s.m.Provider(o.Channel)
	if !ok {
		return o, nil
	}
	q, err := prov.Query(ctx, o)
	if err != nil || !q.Paid {
		return o, err
	}
	o, _, err = s.MarkPaid(ctx, o.Channel, Notify{OrderNo: o.OrderNo, TradeNo: q.TradeNo, AmountCents: q.AmountCents, PaidAt: q.PaidAt, Raw: q.Raw})
	return o, err
}

// ---------- 退款 ----------

// RefundRequest 是一次退款申请。
type RefundRequest struct {
	// RetryNo is an internal stable refund identifier. Use only with a channel
	// that replays Refund idempotently for the same refund number.
	RetryNo string
	OrderNo string
	// AmountCents 是本次退款金额；0 表示退还全部剩余可退金额。
	AmountCents int64
	OperatorID  uint64 // 操作人，0 表示系统（例如纠纷裁定后自动退款）
	Reason      string // 最多 255 个字，超出截断
}

// Refund 退还订单全部剩余可退金额。等同于 RefundOrder 且 AmountCents 为 0。
func (s *Service) Refund(ctx context.Context, orderNo string, operatorID uint64, reason string) (Refund, error) {
	return s.RefundOrder(ctx, RefundRequest{OrderNo: orderNo, OperatorID: operatorID, Reason: reason})
}

// RefundOrder 对已支付（或已部分退款）的订单发起退款，可以部分退款、分多次退。
// 同一订单同一时间只能有一笔处理中的退款；累计退款不能超过订单金额。
// 渠道同步返回成功时累计退款金额增加，订单变为“已部分退款”或（退完时）“已退款”；
// 渠道异步处理时退款单保持“处理中”，等渠道通知（接入真实渠道时补充）。
func (s *Service) RefundOrder(ctx context.Context, req RefundRequest) (Refund, error) {
	if check := s.m.cfg.AdminRefundCheck; check != nil {
		o, err := s.GetOrder(ctx, req.OrderNo)
		if err != nil {
			return Refund{}, err
		}
		if err = check(ctx, o); err != nil {
			var refusal Refusal
			if errors.As(err, &refusal) {
				return Refund{}, err
			}
			return Refund{}, Refusal{Status: 409, Code: 409, Message: err.Error()}
		}
	}
	return s.RefundBusinessOrder(ctx, req)
}

// ResumeFailedMockRefundTx authorizes replay of a confirmed failure under the same
// refund number, atomically with the business operator's approval to retry.
func ResumeFailedMockRefundTx(ctx context.Context, tx *sql.Tx, orderID uint64, no string) error {
	res, err := tx.ExecContext(ctx, `UPDATE payment_refunds r JOIN payment_orders o ON o.id=r.order_id
 SET r.status='processing',r.finished_at=NULL WHERE r.order_id=? AND r.refund_no=? AND r.status='failed' AND o.channel='mock'`, orderID, no)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrRefundInProgress
	}
	return nil
}

// RefundBusinessOrder executes a refund authorized by the owning business workflow.
func (s *Service) RefundBusinessOrder(ctx context.Context, req RefundRequest) (Refund, error) {
	var o Order
	var rf Refund
	var prov Provider
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if o, err = lockOrder(ctx, tx, req.OrderNo); err != nil {
			return err
		}
		if req.RetryNo != "" {
			if len(req.RetryNo) > 32 || req.AmountCents <= 0 {
				return ErrInvalidOrder
			}
			existing, e := scanRefund(tx.QueryRowContext(ctx, "SELECT "+refundCols+" FROM payment_refunds WHERE refund_no=?", req.RetryNo))
			if e == nil {
				if existing.OrderID != o.ID || existing.AmountCents != req.AmountCents {
					return ErrInvalidOrder
				}
				rf = existing
				if rf.Status == RefundSuccess {
					return nil
				}
				// Only the built-in mock currently guarantees replay by refund number.
				if o.Channel != MockChannel {
					return ErrRefundInProgress
				}
				prov, _ = s.m.Provider(o.Channel)
				if prov == nil {
					return ErrChannelUnavailable
				}
				if rf.Status == RefundProcessing {
					return nil
				}
			} else if !errors.Is(e, ErrNotFound) {
				return e
			}
		}
		switch o.Status {
		case StatusPaid, StatusPartiallyRefunded:
		case StatusRefunded:
			return ErrRefundInProgress
		default:
			return ErrNotPaid
		}
		var busy int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM payment_refunds WHERE order_id = ? AND status = 'processing'`, o.ID).Scan(&busy); err != nil {
			return err
		}
		if busy > 0 {
			return ErrRefundInProgress
		}
		remaining := o.AmountCents - o.RefundedCents
		amount := req.AmountCents
		if amount == 0 {
			amount = remaining
		}
		if amount <= 0 || amount > remaining {
			return ErrRefundExceeds
		}
		var ok bool
		if prov, ok = s.m.Provider(o.Channel); !ok {
			return ErrChannelUnavailable
		}
		now := s.m.now()
		if rf.ID != 0 {
			_, err = tx.ExecContext(ctx, "UPDATE payment_refunds SET status='processing',finished_at=NULL WHERE id=?", rf.ID)
			rf.Status = RefundProcessing
			return err
		}
		rf = Refund{RefundNo: newNo("R", now), OrderID: o.ID, AmountCents: amount, Reason: strings.TrimSpace(req.Reason),
			Status: RefundProcessing, OperatorID: req.OperatorID, CreatedAt: now}
		if req.RetryNo != "" {
			rf.RefundNo = req.RetryNo
		}
		if utf8.RuneCountInString(rf.Reason) > 255 {
			rf.Reason = string([]rune(rf.Reason)[:255])
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO payment_refunds (refund_no, order_id, amount_cents, reason, status, operator_id, created_at) VALUES (?, ?, ?, ?, 'processing', ?, ?)`,
			rf.RefundNo, o.ID, rf.AmountCents, rf.Reason, nullID(req.OperatorID), now)
		if err != nil {
			return mapErr(err)
		}
		id, _ := res.LastInsertId()
		rf.ID = uint64(id)
		return addEvent(ctx, tx, o.ID, "refund_requested", o.Channel, fmt.Sprintf("退款单 %s，金额 %d 分，原因：%s", rf.RefundNo, rf.AmountCents, rf.Reason), now)
	})
	if err != nil {
		return Refund{}, err
	}

	if rf.Status == RefundSuccess {
		return rf, nil
	}

	// 调渠道接口不放在事务里（网络调用可能很慢）；“处理中”的退款单防止重复发起。
	result, perr := prov.Refund(ctx, o, rf)
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := lockOrder(ctx, tx, o.OrderNo); err != nil {
			return err
		}
		current, err := scanRefund(tx.QueryRowContext(ctx, "SELECT "+refundCols+" FROM payment_refunds WHERE id=? FOR UPDATE", rf.ID))
		if err != nil {
			return err
		}
		if current.Status == RefundSuccess {
			rf = current
			perr = nil
			return nil
		}
		now := s.m.now()
		switch {
		case perr != nil:
			return s.failRefund(ctx, tx, o, &rf, perr.Error(), now)
		case result.Done:
			return s.succeedRefund(ctx, tx, o, &rf, result, now)
		default:
			rf.ChannelRefundNo = result.ChannelRefundNo
			if _, err := tx.ExecContext(ctx, `UPDATE payment_refunds SET channel_refund_no = ? WHERE id = ?`, nullStr(result.ChannelRefundNo), rf.ID); err != nil {
				return err
			}
			return addEvent(ctx, tx, o.ID, "refund_processing", o.Channel, "渠道已受理，等待结果 "+result.Raw, now)
		}
	})
	if err != nil {
		return rf, err
	}
	if perr != nil {
		return rf, fmt.Errorf("payment: refund: %w", perr)
	}
	return rf, nil
}

func (s *Service) failRefund(ctx context.Context, tx *sql.Tx, o Order, rf *Refund, reason string, now time.Time) error {
	rf.Status, rf.FinishedAt = RefundFailed, &now
	if _, err := tx.ExecContext(ctx, `UPDATE payment_refunds SET status = 'failed', finished_at = ? WHERE id = ?`, now, rf.ID); err != nil {
		return err
	}
	return addEvent(ctx, tx, o.ID, "refund_failed", o.Channel, reason, now)
}

func (s *Service) succeedRefund(ctx context.Context, tx *sql.Tx, o Order, rf *Refund, result RefundResult, now time.Time) error {
	rf.Status, rf.FinishedAt = RefundSuccess, &now
	if result.ChannelRefundNo != "" {
		rf.ChannelRefundNo = result.ChannelRefundNo
	}
	if _, err := tx.ExecContext(ctx, `UPDATE payment_refunds SET status = 'success', channel_refund_no = ?, finished_at = ? WHERE id = ?`,
		nullStr(rf.ChannelRefundNo), now, rf.ID); err != nil {
		return err
	}
	// MySQL 按从左到右的顺序赋值，后面的表达式看到的是已经加上本次金额的 refunded_cents。
	if _, err := tx.ExecContext(ctx,
		`UPDATE payment_orders SET refunded_cents = refunded_cents + ?,
		 status = IF(refunded_cents >= amount_cents, 'refunded', 'partially_refunded'),
		 refunded_at = IF(refunded_cents >= amount_cents, ?, refunded_at),
		 updated_at = ? WHERE id = ?`, rf.AmountCents, now, now, o.ID); err != nil {
		return err
	}
	return addEvent(ctx, tx, o.ID, "refunded", o.Channel,
		fmt.Sprintf("退款成功 %d 分，渠道退款单号 %s %s", rf.AmountCents, rf.ChannelRefundNo, result.Raw), now)
}

// ---------- 补单和异步退款 ----------

// SyncPending 向渠道查询发起支付超过 1 分钟、仍未支付的订单（包括刚过期还没关闭的），已支付的补记。
// 用来兜底支付通知丢失。由后台每分钟调用，返回补记的数量。
func (s *Service) SyncPending(ctx context.Context) (int, error) {
	now := s.m.now()
	rows, err := s.db.QueryContext(ctx,
		`SELECT order_no FROM payment_orders WHERE status = 'pending' AND channel NOT IN ('', ?) AND updated_at <= ? AND expires_at > ?
		 ORDER BY id LIMIT 200`, MockChannel, now.Add(-time.Minute), now.Add(-time.Hour))
	if err != nil {
		return 0, err
	}
	var nos []string
	for rows.Next() {
		var no string
		if err := rows.Scan(&no); err != nil {
			rows.Close()
			return 0, err
		}
		nos = append(nos, no)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, no := range nos {
		o, err := s.Sync(ctx, no)
		if err != nil {
			slog.Warn("payment: sync pending", "order", no, "err", err)
			continue
		}
		if o.Status == StatusPaid {
			n++
		}
	}
	return n, nil
}

// SyncRefunds 查询处理中超过 1 分钟的退款单，渠道有结果的写回，并在同一事务里调用 Config.OnRefundFinished。
// 由后台每分钟调用，返回处理完（成功或失败）的数量。
func (s *Service) SyncRefunds(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, o.order_no FROM payment_refunds r JOIN payment_orders o ON o.id = r.order_id
		 WHERE r.status = 'processing' AND r.created_at <= ? ORDER BY r.id LIMIT 200`, s.m.now().Add(-time.Minute))
	if err != nil {
		return 0, err
	}
	type item struct {
		id uint64
		no string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.no); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, it := range items {
		done, err := s.syncRefund(ctx, it.no, it.id)
		if err != nil {
			slog.Warn("payment: sync refund", "order", it.no, "refund", it.id, "err", err)
		}
		if done {
			n++
		}
	}
	return n, nil
}

func (s *Service) syncRefund(ctx context.Context, orderNo string, refundID uint64) (bool, error) {
	o, err := s.GetOrder(ctx, orderNo)
	if err != nil {
		return false, err
	}
	prov, ok := s.m.Provider(o.Channel)
	if !ok {
		return false, ErrChannelUnavailable
	}
	q, ok := prov.(RefundQuerier)
	if !ok {
		return false, nil
	}
	rf, err := scanRefund(s.db.QueryRowContext(ctx, "SELECT "+refundCols+" FROM payment_refunds WHERE id = ?", refundID))
	if err != nil || rf.Status != RefundProcessing {
		return false, err
	}
	res, err := q.QueryRefund(ctx, o, rf)
	if err != nil || (!res.Done && !res.Failed) {
		return false, err
	}
	done := false
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		o, err := lockOrder(ctx, tx, orderNo)
		if err != nil {
			return err
		}
		cur, err := scanRefund(tx.QueryRowContext(ctx, "SELECT "+refundCols+" FROM payment_refunds WHERE id = ? FOR UPDATE", refundID))
		if err != nil || cur.Status != RefundProcessing {
			return err
		}
		now := s.m.now()
		if res.Done {
			err = s.succeedRefund(ctx, tx, o, &cur, res, now)
		} else {
			err = s.failRefund(ctx, tx, o, &cur, "渠道退款失败 "+res.Raw, now)
		}
		if err != nil {
			return err
		}
		if hook := s.m.cfg.OnRefundFinished; hook != nil {
			if o, err = lockOrder(ctx, tx, orderNo); err != nil {
				return err
			}
			if err := hook(ctx, tx, o, cur); err != nil {
				return fmt.Errorf("payment: OnRefundFinished: %w", err)
			}
		}
		done = true
		return nil
	})
	return done, err
}

// ---------- 内部工具 ----------

func (s *Service) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func lockOrder(ctx context.Context, tx *sql.Tx, orderNo string) (Order, error) {
	return scanOrder(tx.QueryRowContext(ctx, orderSelectBare+`WHERE o.order_no = ? FOR UPDATE`, orderNo))
}

// closeOrders 把待支付订单改为已关闭，并记流水。调用方需已锁定这些订单。
func (s *Service) closeOrders(ctx context.Context, tx *sql.Tx, ids []uint64, evType, detail string, now time.Time) error {
	for _, id := range ids {
		res, err := tx.ExecContext(ctx,
			`UPDATE payment_orders SET status = 'closed', closed_at = ?, updated_at = ? WHERE id = ? AND status = 'pending'`, now, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			if s.m.cfg.OnClosed != nil {
				if err := s.m.cfg.OnClosed(ctx, tx, id); err != nil {
					return err
				}
			}
			if err := addEvent(ctx, tx, id, evType, "", detail, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func addEvent(ctx context.Context, q queryer, orderID uint64, typ, channel, detail string, now time.Time) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO payment_events (order_id, type, channel, detail, created_at) VALUES (?, ?, ?, ?, ?)`,
		orderID, typ, channel, detail, now)
	return err
}

func timePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func nullID(id uint64) sql.NullInt64 { return sql.NullInt64{Int64: int64(id), Valid: id != 0} }

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1062:
			return ErrDuplicate
		case 1452:
			return ErrTenantNotFound
		}
	}
	return err
}
