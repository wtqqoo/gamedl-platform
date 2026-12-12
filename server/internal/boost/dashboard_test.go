package boost_test

import (
	"fmt"
	"testing"
	"time"

	"gameplatform/internal/ledger"
)

func TestDashboard(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item() // 白银到铂金 50 元
	work := func(user string) uint64 {
		oid := h.paidOrder(user, item, "白银", "铂金")
		h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
		h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
		return oid
	}

	h.must(403, "ownerA", "GET", "/admin/dashboard", nil)
	h.must(400, "admin", "GET", "/admin/dashboard?days=5", nil)

	// 完成一单（抽佣 2.5 元）、交付后部分退款 20 元一单（直接完成，按 30 元抽佣 1.5 元）、申诉一单、待接单一单、超时一单，另一个买家买一单
	o1 := work("buyer")
	h.must(200, "buyer", "POST", me(o1, "/confirm"), nil)
	o2 := work("buyer")
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 2000})
	o3 := work("buyer2")
	h.must(200, "buyer2", "POST", me(o3, "/dispute"), map[string]any{"note": "没打"})
	h.paidOrder("buyer", item, "白银", "铂金")
	o5 := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(o5, "/accept"), nil)
	if _, err := h.db.Exec(`UPDATE boost_orders SET deadline_at = ? WHERE id = ?`, time.Now().Add(-time.Hour).UTC(), o5); err != nil {
		t.Fatal(err)
	}
	// 一单是 10 天前付的：7 天看板不算，30 天算
	old := h.paidOrder("buyer", item, "白银", "铂金")
	tenDaysAgo := time.Now().AddDate(0, 0, -10).UTC()
	if _, err := h.db.Exec(`UPDATE boost_orders SET paid_at = ? WHERE id = ?`, tenDaysAgo, old); err != nil {
		t.Fatal(err)
	}
	// 未付款的单不算
	h.order("buyer", item, "白银", "铂金")
	// 提现：一笔今天打款完成，一笔待审核
	for _, w := range []struct {
		status   string
		reviewed any
	}{{ledger.WithdrawPaid, time.Now().UTC()}, {ledger.WithdrawPending, nil}} {
		if _, err := h.db.Exec(`INSERT INTO withdrawals (tenant_id, amount_cents, status, payee_channel, payee_name, payee_account,
			requested_by, created_at, reviewed_at) VALUES (?, 12300, ?, 'alipay', '张三', 'a@example.com', 1, ?, ?)`,
			h.tenantA, w.status, time.Now().UTC(), w.reviewed); err != nil {
			t.Fatal(err)
		}
	}

	d := h.must(200, "admin", "GET", "/admin/dashboard?days=7", nil)
	today := time.Now().In(ledger.CST).Format(time.DateOnly)
	if d["days"].(float64) != 7 || d["to"] != today {
		t.Fatalf("dashboard: %v", d)
	}
	totals := d["totals"].(map[string]any)
	want := map[string]float64{"orders": 5, "gmv_cents": 25000, "refund_cents": 2000, "commission_cents": 400, "buyers": 2, "completed": 2,
		"withdraw_paid_cents": 12300, "withdraw_paid_count": 1}
	for k, v := range want {
		if totals[k].(float64) != v {
			t.Errorf("totals.%s = %v, want %v", k, totals[k], v)
		}
	}
	daily := d["daily"].([]any)
	if len(daily) != 7 {
		t.Fatalf("daily has %d days", len(daily))
	}
	last := daily[6].(map[string]any)
	if last["date"] != today || last["orders"].(float64) != 5 || last["gmv_cents"].(float64) != 25000 ||
		last["refund_cents"].(float64) != 2000 || last["commission_cents"].(float64) != 400 {
		t.Fatalf("today: %v", last)
	}
	if first := daily[0].(map[string]any); first["orders"].(float64) != 0 {
		t.Fatalf("first day: %v", first)
	}
	todo := d["todo"].(map[string]any)
	wantTodo := map[string]float64{"disputed": 1, "waiting": 2, "overdue": 1, "withdrawals_pending": 1, "withdrawals_paying": 0}
	for k, v := range wantTodo {
		if todo[k].(float64) != v {
			t.Errorf("todo.%s = %v, want %v", k, todo[k], v)
		}
	}
	tops := d["top_tenants"].([]any)
	if len(tops) != 1 || tops[0].(map[string]any)["name"] != "A" || tops[0].(map[string]any)["orders"].(float64) != 5 {
		t.Fatalf("top tenants: %v", tops)
	}

	// 默认 30 天，算上 10 天前那单
	d = h.must(200, "admin", "GET", "/admin/dashboard", nil)
	if d["days"].(float64) != 30 || len(d["daily"].([]any)) != 30 {
		t.Fatalf("30 days: %v", d["days"])
	}
	if totals := d["totals"].(map[string]any); totals["orders"].(float64) != 6 || totals["gmv_cents"].(float64) != 30000 {
		t.Fatalf("30 day totals: %v", totals)
	}
	oldDay := tenDaysAgo.In(ledger.CST).Format(time.DateOnly)
	found := false
	for _, x := range d["daily"].([]any) {
		if day := x.(map[string]any); day["date"] == oldDay {
			found = day["orders"].(float64) == 1
		}
	}
	if !found {
		t.Fatalf("order paid on %s missing from daily", oldDay)
	}
}

func TestTenantDashboard(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item() // 白银到铂金 50 元，抽佣 5%
	work := func() uint64 {
		oid := h.paidOrder("buyer", item, "白银", "铂金")
		h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
		h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
		return oid
	}
	// 完成一单：到手 47.5，抽佣 2.5；交付后退 20 元一单：实收 30，到手 28.5，抽佣 1.5；还有一单待接
	o1 := work()
	h.must(200, "buyer", "POST", me(o1, "/confirm"), nil)
	o2 := work()
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 2000})
	h.paidOrder("buyer2", item, "白银", "铂金")

	// 只有管理员以上能看：客服 403，不是成员 404
	h.must(404, "boosterA", "GET", h.conA("/dashboard"), nil)
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})
	h.must(403, "buyer2", "GET", h.conA("/dashboard"), nil)
	h.must(400, "ownerA", "GET", h.conA("/dashboard?days=3"), nil)
	d := h.must(200, "ownerA", "GET", h.conA("/dashboard?days=7"), nil)
	totals := d["totals"].(map[string]any)
	want := map[string]float64{"orders": 3, "gmv_cents": 15000, "refund_cents": 2000, "commission_cents": 400, "income_cents": 7600,
		"buyers": 2, "completed": 2}
	for k, v := range want {
		if totals[k].(float64) != v {
			t.Errorf("totals.%s = %v, want %v", k, totals[k], v)
		}
	}
	today := d["daily"].([]any)[6].(map[string]any)
	if today["income_cents"].(float64) != 7600 || today["commission_cents"].(float64) != 400 || today["refund_cents"].(float64) != 2000 {
		t.Fatalf("today: %v", today)
	}
	if todo := d["todo"].(map[string]any); todo["waiting"].(float64) != 1 || todo["disputed"].(float64) != 0 {
		t.Fatalf("todo: %v", todo)
	}
	boosters := d["top_boosters"].([]any)
	if len(boosters) != 1 || boosters[0].(map[string]any)["nickname"] != "阿强" || boosters[0].(map[string]any)["completed"].(float64) != 2 ||
		boosters[0].(map[string]any)["amount_cents"].(float64) != 8000 {
		t.Fatalf("top boosters: %v", boosters)
	}
	if len(d["top_tenants"].([]any)) != 0 {
		t.Fatalf("tenant dashboard leaks top tenants: %v", d["top_tenants"])
	}

	// 别的商家看不到
	h.must(404, "ownerB", "GET", h.conA("/dashboard"), nil)
	b := h.must(200, "ownerB", "GET", h.conB("/dashboard"), nil)["totals"].(map[string]any)
	if b["orders"].(float64) != 0 || b["income_cents"].(float64) != 0 || b["commission_cents"].(float64) != 0 {
		t.Fatalf("tenant B totals: %v", b)
	}
	// 平台看板不受影响：抽佣是平台收入
	if p := h.must(200, "admin", "GET", "/admin/dashboard?days=7", nil)["totals"].(map[string]any); p["commission_cents"].(float64) != 400 || p["income_cents"].(float64) != 0 {
		t.Fatalf("platform totals: %v", p)
	}
}
