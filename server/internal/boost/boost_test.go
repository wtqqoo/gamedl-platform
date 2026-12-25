package boost_test

// 集成测试：连接真实 MySQL 8。运行：TEST_DATABASE_DSN='root:root@tcp(127.0.0.1:3306)/' go test ./...

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"

	"common/captcha"
	"common/identity"
	"common/payment"
	"common/storage"
	"common/wechatmp"
	"gameplatform/internal/audit"
	"gameplatform/internal/boost"
	"gameplatform/internal/ledger"
	"gameplatform/internal/market"
	"gameplatform/internal/media"
	"gameplatform/internal/notify"
	"gameplatform/internal/tenantpush"
)

func init() { gin.SetMode(gin.ReleaseMode) }

type harness struct {
	t     *testing.T
	db    *sql.DB
	ts    *httptest.Server
	r     *gin.Engine
	tok   map[string]string
	bst   *boost.Module
	led   *ledger.Module
	push  *tenantpush.Module
	audit *audit.Module
	// skew 是加到代练模块时钟上的偏移（纳秒），用来测超时。
	skew atomic.Int64
	// paySkew 是加到支付模块时钟上的偏移，用来测异步退款的定时查询。
	paySkew atomic.Int64
	pay     *payment.Module
	slow    *slowChannel
	payout  *fakePayout
	bank    *fakePayout                   // 提现到银行卡的打款渠道
	payouts map[string]payment.Transferer // 账本用的就是这个 map，测试里删掉某种收款方式就等于没开自动打款
	sms     *identity.MockSMS

	tenantA, tenantB, shopA, game uint64
}

var phones = map[string]string{
	"admin": "13900000000", "ownerA": "13900000001", "ownerB": "13900000002", "buyer": "13900000005", "buyer2": "13900000006",
	"boosterA": "13900000007", "boosterA2": "13900000008", "boosterB": "13900000009",
}

func setup(t *testing.T, orderTTL time.Duration) *harness {
	base := os.Getenv("TEST_DATABASE_DSN")
	if base == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	admin, err := sql.Open("mysql", base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("boost_test_%d", time.Now().UnixNano())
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
	for _, mig := range []func(*sql.DB) error{identity.Migrate, payment.Migrate, wechatmp.Migrate, market.Migrate, notify.Migrate, tenantpush.Migrate, audit.Migrate, ledger.Migrate, boost.Migrate, boost.Migrate} {
		if err := mig(db); err != nil {
			t.Fatal(err)
		}
	}
	h := &harness{t: t, db: db, tok: map[string]string{}, slow: &slowChannel{}, payout: &fakePayout{}, bank: &fakePayout{}, sms: identity.NewMockSMS()}
	h.payouts = map[string]payment.Transferer{ledger.PayeeAlipay: h.payout, ledger.PayeeBank: h.bank}
	var mk *market.Module
	accounts, err := identity.New(identity.Config{
		DB: db, JWTSecret: "test-secret-test-secret-test-secret!!", Roles: []identity.Role{"user", market.PlatformAdmin}, DisableRateLimit: true,
		SMS: h.sms, AllowSignup: true, SignupRole: "user",
		SecondFactor: func(u identity.User) bool { return u.Role == market.PlatformAdmin }, // 和 main.go 一致
		DeleteAccountCheck: func(ctx context.Context, tx *sql.Tx, u identity.User) error {
			if err := mk.AccountDeletionCheck(ctx, tx, u); err != nil {
				return err
			}
			return h.bst.AccountDeletionCheck(ctx, tx, u)
		},
		OnAccountDeleted: func(ctx context.Context, tx *sql.Tx, u identity.User) error {
			if err := mk.OnAccountDeleted(ctx, tx, u); err != nil {
				return err
			}
			return h.bst.OnAccountDeleted(ctx, tx, u)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mp, err := wechatmp.New(wechatmp.Config{DB: db, Identity: accounts, AppID: "wxtest", AppSecret: "secret",
		PublicBase: "https://m.example.com", StateSecret: "test-secret-test-secret-test-secret!!"})
	if err != nil {
		t.Fatal(err)
	}
	pay, err := payment.New(payment.Config{DB: db, Identity: accounts, EnableMock: true, OrderTTL: orderTTL, OpenID: mp.OpenID,
		Providers: []payment.Provider{h.slow},
		Now:       func() time.Time { return time.Now().Add(time.Duration(h.paySkew.Load())) },
		OnPaid:    func(ctx context.Context, tx *sql.Tx, o payment.Order) error { return h.bst.OnPaid(ctx, tx, o) },
		OnRefundFinished: func(ctx context.Context, tx *sql.Tx, o payment.Order, rf payment.Refund) error {
			return h.bst.OnRefundFinished(ctx, tx, o, rf)
		},
		AdminRefundCheck: func(ctx context.Context, o payment.Order) error { return h.bst.GuardAdminRefund(ctx, o) },
		AdminScope: func(p identity.Principal) payment.Scope {
			if p.Role == market.PlatformAdmin {
				return payment.ScopePlatform
			}
			return payment.ScopeNone
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.pay = pay
	mk, err = market.New(market.Config{DB: db, Identity: accounts, Payment: pay})
	if err != nil {
		t.Fatal(err)
	}
	ntf, err := notify.New(notify.Config{DB: db, Identity: accounts})
	if err != nil {
		t.Fatal(err)
	}
	led, err := ledger.New(ledger.Config{DB: db, Identity: accounts, Market: mk, Notify: ntf, MinWithdrawCents: 1000,
		Payouts: h.payouts})
	if err != nil {
		t.Fatal(err)
	}
	h.led = led
	r := gin.New()
	h.r = r
	h.ts = httptest.NewServer(r)
	t.Cleanup(h.ts.Close)
	files, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	up, err := storage.NewLocalUploader(files, h.ts.URL+"/api", []byte("upload-secret-for-tests"))
	if err != nil {
		t.Fatal(err)
	}
	med, err := media.New(media.Config{Identity: accounts, Uploader: up})
	if err != nil {
		t.Fatal(err)
	}
	// 测试里的机器人是本地 httptest 地址，放行
	if h.push, err = tenantpush.New(tenantpush.Config{DB: db, Market: mk, CheckURL: func(string) error { return nil }}); err != nil {
		t.Fatal(err)
	}
	if h.bst, err = boost.New(boost.Config{DB: db, Identity: accounts, Payment: pay, Market: mk, Ledger: led, Media: med, Notify: ntf, Push: h.push, CredentialKey: bytes.Repeat([]byte{1}, 32),
		Now: func() time.Time { return time.Now().Add(time.Duration(h.skew.Load())) }}); err != nil {
		t.Fatal(err)
	}
	au, err := audit.New(audit.Config{DB: db, Identity: accounts, Market: mk, Prefix: "/api"})
	if err != nil {
		t.Fatal(err)
	}
	h.audit = au
	api := r.Group("/api")
	api.Use(au.Middleware(), h.bst.BlockDisabled())
	up.RegisterRoutes(api)
	med.RegisterRoutes(api)
	ntf.RegisterRoutes(api)
	accounts.RegisterRoutes(api)
	captcha.New(captcha.Config{}).RegisterRoutes(api) // 和 main.go 一致，openapi 测试要求路由齐全
	pay.RegisterRoutes(api)
	mp.RegisterRoutes(api)
	mk.RegisterRoutes(api)
	led.RegisterRoutes(api)
	h.bst.RegisterRoutes(api)
	h.push.RegisterRoutes(api)
	au.RegisterRoutes(api)

	ctx := context.Background()
	for user, phone := range phones {
		role := identity.Role("user")
		if user == "admin" {
			role = market.PlatformAdmin
		}
		if _, err := accounts.Service().CreateUser(ctx, identity.NewUser{Role: role, Username: user, Password: "password123", Phone: phone}); err != nil {
			t.Fatal(err)
		}
		code, m := h.call("", "POST", "/auth/login", map[string]string{"username": phone, "password": "password123"})
		if user == "admin" {
			// 平台管理员要第二步短信验证
			if code != 202 {
				t.Fatalf("admin password step = %d %v", code, m)
			}
			_, m = h.call("", "POST", "/auth/login/2fa", map[string]string{"mfa_token": m["mfa_token"].(string), "code": h.sms.LastCode(phone, identity.PurposeLogin2FA)})
		}
		h.tok[user] = m["access_token"].(string)
	}

	h.game = id(h.must(201, "admin", "POST", "/admin/games", map[string]any{
		"code": "wzry", "name": "王者荣耀", "active": true,
		"attrs": map[string]any{"servers": []string{"微信区", "QQ区"}, "ranks": []string{"青铜", "白银", "黄金", "铂金", "钻石", "星耀", "王者"}},
	}))
	h.tenantA = id(h.must(201, "admin", "POST", "/admin/tenants", map[string]any{"code": "shop-a", "name": "A", "owner_phone": phones["ownerA"]}))
	h.tenantB = id(h.must(201, "admin", "POST", "/admin/tenants", map[string]any{"code": "shop-b", "name": "B", "owner_phone": phones["ownerB"]}))
	h.shopA = id(h.must(201, "ownerA", "POST", h.conA("/shops"), map[string]any{"slug": "a-boost", "name": "A 代练"}))
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)), map[string]any{"boost_enabled": true})
	return h
}

func (h *harness) conA(path string) string {
	return fmt.Sprintf("/console/tenants/%d%s", h.tenantA, path)
}
func (h *harness) conB(path string) string {
	return fmt.Sprintf("/console/tenants/%d%s", h.tenantB, path)
}

func (h *harness) call(token, method, path string, body any) (int, map[string]any) {
	h.t.Helper()
	b, _ := json.Marshal(body)
	if body == nil {
		b = nil
	}
	req, _ := http.NewRequest(method, h.ts.URL+"/api"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m
}

func (h *harness) must(want int, user, method, path string, body any) map[string]any {
	h.t.Helper()
	code, m := h.call(h.tok[user], method, path, body)
	if code != want {
		h.t.Fatalf("%s %s %s = %d, want %d: %v", user, method, path, code, want, m)
	}
	return m
}

func id(m map[string]any) uint64 { return uint64(m["id"].(float64)) }

// item 发布一个“白银到星耀”的商品：白银→黄金 20 元，黄金→铂金 30 元，铂金→钻石 40 元，钻石→星耀 50 元。
func (h *harness) item() uint64 {
	h.t.Helper()
	return id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "title": "王者上分", "hours_per_step": 12, "require_account": true, "active": true,
		"step_prices": map[string]int64{"白银": 2000, "黄金": 3000, "铂金": 4000, "钻石": 5000},
	}))
}

var account = map[string]string{"account": "wx_player", "password": "game-pass-123"}

func (h *harness) order(user string, item uint64, from, to string) map[string]any {
	h.t.Helper()
	return h.must(201, user, "POST", "/market/boost/orders", map[string]any{
		"item_id": item, "server": "微信区", "from_rank": from, "to_rank": to, "account": account, "note": "晚上打",
	})
}

func TestItemValidationAndIsolation(t *testing.T) {
	h := setup(t, 0)
	base := map[string]any{"shop_id": h.shopA, "game_id": h.game, "title": "x", "hours_per_step": 12, "active": true}
	with := func(prices map[string]int64) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		m["step_prices"] = prices
		return m
	}
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), with(map[string]int64{"王者": 100})) // 最高段位
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), with(map[string]int64{"传说": 100})) // 不存在的段位
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), with(map[string]int64{"黄金": 0}))   // 价格为 0
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), with(map[string]int64{}))          // 没定价
	h.must(404, "ownerB", "POST", h.conB("/boost-items"), with(map[string]int64{"黄金": 100})) // 别人的店铺

	// 店铺没开通代练时不能发布
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)), map[string]any{"boost_enabled": false})
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), with(map[string]int64{"黄金": 100}))
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)), map[string]any{"boost_enabled": true})

	item := h.item()
	h.must(404, "ownerB", "PUT", h.conB(fmt.Sprintf("/boost-items/%d", item)), with(map[string]int64{"黄金": 1}))
	if m := h.must(200, "ownerB", "GET", h.conB("/boost-items"), nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("B sees A's items: %v", m)
	}
	if m := h.must(200, "", "GET", "/market/shops/a-boost/boost-items?game=wzry", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("public items: %v", m)
	}
}

func TestQuoteAndPlaceOrder(t *testing.T) {
	h := setup(t, 0)
	item := h.item()

	q := h.must(200, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "from_rank": "黄金", "to_rank": "星耀"})
	if q["amount_cents"].(float64) != 12000 || q["steps"].(float64) != 3 || q["promised_hours"].(float64) != 36 {
		t.Fatalf("quote: %v", q)
	}
	h.must(400, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "from_rank": "青铜", "to_rank": "黄金"}) // 青铜段没定价
	h.must(400, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "from_rank": "钻石", "to_rank": "黄金"})

	// 下单：要登录、要区服、要账号
	if code, _ := h.call("", "POST", "/market/boost/orders", map[string]any{"item_id": item, "from_rank": "黄金", "to_rank": "星耀"}); code != 401 {
		t.Fatalf("anonymous order = %d", code)
	}
	h.must(400, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "微信区", "from_rank": "黄金", "to_rank": "星耀"})
	h.must(400, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "火星区", "from_rank": "黄金", "to_rank": "星耀", "account": account})

	// 客户端传的金额被忽略，按服务端报价
	o := h.must(201, "buyer", "POST", "/market/boost/orders", map[string]any{
		"item_id": item, "server": "微信区", "from_rank": "黄金", "to_rank": "星耀", "account": account, "amount_cents": 1,
	})
	if o["amount_cents"].(float64) != 12000 || o["status"] != "pending_payment" || o["commission_bps"].(float64) != 500 ||
		o["has_account"] != true || o["shop_name"] != "A 代练" || o["promised_hours"].(float64) != 36 {
		t.Fatalf("order: %v", o)
	}
	// 账号是加密存的
	var sealed []byte
	if err := h.db.QueryRow(`SELECT ciphertext FROM boost_credentials WHERE boost_order_id = ?`, id(o)).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("game-pass-123")) {
		t.Fatal("password stored in plaintext")
	}
	// 对应的支付订单归属卖方租户、金额一致
	_, po := h.call(h.tok["buyer"], "GET", "/pay/orders/"+o["order_no"].(string), nil)
	if po["tenant_id"].(float64) != float64(h.tenantA) || po["amount_cents"].(float64) != 12000 || po["product_id"].(float64) != 0 {
		t.Fatalf("payment order: %v", po)
	}
	// 未支付的订单不出现在租户的代练订单列表里
	if m := h.must(200, "ownerA", "GET", h.conA("/boost-orders"), nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("unpaid listed: %v", m)
	}
	// 别人看不到我的订单
	h.must(404, "buyer2", "GET", fmt.Sprintf("/me/boost-orders/%d", id(o)), nil)
}

func TestPaymentMovesOrderToWaiting(t *testing.T) {
	h := setup(t, 0)
	item := h.item()
	o := h.order("buyer", item, "白银", "铂金")
	no := o["order_no"].(string)

	// 下单后平台改抽佣、店铺改价格：不影响已下的单
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantA), map[string]any{"commission_bps": 1000})
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", item)), map[string]any{
		"title": "涨价了", "hours_per_step": 12, "require_account": true, "active": true, "step_prices": map[string]int64{"白银": 9900, "黄金": 9900},
	})

	h.must(200, "buyer", "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, "buyer", "POST", "/pay/mock/"+no+"/confirm", nil)

	got := h.must(200, "buyer", "GET", fmt.Sprintf("/me/boost-orders/%d", id(o)), nil)
	if got["status"] != "waiting" || got["pay_status"] != "paid" || got["paid_at"] == nil ||
		got["amount_cents"].(float64) != 5000 || got["commission_bps"].(float64) != 500 {
		t.Fatalf("after pay: %v", got)
	}
	// 租户后台能看到待接单；B 看不到
	if m := h.must(200, "ownerA", "GET", h.conA("/boost-orders?status=waiting"), nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("tenant A waiting: %v", m)
	}
	h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/boost-orders/%d", id(o))), nil)
	h.must(404, "ownerB", "GET", h.conB(fmt.Sprintf("/boost-orders/%d", id(o))), nil)
	if m := h.must(200, "ownerB", "GET", h.conB("/boost-orders"), nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("tenant B: %v", m)
	}
	// 新订单按新价格和新抽佣
	o2 := h.order("buyer", item, "白银", "铂金")
	if o2["amount_cents"].(float64) != 19800 || o2["commission_bps"].(float64) != 1000 {
		t.Fatalf("new order: %v", o2)
	}
	// 我的订单列表
	if m := h.must(200, "buyer", "GET", "/me/boost-orders", nil); len(m["items"].([]any)) != 2 {
		t.Fatalf("my orders: %v", m)
	}
}

func TestUnpaidOrderCloses(t *testing.T) {
	h := setup(t, time.Second)
	item := h.item()
	o := h.order("buyer", item, "白银", "黄金")
	time.Sleep(1500 * time.Millisecond)
	got := h.must(200, "buyer", "GET", fmt.Sprintf("/me/boost-orders/%d", id(o)), nil)
	if got["status"] != "closed" || got["pay_status"] != "closed" {
		t.Fatalf("expired order: %v", got)
	}
	h.must(409, "buyer", "POST", "/pay/orders/"+o["order_no"].(string)+"/pay", map[string]any{"channel": "mock"})
}

func TestSuspendedTenantCannotSell(t *testing.T) {
	h := setup(t, 0)
	item := h.item()
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantA), map[string]any{"status": "suspended"})
	h.must(404, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "from_rank": "黄金", "to_rank": "星耀"})
	h.must(404, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "微信区", "from_rank": "黄金", "to_rank": "星耀", "account": account})
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantA), map[string]any{"status": "active"})
	// 商品下架同样不能买
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", item)), map[string]any{
		"title": "x", "hours_per_step": 12, "active": false, "step_prices": map[string]int64{"黄金": 100},
	})
	h.must(404, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "from_rank": "黄金", "to_rank": "铂金"})
}

// upload 以 user 身份走完整的直传流程，返回图片地址。
func (h *harness) upload(user string) string {
	h.t.Helper()
	return h.uploadFor(user, "evidence")
}

// uploadFor 以 user 的身份按用途上传一张 1x1 的 PNG，返回图片地址。
func (h *harness) uploadFor(user, purpose string) string {
	h.t.Helper()
	f := h.must(200, user, "POST", "/uploads", map[string]any{"purpose": purpose, "content_type": "image/png"})
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range f["fields"].(map[string]any) {
		w.WriteField(k, v.(string))
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	fw, _ := w.CreateFormFile("file", "shot.png")
	png.Encode(fw, img)
	w.Close()
	res, err := http.Post(f["url"].(string), w.FormDataContentType(), &body)
	if err != nil || res.StatusCode != 204 {
		h.t.Fatalf("upload: %v %v", res, err)
	}
	res.Body.Close()
	return f["file_url"].(string)
}

// shot 是带一张本人上传截图的说明。
func (h *harness) shot(user string) map[string]any {
	return map[string]any{"note": "打到铂金了", "images": []string{h.upload(user)}}
}

// withdraw 申请提现：先让 user 给自己手机发确认验证码，再带上验证码提交。
func (h *harness) withdraw(want int, user, path string, body map[string]any) map[string]any {
	h.t.Helper()
	h.must(200, user, "POST", "/auth/sms/send-verify", nil)
	b := map[string]any{"sms_code": h.sms.LastCode(phones[user], identity.PurposeVerify)}
	for k, v := range body {
		b[k] = v
	}
	return h.must(want, user, "POST", path, b)
}
