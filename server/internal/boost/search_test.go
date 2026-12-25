package boost_test

import (
	"fmt"
	"net/url"
	"testing"
)

func search(h *harness, query string) map[string]any {
	h.t.Helper()
	return h.must(200, "", "GET", "/market/search?"+query, nil)
}

func names(list any, key string) []string {
	out := []string{}
	for _, v := range list.([]any) {
		out = append(out, v.(map[string]any)[key].(string))
	}
	return out
}

func TestSearch(t *testing.T) {
	h := setup(t, 0)
	h.companionItem() // A 代练：王者陪玩
	sold := h.saleItem()
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)),
		map[string]any{"boost_enabled": true, "companion_enabled": true, "sale_enabled": true})
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d", h.shopA)), map[string]any{"name": "A 代练", "intro": "专业王者上分"})
	id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "boost", "title": "排位上分", "description": "王者段位代打", "active": true,
		"hours_per_step": 4, "step_prices": map[string]int64{"黄金": 1000},
	}))
	// B 店开了另一个游戏的账号买卖
	other := id(h.must(201, "admin", "POST", "/admin/games", map[string]any{"code": "hpjy", "name": "和平精英", "active": true}))
	shopB := id(h.must(201, "ownerB", "POST", h.conB("/shops"), map[string]any{"slug": "b-shop", "name": "王者小店"}))
	h.must(200, "ownerB", "PUT", h.conB(fmt.Sprintf("/shops/%d/games/%d", shopB, other)), map[string]any{"sale_enabled": true})
	h.must(201, "ownerB", "POST", h.conB("/boost-items"), map[string]any{
		"shop_id": shopB, "game_id": other, "kind": "sale", "title": "和平精英 王者段位号", "active": true,
		"price_cents": 8000, "account": saleAccount,
	})
	// 没开通业务的店不出现
	h.must(201, "ownerB", "POST", h.conB("/shops"), map[string]any{"slug": "b-empty", "name": "王者空店"})

	q := "q=" + url.QueryEscape("王者")
	r := search(h, q)
	if g := names(r["games"], "code"); fmt.Sprint(g) != "[wzry]" {
		t.Fatalf("games: %v", g)
	}
	// 名称匹配的店排在只有简介匹配的前面；开通的游戏名带上
	shops := r["shops"].([]any)
	if s := names(shops, "slug"); fmt.Sprint(s) != "[b-shop a-boost]" {
		t.Fatalf("shops: %v", s)
	}
	if g := shops[0].(map[string]any)["games"]; fmt.Sprint(g) != "[和平精英]" {
		t.Fatalf("shop games: %v", g)
	}
	// 标题匹配的商品在前（新的在前），再是只有介绍匹配的
	items := r["items"].([]any)
	if s := names(items, "title"); fmt.Sprint(s) != "[和平精英 王者段位号 王者陪玩 排位上分]" || r["has_more"].(bool) {
		t.Fatalf("items: %v %v", s, r["has_more"])
	}
	first := items[0].(map[string]any)
	if first["game_code"] != "hpjy" || first["game_name"] != "和平精英" || first["shop"].(map[string]any)["slug"] != "b-shop" {
		t.Fatalf("item extras: %v", first)
	}

	// 按业务筛
	if s := names(search(h, q+"&kind=boost")["items"], "title"); fmt.Sprint(s) != "[排位上分]" {
		t.Fatalf("kind: %v", s)
	}
	// 翻页只翻商品
	p2 := search(h, q+"&limit=2&offset=2")
	if s := names(p2["items"], "title"); fmt.Sprint(s) != "[排位上分]" || len(p2["games"].([]any)) != 0 || len(p2["shops"].([]any)) != 0 {
		t.Fatalf("page 2: %v", p2)
	}
	if p1 := search(h, q+"&limit=2"); !p1["has_more"].(bool) {
		t.Fatalf("page 1 has_more: %v", p1)
	}
	// 代码也能搜到游戏；搜不到时都是空数组
	if g := names(search(h, "q=HPJY")["games"], "name"); fmt.Sprint(g) != "[和平精英]" {
		t.Fatalf("code: %v", g)
	}
	empty := search(h, "q="+url.QueryEscape("不存在的东西"))
	if len(empty["games"].([]any))+len(empty["shops"].([]any))+len(empty["items"].([]any)) != 0 {
		t.Fatalf("empty: %v", empty)
	}
	// % 和 _ 按字面匹配
	if s := search(h, "q=%25")["items"].([]any); len(s) != 0 {
		t.Fatalf("percent: %v", s)
	}

	// 店铺关掉陪玩后，陪玩商品不再出现；卖号成交后不再出现
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)), map[string]any{"boost_enabled": true, "sale_enabled": true})
	if s := names(search(h, q)["items"], "title"); fmt.Sprint(s) != "[和平精英 王者段位号 排位上分]" {
		t.Fatalf("companion off: %v", s)
	}
	oid := h.saleOrder("buyer", sold)
	if s := names(search(h, "q="+url.QueryEscape("全英雄"))["items"], "title"); fmt.Sprint(s) != "[星耀 V 全英雄号]" {
		t.Fatalf("sale busy: %v", s)
	}
	h.must(200, "buyer", "POST", fmt.Sprintf("/me/boost-orders/%d/confirm", oid), nil)
	if s := search(h, "q="+url.QueryEscape("全英雄"))["items"].([]any); len(s) != 0 {
		t.Fatalf("sold: %v", s)
	}

	// 下架的游戏连同它的店铺和商品都不出现
	h.must(200, "admin", "PUT", fmt.Sprintf("/admin/games/%d", other), map[string]any{"name": "和平精英", "active": false})
	r = search(h, q)
	if s := names(r["shops"], "slug"); fmt.Sprint(s) != "[a-boost]" {
		t.Fatalf("game off shops: %v", s)
	}
	if s := names(r["items"], "title"); fmt.Sprint(s) != "[排位上分]" {
		t.Fatalf("game off items: %v", s)
	}

	h.must(400, "", "GET", "/market/search?q=", nil)
	h.must(400, "", "GET", "/market/search?q=%20%20", nil)
	h.must(400, "", "GET", "/market/search?q=a&kind=nope", nil)
	h.must(400, "", "GET", "/market/search?q="+url.QueryEscape("一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一二三"), nil)
}
