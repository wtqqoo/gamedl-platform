package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestShopConsult(t *testing.T) {
	h := setup(t, 0)
	b := newBot(t)
	h.must(200, "ownerA", "PUT", h.conA("/webhook"), map[string]any{"url": b.URL})
	pushes := h.pushCount(h.tenantA)
	shop := fmt.Sprintf("/me/consults/%d/messages", h.shopA)

	// 还没说过话
	pg := h.must(200, "buyer", "GET", shop, nil)
	if c := pg["consult"].(map[string]any); c["id"] != 0.0 || c["shop_name"] == "" || len(pg["items"].([]any)) != 0 {
		t.Fatalf("empty consult: %v", pg)
	}
	h.must(400, "buyer", "POST", shop, map[string]any{"content": "  "})
	h.must(400, "buyer", "POST", shop, map[string]any{"content": strings.Repeat("字", 501)})
	h.must(404, "buyer", "POST", "/me/consults/999999/messages", map[string]any{"content": "在吗"})

	// 买家连发两条：店铺只收到一条通知、群里只推一条；联系方式打码
	m := h.must(201, "buyer", "POST", shop, map[string]any{"content": "能打星耀吗？加我微信 abc12345"})
	if strings.Contains(m["content"].(string), "abc12345") {
		t.Fatalf("contact not masked: %v", m)
	}
	h.must(201, "buyer", "POST", shop, map[string]any{"content": "今晚能开始吗"})
	count := func(user, kind string) int {
		n := 0
		for _, x := range h.must(200, user, "GET", "/me/notifications", nil)["items"].([]any) {
			if x.(map[string]any)["kind"] == kind {
				n++
			}
		}
		return n
	}
	if n := count("ownerA", "consult.buyer"); n != 1 {
		t.Fatalf("owner consult notices = %d", n)
	}
	if n := h.pushCount(h.tenantA); n != pushes+1 {
		t.Fatalf("pushes = %d, before %d", n, pushes)
	}
	h.dispatch(1)
	if txt := b.texts(); !strings.Contains(txt[len(txt)-1], "有买家咨询") {
		t.Fatalf("push text: %v", txt)
	}

	// 店铺看列表：一段对话，2 条未读，预览是最后一条
	list := h.must(200, "ownerA", "GET", h.conA("/consults"), nil)["items"].([]any)
	c := list[0].(map[string]any)
	if len(list) != 1 || c["unread"] != 2.0 || c["last_preview"] != "今晚能开始吗" || c["buyer_name"] == "" {
		t.Fatalf("tenant list: %v", list)
	}
	cid := id(c)
	path := h.conA(fmt.Sprintf("/consults/%d/messages", cid))
	h.must(404, "ownerB", "GET", h.conB(fmt.Sprintf("/consults/%d/messages", cid)), nil) // 别家看不到
	if items := h.must(200, "ownerA", "GET", path, nil)["items"].([]any); len(items) != 2 {
		t.Fatalf("tenant messages: %v", items)
	}
	if c := h.must(200, "ownerA", "GET", h.conA("/consults"), nil)["items"].([]any)[0].(map[string]any); c["unread"] != 0.0 {
		t.Fatalf("unread not cleared: %v", c)
	}

	// 店铺回复两条：买家只收到一条通知；买家列表里有店铺名和未读
	r := h.must(201, "ownerA", "POST", path, map[string]any{"content": "可以，今晚 8 点开始"})
	h.must(201, "ownerA", "POST", path, map[string]any{"content": "直接下单就行"})
	if n := count("buyer", "consult.reply"); n != 1 {
		t.Fatalf("buyer reply notices = %d", n)
	}
	mine := h.must(200, "buyer", "GET", "/me/consults", nil)["items"].([]any)[0].(map[string]any)
	if mine["unread"] != 2.0 || mine["shop_name"] == "" || mine["buyer_name"] != nil {
		t.Fatalf("buyer list: %v", mine)
	}
	// 轮询：after 之后只有新的一条；打开后未读清零
	after := uint64(r["id"].(float64))
	if items := h.must(200, "buyer", "GET", fmt.Sprintf("%s?after=%d", shop, after), nil)["items"].([]any); len(items) != 1 {
		t.Fatalf("after: %v", items)
	}
	if mine := h.must(200, "buyer", "GET", "/me/consults", nil)["items"].([]any)[0].(map[string]any); mine["unread"] != 0.0 {
		t.Fatalf("buyer unread not cleared: %v", mine)
	}
	// 别的买家看不到这段对话
	if pg := h.must(200, "buyer2", "GET", shop, nil); len(pg["items"].([]any)) != 0 {
		t.Fatalf("other buyer sees messages: %v", pg)
	}

	// 频率限制：一分钟最多 20 条
	for i := 0; i < 18; i++ {
		h.must(201, "buyer", "POST", shop, map[string]any{"content": fmt.Sprintf("第 %d 条", i)})
	}
	h.must(400, "buyer", "POST", shop, map[string]any{"content": "太快了"})
}
