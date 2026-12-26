package ops_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"gameplatform/internal/ops"
)

func TestCleanup(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string) (n int) {
		t.Helper()
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec(`INSERT INTO users (id, role, username, password_hash, display_name) VALUES (1, 'user', 'u1', '', '')`)

	for i, age := range []time.Duration{8 * day, 6 * day, time.Hour} {
		exec(`INSERT INTO sms_codes (phone, purpose, code_hash, expires_at, created_at) VALUES (?, 'login', '', ?, ?)`,
			fmt.Sprint("1380000000", i), now.Add(-age+5*time.Minute), now.Add(-age))
	}
	for i, exp := range []time.Duration{-2 * day, -time.Hour, 10 * day} { // 过期 2 天、刚过期、还有效
		exec(`INSERT INTO refresh_tokens (token_hash, user_id, expires_at, revoked) VALUES (?, 1, ?, ?)`, fmt.Sprintf("%064d", i), now.Add(exp), i == 0)
	}
	exec(`INSERT INTO password_failures (user_id, failed_at) VALUES (1, ?), (1, ?)`, now.Add(-31*day), now.Add(-day))
	notice := func(age time.Duration, read bool) {
		var readAt sql.NullTime
		if read {
			readAt = sql.NullTime{Time: now.Add(-age + time.Hour), Valid: true}
		}
		exec(`INSERT INTO notifications (user_id, kind, title, read_at, created_at) VALUES (1, 'x', 't', ?, ?)`, readAt, now.Add(-age))
	}
	notice(200*day, true)  // 删
	notice(200*day, false) // 未读，留
	notice(100*day, true)  // 留
	notice(400*day, false) // 未读但超过一年，删

	got, err := ops.Cleanup(ctx, db, now)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"sms_codes": 1, "refresh_tokens": 1, "password_failures": 1, "notifications_read": 1, "notifications": 1}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("deleted = %v, want %v", got, want)
	}
	if count("sms_codes") != 2 || count("refresh_tokens") != 2 || count("password_failures") != 1 || count("notifications") != 2 {
		t.Fatalf("left: sms %d tokens %d failures %d notices %d", count("sms_codes"), count("refresh_tokens"), count("password_failures"), count("notifications"))
	}
	// 再跑一轮什么都不删
	if got, _ := ops.Cleanup(ctx, db, now); len(got) != 0 {
		t.Fatalf("second run = %v", got)
	}
}

func TestCleanupBatches(t *testing.T) {
	db := testDB(t)
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	// 一次插 12000 条过期验证码，一轮分三批删完
	tx, _ := db.Begin()
	stmt, _ := tx.Prepare(`INSERT INTO sms_codes (phone, purpose, code_hash, expires_at, created_at) VALUES ('13800000000', 'login', '', ?, ?)`)
	old := now.Add(-10 * 24 * time.Hour)
	for i := 0; i < 12000; i++ {
		if _, err := stmt.Exec(old, old); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	got, err := ops.Cleanup(context.Background(), db, now)
	if err != nil || got["sms_codes"] != 12000 {
		t.Fatalf("deleted = %v, %v", got, err)
	}
}
