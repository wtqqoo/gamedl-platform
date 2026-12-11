package wechatmp_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"

	"common/identity"
	"common/payment"
	"common/wechatmp"
)

func init() { gin.SetMode(gin.ReleaseMode) }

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
	name := fmt.Sprintf("wechatmp_test_%d", time.Now().UnixNano())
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
	for _, mig := range []func(*sql.DB) error{identity.Migrate, payment.Migrate, wechatmp.Migrate} {
		if err := mig(db); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// jsapiChannel 是假的微信渠道，记下 JSAPI 下单拿到的 OpenID。
type jsapiChannel struct {
	mu     sync.Mutex
	openid string
}

func (f *jsapiChannel) Name() string { return payment.ChannelWechat }
func (f *jsapiChannel) Prepay(ctx context.Context, o payment.Order) (payment.PrepayResult, error) {
	return f.PrepayWith(ctx, o, payment.PrepayOptions{})
}
func (f *jsapiChannel) PrepayWith(_ context.Context, o payment.Order, opt payment.PrepayOptions) (payment.PrepayResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openid = opt.OpenID
	return payment.PrepayResult{Channel: "wechat", Params: map[string]any{"scene": opt.Scene, "order_info": map[string]string{"package": "prepay_id=wx1"}}}, nil
}
func (f *jsapiChannel) ParseNotify(*http.Request) (payment.Notify, error) {
	return payment.Notify{}, errors.New("no")
}
func (f *jsapiChannel) AckNotify(http.ResponseWriter, error) {}
func (f *jsapiChannel) Query(context.Context, payment.Order) (payment.QueryResult, error) {
	return payment.QueryResult{}, nil
}
func (f *jsapiChannel) Refund(context.Context, payment.Order, payment.Refund) (payment.RefundResult, error) {
	return payment.RefundResult{}, nil
}

func TestJSAPIOAuthFlow(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	const secret = "test-secret-test-secret-test-secret!!"
	id, err := identity.New(identity.Config{DB: db, JWTSecret: secret, Roles: []identity.Role{"user"}, DisableRateLimit: true})
	if err != nil {
		t.Fatal(err)
	}

	// 假的微信换 token 接口
	var gotCode string
	wx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("appid") != "wxmp123" || q.Get("secret") != "mp-secret" || q.Get("grant_type") != "authorization_code" {
			t.Errorf("token query: %v", q)
		}
		gotCode = q.Get("code")
		if gotCode == "bad" {
			fmt.Fprint(w, `{"errcode":40029,"errmsg":"invalid code"}`)
			return
		}
		fmt.Fprint(w, `{"access_token":"x","expires_in":7200,"openid":"oUser123","scope":"snsapi_base"}`)
	}))
	t.Cleanup(wx.Close)

	mp, err := wechatmp.New(wechatmp.Config{DB: db, Identity: id, AppID: "wxmp123", AppSecret: "mp-secret",
		PublicBase: "https://m.example.com/", StateSecret: secret, TokenURL: wx.URL, AuthorizeURL: "https://open.weixin.qq.com/connect/oauth2/authorize"})
	if err != nil {
		t.Fatal(err)
	}
	ch := &jsapiChannel{}
	pay, err := payment.New(payment.Config{DB: db, Identity: id, Providers: []payment.Provider{ch}, OpenID: mp.OpenID})
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	api := r.Group("/api/v1")
	id.RegisterRoutes(api)
	pay.RegisterRoutes(api)
	mp.RegisterRoutes(api)
	ts := httptest.NewServer(r)
	t.Cleanup(ts.Close)
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	uid, err := id.Service().CreateUser(ctx, identity.NewUser{Role: "user", Username: "alice", Password: "password123"})
	if err != nil {
		t.Fatal(err)
	}
	call := func(tok, method, path string, body any) (int, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, ts.URL+"/api/v1"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var m map[string]any
		json.NewDecoder(res.Body).Decode(&m)
		return res.StatusCode, m
	}
	_, m := call("", "POST", "/auth/login", map[string]string{"username": "alice", "password": "password123"})
	tok := m["access_token"].(string)
	o, err := pay.Service().CreateCustomOrder(ctx, payment.CustomOrder{UserID: uid, Title: "代练", AmountCents: 6500})
	if err != nil {
		t.Fatal(err)
	}

	// 1. 没有 OpenID：409，前端去授权
	code, m := call(tok, "POST", "/pay/orders/"+o.OrderNo+"/pay", map[string]string{"channel": "wechat", "scene": "jsapi"})
	if code != 409 || m["code"] != "wechat_oauth_required" {
		t.Fatalf("pay without openid: %d %v", code, m)
	}
	// 2. 拿授权地址：外站回跳地址不行
	if code, _ := call(tok, "POST", "/wechat/oauth/url", map[string]string{"return_path": "//evil.example"}); code != 400 {
		t.Fatalf("bad return path = %d", code)
	}
	if code, _ := call("", "POST", "/wechat/oauth/url", map[string]string{"return_path": "/x"}); code != 401 {
		t.Fatalf("anonymous = %d", code)
	}
	back := "/pages/orders/detail?id=7&from=wxauth"
	code, m = call(tok, "POST", "/wechat/oauth/url", map[string]string{"return_path": back})
	if code != 200 {
		t.Fatalf("oauth url: %d %v", code, m)
	}
	auth := m["url"].(string)
	if !strings.HasSuffix(auth, "#wechat_redirect") || !strings.Contains(auth, "scope=snsapi_base") || !strings.Contains(auth, "appid=wxmp123") {
		t.Fatalf("auth url: %s", auth)
	}
	u, _ := url.Parse(strings.TrimSuffix(auth, "#wechat_redirect"))
	redirect, _ := url.Parse(u.Query().Get("redirect_uri"))
	state := u.Query().Get("state")
	if redirect.Host != "m.example.com" || redirect.Path != "/api/v1/wechat/oauth/callback" || redirect.Query().Get("r") != back || len(state) > 128 {
		t.Fatalf("redirect_uri %s state %q", redirect, state)
	}

	callback := func(q url.Values) string {
		t.Helper()
		res, err := noRedirect.Get(ts.URL + "/api/v1/wechat/oauth/callback?" + q.Encode())
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 302 {
			t.Fatalf("callback status %d", res.StatusCode)
		}
		return res.Header.Get("Location")
	}
	// 3. 回跳路径被改、用户拒绝授权、code 无效：都跳回去并带 fail
	if loc := callback(url.Values{"r": {"/pages/other"}, "state": {state}, "code": {"c1"}}); loc != "https://m.example.com/pages/other?wx_oauth=fail" {
		t.Fatalf("tampered r: %s", loc)
	}
	if loc := callback(url.Values{"r": {back}, "state": {state}}); loc != "https://m.example.com"+back+"&wx_oauth=fail" {
		t.Fatalf("denied: %s", loc)
	}
	if loc := callback(url.Values{"r": {back}, "state": {state}, "code": {"bad"}}); !strings.HasSuffix(loc, "wx_oauth=fail") {
		t.Fatalf("bad code: %s", loc)
	}
	if loc := callback(url.Values{"r": {"https://evil.example"}, "state": {state}, "code": {"c1"}}); loc != "https://m.example.com/?wx_oauth=fail" {
		t.Fatalf("external r: %s", loc)
	}
	// 4. 正常授权：存下 OpenID，跳回订单详情
	if loc := callback(url.Values{"r": {back}, "state": {state}, "code": {"c1"}}); loc != "https://m.example.com"+back+"&wx_oauth=ok" {
		t.Fatalf("ok: %s", loc)
	}
	if openid, err := mp.OpenID(ctx, uid, "wechat"); err != nil || openid != "oUser123" {
		t.Fatalf("openid = %q %v", openid, err)
	}
	if openid, _ := mp.OpenID(ctx, uid, "alipay"); openid != "" {
		t.Fatalf("alipay openid = %q", openid)
	}
	// 5. 再次支付：OpenID 传给渠道
	code, m = call(tok, "POST", "/pay/orders/"+o.OrderNo+"/pay", map[string]string{"channel": "wechat", "scene": "jsapi"})
	if code != 200 || ch.openid != "oUser123" {
		t.Fatalf("pay with openid: %d %v openid=%q", code, m, ch.openid)
	}
	// 注销账号时删掉
	if err := id.DeleteAccount(ctx, uid); err != nil {
		t.Fatal(err)
	}
	tx, _ := db.Begin()
	if err := mp.OnAccountDeleted(ctx, tx, identity.User{ID: uid}); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	if openid, _ := mp.OpenID(ctx, uid, "wechat"); openid != "" {
		t.Fatalf("openid after delete = %q", openid)
	}
}

func TestStateExpires(t *testing.T) {
	db := openDB(t)
	id, _ := identity.New(identity.Config{DB: db, JWTSecret: "test-secret-test-secret-test-secret!!", Roles: []identity.Role{"user"}})
	now := time.Now()
	mp, err := wechatmp.New(wechatmp.Config{DB: db, Identity: id, AppID: "wx", AppSecret: "s", PublicBase: "https://m.example.com",
		StateSecret: "test-secret-test-secret-test-secret!!", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	mp.RegisterRoutes(r)
	ts := httptest.NewServer(r)
	t.Cleanup(ts.Close)
	u, _ := url.Parse(strings.TrimSuffix(mp.AuthURL(1, "/a"), "#wechat_redirect"))
	now = now.Add(11 * time.Minute)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(ts.URL + "/wechat/oauth/callback?" + url.Values{"r": {"/a"}, "state": {u.Query().Get("state")}, "code": {"x"}}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if loc := res.Header.Get("Location"); loc != "https://m.example.com/a?wx_oauth=fail" {
		t.Fatalf("expired state: %s", loc)
	}
}

func TestConfigValidation(t *testing.T) {
	if _, err := wechatmp.New(wechatmp.Config{}); err == nil {
		t.Fatal("empty config accepted")
	}
}
