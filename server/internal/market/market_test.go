package market_test

// 集成测试：连接真实 MySQL 8，每个测试建一个临时库，结束后删除。
// 运行：TEST_DATABASE_DSN='root:root@tcp(127.0.0.1:3306)/' go test ./...
// 未设置 TEST_DATABASE_DSN 时跳过。

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"

	"common/identity"
	"common/payment"
	"gameplatform/internal/market"
)

func init() { gin.SetMode(gin.ReleaseMode) }

type harness struct {
	t   *testing.T
	db  *sql.DB
	ts  *httptest.Server
	pay *payment.Module
	tok map[string]string // 用户名 → 访问令牌
	uid map[string]uint64
}

var phones = map[string]string{
	"admin":    "13900000000",
	"ownerA":   "13900000001",
	"ownerB":   "13900000002",
	"staffA":   "13900000003",
	"booster":  "13900000004",
	"buyer":    "13900000005",
	"outsider": "13900000006",
}

func setup(t *testing.T) *harness {
	base := os.Getenv("TEST_DATABASE_DSN")
	if base == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	admin, err := sql.Open("mysql", base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("market_test_%d", time.Now().UnixNano())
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
	for _, mig := range []func(*sql.DB) error{identity.Migrate, payment.Migrate, market.Migrate, market.Migrate} {
		if err := mig(db); err != nil {
			t.Fatal(err)
		}
	}

	accounts, err := identity.New(identity.Config{
		DB: db, JWTSecret: "test-secret-test-secret-test-secret!!", Roles: []identity.Role{"user", market.PlatformAdmin},
		SMS: identity.NewMockSMS(), AllowSignup: true, SignupRole: "user", DisableRateLimit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pay, err := payment.New(payment.Config{DB: db, Identity: accounts, EnableMock: true})
	if err != nil {
		t.Fatal(err)
	}
	mk, err := market.New(market.Config{DB: db, Identity: accounts, Payment: pay, BuyerBaseURL: "https://m.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	api := r.Group("/api")
	accounts.RegisterRoutes(api)
	pay.RegisterRoutes(api)
	mk.RegisterRoutes(api)
	h := &harness{t: t, db: db, ts: httptest.NewServer(r), pay: pay, tok: map[string]string{}, uid: map[string]uint64{}}
	t.Cleanup(h.ts.Close)

	ctx := context.Background()
	for user, phone := range phones {
		role := identity.Role("user")
		if user == "admin" {
			role = market.PlatformAdmin
		}
		id, err := accounts.Service().CreateUser(ctx, identity.NewUser{Role: role, Username: user, Password: "password123", Phone: phone})
		if err != nil {
			t.Fatal(err)
		}
		h.uid[user] = id
		code, m := h.call("", "POST", "/auth/login", map[string]string{"username": phone, "password": "password123"})
		if code != 200 {
			t.Fatalf("login %s: %d %v", user, code, m)
		}
		h.tok[user] = m["access_token"].(string)
	}
	return h
}

func (h *harness) call(token, method, path string, body any) (int, map[string]any) {
	h.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, h.ts.URL+"/api"+path, rd)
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

func (h *harness) as(user, method, path string, body any) (int, map[string]any) {
	h.t.Helper()
	return h.call(h.tok[user], method, path, body)
}

// must 断言状态码，返回响应。
func (h *harness) must(want int, user, method, path string, body any) map[string]any {
	h.t.Helper()
	code, m := h.as(user, method, path, body)
	if code != want {
		h.t.Fatalf("%s %s %s = %d, want %d: %v", user, method, path, code, want, m)
	}
	return m
}

func id(m map[string]any) uint64 { return uint64(m["id"].(float64)) }

// world 建好两个租户、一个游戏和租户 A 的一家店铺。
type world struct {
	tenantA, tenantB, game, shopA uint64
}

func (h *harness) world() world {
	h.t.Helper()
	var w world
	w.game = id(h.must(201, "admin", "POST", "/admin/games", map[string]any{
		"code": "wzry", "name": "王者荣耀", "active": true,
		"attrs": map[string]any{"servers": []string{"微信区", "QQ区"}, "ranks": []string{"青铜", "白银", "黄金", "铂金", "钻石", "星耀", "王者"}},
	}))
	w.tenantA = id(h.must(201, "admin", "POST", "/admin/tenants", map[string]any{"code": "shop-a", "name": "A 工作室", "owner_phone": phones["ownerA"]}))
	w.tenantB = id(h.must(201, "admin", "POST", "/admin/tenants", map[string]any{"code": "shop-b", "name": "B 工作室", "owner_phone": phones["ownerB"]}))
	w.shopA = id(h.must(201, "ownerA", "POST", fmt.Sprintf("/console/tenants/%d/shops", w.tenantA), map[string]any{
		"slug": "a-boost", "name": "A 代练小店", "theme": map[string]any{"primary": "#ff6600"},
	}))
	h.must(200, "ownerA", "PUT", fmt.Sprintf("/console/tenants/%d/shops/%d/games/%d", w.tenantA, w.shopA, w.game), map[string]any{
		"display_name": "王者上分", "boost_enabled": true,
	})
	return w
}

func TestPlatformAdmin(t *testing.T) {
	h := setup(t)
	w := h.world()

	// 普通用户不能进平台后台
	h.must(403, "ownerA", "GET", "/admin/tenants", nil)
	// 租户代码重复、店主未注册、格式不对
	h.must(409, "admin", "POST", "/admin/tenants", map[string]any{"code": "shop-a", "name": "x", "owner_phone": phones["buyer"]})
	h.must(400, "admin", "POST", "/admin/tenants", map[string]any{"code": "shop-c", "name": "x", "owner_phone": "13811112222"})
	h.must(400, "admin", "POST", "/admin/tenants", map[string]any{"code": "Bad Code", "name": "x", "owner_phone": phones["buyer"]})
	// 游戏段位不能重复
	h.must(400, "admin", "POST", "/admin/games", map[string]any{"code": "lol", "name": "英雄联盟", "attrs": map[string]any{"ranks": []string{"黄金", "黄金"}}})

	// 抽佣：默认 5%，可单独设置，-1 恢复默认
	con := fmt.Sprintf("/console/tenants/%d", w.tenantA)
	if m := h.must(200, "ownerA", "GET", con, nil); m["effective_commission_bps"].(float64) != 500 || m["my_role"] != "owner" {
		t.Fatalf("console: %v", m)
	}
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", w.tenantA), map[string]any{"commission_bps": 800})
	if m := h.must(200, "ownerA", "GET", con, nil); m["effective_commission_bps"].(float64) != 800 {
		t.Fatalf("custom commission: %v", m)
	}
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", w.tenantA), map[string]any{"commission_bps": -1})
	if m := h.must(200, "ownerA", "GET", con, nil); m["effective_commission_bps"].(float64) != 500 {
		t.Fatalf("default commission: %v", m)
	}
	h.must(400, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", w.tenantA), map[string]any{"commission_bps": 10001})

	// 平台管理员可以进任何租户后台
	if m := h.must(200, "admin", "GET", fmt.Sprintf("/console/tenants/%d", w.tenantB), nil); m["my_role"] != "owner" {
		t.Fatalf("admin console: %v", m)
	}
}

func TestTenantIsolationAndRoles(t *testing.T) {
	h := setup(t)
	w := h.world()
	conA, conB := fmt.Sprintf("/console/tenants/%d", w.tenantA), fmt.Sprintf("/console/tenants/%d", w.tenantB)

	// 非成员一律 404，不暴露租户是否存在
	h.must(404, "outsider", "GET", conA, nil)
	h.must(404, "ownerB", "GET", conA+"/shops", nil)
	h.must(404, "outsider", "GET", "/console/tenants/99999", nil)
	// B 的店主不能借自己的租户路径改 A 的店铺
	h.must(404, "ownerB", "PUT", fmt.Sprintf("%s/shops/%d", conB, w.shopA), map[string]any{"name": "被篡改"})
	h.must(404, "ownerB", "PUT", fmt.Sprintf("%s/shops/%d/games/%d", conB, w.shopA, w.game), map[string]any{})

	// 店主加客服；客服只读
	h.must(204, "ownerA", "PUT", conA+"/members", map[string]any{"phone": phones["staffA"], "role": "staff"})
	if m := h.must(200, "staffA", "GET", conA+"/shops", nil); m["buyer_base_url"] != "https://m.example.com" {
		t.Fatalf("buyer_base_url: %v", m["buyer_base_url"])
	}
	h.must(403, "staffA", "POST", conA+"/shops", map[string]any{"slug": "staff-shop", "name": "x"})
	h.must(403, "staffA", "PUT", conA+"/members", map[string]any{"phone": phones["buyer"], "role": "admin"})
	// 升为管理员后可以开店，但不能管成员
	h.must(204, "ownerA", "PUT", conA+"/members", map[string]any{"phone": phones["staffA"], "role": "admin"})
	h.must(201, "staffA", "POST", conA+"/shops", map[string]any{"slug": "a-second", "name": "A 二店"})
	h.must(403, "staffA", "DELETE", fmt.Sprintf("%s/members/%d", conA, h.uid["ownerA"]), nil)
	// 店主不能被改角色或移除；不存在的角色不行
	h.must(400, "ownerA", "PUT", conA+"/members", map[string]any{"phone": phones["ownerA"], "role": "admin"})
	h.must(400, "ownerA", "DELETE", fmt.Sprintf("%s/members/%d", conA, h.uid["ownerA"]), nil)
	h.must(400, "ownerA", "PUT", conA+"/members", map[string]any{"phone": phones["buyer"], "role": "owner"})
	if m := h.must(200, "ownerA", "GET", conA+"/members", nil); len(m["items"].([]any)) != 2 {
		t.Fatalf("members: %v", m)
	}
	// 移除后就进不了后台
	h.must(204, "ownerA", "DELETE", fmt.Sprintf("%s/members/%d", conA, h.uid["staffA"]), nil)
	h.must(404, "staffA", "GET", conA, nil)

	// 店铺地址全平台唯一
	h.must(409, "ownerB", "POST", conB+"/shops", map[string]any{"slug": "a-boost", "name": "撞名"})
	h.must(400, "ownerB", "POST", conB+"/shops", map[string]any{"slug": "b-shop", "name": "x", "theme": "not-json-object-but-string-is-valid"})

	// 我所在的租户
	if m := h.must(200, "ownerA", "GET", "/me/tenants", nil); len(m["memberships"].([]any)) != 1 || m["booster"] != nil {
		t.Fatalf("my tenants: %v", m)
	}
}

func TestBoosters(t *testing.T) {
	h := setup(t)
	w := h.world()
	conA, conB := fmt.Sprintf("/console/tenants/%d", w.tenantA), fmt.Sprintf("/console/tenants/%d", w.tenantB)

	b := h.must(201, "ownerA", "POST", conA+"/boosters", map[string]any{"phone": phones["booster"], "nickname": "阿强"})
	if b["tenant_id"].(float64) != float64(w.tenantA) || b["status"] != "active" {
		t.Fatalf("booster: %v", b)
	}
	// 一个用户只能挂靠一个租户
	h.must(409, "ownerB", "POST", conB+"/boosters", map[string]any{"phone": phones["booster"]})
	h.must(400, "ownerA", "POST", conA+"/boosters", map[string]any{"phone": "13811112222"})
	// 打手自己能看到自己的身份
	if m := h.must(200, "booster", "GET", "/me/tenants", nil); m["booster"].(map[string]any)["nickname"] != "阿强" {
		t.Fatalf("me as booster: %v", m)
	}
	// B 不能暂停 A 的打手
	h.must(404, "ownerB", "PATCH", fmt.Sprintf("%s/boosters/%d", conB, id(b)), map[string]any{"status": "suspended"})
	if m := h.must(200, "ownerA", "PATCH", fmt.Sprintf("%s/boosters/%d", conA, id(b)), map[string]any{"status": "suspended"}); m["status"] != "suspended" {
		t.Fatalf("suspend: %v", m)
	}
	h.must(400, "ownerA", "PATCH", fmt.Sprintf("%s/boosters/%d", conA, id(b)), map[string]any{"status": "gone"})
	if m := h.must(200, "ownerA", "GET", conA+"/boosters", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("list: %v", m)
	}
	if m := h.must(200, "ownerB", "GET", conB+"/boosters", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("list B: %v", m)
	}
}

func TestPublicMarket(t *testing.T) {
	h := setup(t)
	w := h.world()
	conA := fmt.Sprintf("/console/tenants/%d", w.tenantA)

	// 买家不登录也能逛
	if m := h.must(200, "", "GET", "/market/games", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("games: %v", m)
	}
	m := h.must(200, "", "GET", "/market/shops/a-boost", nil)
	games := m["games"].([]any)
	if m["shop"].(map[string]any)["theme"].(map[string]any)["primary"] != "#ff6600" || len(games) != 1 ||
		games[0].(map[string]any)["display_name"] != "王者上分" {
		t.Fatalf("shop page: %v", m)
	}
	if ranks := games[0].(map[string]any)["game"].(map[string]any)["attrs"].(map[string]any)["ranks"].([]any); len(ranks) != 7 {
		t.Fatalf("ranks: %v", ranks)
	}
	if m := h.must(200, "", "GET", "/market/games/wzry/shops", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("shops for game: %v", m)
	}
	h.must(404, "", "GET", "/market/games/nope/shops", nil)

	// 店铺关闭代练：游戏页不再列出它
	h.must(200, "ownerA", "PUT", fmt.Sprintf("%s/shops/%d/games/%d", conA, w.shopA, w.game), map[string]any{"boost_enabled": false})
	if m := h.must(200, "", "GET", "/market/games/wzry/shops", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("boost disabled: %v", m)
	}
	h.must(200, "ownerA", "PUT", fmt.Sprintf("%s/shops/%d/games/%d", conA, w.shopA, w.game), map[string]any{"boost_enabled": true})

	// 租户被平台暂停：店铺对买家不可见
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", w.tenantA), map[string]any{"status": "suspended"})
	h.must(404, "", "GET", "/market/shops/a-boost", nil)
	if m := h.must(200, "", "GET", "/market/games/wzry/shops", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("suspended tenant listed: %v", m)
	}
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", w.tenantA), map[string]any{"status": "active"})

	// 店主关店：同样不可见
	h.must(200, "ownerA", "PUT", fmt.Sprintf("%s/shops/%d", conA, w.shopA), map[string]any{"name": "A 代练小店", "status": "closed"})
	h.must(404, "", "GET", "/market/shops/a-boost", nil)

	// 游戏下架：店铺不能再上架它，买家端也看不到
	h.must(200, "admin", "PUT", fmt.Sprintf("/admin/games/%d", w.game), map[string]any{"name": "王者荣耀", "active": false})
	h.must(400, "ownerA", "PUT", fmt.Sprintf("%s/shops/%d/games/%d", conA, w.shopA, w.game), map[string]any{})
	if m := h.must(200, "", "GET", "/market/games", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("inactive game listed: %v", m)
	}
	// 下架店铺游戏
	h.must(204, "ownerA", "DELETE", fmt.Sprintf("%s/shops/%d/games/%d", conA, w.shopA, w.game), nil)
	h.must(404, "ownerA", "DELETE", fmt.Sprintf("%s/shops/%d/games/%d", conA, w.shopA, w.game), nil)
}

func TestTenantOrders(t *testing.T) {
	h := setup(t)
	w := h.world()
	// 买家下了一笔归属租户 A 的自定价订单（下一步由代练下单接口创建）
	o, err := h.pay.Service().CreateCustomOrder(context.Background(), payment.CustomOrder{
		UserID: h.uid["buyer"], TenantID: w.tenantA, Title: "王者 钻石→星耀", AmountCents: 9900,
	})
	if err != nil {
		t.Fatal(err)
	}
	if m := h.must(200, "ownerA", "GET", fmt.Sprintf("/console/tenants/%d/orders", w.tenantA), nil); m["total"].(float64) != 1 {
		t.Fatalf("tenant A orders: %v", m)
	}
	if m := h.must(200, "ownerB", "GET", fmt.Sprintf("/console/tenants/%d/orders", w.tenantB), nil); m["total"].(float64) != 0 {
		t.Fatalf("tenant B orders: %v", m)
	}
	// 买家在自己的订单里看得到，并能用模拟渠道支付
	h.must(200, "buyer", "POST", "/pay/orders/"+o.OrderNo+"/pay", map[string]any{"channel": "mock"})
	if m := h.must(200, "buyer", "POST", "/pay/mock/"+o.OrderNo+"/confirm", nil); m["status"] != "paid" {
		t.Fatalf("pay: %v", m)
	}
}
