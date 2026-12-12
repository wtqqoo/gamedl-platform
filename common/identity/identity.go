package identity

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"time"

	"common/ratelimit"
	"github.com/redis/go-redis/v9"
)

type Config struct {
	DB        *sql.DB
	JWTSecret string // 至少 32 字节

	// Roles 是允许的全部角色。
	Roles []Role
	// MultiTenant 为 true 时账号属于某个租户，登录要带 tenant_code；
	// 为 false 时所有账号都不属于租户，登录不需要 tenant_code。
	MultiTenant bool
	// PlatformRole 仅多租户时有效：不属于任何租户的平台管理员角色，登录时 tenant_code 留空。
	PlatformRole   Role
	PersonalRole   Role
	RequireSession bool
	// TenantLabel 是租户在提示语里的叫法，默认“机构”，例如“学校”“商家”。
	TenantLabel string
	// GlobalLogin 仅多租户时有效：允许不填 tenant_code 登录，按手机号、邮箱或账号在所有租户里查找
	// （账号在多个租户重名时，用密码区分；仍分不开就提示改用手机号或邮箱）。
	GlobalLogin bool

	AccessTTL  time.Duration // 默认 15 分钟
	RefreshTTL time.Duration // 默认 30 天
	Issuer     string        // JWT issuer，默认 "identity"

	// LoginLimiter 按客户端 IP 限制登录次数；nil 时默认每 6 秒恢复 1 次、最多连续 5 次。
	LoginLimiter ratelimit.Limiter
	// LoginAccountLimiter 按登录账号（用户名、手机号或邮箱）限制登录次数，防止换 IP 猜同一个账号的密码；
	// nil 时默认每 30 秒恢复 1 次、最多连续 10 次。被限制的账号仍然可以用短信验证码登录。
	LoginAccountLimiter ratelimit.Limiter
	// DisableRateLimit 关闭登录、发送验证码的限流（仅测试用）。
	DisableRateLimit bool

	// ---------- 短信验证码（可选） ----------

	// SMS 是短信渠道；为 nil 时不挂载验证码相关接口。开发环境可用 NewMockSMS()。
	SMS SMSSender
	// CaptchaVerifier 在发送验证码前校验人机验证（滑块、图形验证码等）的结果；
	// nil 表示不校验，只能用于开发环境，否则会被刷短信。
	CaptchaVerifier func(ctx context.Context, token, clientIP string) error
	// SecondFactor 返回 true 的用户（例如平台管理员）用密码登录后还要输入发到本人手机的验证码，
	// 并且不能只用验证码登录。需要配置 SMS。nil 表示都不需要。
	SecondFactor func(u User) bool
	// AllowSignup 开放自助注册：POST /auth/register，以及验证码登录时新手机号自动建号。
	// 需要 SMS，且只支持单租户模式（多租户时不知道新账号该属于哪个租户）。
	AllowSignup bool
	// SignupRole 是自助注册账号的角色，必须在 Roles 里。
	SignupRole Role

	SMSCodeTTL time.Duration // 验证码有效期，默认 5 分钟
	// SMSPhoneLimiter 按手机号限制发送频率；nil 时默认每 60 秒 1 次。
	SMSPhoneLimiter ratelimit.Limiter
	// SMSIPLimiter 按客户端 IP 限制发送频率；nil 时默认每分钟恢复 1 次、最多连续 10 次。
	SMSIPLimiter ratelimit.Limiter
	// SMSDailyLimit 是同一手机号 24 小时内最多发送多少条（按数据库计数，多实例也有效），默认 10。
	SMSDailyLimit int

	// ---------- 注销账号（可选） ----------

	// DeleteAccountCheck 在注销的事务里调用，返回 DeletionBlocked(...) 拦住注销（例如还有进行中的订单）。
	DeleteAccountCheck func(ctx context.Context, tx *sql.Tx, u User) error
	// OnAccountDeleted 在注销的同一事务里、账号匿名化之后调用，业务清理自己保存的个人信息。
	OnAccountDeleted func(ctx context.Context, tx *sql.Tx, u User) error
}

type Module struct {
	closedSessions redis.Cmdable
	cfg            Config
	tok            *tokens
	login          ratelimit.Limiter
	loginAccount   ratelimit.Limiter
	smsIP          ratelimit.Limiter
	smsUser        ratelimit.Limiter
	tenant         bool
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, errors.New("identity: DB is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return nil, errors.New("identity: JWT secret must be at least 32 bytes")
	}
	if len(cfg.Roles) == 0 {
		return nil, errors.New("identity: Roles is required")
	}
	if cfg.PlatformRole != "" && (!cfg.MultiTenant || !slices.Contains(cfg.Roles, cfg.PlatformRole)) {
		return nil, errors.New("identity: PlatformRole requires MultiTenant and must be in Roles")
	}
	if cfg.AllowSignup {
		switch {
		case cfg.SMS == nil:
			return nil, errors.New("identity: AllowSignup requires SMS")
		case cfg.MultiTenant:
			return nil, errors.New("identity: AllowSignup is only supported in single-tenant mode")
		case !slices.Contains(cfg.Roles, cfg.SignupRole):
			return nil, errors.New("identity: SignupRole must be in Roles")
		}
	}
	if cfg.SecondFactor != nil && cfg.SMS == nil {
		return nil, errors.New("identity: SecondFactor requires SMS")
	}
	if cfg.SMS != nil && cfg.CaptchaVerifier == nil {
		slog.Warn("identity: SMS enabled without CaptchaVerifier; only acceptable in development")
	}
	if cfg.SMSCodeTTL == 0 {
		cfg.SMSCodeTTL = 5 * time.Minute
	}
	if cfg.SMSDailyLimit == 0 {
		cfg.SMSDailyLimit = 10
	}
	if cfg.AccessTTL == 0 {
		cfg.AccessTTL = 15 * time.Minute
	}
	if cfg.RefreshTTL == 0 {
		cfg.RefreshTTL = 30 * 24 * time.Hour
	}
	if cfg.TenantLabel == "" {
		cfg.TenantLabel = "机构"
	}
	if cfg.Issuer == "" {
		cfg.Issuer = "identity"
	}
	m := &Module{
		cfg:          cfg,
		tok:          &tokens{secret: []byte(cfg.JWTSecret), issuer: cfg.Issuer, accessTTL: cfg.AccessTTL, now: time.Now},
		login:        cfg.LoginLimiter,
		loginAccount: cfg.LoginAccountLimiter,
		tenant:       cfg.MultiTenant,
	}
	if !cfg.DisableRateLimit {
		if m.login == nil {
			m.login = ratelimit.New(6*time.Second, 5)
		}
		if m.loginAccount == nil {
			m.loginAccount = ratelimit.New(30*time.Second, 10)
		}
		m.smsUser, m.smsIP = cfg.SMSPhoneLimiter, cfg.SMSIPLimiter
		if m.smsUser == nil {
			m.smsUser = ratelimit.New(time.Minute, 1)
		}
		if m.smsIP == nil {
			m.smsIP = ratelimit.New(time.Minute, 10)
		}
	} else {
		m.login = nil
	}
	return m, nil
}

// Service 返回使用模块数据库连接的服务。
func (m *Module) Service() *Service { return &Service{db: m.cfg.DB, m: m} }

// ServiceTx 返回在业务事务里执行的服务，例如“批量建账号并加入班级”放在同一个事务里。
func (m *Module) ServiceTx(tx *sql.Tx) *Service { return &Service{db: tx, m: m} }

// ParseAccessToken 校验访问令牌。一般用 Authenticate 中间件即可，WebSocket 等场景可以直接调用。
func (m *Module) ParseAccessToken(token string) (Principal, error) { return m.tok.parseAccess(token) }

func (m *Module) checkRoleTenant(role Role, tenantID uint64) error {
	if !slices.Contains(m.cfg.Roles, role) {
		return ErrInvalidRole
	}
	if !m.tenant && tenantID != 0 {
		return errors.New("identity: tenant not allowed in single-tenant mode")
	}
	if m.tenant {
		isPlatform := (role == m.cfg.PlatformRole || role == m.cfg.PersonalRole) && role != ""
		if isPlatform && tenantID != 0 {
			return errors.New("identity: platform role cannot belong to a tenant")
		}
		if !isPlatform && tenantID == 0 {
			return errors.New("identity: tenant is required")
		}
	}
	return nil
}
