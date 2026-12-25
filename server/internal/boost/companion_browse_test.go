package boost_test

import (
	"fmt"
	"testing"
)

func TestGameCompanions(t *testing.T) {
	h := setup(t, 0)
	h.companionItem() // A 店每小时 30 元
	h.boosters()
	list := func(query string) (names []string, shops []string, prices []float64, more bool) {
		t.Helper()
		m := h.must(200, "", "GET", "/market/games/wzry/companions?"+query, nil)
		for _, v := range m["items"].([]any) {
			c := v.(map[string]any)
			it := c["item"].(map[string]any)
			names = append(names, c["nickname"].(string))
			shops = append(shops, it["shop"].(map[string]any)["slug"].(string))
			prices = append(prices, it["hour_price_cents"].(float64))
		}
		return names, shops, prices, m["has_more"].(bool)
	}
	if n, _, _, _ := list(""); len(n) != 0 {
		t.Fatalf("nobody listed yet: %v", n)
	}
	for _, u := range []string{"boosterA", "boosterA2", "boosterB"} {
		h.must(200, u, "PUT", "/booster/profile", map[string]any{"avatar_url": h.uploadFor(u, "shop"), "intro": "开黑", "listed": true})
	}
	// B 店还没开陪玩，小B 不出现
	if n, s, p, _ := list(""); fmt.Sprint(n, s, p) != "[阿强 阿伟] [a-boost a-boost] [3000 3000]" {
		t.Fatalf("A only: %v %v %v", n, s, p)
	}

	shopB := id(h.must(201, "ownerB", "POST", h.conB("/shops"), map[string]any{"slug": "b-shop", "name": "B 店"}))
	h.must(200, "ownerB", "PUT", h.conB(fmt.Sprintf("/shops/%d/games/%d", shopB, h.game)), map[string]any{"companion_enabled": true})
	h.must(201, "ownerB", "POST", h.conB("/boost-items"), map[string]any{
		"shop_id": shopB, "game_id": h.game, "kind": "companion", "title": "B 陪玩", "active": true,
		"hour_price_cents": 2000, "min_hours": 1, "max_hours": 4,
	})
	if n, s, _, _ := list(""); fmt.Sprint(n, s) != "[阿强 阿伟 小B] [a-boost a-boost b-shop]" {
		t.Fatalf("all: %v %v", n, s)
	}
	if n, _, p, _ := list("sort=price_asc"); fmt.Sprint(n, p) != "[小B 阿强 阿伟] [2000 3000 3000]" {
		t.Fatalf("price: %v %v", n, p)
	}
	h.must(200, "", "GET", "/market/games/wzry/companions?sort=rating", nil)

	// A 店再上一个更便宜的陪玩商品：用便宜的那个下单
	h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "companion", "title": "A 特价陪玩", "active": true,
		"hour_price_cents": 1500, "min_hours": 1, "max_hours": 2,
	})
	if n, _, p, _ := list("sort=price_asc"); fmt.Sprint(n, p) != "[阿强 阿伟 小B] [1500 1500 2000]" {
		t.Fatalf("cheaper: %v %v", n, p)
	}

	// 翻页
	if n, _, _, more := list("limit=2"); len(n) != 2 || !more {
		t.Fatalf("page 1: %v %v", n, more)
	}
	if n, _, _, more := list("limit=2&offset=2"); fmt.Sprint(n) != "[小B]" || more {
		t.Fatalf("page 2: %v %v", n, more)
	}

	// 撤下主页、店铺关掉陪玩后都不再出现
	h.must(200, "boosterA2", "PUT", "/booster/profile", map[string]any{"intro": "开黑", "listed": false})
	h.must(200, "ownerB", "PUT", h.conB(fmt.Sprintf("/shops/%d/games/%d", shopB, h.game)), map[string]any{"companion_enabled": false})
	if n, _, _, _ := list(""); fmt.Sprint(n) != "[阿强]" {
		t.Fatalf("after hide: %v", n)
	}

	h.must(400, "", "GET", "/market/games/wzry/companions?sort=hot", nil)
	h.must(404, "", "GET", "/market/games/nope/companions", nil)
}
