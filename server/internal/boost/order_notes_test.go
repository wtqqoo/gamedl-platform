package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestOrderNote(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "黄金")
	path := h.conA(fmt.Sprintf("/boost-orders/%d/note", oid))
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})

	if n := h.must(200, "ownerA", "GET", path, nil); n["content"] != "" || n["updated_at"] != nil {
		t.Fatalf("empty note: %v", n)
	}
	h.must(400, "ownerA", "PUT", path, map[string]any{"content": strings.Repeat("长", 501)})
	h.must(403, "buyer2", "PUT", path, map[string]any{"content": "客服不能改"})
	h.must(404, "ownerB", "GET", h.conB(fmt.Sprintf("/boost-orders/%d/note", oid)), nil)
	h.must(404, "ownerB", "PUT", h.conB(fmt.Sprintf("/boost-orders/%d/note", oid)), map[string]any{"content": "x"})

	n := h.must(200, "ownerA", "PUT", path, map[string]any{"content": " 买家要求晚上 10 点后上号 "})
	if n["content"] != "买家要求晚上 10 点后上号" || n["updated_at"] == nil || n["updated_by_name"] == "" {
		t.Fatalf("saved: %v", n)
	}
	// 客服能看
	if n := h.must(200, "buyer2", "GET", path, nil); n["content"] != "买家要求晚上 10 点后上号" {
		t.Fatalf("staff view: %v", n)
	}
	// 买家、打手、平台的订单详情里都没有
	for _, v := range []struct{ user, path string }{
		{"buyer", me(oid, "")}, {"admin", fmt.Sprintf("/admin/boost-orders/%d", oid)},
	} {
		raw := fmt.Sprint(h.must(200, v.user, "GET", v.path, nil))
		if strings.Contains(raw, "10 点后上号") {
			t.Fatalf("%s sees the note: %s", v.user, raw)
		}
	}
	// 清空
	if n := h.must(200, "ownerA", "PUT", path, map[string]any{"content": ""}); n["content"] != "" {
		t.Fatalf("cleared: %v", n)
	}
	h.must(404, "ownerA", "GET", h.conA("/boost-orders/999999/note"), nil)
}
