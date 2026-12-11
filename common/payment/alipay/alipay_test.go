package alipay

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"common/payment"
)

func genKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// 支付宝开放平台导出的是不带头尾的 base64 单行密钥，这里也用这种格式，顺便测试密钥读取。
func bareKey(k *rsa.PrivateKey) string {
	b, _ := x509.MarshalPKCS8PrivateKey(k)
	return base64.StdEncoding.EncodeToString(b)
}

func pubPEM(k *rsa.PublicKey) string {
	b, _ := x509.MarshalPKIXPublicKey(k)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: b}))
}

func rsaSign(k *rsa.PrivateKey, msg string) string {
	h := sha256.Sum256([]byte(msg))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, h[:])
	return base64.StdEncoding.EncodeToString(sig)
}

func rsaVerify(k *rsa.PublicKey, msg, sig string) bool {
	raw, _ := base64.StdEncoding.DecodeString(sig)
	h := sha256.Sum256([]byte(msg))
	return rsa.VerifyPKCS1v15(k, crypto.SHA256, h[:], raw) == nil
}

type fakeGateway struct {
	t      *testing.T
	app    *rsa.PublicKey
	alipay *rsa.PrivateKey
	routes map[string]func(biz map[string]any) string // 返回 xxx_response 节点的 JSON
	badSig bool
	// 证书模式
	certParams url.Values // 请求里必须带的参数
	certSN     string     // 应答里的 alipay_cert_sn
}

func (f *fakeGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	v, _ := url.ParseQuery(string(body))
	if !rsaVerify(f.app, signContent(v, false), v.Get("sign")) {
		f.t.Errorf("request signature mismatch")
	}
	if v.Get("app_id") != "2021000000000001" || v.Get("sign_type") != "RSA2" || v.Get("charset") != "utf-8" {
		f.t.Errorf("bad common params %v", v)
	}
	for k := range f.certParams {
		if v.Get(k) != f.certParams.Get(k) {
			f.t.Errorf("%s = %q, want %q", k, v.Get(k), f.certParams.Get(k))
		}
	}
	method := v.Get("method")
	var biz map[string]any
	json.Unmarshal([]byte(v.Get("biz_content")), &biz)
	route := f.routes[method]
	if route == nil {
		f.t.Fatalf("unexpected method %s", method)
	}
	node := route(biz)
	sig := rsaSign(f.alipay, node)
	if f.badSig {
		sig = rsaSign(f.alipay, node+" ")
	}
	extra := ""
	if f.certSN != "" {
		extra = `,"alipay_cert_sn":"` + f.certSN + `"`
	}
	fmt.Fprintf(w, `{"%s_response":%s,"sign":"%s"%s}`, strings.ReplaceAll(method, ".", "_"), node, sig, extra)
}

func setup(t *testing.T) (*Provider, *fakeGateway, *rsa.PublicKey, *rsa.PrivateKey) {
	t.Helper()
	app, ali := genKey(t), genKey(t)
	f := &fakeGateway{t: t, app: &app.PublicKey, alipay: ali, routes: map[string]func(map[string]any) string{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	p, err := New(Config{
		AppID: "2021000000000001", PrivateKeyPEM: bareKey(app), AlipayPublicKeyPEM: pubPEM(&ali.PublicKey),
		NotifyURL: "https://api.example.com/api/v1/pay/notify/alipay", ReturnBase: "https://m.example.com",
		Gateway: srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p, f, &app.PublicKey, ali
}

func order() payment.Order {
	return payment.Order{OrderNo: "20261211120000123456", Title: "王者荣耀代练", AmountCents: 6505, ExpiresAt: time.Now().Add(30 * time.Minute)}
}

func TestAmounts(t *testing.T) {
	if yuan(6505) != "65.05" || yuan(1) != "0.01" || yuan(100000) != "1000.00" {
		t.Fatal("yuan")
	}
	for in, want := range map[string]int64{"65.05": 6505, "0.01": 1, "12": 1200, "12.3": 1230} {
		if got, err := cents(in); err != nil || got != want {
			t.Fatalf("cents(%q) = %d %v", in, got, err)
		}
	}
	for _, bad := range []string{"1.234", "-1.00", "abc", ""} {
		if _, err := cents(bad); err == nil {
			t.Fatalf("cents(%q) accepted", bad)
		}
	}
}

func TestPrepayScenes(t *testing.T) {
	p, _, appPub, _ := setup(t)
	ctx := t.Context()

	res, err := p.PrepayWith(ctx, order(), payment.PrepayOptions{Scene: payment.SceneApp})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := url.ParseQuery(res.Params["order_info"].(string))
	var biz map[string]any
	json.Unmarshal([]byte(v.Get("biz_content")), &biz)
	if v.Get("method") != "alipay.trade.app.pay" || biz["total_amount"] != "65.05" || biz["product_code"] != "QUICK_MSECURITY_PAY" || biz["time_expire"] == nil {
		t.Fatalf("bad app order %v %v", v, biz)
	}
	if !rsaVerify(appPub, signContent(v, false), v.Get("sign")) || v.Get("notify_url") == "" {
		t.Fatal("app order sign invalid")
	}

	res, err = p.PrepayWith(ctx, order(), payment.PrepayOptions{Scene: payment.SceneH5, ReturnPath: "/pages/orders/detail?id=8&from=pay"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(res.Params["pay_url"].(string))
	q := u.Query()
	if q.Get("method") != "alipay.trade.wap.pay" || q.Get("return_url") != "https://m.example.com/pages/orders/detail?id=8&from=pay" || !rsaVerify(appPub, signContent(q, false), q.Get("sign")) {
		t.Fatalf("bad wap url %v", q)
	}

	res, err = p.Prepay(ctx, order())
	if err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(res.Params["pay_url"].(string))
	if u.Query().Get("method") != "alipay.trade.page.pay" || res.Params["scene"] != payment.ScenePC {
		t.Fatalf("bad page pay %v", res)
	}

	if _, err := p.PrepayWith(ctx, order(), payment.PrepayOptions{Scene: payment.SceneJSAPI}); !errors.Is(err, payment.ErrSceneUnsupported) {
		t.Fatalf("jsapi: %v", err)
	}
}

func TestQuery(t *testing.T) {
	p, f, _, _ := setup(t)
	node := `{"code":"10000","msg":"Success","trade_no":"2026121122001","out_trade_no":"20261211120000123456","trade_status":"TRADE_SUCCESS","total_amount":"65.05","send_pay_date":"2026-12-11 12:01:02"}`
	f.routes["alipay.trade.query"] = func(biz map[string]any) string {
		if biz["out_trade_no"] != order().OrderNo {
			t.Errorf("bad biz %v", biz)
		}
		return node
	}
	r, err := p.Query(t.Context(), order())
	if err != nil || !r.Paid || r.TradeNo != "2026121122001" || r.AmountCents != 6505 || r.PaidAt.IsZero() {
		t.Fatalf("query: %+v %v", r, err)
	}
	node = `{"code":"40004","msg":"Business Failed","sub_code":"ACQ.TRADE_NOT_EXIST","sub_msg":"交易不存在"}`
	if r, err := p.Query(t.Context(), order()); err != nil || r.Paid {
		t.Fatalf("query not exist: %+v %v", r, err)
	}
	node = `{"code":"10000","msg":"Success","trade_no":"1","trade_status":"WAIT_BUYER_PAY","total_amount":"65.05"}`
	if r, err := p.Query(t.Context(), order()); err != nil || r.Paid {
		t.Fatalf("query waiting: %+v %v", r, err)
	}
	node = `{"code":"10000","msg":"Success","trade_no":"1","trade_status":"TRADE_SUCCESS","total_amount":"65.05"}`
	f.badSig = true
	if _, err := p.Query(t.Context(), order()); err == nil {
		t.Fatal("forged response accepted")
	}
}

func TestRefund(t *testing.T) {
	p, f, _, _ := setup(t)
	rf := payment.Refund{RefundNo: "R20261211120500654321", AmountCents: 3000, Reason: "平台裁定部分退款"}
	node := `{"code":"10000","msg":"Success","trade_no":"2026121122001","fund_change":"Y","refund_fee":"30.00"}`
	f.routes["alipay.trade.refund"] = func(biz map[string]any) string {
		if biz["refund_amount"] != "30.00" || biz["out_request_no"] != rf.RefundNo {
			t.Errorf("bad refund biz %v", biz)
		}
		return node
	}
	ctx := t.Context()
	if r, err := p.Refund(ctx, order(), rf); err != nil || !r.Done {
		t.Fatalf("refund: %+v %v", r, err)
	}
	node = `{"code":"10000","msg":"Success","trade_no":"2026121122001","fund_change":"N"}`
	if r, err := p.Refund(ctx, order(), rf); err != nil || r.Done {
		t.Fatalf("refund fund_change N: %+v %v", r, err)
	}
	node = `{"code":"20000","msg":"Service Currently Unavailable","sub_code":"isp.unknow-error"}`
	if r, err := p.Refund(ctx, order(), rf); err != nil || r.Done {
		t.Fatalf("refund system error must stay processing: %+v %v", r, err)
	}
	node = `{"code":"40004","msg":"Business Failed","sub_code":"ACQ.SELLER_BALANCE_NOT_ENOUGH","sub_msg":"卖家余额不足"}`
	if _, err := p.Refund(ctx, order(), rf); err == nil {
		t.Fatal("rejection must be an error")
	}

	qnode := `{"code":"10000","msg":"Success","trade_no":"2026121122001","out_request_no":"R20261211120500654321","refund_status":"REFUND_SUCCESS"}`
	f.routes["alipay.trade.fastpay.refund.query"] = func(map[string]any) string { return qnode }
	if r, err := p.QueryRefund(ctx, order(), rf); err != nil || !r.Done {
		t.Fatalf("query refund: %+v %v", r, err)
	}
	qnode = `{"code":"10000","msg":"Success","trade_no":"2026121122001","out_request_no":"R20261211120500654321"}`
	if r, err := p.QueryRefund(ctx, order(), rf); err != nil || !r.Failed {
		t.Fatalf("query refund missing: %+v %v", r, err)
	}
}

func TestParseNotify(t *testing.T) {
	p, _, _, ali := setup(t)
	build := func(status, appID string) url.Values {
		v := url.Values{}
		v.Set("notify_time", "2026-12-11 12:01:03")
		v.Set("notify_type", "trade_status_sync")
		v.Set("notify_id", "ac05099524730693a8b330c5ecf72da9786")
		v.Set("app_id", appID)
		v.Set("charset", "utf-8")
		v.Set("version", "1.0")
		v.Set("sign_type", "RSA2")
		v.Set("trade_no", "2026121122001")
		v.Set("out_trade_no", order().OrderNo)
		v.Set("trade_status", status)
		v.Set("total_amount", "65.05")
		v.Set("gmt_payment", "2026-12-11 12:01:02")
		v.Set("subject", "王者荣耀代练")
		v.Set("sign", rsaSign(ali, signContent(v, true)))
		return v
	}
	req := func(v url.Values) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/pay/notify/alipay", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		return r
	}
	n, err := p.ParseNotify(req(build("TRADE_SUCCESS", "2021000000000001")))
	if err != nil || n.OrderNo != order().OrderNo || n.TradeNo != "2026121122001" || n.AmountCents != 6505 || n.PaidAt.IsZero() {
		t.Fatalf("notify: %+v %v", n, err)
	}
	v := build("TRADE_SUCCESS", "2021000000000001")
	v.Set("total_amount", "0.01")
	if _, err := p.ParseNotify(req(v)); err == nil {
		t.Fatal("tampered notify accepted")
	}
	if _, err := p.ParseNotify(req(build("TRADE_SUCCESS", "2021000000009999"))); err == nil {
		t.Fatal("foreign app_id accepted")
	}
	if _, err := p.ParseNotify(req(build("TRADE_CLOSED", "2021000000000001"))); !errors.Is(err, payment.ErrNotifyIgnored) {
		t.Fatalf("closed: %v", err)
	}
	w := httptest.NewRecorder()
	p.AckNotify(w, nil)
	if w.Body.String() != "success" {
		t.Fatal("ack")
	}
}
