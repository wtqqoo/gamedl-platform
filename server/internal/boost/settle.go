package boost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"common/payment"
	"gameplatform/internal/ledger"
)

// 资金记账（都在订单状态变更的同一事务里）：
//
//	付款：平台 clearing -金额，租户冻结中 +金额
//	退款：租户冻结中 -退款，平台 clearing +退款
//	完成：租户冻结中 -(金额-已退)，租户可提现 +(金额-已退-抽佣)，平台抽佣 +抽佣
//
// 抽佣按下单时的快照 commission_bps，对扣掉退款后的实收金额计算，四舍五入到分。

const refOrder = "boost_order"

func (s *Service) ledger() *ledger.Service { return s.m.cfg.Ledger.Service() }

// 流水说明写上业务和订单号，商家对账时能分清是哪种订单、哪一单。

func (s *Service) postPaid(ctx context.Context, tx *sql.Tx, id, tenantID uint64, kind, orderNo string, amount int64) error {
	_, err := s.ledger().Post(ctx, tx, ledger.Txn{RefType: refOrder, RefID: id, Kind: "paid", Memo: KindName(kind) + "订单付款 " + orderNo, Legs: []ledger.Leg{
		{Account: ledger.Platform(ledger.Clearing), Delta: -amount},
		{Account: ledger.Tenant(tenantID, ledger.Pending), Delta: amount},
	}})
	return err
}

func (s *Service) postRefund(ctx context.Context, tx *sql.Tx, o locked, rf payment.Refund) error {
	_, err := s.ledger().Post(ctx, tx, ledger.Txn{RefType: "payment_refund", RefID: rf.ID, Kind: "refund",
		Memo: KindName(o.Kind) + "订单退款 " + o.OrderNo, Legs: []ledger.Leg{
			{Account: ledger.Tenant(o.TenantID, ledger.Pending), Delta: -rf.AmountCents},
			{Account: ledger.Platform(ledger.Clearing), Delta: rf.AmountCents},
		}})
	return err
}

// settle 订单完成时分账。o.RefundedCents 必须是最终的退款总额。
func (s *Service) settle(ctx context.Context, tx *sql.Tx, o locked) error {
	net := o.AmountCents - o.RefundedCents
	if net <= 0 {
		return nil
	}
	fee := ledger.CommissionOf(net, o.CommissionBps)
	_, err := s.ledger().Post(ctx, tx, ledger.Txn{RefType: refOrder, RefID: o.ID, Kind: "settle",
		Memo: fmt.Sprintf("%s订单完成分账 %s，抽佣 %.2f%%", KindName(o.Kind), o.OrderNo, float64(o.CommissionBps)/100), Legs: []ledger.Leg{
			{Account: ledger.Tenant(o.TenantID, ledger.Pending), Delta: -net},
			{Account: ledger.Tenant(o.TenantID, ledger.Available), Delta: net - fee},
			{Account: ledger.Platform(ledger.Commission), Delta: fee},
		}})
	return err
}

// GuardAdminRefund 用作 payment.Config.AdminRefundCheck：代练订单的钱在托管里，只能走代练订单的退款或裁定，
// 不能在支付后台直接退，否则账本对不上。
func (m *Module) GuardAdminRefund(ctx context.Context, o payment.Order) error {
	if isBoost(o) {
		return errors.New("代练订单请在代练订单里退款或裁定")
	}
	return nil
}
