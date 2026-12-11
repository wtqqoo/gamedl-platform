// Package payment 是通用的支付模块：商品目录、订单、支付流水和退款。
//
// 支付渠道通过 Provider 接口接入。目前只有 MockProvider（开发用，点“模拟支付”即视为支付成功）；
// 接入微信支付、支付宝时实现 Provider 并放进 Config.Providers 即可，订单和流水逻辑不用改。
//
// 约定：
//   - 金额一律是“分”（int64），价格只取服务端商品目录或服务端代码算出的金额（CreateCustomOrder），
//     绝不信任客户端传来的金额；
//   - 支付结果只认渠道回调（ParseNotify 验签后）或渠道查询（Query），客户端说“付了”不算；
//   - 标记已支付是幂等的：重复回调不会重复发货，金额不符直接拒绝；
//   - 账号、租户和登录沿用 common/identity：订单属于用户，也记录用户所在租户。
package payment

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"time"

	"common/identity"
)

// 订单状态
const (
	StatusPending  = "pending"  // 待支付
	StatusPaid     = "paid"     // 已支付
	StatusClosed   = "closed"   // 已关闭（用户取消或超时未付）
	StatusRefunded = "refunded" // 已全部退款

	StatusPartiallyRefunded = "partially_refunded" // 已部分退款
)

// 退款状态
const (
	RefundProcessing = "processing"
	RefundSuccess    = "success"
	RefundFailed     = "failed"
)

var (
	ErrNotFound           = errors.New("payment: not found")
	ErrDuplicate          = errors.New("payment: already exists")
	ErrProductUnavailable = errors.New("payment: product unavailable")
	ErrOrderNotPending    = errors.New("payment: order is not pending")
	ErrOrderExpired       = errors.New("payment: order expired")
	ErrNotPaid            = errors.New("payment: order is not paid")
	ErrChannelUnavailable = errors.New("payment: channel unavailable")
	ErrAmountMismatch     = errors.New("payment: amount mismatch")
	ErrTradeNoConflict    = errors.New("payment: order already paid with another trade no")
	ErrRefundInProgress   = errors.New("payment: refund already in progress or done")
	ErrInvalidProduct     = errors.New("payment: invalid product")
	ErrTenantNotFound     = errors.New("payment: tenant not found")
	ErrInvalidOrder       = errors.New("payment: invalid order")
	ErrRefundExceeds      = errors.New("payment: refund exceeds refundable amount")
)

// Refusal is an application policy decision with a stable client-facing code.
type Refusal struct {
	Status  int
	Code    int
	Message string
}

func (r Refusal) Error() string { return r.Message }

// Scope 是管理接口的数据范围。
type Scope int

const (
	ScopeNone     Scope = iota // 不能访问管理接口
	ScopeTenant                // 只能查看本租户的订单（例如租户管理员）
	ScopePlatform              // 查看全部订单、退款、管理商品（例如超级管理员）
)

type Config struct {
	DB *sql.DB
	// Identity 提供登录校验（Authenticate）和当前用户（PrincipalFrom）。
	Identity *identity.Module

	// Providers 是启用的支付渠道，按 Name() 区分。
	Providers []Provider
	// EnableMock 启用模拟支付渠道和 POST /pay/mock/:no/confirm。只能在开发、演示环境打开。
	EnableMock bool

	// AdminScope 决定当前用户能看哪些订单、能否退款和管理商品；nil 表示谁都不能访问管理接口。
	AdminScope func(p identity.Principal) Scope
	// CanBuy 决定当前用户能否下单；nil 表示所有登录用户都可以。
	CanBuy func(p identity.Principal) bool

	// OnPaid 在订单第一次变成“已支付”时调用，和改订单状态在同一个事务里：
	// 返回错误会回滚（订单保持待支付，渠道稍后会重发回调），所以发放权益应该写在这里，并且要幂等。
	OnPaid func(ctx context.Context, tx *sql.Tx, o Order) error

	// AdminRefundCheck 在管理接口直接退款前调用，返回错误就拒绝（409，错误信息返回给前端）。
	// 由业务模块自己管理退款和结算的订单（例如有托管资金的交易）用它挡住后台直接退款，避免两边账对不上。
	// nil 表示不限制。适用于管理接口和 Service.Refund / RefundOrder；已审批的业务退款使用 RefundBusinessOrder。
	AdminRefundCheck func(ctx context.Context, o Order) error

	// OnRefundFinished 在异步退款（发起时渠道只是受理）有了结果时调用，rf.Status 是 success 或 failed，
	// 和改退款单在同一个事务里，返回错误会回滚、下次再查。同步得到结果的退款不会调用，由发起方自己处理。
	OnRefundFinished func(ctx context.Context, tx *sql.Tx, o Order, rf Refund) error

	// OnClosed releases business reservations inside the transaction that closes an order.
	OnClosed func(context.Context, *sql.Tx, uint64) error
	// SyncClosed permits late-payment reconciliation for eligible closed orders.
	SyncClosed func(Order) bool
	// CheckPrepay applies business-specific eligibility before issuing channel parameters.
	CheckPrepay func(context.Context, identity.Principal, Order, string) error
	// OpenID 返回用户在 channel（目前只有微信）下的 OpenID，没有时返回空字符串。
	// 微信内网页支付（scene=jsapi）用它；为 nil 时 jsapi 场景不可用。可以直接用 wechatmp.Module.OpenID。
	OpenID   func(ctx context.Context, userID uint64, channel string) (string, error)
	OrderTTL time.Duration    // 待支付订单多久后自动关闭，默认 30 分钟
	Now      func() time.Time // 默认 time.Now，测试可替换
}

type Module struct {
	cfg       Config
	providers map[string]Provider
	mock      *MockProvider
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, errors.New("payment: DB is required")
	}
	if cfg.Identity == nil {
		return nil, errors.New("payment: Identity is required")
	}
	if cfg.OrderTTL == 0 {
		cfg.OrderTTL = 30 * time.Minute
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	m := &Module{cfg: cfg, providers: map[string]Provider{}}
	for _, p := range cfg.Providers {
		if _, dup := m.providers[p.Name()]; dup {
			return nil, fmt.Errorf("payment: duplicate provider %q", p.Name())
		}
		m.providers[p.Name()] = p
	}
	if cfg.EnableMock {
		if _, ok := m.providers[MockChannel]; !ok {
			m.mock = NewMockProvider(nil)
			m.providers[MockChannel] = m.mock
		} else if mp, ok := m.providers[MockChannel].(*MockProvider); ok {
			m.mock = mp
		}
	}
	return m, nil
}

// Service 返回使用模块数据库连接的服务。
func (m *Module) Service() *Service { return &Service{db: m.cfg.DB, m: m} }

// Channels 返回已启用的支付渠道名。
func (m *Module) Channels() []string {
	out := []string{}
	for _, name := range []string{ChannelWechat, ChannelAlipay, MockChannel} {
		if _, ok := m.providers[name]; ok {
			out = append(out, name)
		}
	}
	for name := range m.providers {
		if name != ChannelWechat && name != ChannelAlipay && name != MockChannel {
			out = append(out, name)
		}
	}
	return out
}

// Provider 按渠道名取支付渠道。
func (m *Module) Provider(channel string) (Provider, bool) {
	p, ok := m.providers[channel]
	return p, ok
}

func (m *Module) now() time.Time { return m.cfg.Now().UTC() }

// ---------- 数据类型 ----------

type Product struct {
	ID          uint64    `json:"id"`
	TenantID    uint64    `json:"tenant_id"` // 0 表示全平台
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
}

type Order struct {
	ID             uint64     `json:"id"`
	OrderNo        string     `json:"order_no"`
	TenantID       uint64     `json:"tenant_id"`
	UserID         uint64     `json:"user_id"`
	ProductID      uint64     `json:"product_id"` // 0 表示业务自定价订单（CreateCustomOrder）
	Title          string     `json:"title"`
	AmountCents    int64      `json:"amount_cents"`
	RefundedCents  int64      `json:"refunded_cents"` // 已成功退款的累计金额
	Currency       string     `json:"currency"`
	Status         string     `json:"status"`
	Channel        string     `json:"channel"`
	ChannelTradeNo string     `json:"channel_trade_no"`
	PaidAt         *time.Time `json:"paid_at"`
	ClosedAt       *time.Time `json:"closed_at"`
	RefundedAt     *time.Time `json:"refunded_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
	CreatedAt      time.Time  `json:"created_at"`
	Metadata       []byte     `json:"-"`

	// 以下字段来自关联查询，方便列表展示。
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	TenantName  string `json:"tenant_name"`
}

type Event struct {
	ID        uint64    `json:"id"`
	Type      string    `json:"type"`
	Channel   string    `json:"channel"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

type Refund struct {
	ID              uint64     `json:"id"`
	RefundNo        string     `json:"refund_no"`
	OrderID         uint64     `json:"order_id"`
	AmountCents     int64      `json:"amount_cents"`
	Reason          string     `json:"reason"`
	Status          string     `json:"status"`
	ChannelRefundNo string     `json:"channel_refund_no"`
	OperatorID      uint64     `json:"operator_id"`
	CreatedAt       time.Time  `json:"created_at"`
	FinishedAt      *time.Time `json:"finished_at"`
}

// ---------- 单号 ----------

var cst = time.FixedZone("CST", 8*3600)

// newNo 生成便于人工核对的单号：前缀 + 北京时间 yyyyMMddHHmmss + 6 位随机数，例如 20261014153000123456。
func newNo(prefix string, now time.Time) string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%s%s%06d", prefix, now.In(cst).Format("20060102150405"), n.Int64())
}
