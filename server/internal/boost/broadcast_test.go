package boost_test

import (
	"fmt"
	"testing"
)

func TestBroadcast(t *testing.T) {
	h := setup(t, 0)
	h.boosters() // A 店阿强、阿伟，B 店一个
	msg := map[string]any{"audience": "merchants", "title": "春节期间提现安排", "body": "2 月 8 日到 2 月 15 日提现暂停审核，节后依次处理。"}

	h.must(403, "ownerA", "POST", "/admin/broadcasts", msg)
	h.must(403, "ownerA", "GET", "/admin/broadcasts", nil)
	h.must(400, "admin", "POST", "/admin/broadcasts", map[string]any{"audience": "buyers", "title": "x", "body": "y"})
	h.must(400, "admin", "POST", "/admin/broadcasts", map[string]any{"audience": "merchants", "title": " ", "body": "y"})
	h.must(400, "admin", "POST", "/admin/broadcasts", map[string]any{"audience": "merchants", "title": "x", "body": ""})

	counts := h.must(200, "admin", "GET", "/admin/broadcasts", nil)["audience_counts"].(map[string]any)
	if counts["merchants"] != 2.0 || counts["boosters"] != 3.0 {
		t.Fatalf("counts: %v", counts)
	}

	b := h.must(201, "admin", "POST", "/admin/broadcasts", msg)
	if b["recipients"] != 2.0 || b["audience"] != "merchants" {
		t.Fatalf("broadcast: %v", b)
	}
	latest := func(user string) map[string]any {
		items := h.must(200, user, "GET", "/me/notifications", nil)["items"].([]any)
		if len(items) == 0 {
			return nil
		}
		return items[0].(map[string]any)
	}
	for _, u := range []string{"ownerA", "ownerB"} {
		if n := latest(u); n == nil || n["kind"] != "platform.broadcast" || n["title"] != "春节期间提现安排" || n["ref_type"] != "platform_broadcast" {
			t.Fatalf("%s notice: %v", u, n)
		}
	}
	if n := latest("boosterA"); n != nil && n["kind"] == "platform.broadcast" {
		t.Fatal("booster got merchants broadcast")
	}

	// 被暂停的商家收不到；暂停接单的打手收不到
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantB), map[string]any{"status": "suspended"})
	var a2 uint64
	for _, x := range h.must(200, "ownerA", "GET", h.conA("/boosters"), nil)["items"].([]any) {
		if x.(map[string]any)["nickname"] == "阿伟" {
			a2 = id(x.(map[string]any))
		}
	}
	h.must(200, "ownerA", "PATCH", h.conA(fmt.Sprintf("/boosters/%d", a2)), map[string]any{"status": "suspended"})
	b = h.must(201, "admin", "POST", "/admin/broadcasts", map[string]any{"audience": "boosters", "title": "新版接单规则", "body": "接单后 30 分钟内要联系买家。"})
	if b["recipients"] != 1.0 {
		t.Fatalf("boosters broadcast recipients: %v", b["recipients"])
	}
	if n := latest("boosterA"); n == nil || n["title"] != "新版接单规则" {
		t.Fatalf("boosterA notice: %v", n)
	}
	if n := latest("boosterA2"); n != nil && n["title"] == "新版接单规则" {
		t.Fatal("suspended booster got broadcast")
	}

	list := h.must(200, "admin", "GET", "/admin/broadcasts", nil)["items"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["title"] != "新版接单规则" {
		t.Fatalf("history: %v", list)
	}
}
