package boost

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"common/payment"
)

// Order 是代练订单。PayStatus 是对应支付订单的状态，方便前端判断能不能继续付款。
type Order struct {
	ID            uint64     `json:"id"`
	OrderNo       string     `json:"order_no"`
	TenantID      uint64     `json:"tenant_id"`
	ShopID        uint64     `json:"shop_id"`
	ShopName      string     `json:"shop_name"`
	GameID        uint64     `json:"game_id"`
	GameName      string     `json:"game_name"`
	ItemID        uint64     `json:"item_id"`
	BuyerID       uint64     `json:"buyer_id"`
	BoosterID     uint64     `json:"booster_id"`
	Title         string     `json:"title"`
	Server        string     `json:"server"`
	FromRank      string     `json:"from_rank"`
	ToRank        string     `json:"to_rank"`
	Steps         int        `json:"steps"`
	AmountCents   int64      `json:"amount_cents"`
	RefundedCents int64      `json:"refunded_cents"`
	CommissionBps int        `json:"commission_bps"`
	PromisedHours int        `json:"promised_hours"`
	BuyerNote     string     `json:"buyer_note"`
	DisputeReason string     `json:"dispute_reason"`
	Status        string     `json:"status"`
	PayStatus     string     `json:"pay_status"`
	HasAccount    bool       `json:"has_account"` // 买家是否交了游戏账号（账号内容不在这里返回）
	PaidAt        *time.Time `json:"paid_at"`
	AcceptedAt    *time.Time `json:"accepted_at"`
	DeadlineAt    *time.Time `json:"deadline_at"` // 接单时间 + 承诺时长
	DeliveredAt   *time.Time `json:"delivered_at"`
	AutoAcceptAt  *time.Time `json:"auto_accept_at"` // 到这个时间买家还没确认就自动验收
	FinishedAt    *time.Time `json:"finished_at"`
	Overdue       bool       `json:"overdue"` // 代练中且已过截止时间
	CreatedAt     time.Time  `json:"created_at"`
}

// PlaceOrderInput 是买家下单的输入。价格不由客户端传，服务端按商品重新计算。
type PlaceOrderInput struct {
	BuyerID  uint64
	ItemID   uint64
	Server   string
	FromRank string
	ToRank   string
	Account  *Credential // 商品要求交号时必填
	Note     string
}

// PlaceOrder 下单：服务端报价 → 建支付订单（归属卖方租户）→ 建代练订单和加密的账号。
// 返回的代练订单处于“待支付”，买家接着用 /pay/orders/:order_no/pay 付款。
func (s *Service) PlaceOrder(ctx context.Context, in PlaceOrderInput) (Order, error) {
	in.Server, in.Note = strings.TrimSpace(in.Server), strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return Order{}, invalid("备注最多 500 个字")
	}
	it, game, q, err := s.QuoteItem(ctx, in.ItemID, in.FromRank, in.ToRank)
	if err != nil {
		return Order{}, err
	}
	if len(game.Attrs.Servers) > 0 && !slices.Contains(game.Attrs.Servers, in.Server) {
		return Order{}, invalid("请选择区服")
	}
	if it.RequireAccount {
		if in.Account == nil || strings.TrimSpace(in.Account.Account) == "" || in.Account.Password == "" {
			return Order{}, invalid("该代练需要提供游戏账号和密码")
		}
		if len(in.Account.Account) > 128 || len(in.Account.Password) > 128 || utf8.RuneCountInString(in.Account.Note) > 200 {
			return Order{}, invalid("账号、密码最多 128 个字符，账号备注最多 200 个字")
		}
	}
	bps, err := s.m.cfg.Market.Service().CommissionBps(ctx, it.TenantID)
	if err != nil {
		return Order{}, mapErr(err)
	}
	title := fmt.Sprintf("%s 代练 %s→%s", game.Name, q.FromRank, q.ToRank)
	meta, _ := json.Marshal(map[string]any{"kind": MetadataKind, "item_id": it.ID})
	pay := s.m.cfg.Payment.Service()
	po, err := pay.CreateCustomOrder(ctx, payment.CustomOrder{
		UserID: in.BuyerID, TenantID: it.TenantID, Title: title, AmountCents: q.AmountCents, Metadata: meta,
	})
	if err != nil {
		if errors.Is(err, payment.ErrInvalidOrder) {
			return Order{}, invalid("订单金额超出范围")
		}
		return Order{}, err
	}

	var id uint64
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.m.now()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO boost_orders (order_no, tenant_id, shop_id, game_id, item_id, buyer_id, title, server, from_rank, to_rank, steps,
			   amount_cents, commission_bps, promised_hours, buyer_note, status, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending_payment', ?, ?)`,
			po.OrderNo, it.TenantID, it.ShopID, it.GameID, it.ID, in.BuyerID, title, in.Server, q.FromRank, q.ToRank, q.Steps,
			q.AmountCents, bps, q.PromisedHours, in.Note, now, now)
		if err != nil {
			return err
		}
		lid, _ := res.LastInsertId()
		id = uint64(lid)
		if !it.RequireAccount || in.Account == nil {
			return nil
		}
		sealed, err := s.m.seal(*in.Account, po.OrderNo)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO boost_credentials (boost_order_id, ciphertext, created_at) VALUES (?, ?, ?)`, id, sealed, now)
		return err
	})
	if err != nil {
		// 支付订单已经建了，但代练订单没建成：关掉支付订单，免得买家付了款却没有代练单。
		if cerr := pay.Cancel(ctx, po.OrderNo); cerr != nil {
			slog.Error("boost: cancel orphan payment order", "order", po.OrderNo, "err", cerr)
		}
		return Order{}, err
	}
	return s.getOrder(ctx, `WHERE b.id = ?`, id)
}

// OnPaid 是 payment.Config.OnPaid 的实现：支付成功时，在同一事务里把代练订单改成“待接单”。
// 不是代练的支付订单直接忽略。重复调用是安全的（只改“待支付”的订单）。
func (m *Module) OnPaid(ctx context.Context, tx *sql.Tx, o payment.Order) error {
	if !isBoost(o) {
		return nil
	}
	paidAt := m.now()
	if o.PaidAt != nil {
		paidAt = o.PaidAt.UTC()
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE boost_orders SET status = 'waiting', paid_at = ?, updated_at = ? WHERE order_no = ? AND status = 'pending_payment'`,
		paidAt, m.now(), o.OrderNo)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// 钱已经收了，不能因为这里返回错误让支付记录回滚。记日志，由平台人工核实后退款。
		var status string
		err := tx.QueryRowContext(ctx, `SELECT status FROM boost_orders WHERE order_no = ?`, o.OrderNo).Scan(&status)
		slog.Error("boost: paid order has no pending boost order, needs manual refund", "order", o.OrderNo, "status", status, "err", err)
		return nil
	}
	var id, tenantID, buyerID uint64
	if err := tx.QueryRowContext(ctx, `SELECT id, tenant_id, buyer_id FROM boost_orders WHERE order_no = ?`, o.OrderNo).
		Scan(&id, &tenantID, &buyerID); err != nil {
		return err
	}
	if err := m.Service().postPaid(ctx, tx, id, tenantID, o.AmountCents); err != nil {
		return err
	}
	return m.addEvent(ctx, tx, id, Actor{UserID: buyerID, Role: "buyer"}, "paid", Evidence{}, m.now())
}

func isBoost(o payment.Order) bool {
	var meta struct {
		Kind string `json:"kind"`
	}
	return len(o.Metadata) > 0 && json.Unmarshal(o.Metadata, &meta) == nil && meta.Kind == MetadataKind
}

// ---------- 查询 ----------

// orderSelect 带店铺名、游戏名和支付状态。未支付且支付订单已关闭的，状态显示为 closed。
const orderSelect = `SELECT b.id, b.order_no, b.tenant_id, b.shop_id, s.name, b.game_id, g.name, b.item_id, b.buyer_id, IFNULL(b.booster_id, 0),
 b.title, b.server, b.from_rank, b.to_rank, b.steps, b.amount_cents, b.refunded_cents, b.commission_bps, b.promised_hours,
 b.buyer_note, b.dispute_reason, IF(b.status = 'pending_payment' AND p.status = 'closed', 'closed', b.status), p.status,
 EXISTS (SELECT 1 FROM boost_credentials c WHERE c.boost_order_id = b.id),
 b.paid_at, b.accepted_at, b.deadline_at, b.delivered_at, b.auto_accept_at, b.finished_at, b.created_at
FROM boost_orders b JOIN shops s ON s.id = b.shop_id JOIN games g ON g.id = b.game_id JOIN payment_orders p ON p.order_no = b.order_no `

func scanOrder(r interface{ Scan(...any) error }) (Order, error) {
	var o Order
	var paid, accepted, deadline, delivered, autoAccept, finished sql.NullTime
	err := r.Scan(&o.ID, &o.OrderNo, &o.TenantID, &o.ShopID, &o.ShopName, &o.GameID, &o.GameName, &o.ItemID, &o.BuyerID, &o.BoosterID,
		&o.Title, &o.Server, &o.FromRank, &o.ToRank, &o.Steps, &o.AmountCents, &o.RefundedCents, &o.CommissionBps, &o.PromisedHours,
		&o.BuyerNote, &o.DisputeReason, &o.Status, &o.PayStatus, &o.HasAccount,
		&paid, &accepted, &deadline, &delivered, &autoAccept, &finished, &o.CreatedAt)
	o.PaidAt, o.AcceptedAt, o.DeadlineAt = timePtr(paid), timePtr(accepted), timePtr(deadline)
	o.DeliveredAt, o.AutoAcceptAt, o.FinishedAt = timePtr(delivered), timePtr(autoAccept), timePtr(finished)
	return o, mapErr(err)
}

func timePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

func (s *Service) getOrder(ctx context.Context, where string, args ...any) (Order, error) {
	o, err := scanOrder(s.db.QueryRowContext(ctx, orderSelect+where, args...))
	s.markOverdue(&o)
	return o, err
}

func (s *Service) markOverdue(o *Order) {
	o.Overdue = o.Status == StatusInProgress && o.DeadlineAt != nil && s.m.now().After(*o.DeadlineAt)
}

func (s *Service) listOrders(ctx context.Context, where string, args ...any) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx, orderSelect+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		s.markOverdue(&o)
		out = append(out, o)
	}
	return out, rows.Err()
}

// 读之前先让 payment 关掉超时未付的订单，列表里的 closed 才准确。
func (s *Service) closeExpired(ctx context.Context) error {
	_, err := s.m.cfg.Payment.Service().CloseExpired(ctx)
	return err
}

// BuyerOrder 只返回买家自己的订单。
func (s *Service) BuyerOrder(ctx context.Context, buyerID, id uint64) (Order, error) {
	if err := s.closeExpired(ctx); err != nil {
		return Order{}, err
	}
	return s.getOrder(ctx, `WHERE b.id = ? AND b.buyer_id = ?`, id, buyerID)
}

func (s *Service) ListBuyerOrders(ctx context.Context, buyerID uint64) ([]Order, error) {
	if err := s.closeExpired(ctx); err != nil {
		return nil, err
	}
	return s.listOrders(ctx, `WHERE b.buyer_id = ? ORDER BY b.id DESC LIMIT 200`, buyerID)
}

// ListTenantOrders 列出租户的代练订单；status 为空表示全部（不含未支付和已关闭的）。
func (s *Service) ListTenantOrders(ctx context.Context, tenantID uint64, status string) ([]Order, error) {
	if err := s.closeExpired(ctx); err != nil {
		return nil, err
	}
	if status == "" {
		return s.listOrders(ctx, `WHERE b.tenant_id = ? AND b.status NOT IN ('pending_payment', 'closed') ORDER BY b.id DESC LIMIT 200`, tenantID)
	}
	return s.listOrders(ctx, `WHERE b.tenant_id = ? AND b.status = ? ORDER BY b.id DESC LIMIT 200`, tenantID, status)
}

func (s *Service) TenantOrder(ctx context.Context, tenantID, id uint64) (Order, error) {
	return s.getOrder(ctx, `WHERE b.id = ? AND b.tenant_id = ?`, id, tenantID)
}

func (s *Service) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
