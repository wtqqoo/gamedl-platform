// Package ledger 是平台的资金账本：平台统一收款，钱先记在租户的“冻结中”，订单完成后按抽佣分账进“可提现”，
// 租户申请提现后由平台审核打款。
//
// 采用复式记账：每笔记账（txn）由几条分录组成，金额相加为 0。外部进出的钱记在平台的 clearing 账户上
// （收款时为负、退款和打款时回补），所以全部账户余额之和永远是 0，可以随时核对。
// 业务模块在自己的事务里调用 Post，和订单状态一起提交或回滚；同一业务对象的同一种操作只会记一次。
package ledger

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"common/identity"
	"common/payment"
	"gameplatform/internal/market"
	"gameplatform/internal/notify"
)

// 账户
const (
	OwnerTenant   = "tenant"
	OwnerPlatform = "platform"

	Pending     = "pending"     // 租户：买家已付款、订单未完成的钱
	Available   = "available"   // 租户：可提现
	Withdrawing = "withdrawing" // 租户：已申请提现、等平台打款
	Clearing    = "clearing"    // 平台：和外部（支付渠道、银行）之间的净额，收款为负
	Commission  = "commission"  // 平台：抽佣收入
)

var (
	ErrNotFound     = errors.New("ledger: not found")
	ErrInvalid      = errors.New("ledger: invalid input")
	ErrInsufficient = errors.New("ledger: insufficient balance")
	ErrUnbalanced   = errors.New("ledger: entries do not sum to zero")
	ErrWrongState   = errors.New("ledger: withdrawal already reviewed")
	// ErrPayoutInProgress 表示正在自动打款，结果出来之前不能人工处理。
	ErrPayoutInProgress = errors.New("ledger: payout in progress")
)

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalid, msg) }

// Account 指定一个账户。
type Account struct {
	OwnerType string
	OwnerID   uint64
	Bucket    string
}

func Tenant(id uint64, bucket string) Account { return Account{OwnerTenant, id, bucket} }
func Platform(bucket string) Account          { return Account{OwnerPlatform, 0, bucket} }

// Leg 是一条分录：给账户加上 Delta（可以为负）。
type Leg struct {
	Account Account
	Delta   int64
}

// Txn 是一笔记账。RefType + RefID + Kind 唯一，重复提交会被忽略。
type Txn struct {
	RefType string
	RefID   uint64
	Kind    string
	Memo    string
	Legs    []Leg
}

// CommissionOf 按万分比计算抽佣，四舍五入到分。
func CommissionOf(amount int64, bps int) int64 {
	return (amount*int64(bps) + 5000) / 10000
}

type Config struct {
	DB       *sql.DB
	Identity *identity.Module
	// Market 提供租户后台分组和角色校验，用来挂钱包接口。
	Market *market.Module
	// Notify 提现处理结果通知申请人。
	Notify *notify.Module
	// MinWithdrawCents 单笔最低提现金额，默认 10000（100 元）。
	MinWithdrawCents int64
	// Payouts 是能自动打款的收款方式（键是 PayeeAlipay 等），没有的收款方式只能人工转账后填流水号。
	Payouts map[string]payment.Transferer
	// PayoutTitle 是收款人账单上显示的标题，默认“提现”。
	PayoutTitle string
	Now         func() time.Time
}

type Module struct {
	cfg Config
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil || cfg.Identity == nil || cfg.Market == nil || cfg.Notify == nil {
		return nil, errors.New("ledger: DB, Identity, Market and Notify are required")
	}
	if cfg.MinWithdrawCents == 0 {
		cfg.MinWithdrawCents = 10000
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

// Post 在调用方的事务里记一笔账。分录金额之和必须为 0；租户账户和平台抽佣账户不能变成负数（返回 ErrInsufficient）。
// 已经记过的（RefType + RefID + Kind 相同）直接返回 posted = false。
func (s *Service) Post(ctx context.Context, tx *sql.Tx, t Txn) (posted bool, err error) {
	var sum int64
	for _, l := range t.Legs {
		sum += l.Delta
	}
	if len(t.Legs) < 2 || sum != 0 {
		return false, ErrUnbalanced
	}
	now := s.m.now()
	res, err := tx.ExecContext(ctx, `INSERT INTO ledger_txns (ref_type, ref_id, kind, memo, created_at) VALUES (?, ?, ?, ?, ?)`,
		t.RefType, t.RefID, t.Kind, t.Memo, now)
	if isDuplicate(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	txnID, _ := res.LastInsertId()

	// 按账户固定顺序加锁，避免并发记账互相等待成死锁。
	legs := slices.Clone(t.Legs)
	slices.SortFunc(legs, func(a, b Leg) int {
		return cmp.Or(cmp.Compare(a.Account.OwnerType, b.Account.OwnerType),
			cmp.Compare(a.Account.OwnerID, b.Account.OwnerID), cmp.Compare(a.Account.Bucket, b.Account.Bucket))
	})
	for _, l := range legs {
		if l.Delta == 0 {
			continue
		}
		id, bal, err := lockAccount(ctx, tx, l.Account, now)
		if err != nil {
			return false, err
		}
		bal += l.Delta
		if bal < 0 && l.Account.Bucket != Clearing {
			return false, ErrInsufficient
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_accounts SET balance_cents = ?, updated_at = ? WHERE id = ?`, bal, now, id); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO ledger_entries (txn_id, account_id, delta_cents, balance_after, created_at) VALUES (?, ?, ?, ?, ?)`,
			txnID, id, l.Delta, bal, now); err != nil {
			return false, err
		}
	}
	return true, nil
}

func lockAccount(ctx context.Context, tx *sql.Tx, a Account, now time.Time) (id uint64, balance int64, err error) {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO ledger_accounts (owner_type, owner_id, bucket, balance_cents, updated_at) VALUES (?, ?, ?, 0, ?)
		 ON DUPLICATE KEY UPDATE id = id`, a.OwnerType, a.OwnerID, a.Bucket, now); err != nil {
		return 0, 0, err
	}
	err = tx.QueryRowContext(ctx,
		`SELECT id, balance_cents FROM ledger_accounts WHERE owner_type = ? AND owner_id = ? AND bucket = ? FOR UPDATE`,
		a.OwnerType, a.OwnerID, a.Bucket).Scan(&id, &balance)
	return id, balance, err
}

func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

func (s *Service) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

//go:embed migrations/*.sql
var migrations embed.FS

const MigrationsTable = "ledger_schema_migrations"

// Migrate 创建或升级账本表。要在 identity 的迁移之后调用。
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
		return fmt.Errorf("ledger: migrate: %w", err)
	}
	return nil
}
