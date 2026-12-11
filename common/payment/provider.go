package payment

import (
	"context"
	"net/http"
	"time"
)

// 渠道名。接入真实渠道时，Provider.Name() 用这里的值。
const (
	ChannelWechat = "wechat"
	ChannelAlipay = "alipay"
	MockChannel   = "mock"
)

// Provider 是一个支付渠道（微信支付、支付宝……）。实现要点：
//   - 商户号、证书、密钥只从环境变量读取，不进代码库和数据库；
//   - ParseNotify 必须验签，验签失败返回错误；不要相信回调里除签名保护外的任何内容；
//   - 所有方法都要能安全重试（渠道接口按商户单号 / 退款单号幂等）。
type Provider interface {
	// Name 是渠道名，例如 "wechat"。
	Name() string
	// Prepay 向渠道下单，返回客户端拉起支付需要的参数（支付链接、小程序 requestPayment 参数等）。
	Prepay(ctx context.Context, o Order) (PrepayResult, error)
	// ParseNotify 解析并验证渠道发来的支付结果通知。
	ParseNotify(r *http.Request) (Notify, error)
	// AckNotify 按渠道要求的格式应答通知；err 为 nil 表示处理成功，否则渠道会重发。
	AckNotify(w http.ResponseWriter, err error)
	// Query 主动查询订单在渠道的支付状态（回调丢失时用来补单）。
	Query(ctx context.Context, o Order) (QueryResult, error)
	// Refund 退款 rf.AmountCents（可能小于订单金额 o.AmountCents，即部分退款；一个订单可以退多次，
	// 每次 rf.RefundNo 不同）。Done 为 true 表示已退款成功；false 表示渠道受理、结果稍后通知。
	Refund(ctx context.Context, o Order, rf Refund) (RefundResult, error)
}

// PrepayResult 原样返回给客户端。
type PrepayResult struct {
	Channel string         `json:"channel"`
	Params  map[string]any `json:"params"`
}

// Notify 是验签后的支付成功通知。
type Notify struct {
	OrderNo     string
	TradeNo     string // 渠道交易号
	AmountCents int64  // 实际支付金额，必须和订单金额一致
	PaidAt      time.Time
	Raw         string // 原文，记入流水
}

type QueryResult struct {
	Paid        bool
	TradeNo     string
	AmountCents int64
	PaidAt      time.Time
	Raw         string
}

type RefundResult struct {
	Done            bool
	ChannelRefundNo string
	Raw             string
}
