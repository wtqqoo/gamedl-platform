// Package alipay 是支付宝开放平台渠道（RSA2），实现 payment.Provider。
//
// 支持的场景：App 支付（SceneApp）、手机网站支付（SceneH5）、电脑网站支付（ScenePC）。
// 微信内打不开支付宝，SceneJSAPI 返回 payment.ErrSceneUnsupported。
//
// 加签方式支持公钥模式和公钥证书模式。证书模式下还实现 payment.Transferer（转账到支付宝账户），
// 支付宝规定转账接口只能用证书模式。
package alipay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"common/payment"
	"common/payment/internal/pemkey"
)

const (
	Gateway        = "https://openapi.alipay.com/gateway.do"
	SandboxGateway = "https://openapi-sandbox.dl.alipaydev.com/gateway.do"
)

type Config struct {
	AppID              string
	PrivateKeyPEM      string // 应用私钥
	AlipayPublicKeyPEM string // 公钥模式：支付宝公钥（不是应用公钥）

	// 公钥证书模式：三个证书都填，AlipayPublicKeyPEM 留空。
	AppCertPEM        string // appCertPublicKey_{AppID}.crt
	AlipayCertPEM     string // alipayCertPublicKey_RSA2.crt
	AlipayRootCertPEM string // alipayRootCert.crt
	NotifyURL         string // 例如 https://api.example.com/api/v1/pay/notify/alipay
	// ReturnBase 是买家网页的地址，例如 https://m.example.com；网页支付完成后回到 ReturnBase + ReturnPath。
	ReturnBase string

	Gateway    string // 默认正式环境；沙箱用 SandboxGateway
	HTTPClient *http.Client
	Now        func() time.Time
}

type Provider struct {
	cfg  Config
	key  *rsa.PrivateKey
	pub  *rsa.PublicKey
	http *http.Client
	// 证书模式下非空
	appCertSN, rootCertSN, alipayCertSN string
}

func New(cfg Config) (*Provider, error) {
	if cfg.AppID == "" {
		return nil, errors.New("alipay: AppID is required")
	}
	if !strings.HasPrefix(cfg.NotifyURL, "https://") {
		return nil, errors.New("alipay: NotifyURL must be https")
	}
	key, err := pemkey.PrivateKey(cfg.PrivateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("alipay: app private key: %w", err)
	}
	p := &Provider{cfg: cfg, key: key}
	if cfg.AppCertPEM != "" || cfg.AlipayCertPEM != "" || cfg.AlipayRootCertPEM != "" {
		if err := p.loadCerts(); err != nil {
			return nil, err
		}
	} else {
		if p.pub, err = pemkey.PublicKey(cfg.AlipayPublicKeyPEM); err != nil {
			return nil, fmt.Errorf("alipay: alipay public key: %w", err)
		}
	}
	if cfg.Gateway == "" {
		cfg.Gateway = Gateway
	}
	cfg.ReturnBase = strings.TrimSuffix(cfg.ReturnBase, "/")
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	p.cfg, p.http = cfg, hc
	return p, nil
}

func (p *Provider) loadCerts() error {
	c := p.cfg
	if c.AppCertPEM == "" || c.AlipayCertPEM == "" || c.AlipayRootCertPEM == "" {
		return errors.New("alipay: certificate mode needs AppCertPEM, AlipayCertPEM and AlipayRootCertPEM")
	}
	if c.AlipayPublicKeyPEM != "" {
		return errors.New("alipay: set either AlipayPublicKeyPEM or the certificates, not both")
	}
	app, err := singleCert(c.AppCertPEM)
	if err != nil {
		return fmt.Errorf("alipay: app cert: %w", err)
	}
	appPub, err := certPublicKey(app)
	if err != nil || !appPub.Equal(&p.key.PublicKey) {
		return errors.New("alipay: app cert does not match the app private key")
	}
	ali, err := singleCert(c.AlipayCertPEM)
	if err != nil {
		return fmt.Errorf("alipay: alipay cert: %w", err)
	}
	if p.pub, err = certPublicKey(ali); err != nil {
		return fmt.Errorf("alipay: alipay cert: %w", err)
	}
	if p.rootCertSN, err = rootCertSN(c.AlipayRootCertPEM); err != nil {
		return fmt.Errorf("alipay: root cert: %w", err)
	}
	p.appCertSN, p.alipayCertSN = certSN(app), certSN(ali)
	return nil
}

// CertMode 表示是否用公钥证书模式，只有证书模式能转账。
func (p *Provider) CertMode() bool { return p.appCertSN != "" }

func (p *Provider) Name() string { return payment.ChannelAlipay }

var cst = time.FixedZone("CST", 8*3600)

const timeLayout = "2006-01-02 15:04:05"

func yuan(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

// cents 解析 "12.34" 这样的金额。
func cents(s string) (int64, error) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(s), ".")
	if len(frac) > 2 {
		return 0, fmt.Errorf("alipay: bad amount %q", s)
	}
	frac += strings.Repeat("0", 2-len(frac))
	w, err1 := strconv.ParseInt(whole, 10, 64)
	f, err2 := strconv.ParseInt(frac, 10, 64)
	if err1 != nil || err2 != nil || w < 0 {
		return 0, fmt.Errorf("alipay: bad amount %q", s)
	}
	return w*100 + f, nil
}

func parseTime(s string) time.Time {
	t, _ := time.ParseInLocation(timeLayout, s, cst)
	return t
}

// ---------- 签名 ----------

// signContent 按参数名排序，去掉 sign 和空值（通知验签时另外去掉 sign_type），拼成 k=v&k=v。
func signContent(params url.Values, skipSignType bool) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "sign" || (skipSignType && k == "sign_type") || params.Get(k) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k + "=" + params.Get(k))
	}
	return b.String()
}

func (p *Provider) sign(content string) string {
	h := sha256.Sum256([]byte(content))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, h[:])
	if err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

func (p *Provider) verify(content []byte, sig string) error {
	raw, err := base64.StdEncoding.DecodeString(sig)
	if err != nil {
		return errors.New("alipay: bad signature encoding")
	}
	h := sha256.Sum256(content)
	if err := rsa.VerifyPKCS1v15(p.pub, crypto.SHA256, h[:], raw); err != nil {
		return errors.New("alipay: signature mismatch")
	}
	return nil
}

// signed 生成带公共参数和签名的请求参数。
func (p *Provider) signed(method string, biz map[string]any, extra map[string]string) url.Values {
	bc, _ := json.Marshal(biz)
	v := url.Values{}
	v.Set("app_id", p.cfg.AppID)
	v.Set("method", method)
	v.Set("format", "JSON")
	v.Set("charset", "utf-8")
	v.Set("sign_type", "RSA2")
	v.Set("timestamp", p.cfg.Now().In(cst).Format(timeLayout))
	v.Set("version", "1.0")
	v.Set("biz_content", string(bc))
	if p.CertMode() {
		v.Set("app_cert_sn", p.appCertSN)
		v.Set("alipay_root_cert_sn", p.rootCertSN)
	}
	for k, val := range extra {
		if val != "" {
			v.Set(k, val)
		}
	}
	v.Set("sign", p.sign(signContent(v, false)))
	return v
}

// APIError 是支付宝返回的业务错误。
type APIError struct {
	Code    string `json:"code"`
	Msg     string `json:"msg"`
	SubCode string `json:"sub_code"`
	SubMsg  string `json:"sub_msg"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("alipay: %s %s %s %s", e.Code, e.Msg, e.SubCode, e.SubMsg)
}

// call 调用服务端接口，校验应答签名，返回 xxx_response 节点的原文。
// 网络错误和 HTTP 错误原样返回；业务失败返回 *APIError。
func (p *Provider) call(ctx context.Context, method string, biz map[string]any) (json.RawMessage, error) {
	form := p.signed(method, biz, nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.Gateway, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("alipay: http %d", resp.StatusCode)
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, errors.New("alipay: bad response")
	}
	node := env[strings.ReplaceAll(method, ".", "_")+"_response"]
	if node == nil {
		node = env["error_response"]
	}
	if node == nil {
		return nil, errors.New("alipay: bad response")
	}
	var head APIError
	_ = json.Unmarshal(node, &head)
	var sig, certSN string
	_ = json.Unmarshal(env["sign"], &sig)
	_ = json.Unmarshal(env["alipay_cert_sn"], &certSN)
	if certSN != "" && p.CertMode() && certSN != p.alipayCertSN {
		// 支付宝公钥证书到期轮换了：去开放平台下载新的 alipayCertPublicKey_RSA2.crt 替换后重启
		return nil, fmt.Errorf("alipay: response signed with cert %s, configured alipay cert is %s; download the new alipay public key cert", certSN, p.alipayCertSN)
	}
	if head.Code != "10000" {
		// 失败应答（例如验签失败）可能不带签名，只作为错误信息使用
		if sig != "" {
			if err := p.verify(node, sig); err != nil {
				return nil, err
			}
		}
		return nil, &head
	}
	if err := p.verify(node, sig); err != nil {
		return nil, err
	}
	return node, nil
}

// ---------- 下单 ----------

func (p *Provider) Prepay(ctx context.Context, o payment.Order) (payment.PrepayResult, error) {
	return p.PrepayWith(ctx, o, payment.PrepayOptions{})
}

func subject(title string) string {
	if title == "" {
		return "订单"
	}
	if utf8.RuneCountInString(title) > 128 {
		return string([]rune(title)[:128])
	}
	return title
}

func (p *Provider) PrepayWith(_ context.Context, o payment.Order, opt payment.PrepayOptions) (payment.PrepayResult, error) {
	biz := map[string]any{
		"out_trade_no": o.OrderNo,
		"total_amount": yuan(o.AmountCents),
		"subject":      subject(o.Title),
		"time_expire":  payment.ChannelExpireAt(o).In(cst).Format(timeLayout),
	}
	returnURL := ""
	if p.cfg.ReturnBase != "" && opt.ReturnPath != "" {
		returnURL = p.cfg.ReturnBase + opt.ReturnPath
	}
	extra := map[string]string{"notify_url": p.cfg.NotifyURL}
	res := payment.PrepayResult{Channel: payment.ChannelAlipay, Params: map[string]any{"scene": opt.Scene}}
	switch opt.Scene {
	case payment.SceneApp:
		biz["product_code"] = "QUICK_MSECURITY_PAY"
		// uni.requestPayment({provider: 'alipay', orderInfo}) 直接用这个字符串
		res.Params["order_info"] = p.signed("alipay.trade.app.pay", biz, extra).Encode()
	case payment.SceneH5:
		biz["product_code"] = "QUICK_WAP_WAY"
		if returnURL != "" {
			biz["quit_url"] = returnURL
		}
		extra["return_url"] = returnURL
		res.Params["pay_url"] = p.cfg.Gateway + "?" + p.signed("alipay.trade.wap.pay", biz, extra).Encode()
	case payment.SceneJSAPI:
		return payment.PrepayResult{}, payment.ErrSceneUnsupported
	default: // ScenePC 和未指定场景：电脑网站支付
		res.Params["scene"] = payment.ScenePC
		biz["product_code"] = "FAST_INSTANT_TRADE_PAY"
		extra["return_url"] = returnURL
		res.Params["pay_url"] = p.cfg.Gateway + "?" + p.signed("alipay.trade.page.pay", biz, extra).Encode()
	}
	return res, nil
}

// ---------- 支付通知和查单 ----------

func (p *Provider) ParseNotify(r *http.Request) (payment.Notify, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		return payment.Notify{}, err
	}
	v, err := url.ParseQuery(string(body))
	if err != nil {
		return payment.Notify{}, errors.New("alipay: bad notify body")
	}
	if err := p.verify([]byte(signContent(v, true)), v.Get("sign")); err != nil {
		return payment.Notify{}, err
	}
	if v.Get("app_id") != p.cfg.AppID {
		return payment.Notify{}, errors.New("alipay: app_id mismatch")
	}
	switch v.Get("trade_status") {
	case "TRADE_SUCCESS", "TRADE_FINISHED":
	default:
		return payment.Notify{}, payment.ErrNotifyIgnored
	}
	amount, err := cents(v.Get("total_amount"))
	if err != nil {
		return payment.Notify{}, err
	}
	if v.Get("out_trade_no") == "" || v.Get("trade_no") == "" {
		return payment.Notify{}, errors.New("alipay: bad notify body")
	}
	return payment.Notify{OrderNo: v.Get("out_trade_no"), TradeNo: v.Get("trade_no"), AmountCents: amount,
		PaidAt: parseTime(v.Get("gmt_payment")), Raw: string(body)}, nil
}

// AckNotify 按支付宝要求应答纯文本 success / fail。
func (p *Provider) AckNotify(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err != nil {
		w.Write([]byte("fail"))
		return
	}
	w.Write([]byte("success"))
}

func (p *Provider) Query(ctx context.Context, o payment.Order) (payment.QueryResult, error) {
	node, err := p.call(ctx, "alipay.trade.query", map[string]any{"out_trade_no": o.OrderNo})
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.SubCode == "ACQ.TRADE_NOT_EXIST" {
		return payment.QueryResult{}, nil // 用户还没扫码或没登录支付宝，交易还没创建
	}
	if err != nil {
		return payment.QueryResult{}, err
	}
	var r struct {
		TradeNo     string `json:"trade_no"`
		TradeStatus string `json:"trade_status"`
		TotalAmount string `json:"total_amount"`
		SendPayDate string `json:"send_pay_date"`
	}
	if err := json.Unmarshal(node, &r); err != nil {
		return payment.QueryResult{}, err
	}
	if r.TradeStatus != "TRADE_SUCCESS" && r.TradeStatus != "TRADE_FINISHED" {
		return payment.QueryResult{}, nil
	}
	amount, err := cents(r.TotalAmount)
	if err != nil {
		return payment.QueryResult{}, err
	}
	return payment.QueryResult{Paid: true, TradeNo: r.TradeNo, AmountCents: amount, PaidAt: parseTime(r.SendPayDate), Raw: string(node)}, nil
}

// ---------- 退款 ----------

func (p *Provider) Refund(ctx context.Context, o payment.Order, rf payment.Refund) (payment.RefundResult, error) {
	biz := map[string]any{
		"out_trade_no":   o.OrderNo,
		"refund_amount":  yuan(rf.AmountCents),
		"out_request_no": rf.RefundNo,
	}
	if rf.Reason != "" {
		biz["refund_reason"] = subject(rf.Reason)
	}
	node, err := p.call(ctx, "alipay.trade.refund", biz)
	var apiErr *APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Code == "40004":
		return payment.RefundResult{}, err // 业务失败：余额不足、交易状态不对等，支付宝明确拒绝
	case err != nil:
		// 网络错误、系统繁忙（20000）等：结果不明，保持处理中，稍后按退款请求号查询
		return payment.RefundResult{Raw: err.Error()}, nil
	}
	var r struct {
		TradeNo    string `json:"trade_no"`
		FundChange string `json:"fund_change"`
	}
	_ = json.Unmarshal(node, &r)
	if r.FundChange == "Y" {
		return payment.RefundResult{Done: true, ChannelRefundNo: r.TradeNo, Raw: string(node)}, nil
	}
	// fund_change 为 N 可能是重复请求，也可能还在处理，交给查询确认
	return payment.RefundResult{Raw: string(node)}, nil
}

func (p *Provider) QueryRefund(ctx context.Context, o payment.Order, rf payment.Refund) (payment.RefundResult, error) {
	node, err := p.call(ctx, "alipay.trade.fastpay.refund.query", map[string]any{
		"out_trade_no": o.OrderNo, "out_request_no": rf.RefundNo,
	})
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Code == "40004" {
		return payment.RefundResult{Failed: true, Raw: apiErr.Error()}, nil
	}
	if err != nil {
		return payment.RefundResult{}, err
	}
	var r struct {
		TradeNo      string `json:"trade_no"`
		RefundStatus string `json:"refund_status"`
	}
	_ = json.Unmarshal(node, &r)
	if r.RefundStatus == "REFUND_SUCCESS" {
		return payment.RefundResult{Done: true, ChannelRefundNo: r.TradeNo, Raw: string(node)}, nil
	}
	// 支付宝文档：没有返回 refund_status 表示退款请求未收到或退款失败
	return payment.RefundResult{Failed: true, Raw: string(node)}, nil
}
