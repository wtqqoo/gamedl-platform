package payment_test

// 集成测试：连接真实 MySQL，每个测试建一个临时库，结束后删除。
// 运行：TEST_DATABASE_DSN='pth:pth@tcp(127.0.0.1:3306)/' go test ./payment/
// 未设置 TEST_DATABASE_DSN 时跳过。

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"

	"common/identity"
	"common/payment"
)

func init() { gin.SetMode(gin.ReleaseMode) }

const (
	roleSuper   identity.Role = "super"
	roleSchool  identity.Role = "school_admin"
	roleStudent identity.Role = "student"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_DSN")
	if base == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	admin, err := sql.Open("mysql", base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("payment_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec("DROP DATABASE " + name); admin.Close() })
	cfg, _ := mysql.ParseDSN(base + name)
	cfg.ParseTime, cfg.MultiStatements = true, true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := identity.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := payment.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := payment.Migrate(db); err != nil { // 重复执行无副作用
		t.Fatal(err)
	}
	return db
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type harness struct {
	t     *testing.T
	db    *sql.DB
	ts    *httptest.Server
	pay   *payment.Module
	mock  *payment.MockProvider
	clock *clock
	paid  atomic.Int32 // OnPaid 调用次数
	fail  atomic.Bool  // 让 OnPaid 返回错误
	block atomic.Bool  // 让 AdminRefundCheck 拒绝后台退款

	tenantA, tenantB uint64
	productAll       uint64 // 全平台商品 19.90
	productA         uint64 // 只有学校 A 可见
	productOff       uint64 // 已下架
	tok              map[string]string
}

func setup(t *testing.T) *harness {
	h := &harness{t: t, db: openDB(t), clock: &clock{t: time.Now().UTC()}, tok: map[string]string{}}
	ctx := context.Background()
	id, err := identity.New(identity.Config{
		DB: h.db, JWTSecret: "test-secret-test-secret-test-secret!!", Roles: []identity.Role{roleSuper, roleSchool, roleStudent},
		MultiTenant: true, PlatformRole: roleSuper, GlobalLogin: true, DisableRateLimit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.mock = payment.NewMockProvider([]byte("mock-secret"))
	h.pay, err = payment.New(payment.Config{
		DB: h.db, Identity: id, Providers: []payment.Provider{h.mock}, EnableMock: true, Now: h.clock.Now,
		AdminScope: func(p identity.Principal) payment.Scope {
			switch p.Role {
			case roleSuper:
				return payment.ScopePlatform
			case roleSchool:
				return payment.ScopeTenant
			}
			return payment.ScopeNone
		},
		OnPaid: func(ctx context.Context, tx *sql.Tx, o payment.Order) error {
			if h.fail.Load() {
				return errors.New("发货失败")
			}
			h.paid.Add(1)
			return nil
		},
		AdminRefundCheck: func(ctx context.Context, o payment.Order) error {
			if h.block.Load() {
				return errors.New("请在业务订单里退款")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	acc := id.Service()
	h.tenantA = must(t)(acc.CreateTenant(ctx, "a", "学校A"))
	h.tenantB = must(t)(acc.CreateTenant(ctx, "b", "学校B"))
	users := []identity.NewUser{
		{Role: roleSuper, Username: "root"},
		{TenantID: h.tenantA, Role: roleSchool, Username: "adminA"},
		{TenantID: h.tenantA, Role: roleStudent, Username: "stuA"},
		{TenantID: h.tenantA, Role: roleStudent, Username: "stuA2"},
		{TenantID: h.tenantB, Role: roleStudent, Username: "stuB"},
	}
	for _, u := range users {
		u.Password = "password123"
		must(t)(acc.CreateUser(ctx, u))
	}
	svc := h.pay.Service()
	h.productAll = must(t)(svc.CreateProduct(ctx, payment.ProductInput{Code: "mock5", Name: "全真模拟卷", PriceCents: 1990, Active: true}))
	h.productA = must(t)(svc.CreateProduct(ctx, payment.ProductInput{TenantID: h.tenantA, Code: "a-only", Name: "学校A专享", PriceCents: 500, Active: true}))
	h.productOff = must(t)(svc.CreateProduct(ctx, payment.ProductInput{Code: "off", Name: "已下架", PriceCents: 100, Active: false}))

	r := gin.New()
	api := r.Group("/api")
	id.RegisterRoutes(api)
	h.pay.RegisterRoutes(api)
	h.ts = httptest.NewServer(r)
	t.Cleanup(h.ts.Close)
	for _, u := range users {
		code, m := h.call("", "POST", "/auth/login", map[string]string{"username": u.Username, "password": "password123"})
		if code != 200 {
			t.Fatalf("login %s: %d %v", u.Username, code, m)
		}
		h.tok[u.Username] = m["access_token"].(string)
	}
	return h
}

func must(t *testing.T) func(uint64, error) uint64 {
	return func(v uint64, err error) uint64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func (h *harness) do(token, method, path string, body []byte, header map[string]string) (int, map[string]any) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.ts.URL+"/api"+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var m map[string]any
	json.Unmarshal(b, &m)
	return res.StatusCode, m
}

func (h *harness) call(token, method, path string, body any) (int, map[string]any) {
	h.t.Helper()
	b, _ := json.Marshal(body)
	return h.do(token, method, path, b, nil)
}

func (h *harness) as(user, method, path string, body any) (int, map[string]any) {
	h.t.Helper()
	return h.call(h.tok[user], method, path, body)
}

// createOrder 以 user 身份下单，返回单号。
func (h *harness) createOrder(user string, productID uint64) string {
	h.t.Helper()
	code, m := h.as(user, "POST", "/pay/orders", map[string]any{"product_id": productID})
	if code != 201 {
		h.t.Fatalf("create order: %d %v", code, m)
	}
	return m["order_no"].(string)
}

// payMock 选择模拟支付并确认，返回订单。
func (h *harness) payMock(user, no string) map[string]any {
	h.t.Helper()
	if code, m := h.as(user, "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "mock"}); code != 200 {
		h.t.Fatalf("pay: %d %v", code, m)
	}
	code, m := h.as(user, "POST", "/pay/mock/"+no+"/confirm", nil)
	if code != 200 {
		h.t.Fatalf("confirm: %d %v", code, m)
	}
	return m
}

func (h *harness) notify(no, tradeNo string, amount int64, sign bool) (int, map[string]any) {
	h.t.Helper()
	b, _ := json.Marshal(map[string]any{"order_no": no, "trade_no": tradeNo, "amount_cents": amount})
	sig := "00"
	if sign {
		sig = h.mock.Sign(b)
	}
	return h.do("", "POST", "/pay/notify/mock", b, map[string]string{payment.MockSignatureHeader: sig})
}

func (h *harness) eventTypes(no string) []string {
	h.t.Helper()
	code, m := h.as("root", "GET", "/admin/pay/orders/"+no, nil)
	if code != 200 {
		h.t.Fatalf("admin order: %d %v", code, m)
	}
	var out []string
	for _, e := range m["events"].([]any) {
		out = append(out, e.(map[string]any)["type"].(string))
	}
	return out
}

func count(list []string, s string) int {
	n := 0
	for _, v := range list {
		if v == s {
			n++
		}
	}
	return n
}

func TestProductsVisibility(t *testing.T) {
	h := setup(t)
	_, m := h.as("stuA", "GET", "/pay/products", nil)
	if n := len(m["items"].([]any)); n != 2 {
		t.Fatalf("学校A 学生应看到 2 个商品（全平台 + 本校），实际 %d：%v", n, m)
	}
	if ch := m["channels"].([]any); len(ch) != 1 || ch[0] != "mock" {
		t.Fatalf("channels = %v", ch)
	}
	_, m = h.as("stuB", "GET", "/pay/products", nil)
	if n := len(m["items"].([]any)); n != 1 {
		t.Fatalf("学校B 学生只能看到全平台商品，实际 %d", n)
	}
	// 别校专享和已下架的商品不能下单
	if code, _ := h.as("stuB", "POST", "/pay/orders", map[string]any{"product_id": h.productA}); code != 400 {
		t.Fatalf("buy other tenant product: %d", code)
	}
	if code, _ := h.as("stuA", "POST", "/pay/orders", map[string]any{"product_id": h.productOff}); code != 400 {
		t.Fatalf("buy inactive product: %d", code)
	}
}

func TestCreateOrderAndMockPay(t *testing.T) {
	h := setup(t)
	// 客户端传的金额会被忽略，价格只取商品目录
	code, o := h.as("stuA", "POST", "/pay/orders", map[string]any{"product_id": h.productAll, "amount_cents": 1})
	if code != 201 || o["amount_cents"].(float64) != 1990 || o["status"] != "pending" || o["title"] != "全真模拟卷" {
		t.Fatalf("create: %d %v", code, o)
	}
	no := o["order_no"].(string)
	if len(no) != 20 {
		t.Fatalf("order_no %q", no)
	}
	// 改价不影响已下的单
	if err := h.pay.Service().UpdateProduct(context.Background(), h.productAll, payment.ProductInput{Name: "全真模拟卷", PriceCents: 2990, Active: true}); err != nil {
		t.Fatal(err)
	}
	// 别人看不到、也不能支付这个订单
	if code, _ := h.as("stuA2", "GET", "/pay/orders/"+no, nil); code != 404 {
		t.Fatalf("other user get: %d", code)
	}
	if code, _ := h.as("stuA2", "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "mock"}); code != 404 {
		t.Fatalf("other user pay: %d", code)
	}
	// 未选择模拟支付不能确认；不支持的渠道
	if code, _ := h.as("stuA", "POST", "/pay/mock/"+no+"/confirm", nil); code != 409 {
		t.Fatalf("confirm before pay: %d", code)
	}
	if code, _ := h.as("stuA", "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "wechat"}); code != 400 {
		t.Fatalf("unsupported channel: %d", code)
	}
	code, m := h.as("stuA", "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "mock"})
	if code != 200 || m["prepay"].(map[string]any)["channel"] != "mock" {
		t.Fatalf("pay: %d %v", code, m)
	}
	o = h.payMock("stuA", no)
	if o["status"] != "paid" || o["amount_cents"].(float64) != 1990 || o["paid_at"] == nil || o["channel_trade_no"] != "MOCK"+no {
		t.Fatalf("after confirm: %v", o)
	}
	// 再确认一次：幂等，不重复发货
	if code, o := h.as("stuA", "POST", "/pay/mock/"+no+"/confirm", nil); code != 200 || o["status"] != "paid" {
		t.Fatalf("confirm again: %d %v", code, o)
	}
	if n := h.paid.Load(); n != 1 {
		t.Fatalf("OnPaid called %d times", n)
	}
	// 已支付不能取消
	if code, _ := h.as("stuA", "POST", "/pay/orders/"+no+"/cancel", nil); code != 409 {
		t.Fatalf("cancel paid: %d", code)
	}
	// 我的订单
	_, m = h.as("stuA", "GET", "/pay/orders", nil)
	if m["total"].(float64) != 1 {
		t.Fatalf("my orders: %v", m)
	}
	_, m = h.as("stuA2", "GET", "/pay/orders", nil)
	if m["total"].(float64) != 0 {
		t.Fatalf("other's orders: %v", m)
	}

	// 取消待支付订单
	no2 := h.createOrder("stuA", h.productA)
	if code, o := h.as("stuA", "POST", "/pay/orders/"+no2+"/cancel", nil); code != 200 || o["status"] != "closed" {
		t.Fatalf("cancel: %d %v", code, o)
	}
	if code, _ := h.as("stuA", "POST", "/pay/orders/"+no2+"/pay", map[string]string{"channel": "mock"}); code != 409 {
		t.Fatalf("pay closed: %d", code)
	}
}

func TestNotifyIdempotentAndAmountMismatch(t *testing.T) {
	h := setup(t)
	no := h.createOrder("stuA", h.productAll)
	h.as("stuA", "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "mock"})

	// 签名错误：拒绝
	if code, m := h.notify(no, "T1", 1990, false); code != 400 || m["code"] != "FAIL" {
		t.Fatalf("bad signature: %d %v", code, m)
	}
	// 金额不符：记录并拒绝，订单仍待支付
	if code, _ := h.notify(no, "T1", 1, true); code != 200 {
		t.Fatalf("amount mismatch ack: %d", code)
	}
	_, o := h.as("stuA", "GET", "/pay/orders/"+no, nil)
	if o["status"] != "pending" || h.paid.Load() != 0 {
		t.Fatalf("after mismatch: %v", o)
	}
	_, _, err := h.pay.Service().MarkPaid(context.Background(), "mock", payment.Notify{OrderNo: no, TradeNo: "T1", AmountCents: 1})
	if !errors.Is(err, payment.ErrAmountMismatch) {
		t.Fatalf("MarkPaid mismatch err = %v", err)
	}

	// OnPaid 失败：回滚，订单仍待支付，渠道会重发
	h.fail.Store(true)
	if code, m := h.notify(no, "T1", 1990, true); code != 400 {
		t.Fatalf("OnPaid failure should nack: %d %v", code, m)
	}
	_, o = h.as("stuA", "GET", "/pay/orders/"+no, nil)
	if o["status"] != "pending" {
		t.Fatalf("after OnPaid failure: %v", o)
	}
	h.fail.Store(false)

	// 正常通知 + 重复通知
	for i := 0; i < 3; i++ {
		if code, m := h.notify(no, "T1", 1990, true); code != 200 || m["code"] != "SUCCESS" {
			t.Fatalf("notify #%d: %d %v", i, code, m)
		}
	}
	_, o = h.as("stuA", "GET", "/pay/orders/"+no, nil)
	if o["status"] != "paid" || o["channel_trade_no"] != "T1" {
		t.Fatalf("after notify: %v", o)
	}
	if n := h.paid.Load(); n != 1 {
		t.Fatalf("OnPaid called %d times", n)
	}
	// 同一订单又来一笔不同交易号的支付：记录冲突，不改订单
	h.notify(no, "T2", 1990, true)
	ev := h.eventTypes(no)
	if count(ev, "paid") != 1 || count(ev, "duplicate_notify") != 2 || count(ev, "amount_mismatch") != 2 || count(ev, "conflict_notify") != 1 {
		t.Fatalf("events = %v", ev)
	}
	_, o = h.as("stuA", "GET", "/pay/orders/"+no, nil)
	if o["channel_trade_no"] != "T1" {
		t.Fatalf("trade no changed: %v", o)
	}
}

func TestExpiry(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	no := h.createOrder("stuA", h.productAll)
	no2 := h.createOrder("stuA", h.productAll)
	no3 := h.createOrder("stuA", h.productAll)
	h.clock.Add(31 * time.Minute)

	// 直接调用服务的 Pay：超时订单在这里被关闭
	if _, _, err := h.pay.Service().Pay(ctx, no3, "mock"); !errors.Is(err, payment.ErrOrderExpired) {
		t.Fatalf("Pay expired err = %v", err)
	}
	// 读订单时顺带关闭
	_, o := h.as("stuA", "GET", "/pay/orders/"+no, nil)
	if o["status"] != "closed" || o["closed_at"] == nil {
		t.Fatalf("expired order: %v", o)
	}
	if code, _ := h.as("stuA", "POST", "/pay/orders/"+no+"/pay", map[string]string{"channel": "mock"}); code != 409 {
		t.Fatalf("pay expired: %d", code)
	}
	// 后台任务入口：已全部关闭，没有剩余
	if n, err := h.pay.Service().CloseExpired(ctx); err != nil || n != 0 {
		t.Fatalf("CloseExpired = %d, %v", n, err)
	}
	_, o = h.as("stuA", "GET", "/pay/orders/"+no2, nil)
	if o["status"] != "closed" {
		t.Fatalf("order2: %v", o)
	}
	// 关闭后才到账：仍记为已支付
	o2, newly, err := h.pay.Service().MarkPaid(ctx, "mock", payment.Notify{OrderNo: no2, TradeNo: "LATE", AmountCents: 1990})
	if err != nil || !newly || o2.Status != payment.StatusPaid {
		t.Fatalf("late payment: %v %v %+v", err, newly, o2)
	}
	// 新订单不受影响
	no4 := h.createOrder("stuA", h.productAll)
	if o := h.payMock("stuA", no4); o["status"] != "paid" {
		t.Fatalf("new order: %v", o)
	}
}

func TestRefund(t *testing.T) {
	h := setup(t)
	no := h.createOrder("stuA", h.productAll)
	pending := h.createOrder("stuA", h.productAll)
	h.payMock("stuA", no)

	if code, _ := h.as("adminA", "POST", "/admin/pay/orders/"+no+"/refund", map[string]string{"reason": "x"}); code != 403 {
		t.Fatalf("school admin refund: %d", code)
	}
	if code, _ := h.as("stuA", "POST", "/admin/pay/orders/"+no+"/refund", map[string]string{"reason": "x"}); code != 403 {
		t.Fatalf("student refund: %d", code)
	}
	if code, _ := h.as("root", "POST", "/admin/pay/orders/"+pending+"/refund", map[string]string{}); code != 409 {
		t.Fatalf("refund pending: %d", code)
	}
	h.block.Store(true)
	if code, m := h.as("root", "POST", "/admin/pay/orders/"+no+"/refund", map[string]string{"reason": "x"}); code != 409 || m["error"] != "请在业务订单里退款" {
		t.Fatalf("blocked refund: %d %v", code, m)
	}
	h.block.Store(false)
	code, rf := h.as("root", "POST", "/admin/pay/orders/"+no+"/refund", map[string]string{"reason": "用户申请"})
	if code != 200 || rf["status"] != "success" || rf["amount_cents"].(float64) != 1990 {
		t.Fatalf("refund: %d %v", code, rf)
	}
	if code, _ := h.as("root", "POST", "/admin/pay/orders/"+no+"/refund", map[string]string{}); code != 409 {
		t.Fatalf("refund twice: %d", code)
	}
	code, m := h.as("root", "GET", "/admin/pay/orders/"+no, nil)
	if code != 200 || m["order"].(map[string]any)["status"] != "refunded" || len(m["refunds"].([]any)) != 1 {
		t.Fatalf("after refund: %v", m)
	}
	// 退款后再来重复的支付通知：不会改回已支付
	h.pay.Service().MarkPaid(context.Background(), "mock", payment.Notify{OrderNo: no, TradeNo: "MOCK" + no, AmountCents: 1990})
	_, o := h.as("stuA", "GET", "/pay/orders/"+no, nil)
	if o["status"] != "refunded" || h.paid.Load() != 1 {
		t.Fatalf("after duplicate notify on refunded: %v", o)
	}
}

func TestAdminTenantIsolation(t *testing.T) {
	h := setup(t)
	a1 := h.createOrder("stuA", h.productAll)
	h.createOrder("stuA2", h.productA)
	b1 := h.createOrder("stuB", h.productAll)
	h.payMock("stuB", b1)

	// 学校管理员只看本校，传 tenant_id 也没用
	_, m := h.as("adminA", "GET", fmt.Sprintf("/admin/pay/orders?tenant_id=%d", h.tenantB), nil)
	if m["total"].(float64) != 2 {
		t.Fatalf("school admin list: %v", m)
	}
	for _, it := range m["items"].([]any) {
		if it.(map[string]any)["tenant_name"] != "学校A" {
			t.Fatalf("leaked order: %v", it)
		}
	}
	if code, _ := h.as("adminA", "GET", "/admin/pay/orders/"+b1, nil); code != 404 {
		t.Fatalf("school admin get other tenant order: %d", code)
	}
	if code, _ := h.as("adminA", "GET", "/admin/pay/orders/"+a1, nil); code != 200 {
		t.Fatalf("school admin get own order: %d", code)
	}
	// 学生不能访问管理接口
	if code, _ := h.as("stuA", "GET", "/admin/pay/orders", nil); code != 403 {
		t.Fatalf("student admin list: %d", code)
	}
	// 超级管理员看全部，可按学校、状态、关键字筛选
	_, m = h.as("root", "GET", "/admin/pay/orders", nil)
	if m["total"].(float64) != 3 {
		t.Fatalf("super list: %v", m)
	}
	_, m = h.as("root", "GET", fmt.Sprintf("/admin/pay/orders?tenant_id=%d", h.tenantB), nil)
	if m["total"].(float64) != 1 {
		t.Fatalf("super list tenant B: %v", m)
	}
	_, m = h.as("root", "GET", "/admin/pay/orders?status=paid", nil)
	if m["total"].(float64) != 1 {
		t.Fatalf("super list paid: %v", m)
	}
	_, m = h.as("root", "GET", "/admin/pay/orders?keyword=stuA2", nil)
	if m["total"].(float64) != 1 {
		t.Fatalf("keyword: %v", m)
	}
	_, m = h.as("root", "GET", "/admin/pay/orders?keyword="+a1, nil)
	if m["total"].(float64) != 1 {
		t.Fatalf("keyword order no: %v", m)
	}
	_, m = h.as("root", "GET", "/admin/pay/orders?page=2&page_size=2", nil)
	if m["total"].(float64) != 3 || len(m["items"].([]any)) != 1 {
		t.Fatalf("paging: %v", m)
	}
}

func TestProductAdmin(t *testing.T) {
	h := setup(t)
	if code, _ := h.as("adminA", "GET", "/admin/pay/products", nil); code != 403 {
		t.Fatalf("school admin products: %d", code)
	}
	code, p := h.as("root", "POST", "/admin/pay/products", map[string]any{"code": "report", "name": "一对一测评报告", "price_cents": 4900})
	if code != 201 || p["active"] != true {
		t.Fatalf("create product: %d %v", code, p)
	}
	if code, _ := h.as("root", "POST", "/admin/pay/products", map[string]any{"code": "report", "name": "重复", "price_cents": 100}); code != 409 {
		t.Fatalf("duplicate code: %d", code)
	}
	if code, m := h.as("root", "POST", "/admin/pay/products", map[string]any{"code": "free", "name": "免费", "price_cents": 0}); code != 400 {
		t.Fatalf("zero price: %d %v", code, m)
	}
	id := uint64(p["id"].(float64))
	code, p = h.as("root", "PUT", fmt.Sprintf("/admin/pay/products/%d", id), map[string]any{"name": "测评报告", "price_cents": 3900, "active": false})
	if code != 200 || p["active"] != false || p["price_cents"].(float64) != 3900 || p["code"] != "report" {
		t.Fatalf("update product: %d %v", code, p)
	}
	if code, _ := h.as("root", "PUT", "/admin/pay/products/99999", map[string]any{"name": "x", "price_cents": 1}); code != 404 {
		t.Fatalf("update missing: %d", code)
	}
	_, m := h.as("root", "GET", "/admin/pay/products", nil)
	if len(m["items"].([]any)) != 4 {
		t.Fatalf("list products: %v", m)
	}
	// EnsureProduct 幂等，不覆盖管理员的修改
	ctx := context.Background()
	id2, created, err := h.pay.Service().EnsureProduct(ctx, payment.ProductInput{Code: "report", Name: "一对一测评报告", PriceCents: 4900, Active: true})
	if err != nil || created || id2 != id {
		t.Fatalf("EnsureProduct: %d %v %v", id2, created, err)
	}
	if got, _ := h.pay.Service().GetProduct(ctx, id); got.PriceCents != 3900 {
		t.Fatalf("EnsureProduct overwrote: %+v", got)
	}
}
