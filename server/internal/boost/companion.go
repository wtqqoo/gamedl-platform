package boost

import (
	"context"
	"database/sql"
	"time"
)

// 陪玩和代练共用商品、订单和整套流转（付款进托管 → 接单 → 交付 → 验收或申诉 → 按抽佣快照分账），区别只在这里：
//
//	计价      按小时：每小时价格 × 小时数，小时数在商品设置的 MinHours..MaxHours 之间
//	账号      不需要买家交游戏账号；买家在备注里留游戏昵称或 ID 和方便的时间（必填）
//	时限      接单后 CompanionGraceHours 内约好时间并陪完：截止时间 = 接单时间 + 宽限 + 小时数
//	开始      陪玩师和买家开黑时点“开始陪玩”（Start），记下开始时间，作为申诉时的依据
//	结束      陪玩师点“结束陪玩”（交付），截图可选；必须先点过开始
//	验收      买家确认，或 CompanionAutoAcceptAfter（默认 24 小时）内不确认也不申诉就自动验收
//	抽佣      和代练一样，用商家的抽佣比例，下单时存快照
const (
	KindBoost     = "boost"
	KindCompanion = "companion"

	// CompanionGraceHours 是接单后约时间的宽限。
	CompanionGraceHours = 24
	// 每小时价格上限 1000 元，一单最多 12 小时。
	maxHourCents     = 100_000
	maxCompanionHour = 12
)

// KindName 是业务的中文名。
func KindName(kind string) string {
	switch kind {
	case KindCompanion:
		return "陪玩"
	case KindRental:
		return "租号"
	case KindSale:
		return "账号交易"
	}
	return "代练"
}

func (in *ItemInput) validateCompanion() error {
	switch {
	case in.HourPriceCents <= 0 || in.HourPriceCents > maxHourCents:
		return invalid("每小时价格必须在 0.01 到 1000 元之间")
	case in.MinHours < 1 || in.MaxHours > maxCompanionHour || in.MinHours > in.MaxHours:
		return invalid("可购买小时数必须在 1 到 12 之间，且最少不能大于最多")
	}
	in.StepPrices = map[string]int64{}
	in.HoursPerStep = 1
	in.RequireAccount = false
	return nil
}

// QuoteCompanion 给买家报陪玩价。
func (s *Service) QuoteCompanion(ctx context.Context, itemID uint64, hours int) (Item, Quote, error) {
	it, _, err := s.sellableItem(ctx, itemID, KindCompanion)
	if err != nil {
		return Item{}, Quote{}, err
	}
	if hours < it.MinHours || hours > it.MaxHours {
		return Item{}, Quote{}, ErrNotOffered
	}
	return it, Quote{
		Steps: hours, AmountCents: it.HourPriceCents * int64(hours), PromisedHours: hours + CompanionGraceHours,
		Breakdown: []Price{},
	}, nil
}

// Start 陪玩师开始陪玩：只能在陪玩订单进行中点一次，记下开始时间。
func (s *Service) Start(ctx context.Context, userID, id uint64) (Order, error) {
	b, err := s.MyBooster(ctx, userID)
	if err != nil {
		return Order{}, err
	}
	asBooster := s.myOrderAsBooster(b, StatusInProgress)
	return s.step(ctx, id, Actor{UserID: userID, Role: "booster"}, "started", Evidence{},
		func(o locked) error {
			if err := asBooster(o); err != nil {
				return err
			}
			if o.Kind != KindCompanion || o.StartedAt.Valid {
				return ErrWrongState
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			_, err := tx.ExecContext(ctx, `UPDATE boost_orders SET started_at = ?, updated_at = ? WHERE id = ?`, now, now, o.ID)
			return err
		})
}

// autoAcceptAfter 是交付后多久自动验收。
func (m *Module) autoAcceptAfter(kind string) time.Duration {
	if kind == KindCompanion {
		return m.cfg.CompanionAutoAcceptAfter
	}
	return m.cfg.AutoAcceptAfter
}
