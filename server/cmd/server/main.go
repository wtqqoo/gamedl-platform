// 游戏交易平台的 HTTP 服务。
//
// 环境变量：
//
//	DATABASE_DSN              MySQL 8，例如 user:pass@tcp(127.0.0.1:3306)/gameplatform（parseTime、multiStatements 会自动打开）
//	JWT_SECRET                至少 32 字节
//	ADDR                      监听地址，默认 :8080
//	REDIS_ADDR                可选；设置后登录、短信限流改用 Redis，多实例共享计数
//	DEV_MODE                  设为 1 时启用模拟短信（验证码打在日志里）和模拟支付，只能用于开发环境
//	CREDENTIAL_KEY            64 位十六进制（32 字节），加密买家交给打手的游戏账号
//	BOOTSTRAP_ADMIN_PHONE     可选；启动时如果该手机号还没有账号，就建一个平台管理员
//	BOOTSTRAP_ADMIN_PASSWORD  与上一项一起使用
//	DEV_SEED                  设为 1 时（只在 DEV_MODE 下）创建演示数据，见 seed.go
//	TRUSTED_PROXIES           可选；信任哪些反向代理传来的 X-Forwarded-For（逗号分隔的 IP 或网段），默认本机和内网地址
//
// 图片存储（前端直传）：设置 OSS_BUCKET 就用阿里云 OSS，否则（只允许 DEV_MODE）存本地目录。
//
//	OSS_BUCKET、OSS_ENDPOINT（如 oss-cn-hangzhou.aliyuncs.com）、OSS_ACCESS_KEY_ID、OSS_ACCESS_KEY_SECRET
//	OSS_PUBLIC_BASE_URL       可选；配了 CDN 时填 CDN 地址
//	UPLOAD_DIR                本地存储目录，默认 ./data/uploads
//	PUBLIC_BASE_URL           本服务对外地址，本地存储用来拼图片地址，默认 http://localhost:8080
//	BUYER_BASE_URL            可选；买家网页地址，后台的店铺分享链接和二维码用，默认同 PUBLIC_BASE_URL（部署时就是买家域名）
//
// 支付渠道（微信支付、支付宝）和短信（阿里云）的环境变量见 channels.go，告警的见 ops.go。
// `server healthcheck` 请求本机 /healthz，给容器健康检查用。
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"

	"common/captcha"
	"common/identity"
	"common/payment"
	"common/ratelimit"
	"common/storage"
	"common/wechatmp"
	"gameplatform/internal/audit"
	"gameplatform/internal/boost"
	"gameplatform/internal/ledger"
	"gameplatform/internal/market"
	"gameplatform/internal/media"
	"gameplatform/internal/notify"
	"gameplatform/internal/ops"
	"gameplatform/internal/tenantpush"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	dev := os.Getenv("DEV_MODE") == "1"
	db, err := openDB(os.Getenv("DATABASE_DSN"))
	if err != nil {
		return err
	}
	defer db.Close()
	for _, mig := range []func(*sql.DB) error{identity.Migrate, payment.Migrate, wechatmp.Migrate, market.Migrate, notify.Migrate, tenantpush.Migrate, audit.Migrate, ledger.Migrate, boost.Migrate} {
		if err := mig(db); err != nil {
			return err
		}
	}

	// identity、payment 和业务模块互相回调，业务模块先声明、稍后赋值。
	var (
		mk  *market.Module
		bst *boost.Module
		mp  *wechatmp.Module // 没配置公众号时为 nil
	)
	idCfg := identity.Config{
		DB:          db,
		JWTSecret:   os.Getenv("JWT_SECRET"),
		Roles:       []identity.Role{"user", market.PlatformAdmin},
		AllowSignup: true,
		SignupRole:  "user",
		// 平台管理员能批准打款、裁定纠纷：密码登录后还要输入发到本人手机的验证码
		SecondFactor: func(u identity.User) bool { return u.Role == market.PlatformAdmin },
		// 注销账号：店主、平台管理员、还有进行中代练的不能注销；注销后清理商家成员、打手身份和游戏账号密码
		DeleteAccountCheck: func(ctx context.Context, tx *sql.Tx, u identity.User) error {
			if err := mk.AccountDeletionCheck(ctx, tx, u); err != nil {
				return err
			}
			return bst.AccountDeletionCheck(ctx, tx, u)
		},
		OnAccountDeleted: func(ctx context.Context, tx *sql.Tx, u identity.User) error {
			if err := mk.OnAccountDeleted(ctx, tx, u); err != nil {
				return err
			}
			if mp != nil {
				if err := mp.OnAccountDeleted(ctx, tx, u); err != nil {
					return err
				}
			}
			return bst.OnAccountDeleted(ctx, tx, u)
		},
	}
	if idCfg.SMS, err = newSMS(dev); err != nil {
		return err
	}
	devSMS, _ := idCfg.SMS.(*identity.MockSMS) // 开发模式的模拟短信，端到端测试从这里读验证码
	// 发短信前要先过图形验证码，防止被脚本刷短信。开发模式下也开着，和线上行为一致。
	capCfg := captcha.Config{Limit: ratelimit.New(3*time.Second, 20).Allow}
	var uploadLimit ratelimit.Limiter // 为 nil 时 media 用进程内的默认限流
	var rdb *redis.Client
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: addr})
		defer rdb.Close()
		idCfg.LoginLimiter = ratelimit.NewRedis(ratelimit.RedisConfig{Client: rdb, Prefix: "rl:login", Every: 6 * time.Second, Burst: 5, FailOpen: true})
		idCfg.LoginAccountLimiter = ratelimit.NewRedis(ratelimit.RedisConfig{Client: rdb, Prefix: "rl:login:account", Every: 30 * time.Second, Burst: 10, FailOpen: true})
		uploadLimit = ratelimit.NewRedis(ratelimit.RedisConfig{Client: rdb, Prefix: "rl:upload", Every: 2 * time.Second, Burst: 30, FailOpen: true})
		idCfg.SMSPhoneLimiter = ratelimit.NewRedis(ratelimit.RedisConfig{Client: rdb, Prefix: "rl:sms:phone", Every: time.Minute, Burst: 1})
		idCfg.SMSIPLimiter = ratelimit.NewRedis(ratelimit.RedisConfig{Client: rdb, Prefix: "rl:sms:ip", Every: time.Minute, Burst: 10})
		capCfg.Store = captcha.NewRedisStore(rdb, "captcha:")
		capLimit := ratelimit.NewRedis(ratelimit.RedisConfig{Client: rdb, Prefix: "rl:captcha", Every: 3 * time.Second, Burst: 20, FailOpen: true})
		capCfg.Limit = func(ip string) bool { return ratelimit.Allow(capLimit, ip) }
	} else if !dev {
		slog.Warn("REDIS_ADDR not set: captcha answers and rate limits live in process memory, only run one instance")
	}
	imgCaptcha := captcha.New(capCfg)
	idCfg.CaptchaVerifier = imgCaptcha.Verify
	accounts, err := identity.New(idCfg)
	if err != nil {
		return err
	}
	if err := bootstrapAdmin(accounts); err != nil {
		return err
	}

	credKey, err := hex.DecodeString(os.Getenv("CREDENTIAL_KEY"))
	if err != nil || len(credKey) != 32 {
		return errors.New("CREDENTIAL_KEY must be 64 hex characters")
	}
	uploader, localUploads, err := newUploader(dev, subkey(os.Getenv("JWT_SECRET"), "local-upload"))
	if err != nil {
		return err
	}
	med, err := media.New(media.Config{Identity: accounts, Uploader: uploader, Limiter: uploadLimit})
	if err != nil {
		return err
	}
	// payment 和 boost 互相引用（支付成功要回调代练），所以 OnPaid 先引用一个稍后赋值的变量。
	providers, payouts, err := newPaymentProviders()
	if err != nil {
		return err
	}
	if len(providers) == 0 && !dev {
		return errors.New("no payment channel configured: set WECHATPAY_* or ALIPAY_* (or DEV_MODE=1 for development)")
	}
	if dev && len(payouts) == 0 {
		// 开发模式：后台的自动打款立即成功
		payouts[ledger.PayeeAlipay] = mockPayout{}
		payouts[ledger.PayeeBank] = mockPayout{}
	}
	if mp, err = newWechatMP(db, accounts); err != nil {
		return err
	}
	var openID func(ctx context.Context, userID uint64, channel string) (string, error)
	if mp != nil {
		openID = mp.OpenID
	}
	pay, err := payment.New(payment.Config{
		OpenID:     openID,
		DB:         db,
		Identity:   accounts,
		Providers:  providers,
		EnableMock: dev,
		OnPaid: func(ctx context.Context, tx *sql.Tx, o payment.Order) error {
			return bst.OnPaid(ctx, tx, o)
		},
		OnRefundFinished: func(ctx context.Context, tx *sql.Tx, o payment.Order, rf payment.Refund) error {
			return bst.OnRefundFinished(ctx, tx, o, rf)
		},
		AdminRefundCheck: func(ctx context.Context, o payment.Order) error {
			return bst.GuardAdminRefund(ctx, o)
		},
		AdminScope: func(p identity.Principal) payment.Scope {
			if p.Role == market.PlatformAdmin {
				return payment.ScopePlatform
			}
			return payment.ScopeNone // 租户看自己的订单走 /console/tenants/:tid/orders
		},
	})
	if err != nil {
		return err
	}
	mk, err = market.New(market.Config{DB: db, Identity: accounts, Payment: pay,
		BuyerBaseURL: strings.TrimSuffix(cmp.Or(os.Getenv("BUYER_BASE_URL"), os.Getenv("PUBLIC_BASE_URL")), "/")})
	if err != nil {
		return err
	}
	ntf, err := notify.New(notify.Config{DB: db, Identity: accounts})
	if err != nil {
		return err
	}
	push, err := tenantpush.New(tenantpush.Config{DB: db, Market: mk})
	if err != nil {
		return err
	}
	led, err := ledger.New(ledger.Config{DB: db, Identity: accounts, Market: mk, Notify: ntf, Payouts: payouts})
	if err != nil {
		return err
	}
	if bst, err = boost.New(boost.Config{DB: db, Identity: accounts, Payment: pay, Market: mk, Ledger: led, Media: med, Notify: ntf, Push: push, CredentialKey: credKey}); err != nil {
		return err
	}

	if dev && os.Getenv("DEV_SEED") == "1" {
		if err := seedDemo(context.Background(), accounts, mk, bst); err != nil {
			return fmt.Errorf("seed demo data: %w", err)
		}
	}
	if !dev {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	if err := r.SetTrustedProxies(trustedProxies()); err != nil {
		return fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	errs := &ops.ErrorCounter{}
	monitor, err := newMonitor(db, errs)
	if err != nil {
		return err
	}
	// 访问日志放在 Recovery 外面，panic 变成的 500 也会记录和计数
	r.Use(accessLog(errs), gin.Recovery(), limitBody())
	r.GET("/healthz", health(db, rdb))
	au, err := audit.New(audit.Config{DB: db, Identity: accounts, Market: mk, Prefix: "/api/v1"})
	if err != nil {
		return err
	}
	api := r.Group("/api/v1")
	// 操作日志要在各模块挂路由之前加上
	api.Use(au.Middleware())
	accounts.RegisterRoutes(api)
	imgCaptcha.RegisterRoutes(api)
	if localUploads != nil {
		localUploads.RegisterRoutes(api)
	}
	if dev && devSMS != nil {
		registerDevRoutes(api, devSMS)
	}
	med.RegisterRoutes(api)
	ntf.RegisterRoutes(api)
	pay.RegisterRoutes(api)
	if mp != nil {
		mp.RegisterRoutes(api)
	}
	mk.RegisterRoutes(api)
	led.RegisterRoutes(api)
	bst.RegisterRoutes(api)
	push.RegisterRoutes(api)
	au.RegisterRoutes(api)

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	// 写超时要比提现打款调渠道的 30 秒长
	srv := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go bst.Service().RunSweeper(ctx, time.Minute)
	go runPaymentSync(ctx, pay, led, time.Minute)
	go monitor.Run(ctx, alertEvery)
	go push.Run(ctx, 5*time.Second)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	slog.Info("listening", "addr", addr, "dev", dev)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// runPaymentSync 每分钟向渠道补查支付结果（通知丢失时）、处理中的退款和提现打款结果。
func runPaymentSync(ctx context.Context, pay *payment.Module, led *ledger.Module, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			svc := pay.Service()
			if n, err := svc.SyncPending(ctx); err != nil {
				slog.Error("payment: sync pending", "err", err)
			} else if n > 0 {
				slog.Info("payment: sync pending", "paid", n)
			}
			if n, err := svc.SyncRefunds(ctx); err != nil {
				slog.Error("payment: sync refunds", "err", err)
			} else if n > 0 {
				slog.Info("payment: sync refunds", "finished", n)
			}
			if n, err := led.Service().SyncPayouts(ctx, time.Minute); err != nil {
				slog.Error("ledger: sync payouts", "err", err)
			} else if n > 0 {
				slog.Info("ledger: sync payouts", "finished", n)
			}
		}
	}
}

// newUploader 配置图片直传：有 OSS 配置用 OSS，否则在开发模式下用本地目录（返回的 LocalUploader 需要挂路由）。
func newUploader(dev bool, secret string) (storage.Uploader, *storage.LocalUploader, error) {
	if bucket := os.Getenv("OSS_BUCKET"); bucket != "" {
		up, err := storage.NewOSS(storage.OSSConfig{
			Bucket: bucket, Endpoint: os.Getenv("OSS_ENDPOINT"), PublicBaseURL: os.Getenv("OSS_PUBLIC_BASE_URL"),
			AccessKeyID: os.Getenv("OSS_ACCESS_KEY_ID"), AccessKeySecret: os.Getenv("OSS_ACCESS_KEY_SECRET"),
		})
		return up, nil, err
	}
	if !dev {
		return nil, nil, errors.New("OSS_BUCKET is required outside DEV_MODE")
	}
	dir := cmp.Or(os.Getenv("UPLOAD_DIR"), "./data/uploads")
	files, err := storage.NewLocal(dir)
	if err != nil {
		return nil, nil, err
	}
	key := sha256.Sum256([]byte("local-uploads:" + secret))
	base := strings.TrimSuffix(cmp.Or(os.Getenv("PUBLIC_BASE_URL"), "http://localhost:8080"), "/") + "/api/v1"
	up, err := storage.NewLocalUploader(files, base, key[:])
	return up, up, err
}

func openDB(dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, errors.New("DATABASE_DSN is required")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	cfg.ParseTime, cfg.MultiStatements = true, true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	return db, db.Ping()
}

// bootstrapAdmin 在第一次部署时建平台管理员。账号已存在时什么都不做。
func bootstrapAdmin(accounts *identity.Module) error {
	phone, pw := os.Getenv("BOOTSTRAP_ADMIN_PHONE"), os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")
	if phone == "" {
		return nil
	}
	ctx := context.Background()
	svc := accounts.Service()
	if _, err := svc.FindUserByPhone(ctx, phone); err == nil {
		return nil
	} else if !errors.Is(err, identity.ErrNotFound) {
		return err
	}
	_, err := svc.CreateUser(ctx, identity.NewUser{Role: market.PlatformAdmin, Username: "admin", Password: pw, Phone: phone, DisplayName: "平台管理员"})
	if err == nil {
		slog.Info("bootstrap: platform admin created", "phone", phone)
	}
	return err
}
