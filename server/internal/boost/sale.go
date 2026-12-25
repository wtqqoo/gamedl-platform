package boost

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// 账号买卖（kind = sale）也共用商品、订单和流转，区别在这里：
//
//	商品    一个卖号商品就是店铺的一个游戏账号，一口价 PriceCents，只卖一次；
//	        商家发布时填账号密码和换绑说明（加密保存在 rental_accounts，和租号一样）
//	独占    下单时锁住商品，有人付款中、交易中或已成交就不能再买；成交后从店铺里消失，全额退款后重新可买
//	发货    付款即发货：订单直接进入“待确认收货”，买家马上能在订单里看到账号密码（每次查看都记录），
//	        自己改密码、换绑手机和实名
//	收货    买家确认收货后订单完成，按抽佣结算；SaleConfirmAfter（默认 72 小时）内不确认也不申诉，自动确认。
//	        这段时间钱在平台托管，防止卖家换绑后又把号找回
//	售后    账号不符、登不上、被找回等，买家在确认前申诉，平台裁定退款
//	成交后  删除商家留的账号密码
const (
	KindSale = "sale"

	maxSaleCents = 10_000_000 // 一口价最多 10 万元（支付单上限）
)

// ErrSold 是账号已经卖出或有人正在买。
var ErrSold = errors.New("boost: account is sold")

// soldStatuses 是卖号商品已经不能再卖的订单状态（另加待付款且支付单没关闭的，见 activeRental）。
const soldStatuses = `'in_progress', 'delivered', 'disputed', 'refunding', 'completed'`

// hasAccount 是商品自带店铺账号的业务（租号、卖号）。
func hasAccount(kind string) bool { return kind == KindRental || kind == KindSale }

func (in *ItemInput) validateSale() error {
	if in.PriceCents <= 0 || in.PriceCents > maxSaleCents {
		return invalid("售价必须在 0.01 到 100000 元之间")
	}
	if in.Account != nil {
		if err := in.Account.validateAccount(); err != nil {
			return err
		}
	}
	in.HourPriceCents, in.MinHours, in.MaxHours, in.DepositCents = 0, 0, 0, 0
	in.StepPrices = map[string]int64{}
	in.HoursPerStep = 1
	in.RequireAccount = false
	return nil
}

// QuoteSale 给买家报卖号价。
func (s *Service) QuoteSale(ctx context.Context, itemID uint64) (Item, Quote, error) {
	it, _, err := s.sellableItem(ctx, itemID, KindSale)
	if err != nil {
		return Item{}, Quote{}, err
	}
	if it.Sold {
		return Item{}, Quote{}, ErrSold
	}
	return it, Quote{Steps: 1, AmountCents: it.PriceCents, Breakdown: []Price{}}, nil
}

// startSale 在 OnPaid 的事务里发货：订单直接进入待确认收货。万一同一个账号已经卖出
// （支付单关闭后又付款成功这种极少见的情况），订单留在“待接单”，由 Sweep 马上全额退款。
func (m *Module) startSale(ctx context.Context, tx *sql.Tx, orderNo string, paidAt time.Time) error {
	var id, itemID uint64
	if err := tx.QueryRowContext(ctx, `SELECT id, item_id FROM boost_orders WHERE order_no = ?`, orderNo).Scan(&id, &itemID); err != nil {
		return err
	}
	var busy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = ? AND b.id <> ?
 AND b.status IN (`+soldStatuses+`))`, itemID, id).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return m.addEvent(ctx, tx, id, System, "rental_conflict", Evidence{Note: "账号已经卖出，将自动全额退款"}, m.now())
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE boost_orders SET status = 'delivered', accepted_at = ?, delivered_at = ?, auto_accept_at = ?, updated_at = ? WHERE id = ?`,
		paidAt, paidAt, paidAt.Add(m.cfg.SaleConfirmAfter), m.now(), id)
	return err
}
