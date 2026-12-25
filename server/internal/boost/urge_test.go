package boost_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestUrge(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	oid := h.paidOrder("buyer", item, "白银", "黄金")
	urge := func(user string, id uint64) (int, string) {
		code, m := h.call(h.tok[user], "POST", me(id, "/urge"), nil)
		return code, fmt.Sprint(m["error"])
	}
	clear := func(users ...string) {
		for _, u := range users {
			h.must(204, u, "POST", "/me/notifications/read", nil)
		}
	}
	unread := func(user string) int {
		return int(h.must(200, user, "GET", "/me/notifications/unread-count", nil)["count"].(float64))
	}
	clear("ownerA", "boosterA", "boosterA2")

	// 刚付款不能催；别人的订单看不到
	if code, msg := urge("buyer", oid); code != 400 || !strings.Contains(msg, "10 分钟后") {
		t.Fatalf("too early: %d %s", code, msg)
	}
	if code, _ := urge("buyer2", oid); code != 404 {
		t.Fatalf("other buyer: %d", code)
	}

	// 11 分钟后催：商家收到，打手还没接单不打扰
	h.skew.Store(int64(11 * time.Minute))
	h.must(200, "buyer", "POST", me(oid, "/urge"), nil)
	if unread("ownerA") != 1 || unread("boosterA") != 0 {
		t.Fatalf("waiting urge notices: owner %d booster %d", unread("ownerA"), unread("boosterA"))
	}
	if code, msg := urge("buyer", oid); code != 400 || !strings.Contains(msg, "60 分钟后") {
		t.Fatalf("again: %d %s", code, msg)
	}

	// 接单后一小时内还不能催；过了一小时催，打手和商家都收到
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	clear("ownerA", "boosterA")
	if code, _ := urge("buyer", oid); code != 400 {
		t.Fatalf("within hour after accept: %d", code)
	}
	h.skew.Store(int64(72 * time.Minute))
	o := h.must(200, "buyer", "POST", me(oid, "/urge"), nil)
	if o["status"] != "in_progress" {
		t.Fatalf("status changed: %v", o)
	}
	if unread("ownerA") != 1 || unread("boosterA") != 1 || unread("boosterA2") != 0 {
		t.Fatalf("in progress urge notices: owner %d booster %d other %d", unread("ownerA"), unread("boosterA"), unread("boosterA2"))
	}
	d := h.must(200, "buyer", "GET", me(oid, ""), nil)
	n := 0
	for _, e := range d["events"].([]any) {
		if e.(map[string]any)["type"] == "urged" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("urged events = %d", n)
	}

	// 交付后不能催
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.skew.Store(int64(3 * time.Hour))
	if code, _ := urge("buyer", oid); code != 409 {
		t.Fatalf("delivered: %d", code)
	}
}
