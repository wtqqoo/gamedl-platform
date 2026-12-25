package boost_test

import (
	"fmt"
	"testing"
	"time"
)

func TestBoosterStats(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	done := func(oid uint64, rating int) {
		h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
		h.must(201, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": rating, "content": "评价"})
	}

	// 准时完成、好评
	o1 := h.paidOrder("buyer", item, "白银", "黄金") // 1 段 12 小时
	h.must(200, "boosterA", "POST", bo(o1, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(o1, "/deliver"), h.shot("boosterA"))
	done(o1, 5)
	// 超时交付、差评
	o2 := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(o2, "/accept"), nil)
	// 申诉中
	o3 := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(o3, "/accept"), nil)
	h.skew.Store(int64(13 * time.Hour))
	h.must(200, "boosterA", "POST", bo(o2, "/deliver"), h.shot("boosterA"))
	done(o2, 2)
	h.must(200, "buyer", "POST", me(o3, "/dispute"), map[string]any{"note": "没打"})
	// 手上还有一单
	o4 := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(o4, "/accept"), nil)

	stats := func(user string, days int) []any {
		return h.must(200, user, "GET", h.conA(fmt.Sprintf("/booster-stats?days=%d", days)), nil)["items"].([]any)
	}
	items := stats("ownerA", 30)
	if len(items) != 2 {
		t.Fatalf("items = %v", items)
	}
	a, a2 := items[0].(map[string]any), items[1].(map[string]any)
	want := map[string]float64{"active": 1, "completed": 2, "timed": 2, "on_time": 1, "reviews": 2, "avg_rating": 3.5, "bad_reviews": 1, "disputed": 1}
	for k, v := range want {
		if a[k] != v {
			t.Fatalf("阿强 %s = %v, want %v (%v)", k, a[k], v, a)
		}
	}
	if a["nickname"] != "阿强" || a2["nickname"] != "阿伟" || a2["completed"] != 0.0 || a2["avg_rating"] != 0.0 {
		t.Fatalf("order / empty booster: %v", items)
	}

	// 8 天后看最近 7 天：完成和评价都不算了，手上的单还算
	h.skew.Store(int64(8 * 24 * time.Hour))
	a = stats("ownerA", 7)[0].(map[string]any)
	if a["completed"] != 0.0 || a["reviews"] != 0.0 || a["disputed"] != 0.0 || a["active"] != 1.0 {
		t.Fatalf("7 days later: %v", a)
	}

	// 权限和参数
	h.must(400, "ownerA", "GET", h.conA("/booster-stats?days=3"), nil)
	h.must(404, "ownerB", "GET", h.conA("/booster-stats"), nil)
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})
	h.must(403, "buyer2", "GET", h.conA("/booster-stats"), nil)
	if n := len(h.must(200, "ownerB", "GET", h.conB("/booster-stats"), nil)["items"].([]any)); n != 1 {
		t.Fatalf("tenant B boosters = %d", n)
	}
}
