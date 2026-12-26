package ops_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"common/identity"
	"common/payment"
	"common/wechatmp"
	"gameplatform/internal/audit"
	"gameplatform/internal/boost"
	"gameplatform/internal/ledger"
	"gameplatform/internal/market"
	"gameplatform/internal/notify"
	"gameplatform/internal/ops"
	"gameplatform/internal/tenantpush"
)

func testDB(t *testing.T) *sql.DB {
	base := os.Getenv("TEST_DATABASE_DSN")
	if base == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	admin, err := sql.Open("mysql", base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("ops_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec("DROP DATABASE " + name); admin.Close() })
	cfg, _ := mysql.ParseDSN(base + name)
	cfg.ParseTime, cfg.MultiStatements = true, true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, mig := range []func(*sql.DB) error{identity.Migrate, payment.Migrate, wechatmp.Migrate, market.Migrate, notify.Migrate, tenantpush.Migrate, audit.Migrate, ledger.Migrate, boost.Migrate} {
		if err := mig(db); err != nil {
			t.Fatal(err)
		}
	}
	// 只测检查的查询：另开一个关掉外键和严格模式的连接池，插数据时只填用得到的列
	cfg.Params = map[string]string{"foreign_key_checks": "0", "sql_mode": "''"}
	loose, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { loose.Close() })
	return loose
}

func run(t *testing.T, db *sql.DB, now time.Time) map[string]ops.Problem {
	t.Helper()
	out := map[string]ops.Problem{}
	for _, c := range ops.DBChecks(db) {
		ps, err := c.Run(context.Background(), now)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		for _, p := range ps {
			out[p.Key] = p
		}
	}
	return out
}

func keys(m map[string]ops.Problem) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, ",")
}

func TestDBChecks(t *testing.T) {
	db := testDB(t)
	now := time.Now().UTC()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	if got := run(t, db, now); len(got) != 0 {
		t.Fatalf("empty db: %v", got)
	}

	// 都在阈值以内：不报
	exec(`INSERT INTO ledger_accounts SET owner_type = 'platform', owner_id = 0, bucket = 'clearing', balance_cents = -5000, updated_at = ?`, now)
	exec(`INSERT INTO ledger_accounts SET owner_type = 'tenant', owner_id = 1, bucket = 'pending', balance_cents = 5000, updated_at = ?`, now)
	exec(`INSERT INTO withdrawals SET id = 1, tenant_id = 1, amount_cents = 100, status = 'paying', payout_started_at = ?, created_at = ?`, now.Add(-30*time.Minute), now)
	exec(`INSERT INTO withdrawals SET id = 2, tenant_id = 1, amount_cents = 100, status = 'pending', created_at = ?`, now.Add(-23*time.Hour))
	exec(`INSERT INTO payment_refunds SET refund_no = 'R1', order_id = 1, amount_cents = 100, status = 'processing', created_at = ?`, now.Add(-time.Hour))
	exec(`INSERT INTO payment_refunds SET refund_no = 'R2', order_id = 1, amount_cents = 100, status = 'failed', created_at = ?, finished_at = ?`, now.Add(-3*time.Hour), now.Add(-2*time.Hour))
	exec(`INSERT INTO boost_orders SET order_no = 'B1', status = 'disputed', created_at = ?, updated_at = ?`, now, now.Add(-time.Hour))
	exec(`INSERT INTO merchant_applications SET id = 1, user_id = 1, shop_name = 'x', contact_name = 'y', game_ids = '[]', kinds = '[]', status = 'pending', created_at = ?`, now.Add(-23*time.Hour))
	exec(`INSERT INTO merchant_applications SET id = 2, user_id = 2, shop_name = 'x', contact_name = 'y', game_ids = '[]', kinds = '[]', status = 'rejected', created_at = ?`, now.Add(-48*time.Hour))
	if got := run(t, db, now); len(got) != 0 {
		t.Fatalf("within limits: %v", got)
	}

	// 越过阈值：每项都报
	exec(`UPDATE ledger_accounts SET balance_cents = 4900 WHERE owner_type = 'tenant'`)
	exec(`UPDATE withdrawals SET payout_started_at = ? WHERE id = 1`, now.Add(-2*time.Hour))
	exec(`UPDATE withdrawals SET created_at = ? WHERE id = 2`, now.Add(-25*time.Hour))
	exec(`UPDATE payment_refunds SET created_at = ? WHERE refund_no = 'R1'`, now.Add(-3*time.Hour))
	exec(`INSERT INTO payment_refunds SET refund_no = 'R3', order_id = 1, amount_cents = 12345, status = 'failed', created_at = ?, finished_at = ?`, now, now.Add(-time.Minute))
	exec(`UPDATE boost_orders SET updated_at = ? WHERE order_no = 'B1'`, now.Add(-25*time.Hour))
	exec(`UPDATE merchant_applications SET created_at = ? WHERE id = 1`, now.Add(-25*time.Hour))
	got := run(t, db, now)
	want := "apply:pending,dispute:waiting,ledger:unbalanced,refund:failed:R3,refund:processing,withdraw:paying,withdraw:pending"
	if keys(got) != want {
		t.Fatalf("problems = %s, want %s", keys(got), want)
	}
	for k, sub := range map[string]string{
		"ledger:unbalanced": "-1.00 元",
		"withdraw:paying":   "提现 #1",
		"refund:failed:R3":  "R3，123.45 元",
	} {
		if !strings.Contains(got[k].Text, sub) {
			t.Errorf("%s: %q missing %q", k, got[k].Text, sub)
		}
	}
	if !got["refund:failed:R3"].Once || got["withdraw:paying"].Once {
		t.Error("only refund failures are one-off events")
	}
}
