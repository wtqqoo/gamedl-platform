package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestBoosterLimit(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	settings := h.conA("/booster-settings")
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})

	if st := h.must(200, "buyer2", "GET", settings, nil); st["max_active"] != 0.0 {
		t.Fatalf("default: %v", st)
	}
	h.must(403, "buyer2", "PUT", settings, map[string]any{"max_active": 1})
	h.must(400, "ownerA", "PUT", settings, map[string]any{"max_active": 51})
	h.must(400, "ownerA", "PUT", settings, map[string]any{"max_active": -1})
	h.must(404, "ownerB", "PUT", settings, map[string]any{"max_active": 1})
	if st := h.must(200, "ownerA", "PUT", settings, map[string]any{"max_active": 2}); st["max_active"] != 2.0 {
		t.Fatalf("saved: %v", st)
	}

	o1 := h.paidOrder("buyer", item, "白银", "黄金")
	o2 := h.paidOrder("buyer", item, "白银", "黄金")
	o3 := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(o1, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(o2, "/accept"), nil)
	code, m := h.call(h.tok["boosterA"], "POST", bo(o3, "/accept"), nil)
	if code != 400 || !strings.Contains(fmt.Sprint(m["error"]), "最多做 2 单") {
		t.Fatalf("third accept: %d %v", code, m)
	}
	h.status("buyer", me(o3, ""), "waiting")
	// 别的打手不受影响
	h.must(200, "boosterA2", "POST", bo(o3, "/accept"), nil)

	// 交付一单后又能接
	o4 := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(o1, "/deliver"), h.shot("boosterA"))
	h.must(200, "boosterA", "POST", bo(o4, "/accept"), nil)

	// 店铺派单不受限
	o5 := h.paidOrder("buyer", item, "白银", "黄金")
	var aID float64
	for _, b := range h.must(200, "ownerA", "GET", h.conA("/boosters"), nil)["items"].([]any) {
		if b := b.(map[string]any); b["nickname"] == "阿强" {
			aID = b["id"].(float64)
		}
	}
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/assign", o5)), map[string]any{"booster_id": aID})

	// 改成不限
	h.must(200, "ownerA", "PUT", settings, map[string]any{"max_active": 0})
	o6 := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(o6, "/accept"), nil)

	ls, _ := h.logs("ownerA", h.conA("/audit-logs"))
	if got := fmt.Sprint(actions(ls)); !strings.Contains(got, "booster.settings booster.settings") {
		t.Fatalf("audit = %v", got)
	}
}
