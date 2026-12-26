package boost_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"gameplatform/internal/ledger"
)

func TestDailyReport(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item() // 50 元
	ctx := context.Background()
	svc := h.bst.Service()
	for _, tid := range []uint64{h.tenantA, h.tenantB} {
		if _, err := h.db.Exec(`INSERT INTO tenant_webhooks (tenant_id, url, updated_by, updated_at) VALUES (?, 'https://example.invalid/hook', 1, NOW())`, tid); err != nil {
			t.Fatal(err)
		}
	}
	h.paidOrder("buyer", item, "白银", "铂金") // A 今天一笔，没人接
	at := func(hour, min int) {
		bj := time.Now().In(ledger.CST)
		next := time.Date(bj.Year(), bj.Month(), bj.Day()+1, hour, min, 0, 0, ledger.CST)
		h.skew.Store(int64(time.Until(next)))
	}
	reports := func() (texts []string) {
		rows, err := h.db.Query(`SELECT text FROM tenant_pushes WHERE kind = 'boost.daily' ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			rows.Scan(&s)
			texts = append(texts, s)
		}
		return texts
	}

	// 明天 8 点：还没到时间
	at(8, 0)
	if n, err := svc.SendDailyReports(ctx); err != nil || n != 0 {
		t.Fatalf("before 9: %d %v", n, err)
	}

	// 明天 9 点半：A 收到日报，B 昨天什么都没有不发
	at(9, 30)
	if n, err := svc.SendDailyReports(ctx); err != nil || n != 1 {
		t.Fatalf("send: %d %v", n, err)
	}
	r := reports()
	today := time.Now().In(ledger.CST)
	if len(r) != 1 {
		t.Fatalf("reports: %v", r)
	}
	for _, want := range []string{"昨日经营日报（" + today.Format("1月2日") + "）", "新订单：1 笔，成交 ¥50", "到手收入：¥0", "现在待处理：没人接单 1 笔"} {
		if !strings.Contains(r[0], want) {
			t.Fatalf("report missing %q:\n%s", want, r[0])
		}
	}
	if strings.Contains(r[0], "退款") {
		t.Fatalf("no refund line expected:\n%s", r[0])
	}

	// 再跑一次不重复；B 也记过了，不会每 5 分钟重算
	at(10, 0)
	if n, _ := svc.SendDailyReports(ctx); n != 0 || len(reports()) != 1 {
		t.Fatalf("sent twice: %d %v", n, reports())
	}
	var done int
	h.db.QueryRow(`SELECT COUNT(*) FROM boost_daily_reports`).Scan(&done)
	if done != 2 {
		t.Fatalf("daily report rows = %d", done)
	}
}
