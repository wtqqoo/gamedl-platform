package payment

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

// MockProvider 是开发用的模拟渠道：不会真的扣钱。
// 客户端调用 POST /pay/mock/:no/confirm（只有订单本人可以）即视为支付成功；
// 也支持带 HMAC 签名的模拟回调 POST /pay/notify/mock，用来演示和测试真实渠道的回调流程。
type MockProvider struct {
	secret []byte
}

// MockSignatureHeader 是模拟回调的签名头：hex(HMAC-SHA256(secret, body))。
const MockSignatureHeader = "X-Mock-Signature"

// NewMockProvider 创建模拟渠道；secret 为空时随机生成（进程内有效）。
func NewMockProvider(secret []byte) *MockProvider {
	if len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			panic(err)
		}
	}
	return &MockProvider{secret: secret}
}

func (p *MockProvider) Name() string { return MockChannel }

func (p *MockProvider) Prepay(_ context.Context, o Order) (PrepayResult, error) {
	return PrepayResult{Channel: MockChannel, Params: map[string]any{
		"mock":         true,
		"confirm_path": "/pay/mock/" + o.OrderNo + "/confirm",
		"tip":          "模拟支付，不会产生真实扣款",
	}}, nil
}

type mockNotifyBody struct {
	OrderNo     string `json:"order_no"`
	TradeNo     string `json:"trade_no"`
	AmountCents int64  `json:"amount_cents"`
}

// Sign 计算模拟回调的签名，测试里用来构造回调。
func (p *MockProvider) Sign(body []byte) string {
	mac := hmac.New(sha256.New, p.secret)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func (p *MockProvider) ParseNotify(r *http.Request) (Notify, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		return Notify{}, err
	}
	sig, _ := hex.DecodeString(r.Header.Get(MockSignatureHeader))
	want, _ := hex.DecodeString(p.Sign(body))
	if len(sig) == 0 || !hmac.Equal(sig, want) {
		return Notify{}, errors.New("payment: mock notify signature mismatch")
	}
	var b mockNotifyBody
	if err := json.Unmarshal(body, &b); err != nil || b.OrderNo == "" || b.TradeNo == "" {
		return Notify{}, errors.New("payment: bad mock notify body")
	}
	return Notify{OrderNo: b.OrderNo, TradeNo: b.TradeNo, AmountCents: b.AmountCents, PaidAt: time.Now(), Raw: string(body)}, nil
}

func (p *MockProvider) AckNotify(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"code":"FAIL"}`))
		return
	}
	w.Write([]byte(`{"code":"SUCCESS"}`))
}

// Query 模拟渠道没有自己的状态，支付结果都在数据库里，所以总是返回未支付。
func (p *MockProvider) Query(context.Context, Order) (QueryResult, error) {
	return QueryResult{}, nil
}

func (p *MockProvider) Refund(_ context.Context, _ Order, rf Refund) (RefundResult, error) {
	return RefundResult{Done: true, ChannelRefundNo: "MOCK" + rf.RefundNo, Raw: `{"mock":true}`}, nil
}
