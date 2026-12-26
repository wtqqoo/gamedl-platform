package boost_test

import (
	"fmt"
	"testing"
)

// 评价晒图：最多 4 张、必须是自己上传的；店铺页、商家后台、订单详情都带图，没图的是空数组
func TestReviewImages(t *testing.T) {
	h := setup(t, 0)
	item := h.saleItem()
	oid := h.saleOrder("buyer", item)
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)

	img := h.upload("buyer")
	five := []string{img, img, img, img, img}
	h.must(400, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 5, "images": five})
	h.must(400, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 5, "images": []string{h.upload("buyer2")}}) // 别人传的
	h.must(400, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 5, "images": []string{"https://evil.example/x.png"}})
	rv := h.must(201, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 5, "content": "号很干净", "images": []string{img}})
	if fmt.Sprint(rv["images"]) != fmt.Sprint([]any{img}) {
		t.Fatalf("created images = %v", rv["images"])
	}

	item2 := id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "sale", "title": "第二个号", "active": true, "price_cents": 2000, "account": saleAccount,
	}))
	o2 := h.saleOrder("buyer2", item2)
	h.must(200, "buyer2", "POST", me(o2, "/confirm"), nil)
	h.must(201, "buyer2", "POST", me(o2, "/review"), map[string]any{"rating": 4})

	check := func(where string, items []any) {
		t.Helper()
		if len(items) != 2 {
			t.Fatalf("%s: %v", where, items)
		}
		// 新的在前：buyer2 没图，buyer 有一张
		if got := fmt.Sprint(items[0].(map[string]any)["images"], items[1].(map[string]any)["images"]); got != fmt.Sprint([]any{}, []any{img}) {
			t.Fatalf("%s images = %s", where, got)
		}
	}
	check("shop", h.must(200, "", "GET", "/market/shops/a-boost/reviews", nil)["items"].([]any))
	check("tenant", h.must(200, "ownerA", "GET", h.conA("/reviews"), nil)["items"].([]any))
	if o := h.must(200, "buyer", "GET", me(oid, ""), nil); fmt.Sprint(o["review"].(map[string]any)["images"]) != fmt.Sprint([]any{img}) {
		t.Fatalf("detail review = %v", o["review"])
	}
}
