package boost_test

import (
	"strings"
	"testing"
)

func TestBuyerUpdateAccount(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	path := me(oid, "/account")
	newCred := map[string]any{"account": " wx_new ", "password": "new-pass-456", "note": "晚上 10 点后别上"}

	h.must(400, "buyer", "PUT", path, map[string]any{"account": "wx_new", "password": ""})
	h.must(400, "buyer", "PUT", path, map[string]any{"account": "wx_new", "password": strings.Repeat("p", 129)})
	h.must(404, "buyer2", "PUT", path, newCred) // 别人的订单

	// 待接单时就能改；还没人接单，不通知打手
	h.must(200, "buyer", "PUT", path, newCred)
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	if c := h.must(200, "boosterA", "GET", bo(oid, "/credential"), nil); c["account"] != "wx_new" || c["password"] != "new-pass-456" || c["note"] != "晚上 10 点后别上" {
		t.Fatalf("credential after update: %v", c)
	}

	// 代练中再改一次，接单打手收到通知
	h.must(200, "buyer", "PUT", path, map[string]any{"account": "wx_new", "password": "third-789"})
	if c := h.must(200, "boosterA", "GET", bo(oid, "/credential"), nil); c["password"] != "third-789" {
		t.Fatalf("credential after 2nd update: %v", c)
	}
	n := 0
	for _, x := range h.must(200, "boosterA", "GET", "/me/notifications", nil)["items"].([]any) {
		if x.(map[string]any)["kind"] == "boost.account_updated" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("booster account_updated notices = %d", n)
	}

	// 操作记录不写账号内容
	for _, e := range h.must(200, "buyer", "GET", me(oid, ""), nil)["events"].([]any) {
		m := e.(map[string]any)
		if m["type"] == "account_updated" && (strings.Contains(m["note"].(string), "third") || strings.Contains(m["note"].(string), "wx_new")) {
			t.Fatalf("event leaks credential: %v", m)
		}
	}

	// 交付后不能再改
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(409, "buyer", "PUT", path, newCred)
}

func TestBuyerUpdateAccountOnlyBoost(t *testing.T) {
	h := setup(t, 0)
	oid := h.rentalOrder("buyer", h.rentalItem(), 2)
	h.must(409, "buyer", "PUT", me(oid, "/account"), map[string]any{"account": "a", "password": "b"})
}
