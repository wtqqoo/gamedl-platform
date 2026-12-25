package boost_test

import (
	"fmt"
	"testing"
	"time"
)

func TestReviews(t *testing.T) {
	h := setup(t, 0)
	item := h.saleItem()
	oid := h.saleOrder("buyer", item)
	review := map[string]any{"rating": 5, "content": "号和描述一样，换绑很顺利"}

	h.must(400, "buyer", "POST", me(oid, "/review"), review) // 还没确认收货
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	h.must(404, "buyer2", "POST", me(oid, "/review"), review)
	h.must(400, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 6})
	h.must(400, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 0})
	rv := h.must(201, "buyer", "POST", me(oid, "/review"), review)
	if rv["rating"].(float64) != 5 || rv["buyer_name"] == "" || rv["order_no"] != nil {
		t.Fatalf("review: %v", rv)
	}
	h.must(409, "buyer", "POST", me(oid, "/review"), review) // 只能评一次
	h.wantNotices("ownerA", "boost.reviewed", "boost.confirmed", "boost.paid")

	// 订单详情带评价，列表标记已评价
	if o := h.must(200, "buyer", "GET", me(oid, ""), nil); o["reviewed"] != true || o["review"].(map[string]any)["content"] != review["content"] {
		t.Fatalf("detail: %v", o)
	}

	// 第二单 3 星，店铺页汇总
	item2 := id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "sale", "title": "第二个号", "active": true, "price_cents": 2000, "account": saleAccount,
	}))
	o2 := h.saleOrder("buyer2", item2)
	h.must(200, "buyer2", "POST", me(o2, "/confirm"), nil)
	h.must(201, "buyer2", "POST", me(o2, "/review"), map[string]any{"rating": 3})
	pg := h.must(200, "", "GET", "/market/shops/a-boost/reviews", nil)
	sum := pg["summary"].(map[string]any)
	if sum["count"].(float64) != 2 || sum["avg"].(float64) != 4 || sum["good_rate"].(float64) != 50 || len(pg["items"].([]any)) != 2 {
		t.Fatalf("shop reviews: %v", pg)
	}
	first := pg["items"].([]any)[0].(map[string]any)
	if first["rating"].(float64) != 3 || first["order_no"] != nil {
		t.Fatalf("newest first: %v", first)
	}
	pg = h.must(200, "", "GET", fmt.Sprintf("/market/shops/a-boost/reviews?limit=1&before_id=%v", first["id"]), nil)
	if pg["summary"] != nil || len(pg["items"].([]any)) != 1 || pg["has_more"] != false {
		t.Fatalf("page 2: %v", pg)
	}
	r := h.must(200, "", "GET", fmt.Sprintf("/market/shop-ratings?ids=%d,999", h.shopA), nil)["ratings"].(map[string]any)
	if len(r) != 1 || r[fmt.Sprint(h.shopA)].(map[string]any)["count"].(float64) != 2 {
		t.Fatalf("ratings: %v", r)
	}

	// 商家后台看评价、回复
	list := h.must(200, "ownerA", "GET", h.conA("/reviews"), nil)["items"].([]any)
	if len(list) != 2 || list[1].(map[string]any)["order_no"] == "" {
		t.Fatalf("tenant reviews: %v", list)
	}
	rid := id(rv)
	h.must(404, "ownerB", "POST", h.conB(fmt.Sprintf("/reviews/%d/reply", rid)), map[string]any{"reply": "谢谢"})
	h.must(400, "ownerA", "POST", h.conA(fmt.Sprintf("/reviews/%d/reply", rid)), map[string]any{"reply": " "})
	rp := h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/reviews/%d/reply", rid)), map[string]any{"reply": "谢谢支持"})
	if rp["reply"] != "谢谢支持" || rp["replied_at"] == nil {
		t.Fatalf("reply: %v", rp)
	}
	h.must(400, "ownerA", "POST", h.conA(fmt.Sprintf("/reviews/%d/reply", rid)), map[string]any{"reply": "再回一次"})
	h.wantNotices("buyer", "boost.review_replied")
	if logs, _ := h.logs("ownerA", h.conA("/audit-logs")); len(logs) == 0 || logs[0]["action"] != "boost.review_reply" {
		t.Fatalf("audit: %v", logs)
	}

	// 跨店铺列表带店铺评分
	item3 := id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "sale", "title": "第三个号", "active": true, "price_cents": 2000, "account": saleAccount,
	}))
	m := h.must(200, "", "GET", "/market/games/wzry/boost-items?kind=sale", nil)
	if rt := m["items"].([]any)[0].(map[string]any)["shop"].(map[string]any)["rating"].(map[string]any); rt["count"].(float64) != 2 || rt["avg"].(float64) != 4 {
		t.Fatalf("browse rating: %v", m)
	}

	// 完成超过 30 天不能评价
	o3 := h.saleOrder("buyer", item3)
	h.must(200, "buyer", "POST", me(o3, "/confirm"), nil)
	h.skew.Store(int64(31 * 24 * time.Hour))
	h.must(400, "buyer", "POST", me(o3, "/review"), review)
}
