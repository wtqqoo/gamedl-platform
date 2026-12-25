package boost_test

import (
	"fmt"
	"testing"

	"gameplatform/internal/boost"
)

func TestEarningOf(t *testing.T) {
	for _, c := range []struct {
		amount, refunded  int64
		commission, share int
		income, earning   int64
	}{
		{5000, 0, 1000, 7000, 4500, 3150},
		{5000, 2000, 1000, 5000, 2700, 1350},
		{5000, 5000, 1000, 7000, 0, 0},
		{333, 0, 500, 3333, 316, 105}, // 抽佣 16.65 → 17；316 × 33.33% = 105.32 → 105
	} {
		if i, e := boost.EarningOf(c.amount, c.refunded, c.commission, c.share); i != c.income || e != c.earning {
			t.Errorf("EarningOf(%+v) = %d, %d", c, i, e)
		}
	}
}

func TestBoosterEarnings(t *testing.T) {
	h := setup(t, 0)
	bA := h.boosters()
	item := h.item()
	bp := h.conA(fmt.Sprintf("/boosters/%d", bA))

	// 分成比例：默认 70%，可以改；校验和隔离
	if b := h.must(200, "ownerA", "GET", h.conA("/boosters"), nil)["items"].([]any)[0].(map[string]any); b["share_bps"].(float64) != 7000 {
		t.Fatalf("default share: %v", b)
	}
	h.must(400, "ownerA", "PATCH", bp, map[string]any{"share_bps": 10001})
	h.must(400, "ownerA", "PATCH", bp, map[string]any{})
	h.must(404, "ownerB", "PATCH", h.conB(fmt.Sprintf("/boosters/%d", bA)), map[string]any{"share_bps": 5000})
	if b := h.must(200, "ownerA", "PATCH", bp, map[string]any{"share_bps": 8000}); b["share_bps"].(float64) != 8000 || b["status"] != "active" {
		t.Fatalf("share: %v", b)
	}

	// 第一单 80%：正常完成
	o1 := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(o1, "/accept"), nil)
	// 接单后改比例，不影响已接的单
	h.must(200, "ownerA", "PATCH", bp, map[string]any{"share_bps": 5000})
	h.must(200, "boosterA", "POST", bo(o1, "/deliver"), h.shot("boosterA"))
	d1 := h.must(200, "buyer", "POST", me(o1, "/confirm"), nil)
	bps := int(d1["commission_bps"].(float64))
	_, e1 := boost.EarningOf(5000, 0, bps, 8000)

	// 第二单 50%：部分退款 20 元后完成
	o2 := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(o2, "/accept"), nil)
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 2000, "note": "只打到黄金"})
	_, e2 := boost.EarningOf(5000, 2000, bps, 5000)

	// 第三单还在代练中，不算；别的打手的不算
	o3 := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(o3, "/accept"), nil)

	earn := func() map[string]any {
		for _, it := range h.must(200, "ownerA", "GET", h.conA("/booster-earnings"), nil)["items"].([]any) {
			if it := it.(map[string]any); uint64(it["booster_id"].(float64)) == bA {
				return it
			}
		}
		t.Fatal("booster not listed")
		return nil
	}
	if e := earn(); e["unsettled_orders"].(float64) != 2 || int64(e["unsettled_cents"].(float64)) != e1+e2 || e["share_bps"].(float64) != 5000 {
		t.Fatalf("earnings: %v (want %d)", e, e1+e2)
	}
	orders := h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/booster-earnings/%d/orders", bA)), nil)["items"].([]any)
	if len(orders) != 2 {
		t.Fatalf("unsettled orders: %v", orders)
	}
	first := orders[0].(map[string]any)
	if uint64(first["id"].(float64)) != o1 || first["share_bps"].(float64) != 8000 || int64(first["earning_cents"].(float64)) != e1 {
		t.Fatalf("first order: %v", first)
	}
	if second := orders[1].(map[string]any); second["amount_cents"].(float64) != 3000 || int64(second["earning_cents"].(float64)) != e2 {
		t.Fatalf("second order: %v", second)
	}
	// 只有管理员能看；别的商家看不到
	h.must(404, "ownerB", "GET", h.conB(fmt.Sprintf("/booster-earnings/%d/orders", bA)), nil)

	// 打手自己看
	my := h.must(200, "boosterA", "GET", "/booster/earnings", nil)
	if my["unsettled_orders"].(float64) != 2 || int64(my["unsettled_cents"].(float64)) != e1+e2 || my["settled_cents"].(float64) != 0 ||
		len(my["orders"].([]any)) != 2 || my["share_bps"].(float64) != 5000 {
		t.Fatalf("my earnings: %v", my)
	}
	h.must(403, "buyer", "GET", "/booster/earnings", nil)

	// 结算：金额对不上拒绝；别的商家不能结
	h.must(409, "ownerA", "POST", h.conA("/booster-settlements"), map[string]any{"booster_id": bA, "expected_cents": e1})
	h.must(404, "ownerB", "POST", h.conB("/booster-settlements"), map[string]any{"booster_id": bA, "expected_cents": e1 + e2})
	st := h.must(201, "ownerA", "POST", h.conA("/booster-settlements"), map[string]any{"booster_id": bA, "expected_cents": e1 + e2, "note": "微信转账"})
	if st["order_count"].(float64) != 2 || int64(st["amount_cents"].(float64)) != e1+e2 || st["nickname"] != "阿强" {
		t.Fatalf("settlement: %v", st)
	}
	h.must(400, "ownerA", "POST", h.conA("/booster-settlements"), map[string]any{"booster_id": bA, "expected_cents": 0})
	if n := h.must(200, "boosterA", "GET", "/me/notifications", nil)["items"].([]any)[0].(map[string]any); n["kind"] != "booster.settled" {
		t.Fatalf("notice: %v", n)
	}
	if e := earn(); e["unsettled_orders"].(float64) != 0 || int64(e["settled_cents"].(float64)) != e1+e2 || e["last_settled_at"] == nil {
		t.Fatalf("after settle: %v", e)
	}
	my = h.must(200, "boosterA", "GET", "/booster/earnings", nil)
	if my["unsettled_cents"].(float64) != 0 || len(my["settlements"].([]any)) != 1 ||
		my["orders"].([]any)[0].(map[string]any)["settlement_id"].(float64) != st["id"].(float64) {
		t.Fatalf("my after settle: %v", my)
	}
	list := h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/booster-settlements?booster_id=%d", bA)), nil)
	if items := list["items"].([]any); len(items) != 1 || items[0].(map[string]any)["note"] != "微信转账" || list["has_more"] != false {
		t.Fatalf("settlements: %v", list)
	}
	if logs, _ := h.logs("ownerA", h.conA("/audit-logs")); logs[0]["action"] != "booster.settle" ||
		logs[0]["summary"] != fmt.Sprintf("给打手结算：阿强，2 单，¥%.2f", float64(e1+e2)/100) {
		t.Fatalf("audit: %v", logs[0])
	}
}
