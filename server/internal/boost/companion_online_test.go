package boost_test

import (
	"fmt"
	"testing"
	"time"
)

func TestCompanionOnline(t *testing.T) {
	h := setup(t, 0)
	h.companionItem()
	h.boosters()
	for _, u := range []string{"boosterA", "boosterA2"} {
		h.must(200, u, "PUT", "/booster/profile", map[string]any{"avatar_url": h.uploadFor(u, "shop"), "intro": "开黑", "listed": true})
	}
	list := func() (names []string, online []bool) {
		t.Helper()
		for _, v := range h.must(200, "", "GET", "/market/shops/a-boost/companions", nil)["items"].([]any) {
			c := v.(map[string]any)
			names = append(names, c["nickname"].(string))
			online = append(online, c["online"].(bool))
		}
		return names, online
	}
	if n, o := list(); fmt.Sprint(n, o) != "[阿强 阿伟] [false false]" {
		t.Fatalf("start: %v %v", n, o)
	}

	// 阿伟上线：排到前面；返回自动下线时间
	b := h.must(200, "boosterA2", "PUT", "/booster/online", map[string]any{"online": true})
	until, err := time.Parse(time.RFC3339, b["online_until"].(string))
	if err != nil || until.Sub(time.Now()) < 7*time.Hour || until.Sub(time.Now()) > 9*time.Hour {
		t.Fatalf("online_until: %v %v", b["online_until"], err)
	}
	if n, o := list(); fmt.Sprint(n, o) != "[阿伟 阿强] [true false]" {
		t.Fatalf("online: %v %v", n, o)
	}
	if me := h.must(200, "boosterA2", "GET", "/me/tenants", nil)["booster"].(map[string]any); me["online_until"] == nil {
		t.Fatalf("me: %v", me)
	}

	// 8 小时后自动下线
	h.skew.Store(int64(9 * time.Hour))
	if _, o := list(); fmt.Sprint(o) != "[false false]" {
		t.Fatalf("expired: %v", o)
	}
	h.skew.Store(0)

	// 主动下线
	if b := h.must(200, "boosterA2", "PUT", "/booster/online", map[string]any{"online": false}); b["online_until"] != nil {
		t.Fatalf("offline: %v", b)
	}
	if _, o := list(); fmt.Sprint(o) != "[false false]" {
		t.Fatalf("after offline: %v", o)
	}

	// 不是打手 403；被暂停的不能上线
	h.must(403, "buyer", "PUT", "/booster/online", map[string]any{"online": true})
	var aq uint64
	for _, v := range h.must(200, "ownerA", "GET", h.conA("/boosters"), nil)["items"].([]any) {
		if m := v.(map[string]any); m["nickname"] == "阿强" {
			aq = id(m)
		}
	}
	h.must(200, "ownerA", "PATCH", h.conA(fmt.Sprintf("/boosters/%d", aq)), map[string]any{"status": "suspended"})
	h.must(400, "boosterA", "PUT", "/booster/online", map[string]any{"online": true})
	h.must(200, "boosterA", "PUT", "/booster/online", map[string]any{"online": false})
}
