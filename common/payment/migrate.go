package payment

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*.sql
var migrations embed.FS

// MigrationsTable 是支付模块自己的迁移记录表，和业务迁移、账号模块迁移互不干扰。
const MigrationsTable = "payment_schema_migrations"

// Migrate 创建或升级支付模块的表。表上有引用 tenants / users 的外键，要在 identity.Migrate 之后调用。
// 连接需要开启 multiStatements=true。
func Migrate(db *sql.DB) error {
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	defer src.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	// The caller owns the pool. Return only the connection reserved for this migration.
	defer conn.Close()
	drv, err := migratemysql.WithConnection(ctx, conn, &migratemysql.Config{MigrationsTable: MigrationsTable})
	if err != nil {
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "mysql", drv)
	if err != nil {
		return err
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("payment: migrate: %w", err)
	}
	return nil
}
