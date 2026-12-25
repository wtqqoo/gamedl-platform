// Package market 是游戏交易平台的核心业务：租户（商家）、租户成员、打手、游戏字典、店铺和店铺游戏。
//
// 账号和登录沿用 common/identity（单租户模式：所有用户都是平台级账号），
// 租户就是 identity 的 tenants 行，这里只补充业务信息；租户内的身份（店主、管理员、客服）存在 tenant_members，
// 由本包的中间件 RequireTenantRole 校验，不进 identity。
package market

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
)

// PlatformAdmin 是平台管理员的 identity 角色。
const PlatformAdmin identity.Role = "platform_admin"

// 租户内角色，权限从高到低。
type MemberRole string

const (
	RoleOwner MemberRole = "owner" // 店主：管理成员
	RoleAdmin MemberRole = "admin" // 管理员：管理店铺、游戏、打手
	RoleStaff MemberRole = "staff" // 客服：只读，处理订单
)

func (r MemberRole) rank() int {
	switch r {
	case RoleOwner:
		return 3
	case RoleAdmin:
		return 2
	case RoleStaff:
		return 1
	}
	return 0
}

// 状态值
const (
	TenantActive    = "active"
	TenantSuspended = "suspended"
	ShopOpen        = "open"
	ShopClosed      = "closed"
	BoosterActive   = "active"
	BoosterPaused   = "suspended"
)

var (
	ErrNotFound  = errors.New("market: not found")
	ErrDuplicate = errors.New("market: already exists")
	ErrForbidden = errors.New("market: forbidden")
	ErrInvalid   = errors.New("market: invalid input")
)

// invalid 返回带提示语的参数错误；提示语直接给用户看。
func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalid, msg) }

type Config struct {
	DB       *sql.DB
	Identity *identity.Module
	Payment  *payment.Module
	// DefaultCommissionBps 是平台默认抽佣（万分之一），租户可以单独覆盖。默认 500（5%）。
	DefaultCommissionBps int
	// BuyerBaseURL 是买家网页的地址（不带结尾的 /），后台用它拼店铺分享链接；空表示没配置
	BuyerBaseURL string
	Now          func() time.Time
}

type Module struct {
	cfg Config
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil || cfg.Identity == nil || cfg.Payment == nil {
		return nil, errors.New("market: DB, Identity and Payment are required")
	}
	if cfg.DefaultCommissionBps == 0 {
		cfg.DefaultCommissionBps = 500
	}
	if cfg.DefaultCommissionBps < 0 || cfg.DefaultCommissionBps > 10000 {
		return nil, errors.New("market: DefaultCommissionBps must be within 0..10000")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Module{cfg: cfg}, nil
}

func (m *Module) now() time.Time { return m.cfg.Now().UTC() }

// Service 返回业务服务。
func (m *Module) Service() *Service { return &Service{db: m.cfg.DB, m: m} }

type Service struct {
	db *sql.DB
	m  *Module
}

//go:embed migrations/*.sql
var migrations embed.FS

// MigrationsTable 是本包的迁移记录表，和 identity、payment 的互不干扰。
const MigrationsTable = "market_schema_migrations"

// Migrate 创建或升级业务表。要在 identity.Migrate 和 payment.Migrate 之后调用。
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
		return fmt.Errorf("market: migrate: %w", err)
	}
	return nil
}

func (s *Service) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if errors.Is(err, identity.ErrDuplicate) {
		return ErrDuplicate
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1062:
			return ErrDuplicate
		case 1452:
			return ErrNotFound
		}
	}
	return err
}

func nullID(id uint64) sql.NullInt64 { return sql.NullInt64{Int64: int64(id), Valid: id != 0} }
