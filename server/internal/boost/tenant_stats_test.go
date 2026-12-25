package boost_test

import (
	"fmt"
	"testing"
)

func TestTenantStats(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	done := h.paidOrder("buyer", item, "白银", "铂金") // 50 元
	h.must(200, "boosterA", "POST", bo(done, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(done, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(done, "/confirm"), nil)
	h.must(201, "buyer", "POST", me(done, "/review"), map[string]any{"rating": 4, "content": "不错"})
	h.paidOrder("buyer2", item, "白银", "黄金") // 20 元，待接单
	h.order("buyer", item, "白银", "黄金")      // 没付款，不算

	h.must(403, "ownerA", "GET", "/admin/tenant-stats", nil)
	h.must(400, "admin", "GET", "/admin/tenant-stats?days=1", nil)
	m := h.must(200, "admin", "GET", "/admin/tenant-stats", nil)
	if m["days"] != float64(30) {
		t.Fatalf("days: %v", m)
	}
	var a map[string]any
	for _, it := range m["items"].([]any) {
		if st := it.(map[string]any); st["tenant_id"] == float64(h.tenantA) {
			a = st
		}
	}
	if a == nil || a["orders"] != float64(2) || a["gmv_cents"] != float64(7000) || a["refunded"] != float64(0) ||
		a["active_items"] != float64(1) || a["rating_avg"] != float64(4) || a["rating_count"] != float64(1) || a["last_order_at"] == nil {
		t.Fatalf("tenant A: %v", a)
	}
	if fmt.Sprint(a["disputed"]) != "0" {
		t.Fatalf("disputed: %v", a)
	}
}
