package boost_test

import (
	"fmt"
	"testing"

	"gameplatform/internal/contact"
)

// 联系方式：消息、评价、回复、下单备注里自动隐藏；店铺和商品里直接拒绝。
func TestContactGuard(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()

	// 店铺、商品不能留联系方式
	h.must(400, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d", h.shopA)), map[string]any{"name": "A 代练", "intro": "接单加微信 shop_a888"})
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d", h.shopA)), map[string]any{"name": "A 代练", "intro": "微信区、QQ 区都接"})
	base := map[string]any{"shop_id": h.shopA, "game_id": h.game, "title": "王者代练", "hours_per_step": 12, "active": true, "step_prices": map[string]int64{"白银": 2000}}
	base["description"] = "急单打 13800138000"
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base)
	base["description"] = "QQ 区、微信区都能打"
	h.must(201, "ownerA", "POST", h.conA("/boost-items"), base)

	// 下单备注
	no := h.must(201, "buyer", "POST", "/market/boost/orders", map[string]any{
		"item_id": item, "from_rank": "白银", "to_rank": "黄金", "server": "微信区", "note": "有事打我电话 139-1234-5678",
		"account": account,
	})
	if no["buyer_note"] != "有事打我电话 "+contact.Hidden {
		t.Fatalf("note: %v", no["buyer_note"])
	}

	// 消息
	oid := h.paidOrder("buyer", item, "白银", "黄金")
	m := h.must(201, "buyer", "POST", me(oid, "/messages"), map[string]any{"content": "加我QQ 12345678 细聊"})
	if m["content"] != "加我"+contact.Hidden+" 细聊" {
		t.Fatalf("message: %v", m)
	}
	if n := h.msgNotices("ownerA"); len(n) != 1 || n[0]["body"] != "王者荣耀 代练 白银→黄金：加我"+contact.Hidden+" 细聊" {
		t.Fatalf("notice keeps the number: %v", n)
	}

	// 评价和回复
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	r := h.must(201, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 5, "content": "很快，下次直接找 vx: dalian2026"})
	if r["content"] != "很快，下次直接找 "+contact.Hidden {
		t.Fatalf("review: %v", r)
	}
	r = h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/reviews/%d/reply", id(r))), map[string]any{"reply": "谢谢！老板加微信 boss_8888 有优惠"})
	if r["reply"] != "谢谢！老板加"+contact.Hidden+" 有优惠" {
		t.Fatalf("reply: %v", r)
	}
}
