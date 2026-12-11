package wechatpay

import (
	"bytes"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"common/payment"
)

const (
	testMch    = "1900000001"
	testSerial = "MERCHANTSERIAL01"
	testPubID  = "PUB_KEY_ID_0119000000012025010100000000000000"
	testV3Key  = "0123456789abcdef0123456789abcdef"
)

func genKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func privPEM(k *rsa.PrivateKey) string {
	b, _ := x509.MarshalPKCS8PrivateKey(k)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b}))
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

// fakeWechat 模拟微信支付：校验商户请求签名，用“平台”私钥签应答。
type fakeWechat struct {
	t        *testing.T
	merchant *rsa.PublicKey
	platform *rsa.PrivateKey
	routes   map[string]func(body map[string]any) (int, any)
	lastBody map[string]any
	badSig   bool
}

var authRe = regexp.MustCompile(`^WECHATPAY2-SHA256-RSA2048 mchid="([^"]+)",nonce_str="([^"]+)",signature="([^"]+)",timestamp="([^"]+)",serial_no="([^"]+)"$`)

func (f *fakeWechat) signHeaders(h http.Header, body []byte) {
	ts, nc := strconv.FormatInt(time.Now().Unix(), 10), "servernonce"
	sig := rsaSign(f.platform, ts+"\n"+nc+"\n"+string(body)+"\n")
	if f.badSig {
		sig = rsaSign(f.platform, "something else")
	}
	h.Set("Wechatpay-Timestamp", ts)
	h.Set("Wechatpay-Nonce", nc)
	h.Set("Wechatpay-Signature", sig)
	h.Set("Wechatpay-Serial", testPubID)
}

func (f *fakeWechat) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	m := authRe.FindStringSubmatch(r.Header.Get("Authorization"))
	if m == nil || m[1] != testMch || m[5] != testSerial {
		f.t.Errorf("bad authorization header %q", r.Header.Get("Authorization"))
		w.WriteHeader(401)
		return
	}
	msg := r.Method + "\n" + r.URL.RequestURI() + "\n" + m[4] + "\n" + m[2] + "\n" + string(body) + "\n"
	if !rsaVerify(f.merchant, msg, m[3]) {
		f.t.Errorf("request signature mismatch for %s", r.URL.RequestURI())
		w.WriteHeader(401)
		return
	}
	f.lastBody = nil
	if len(body) > 0 {
		json.Unmarshal(body, &f.lastBody)
	}
	route := f.routes[r.Method+" "+r.URL.Path]
	if route == nil {
		w.WriteHeader(404)
		w.Write([]byte(`{"code":"NOT_FOUND","message":"no route"}`))
		return
	}
	status, out := route(f.lastBody)
	raw, _ := json.Marshal(out)
	f.signHeaders(w.Header(), raw)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(raw)
}

func setup(t *testing.T) (*Provider, *fakeWechat, *rsa.PrivateKey) {
	t.Helper()
	merchant, platform := genKey(t), genKey(t)
	f := &fakeWechat{t: t, merchant: &merchant.PublicKey, platform: platform, routes: map[string]func(map[string]any) (int, any){}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	p, err := New(Config{
		MchID: testMch, AppID: "wxweb0001", AppAppID: "wxapp0001", CertSerial: testSerial,
		PrivateKeyPEM: privPEM(merchant), APIv3Key: testV3Key,
		PublicKeyID: testPubID, PublicKeyPEM: pubPEM(&platform.PublicKey),
		NotifyURL: "https://api.example.com/api/v1/pay/notify/wechat", ReturnBase: "https://m.example.com/",
		BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p, f, merchant
}

func order() payment.Order {
	return payment.Order{OrderNo: "20261211120000123456", Title: "王者荣耀代练", AmountCents: 6500, ExpiresAt: time.Now().Add(30 * time.Minute)}
}

func TestPrepayScenes(t *testing.T) {
	p, f, merchant := setup(t)
	f.routes["POST /v3/pay/transactions/app"] = func(b map[string]any) (int, any) {
		if b["appid"] != "wxapp0001" || b["out_trade_no"] != order().OrderNo || b["amount"].(map[string]any)["total"] != float64(6500) {
			t.Errorf("bad app request %v", b)
		}
		if _, err := time.Parse(time.RFC3339, b["time_expire"].(string)); err != nil {
			t.Errorf("bad time_expire %v", b["time_expire"])
		}
		return 200, map[string]string{"prepay_id": "wx_prepay_1"}
	}
	f.routes["POST /v3/pay/transactions/h5"] = func(b map[string]any) (int, any) {
		si := b["scene_info"].(map[string]any)
		if b["appid"] != "wxweb0001" || si["payer_client_ip"] != "1.2.3.4" {
			t.Errorf("bad h5 request %v", b)
		}
		return 200, map[string]string{"h5_url": "https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx1&package=1"}
	}
	f.routes["POST /v3/pay/transactions/native"] = func(map[string]any) (int, any) {
		return 200, map[string]string{"code_url": "weixin://wxpay/bizpayurl?pr=abc"}
	}
	f.routes["POST /v3/pay/transactions/jsapi"] = func(b map[string]any) (int, any) {
		if b["payer"].(map[string]any)["openid"] != "oUser1" {
			t.Errorf("bad jsapi request %v", b)
		}
		return 200, map[string]string{"prepay_id": "wx_prepay_2"}
	}
	ctx := t.Context()

	res, err := p.PrepayWith(ctx, order(), payment.PrepayOptions{Scene: payment.SceneApp})
	if err != nil {
		t.Fatal(err)
	}
	oi := res.Params["order_info"].(map[string]string)
	if oi["prepayid"] != "wx_prepay_1" || oi["partnerid"] != testMch || oi["package"] != "Sign=WXPay" {
		t.Fatalf("bad app params %v", oi)
	}
	if !rsaVerify(&merchant.PublicKey, oi["appid"]+"\n"+oi["timestamp"]+"\n"+oi["noncestr"]+"\n"+oi["prepayid"]+"\n", oi["sign"]) {
		t.Fatal("app sign invalid")
	}

	res, err = p.PrepayWith(ctx, order(), payment.PrepayOptions{Scene: payment.SceneH5, ClientIP: "1.2.3.4", ReturnPath: "/pages/orders/detail?id=8&from=pay"})
	if err != nil {
		t.Fatal(err)
	}
	if u := res.Params["pay_url"].(string); !strings.HasSuffix(u, "&redirect_url=https%3A%2F%2Fm.example.com%2Fpages%2Forders%2Fdetail%3Fid%3D8%26from%3Dpay") {
		t.Fatalf("bad h5 url %s", u)
	}
	if _, err := p.PrepayWith(ctx, order(), payment.PrepayOptions{Scene: payment.SceneH5}); !errors.Is(err, payment.ErrSceneUnsupported) {
		t.Fatalf("h5 without ip: %v", err)
	}

	res, err = p.Prepay(ctx, order())
	if err != nil || res.Params["code_url"] != "weixin://wxpay/bizpayurl?pr=abc" || res.Params["scene"] != payment.ScenePC {
		t.Fatalf("native: %v %v", res, err)
	}

	res, err = p.PrepayWith(ctx, order(), payment.PrepayOptions{Scene: payment.SceneJSAPI, OpenID: "oUser1"})
	if err != nil {
		t.Fatal(err)
	}
	js := res.Params["order_info"].(map[string]string)
	if js["package"] != "prepay_id=wx_prepay_2" || !rsaVerify(&merchant.PublicKey, js["appId"]+"\n"+js["timeStamp"]+"\n"+js["nonceStr"]+"\n"+js["package"]+"\n", js["paySign"]) {
		t.Fatalf("bad jsapi params %v", js)
	}
}

func TestResponseSignatureChecked(t *testing.T) {
	p, f, _ := setup(t)
	f.routes["POST /v3/pay/transactions/native"] = func(map[string]any) (int, any) {
		return 200, map[string]string{"code_url": "weixin://x"}
	}
	f.badSig = true
	if _, err := p.Prepay(t.Context(), order()); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("forged response accepted: %v", err)
	}
}

func TestQuery(t *testing.T) {
	p, f, _ := setup(t)
	state := "SUCCESS"
	f.routes["GET /v3/pay/transactions/out-trade-no/"+order().OrderNo] = func(map[string]any) (int, any) {
		if state == "" {
			return 404, map[string]string{"code": "ORDER_NOT_EXIST", "message": "订单不存在"}
		}
		return 200, map[string]any{"mchid": testMch, "out_trade_no": order().OrderNo, "transaction_id": "4200001", "trade_state": state,
			"success_time": "2026-12-11T12:01:02+08:00", "amount": map[string]any{"total": 6500, "payer_total": 6500}}
	}
	q, err := p.Query(t.Context(), order())
	if err != nil || !q.Paid || q.TradeNo != "4200001" || q.AmountCents != 6500 || q.PaidAt.IsZero() {
		t.Fatalf("query success: %+v %v", q, err)
	}
	state = "NOTPAY"
	if q, err := p.Query(t.Context(), order()); err != nil || q.Paid {
		t.Fatalf("query notpay: %+v %v", q, err)
	}
	state = ""
	if q, err := p.Query(t.Context(), order()); err != nil || q.Paid {
		t.Fatalf("query not exist: %+v %v", q, err)
	}
}

func TestRefund(t *testing.T) {
	p, f, _ := setup(t)
	rf := payment.Refund{RefundNo: "R20261211120500654321", AmountCents: 3000, Reason: "平台裁定部分退款"}
	status, code := 200, "SUCCESS"
	f.routes["POST /v3/refund/domestic/refunds"] = func(b map[string]any) (int, any) {
		amt := b["amount"].(map[string]any)
		if b["out_refund_no"] != rf.RefundNo || amt["refund"] != float64(3000) || amt["total"] != float64(6500) {
			t.Errorf("bad refund request %v", b)
		}
		if status != 200 {
			return status, map[string]string{"code": code, "message": "x"}
		}
		return 200, map[string]string{"refund_id": "50300001", "status": code}
	}
	ctx := t.Context()
	if r, err := p.Refund(ctx, order(), rf); err != nil || !r.Done || r.ChannelRefundNo != "50300001" {
		t.Fatalf("refund success: %+v %v", r, err)
	}
	code = "PROCESSING"
	if r, err := p.Refund(ctx, order(), rf); err != nil || r.Done {
		t.Fatalf("refund processing: %+v %v", r, err)
	}
	status, code = 500, "SYSTEM_ERROR"
	if r, err := p.Refund(ctx, order(), rf); err != nil || r.Done {
		t.Fatalf("refund 5xx must stay processing: %+v %v", r, err)
	}
	status, code = 403, "NOT_ENOUGH"
	if _, err := p.Refund(ctx, order(), rf); err == nil {
		t.Fatal("refund rejection must be an error")
	}

	qs := "SUCCESS"
	f.routes["GET /v3/refund/domestic/refunds/"+rf.RefundNo] = func(map[string]any) (int, any) {
		if qs == "" {
			return 404, map[string]string{"code": "RESOURCE_NOT_EXISTS", "message": "退款单不存在"}
		}
		return 200, map[string]string{"refund_id": "50300001", "status": qs}
	}
	for _, c := range []struct {
		state        string
		done, failed bool
	}{{"SUCCESS", true, false}, {"PROCESSING", false, false}, {"ABNORMAL", false, true}, {"", false, true}} {
		qs = c.state
		r, err := p.QueryRefund(ctx, order(), rf)
		if err != nil || r.Done != c.done || r.Failed != c.failed {
			t.Fatalf("query refund %q: %+v %v", c.state, r, err)
		}
	}
}

func encrypt(t *testing.T, plain []byte, nonce, aad string) string {
	block, _ := aes.NewCipher([]byte(testV3Key))
	gcm, _ := cipher.NewGCMWithNonceSize(block, len(nonce))
	return base64.StdEncoding.EncodeToString(gcm.Seal(nil, []byte(nonce), plain, []byte(aad)))
}

func notifyRequest(t *testing.T, f *fakeWechat, event string, tx map[string]any) *http.Request {
	plain, _ := json.Marshal(tx)
	body, _ := json.Marshal(map[string]any{
		"id": "EV-1", "event_type": event, "resource_type": "encrypt-resource",
		"resource": map[string]string{"algorithm": "AEAD_AES_256_GCM", "ciphertext": encrypt(t, plain, "abcdefabcdef", "transaction"),
			"associated_data": "transaction", "nonce": "abcdefabcdef", "original_type": "transaction"},
	})
	r := httptest.NewRequest(http.MethodPost, "/pay/notify/wechat", bytes.NewReader(body))
	f.signHeaders(r.Header, body)
	return r
}

func TestParseNotify(t *testing.T) {
	p, f, _ := setup(t)
	tx := map[string]any{"mchid": testMch, "out_trade_no": order().OrderNo, "transaction_id": "4200002", "trade_state": "SUCCESS",
		"success_time": "2026-12-11T12:01:02+08:00", "amount": map[string]any{"total": 6500}}
	n, err := p.ParseNotify(notifyRequest(t, f, "TRANSACTION.SUCCESS", tx))
	if err != nil || n.OrderNo != order().OrderNo || n.TradeNo != "4200002" || n.AmountCents != 6500 || n.PaidAt.IsZero() {
		t.Fatalf("notify: %+v %v", n, err)
	}

	// 改动报文后验签失败
	r := notifyRequest(t, f, "TRANSACTION.SUCCESS", tx)
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(bytes.Replace(body, []byte("EV-1"), []byte("EV-2"), 1)))
	if _, err := p.ParseNotify(r); err == nil {
		t.Fatal("tampered notify accepted")
	}

	// 别的商户号
	tx2 := map[string]any{"mchid": "other", "out_trade_no": "x", "transaction_id": "y", "trade_state": "SUCCESS"}
	if _, err := p.ParseNotify(notifyRequest(t, f, "TRANSACTION.SUCCESS", tx2)); err == nil {
		t.Fatal("foreign mchid accepted")
	}

	// 不是支付成功的事件：验签通过但忽略
	if _, err := p.ParseNotify(notifyRequest(t, f, "REFUND.SUCCESS", tx)); !errors.Is(err, payment.ErrNotifyIgnored) {
		t.Fatalf("refund event: %v", err)
	}

	// 过期的时间戳
	r = notifyRequest(t, f, "TRANSACTION.SUCCESS", tx)
	p.cfg.Now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	if _, err := p.ParseNotify(r); err == nil {
		t.Fatal("stale notify accepted")
	}

	w := httptest.NewRecorder()
	p.AckNotify(w, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("ack code %d", w.Code)
	}
}
