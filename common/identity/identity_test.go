package identity_test

// 集成测试：连接真实 MySQL，每个测试建一个临时库，结束后删除。
// 运行：TEST_DATABASE_DSN='root:root@tcp(127.0.0.1:3306)/' go test ./identity/
// 未设置 TEST_DATABASE_DSN 时跳过。

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"

	"common/identity"
	"common/ratelimit"
)

func init() { gin.SetMode(gin.ReleaseMode) }

const secret = "test-secret-test-secret-test-secret!!"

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
	name := fmt.Sprintf("identity_test_%d", time.Now().UnixNano())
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
	return db
}

type harness struct {
	db  *sql.DB
	t   *testing.T
	ts  *httptest.Server
	mod *identity.Module
}

func newHarness(t *testing.T, cfg identity.Config) *harness {
	cfg.DB = openDB(t)
	cfg.JWTSecret = secret
	if cfg.LoginLimiter == nil {
		cfg.DisableRateLimit = true
	}
	mod, err := identity.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	api := r.Group("/api")
	mod.RegisterRoutes(api)
	api.GET("/teacher-only", mod.Authenticate(), identity.RequireRole("teacher"), func(c *gin.Context) {
		p := identity.PrincipalFrom(c)
		c.JSON(200, gin.H{"tenant": p.TenantID})
	})
	ts := httptest.NewServer(r)
	t.Cleanup(ts.Close)
	return &harness{db: cfg.DB, t: t, ts: ts, mod: mod}
}

func (h *harness) call(token, method, path string, body any) (int, map[string]any) {
	h.t.Helper()
	b, _ := json.Marshal(body)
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

func (h *harness) login(tenant, user, pw string) (int, string, string) {
	code, m := h.call("", "POST", "/auth/login", map[string]string{"tenant_code": tenant, "username": user, "password": pw})
	if code != 200 {
		return code, "", ""
	}
	return code, m["access_token"].(string), m["refresh_token"].(string)
}

// must(t)(f()) 在出错时让测试失败，返回 f 的 ID 结果。
func must(t *testing.T) func(uint64, error) uint64 {
	return func(v uint64, err error) uint64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

var multi = identity.Config{
	Roles:        []identity.Role{"root", "teacher", "student"},
	MultiTenant:  true,
	PlatformRole: "root",
	TenantLabel:  "学校",
}

func TestMultiTenantLogin(t *testing.T) {
	h := newHarness(t, multi)
	ctx := context.Background()
	svc := h.mod.Service()
	a := must(t)(svc.CreateTenant(ctx, "a", "A 校"))
	b := must(t)(svc.CreateTenant(ctx, "b", "B 校"))
	must(t)(svc.CreateUser(ctx, identity.NewUser{Role: "root", Username: "root", Password: "rootpass1"}))
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "teacher", Username: "zhang", Password: "pass12345"}))
	// 不同租户可以有同名账号；同租户不行
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: b, Role: "student", Username: "zhang", Password: "pass12345"}))
	if _, err := svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "student", Username: "zhang", Password: "pass12345"}); !errors.Is(err, identity.ErrDuplicate) {
		t.Fatalf("duplicate in tenant: %v", err)
	}
	if _, err := svc.CreateUser(ctx, identity.NewUser{Role: "root", Username: "root", Password: "rootpass1"}); !errors.Is(err, identity.ErrDuplicate) {
		t.Fatalf("duplicate platform user: %v", err)
	}
	// 角色和租户规则
	for name, nu := range map[string]identity.NewUser{
		"unknown role":          {TenantID: a, Role: "hacker", Username: "x", Password: "pass12345"},
		"platform with tenant":  {TenantID: a, Role: "root", Username: "x", Password: "pass12345"},
		"tenant role no tenant": {Role: "teacher", Username: "x", Password: "pass12345"},
		"weak password":         {TenantID: a, Role: "teacher", Username: "x", Password: "short"},
	} {
		if _, err := svc.CreateUser(ctx, nu); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := svc.CreateUser(ctx, identity.NewUser{TenantID: 9999, Role: "teacher", Username: "x", Password: "pass12345"}); !errors.Is(err, identity.ErrTenantNotFound) {
		t.Errorf("missing tenant: %v", err)
	}

	if code, _, _ := h.login("", "root", "rootpass1"); code != 200 {
		t.Fatalf("platform login: %d", code)
	}
	code, tok, _ := h.login("a", "zhang", "pass12345")
	if code != 200 {
		t.Fatalf("tenant login: %d", code)
	}
	// 租户用户不带租户代码不能登录；租户代码错误也不行，且提示一致
	c1, m1 := h.call("", "POST", "/auth/login", map[string]string{"username": "zhang", "password": "pass12345"})
	c2, m2 := h.call("", "POST", "/auth/login", map[string]string{"tenant_code": "nope", "username": "zhang", "password": "pass12345"})
	c3, m3 := h.call("", "POST", "/auth/login", map[string]string{"tenant_code": "a", "username": "zhang", "password": "wrongpass"})
	if c1 != 401 || c2 != 401 || c3 != 401 || m1["error"] != m2["error"] || m2["error"] != m3["error"] {
		t.Fatalf("login errors: %d %v / %d %v / %d %v", c1, m1, c2, m2, c3, m3)
	}
	if m1["error"] != "学校代码、账号或密码错误" {
		t.Errorf("tenant label not used: %v", m1["error"])
	}

	// 中间件：角色和租户
	code, body := h.call(tok, "GET", "/teacher-only", nil)
	if code != 200 || uint64(body["tenant"].(float64)) != a {
		t.Fatalf("teacher-only: %d %v", code, body)
	}
	_, stuTok, _ := h.login("b", "zhang", "pass12345")
	if code, _ := h.call(stuTok, "GET", "/teacher-only", nil); code != 403 {
		t.Fatalf("student on teacher-only: %d", code)
	}
	if code, _ := h.call("", "GET", "/teacher-only", nil); code != 401 {
		t.Fatalf("anonymous: %d", code)
	}
	if code, _ := h.call("forged.token.value", "GET", "/me", nil); code != 401 {
		t.Fatalf("forged token: %d", code)
	}
	code, me := h.call(tok, "GET", "/me", nil)
	if code != 200 || me["username"] != "zhang" || me["password_hash"] != nil {
		t.Fatalf("me: %d %v", code, me)
	}
}

func TestRefreshRotationAndReuseDetection(t *testing.T) {
	h := newHarness(t, multi)
	ctx := context.Background()
	must(t)(h.mod.Service().CreateUser(ctx, identity.NewUser{Role: "root", Username: "root", Password: "rootpass1"}))
	_, _, r1 := h.login("", "root", "rootpass1")

	code, m := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": r1})
	if code != 200 {
		t.Fatalf("refresh: %d", code)
	}
	r2 := m["refresh_token"].(string)
	// 旧令牌再次使用：拒绝，并且作废该用户全部令牌（r2 也失效）
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": r1}); code != 401 {
		t.Fatalf("reuse r1: %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": r2}); code != 401 {
		t.Fatalf("r2 after reuse detection: %d", code)
	}
	// 退出后令牌失效
	_, _, r3 := h.login("", "root", "rootpass1")
	if code, _ := h.call("", "POST", "/auth/logout", map[string]string{"refresh_token": r3}); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": r3}); code != 401 {
		t.Fatalf("refresh after logout: %d", code)
	}
}

func TestChangePasswordAndDisable(t *testing.T) {
	h := newHarness(t, multi)
	ctx := context.Background()
	svc := h.mod.Service()
	a := must(t)(svc.CreateTenant(ctx, "a", "A"))
	uid := must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "teacher", Username: "li", Password: "oldpass11"}))
	_, tok, refresh := h.login("a", "li", "oldpass11")

	if code, _ := h.call(tok, "POST", "/auth/password", map[string]string{"old_password": "wrong", "new_password": "newpass11"}); code != 400 {
		t.Fatalf("wrong old password: %d", code)
	}
	if code, _ := h.call(tok, "POST", "/auth/password", map[string]string{"old_password": "oldpass11", "new_password": "short"}); code != 400 {
		t.Fatalf("weak new password: %d", code)
	}
	if code, _ := h.call(tok, "POST", "/auth/password", map[string]string{"old_password": "oldpass11", "new_password": "newpass11"}); code != 204 {
		t.Fatalf("change password: %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": refresh}); code != 401 {
		t.Fatalf("old session survives password change: %d", code)
	}
	if code, _, _ := h.login("a", "li", "oldpass11"); code != 401 {
		t.Fatalf("old password still works: %d", code)
	}
	_, _, refresh = h.login("a", "li", "newpass11")

	if err := svc.SetDisabled(ctx, uid, true); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := h.login("a", "li", "newpass11"); code != 401 {
		t.Fatalf("disabled login: %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": refresh}); code != 401 {
		t.Fatalf("disabled refresh: %d", code)
	}
	if err := svc.SetDisabled(ctx, 424242, true); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("disable missing user: %v", err)
	}

	// 事务内使用：回滚后用户不存在
	dbtx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	must(t)(h.mod.ServiceTx(dbtx).CreateUser(ctx, identity.NewUser{TenantID: a, Role: "student", Username: "rollback", Password: "pass12345"}))
	dbtx.Rollback()
	if _, err := svc.FindUser(ctx, a, "rollback"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("user survived rollback: %v", err)
	}
}

func TestSingleTenantMode(t *testing.T) {
	h := newHarness(t, identity.Config{Roles: []identity.Role{"admin", "teacher"}})
	ctx := context.Background()
	svc := h.mod.Service()
	must(t)(svc.CreateUser(ctx, identity.NewUser{Role: "teacher", Username: "wang", Password: "pass12345"}))
	if _, err := svc.CreateUser(ctx, identity.NewUser{TenantID: 1, Role: "teacher", Username: "x", Password: "pass12345"}); err == nil {
		t.Fatal("tenant accepted in single-tenant mode")
	}
	code, tok, _ := h.login("", "wang", "pass12345")
	if code != 200 {
		t.Fatalf("login: %d", code)
	}
	if code, _ := h.call(tok, "GET", "/teacher-only", nil); code != 200 {
		t.Fatalf("teacher-only: %d", code)
	}
	_, m := h.call("", "POST", "/auth/login", map[string]string{"username": "wang", "password": "bad"})
	if m["error"] != "账号或密码错误" {
		t.Errorf("single-tenant message: %v", m["error"])
	}
}

func TestLoginRateLimit(t *testing.T) {
	h := newHarness(t, identity.Config{Roles: []identity.Role{"teacher"}, LoginLimiter: ratelimit.New(time.Hour, 3)})
	codes := []int{}
	for i := 0; i < 4; i++ {
		c, _, _ := h.login("", "nobody", "whatever1")
		codes = append(codes, c)
	}
	if fmt.Sprint(codes) != "[401 401 401 429]" {
		t.Fatalf("codes = %v", codes)
	}
}

// 换 IP 也不能一直猜同一个账号的密码；别的账号不受影响
func TestLoginAccountRateLimit(t *testing.T) {
	h := newHarness(t, identity.Config{Roles: []identity.Role{"teacher"},
		LoginLimiter: ratelimit.New(time.Hour, 100), LoginAccountLimiter: ratelimit.New(time.Hour, 2)})
	codes := []int{}
	for _, name := range []string{"victim", "Victim ", "VICTIM", "other"} {
		c, _, _ := h.login("", name, "whatever1")
		codes = append(codes, c)
	}
	if fmt.Sprint(codes) != "[401 401 429 401]" {
		t.Fatalf("codes = %v", codes)
	}
}

// 拿到登录状态的人也不能一直猜原密码
func TestChangePasswordRateLimit(t *testing.T) {
	h := newHarness(t, identity.Config{Roles: []identity.Role{"teacher"}, LoginAccountLimiter: ratelimit.New(time.Hour, 3)})
	must(t)(h.mod.Service().CreateUser(context.Background(), identity.NewUser{Role: "teacher", Username: "zhao", Password: "pass12345"}))
	_, tok, _ := h.login("", "zhao", "pass12345")
	codes := []int{}
	for i := 0; i < 4; i++ {
		c, _ := h.call(tok, "POST", "/auth/password", map[string]string{"old_password": "guess" + fmt.Sprint(i), "new_password": "newpass11"})
		codes = append(codes, c)
	}
	if fmt.Sprint(codes) != "[400 400 400 429]" {
		t.Fatalf("codes = %v", codes)
	}
}

func TestConfigValidation(t *testing.T) {
	db := &sql.DB{}
	bad := []identity.Config{
		{DB: db, JWTSecret: "short", Roles: []identity.Role{"a"}},
		{DB: db, JWTSecret: secret},
		{DB: db, JWTSecret: secret, Roles: []identity.Role{"a"}, PlatformRole: "a"},                    // 平台角色需要多租户
		{DB: db, JWTSecret: secret, Roles: []identity.Role{"a"}, MultiTenant: true, PlatformRole: "b"}, // 不在角色列表
	}
	for i, c := range bad {
		if _, err := identity.New(c); err == nil {
			t.Errorf("config %d accepted", i)
		}
	}
}

func TestGlobalLoginByAccountPhoneEmail(t *testing.T) {
	cfg := multi
	cfg.GlobalLogin = true
	h := newHarness(t, cfg)
	ctx := context.Background()
	svc := h.mod.Service()
	a := must(t)(svc.CreateTenant(ctx, "a", "A"))
	b := must(t)(svc.CreateTenant(ctx, "b", "B"))
	alice := must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "student", Username: "s001", Password: "alicepass1",
		Phone: "+86 138-0013-8000", Email: "Alice@Example.com"}))
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: b, Role: "student", Username: "s001", Password: "bobpass12"}))
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: b, Role: "student", Username: "twin", Password: "samepass1"}))
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "student", Username: "twin", Password: "samepass1"}))

	// 规范化后保存
	u, _ := svc.GetUser(ctx, alice)
	if u.Phone != "13800138000" || u.Email != "alice@example.com" {
		t.Fatalf("contact = %q %q", u.Phone, u.Email)
	}
	// 手机号、邮箱（大小写不敏感）、账号都能登录，不填学校代码
	for _, acct := range []string{"13800138000", "alice@example.com", "ALICE@example.com", "s001"} {
		code, m := h.call("", "POST", "/auth/login", map[string]string{"username": acct, "password": "alicepass1"})
		if code != 200 || uint64(m["user"].(map[string]any)["id"].(float64)) != alice {
			t.Fatalf("login %s: %d %v", acct, code, m)
		}
	}
	// 同名账号用密码区分
	if code, m := h.call("", "POST", "/auth/login", map[string]string{"username": "s001", "password": "bobpass12"}); code != 200 ||
		uint64(m["user"].(map[string]any)["tenant_id"].(float64)) != b {
		t.Fatalf("login bob: %d %v", code, m)
	}
	// 同名且同密码：无法区分，提示改用手机号或邮箱
	if code, _ := h.call("", "POST", "/auth/login", map[string]string{"username": "twin", "password": "samepass1"}); code != 409 {
		t.Fatalf("ambiguous login = %d", code)
	}
	// 错误提示统一
	code, m := h.call("", "POST", "/auth/login", map[string]string{"username": "13800138000", "password": "wrongpass"})
	code2, m2 := h.call("", "POST", "/auth/login", map[string]string{"username": "nobody@example.com", "password": "wrongpass"})
	if code != 401 || code2 != 401 || m["error"] != "账号或密码错误" || m2["error"] != m["error"] {
		t.Fatalf("errors: %v / %v", m, m2)
	}
	// 带学校代码仍按原方式登录
	if code, _, _ := h.login("b", "s001", "bobpass12"); code != 200 {
		t.Fatalf("tenant login = %d", code)
	}

	// 手机号、邮箱全平台唯一
	if _, err := svc.CreateUser(ctx, identity.NewUser{TenantID: b, Role: "student", Username: "x", Password: "xxxxxxxx", Phone: "13800138000"}); !errors.Is(err, identity.ErrDuplicate) {
		t.Fatalf("duplicate phone: %v", err)
	}
	if err := svc.SetContact(ctx, alice, "12345", ""); !errors.Is(err, identity.ErrInvalidPhone) {
		t.Fatalf("bad phone: %v", err)
	}
	if err := svc.SetContact(ctx, alice, "", "not-an-email"); !errors.Is(err, identity.ErrInvalidEmail) {
		t.Fatalf("bad email: %v", err)
	}
	// 清除手机号后不能再用手机号登录
	if err := svc.SetContact(ctx, alice, "", "alice@example.com"); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.call("", "POST", "/auth/login", map[string]string{"username": "13800138000", "password": "alicepass1"}); code != 401 {
		t.Fatalf("login with cleared phone = %d", code)
	}
}

func TestBindContactAndLogoutAll(t *testing.T) {
	cfg := multi
	cfg.GlobalLogin = true
	h := newHarness(t, cfg)
	svc := h.mod.Service()
	ctx := context.Background()
	a := must(t)(svc.CreateTenant(ctx, "a", "甲校"))
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "student", Username: "s1", Password: "pass12345"}))
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "student", Username: "s2", Password: "pass12345", Email: "taken@example.com"}))
	_, tok, refresh := h.login("", "s1", "pass12345")

	bind := func(kind, value, pw string) (int, map[string]any) {
		return h.call(tok, "POST", "/auth/contact", map[string]string{"kind": kind, "value": value, "password": pw})
	}
	if code, _ := bind("phone", "13900139000", "wrongpass"); code != 400 {
		t.Fatalf("wrong password = %d", code)
	}
	if code, m := bind("phone", "+86 139-0013-9000", "pass12345"); code != 200 || m["phone"] != "13900139000" {
		t.Fatalf("bind phone: %d %v", code, m)
	}
	if code, _ := bind("email", "taken@example.com", "pass12345"); code != 409 {
		t.Fatalf("duplicate email = %d", code)
	}
	if code, _ := bind("email", "bad", "pass12345"); code != 400 {
		t.Fatalf("bad email = %d", code)
	}
	if code, m := bind("email", "Me@Example.com", "pass12345"); code != 200 || m["email"] != "me@example.com" || m["phone"] != "13900139000" {
		t.Fatalf("bind email: %d %v", code, m)
	}
	// 绑定后能用手机号登录；/me 带学校名称
	if code, _, _ := h.login("", "13900139000", "pass12345"); code != 200 {
		t.Fatalf("login by bound phone = %d", code)
	}
	if code, m := h.call(tok, "GET", "/me", nil); code != 200 || m["tenant_name"] != "甲校" || m["email"] != "me@example.com" {
		t.Fatalf("me: %d %v", code, m)
	}
	// 解绑手机号
	if code, m := bind("phone", "", "pass12345"); code != 200 || m["phone"] != "" {
		t.Fatalf("unbind: %d %v", code, m)
	}
	// 所有设备退出：之前的刷新令牌失效
	if code, _ := h.call(tok, "POST", "/auth/logout-all", nil); code != 204 {
		t.Fatalf("logout-all = %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": refresh}); code != 401 {
		t.Fatalf("refresh after logout-all = %d", code)
	}
}
