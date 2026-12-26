package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestPlatformMessage(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	path := fmt.Sprintf("/admin/boost-orders/%d/messages", oid)
	say := map[string]any{"content": "平台客服介入：请打手补一张当前段位截图，加微信 abc12345 的不算"}

	h.must(403, "ownerA", "POST", path, say)
	h.must(403, "buyer", "POST", path, say)
	m := h.must(201, "admin", "POST", path, say)
	if m["sender_role"] != "platform" || strings.Contains(m["content"].(string), "abc12345") {
		t.Fatalf("platform message: %v", m)
	}
	// 三方都看得到，都收到“平台客服发来新消息”
	for _, view := range []struct{ user, path string }{
		{"buyer", me(oid, "/messages")}, {"boosterA", bo(oid, "/messages")}, {"ownerA", h.conA(fmt.Sprintf("/boost-orders/%d/messages", oid))}, {"admin", path},
	} {
		got := msgs(h.must(200, view.user, "GET", view.path, nil))
		if len(got) != 1 || !strings.HasPrefix(got[0], "platform:平台客服介入") {
			t.Fatalf("%s sees %v", view.user, got)
		}
	}
	for _, u := range []string{"buyer", "boosterA", "ownerA"} {
		ns := h.msgNotices(u)
		if len(ns) != 1 || ns[0]["title"] != "平台客服发来新消息" {
			t.Fatalf("%s notices %v", u, ns)
		}
	}
	h.must(404, "admin", "POST", "/admin/boost-orders/999999/messages", say)
}
