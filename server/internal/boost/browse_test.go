package boost_test

import (
	"fmt"
	"testing"
)

func browse(h *harness, query string) (titles []string, shops []string, more bool) {
	h.t.Helper()
	m := h.must(200, "", "GET", "/market/games/wzry/boost-items?"+query, nil)
	for _, it := range m["items"].([]any) {
		it := it.(map[string]any)
		titles = append(titles, it["title"].(string))
		shops = append(shops, it["shop"].(map[string]any)["slug"].(string))
	}
	return titles, shops, m["has_more"].(bool)
}

func TestBrowse(t *testing.T) {
	h := setup(t, 0)
	sold := h.saleItem() // A 店 100 元
	sale := func(con func(string) string, owner string, shop uint64, title string, cents int) uint64 {
		return id(h.must(201, owner, "POST", con("/boost-items"), map[string]any{
			"shop_id": shop, "game_id": h.game, "kind": "sale", "title": title, "description": "全英雄", "active": true,
			"price_cents": cents, "account": saleAccount,
		}))
	}
	cheap := sale(h.conA, "ownerA", h.shopA, "A 店便宜号", 3000)
	shopB := id(h.must(201, "ownerB", "POST", h.conB("/shops"), map[string]any{"slug": "b-shop", "name": "B 店"}))
	h.must(200, "ownerB", "PUT", h.conB(fmt.Sprintf("/shops/%d/games/%d", shopB, h.game)), map[string]any{"sale_enabled": true})
	sale(h.conB, "ownerB", shopB, "B 店贵号", 50000)
	_ = cheap

	titles, shops, more := browse(h, "kind=sale")
	if fmt.Sprint(titles) != "[B 店贵号 A 店便宜号 星耀 V 全英雄号]" || shops[0] != "b-shop" || shops[1] != "a-boost" || more {
		t.Fatalf("default: %v %v %v", titles, shops, more)
	}
	if titles, _, _ := browse(h, "kind=sale&sort=price_asc"); fmt.Sprint(titles) != "[A 店便宜号 星耀 V 全英雄号 B 店贵号]" {
		t.Fatalf("price asc: %v", titles)
	}
	if titles, _, _ := browse(h, "kind=sale&sort=price_desc&limit=2"); fmt.Sprint(titles) != "[B 店贵号 星耀 V 全英雄号]" {
		t.Fatalf("price desc: %v", titles)
	}
	if titles, _, more := browse(h, "kind=sale&sort=price_desc&limit=2&offset=2"); fmt.Sprint(titles) != "[A 店便宜号]" || more {
		t.Fatalf("page 2: %v %v", titles, more)
	}
	if titles, _, _ := browse(h, "kind=sale&q=便宜"); fmt.Sprint(titles) != "[A 店便宜号]" {
		t.Fatalf("keyword: %v", titles)
	}
	if titles, _, _ := browse(h, "kind=rental"); len(titles) != 0 {
		t.Fatalf("rental: %v", titles)
	}
	h.must(400, "", "GET", "/market/games/wzry/boost-items?kind=boost", nil)
	h.must(400, "", "GET", "/market/games/wzry/boost-items?kind=sale&sort=hot", nil)
	h.must(404, "", "GET", "/market/games/nope/boost-items?kind=sale", nil)

	// 成交后不再列出
	oid := h.saleOrder("buyer", sold)
	if titles, _, _ := browse(h, "kind=sale"); len(titles) != 3 { // 交易中排在最后
		t.Fatalf("busy: %v", titles)
	} else if titles[2] != "星耀 V 全英雄号" {
		t.Fatalf("busy order: %v", titles)
	}
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	if titles, _, _ := browse(h, "kind=sale"); fmt.Sprint(titles) != "[B 店贵号 A 店便宜号]" {
		t.Fatalf("after sold: %v", titles)
	}

	// 关掉业务开关、下架或店铺打烊都不再列出
	h.must(200, "ownerB", "PUT", h.conB(fmt.Sprintf("/shops/%d/games/%d", shopB, h.game)), map[string]any{"sale_enabled": false})
	if titles, _, _ := browse(h, "kind=sale"); fmt.Sprint(titles) != "[A 店便宜号]" {
		t.Fatalf("service off: %v", titles)
	}
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d", h.shopA)), map[string]any{"name": "A 代练", "status": "closed"})
	if titles, _, _ := browse(h, "kind=sale"); len(titles) != 0 {
		t.Fatalf("shop closed: %v", titles)
	}
}
