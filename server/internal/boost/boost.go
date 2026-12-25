// Package boost 是代练业务：店铺发布代练商品（按段位分段定价），买家下单、付款，生成代练订单。
// 陪玩（按小时计价）和租号（按小时计价加押金）共用同一套商品、订单和流转，用 kind 区分，差别见 companion.go 和 rental.go。
// 账号买卖（一口价卖出一个账号）也一样，见 sale.go。
//
// 资金走 common/payment：下单时用 CreateCustomOrder 建一笔归属卖方租户的支付订单，
// 支付成功时 payment 在同一事务里回调 OnPaid，把代练订单从“待支付”改成“待接单”，钱记进租户的冻结中。
// 订单完成时按下单时的抽佣快照分账（见 settle.go）。
package boost

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"common/identity"
	"common/payment"
	"gameplatform/internal/ledger"
	"gameplatform/internal/market"
	"gameplatform/internal/media"
	"gameplatform/internal/notify"
	"gameplatform/internal/tenantpush"
)

// 代练订单状态
const (
	StatusPendingPayment = "pending_payment" // 待支付
	StatusWaiting        = "waiting"         // 已支付，待接单
	StatusInProgress     = "in_progress"     // 代练中
	StatusDelivered      = "delivered"       // 已交付，待验收
	StatusCompleted      = "completed"       // 已完成
	StatusDisputed       = "disputed"        // 申诉中
	StatusRefunded       = "refunded"        // 已退款
	StatusClosed         = "closed"          // 未支付，已关闭
)

var (
	ErrNotFound   = errors.New("boost: not found")
	ErrInvalid    = errors.New("boost: invalid input")
	ErrNotOffered = errors.New("boost: rank range not offered")
)

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalid, msg) }

// MetadataKind 写在支付订单的 metadata 里，OnPaid 靠它认出代练订单。
const MetadataKind = "boost"

type Config struct {
	DB       *sql.DB
	Identity *identity.Module
	Payment  *payment.Module
	Market   *market.Module
	// Ledger 记录资金：付款进租户冻结中，退款从冻结中扣，订单完成按抽佣快照分账进可提现。
	Ledger *ledger.Module
	// Media 校验截图是本人上传的。
	Media *media.Module
	// Notify 在订单关键节点发站内通知。
	Notify *notify.Module
	// Push 可选：新订单、申诉、退款、完成时推到商家自己的群机器人。
	Push *tenantpush.Module
	// CredentialKey 是加密买家游戏账号的 AES-256 密钥（32 字节），只从环境变量读取。
	CredentialKey []byte
	// AcceptTimeout：付款后这么久没人接单，自动全额退款。默认 24 小时。
	AcceptTimeout time.Duration
	// AutoAcceptAfter：交付后这么久买家不确认也不申诉，自动验收。默认 72 小时。
	AutoAcceptAfter time.Duration
	// CompanionAutoAcceptAfter：陪玩结束后这么久买家不确认也不申诉，自动验收。默认 24 小时。
	CompanionAutoAcceptAfter time.Duration
	// RentalCheckAfter：租号归还后商家这么久不验号，自动退押金。默认 24 小时。
	RentalCheckAfter time.Duration
	// SaleConfirmAfter：卖号付款（即发货）后这么久买家不确认也不申诉，自动确认收货。默认 72 小时。
	SaleConfirmAfter time.Duration
	Now              func() time.Time
}

type Module struct {
	cfg Config
	// disabled 缓存被平台停用的用户（见 users.go）
	disabled disabledUsers
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil || cfg.Identity == nil || cfg.Payment == nil || cfg.Market == nil || cfg.Ledger == nil || cfg.Media == nil || cfg.Notify == nil {
		return nil, errors.New("boost: DB, Identity, Payment, Market, Ledger, Media and Notify are required")
	}
	if len(cfg.CredentialKey) != 32 {
		return nil, errors.New("boost: CredentialKey must be 32 bytes")
	}
	if cfg.AcceptTimeout == 0 {
		cfg.AcceptTimeout = 24 * time.Hour
	}
	if cfg.AutoAcceptAfter == 0 {
		cfg.AutoAcceptAfter = 72 * time.Hour
	}
	if cfg.CompanionAutoAcceptAfter == 0 {
		cfg.CompanionAutoAcceptAfter = 24 * time.Hour
	}
	if cfg.SaleConfirmAfter == 0 {
		cfg.SaleConfirmAfter = 72 * time.Hour
	}
	if cfg.RentalCheckAfter == 0 {
		cfg.RentalCheckAfter = 24 * time.Hour
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Module{cfg: cfg}, nil
}

func (m *Module) now() time.Time { return m.cfg.Now().UTC() }

func (m *Module) Service() *Service { return &Service{db: m.cfg.DB, m: m} }

type Service struct {
	db *sql.DB
	m  *Module
}

//go:embed migrations/*.sql
var migrations embed.FS

const MigrationsTable = "boost_schema_migrations"

// Migrate 创建或升级代练表。要在 identity、payment、market 的迁移之后调用。
func Migrate(db *sql.DB) error {
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	// 用一个单独的连接迁移，做完关掉；WithInstance 会一直占着一个连接不还
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	drv, err := migratemysql.WithConnection(context.Background(), conn, &migratemysql.Config{MigrationsTable: MigrationsTable})
	if err != nil {
		conn.Close()
		return err
	}
	mg, err := migrate.NewWithInstance("iofs", src, "mysql", drv)
	if err != nil {
		drv.Close()
		return err
	}
	defer mg.Close()
	if err := mg.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("boost: migrate: %w", err)
	}
	return nil
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, market.ErrNotFound) {
		return ErrNotFound
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1452 {
		return ErrNotFound
	}
	return err
}
