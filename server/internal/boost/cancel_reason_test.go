package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

// 买家取消时可以带原因，写进订单记录给商家看；联系方式打码；不带也行
func TestCancelReason(t *testing.T) {
	h := setup(t, 0)
	item := h.item()
	o1 := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(400, "buyer", "POST", me(o1, "/cancel"), map[string]any{"reason": strings.Repeat("长", 51)})
	h.must(200, "buyer", "POST", me(o1, "/cancel"), map[string]any{"reason": "等太久没人接，有事打 13812345678"})
	d := h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/boost-orders/%d", o1)), nil)
	var note string
	for _, e := range d["events"].([]any) {
		if e := e.(map[string]any); e["type"] == "refund_requested" {
			note = e["note"].(string)
		}
	}
	if !strings.Contains(note, "买家在接单前取消：等太久没人接，有事打 [联系方式已隐藏]") || strings.Contains(note, "13812345678") {
		t.Fatalf("cancel note = %q", note)
	}

	o2 := h.paidOrder("buyer", item, "白银", "黄金")
	if o := h.must(200, "buyer", "POST", me(o2, "/cancel"), nil); o["status"] != "refunded" {
		t.Fatalf("cancel without body: %v", o)
	}
}
