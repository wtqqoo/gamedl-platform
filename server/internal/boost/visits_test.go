package boost_test

import (
	"fmt"
	"testing"
	"time"
)

func TestShopVisits(t *testing.T) {
	h := setup(t, 0)
	visit := func(slug string, visitor any) {
		t.Helper()
		var body any
		if visitor != nil {
			body = map[string]any{"visitor": visitor}
		}
		h.must(204, "", "POST", "/market/shops/"+slug+"/visit", body)
	}
	totals := func(user, path string) (int, int) {
		t.Helper()
		tt := h.must(200, user, "GET", path, nil)["totals"].(map[string]any)
		return int(tt["views"].(float64)), int(tt["visitors"].(float64))
	}

	for range 3 {
		visit("a-boost", "visitor-one")
	}
	visit("a-boost", "visitor-two")
	visit("a-boost", nil)     // 没传：按 IP 和浏览器标识算一个访客
	visit("a-boost", "short") // 不合格的 ID 同样按 IP 算，和上一次是同一个访客
	if v, u := totals("ownerA", h.conA("/dashboard?days=7")); v != 6 || u != 3 {
		t.Fatalf("views/visitors = %d/%d", v, u)
	}
	// 同一访客一天最多算 20 次浏览
	for range 25 {
		visit("a-boost", "visitor-three")
	}
	if v, u := totals("ownerA", h.conA("/dashboard?days=7")); v != 26 || u != 4 {
		t.Fatalf("capped: %d/%d", v, u)
	}

	// 别家的店只算在别家
	shopB := id(h.must(201, "ownerB", "POST", h.conB("/shops"), map[string]any{"slug": "b-shop", "name": "B 店"}))
	_ = shopB
	visit("b-shop", "visitor-one")
	if v, u := totals("ownerB", h.conB("/dashboard?days=7")); v != 1 || u != 1 {
		t.Fatalf("B: %d/%d", v, u)
	}
	if v, u := totals("admin", "/admin/dashboard?days=7"); v != 27 || u != 5 {
		t.Fatalf("platform: %d/%d", v, u)
	}

	// 第二天同一访客再来，算新的一天的访客；按天的数字落在各自日期上
	h.skew.Store(int64(24 * time.Hour))
	visit("a-boost", "visitor-one")
	d := h.must(200, "ownerA", "GET", h.conA("/dashboard?days=7"), nil)
	daily := d["daily"].([]any)
	last, prev := daily[len(daily)-1].(map[string]any), daily[len(daily)-2].(map[string]any)
	if last["views"].(float64) != 1 || last["visitors"].(float64) != 1 || prev["views"].(float64) != 26 || prev["visitors"].(float64) != 4 {
		t.Fatalf("daily: %v %v", prev, last)
	}

	// 几天后新访客来时清掉旧的去重记录
	h.skew.Store(int64(5 * 24 * time.Hour))
	visit("a-boost", "visitor-new")
	var old int
	cutoff := time.Now().Add(2 * 24 * time.Hour).Format(time.DateOnly)
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM shop_visitors WHERE day < ?`, cutoff).Scan(&old); err != nil || old != 0 {
		t.Fatalf("old visitor rows = %d %v", old, err)
	}
	if v, _ := totals("ownerA", h.conA("/dashboard?days=7")); v != 28 {
		t.Fatalf("counts kept after pruning: %d", v)
	}

	h.must(404, "", "POST", "/market/shops/nope/visit", nil)
	h.must(200, "ownerB", "PUT", h.conB(fmt.Sprintf("/shops/%d", shopB)), map[string]any{"name": "B 店", "status": "closed"})
	h.must(404, "", "POST", "/market/shops/b-shop/visit", nil)
}
