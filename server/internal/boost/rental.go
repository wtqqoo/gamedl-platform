package boost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// 租号（kind = rental）也共用商品、订单和流转，区别在这里：
//
//	商品      一个租号商品就是店铺的一个游戏账号，商家发布时填账号密码（加密保存，见 rental_accounts）
//	计价      按小时：每小时价格 × 小时数（1 到 168 小时），另收押金；买家付款 = 租金 + 押金
//	独占      同一个账号同一时间只租给一个人：下单时锁住商品，有进行中或待付款的订单就不能再下单
//	发货      付款即开始租期，不用接单：截止时间 = 付款时间 + 小时数；租期内买家能查看账号密码（每次查看都记录）
//	归还      买家提前归还，或到期由系统自动收回，订单进入“待验号”，买家从此看不到账号
//	验号      商家在 RentalCheckAfter（默认 24 小时）内登录检查并改密码：
//	          验号通过 → 原路退还押金，订单完成，租金按抽佣结算；
//	          发现问题 → 申请扣押金（写明原因，截图可选），订单进入申诉，由平台裁定退多少；
//	          到时间不处理 → 自动全额退还押金
//	抽佣      和其他业务一样用商家的抽佣比例；被扣的押金也算商家收入，一起抽佣
const (
	KindRental = "rental"

	maxRentalHours  = 168     // 一次最多租 7 天
	maxDepositCents = 500_000 // 押金最多 5000 元
)

// ErrRented 是账号正在出租或有人正在下单。
var ErrRented = errors.New("boost: account is rented")

// rentalAAD 是租号账号密文的附加数据：密文换到别的商品上无法解密。
func rentalAAD(itemID uint64) string { return "rental-item-" + strconv.FormatUint(itemID, 10) }

func (in *ItemInput) validateRental() error {
	switch {
	case in.HourPriceCents <= 0 || in.HourPriceCents > maxHourCents:
		return invalid("每小时租金必须在 0.01 到 1000 元之间")
	case in.MinHours < 1 || in.MaxHours > maxRentalHours || in.MinHours > in.MaxHours:
		return invalid("可租小时数必须在 1 到 168 之间，且最少不能大于最多")
	case in.DepositCents < 0 || in.DepositCents > maxDepositCents:
		return invalid("押金必须在 0 到 5000 元之间")
	}
	if in.Account != nil {
		if err := in.Account.validateAccount(); err != nil {
			return err
		}
	}
	in.StepPrices = map[string]int64{}
	in.HoursPerStep = 1
	in.RequireAccount = false
	return nil
}

// validateAccount 检查租号、卖号商品自带的账号密码。
func (c *Credential) validateAccount() error {
	c.Account, c.Note = strings.TrimSpace(c.Account), strings.TrimSpace(c.Note)
	switch {
	case c.Account == "" || c.Password == "":
		return invalid("请填写游戏账号和密码")
	case len(c.Account) > 128 || len(c.Password) > 128 || utf8.RuneCountInString(c.Note) > 200:
		return invalid("账号、密码最多 128 个字符，账号说明最多 200 个字")
	}
	return nil
}

// saveRentalAccount 加密保存租号商品的账号密码。
func (s *Service) saveRentalAccount(ctx context.Context, tx *sql.Tx, itemID uint64, c Credential, now time.Time) error {
	sealed, err := s.m.seal(c, rentalAAD(itemID))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO rental_accounts (item_id, ciphertext, updated_at) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE ciphertext = VALUES(ciphertext), updated_at = VALUES(updated_at)`, itemID, sealed, now)
	return err
}

// activeRental 是占着账号的订单条件：已付款还没结束的，或待付款且支付单没关闭的。b 是 boost_orders 的别名。
const activeRental = `(b.status IN ('in_progress', 'delivered', 'disputed', 'refunding')
 OR (b.status = 'pending_payment' AND EXISTS (SELECT 1 FROM payment_orders p WHERE p.order_no = b.order_no AND p.status = 'pending')))`

// QuoteRental 给买家报租号价。
func (s *Service) QuoteRental(ctx context.Context, itemID uint64, hours int) (Item, Quote, error) {
	it, _, err := s.sellableItem(ctx, itemID, KindRental)
	if err != nil {
		return Item{}, Quote{}, err
	}
	if hours < it.MinHours || hours > it.MaxHours {
		return Item{}, Quote{}, ErrNotOffered
	}
	if it.Rented {
		return Item{}, Quote{}, ErrRented
	}
	return it, Quote{
		Steps: hours, AmountCents: it.HourPriceCents*int64(hours) + it.DepositCents, DepositCents: it.DepositCents,
		PromisedHours: hours, Breakdown: []Price{},
	}, nil
}

// QuoteHours 按小时报价，按商品类型分到陪玩或租号。
func (s *Service) QuoteHours(ctx context.Context, itemID uint64, hours int) (Quote, error) {
	it, err := s.GetItem(ctx, itemID)
	if err != nil {
		return Quote{}, err
	}
	var q Quote
	if it.Kind == KindRental {
		_, q, err = s.QuoteRental(ctx, itemID, hours)
	} else {
		_, q, err = s.QuoteCompanion(ctx, itemID, hours)
	}
	return q, err
}

// reserveItem 在下单事务里锁住租号或卖号商品，确认账号没有被占着；卖号成交过的也不能再卖。
func reserveItem(ctx context.Context, tx *sql.Tx, itemID uint64, kind string) error {
	var id uint64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM boost_items WHERE id = ? FOR UPDATE`, itemID).Scan(&id); err != nil {
		return mapErr(err)
	}
	var busy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = ? AND `+activeRental+`)`, itemID).
		Scan(&busy); err != nil {
		return err
	}
	if busy {
		if kind == KindSale {
			return ErrSold
		}
		return ErrRented
	}
	if kind == KindSale {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = ? AND b.status = 'completed')`, itemID).
			Scan(&busy); err != nil {
			return err
		}
		if busy {
			return ErrSold
		}
	}
	return nil
}

// startRental 在 OnPaid 的事务里开始租期。万一同一个账号已经租出去了（支付单关闭后又付款成功这种极少见的情况），
// 订单留在“待接单”，由 Sweep 马上全额退款。
func (m *Module) startRental(ctx context.Context, tx *sql.Tx, orderNo string, paidAt time.Time) error {
	var id, itemID uint64
	var hours int
	if err := tx.QueryRowContext(ctx, `SELECT id, item_id, steps FROM boost_orders WHERE order_no = ?`, orderNo).Scan(&id, &itemID, &hours); err != nil {
		return err
	}
	var busy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = ? AND b.id <> ?
 AND b.status IN ('in_progress', 'delivered', 'disputed', 'refunding'))`, itemID, id).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return m.addEvent(ctx, tx, id, System, "rental_conflict", Evidence{Note: "账号已被别人租走，将自动全额退款"}, m.now())
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE boost_orders SET status = 'in_progress', accepted_at = ?, started_at = ?, deadline_at = ?, updated_at = ? WHERE id = ?`,
		paidAt, paidAt, paidAt.Add(time.Duration(hours)*time.Hour), m.now(), id)
	return err
}

func buyerRental(buyerID uint64, allowed ...string) func(o locked) error {
	owns := buyerOwns(buyerID, allowed...)
	return func(o locked) error {
		if err := owns(o); err != nil {
			return err
		}
		if o.Kind != KindRental {
			return ErrWrongState
		}
		return nil
	}
}

// RentalAccount 买家查看商品的账号密码，每次查看都留记录：租号只在租期内，卖号在付款后、确认收货前。
func (s *Service) RentalAccount(ctx context.Context, buyerID, id uint64) (Credential, error) {
	var itemID uint64
	if err := s.db.QueryRowContext(ctx, `SELECT item_id FROM boost_orders WHERE id = ? AND buyer_id = ?`, id, buyerID).Scan(&itemID); err != nil {
		return Credential{}, mapErr(err)
	}
	if _, err := s.step(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, "credential_viewed", Evidence{},
		func(o locked) error {
			if err := buyerOwns(buyerID, StatusInProgress, StatusDelivered)(o); err != nil {
				return err
			}
			switch {
			case o.Kind == KindRental && o.Status == StatusInProgress, o.Kind == KindSale && o.Status == StatusDelivered:
				return nil
			}
			return ErrWrongState
		}, nil); err != nil {
		return Credential{}, err
	}
	var sealed []byte
	if err := s.db.QueryRowContext(ctx, `SELECT ciphertext FROM rental_accounts WHERE item_id = ?`, itemID).Scan(&sealed); err != nil {
		return Credential{}, mapErr(err)
	}
	return s.m.open(sealed, rentalAAD(itemID))
}

// endRental 结束租期：订单进入待验号，商家在 RentalCheckAfter 内验号，否则自动退押金。
func (s *Service) endRental(ctx context.Context, tx *sql.Tx, o locked, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE boost_orders SET status = 'delivered', delivered_at = ?, auto_accept_at = ?, updated_at = ? WHERE id = ?`,
		now, now.Add(s.m.cfg.RentalCheckAfter), now, o.ID)
	return err
}

// ReturnRental 买家提前归还。没用完的时间不退租金。
func (s *Service) ReturnRental(ctx context.Context, buyerID, id uint64) (Order, error) {
	return s.step(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, "returned", Evidence{Note: "买家提前归还"},
		buyerRental(buyerID, StatusInProgress),
		func(tx *sql.Tx, o locked, now time.Time) error { return s.endRental(ctx, tx, o, now) })
}

func tenantRental(tenantID uint64, allowed ...string) func(o locked) error {
	return func(o locked) error {
		if tenantID != 0 && o.TenantID != tenantID {
			return ErrNotFound
		}
		if o.Kind != KindRental {
			return ErrWrongState
		}
		return inStatus(o, allowed...)
	}
}

// ReleaseDeposit 验号通过：原路退还押金，订单完成并结算租金。tenantID 为 0 表示系统自动退押金。
func (s *Service) ReleaseDeposit(ctx context.Context, tenantID, id uint64, a Actor) (Order, error) {
	var deposit int64
	if err := s.db.QueryRowContext(ctx, `SELECT deposit_cents FROM boost_orders WHERE id = ?`, id).Scan(&deposit); err != nil {
		return Order{}, mapErr(err)
	}
	note := "验号通过，退还押金"
	if a.Role == "system" {
		note = "商家超时未验号，自动退还押金"
	}
	if deposit == 0 {
		return s.step(ctx, id, a, "deposit_released", Evidence{Note: note}, tenantRental(tenantID, StatusDelivered),
			func(tx *sql.Tx, o locked, now time.Time) error { return s.finish(ctx, tx, o, now) })
	}
	return s.refund(ctx, id, a, deposit, Evidence{Note: note}, func(o locked) error {
		if err := tenantRental(tenantID, StatusDelivered)(o); err != nil {
			return err
		}
		if o.RefundedCents != 0 {
			return ErrWrongState
		}
		return nil
	})
}

// ClaimDeposit 商家验号发现问题，申请扣押金：订单进入申诉，由平台裁定退给买家多少。
func (s *Service) ClaimDeposit(ctx context.Context, tenantID, id uint64, amount int64, a Actor, ev Evidence) (Order, error) {
	if err := s.checkEvidence(&ev, a.UserID, false); err != nil {
		return Order{}, err
	}
	if ev.Note == "" {
		return Order{}, invalid("请说明扣押金的原因")
	}
	check := tenantRental(tenantID, StatusDelivered)
	return s.step(ctx, id, a, "deposit_claimed", Evidence{Note: fmt.Sprintf("申请扣押金 %d 分。%s", amount, ev.Note), Images: ev.Images},
		func(o locked) error {
			if err := check(o); err != nil {
				return err
			}
			if amount <= 0 || amount > o.DepositCents {
				return invalid("扣押金金额必须大于 0 且不超过押金")
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			_, err := tx.ExecContext(ctx,
				`UPDATE boost_orders SET status = 'disputed', deposit_claim_cents = ?, dispute_reason = ?, updated_at = ? WHERE id = ?`,
				amount, fmt.Sprintf("商家申请扣押金 %s：%s", yuan(amount), ev.Note), now, o.ID)
			return err
		})
}

// sweepRentals 是 Sweep 里租号的部分：到期自动收回；收回后商家超时未验号自动退押金；账号冲突的订单马上退款。
func (s *Service) sweepRentals(ctx context.Context, now time.Time, res *SweepResult) error {
	if _, err := s.remindRentalsEnding(ctx, now); err != nil {
		return err
	}
	ids, err := s.ids(ctx, `SELECT id FROM boost_orders WHERE status = 'in_progress' AND kind = 'rental' AND deadline_at <= ? ORDER BY id LIMIT 200`, now)
	if err != nil {
		return err
	}
	for _, id := range ids {
		_, err := s.step(ctx, id, System, "expired", Evidence{Note: "租期已到，系统收回账号"},
			func(o locked) error { return inStatus(o, StatusInProgress) },
			func(tx *sql.Tx, o locked, now time.Time) error { return s.endRental(ctx, tx, o, now) })
		switch {
		case err == nil:
			res.RentalsExpired++
		case errors.Is(err, ErrWrongState):
		default:
			slog.Error("boost: sweep rental", "order", id, "err", err)
		}
	}
	ids, err = s.ids(ctx, `SELECT id FROM boost_orders WHERE status = 'delivered' AND kind = 'rental' AND auto_accept_at <= ? ORDER BY id LIMIT 200`, now)
	if err != nil {
		return err
	}
	for _, id := range ids {
		_, err := s.ReleaseDeposit(ctx, 0, id, System)
		switch {
		case err == nil:
			res.AutoConfirmed++
		case errors.Is(err, ErrWrongState):
		default:
			slog.Error("boost: sweep rental", "order", id, "err", err)
		}
	}
	return nil
}
