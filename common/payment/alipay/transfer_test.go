package alipay

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"common/payment"
)

type testCA struct {
	cert *x509.Certificate
	key  any
	pem  string
}

func certPEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func newCA(t *testing.T, cn string, serial int64, key any, pub any) testCA {
	t.Helper()
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{Country: []string{"CN"}, Organization: []string{"Ant Financial"}, OrganizationalUnit: []string{"Certification Authority"}, CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return testCA{cert: c, key: key, pem: certPEM(der)}
}

func leaf(t *testing.T, ca testCA, serial *big.Int, pub *rsa.PublicKey) string {
	t.Helper()
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "leaf"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, pub, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return certPEM(der)
}

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

func certSetup(t *testing.T) (*Provider, *fakeGateway) {
	t.Helper()
	app, ali := genKey(t), genKey(t)
	rootKey := genKey(t)
	root := newCA(t, "Ant Financial Certification Authority R1", 7, rootKey, &rootKey.PublicKey)
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecRoot := newCA(t, "EC Root", 8, ecKey, &ecKey.PublicKey) // 不是 RSA 签名，不算进根证书 SN
	root2Key := genKey(t)
	root2 := newCA(t, "Ant Financial Certification Authority Class 2 R1", 9, root2Key, &root2Key.PublicKey)

	serial, _ := new(big.Int).SetString("4096170001234567890123", 10)
	appCert := leaf(t, root2, serial, &app.PublicKey)
	aliCert := leaf(t, root2, big.NewInt(42), &ali.PublicKey)
	// Java 的 RFC 2253 写法：从最后一个 RDN 往前
	issuer := "CN=Ant Financial Certification Authority Class 2 R1,OU=Certification Authority,O=Ant Financial,C=CN"
	wantApp, wantAli := md5hex(issuer+"4096170001234567890123"), md5hex(issuer+"42")
	wantRoot := md5hex("CN=Ant Financial Certification Authority R1,OU=Certification Authority,O=Ant Financial,C=CN7") + "_" + md5hex(issuer+"9")

	f := &fakeGateway{t: t, app: &app.PublicKey, alipay: ali, routes: map[string]func(map[string]any) string{},
		certParams: url.Values{"app_cert_sn": {wantApp}, "alipay_root_cert_sn": {wantRoot}}, certSN: wantAli}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	p, err := New(Config{
		AppID: "2021000000000001", PrivateKeyPEM: bareKey(app),
		AppCertPEM: appCert, AlipayCertPEM: aliCert, AlipayRootCertPEM: root.pem + ecRoot.pem + root2.pem,
		NotifyURL: "https://api.example.com/api/v1/pay/notify/alipay", Gateway: srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !p.CertMode() || p.appCertSN != wantApp || p.alipayCertSN != wantAli || p.rootCertSN != wantRoot {
		t.Fatalf("sn = %s %s %s", p.appCertSN, p.alipayCertSN, p.rootCertSN)
	}
	return p, f
}

func TestCertModeConfig(t *testing.T) {
	app, other := genKey(t), genKey(t)
	rootKey := genKey(t)
	root := newCA(t, "Root", 1, rootKey, &rootKey.PublicKey)
	base := Config{AppID: "2021000000000001", PrivateKeyPEM: bareKey(app), NotifyURL: "https://api.example.com/n",
		AppCertPEM: leaf(t, root, big.NewInt(2), &app.PublicKey), AlipayCertPEM: leaf(t, root, big.NewInt(3), &other.PublicKey), AlipayRootCertPEM: root.pem}
	if _, err := New(base); err != nil {
		t.Fatal(err)
	}
	missing := base
	missing.AlipayRootCertPEM = ""
	mismatch := base
	mismatch.AppCertPEM = leaf(t, root, big.NewInt(4), &other.PublicKey)
	both := base
	both.AlipayPublicKeyPEM = pubPEM(&other.PublicKey)
	for name, cfg := range map[string]Config{"missing": missing, "mismatch": mismatch, "both": both} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	// 公钥模式不能转账
	p, _, _, _ := setup(t)
	if p.CertMode() {
		t.Fatal("public key mode reported as cert mode")
	}
	if _, err := p.Transfer(context.Background(), payment.Transfer{TransferNo: "W1"}); err == nil {
		t.Fatal("transfer in public key mode should fail")
	}
}

func tr() payment.Transfer {
	return payment.Transfer{TransferNo: "W12-1", AmountCents: 30000, PayeeAccount: "13800000000", PayeeName: "张三", Title: "代练市场提现", Remark: "提现 #12"}
}

func TestTransfer(t *testing.T) {
	p, f := certSetup(t)
	ctx := context.Background()
	var got map[string]any
	reply := `{"code":"10000","msg":"Success","out_biz_no":"W12-1","order_id":"20261211110070000006210012345678","pay_fund_order_id":"20261211110070001506210098765432","status":"SUCCESS","trans_date":"2026-12-11 12:00:00"}`
	f.routes["alipay.fund.trans.uni.transfer"] = func(biz map[string]any) string { got = biz; return reply }
	r, err := p.Transfer(ctx, tr())
	if err != nil || !r.Done || r.Failed || r.ChannelRef != "20261211110070000006210012345678" {
		t.Fatalf("transfer = %+v %v", r, err)
	}
	payee := got["payee_info"].(map[string]any)
	if got["out_biz_no"] != "W12-1" || got["trans_amount"] != "300.00" || got["product_code"] != "TRANS_ACCOUNT_NO_PWD" ||
		got["biz_scene"] != "DIRECT_TRANSFER" || got["order_title"] != "代练市场提现" ||
		payee["identity"] != "13800000000" || payee["identity_type"] != "ALIPAY_LOGON_ID" || payee["name"] != "张三" {
		t.Fatalf("biz = %v", got)
	}

	// 明确失败：姓名不对
	reply = `{"code":"40004","msg":"Business Failed","sub_code":"PAYEE_USER_INFO_ERROR","sub_msg":"支付宝账号和姓名不匹配，请确认姓名是否正确"}`
	if r, err := p.Transfer(ctx, tr()); err != nil || !r.Failed || !strings.Contains(r.Reason, "姓名不匹配") || !strings.Contains(r.Reason, "PAYEE_USER_INFO_ERROR") {
		t.Fatalf("40004 = %+v %v", r, err)
	}
	// 系统繁忙：结果不明
	reply = `{"code":"20000","msg":"Service Currently Unavailable","sub_code":"isp.unknow-error","sub_msg":"系统繁忙"}`
	if r, err := p.Transfer(ctx, tr()); err != nil || r.Done || r.Failed {
		t.Fatalf("20000 = %+v %v", r, err)
	}
	// 处理中
	reply = `{"code":"10000","msg":"Success","out_biz_no":"W12-1","order_id":"1","status":"DEALING"}`
	if r, err := p.Transfer(ctx, tr()); err != nil || r.Done || r.Failed {
		t.Fatalf("dealing = %+v %v", r, err)
	}
	// 签名不对：结果不明，不能当成失败
	reply = `{"code":"10000","msg":"Success","out_biz_no":"W12-1","order_id":"1","status":"SUCCESS"}`
	f.badSig = true
	if r, err := p.Transfer(ctx, tr()); err != nil || r.Done || r.Failed {
		t.Fatalf("bad sig = %+v %v", r, err)
	}
	f.badSig = false
	// 支付宝证书换了
	f.certSN = "0123"
	if r, err := p.Transfer(ctx, tr()); err != nil || r.Done || r.Failed || !strings.Contains(r.Raw, "download the new alipay public key cert") {
		t.Fatalf("rotated cert = %+v %v", r, err)
	}
}

func TestQueryTransfer(t *testing.T) {
	p, f := certSetup(t)
	ctx := context.Background()
	var reply string
	f.routes["alipay.fund.trans.common.query"] = func(biz map[string]any) string {
		if biz["out_biz_no"] != "W12-1" || biz["product_code"] != "TRANS_ACCOUNT_NO_PWD" || biz["biz_scene"] != "DIRECT_TRANSFER" {
			t.Errorf("biz = %v", biz)
		}
		return reply
	}
	cases := []struct {
		reply string
		want  payment.TransferResult
	}{
		{`{"code":"10000","msg":"Success","order_id":"A1","pay_fund_order_id":"F1","status":"SUCCESS"}`, payment.TransferResult{Done: true, ChannelRef: "A1"}},
		{`{"code":"10000","msg":"Success","order_id":"A1","status":"DEALING"}`, payment.TransferResult{ChannelRef: "A1"}},
		{`{"code":"10000","msg":"Success","order_id":"A1","status":"FAIL","fail_reason":"收款账户状态异常"}`, payment.TransferResult{Failed: true, ChannelRef: "A1", Reason: "收款账户状态异常"}},
		{`{"code":"40004","msg":"Business Failed","sub_code":"ORDER_NOT_EXIST","sub_msg":"转账订单不存在"}`, payment.TransferResult{NotFound: true}},
	}
	for _, c := range cases {
		reply = c.reply
		r, err := p.QueryTransfer(ctx, tr())
		r.Raw = ""
		if err != nil || r != c.want {
			t.Errorf("%s: got %+v %v", c.reply, r, err)
		}
	}
	reply = `{"code":"20000","msg":"Service Currently Unavailable","sub_code":"isp.unknow-error"}`
	if _, err := p.QueryTransfer(ctx, tr()); err == nil {
		t.Fatal("want error for unknown result")
	}
}

func TestBankCardTransfer(t *testing.T) {
	p, f := certSetup(t)
	ctx := context.Background()
	bank := p.BankCardTransferer()
	card := tr()
	card.PayeeAccount = "6222 0212 3456 7890"
	var got map[string]any
	f.routes["alipay.fund.trans.uni.transfer"] = func(biz map[string]any) string {
		got = biz
		return `{"code":"10000","msg":"Success","out_biz_no":"W12-1","order_id":"B1","status":"DEALING"}`
	}
	r, err := bank.Transfer(ctx, card)
	if err != nil || r.Done || r.Failed {
		t.Fatalf("transfer = %+v %v", r, err)
	}
	payee := got["payee_info"].(map[string]any)
	ext, _ := payee["bankcard_ext_info"].(map[string]any)
	if got["product_code"] != "TRANS_BANKCARD_NO_PWD" || got["biz_scene"] != "DIRECT_TRANSFER" ||
		payee["identity"] != "6222021234567890" || payee["identity_type"] != "BANKCARD_ACCOUNT" || payee["name"] != "张三" ||
		ext["account_type"] != "2" {
		t.Fatalf("biz = %v", got)
	}

	var query map[string]any
	reply := `{"code":"10000","msg":"Success","order_id":"B1","status":"SUCCESS"}`
	f.routes["alipay.fund.trans.common.query"] = func(biz map[string]any) string { query = biz; return reply }
	if r, err := bank.QueryTransfer(ctx, card); err != nil || !r.Done || query["product_code"] != "TRANS_BANKCARD_NO_PWD" {
		t.Fatalf("query = %+v %v %v", r, err, query)
	}
	// 银行退票
	reply = `{"code":"10000","msg":"Success","order_id":"B1","status":"REFUND","fail_reason":"收款账户户名与账号不符"}`
	if r, err := bank.QueryTransfer(ctx, card); err != nil || !r.Failed || r.Reason != "收款账户户名与账号不符" {
		t.Fatalf("refund = %+v %v", r, err)
	}
}
