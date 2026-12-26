package boost_test

import (
	"testing"
	"time"

	"gameplatform/internal/boost"
	"gameplatform/internal/ledger"
)

// 打手收入按月汇总：北京时间切月，最近 6 个月都列出来（没单的月份是 0），更早的不算，没完成的不算。
func TestBoosterEarningMonths(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()

	done := func() (uint64, int64) {
		o := h.paidOrder("buyer", item, "白银", "铂金")
		h.must(200, "boosterA", "POST", bo(o, "/accept"), nil)
		h.must(200, "boosterA", "POST", bo(o, "/deliver"), h.shot("boosterA"))
		d := h.must(200, "buyer", "POST", me(o, "/confirm"), nil)
		_, e := boost.EarningOf(5000, 0, int(d["commission_bps"].(float64)), 7000) // 默认分成 70%
		return o, e
	}
	_, e1 := done()
	o2, e2 := done()
	o3, _ := done()
	o4 := h.paidOrder("buyer", item, "白银", "铂金") // 还在代练中，不算
	h.must(200, "boosterA", "POST", bo(o4, "/accept"), nil)

	now := time.Now().In(ledger.CST)
	month := func(back int) time.Time {
		return time.Date(now.Year(), now.Month()-time.Month(back), 1, 0, 0, 0, 0, ledger.CST)
	}
	// 第二单算到两个月前那个月的第一天零点（北京时间），UTC 是前一个月的最后一天 16 点
	if _, err := h.db.Exec(`UPDATE boost_orders SET finished_at = ? WHERE id = ?`, month(2).UTC(), o2); err != nil {
		t.Fatal(err)
	}
	// 第三单是 7 个月前，不在最近 6 个月里
	if _, err := h.db.Exec(`UPDATE boost_orders SET finished_at = ? WHERE id = ?`, month(6).Add(-time.Second).UTC(), o3); err != nil {
		t.Fatal(err)
	}

	months := h.must(200, "boosterA", "GET", "/booster/earnings", nil)["months"].([]any)
	if len(months) != 6 {
		t.Fatalf("months: %v", months)
	}
	want := map[int][2]int64{0: {1, e1}, 2: {1, e2}}
	for i, m := range months {
		m := m.(map[string]any)
		if m["month"] != month(i).Format("2006-01") {
			t.Fatalf("month %d: %v", i, m)
		}
		w := want[i]
		if int64(m["orders"].(float64)) != w[0] || int64(m["earning_cents"].(float64)) != w[1] {
			t.Fatalf("month %d: %v, want %v", i, m, w)
		}
	}
}
