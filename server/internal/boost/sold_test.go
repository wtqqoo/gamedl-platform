package boost_test

import "testing"

func TestSoldCount(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	h.companionItem()
	sold := func() float64 {
		its := h.must(200, "", "GET", "/market/shops/a-boost/boost-items?game=wzry", nil)["items"].([]any)
		for _, it := range its {
			if m := it.(map[string]any); id(m) == item {
				return m["sold_count"].(float64)
			}
		}
		t.Fatal("item not listed")
		return 0
	}
	if n := sold(); n != 0 {
		t.Fatalf("before: %v", n)
	}
	// 完成一单算一单；付款了还没完成的不算
	done := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(done, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(done, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(done, "/confirm"), nil)
	h.paidOrder("buyer2", item, "白银", "黄金")
	if n := sold(); n != 1 {
		t.Fatalf("after: %v", n)
	}
	// 市场列表也带上
	its := h.must(200, "", "GET", "/market/games/wzry/boost-items?kind=companion", nil)["items"].([]any)
	if len(its) != 1 || its[0].(map[string]any)["sold_count"] != float64(0) {
		t.Fatalf("browse: %v", its)
	}
}
