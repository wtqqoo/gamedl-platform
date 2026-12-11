package payment_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"common/identity"
	"common/payment"
)

// userID 取测试用户的 ID。
func (h *harness) userID(username string) uint64 {
	h.t.Helper()
	var id uint64
	if err := h.db.QueryRow(`SELECT id FROM users WHERE username = ?`, username).Scan(&id); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func TestCustomOrderBelongsToSellerTenant(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	svc := h.pay.Service()

	// 学校 B 的学生，向“学校 A”（这里充当卖方商家）下一笔服务端定价的订单
	o, err := svc.CreateCustomOrder(ctx, payment.CustomOrder{
		UserID: h.userID("stuB"), TenantID: h.tenantA, Title: "王者荣耀 钻石→星耀 代练", AmountCents: 12800,
		Metadata: json.RawMessage(`{"boost_order":"B1001"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.ProductID != 0 || o.AmountCents != 12800 || o.TenantID != h.tenantA || o.Status != payment.StatusPending {
		t.Fatalf("custom order: %+v", o)
	}

	// 买家照常在“我的订单”里看到并用模拟渠道支付
	paid := h.payMock("stuB", o.OrderNo)
	if paid["status"] != "paid" || paid["amount_cents"].(float64) != 12800 {
		t.Fatalf("pay custom order: %v", paid)
	}
	if h.paid.Load() != 1 {
		t.Fatalf("OnPaid calls = %d", h.paid.Load())
	}

	// 卖方租户的管理员能看到这笔订单，买方所在租户看不到
	_, m := h.as("adminA", "GET", "/admin/pay/orders?keyword="+o.OrderNo, nil)
	if m["total"].(float64) != 1 {
		t.Fatalf("seller admin should see it: %v", m)
	}
	if code, _ := h.as("adminA", "GET", "/admin/pay/orders/"+o.OrderNo, nil); code != 200 {
		t.Fatalf("seller admin get = %d", code)
	}

	// 参数校验
	bad := []payment.CustomOrder{
		{UserID: h.userID("stuB"), Title: "x", AmountCents: 0},
		{UserID: h.userID("stuB"), Title: "x", AmountCents: 10_000_001},
		{UserID: h.userID("stuB"), Title: " ", AmountCents: 100},
		{Title: "x", AmountCents: 100},
	}
	for i, in := range bad {
		if _, err := svc.CreateCustomOrder(ctx, in); err == nil {
			t.Errorf("bad custom order %d accepted", i)
		}
	}
	if _, err := svc.CreateCustomOrder(ctx, payment.CustomOrder{UserID: h.userID("stuB"), TenantID: 99999, Title: "x", AmountCents: 100}); !errors.Is(err, payment.ErrTenantNotFound) {
		t.Errorf("unknown tenant: %v", err)
	}
}

func TestPartialRefunds(t *testing.T) {
	h := setup(t)
	no := h.createOrder("stuA", h.productAll) // 19.90
	h.payMock("stuA", no)
	refund := func(amount int64) (int, map[string]any) {
		return h.as("root", "POST", "/admin/pay/orders/"+no+"/refund", map[string]any{"amount_cents": amount, "reason": "纠纷裁定"})
	}
	order := func() map[string]any {
		_, m := h.as("root", "GET", "/admin/pay/orders/"+no, nil)
		return m["order"].(map[string]any)
	}

	if code, rf := refund(500); code != 200 || rf["amount_cents"].(float64) != 500 || rf["status"] != "success" {
		t.Fatalf("partial refund: %d %v", code, rf)
	}
	if o := order(); o["status"] != "partially_refunded" || o["refunded_cents"].(float64) != 500 || o["refunded_at"] != nil {
		t.Fatalf("after first partial: %v", o)
	}
	// 超过剩余可退金额
	if code, m := refund(1491); code != 400 || m["error"] != "退款金额超过可退金额" {
		t.Fatalf("exceeding refund: %d %v", code, m)
	}
	if code, _ := refund(-1); code != 400 {
		t.Fatalf("negative refund: %d", code)
	}
	// 部分退款后再来重复的支付通知：不会改回已支付，也不会再次发货
	h.pay.Service().MarkPaid(context.Background(), "mock", payment.Notify{OrderNo: no, TradeNo: "MOCK" + no, AmountCents: 1990})
	if o := order(); o["status"] != "partially_refunded" || h.paid.Load() != 1 {
		t.Fatalf("duplicate notify after partial refund: %v", o)
	}
	// 不填金额 = 退还剩余全部
	if code, rf := refund(0); code != 200 || rf["amount_cents"].(float64) != 1490 {
		t.Fatalf("refund remaining: %d %v", code, rf)
	}
	if o := order(); o["status"] != "refunded" || o["refunded_cents"].(float64) != 1990 || o["refunded_at"] == nil {
		t.Fatalf("after full: %v", o)
	}
	if code, _ := refund(1); code != 409 {
		t.Fatalf("refund after full: %d", code)
	}
	_, m := h.as("root", "GET", "/admin/pay/orders/"+no, nil)
	if n := len(m["refunds"].([]any)); n != 2 {
		t.Fatalf("refund records = %d", n)
	}
	if got := fmt.Sprint(count(h.eventTypes(no), "refunded")); got != "2" {
		t.Fatalf("refunded events = %s", got)
	}
}

// failingProvider 包一层模拟渠道，让退款失败。
type failingProvider struct{ *payment.MockProvider }

func (failingProvider) Refund(context.Context, payment.Order, payment.Refund) (payment.RefundResult, error) {
	return payment.RefundResult{}, errors.New("渠道余额不足")
}

func TestPartialRefundChannelFailure(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	no := h.createOrder("stuA", h.productAll)
	h.payMock("stuA", no)

	// 同一个库上再建一个支付模块，它的 mock 渠道退款总是失败
	id, err := identity.New(identity.Config{DB: h.db, JWTSecret: "test-secret-test-secret-test-secret!!",
		Roles: []identity.Role{roleSuper, roleSchool, roleStudent}, MultiTenant: true, PlatformRole: roleSuper})
	if err != nil {
		t.Fatal(err)
	}
	broken, err := payment.New(payment.Config{DB: h.db, Identity: id, Providers: []payment.Provider{failingProvider{h.mock}}})
	if err != nil {
		t.Fatal(err)
	}
	rf, err := broken.Service().RefundOrder(ctx, payment.RefundRequest{OrderNo: no, AmountCents: 990})
	if err == nil || rf.Status != payment.RefundFailed {
		t.Fatalf("refund should fail: %+v %v", rf, err)
	}
	o, _ := h.pay.Service().GetOrder(ctx, no)
	if o.RefundedCents != 0 || o.Status != payment.StatusPaid {
		t.Fatalf("failed refund must not count: %+v", o)
	}
	// 失败的退款不占“处理中”，可以重新发起
	if _, err := h.pay.Service().RefundOrder(ctx, payment.RefundRequest{OrderNo: no, AmountCents: 990}); err != nil {
		t.Fatal(err)
	}
	o, _ = h.pay.Service().GetOrder(ctx, no)
	if o.RefundedCents != 990 || o.Status != payment.StatusPartiallyRefunded {
		t.Fatalf("after retry: %+v", o)
	}
}
