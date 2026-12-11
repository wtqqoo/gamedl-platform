package payment

import (
	"context"
	"errors"
	"net/http"
	"strings"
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
	// 每次 rf.RefundNo 不同）。Done 为 true 表示已退款成功；false 表示渠道受理、结果稍后查询。
	// 结果不明（网络超时、渠道 5xx）时也要返回 Done=false 且 err=nil：退款单保持处理中，
	// 由 Service.SyncRefunds 用 RefundQuerier 查清楚。只有渠道明确拒绝时才返回错误，
	// 否则可能出现渠道已经退了、本地却记成失败的情况。
	Refund(ctx context.Context, o Order, rf Refund) (RefundResult, error)
}

// 发起支付的场景。同一个渠道在不同端的拉起方式不同。
const (
	SceneApp   = "app"   // App 内拉起微信、支付宝 App 支付
	SceneH5    = "h5"    // 手机浏览器（微信外）：微信 H5 支付、支付宝手机网站支付
	ScenePC    = "pc"    // 电脑浏览器：微信扫码（Native）、支付宝电脑网站支付
	SceneJSAPI = "jsapi" // 微信内网页或小程序，需要 OpenID
)

// ValidScene 判断场景名是否有效；空字符串表示渠道默认场景。
func ValidScene(s string) bool {
	switch s {
	case "", SceneApp, SceneH5, ScenePC, SceneJSAPI:
		return true
	}
	return false
}

// PrepayOptions 是发起支付时和端有关的参数。
type PrepayOptions struct {
	Scene    string
	ClientIP string // 用户的 IP，微信 H5 支付必填
	OpenID   string // 微信 JSAPI 支付必填，由服务端通过网页授权取得，不能直接信任客户端
	// ReturnPath 是支付完成后浏览器回到的站内路径（以 / 开头），渠道实现拼上自己配置的网站地址。
	// 不接受完整网址，避免被利用跳转到外站。
	ReturnPath string
}

// ScenePrepayer 是支持多场景的渠道。实现了它的渠道，Service.PayWith 会调用 PrepayWith 而不是 Prepay。
type ScenePrepayer interface {
	PrepayWith(ctx context.Context, o Order, opt PrepayOptions) (PrepayResult, error)
}

// RefundQuerier 是能查询退款结果的渠道。Service.SyncRefunds 用它处理“处理中”的退款单：
// 返回 Done 表示已退款成功，Failed 表示确定失败（包括渠道查不到这笔退款），两者都不是表示仍在处理。
type RefundQuerier interface {
	QueryRefund(ctx context.Context, o Order, rf Refund) (RefundResult, error)
}

var (
	// ErrNotifyIgnored 由 ParseNotify 返回，表示通知验签通过，但不是支付成功（例如支付宝的交易关闭通知）：
	// 应答成功、不改订单。
	ErrNotifyIgnored = errors.New("payment: notify ignored")
	// ErrSceneUnsupported 表示渠道不支持这个场景，或者渠道没有配置这个场景需要的参数。
	ErrSceneUnsupported = errors.New("payment: scene unsupported")
)

// ValidReturnPath 判断支付完成后的回跳路径是否是站内路径。
func ValidReturnPath(p string) bool {
	return p == "" || (strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") && !strings.ContainsAny(p, "\\\r\n") && len(p) <= 256)
}

// ChannelExpireAt 是告诉渠道的支付截止时间：比订单过期早 1 分钟，
// 留出时间让支付通知在订单被自动关闭前到达。
func ChannelExpireAt(o Order) time.Time {
	t := o.ExpiresAt.Add(-time.Minute)
	if time.Until(t) < time.Minute {
		return o.ExpiresAt
	}
	return t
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
	Failed          bool // 只用于 RefundQuerier：退款确定失败
	ChannelRefundNo string
	Raw             string
}
