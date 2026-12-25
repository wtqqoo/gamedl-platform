package boost_test

import (
	"fmt"
	"testing"
)

func TestTenantReviewFilter(t *testing.T) {
	h := setup(t, 0)
	h.saleItem() // 开通卖号
	rate := func(buyer, title string, rating int) uint64 {
		item := id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
			"shop_id": h.shopA, "game_id": h.game, "kind": "sale", "title": title, "active": true, "price_cents": 2000, "account": saleAccount,
		}))
		oid := h.saleOrder(buyer, item)
		h.must(200, buyer, "POST", me(oid, "/confirm"), nil)
		return id(h.must(201, buyer, "POST", me(oid, "/review"), map[string]any{"rating": rating}))
	}
	good := rate("buyer", "好号", 5)
	bad := rate("buyer2", "一般的号", 3)
	worst := rate("buyer", "差号", 1)
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/reviews/%d/reply", worst)), map[string]any{"reply": "抱歉，已联系买家处理"})

	ids := func(filter string) []uint64 {
		var out []uint64
		for _, r := range h.must(200, "ownerA", "GET", h.conA("/reviews?filter="+filter), nil)["items"].([]any) {
			out = append(out, id(r.(map[string]any)))
		}
		return out
	}
	if got := ids(""); len(got) != 3 {
		t.Fatalf("all: %v", got)
	}
	if got := ids("bad"); fmt.Sprint(got) != fmt.Sprint([]uint64{worst, bad}) {
		t.Fatalf("bad: %v", got)
	}
	if got := ids("unreplied"); fmt.Sprint(got) != fmt.Sprint([]uint64{bad, good}) {
		t.Fatalf("unreplied: %v", got)
	}
	h.must(400, "ownerA", "GET", h.conA("/reviews?filter=x"), nil)
}
