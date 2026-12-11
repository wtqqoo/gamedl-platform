package boost_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"common/payment"
)

// slowChannel 模拟微信支付这类退款先受理、结果要查询的渠道。
type slowChannel struct {
	mu  sync.Mutex
	res payment.RefundResult
}

func (c *slowChannel) Name() string { return "slow" }
func (c *slowChannel) Prepay(context.Context, payment.Order) (payment.PrepayResult, error) {
	return payment.PrepayResult{Channel: "slow", Params: map[string]any{}}, nil
}
func (c *slowChannel) ParseNotify(*http.Request) (payment.Notify, error) {
	return payment.Notify{}, errors.New("not used")
}
func (c *slowChannel) AckNotify(http.ResponseWriter, error) {}
func (c *slowChannel) Query(context.Context, payment.Order) (payment.QueryResult, error) {
	return payment.QueryResult{}, nil
}
func (c *slowChannel) Refund(context.Context, payment.Order, payment.Refund) (payment.RefundResult, error) {
	return payment.RefundResult{Raw: "accepted"}, nil
}
func (c *slowChannel) QueryRefund(context.Context, payment.Order, payment.Refund) (payment.RefundResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.res, nil
}
func (c *slowChannel) set(r payment.RefundResult) { c.mu.Lock(); c.res = r; c.mu.Unlock() }

// slowPaidOrder 下单并用 slow 渠道付款（直接记支付通知）。
func (h *harness) slowPaidOrder(user string, item uint64, from, to string) uint64 {
	h.t.Helper()
	o := h.order(user, item, from, to)
	no := o["order_no"].(string)
	h.must(200, user, "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "slow"})
	po, err := h.pay.Service().GetOrder(context.Background(), no)
	if err != nil {
		h.t.Fatal(err)
	}
	if _, _, err := h.pay.Service().MarkPaid(context.Background(), "slow", payment.Notify{OrderNo: no, TradeNo: "SLOW" + no, AmountCents: po.AmountCents}); err != nil {
		h.t.Fatal(err)
	}
	return id(o)
}

// syncRefunds 把支付模块的时钟拨过 1 分钟，执行一次退款结果查询。
func (h *harness) syncRefunds(want int) {
	h.t.Helper()
	h.paySkew.Add(int64(2 * time.Minute))
	if n, err := h.pay.Service().SyncRefunds(context.Background()); err != nil || n != want {
		h.t.Fatalf("SyncRefunds = %d %v, want %d", n, err, want)
	}
}

func TestAsyncRefund(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()

	// 接单前取消：渠道只受理，订单停在退款中，钱还在托管
	o1 := h.slowPaidOrder("buyer", item, "白银", "铂金")
	if o := h.must(200, "buyer", "POST", me(o1, "/cancel"), nil); o["status"] != "refunding" {
		t.Fatalf("cancel with async channel: %v", o)
	}
	h.must(409, "boosterA", "POST", bo(o1, "/accept"), nil) // 退款中不能接单
	h.wantWallet(5000, 0, 0)
	h.syncRefunds(0) // 渠道还在处理

	// 渠道退款成功：订单全额退款，托管清零，总账平衡
	h.slow.set(payment.RefundResult{Done: true, ChannelRefundNo: "CH1"})
	h.syncRefunds(1)
	o := h.status("buyer", me(o1, ""), "refunded")
	if o["refunded_cents"].(float64) != 5000 {
		t.Fatalf("refunded cents: %v", o)
	}
	h.wantWallet(0, 0, 0)
	h.wantBooks(0, 0)

	// 进行中协商退款，渠道退款失败：订单回到代练中，可以重新退款
	h.slow.set(payment.RefundResult{})
	o2 := h.slowPaidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(o2, "/accept"), nil)
	refund := h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2))
	if o := h.must(200, "ownerA", "POST", refund, map[string]any{"amount_cents": 2000, "note": "只打到黄金"}); o["status"] != "refunding" {
		t.Fatalf("partial refund async: %v", o)
	}
	h.slow.set(payment.RefundResult{Failed: true, Raw: "查不到"})
	h.syncRefunds(1)
	h.status("buyer", me(o2, ""), "in_progress")
	h.must(200, "boosterA", "GET", bo(o2, "/credential"), nil) // 打手还能继续上号

	// 再退一次，这次成功：部分退款后按完成分账
	h.slow.set(payment.RefundResult{})
	h.must(200, "ownerA", "POST", refund, map[string]any{"amount_cents": 2000, "note": "只打到黄金"})
	h.slow.set(payment.RefundResult{Done: true})
	h.syncRefunds(1)
	o = h.status("buyer", me(o2, ""), "completed")
	if o["refunded_cents"].(float64) != 2000 {
		t.Fatalf("after partial async refund: %v", o)
	}
	h.must(409, "boosterA", "GET", bo(o2, "/credential"), nil)
	h.wantBooks(150, 3000) // 实收 30 元按 5% 抽佣 1.5 元；平台手上 30 元（商家可提现 28.5 加抽佣）
}
