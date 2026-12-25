package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestShopGreeting(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	put := func(want int, user string, content string) map[string]any {
		return h.must(want, user, "PUT", h.conA(fmt.Sprintf("/shops/%d/greeting", h.shopA)), map[string]any{"content": content})
	}
	list := func() []any { return h.must(200, "ownerA", "GET", h.conA("/greetings"), nil)["items"].([]any) }
	messages := func(oid uint64) []any { return h.must(200, "buyer", "GET", me(oid, "/messages"), nil)["items"].([]any) }

	// 没设置：列表里内容为空，付款后没有消息
	if l := list(); len(l) != 1 || l[0].(map[string]any)["content"] != "" || l[0].(map[string]any)["shop_name"] != "A 代练" {
		t.Fatalf("initial list: %v", l)
	}
	if m := messages(h.paidOrder("buyer", item, "白银", "黄金")); len(m) != 0 {
		t.Fatalf("messages without greeting: %v", m)
	}

	// 校验和权限
	put(400, "ownerA", strings.Repeat("好", 301))
	put(400, "ownerA", "有事加微信 dalian2026")
	h.must(404, "ownerB", "PUT", h.conB(fmt.Sprintf("/shops/%d/greeting", h.shopA)), map[string]any{"content": "hi"}) // 不是 B 的店
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})
	put(403, "buyer2", "hi")
	h.must(403, "buyer2", "GET", h.conA("/greetings"), nil)

	g := put(200, "ownerA", "  感谢下单！打手接单后会在这里联系你。  ")
	if g["content"] != "感谢下单！打手接单后会在这里联系你。" || g["updated_at"] == nil {
		t.Fatalf("saved: %v", g)
	}
	// 付款后自动发一条店铺消息，买家不收到消息通知
	oid := h.paidOrder("buyer", item, "白银", "黄金")
	m := messages(oid)
	if len(m) != 1 || m[0].(map[string]any)["sender_role"] != "shop" || m[0].(map[string]any)["content"] != g["content"] {
		t.Fatalf("greeting message: %v", m)
	}
	if n := h.msgNotices("buyer"); len(n) != 0 {
		t.Fatalf("buyer notified: %v", n)
	}
	// 店铺后台和打手也看得到；买家能接着回复
	if c := h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/boost-orders/%d/messages", oid)), nil)["items"].([]any); len(c) != 1 {
		t.Fatalf("shop view: %v", c)
	}
	h.must(201, "buyer", "POST", me(oid, "/messages"), map[string]any{"content": "好的"})
	if n := h.msgNotices("ownerA"); len(n) != 1 {
		t.Fatalf("owner notices after buyer reply: %v", n)
	}

	// 未付款的订单不发
	unpaid := id(h.order("buyer", item, "白银", "黄金"))
	if c, _ := h.call(h.tok["buyer"], "GET", me(unpaid, "/messages"), nil); c != 200 {
		t.Fatalf("unpaid messages: %d", c)
	} else if m := messages(unpaid); len(m) != 0 {
		t.Fatalf("unpaid got greeting: %v", m)
	}

	// 清空就不再发
	put(200, "ownerA", "")
	if l := list(); l[0].(map[string]any)["content"] != "" {
		t.Fatalf("cleared list: %v", l)
	}
	if m := messages(h.paidOrder("buyer", item, "白银", "黄金")); len(m) != 0 {
		t.Fatalf("messages after clear: %v", m)
	}

	ls, _ := h.logs("ownerA", h.conA("/audit-logs"))
	if got := fmt.Sprint(actions(ls)); !strings.Contains(got, "shop.greeting shop.greeting") {
		t.Fatalf("audit = %v", got)
	}
}
