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
	"gameplatform/internal/contact"
	"gameplatform/internal/market"
)

// Order 是代练或陪玩订单（Kind）。陪玩订单的 Steps 是购买的小时数，FromRank/ToRank 为空。PayStatus 是对应支付订单的状态，方便前端判断能不能继续付款。
type Order struct {
	ID        uint64 `json:"id"`
	OrderNo   string `json:"order_no"`
	TenantID  uint64 `json:"tenant_id"`
	ShopID    uint64 `json:"shop_id"`
	ShopName  string `json:"shop_name"`
	GameID    uint64 `json:"game_id"`
	GameName  string `json:"game_name"`
	ItemID    uint64 `json:"item_id"`
	Kind      string `json:"kind"`
	BuyerID   uint64 `json:"buyer_id"`
	BoosterID uint64 `json:"booster_id"`
	// DesignatedBoosterID 是买家点名的陪玩师（0 表示没点名，本店打手都能接）
	DesignatedBoosterID uint64 `json:"designated_booster_id"`
	DesignatedNickname  string `json:"designated_nickname"`
	Title               string `json:"title"`
	Server              string `json:"server"`
	FromRank            string `json:"from_rank"`
	ToRank              string `json:"to_rank"`
	Steps               int    `json:"steps"`
	AmountCents         int64  `json:"amount_cents"`
	DepositCents        int64  `json:"deposit_cents"` // 租号押金，含在 AmountCents 里
	// DepositClaimCents 是商家申请扣的押金，等平台裁定
	DepositClaimCents int64      `json:"deposit_claim_cents"`
	RefundedCents     int64      `json:"refunded_cents"`
	CommissionBps     int        `json:"commission_bps"`
	PromisedHours     int        `json:"promised_hours"`
	BuyerNote         string     `json:"buyer_note"`
	DisputeReason     string     `json:"dispute_reason"`
	Status            string     `json:"status"`
	PayStatus         string     `json:"pay_status"`
	HasAccount        bool       `json:"has_account"` // 买家是否交了游戏账号（账号内容不在这里返回）
	PaidAt            *time.Time `json:"paid_at"`
	AcceptedAt        *time.Time `json:"accepted_at"`
	StartedAt         *time.Time `json:"started_at"`  // 陪玩师点“开始陪玩”的时间
	DeadlineAt        *time.Time `json:"deadline_at"` // 接单时间 + 承诺时长
	DeliveredAt       *time.Time `json:"delivered_at"`
	AutoAcceptAt      *time.Time `json:"auto_accept_at"` // 到这个时间买家还没确认就自动验收
	FinishedAt        *time.Time `json:"finished_at"`
	Reviewed          bool       `json:"reviewed"` // 买家已评价
	Overdue           bool       `json:"overdue"`  // 代练中且已过截止时间
	CreatedAt         time.Time  `json:"created_at"`
}

// PlaceOrderInput 是买家下单的输入。价格不由客户端传，服务端按商品重新计算。
type PlaceOrderInput struct {
	BuyerID  uint64
	ItemID   uint64
	Server   string
	FromRank string
	ToRank   string
	Hours    int // 陪玩、租号购买的小时数
	// BoosterID 可选：陪玩单点名的陪玩师，必须是这家店公开了主页的在职打手
	BoosterID uint64
	Account   *Credential // 商品要求交号时必填
	Note      string
}

// PlaceOrder 下单：服务端报价 → 建支付订单（归属卖方租户）→ 建代练订单和加密的账号。
// 返回的代练订单处于“待支付”，买家接着用 /pay/orders/:order_no/pay 付款。
func (s *Service) PlaceOrder(ctx context.Context, in PlaceOrderInput) (Order, error) {
	in.Server, in.Note = strings.TrimSpace(in.Server), strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return Order{}, invalid("备注最多 500 个字")
	}
	in.Note, _ = contact.Mask(in.Note) // 联系方式不经平台，付款后在订单消息里沟通
	kind := KindBoost
	if it, err := s.GetItem(ctx, in.ItemID); err == nil {
		kind = it.Kind
	}
	var it Item
	var game market.Game
	var q Quote
	var title string
	var err error
	if kind == KindCompanion {
		if in.Note == "" {
			return Order{}, invalid("请在备注里留下游戏昵称或 ID，以及方便开黑的时间")
		}
		if it, q, err = s.QuoteCompanion(ctx, in.ItemID, in.Hours); err == nil {
			game, err = s.m.cfg.Market.Service().GetGame(ctx, it.GameID)
			title = fmt.Sprintf("%s 陪玩 %d 小时", game.Name, q.Steps)
		}
		if err == nil && in.BoosterID != 0 {
			b, berr := s.m.cfg.Market.Service().GetBooster(ctx, in.BoosterID)
			if berr != nil || b.TenantID != it.TenantID || b.Status != market.BoosterActive || !b.Listed {
				return Order{}, invalid("这位陪玩师现在不接点单，请换一位或不指定")
			}
			title += "（点名 " + b.Nickname + "）"
		}
	} else if in.BoosterID != 0 {
		return Order{}, invalid("只有陪玩可以指定陪玩师")
	} else if kind == KindSale {
		if it, q, err = s.QuoteSale(ctx, in.ItemID); err == nil {
			game, err = s.m.cfg.Market.Service().GetGame(ctx, it.GameID)
			title = fmt.Sprintf("%s 买号：%s", game.Name, it.Title)
			in.Server, in.Account = "", nil
		}
	} else if kind == KindRental {
		if it, q, err = s.QuoteRental(ctx, in.ItemID, in.Hours); err == nil {
			game, err = s.m.cfg.Market.Service().GetGame(ctx, it.GameID)
			title = fmt.Sprintf("%s 租号 %d 小时", game.Name, q.Steps)
			in.Server, in.Account = "", nil // 账号是商家的，区服跟着账号走
		}
	} else {
		it, game, q, err = s.QuoteItem(ctx, in.ItemID, in.FromRank, in.ToRank)
		title = fmt.Sprintf("%s 代练 %s→%s", game.Name, q.FromRank, q.ToRank)
	}
	if err != nil {
		return Order{}, mapErr(err)
	}
	if blocked, err := s.buyerBlocked(ctx, it.TenantID, in.BuyerID); err != nil {
		return Order{}, err
	} else if blocked {
		return Order{}, errBlocked
	}
	if !hasAccount(kind) && len(game.Attrs.Servers) > 0 && !slices.Contains(game.Attrs.Servers, in.Server) {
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
		if hasAccount(it.Kind) {
			if err := reserveItem(ctx, tx, it.ID, it.Kind); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO boost_orders (order_no, tenant_id, shop_id, game_id, item_id, kind, buyer_id, designated_booster_id, title, server, from_rank, to_rank, steps,
			   amount_cents, deposit_cents, commission_bps, promised_hours, buyer_note, status, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending_payment', ?, ?)`,
			po.OrderNo, it.TenantID, it.ShopID, it.GameID, it.ID, it.Kind, in.BuyerID, sql.NullInt64{Int64: int64(in.BoosterID), Valid: in.BoosterID != 0},
			title, in.Server, q.FromRank, q.ToRank, q.Steps, q.AmountCents, q.DepositCents, bps, q.PromisedHours, in.Note, now, now)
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
	var kind string
	if err := tx.QueryRowContext(ctx, `SELECT id, tenant_id, buyer_id, kind FROM boost_orders WHERE order_no = ?`, o.OrderNo).
		Scan(&id, &tenantID, &buyerID, &kind); err != nil {
		return err
	}
	if err := m.Service().postPaid(ctx, tx, id, tenantID, o.AmountCents); err != nil {
		return err
	}
	switch kind {
	case KindRental:
		if err := m.startRental(ctx, tx, o.OrderNo, paidAt); err != nil {
			return err
		}
	case KindSale:
		if err := m.startSale(ctx, tx, o.OrderNo, paidAt); err != nil {
			return err
		}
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
const orderSelect = `SELECT b.id, b.order_no, b.tenant_id, b.shop_id, s.name, b.game_id, g.name, b.item_id, b.kind, b.buyer_id, IFNULL(b.booster_id, 0),
 IFNULL(b.designated_booster_id, 0), IFNULL((SELECT d.nickname FROM boosters d WHERE d.id = b.designated_booster_id), ''), b.title, b.server, b.from_rank, b.to_rank, b.steps, b.amount_cents, b.deposit_cents, b.deposit_claim_cents, b.refunded_cents, b.commission_bps, b.promised_hours,
 b.buyer_note, b.dispute_reason, IF(b.status = 'pending_payment' AND p.status = 'closed', 'closed', b.status), p.status,
 EXISTS (SELECT 1 FROM boost_credentials c WHERE c.boost_order_id = b.id),
 EXISTS (SELECT 1 FROM boost_reviews r WHERE r.order_id = b.id),
 b.paid_at, b.accepted_at, b.started_at, b.deadline_at, b.delivered_at, b.auto_accept_at, b.finished_at, b.created_at
FROM boost_orders b JOIN shops s ON s.id = b.shop_id JOIN games g ON g.id = b.game_id JOIN payment_orders p ON p.order_no = b.order_no `

func scanOrder(r interface{ Scan(...any) error }) (Order, error) {
	var o Order
	var paid, accepted, started, deadline, delivered, autoAccept, finished sql.NullTime
	err := r.Scan(&o.ID, &o.OrderNo, &o.TenantID, &o.ShopID, &o.ShopName, &o.GameID, &o.GameName, &o.ItemID, &o.Kind, &o.BuyerID, &o.BoosterID,
		&o.DesignatedBoosterID, &o.DesignatedNickname, &o.Title, &o.Server, &o.FromRank, &o.ToRank, &o.Steps, &o.AmountCents, &o.DepositCents, &o.DepositClaimCents, &o.RefundedCents, &o.CommissionBps, &o.PromisedHours,
		&o.BuyerNote, &o.DisputeReason, &o.Status, &o.PayStatus, &o.HasAccount, &o.Reviewed,
		&paid, &accepted, &started, &deadline, &delivered, &autoAccept, &finished, &o.CreatedAt)
	o.PaidAt, o.AcceptedAt, o.StartedAt, o.DeadlineAt = timePtr(paid), timePtr(accepted), timePtr(started), timePtr(deadline)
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
	o.Overdue = o.Status == StatusInProgress && o.Kind != KindRental && o.DeadlineAt != nil && s.m.now().After(*o.DeadlineAt)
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

func (s *Service) ListBuyerOrders(ctx context.Context, buyerID uint64, q ListQuery) (OrderPage, error) {
	if err := s.closeExpired(ctx); err != nil {
		return OrderPage{}, err
	}
	q.TenantID = 0
	return s.page(ctx, "b.buyer_id = ?", []any{buyerID}, q)
}

// ListTenantOrders 列出租户的代练订单，不含未支付和已关闭的（那些是买家下单没付款，商家不用管）。
func (s *Service) ListTenantOrders(ctx context.Context, tenantID uint64, q ListQuery) (OrderPage, error) {
	if err := s.closeExpired(ctx); err != nil {
		return OrderPage{}, err
	}
	q.TenantID = 0
	return s.page(ctx, "b.tenant_id = ? AND b.status NOT IN ('pending_payment', 'closed')", []any{tenantID}, q)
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
