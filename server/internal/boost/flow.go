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
	"gameplatform/internal/media"
)

// StatusRefunding 是退款进行中的过渡状态：先占住订单，防止退款期间又被接单或验收。
const StatusRefunding = "refunding"

var (
	ErrWrongState = errors.New("boost: order state does not allow this")
	ErrNotBooster = errors.New("boost: not an active booster of this tenant")
	// ErrDesignated：买家点名了陪玩师，只能派给 Ta
	ErrDesignated = errors.New("boost: order is designated to another booster")
)

// Actor 是执行操作的人。Role: buyer / booster / tenant / platform / system。
type Actor struct {
	UserID uint64
	Role   string
}

var System = Actor{Role: "system"}

// Event 是订单的一条操作记录。
type Event struct {
	ID        uint64    `json:"id"`
	ActorID   uint64    `json:"actor_id"`
	ActorRole string    `json:"actor_role"`
	Type      string    `json:"type"`
	Note      string    `json:"note"`
	Images    []string  `json:"images"`
	CreatedAt time.Time `json:"created_at"`
}

// Evidence 是说明文字加截图地址（截图先上传到对象存储，这里只存地址）。
type Evidence struct {
	Note   string   `json:"note"`
	Images []string `json:"images"`
}

// checkEvidence 校验说明和截图；截图必须是 userID 本人上传的。
func (s *Service) checkEvidence(e *Evidence, userID uint64, needImage bool) error {
	if err := e.validate(needImage); err != nil {
		return err
	}
	if err := s.m.cfg.Media.CheckImages(userID, media.PurposeEvidence, e.Images); err != nil {
		return invalid("截图需要通过上传接口上传")
	}
	return nil
}

func (e *Evidence) validate(needImage bool) error {
	e.Note = strings.TrimSpace(e.Note)
	switch {
	case utf8.RuneCountInString(e.Note) > 1000:
		return invalid("说明最多 1000 个字")
	case len(e.Images) > 9:
		return invalid("截图最多 9 张")
	case needImage && len(e.Images) == 0:
		return invalid("请上传至少一张截图")
	}
	for _, u := range e.Images {
		if u == "" || len(u) > 512 {
			return invalid("截图地址不正确")
		}
	}
	return nil
}

// locked 是事务里锁住的订单关键字段。
type locked struct {
	ID            uint64
	OrderNo       string
	TenantID      uint64
	BuyerID       uint64
	BoosterID     uint64
	Status        string
	AmountCents   int64
	RefundedCents int64
	CommissionBps int
	PromisedHours int
	Kind          string
	StartedAt     sql.NullTime
	DepositCents  int64
	Designated    uint64 // 买家点名的陪玩师
}

func lockOrder(ctx context.Context, tx *sql.Tx, id uint64) (locked, error) {
	var o locked
	err := tx.QueryRowContext(ctx,
		`SELECT id, order_no, tenant_id, buyer_id, IFNULL(booster_id, 0), status, amount_cents, refunded_cents, commission_bps, promised_hours,
		   kind, started_at, deposit_cents, IFNULL(designated_booster_id, 0)
		 FROM boost_orders WHERE id = ? FOR UPDATE`, id).
		Scan(&o.ID, &o.OrderNo, &o.TenantID, &o.BuyerID, &o.BoosterID, &o.Status, &o.AmountCents, &o.RefundedCents, &o.CommissionBps, &o.PromisedHours,
			&o.Kind, &o.StartedAt, &o.DepositCents, &o.Designated)
	return o, mapErr(err)
}

// addEvent 记一条操作记录，并给相关的人发站内通知。
func (m *Module) addEvent(ctx context.Context, tx *sql.Tx, orderID uint64, a Actor, typ string, ev Evidence, now time.Time) error {
	var images any
	if len(ev.Images) > 0 {
		b, _ := json.Marshal(ev.Images)
		images = string(b)
	}
	var actor sql.NullInt64
	if a.UserID != 0 {
		actor = sql.NullInt64{Int64: int64(a.UserID), Valid: true}
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO boost_events (boost_order_id, actor_id, actor_role, type, note, images, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		orderID, actor, a.Role, typ, ev.Note, images, now)
	if err != nil {
		return err
	}
	return m.notifyEvent(ctx, tx, orderID, a, typ)
}

// step 在事务里锁住订单，确认 check 通过（通常是检查状态和身份），执行 apply 并记一条事件。
func (s *Service) step(ctx context.Context, id uint64, a Actor, typ string, ev Evidence,
	check func(o locked) error, apply func(tx *sql.Tx, o locked, now time.Time) error) (Order, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		o, err := lockOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := check(o); err != nil {
			return err
		}
		now := s.m.now()
		if apply != nil {
			if err := apply(tx, o, now); err != nil {
				return err
			}
		}
		return s.m.addEvent(ctx, tx, id, a, typ, ev, now)
	})
	if err != nil {
		return Order{}, err
	}
	return s.getOrder(ctx, `WHERE b.id = ?`, id)
}

func inStatus(o locked, allowed ...string) error {
	if !slices.Contains(allowed, o.Status) {
		return ErrWrongState
	}
	return nil
}

// ---------- 接单 ----------

// startWork 把订单交给打手：记录接单时间、截止时间（接单时间 + 承诺时长）和打手此时的分成比例。
func startWork(ctx context.Context, tx *sql.Tx, o locked, boosterID uint64, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE boost_orders SET status = 'in_progress', booster_id = ?, booster_share_bps = (SELECT share_bps FROM boosters WHERE id = ?),
 accepted_at = ?, deadline_at = ?, updated_at = ? WHERE id = ?`,
		boosterID, boosterID, now, now.Add(time.Duration(o.PromisedHours)*time.Hour), now, o.ID)
	return err
}

// tenantBooster 确认打手属于该租户且可以接单。
func (s *Service) tenantBooster(ctx context.Context, tenantID, boosterID uint64) (market.Booster, error) {
	b, err := s.m.cfg.Market.Service().GetBooster(ctx, boosterID)
	if err != nil || b.TenantID != tenantID || b.Status != market.BoosterActive {
		return b, ErrNotBooster
	}
	return b, nil
}

// Assign 租户后台派单给自己的打手。
func (s *Service) Assign(ctx context.Context, tenantID, id, boosterID uint64, a Actor) (Order, error) {
	if _, err := s.tenantBooster(ctx, tenantID, boosterID); err != nil {
		return Order{}, err
	}
	return s.step(ctx, id, a, "assigned", Evidence{Note: fmt.Sprintf("派单给打手 #%d", boosterID)},
		func(o locked) error {
			if o.TenantID != tenantID {
				return ErrNotFound
			}
			if o.Kind == KindRental || o.Kind == KindSale {
				return ErrWrongState // 租号、卖号付款即发货，不用接单
			}
			if o.Designated != 0 && o.Designated != boosterID {
				return ErrDesignated
			}
			return inStatus(o, StatusWaiting)
		},
		func(tx *sql.Tx, o locked, now time.Time) error { return startWork(ctx, tx, o, boosterID, now) })
}

// MyBooster 返回用户的打手身份，必须是可接单状态。
func (s *Service) MyBooster(ctx context.Context, userID uint64) (market.Booster, error) {
	b, err := s.m.cfg.Market.Service().BoosterOfUser(ctx, userID)
	if err != nil || b.Status != market.BoosterActive {
		return b, ErrNotBooster
	}
	return b, nil
}

// Accept 打手从本租户的待接单里抢单。一期只有租户打手；公共打手（TenantID 为 0）以后开放。
func (s *Service) Accept(ctx context.Context, userID, id uint64) (Order, error) {
	b, err := s.MyBooster(ctx, userID)
	if err != nil {
		return Order{}, err
	}
	return s.step(ctx, id, Actor{UserID: userID, Role: "booster"}, "accepted", Evidence{},
		func(o locked) error {
			if b.TenantID == 0 || o.TenantID != b.TenantID || (o.Designated != 0 && o.Designated != b.ID) {
				return ErrNotFound // 点名单只有被点的陪玩师能接
			}
			if o.Kind == KindRental || o.Kind == KindSale {
				return ErrWrongState // 租号、卖号付款即发货，不用接单
			}
			return inStatus(o, StatusWaiting)
		},
		func(tx *sql.Tx, o locked, now time.Time) error { return startWork(ctx, tx, o, b.ID, now) })
}

// ---------- 代练中 ----------

func (s *Service) myOrderAsBooster(b market.Booster, allowed ...string) func(o locked) error {
	return func(o locked) error {
		if o.BoosterID != b.ID {
			return ErrNotFound
		}
		return inStatus(o, allowed...)
	}
}

// Credential 打手查看买家的游戏账号。只有接单打手、只在代练中可以看，每次查看都留记录。
func (s *Service) Credential(ctx context.Context, userID, id uint64) (Credential, error) {
	b, err := s.MyBooster(ctx, userID)
	if err != nil {
		return Credential{}, err
	}
	o, err := s.step(ctx, id, Actor{UserID: userID, Role: "booster"}, "credential_viewed", Evidence{},
		s.myOrderAsBooster(b, StatusInProgress), nil)
	if err != nil {
		return Credential{}, err
	}
	var sealed []byte
	if err := s.db.QueryRowContext(ctx, `SELECT ciphertext FROM boost_credentials WHERE boost_order_id = ?`, id).Scan(&sealed); err != nil {
		return Credential{}, mapErr(err)
	}
	return s.m.open(sealed, o.OrderNo)
}

// Progress 打手上报进度（截图），订单状态不变。
func (s *Service) Progress(ctx context.Context, userID, id uint64, ev Evidence) (Order, error) {
	if err := s.checkEvidence(&ev, userID, true); err != nil {
		return Order{}, err
	}
	b, err := s.MyBooster(ctx, userID)
	if err != nil {
		return Order{}, err
	}
	return s.step(ctx, id, Actor{UserID: userID, Role: "booster"}, "progress", ev, s.myOrderAsBooster(b, StatusInProgress), nil)
}

// Deliver 打手交付（陪玩是“结束陪玩”）。代练必须附截图；陪玩截图可选，但要先点过开始。
// 买家在自动验收时限内（见 autoAcceptAfter）不确认也不申诉，就自动验收。
func (s *Service) Deliver(ctx context.Context, userID, id uint64, ev Evidence) (Order, error) {
	if err := s.checkEvidence(&ev, userID, false); err != nil {
		return Order{}, err
	}
	b, err := s.MyBooster(ctx, userID)
	if err != nil {
		return Order{}, err
	}
	asBooster := s.myOrderAsBooster(b, StatusInProgress)
	return s.step(ctx, id, Actor{UserID: userID, Role: "booster"}, "delivered", ev,
		func(o locked) error {
			if err := asBooster(o); err != nil {
				return err
			}
			switch {
			case o.Kind == KindCompanion && !o.StartedAt.Valid:
				return invalid("请先点“开始陪玩”")
			case o.Kind != KindCompanion && len(ev.Images) == 0:
				return invalid("请上传至少一张截图")
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			_, err := tx.ExecContext(ctx,
				`UPDATE boost_orders SET status = 'delivered', delivered_at = ?, auto_accept_at = ?, updated_at = ? WHERE id = ?`,
				now, now.Add(s.m.autoAcceptAfter(o.Kind)), now, o.ID)
			return err
		})
}

// ---------- 买家 ----------

func buyerOwns(buyerID uint64, allowed ...string) func(o locked) error {
	return func(o locked) error {
		if o.BuyerID != buyerID {
			return ErrNotFound
		}
		return inStatus(o, allowed...)
	}
}

// finish 把订单标记为完成、删掉游戏账号并分账。
func (s *Service) finish(ctx context.Context, tx *sql.Tx, o locked, now time.Time) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE boost_orders SET status = 'completed', finished_at = ?, updated_at = ? WHERE id = ?`, now, now, o.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM boost_credentials WHERE boost_order_id = ?`, o.ID); err != nil {
		return err
	}
	if o.Kind == KindSale {
		// 账号已经归买家，商家留的账号密码没用了
		if _, err := tx.ExecContext(ctx, `DELETE ra FROM rental_accounts ra JOIN boost_orders b ON b.item_id = ra.item_id WHERE b.id = ?`, o.ID); err != nil {
			return err
		}
	}
	return s.settle(ctx, tx, o)
}

// Confirm 买家确认验收，订单完成（之后进入结算）。
func (s *Service) Confirm(ctx context.Context, buyerID, id uint64) (Order, error) {
	owns := buyerOwns(buyerID, StatusDelivered)
	return s.step(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, "confirmed", Evidence{},
		func(o locked) error {
			if err := owns(o); err != nil {
				return err
			}
			if o.Kind == KindRental {
				return ErrWrongState // 租号由商家验号
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error { return s.finish(ctx, tx, o, now) })
}

// Dispute 买家申诉。代练中和待验收都可以申诉；申诉期间资金保持冻结，等租户退款或平台裁定。
func (s *Service) Dispute(ctx context.Context, buyerID, id uint64, ev Evidence) (Order, error) {
	if err := s.checkEvidence(&ev, buyerID, false); err != nil {
		return Order{}, err
	}
	if ev.Note == "" {
		return Order{}, invalid("请说明申诉原因")
	}
	return s.step(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, "disputed", ev, buyerOwns(buyerID, StatusInProgress, StatusDelivered),
		func(tx *sql.Tx, o locked, now time.Time) error {
			_, err := tx.ExecContext(ctx, `UPDATE boost_orders SET status = 'disputed', dispute_reason = ?, updated_at = ? WHERE id = ?`,
				ev.Note, now, o.ID)
			return err
		})
}

// Cancel 买家在没人接单前取消，全额退款。
// reason 是买家选的取消原因（可以为空），写进订单记录给商家看；联系方式会被打码。
func (s *Service) Cancel(ctx context.Context, buyerID, id uint64, reason string) (Order, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 50 {
		return Order{}, invalid("取消原因最多 50 个字")
	}
	note := "买家在接单前取消"
	if reason != "" {
		reason, _ = contact.Mask(reason)
		note += "：" + reason
	}
	return s.refund(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, 0, Evidence{Note: note}, buyerOwns(buyerID, StatusWaiting))
}

// ---------- 退款和裁定 ----------

// TenantRefund 租户主动退款（协商一致）。amount 为 0 表示退还全部剩余金额；部分退款后订单按完成处理。
func (s *Service) TenantRefund(ctx context.Context, tenantID, id uint64, amount int64, a Actor, ev Evidence) (Order, error) {
	if err := s.checkEvidence(&ev, a.UserID, false); err != nil {
		return Order{}, err
	}
	return s.refund(ctx, id, a, amount, ev, func(o locked) error {
		if o.TenantID != tenantID {
			return ErrNotFound
		}
		return inStatus(o, StatusWaiting, StatusInProgress, StatusDelivered, StatusDisputed)
	})
}

// Resolve 平台裁定申诉：refundCents 为 0 表示判给商家（全额放款），等于订单金额表示全额退款，介于之间为部分退款。
func (s *Service) Resolve(ctx context.Context, id uint64, refundCents int64, a Actor, ev Evidence) (Order, error) {
	if err := s.checkEvidence(&ev, a.UserID, false); err != nil {
		return Order{}, err
	}
	if ev.Note == "" {
		return Order{}, invalid("请填写裁定说明")
	}
	if refundCents < 0 {
		return Order{}, invalid("退款金额不能为负")
	}
	check := func(o locked) error { return inStatus(o, StatusDisputed) }
	if refundCents == 0 {
		return s.step(ctx, id, a, "resolved_release", ev, check,
			func(tx *sql.Tx, o locked, now time.Time) error { return s.finish(ctx, tx, o, now) })
	}
	return s.refund(ctx, id, a, refundCents, ev, check)
}

// refund 退款并结束订单：
//  1. 事务里锁订单、检查、改为 refunding（防止退款期间被接单或验收）；
//  2. 调 payment 退款（渠道调用不放在事务里）；
//  3. 成功：累计退款，全退完是 refunded，否则是 completed；失败：恢复原状态。
func (s *Service) refund(ctx context.Context, id uint64, a Actor, amount int64, ev Evidence, check func(o locked) error) (Order, error) {
	var o locked
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if o, err = lockOrder(ctx, tx, id); err != nil {
			return err
		}
		if err := check(o); err != nil {
			return err
		}
		remaining := o.AmountCents - o.RefundedCents
		if amount == 0 {
			amount = remaining
		}
		if amount <= 0 || amount > remaining {
			return invalid("退款金额超过可退金额")
		}
		now := s.m.now()
		if _, err := tx.ExecContext(ctx, `UPDATE boost_orders SET status = 'refunding', refund_prev_status = ?, updated_at = ? WHERE id = ?`, o.Status, now, id); err != nil {
			return err
		}
		return s.m.addEvent(ctx, tx, id, a, "refund_requested", Evidence{Note: fmt.Sprintf("申请退款 %d 分。%s", amount, ev.Note), Images: ev.Images}, now)
	})
	if err != nil {
		return Order{}, err
	}

	rf, perr := s.m.cfg.Payment.Service().RefundBusinessOrder(ctx, payment.RefundRequest{
		OrderNo: o.OrderNo, AmountCents: amount, OperatorID: a.UserID, Reason: ev.Note,
	})
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.m.now()
		cur, err := lockOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status != StatusRefunding {
			return nil // 异步退款结果已经由 OnRefundFinished 处理过了
		}
		switch {
		case perr != nil:
			return s.restoreAfterRefundFailed(ctx, tx, cur, o.Status, perr.Error(), now)
		case rf.Status != payment.RefundSuccess:
			// 渠道异步处理：保持 refunding，结果由 payment.SyncRefunds 查到后经 OnRefundFinished 写回。
			return s.m.addEvent(ctx, tx, id, System, "refund_processing", Evidence{Note: "渠道已受理，等待结果"}, now)
		}
		return s.applyRefund(ctx, tx, cur, rf, a, now)
	})
	if err != nil {
		slog.Error("boost: record refund result", "order", o.OrderNo, "payment_err", perr, "err", err)
		return Order{}, err
	}
	if perr != nil {
		return Order{}, fmt.Errorf("boost: refund: %w", perr)
	}
	return s.getOrder(ctx, `WHERE b.id = ?`, id)
}

// applyRefund 记一笔成功的退款：累计退款金额，全退完是 refunded，否则按完成分账；删除游戏账号。
// o 是加锁读出的、状态为 refunding 的订单。
func (s *Service) applyRefund(ctx context.Context, tx *sql.Tx, o locked, rf payment.Refund, a Actor, now time.Time) error {
	amount := rf.AmountCents
	status := StatusCompleted
	if o.RefundedCents+amount >= o.AmountCents {
		status = StatusRefunded
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE boost_orders SET status = ?, refund_prev_status = '', refunded_cents = refunded_cents + ?, finished_at = ?, updated_at = ? WHERE id = ?`,
		status, amount, now, now, o.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM boost_credentials WHERE boost_order_id = ?`, o.ID); err != nil {
		return err
	}
	if err := s.postRefund(ctx, tx, o, rf); err != nil {
		return err
	}
	if status == StatusCompleted {
		o.RefundedCents += amount
		if err := s.settle(ctx, tx, o); err != nil {
			return err
		}
	}
	return s.m.addEvent(ctx, tx, o.ID, a, "refunded", Evidence{Note: fmt.Sprintf("已退款 %d 分，订单%s", amount, map[string]string{
		StatusRefunded: "全额退款结束", StatusCompleted: "部分退款后完成"}[status])}, now)
}

// restoreAfterRefundFailed 退款失败，订单回到退款前的状态。
func (s *Service) restoreAfterRefundFailed(ctx context.Context, tx *sql.Tx, o locked, prev, reason string, now time.Time) error {
	if prev == "" || prev == StatusRefunding {
		prev = StatusDisputed // 不知道原状态时交给平台处理
	}
	if _, err := tx.ExecContext(ctx, `UPDATE boost_orders SET status = ?, refund_prev_status = '', updated_at = ? WHERE id = ?`, prev, now, o.ID); err != nil {
		return err
	}
	return s.m.addEvent(ctx, tx, o.ID, System, "refund_failed", Evidence{Note: reason}, now)
}

// OnRefundFinished 用作 payment.Config.OnRefundFinished：渠道异步退款有结果后，写回代练订单和账本。
func (m *Module) OnRefundFinished(ctx context.Context, tx *sql.Tx, po payment.Order, rf payment.Refund) error {
	if !isBoost(po) {
		return nil
	}
	var id uint64
	var prev string
	if err := tx.QueryRowContext(ctx, `SELECT id, refund_prev_status FROM boost_orders WHERE order_no = ?`, po.OrderNo).Scan(&id, &prev); err != nil {
		return err
	}
	o, err := lockOrder(ctx, tx, id)
	if err != nil {
		return err
	}
	if o.Status != StatusRefunding {
		slog.Error("boost: refund finished but order is not refunding", "order", o.OrderNo, "status", o.Status, "refund", rf.RefundNo, "result", rf.Status)
		return nil
	}
	s, now := m.Service(), m.now()
	if rf.Status == payment.RefundSuccess {
		return s.applyRefund(ctx, tx, o, rf, System, now)
	}
	return s.restoreAfterRefundFailed(ctx, tx, o, prev, "渠道退款失败，订单已恢复，可以重新发起退款", now)
}

// ---------- 超时自动处理 ----------

// SweepResult 是一次自动处理的结果。
type SweepResult struct {
	AutoRefunded   int
	AutoConfirmed  int // 含租号自动退押金
	RentalsExpired int
}

// Sweep 处理超时订单：付款后 AcceptTimeout 内无人接单的自动全额退款；交付后到点没确认的自动验收。
// 每笔订单的处理都带状态条件，多个实例同时跑也不会重复处理。由后台定时调用。
func (s *Service) Sweep(ctx context.Context) (SweepResult, error) {
	var res SweepResult
	now := s.m.now()
	ids, err := s.ids(ctx, `SELECT id FROM boost_orders WHERE status = 'waiting' AND (paid_at <= ? OR kind IN ('rental', 'sale')) ORDER BY id LIMIT 200`, now.Add(-s.m.cfg.AcceptTimeout))
	if err != nil {
		return res, err
	}
	for _, id := range ids {
		_, err := s.refund(ctx, id, System, 0, Evidence{Note: "超时无人接单，自动全额退款"}, func(o locked) error { return inStatus(o, StatusWaiting) })
		switch {
		case err == nil:
			res.AutoRefunded++
		case errors.Is(err, ErrWrongState): // 刚被接单，跳过
		default:
			slog.Error("boost: auto refund", "order", id, "err", err)
		}
	}
	ids, err = s.ids(ctx, `SELECT id FROM boost_orders WHERE status = 'delivered' AND kind <> 'rental' AND auto_accept_at <= ? ORDER BY id LIMIT 200`, now)
	if err != nil {
		return res, err
	}
	for _, id := range ids {
		_, err := s.step(ctx, id, System, "auto_confirmed", Evidence{Note: "买家超时未确认，自动验收"},
			func(o locked) error { return inStatus(o, StatusDelivered) },
			func(tx *sql.Tx, o locked, now time.Time) error { return s.finish(ctx, tx, o, now) })
		switch {
		case err == nil:
			res.AutoConfirmed++
		case errors.Is(err, ErrWrongState):
		default:
			slog.Error("boost: auto confirm", "order", id, "err", err)
		}
	}
	return res, s.sweepRentals(ctx, now, &res)
}

// RunSweeper 每隔 every 调用一次 Sweep，直到 ctx 结束。
func (s *Service) RunSweeper(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if r, err := s.Sweep(ctx); err != nil {
				slog.Error("boost: sweep", "err", err)
			} else if r.AutoRefunded+r.AutoConfirmed > 0 {
				slog.Info("boost: sweep", "auto_refunded", r.AutoRefunded, "auto_confirmed", r.AutoConfirmed)
			}
		}
	}
}

func (s *Service) ids(ctx context.Context, q string, args ...any) ([]uint64, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ---------- 查询 ----------

// Events 列出订单的操作记录。
func (s *Service) Events(ctx context.Context, id uint64) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, IFNULL(actor_id, 0), actor_role, type, note, images, created_at FROM boost_events WHERE boost_order_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var images []byte
		if err := rows.Scan(&e.ID, &e.ActorID, &e.ActorRole, &e.Type, &e.Note, &images, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Images = []string{}
		if len(images) > 0 {
			json.Unmarshal(images, &e.Images)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Pool 列出打手所在租户的待接单订单：没点名的，和点名要自己的。
func (s *Service) Pool(ctx context.Context, userID uint64) ([]Order, error) {
	b, err := s.MyBooster(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.listOrders(ctx, `WHERE b.tenant_id = ? AND b.status = 'waiting' AND b.kind NOT IN ('rental', 'sale')
 AND (b.designated_booster_id IS NULL OR b.designated_booster_id = ?) ORDER BY b.paid_at, b.id LIMIT 200`, b.TenantID, b.ID)
}

// BoosterOrders 列出打手接过的订单。
func (s *Service) BoosterOrders(ctx context.Context, userID uint64, q ListQuery) (OrderPage, error) {
	b, err := s.m.cfg.Market.Service().BoosterOfUser(ctx, userID)
	if err != nil {
		return OrderPage{}, ErrNotBooster
	}
	q.TenantID = 0
	return s.page(ctx, "b.booster_id = ?", []any{b.ID}, q)
}

// BoosterOrder 打手查看自己接的订单。
func (s *Service) BoosterOrder(ctx context.Context, userID, id uint64) (Order, error) {
	b, err := s.m.cfg.Market.Service().BoosterOfUser(ctx, userID)
	if err != nil {
		return Order{}, ErrNotBooster
	}
	return s.getOrder(ctx, `WHERE b.id = ? AND b.booster_id = ?`, id, b.ID)
}

// PlatformOrders 平台查看全部代练订单，可以按商家、状态筛选和搜索。
func (s *Service) PlatformOrders(ctx context.Context, q ListQuery) (OrderPage, error) {
	if err := s.closeExpired(ctx); err != nil {
		return OrderPage{}, err
	}
	return s.page(ctx, "TRUE", nil, q)
}

func (s *Service) GetOrder(ctx context.Context, id uint64) (Order, error) {
	return s.getOrder(ctx, `WHERE b.id = ?`, id)
}
