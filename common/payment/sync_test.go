package payment_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"common/identity"
	"common/payment"
)

// fakeChannel 是一个可控的“真实”渠道：支付结果和退款结果都要查询才知道。
type fakeChannel struct {
	mu        sync.Mutex
	lastOpt   payment.PrepayOptions
	paid      bool
	refundRes payment.RefundResult // QueryRefund 的结果
}

func (f *fakeChannel) Name() string { return "fake" }
func (f *fakeChannel) Prepay(ctx context.Context, o payment.Order) (payment.PrepayResult, error) {
	return f.PrepayWith(ctx, o, payment.PrepayOptions{})
}
func (f *fakeChannel) PrepayWith(_ context.Context, o payment.Order, opt payment.PrepayOptions) (payment.PrepayResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastOpt = opt
	if opt.Scene == payment.SceneJSAPI {
		return payment.PrepayResult{}, payment.ErrSceneUnsupported
	}
	return payment.PrepayResult{Channel: "fake", Params: map[string]any{"scene": opt.Scene}}, nil
}
func (f *fakeChannel) ParseNotify(*http.Request) (payment.Notify, error) {
	return payment.Notify{}, errors.New("no")
}
func (f *fakeChannel) AckNotify(http.ResponseWriter, error) {}
func (f *fakeChannel) Query(_ context.Context, o payment.Order) (payment.QueryResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.paid {
		return payment.QueryResult{}, nil
	}
	return payment.QueryResult{Paid: true, TradeNo: "FAKE" + o.OrderNo, AmountCents: o.AmountCents, PaidAt: time.Now()}, nil
}
func (f *fakeChannel) Refund(context.Context, payment.Order, payment.Refund) (payment.RefundResult, error) {
	return payment.RefundResult{Raw: "accepted"}, nil // 只受理，结果要查询
}
func (f *fakeChannel) QueryRefund(context.Context, payment.Order, payment.Refund) (payment.RefundResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refundRes, nil
}

type finished struct {
	orderNo string
	status  string
	amount  int64
}

func fakeModule(t *testing.T, h *harness, ch *fakeChannel, got *[]finished) *payment.Module {
	t.Helper()
	id, err := identity.New(identity.Config{DB: h.db, JWTSecret: "test-secret-test-secret-test-secret!!",
		Roles: []identity.Role{roleSuper, roleSchool, roleStudent}, MultiTenant: true, PlatformRole: roleSuper})
	if err != nil {
		t.Fatal(err)
	}
	m, err := payment.New(payment.Config{DB: h.db, Identity: id, Providers: []payment.Provider{ch}, Now: h.clock.Now,
		OnRefundFinished: func(ctx context.Context, tx *sql.Tx, o payment.Order, rf payment.Refund) error {
			*got = append(*got, finished{o.OrderNo, rf.Status, rf.AmountCents})
			return nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestPayWithScene(t *testing.T) {
	h := setup(t)
	ch := &fakeChannel{}
	var got []finished
	m := fakeModule(t, h, ch, &got)
	ctx := context.Background()
	no := h.createOrder("stuA", h.productAll)

	if _, res, err := m.Service().PayWith(ctx, no, "fake", payment.PrepayOptions{Scene: payment.SceneH5, ClientIP: "1.2.3.4", ReturnPath: "/pages/orders/detail?id=1"}); err != nil || res.Params["scene"] != "h5" {
		t.Fatalf("pay with scene: %v %v", res, err)
	}
	if ch.lastOpt.ClientIP != "1.2.3.4" || ch.lastOpt.ReturnPath != "/pages/orders/detail?id=1" {
		t.Fatalf("options not passed: %+v", ch.lastOpt)
	}
	for _, bad := range []payment.PrepayOptions{{Scene: "tv"}, {ReturnPath: "https://evil.example"}, {ReturnPath: "//evil.example"}} {
		if _, _, err := m.Service().PayWith(ctx, no, "fake", bad); !errors.Is(err, payment.ErrSceneUnsupported) {
			t.Fatalf("bad options %+v accepted: %v", bad, err)
		}
	}
	if _, _, err := m.Service().PayWith(ctx, no, "fake", payment.PrepayOptions{Scene: payment.SceneJSAPI}); !errors.Is(err, payment.ErrSceneUnsupported) {
		t.Fatalf("unsupported scene: %v", err)
	}
	// 接口层：外站回跳地址返回 400
	if code, _ := h.as("stuA", "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "mock", "return_path": "//evil.example"}); code != 400 {
		t.Fatalf("http bad return path: %d", code)
	}
	if code, _ := h.as("stuA", "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "mock", "scene": "h5", "return_path": "/pages/x"}); code != 200 {
		t.Fatalf("http scene: %d", code)
	}
}

func TestSyncPendingAndRefunds(t *testing.T) {
	h := setup(t)
	ch := &fakeChannel{}
	var got []finished
	m := fakeModule(t, h, ch, &got)
	ctx := context.Background()
	svc := m.Service()

	no := h.createOrder("stuA", h.productAll)
	if _, _, err := svc.PayWith(ctx, no, "fake", payment.PrepayOptions{Scene: payment.ScenePC}); err != nil {
		t.Fatal(err)
	}
	// 刚发起支付不查；用户付了但通知丢了，1 分钟后补单
	ch.paid = true
	if n, err := svc.SyncPending(ctx); err != nil || n != 0 {
		t.Fatalf("too early: %d %v", n, err)
	}
	h.clock.Add(2 * time.Minute)
	if n, err := svc.SyncPending(ctx); err != nil || n != 1 {
		t.Fatalf("sync pending: %d %v", n, err)
	}
	if o, _ := svc.GetOrder(ctx, no); o.Status != payment.StatusPaid || o.ChannelTradeNo != "FAKE"+no {
		t.Fatalf("not paid after sync: %+v", o)
	}

	// 退款：渠道只受理，SyncRefunds 查到结果后写回并调用 OnRefundFinished
	rf, err := svc.RefundOrder(ctx, payment.RefundRequest{OrderNo: no, AmountCents: 500})
	if err != nil || rf.Status != payment.RefundProcessing {
		t.Fatalf("refund: %+v %v", rf, err)
	}
	if _, err := svc.RefundOrder(ctx, payment.RefundRequest{OrderNo: no, AmountCents: 100}); !errors.Is(err, payment.ErrRefundInProgress) {
		t.Fatalf("second refund while processing: %v", err)
	}
	if n, _ := svc.SyncRefunds(ctx); n != 0 {
		t.Fatal("refund synced too early")
	}
	h.clock.Add(2 * time.Minute)
	if n, _ := svc.SyncRefunds(ctx); n != 0 || len(got) != 0 {
		t.Fatal("still processing must not finish")
	}
	ch.refundRes = payment.RefundResult{Done: true, ChannelRefundNo: "CH-R1"}
	if n, err := svc.SyncRefunds(ctx); err != nil || n != 1 {
		t.Fatalf("sync refunds: %d %v", n, err)
	}
	if len(got) != 1 || got[0] != (finished{no, payment.RefundSuccess, 500}) {
		t.Fatalf("hook: %+v", got)
	}
	if o, _ := svc.GetOrder(ctx, no); o.RefundedCents != 500 || o.Status != payment.StatusPartiallyRefunded {
		t.Fatalf("after async refund: %+v", o)
	}
	if n, _ := svc.SyncRefunds(ctx); n != 0 || len(got) != 1 {
		t.Fatal("finished refund synced twice")
	}

	// 渠道确定失败：退款单失败，金额不计，钩子收到 failed
	if _, err := svc.RefundOrder(ctx, payment.RefundRequest{OrderNo: no, AmountCents: 300}); err != nil {
		t.Fatal(err)
	}
	h.clock.Add(2 * time.Minute)
	ch.refundRes = payment.RefundResult{Failed: true, Raw: "查不到"}
	if n, _ := svc.SyncRefunds(ctx); n != 1 || len(got) != 2 || got[1].status != payment.RefundFailed {
		t.Fatalf("failed refund: %+v", got)
	}
	if o, _ := svc.GetOrder(ctx, no); o.RefundedCents != 500 {
		t.Fatalf("failed refund counted: %+v", o)
	}
}
