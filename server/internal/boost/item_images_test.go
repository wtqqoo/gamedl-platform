package boost_test

import (
	"fmt"
	"testing"
)

func TestItemImages(t *testing.T) {
	h := setup(t, 0)
	base := func(images []string) map[string]any {
		return map[string]any{
			"shop_id": h.shopA, "game_id": h.game, "title": "王者上分", "hours_per_step": 12, "active": true,
			"step_prices": map[string]int64{"白银": 2000}, "images": images,
		}
	}
	// 没图时是空数组
	plain := h.must(201, "ownerA", "POST", h.conA("/boost-items"), base(nil))
	if imgs, ok := plain["images"].([]any); !ok || len(imgs) != 0 {
		t.Fatalf("images without pictures: %v", plain["images"])
	}

	a, b := h.uploadFor("ownerA", "shop"), h.uploadFor("ownerA", "shop")
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base([]string{h.uploadFor("ownerA", "evidence")})) // 用途不对
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base([]string{h.uploadFor("buyer", "shop")}))      // 别人传的
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base([]string{"https://evil.example/x.png"}))
	many := make([]string, 10)
	for i := range many {
		many[i] = a
	}
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base(many))

	it := h.must(201, "ownerA", "POST", h.conA("/boost-items"), base([]string{a, b}))
	if fmt.Sprint(it["images"]) != fmt.Sprint([]any{a, b}) {
		t.Fatalf("created images: %v", it["images"])
	}
	// 买家在店铺页能看到
	found := false
	for _, x := range h.must(200, "buyer", "GET", "/market/shops/a-boost/boost-items", nil)["items"].([]any) {
		m := x.(map[string]any)
		found = found || (id(m) == id(it) && len(m["images"].([]any)) == 2)
	}
	if !found {
		t.Fatal("shop page missing images")
	}

	// 同店另一个管理员：保留原图、复制到新商品都行，但不能塞别人的图
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "admin"})
	c := h.uploadFor("buyer2", "shop")
	upd := h.must(200, "buyer2", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", id(it))), base([]string{b, c}))
	if fmt.Sprint(upd["images"]) != fmt.Sprint([]any{b, c}) {
		t.Fatalf("updated images: %v", upd["images"])
	}
	h.must(201, "buyer2", "POST", h.conA("/boost-items"), base([]string{b, c})) // 复制商品
	h.must(400, "buyer2", "POST", h.conA("/boost-items"), base([]string{a}))    // a 已经从商品上删掉了，也不是他传的
	// 清空
	if upd := h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", id(it))), base([]string{})); len(upd["images"].([]any)) != 0 {
		t.Fatalf("cleared images: %v", upd["images"])
	}
}
