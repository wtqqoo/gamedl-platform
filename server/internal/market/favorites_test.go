package market_test

import (
	"fmt"
	"testing"
)

func TestFavoriteShops(t *testing.T) {
	h := setup(t)
	w := h.world()
	list := func(user string) []any { return h.must(200, user, "GET", "/me/favorite-shops", nil)["items"].([]any) }
	count := func() float64 {
		return h.must(200, "", "GET", "/market/shops/a-boost", nil)["favorite_count"].(float64)
	}

	h.must(401, "", "PUT", "/me/favorite-shops/a-boost", nil)
	h.must(404, "buyer", "PUT", "/me/favorite-shops/nope", nil)
	if st := h.must(200, "buyer", "GET", "/me/favorite-shops/a-boost", nil); st["favorited"] != false || st["favorite_count"].(float64) != 0 {
		t.Fatalf("initial: %v", st)
	}
	st := h.must(200, "buyer", "PUT", "/me/favorite-shops/a-boost", nil)
	if st["favorited"] != true || st["favorite_count"].(float64) != 1 {
		t.Fatalf("favorite: %v", st)
	}
	h.must(200, "buyer", "PUT", "/me/favorite-shops/a-boost", nil) // 重复收藏没有副作用
	h.must(200, "outsider", "PUT", "/me/favorite-shops/a-boost", nil)
	if n := count(); n != 2 {
		t.Fatalf("count = %v", n)
	}
	if l := list("buyer"); len(l) != 1 || l[0].(map[string]any)["slug"] != "a-boost" {
		t.Fatalf("list: %v", l)
	}

	// 打烊后不在收藏列表里，也不能再收藏；恢复营业后自动回来
	conA := fmt.Sprintf("/console/tenants/%d", w.tenantA)
	h.must(200, "ownerA", "PUT", fmt.Sprintf("%s/shops/%d", conA, w.shopA), map[string]any{"name": "A 代练小店", "status": "closed"})
	if l := list("buyer"); len(l) != 0 {
		t.Fatalf("closed shop listed: %v", l)
	}
	h.must(404, "staffA", "PUT", "/me/favorite-shops/a-boost", nil)
	h.must(200, "ownerA", "PUT", fmt.Sprintf("%s/shops/%d", conA, w.shopA), map[string]any{"name": "A 代练小店", "status": "open"})
	if l := list("buyer"); len(l) != 1 {
		t.Fatalf("reopened shop missing: %v", l)
	}

	st = h.must(200, "buyer", "DELETE", "/me/favorite-shops/a-boost", nil)
	if st["favorited"] != false || st["favorite_count"].(float64) != 1 {
		t.Fatalf("unfavorite: %v", st)
	}
	h.must(200, "buyer", "DELETE", "/me/favorite-shops/a-boost", nil)
	if l := list("buyer"); len(l) != 0 {
		t.Fatalf("list after unfavorite: %v", l)
	}
}
