package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestBlockBuyer(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	oid := h.paidOrder("buyer", item, "白银", "黄金")
	block := func(user string, id uint64) string { return h.conA(fmt.Sprintf("/boost-orders/%d/block-buyer", id)) }

	// 权限：客服、别的商家都不行
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})
	h.must(403, "buyer2", "POST", block("buyer2", oid), nil)
	h.must(404, "ownerB", "POST", block("ownerB", oid), nil)
	h.must(404, "ownerB", "POST", h.conB(fmt.Sprintf("/boost-orders/%d/block-buyer", oid)), nil) // 不是 B 的订单
	h.must(400, "ownerA", "POST", block("ownerA", oid), map[string]any{"note": strings.Repeat("长", 201)})

	h.must(204, "ownerA", "POST", block("ownerA", oid), map[string]any{"note": "恶意申诉，加我 13812345678"})
	h.must(204, "ownerA", "POST", block("ownerA", oid), map[string]any{"note": "恶意申诉"}) // 再拉一次只更新备注
	list := h.must(200, "ownerA", "GET", h.conA("/blocked-buyers"), nil)["items"].([]any)
	if len(list) != 1 {
		t.Fatalf("list = %v", list)
	}
	b := list[0].(map[string]any)
	if b["order_id"] != float64(oid) || b["note"] != "恶意申诉" || b["order_no"] == "" || !strings.Contains(b["order_title"].(string), "代练") {
		t.Fatalf("blocked = %v", b)
	}
	if _, ok := b["phone"]; ok {
		t.Fatal("phone leaked")
	}
	h.must(403, "buyer2", "GET", h.conA("/blocked-buyers"), nil)

	// 被拉黑的买家不能再下单，别的买家照常；已有订单照常进行
	code, m := h.call(h.tok["buyer"], "POST", "/market/boost/orders", map[string]any{
		"item_id": item, "server": "微信区", "from_rank": "白银", "to_rank": "黄金", "account": account, "note": "x",
	})
	if code != 400 || !strings.Contains(fmt.Sprint(m["error"]), "暂时不接你的订单") {
		t.Fatalf("blocked buyer order: %d %v", code, m)
	}
	h.order("buyer2", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)

	// 取消拉黑后又能下单
	buyer := uint64(b["buyer_id"].(float64))
	h.must(404, "ownerB", "DELETE", h.conB(fmt.Sprintf("/blocked-buyers/%d", buyer)), nil)
	h.must(403, "buyer2", "DELETE", h.conA(fmt.Sprintf("/blocked-buyers/%d", buyer)), nil)
	h.must(204, "ownerA", "DELETE", h.conA(fmt.Sprintf("/blocked-buyers/%d", buyer)), nil)
	h.must(404, "ownerA", "DELETE", h.conA(fmt.Sprintf("/blocked-buyers/%d", buyer)), nil)
	h.order("buyer", item, "白银", "黄金")

	// 操作日志
	ls, _ := h.logs("ownerA", h.conA("/audit-logs"))
	got := actions(ls)
	if !strings.Contains(fmt.Sprint(got), "buyer.unblock buyer.block buyer.block") {
		t.Fatalf("audit = %v", got)
	}
}
