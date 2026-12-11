// Package wechatpay 是微信支付 APIv3 渠道，实现 payment.Provider。
//
// 支持的场景：App 支付（SceneApp）、H5 支付（SceneH5，微信外的手机浏览器）、Native 扫码（ScenePC）、
// JSAPI（SceneJSAPI，需要 OpenID）。退款不设退款通知地址，结果由 payment.Service.SyncRefunds 定时查询。
//
// 验签用“微信支付公钥”（商户平台 > API 安全 > 微信支付公钥，2024 年起新商户默认用这种方式），
// 不用平台证书。
package wechatpay

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"common/payment"
	"common/payment/internal/pemkey"
)

const DefaultBaseURL = "https://api.mch.weixin.qq.com"

type Config struct {
	MchID string // 商户号
	// AppID 是和商户号绑定的公众号或网站应用的 AppID，用于 H5、Native、JSAPI。
	AppID string
	// AppAppID 是移动应用的 AppID（开放平台），用于 App 支付；为空时用 AppID。
	AppAppID string

	CertSerial    string // 商户 API 证书序列号
	PrivateKeyPEM string // 商户 API 证书私钥（apiclient_key.pem 的内容）
	APIv3Key      string // APIv3 密钥，32 个字符

	PublicKeyID  string // 微信支付公钥 ID，形如 PUB_KEY_ID_0000000000000000000000000000000000
	PublicKeyPEM string // 微信支付公钥（pub_key.pem 的内容）

	NotifyURL string // 支付结果通知地址，例如 https://api.example.com/api/v1/pay/notify/wechat
	// ReturnBase 是买家网页的地址，例如 https://m.example.com；H5 支付完成后回到 ReturnBase + ReturnPath。
	ReturnBase string

	BaseURL    string       // 默认 DefaultBaseURL，测试时替换
	HTTPClient *http.Client // 默认 15 秒超时
	Now        func() time.Time
}

type Provider struct {
	cfg  Config
	key  *rsa.PrivateKey
	pub  *rsa.PublicKey
	http *http.Client
}

func New(cfg Config) (*Provider, error) {
	switch {
	case cfg.MchID == "" || cfg.CertSerial == "" || cfg.PublicKeyID == "":
		return nil, errors.New("wechatpay: MchID, CertSerial and PublicKeyID are required")
	case cfg.AppID == "" && cfg.AppAppID == "":
		return nil, errors.New("wechatpay: AppID or AppAppID is required")
	case len(cfg.APIv3Key) != 32:
		return nil, errors.New("wechatpay: APIv3Key must be 32 characters")
	case !strings.HasPrefix(cfg.NotifyURL, "https://"):
		return nil, errors.New("wechatpay: NotifyURL must be https")
	}
	key, err := pemkey.PrivateKey(cfg.PrivateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("wechatpay: merchant private key: %w", err)
	}
	pub, err := pemkey.PublicKey(cfg.PublicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("wechatpay: platform public key: %w", err)
	}
	if cfg.AppAppID == "" {
		cfg.AppAppID = cfg.AppID
	}
	if cfg.AppID == "" {
		cfg.AppID = cfg.AppAppID
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	cfg.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")
	cfg.ReturnBase = strings.TrimSuffix(cfg.ReturnBase, "/")
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	return &Provider{cfg: cfg, key: key, pub: pub, http: hc}, nil
}

func (p *Provider) Name() string { return payment.ChannelWechat }

// ---------- 签名 ----------

func nonce() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (p *Provider) sign(msg string) string {
	h := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, h[:])
	if err != nil {
		panic(err) // 只会在私钥损坏时发生，New 已经校验过
	}
	return base64.StdEncoding.EncodeToString(sig)
}

// verify 校验微信支付的应答或通知签名：签名串是 时间戳\n随机串\n报文\n。
func (p *Provider) verify(h http.Header, body []byte) error {
	ts, nc, sig, serial := h.Get("Wechatpay-Timestamp"), h.Get("Wechatpay-Nonce"), h.Get("Wechatpay-Signature"), h.Get("Wechatpay-Serial")
	if ts == "" || nc == "" || sig == "" {
		return errors.New("wechatpay: missing signature headers")
	}
	if serial != p.cfg.PublicKeyID {
		return fmt.Errorf("wechatpay: unexpected key serial %q", serial)
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return errors.New("wechatpay: bad timestamp")
	}
	if d := p.cfg.Now().Sub(time.Unix(sec, 0)); d > 5*time.Minute || d < -5*time.Minute {
		return errors.New("wechatpay: timestamp out of range")
	}
	raw, err := base64.StdEncoding.DecodeString(sig)
	if err != nil {
		return errors.New("wechatpay: bad signature encoding")
	}
	sum := sha256.Sum256([]byte(ts + "\n" + nc + "\n" + string(body) + "\n"))
	if err := rsa.VerifyPKCS1v15(p.pub, crypto.SHA256, sum[:], raw); err != nil {
		return errors.New("wechatpay: signature mismatch")
	}
	return nil
}

// APIError 是微信支付返回的业务错误。
type APIError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("wechatpay: %d %s %s", e.Status, e.Code, e.Message)
}

// do 调用接口。网络错误原样返回；HTTP 4xx/5xx 返回 *APIError；成功时校验应答签名后解析到 out。
func (p *Provider) do(ctx context.Context, method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, p.cfg.BaseURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	ts, nc := strconv.FormatInt(p.cfg.Now().Unix(), 10), nonce()
	sig := p.sign(method + "\n" + path + "\n" + ts + "\n" + nc + "\n" + string(payload) + "\n")
	req.Header.Set("Authorization", fmt.Sprintf(`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",signature="%s",timestamp="%s",serial_no="%s"`,
		p.cfg.MchID, nc, sig, ts, p.cfg.CertSerial))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "gamedl-platform/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		apiErr := &APIError{Status: resp.StatusCode}
		_ = json.Unmarshal(raw, apiErr)
		return apiErr
	}
	if err := p.verify(resp.Header, raw); err != nil {
		return err
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// ---------- 下单 ----------

func (p *Provider) Prepay(ctx context.Context, o payment.Order) (payment.PrepayResult, error) {
	return p.PrepayWith(ctx, o, payment.PrepayOptions{})
}

// description 最多 127 个字节。
func description(title string) string {
	if title == "" {
		title = "订单"
	}
	for len(title) > 127 {
		_, size := utf8.DecodeLastRuneInString(title)
		title = title[:len(title)-size]
	}
	return title
}

var cst = time.FixedZone("CST", 8*3600)

func (p *Provider) PrepayWith(ctx context.Context, o payment.Order, opt payment.PrepayOptions) (payment.PrepayResult, error) {
	appID := p.cfg.AppID
	if opt.Scene == payment.SceneApp {
		appID = p.cfg.AppAppID
	}
	req := map[string]any{
		"appid":        appID,
		"mchid":        p.cfg.MchID,
		"description":  description(o.Title),
		"out_trade_no": o.OrderNo,
		"time_expire":  payment.ChannelExpireAt(o).In(cst).Format(time.RFC3339),
		"notify_url":   p.cfg.NotifyURL,
		"amount":       map[string]any{"total": o.AmountCents, "currency": "CNY"},
	}
	res := payment.PrepayResult{Channel: payment.ChannelWechat, Params: map[string]any{"scene": opt.Scene}}
	switch opt.Scene {
	case payment.SceneApp:
		var r struct {
			PrepayID string `json:"prepay_id"`
		}
		if err := p.do(ctx, http.MethodPost, "/v3/pay/transactions/app", req, &r); err != nil {
			return payment.PrepayResult{}, err
		}
		ts, nc := strconv.FormatInt(p.cfg.Now().Unix(), 10), nonce()
		// uni.requestPayment({provider: 'wxpay', orderInfo}) 需要的字段
		res.Params["order_info"] = map[string]string{
			"appid": appID, "partnerid": p.cfg.MchID, "prepayid": r.PrepayID, "package": "Sign=WXPay",
			"noncestr": nc, "timestamp": ts,
			"sign": p.sign(appID + "\n" + ts + "\n" + nc + "\n" + r.PrepayID + "\n"),
		}
	case payment.SceneH5:
		if opt.ClientIP == "" {
			return payment.PrepayResult{}, payment.ErrSceneUnsupported
		}
		req["scene_info"] = map[string]any{"payer_client_ip": opt.ClientIP, "h5_info": map[string]string{"type": "Wap"}}
		var r struct {
			H5URL string `json:"h5_url"`
		}
		if err := p.do(ctx, http.MethodPost, "/v3/pay/transactions/h5", req, &r); err != nil {
			return payment.PrepayResult{}, err
		}
		link := r.H5URL
		if p.cfg.ReturnBase != "" && opt.ReturnPath != "" {
			link += "&redirect_url=" + url.QueryEscape(p.cfg.ReturnBase+opt.ReturnPath)
		}
		res.Params["pay_url"] = link
	case payment.SceneJSAPI:
		if opt.OpenID == "" {
			return payment.PrepayResult{}, payment.ErrSceneUnsupported
		}
		req["payer"] = map[string]string{"openid": opt.OpenID}
		var r struct {
			PrepayID string `json:"prepay_id"`
		}
		if err := p.do(ctx, http.MethodPost, "/v3/pay/transactions/jsapi", req, &r); err != nil {
			return payment.PrepayResult{}, err
		}
		ts, nc, pkg := strconv.FormatInt(p.cfg.Now().Unix(), 10), nonce(), "prepay_id="+r.PrepayID
		res.Params["order_info"] = map[string]string{
			"appId": appID, "timeStamp": ts, "nonceStr": nc, "package": pkg, "signType": "RSA",
			"paySign": p.sign(appID + "\n" + ts + "\n" + nc + "\n" + pkg + "\n"),
		}
	default: // ScenePC 和未指定场景：Native 扫码
		res.Params["scene"] = payment.ScenePC
		var r struct {
			CodeURL string `json:"code_url"`
		}
		if err := p.do(ctx, http.MethodPost, "/v3/pay/transactions/native", req, &r); err != nil {
			return payment.PrepayResult{}, err
		}
		res.Params["code_url"] = r.CodeURL
	}
	return res, nil
}

// ---------- 支付通知和查单 ----------

type transaction struct {
	MchID         string `json:"mchid"`
	OutTradeNo    string `json:"out_trade_no"`
	TransactionID string `json:"transaction_id"`
	TradeState    string `json:"trade_state"`
	SuccessTime   string `json:"success_time"`
	Amount        struct {
		Total int64 `json:"total"`
	} `json:"amount"`
}

func (t transaction) paidAt() time.Time {
	at, _ := time.Parse(time.RFC3339, t.SuccessTime)
	return at
}

type notifyBody struct {
	EventType string `json:"event_type"`
	Resource  struct {
		Algorithm      string `json:"algorithm"`
		Ciphertext     string `json:"ciphertext"`
		AssociatedData string `json:"associated_data"`
		Nonce          string `json:"nonce"`
	} `json:"resource"`
}

func (p *Provider) decrypt(ciphertext, nonceStr, aad string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher([]byte(p.cfg.APIv3Key))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(nonceStr))
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, []byte(nonceStr), raw, []byte(aad))
}

func (p *Provider) ParseNotify(r *http.Request) (payment.Notify, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		return payment.Notify{}, err
	}
	if err := p.verify(r.Header, body); err != nil {
		return payment.Notify{}, err
	}
	var n notifyBody
	if err := json.Unmarshal(body, &n); err != nil {
		return payment.Notify{}, errors.New("wechatpay: bad notify body")
	}
	if n.EventType != "TRANSACTION.SUCCESS" {
		return payment.Notify{}, payment.ErrNotifyIgnored
	}
	if n.Resource.Algorithm != "AEAD_AES_256_GCM" {
		return payment.Notify{}, errors.New("wechatpay: unsupported resource algorithm")
	}
	plain, err := p.decrypt(n.Resource.Ciphertext, n.Resource.Nonce, n.Resource.AssociatedData)
	if err != nil {
		return payment.Notify{}, errors.New("wechatpay: cannot decrypt notify")
	}
	var t transaction
	if err := json.Unmarshal(plain, &t); err != nil || t.OutTradeNo == "" || t.TransactionID == "" {
		return payment.Notify{}, errors.New("wechatpay: bad transaction")
	}
	if t.MchID != p.cfg.MchID {
		return payment.Notify{}, errors.New("wechatpay: mchid mismatch")
	}
	if t.TradeState != "SUCCESS" {
		return payment.Notify{}, payment.ErrNotifyIgnored
	}
	return payment.Notify{OrderNo: t.OutTradeNo, TradeNo: t.TransactionID, AmountCents: t.Amount.Total, PaidAt: t.paidAt(), Raw: string(plain)}, nil
}

// AckNotify 成功应答 204 无内容；失败应答 5xx，微信会按策略重发。
func (p *Provider) AckNotify(w http.ResponseWriter, err error) {
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	w.Write([]byte(`{"code":"FAIL","message":"失败"}`))
}

func (p *Provider) Query(ctx context.Context, o payment.Order) (payment.QueryResult, error) {
	var t transaction
	err := p.do(ctx, http.MethodGet, "/v3/pay/transactions/out-trade-no/"+url.PathEscape(o.OrderNo)+"?mchid="+url.QueryEscape(p.cfg.MchID), nil, &t)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Code == "ORDER_NOT_EXIST" {
		return payment.QueryResult{}, nil
	}
	if err != nil {
		return payment.QueryResult{}, err
	}
	if t.TradeState != "SUCCESS" {
		return payment.QueryResult{}, nil
	}
	raw, _ := json.Marshal(t)
	return payment.QueryResult{Paid: true, TradeNo: t.TransactionID, AmountCents: t.Amount.Total, PaidAt: t.paidAt(), Raw: string(raw)}, nil
}

// ---------- 退款 ----------

type refundResp struct {
	RefundID string `json:"refund_id"`
	Status   string `json:"status"`
}

func (p *Provider) Refund(ctx context.Context, o payment.Order, rf payment.Refund) (payment.RefundResult, error) {
	reason := rf.Reason
	for utf8.RuneCountInString(reason) > 80 {
		reason = string([]rune(reason)[:80])
	}
	req := map[string]any{
		"out_trade_no":  o.OrderNo,
		"out_refund_no": rf.RefundNo,
		"amount":        map[string]any{"refund": rf.AmountCents, "total": o.AmountCents, "currency": "CNY"},
	}
	if reason != "" {
		req["reason"] = reason
	}
	var r refundResp
	err := p.do(ctx, http.MethodPost, "/v3/refund/domestic/refunds", req, &r)
	var apiErr *APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Status < 500 && apiErr.Status != http.StatusTooManyRequests:
		return payment.RefundResult{}, err // 参数错误、余额不足等，渠道明确拒绝
	case err != nil:
		// 超时、限频或微信系统错误：结果不明，保持处理中，稍后按退款单号查询
		return payment.RefundResult{Raw: err.Error()}, nil
	}
	raw, _ := json.Marshal(r)
	switch r.Status {
	case "SUCCESS":
		return payment.RefundResult{Done: true, ChannelRefundNo: r.RefundID, Raw: string(raw)}, nil
	case "CLOSED", "ABNORMAL":
		return payment.RefundResult{}, fmt.Errorf("wechatpay: refund %s, handle it in the merchant platform", r.Status)
	}
	return payment.RefundResult{ChannelRefundNo: r.RefundID, Raw: string(raw)}, nil
}

func (p *Provider) QueryRefund(ctx context.Context, o payment.Order, rf payment.Refund) (payment.RefundResult, error) {
	var r refundResp
	err := p.do(ctx, http.MethodGet, "/v3/refund/domestic/refunds/"+url.PathEscape(rf.RefundNo), nil, &r)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Code == "RESOURCE_NOT_EXISTS" {
		return payment.RefundResult{Failed: true, Raw: "微信支付查不到这笔退款"}, nil
	}
	if err != nil {
		return payment.RefundResult{}, err
	}
	raw, _ := json.Marshal(r)
	switch r.Status {
	case "SUCCESS":
		return payment.RefundResult{Done: true, ChannelRefundNo: r.RefundID, Raw: string(raw)}, nil
	case "CLOSED", "ABNORMAL":
		return payment.RefundResult{Failed: true, ChannelRefundNo: r.RefundID, Raw: string(raw) + " 需要在商户平台处理"}, nil
	}
	return payment.RefundResult{ChannelRefundNo: r.RefundID, Raw: string(raw)}, nil
}
