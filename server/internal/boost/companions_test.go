package boost_test

import (
	"fmt"
	"testing"
)

func TestCompanionPick(t *testing.T) {
	h := setup(t, 0)
	item := h.companionItem()
	aq := h.boosters() // 阿强；阿伟是 A 的另一位打手，小B 在 B 店
	var awei uint64
	for _, b := range h.must(200, "ownerA", "GET", h.conA("/boosters"), nil)["items"].([]any) {
		if m := b.(map[string]any); m["nickname"] == "阿伟" {
			awei = id(m)
		}
	}
	companions := func() []any {
		return h.must(200, "", "GET", "/market/shops/a-boost/companions", nil)["items"].([]any)
	}
	if n := len(companions()); n != 0 {
		t.Fatalf("no one listed yet, got %d", n)
	}

	// 打手编辑主页：公开前要有头像；介绍不能留联系方式；头像要是自己上传的
	h.must(400, "boosterA", "PUT", "/booster/profile", map[string]any{"intro": "国服李白", "listed": true})
	h.must(400, "boosterA", "PUT", "/booster/profile", map[string]any{"avatar_url": h.uploadFor("boosterA", "shop"), "intro": "加微信 abc12345 带你飞", "listed": true})
	h.must(400, "boosterA", "PUT", "/booster/profile", map[string]any{"avatar_url": h.uploadFor("boosterA2", "shop"), "listed": true})
	h.must(403, "buyer", "PUT", "/booster/profile", map[string]any{"intro": "x"})
	avatar := h.uploadFor("boosterA", "shop")
	b := h.must(200, "boosterA", "PUT", "/booster/profile", map[string]any{"avatar_url": avatar, "intro": "国服李白，声音好听", "listed": true})
	if b["listed"] != true || b["avatar_url"] != avatar {
		t.Fatalf("profile: %v", b)
	}
	cs := companions()
	if len(cs) != 1 || cs[0].(map[string]any)["nickname"] != "阿强" || cs[0].(map[string]any)["intro"] != "国服李白，声音好听" {
		t.Fatalf("companions: %v", cs)
	}

	// 点名下单：只能点公开了主页的本店在职打手，只能用于陪玩
	order := func(want int, booster uint64) map[string]any {
		return h.must(want, "buyer", "POST", "/market/boost/orders", map[string]any{
			"item_id": item, "server": "微信区", "hours": 2, "note": "游戏昵称 小李", "booster_id": booster})
	}
	order(400, awei) // 阿伟没公开主页
	var xiaoB uint64
	for _, b := range h.must(200, "ownerB", "GET", h.conB("/boosters"), nil)["items"].([]any) {
		xiaoB = id(b.(map[string]any))
	}
	order(400, xiaoB) // 别家的打手
	h.must(400, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": h.item(), "server": "微信区", "from_rank": "黄金", "to_rank": "铂金",
		"booster_id": aq, "account": map[string]any{"account": "a", "password": "p"}})
	o := order(201, aq)
	if o["designated_booster_id"].(float64) != float64(aq) || o["designated_nickname"] != "阿强" || o["title"] != "王者荣耀 陪玩 2 小时（点名 阿强）" {
		t.Fatalf("order: %v", o)
	}
	no := o["order_no"].(string)
	h.must(200, "buyer", "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, "buyer", "POST", "/pay/mock/"+no+"/confirm", nil)
	oid := id(o)

	// 只通知被点的陪玩师；只有 Ta 能在待接单里看到、能接；店铺也只能派给 Ta
	h.wantNotices("boosterA", "boost.paid")
	h.wantNotices("boosterA2")
	pool := func(user string) int { return len(h.must(200, user, "GET", "/booster/pool", nil)["items"].([]any)) }
	if pool("boosterA2") != 0 || pool("boosterA") != 1 {
		t.Fatalf("pool: A2 %d, A %d", pool("boosterA2"), pool("boosterA"))
	}
	h.must(404, "boosterA2", "POST", bo(oid, "/accept"), nil)
	h.must(409, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/assign", oid)), map[string]any{"booster_id": awei})
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.status("buyer", me(oid, ""), "in_progress")

	// 没点名的单所有打手都能看到
	plain := h.companionOrder("buyer", item, 1)
	if pool("boosterA2") != 1 {
		t.Fatalf("plain order should be in A2's pool")
	}
	h.must(200, "boosterA2", "POST", bo(plain, "/accept"), nil)

	// 店铺撤下主页：不再出现在列表里，也不能再被点名；打手自己可以重新公开
	h.must(400, "ownerA", "PATCH", h.conA(fmt.Sprintf("/boosters/%d", aq)), map[string]any{"listed": true})
	if b := h.must(200, "ownerA", "PATCH", h.conA(fmt.Sprintf("/boosters/%d", aq)), map[string]any{"listed": false}); b["listed"] != false {
		t.Fatalf("hide: %v", b)
	}
	if len(companions()) != 0 {
		t.Fatalf("hidden booster still listed")
	}
	order(400, aq)
	logs, _ := h.logs("ownerA", h.conA("/audit-logs"))
	if len(logs) == 0 || logs[0]["summary"] != "撤下打手 阿强 的陪玩师主页" {
		t.Fatalf("audit: %v", logs)
	}
	h.must(200, "boosterA", "PUT", "/booster/profile", map[string]any{"avatar_url": avatar, "intro": "国服李白", "listed": true})
	// 停用的打手不出现
	h.must(200, "ownerA", "PATCH", h.conA(fmt.Sprintf("/boosters/%d", aq)), map[string]any{"status": "suspended"})
	if len(companions()) != 0 {
		t.Fatalf("suspended booster still listed")
	}
}
