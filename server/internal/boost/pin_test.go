package boost_test

import (
	"fmt"
	"reflect"
	"testing"
)

// 商品置顶：置顶的排在店铺页和商家后台最前，后置顶的更靠前；取消置顶回到按发布先后；修改商品不影响置顶。
func TestPinItem(t *testing.T) {
	h := setup(t, 0)
	a, b, c := h.item(), h.item(), h.item()
	order := func(path, user string) []uint64 {
		var ids []uint64
		for _, it := range h.must(200, user, "GET", path, nil)["items"].([]any) {
			ids = append(ids, uint64(it.(map[string]any)["id"].(float64)))
		}
		return ids
	}
	want := func(ids ...uint64) {
		t.Helper()
		if got := order("/market/shops/a-boost/boost-items", ""); !reflect.DeepEqual(got, ids) {
			t.Fatalf("shop order = %v, want %v", got, ids)
		}
		if got := order(h.conA("/boost-items"), "ownerA"); !reflect.DeepEqual(got, ids) {
			t.Fatalf("console order = %v, want %v", got, ids)
		}
	}
	pin := func(id uint64, pinned bool) map[string]any {
		return h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d/pin", id)), map[string]any{"pinned": pinned})
	}

	want(a, b, c)
	if it := pin(c, true); it["pinned"] != true {
		t.Fatalf("pin: %v", it)
	}
	want(c, a, b)
	pin(b, true)
	want(b, c, a)
	if it := pin(b, false); it["pinned"] != false {
		t.Fatalf("unpin: %v", it)
	}
	want(c, a, b)

	// 修改商品不影响置顶
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", c)), map[string]any{
		"title": "王者上分（改）", "hours_per_step": 12, "require_account": true, "active": true,
		"step_prices": map[string]int64{"白银": 2000, "黄金": 3000, "铂金": 4000, "钻石": 5000},
	})
	want(c, a, b)

	// 别的商家改不了
	h.must(404, "ownerB", "PUT", h.conB(fmt.Sprintf("/boost-items/%d/pin", a)), map[string]any{"pinned": true})
	want(c, a, b)
}
