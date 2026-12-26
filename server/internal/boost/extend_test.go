package boost_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestExtendDeadline(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	ext := map[string]any{"hours": 12, "reason": "对面连胜，今晚再打几局"}

	h.must(404, "boosterA", "POST", bo(oid, "/extend"), ext) // 接单前不是他的单
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	d0, _ := time.Parse(time.RFC3339, h.must(200, "buyer", "GET", me(oid, ""), nil)["deadline_at"].(string))

	h.must(400, "boosterA", "POST", bo(oid, "/extend"), map[string]any{"hours": 0, "reason": "x"})
	h.must(400, "boosterA", "POST", bo(oid, "/extend"), map[string]any{"hours": 73, "reason": "x"})
	h.must(400, "boosterA", "POST", bo(oid, "/extend"), map[string]any{"hours": 12, "reason": " "})
	h.must(404, "boosterA2", "POST", bo(oid, "/extend"), ext)    // 不是他的单
	h.must(400, "buyer", "POST", me(oid, "/extend/accept"), nil) // 还没有申请

	h.must(200, "boosterA", "POST", bo(oid, "/extend"), ext)
	d := h.must(200, "buyer", "GET", me(oid, ""), nil)
	e, _ := d["extend"].(map[string]any)
	if e == nil || e["hours"] != 12.0 || e["role"] != "booster" || !strings.Contains(e["reason"].(string), "对面连胜") {
		t.Fatalf("pending extend: %v", d["extend"])
	}
	// 买家收到通知
	found := false
	for _, n := range h.must(200, "buyer", "GET", "/me/notifications", nil)["items"].([]any) {
		found = found || n.(map[string]any)["kind"] == "boost.extend_requested"
	}
	if !found {
		t.Fatal("buyer not notified")
	}
	// 店铺再申请一次会覆盖
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/extend", oid)), map[string]any{"hours": 6, "reason": "打手今晚有事，明天继续"})
	h.must(404, "ownerB", "POST", h.conB(fmt.Sprintf("/boost-orders/%d/extend", oid)), ext)
	if e := h.must(200, "buyer", "GET", me(oid, ""), nil)["extend"].(map[string]any); e["hours"] != 6.0 || e["role"] != "tenant" {
		t.Fatalf("overwritten extend: %v", e)
	}
	h.must(404, "buyer2", "POST", me(oid, "/extend/accept"), nil)

	// 同意：截止时间往后 6 小时，申请清掉，打手收到通知
	o := h.must(200, "buyer", "POST", me(oid, "/extend/accept"), nil)
	d1, _ := time.Parse(time.RFC3339, o["deadline_at"].(string))
	if d1.Sub(d0) != 6*time.Hour {
		t.Fatalf("deadline moved %v", d1.Sub(d0))
	}
	if d := h.must(200, "buyer", "GET", me(oid, ""), nil); d["extend"] != nil {
		t.Fatalf("extend not cleared: %v", d["extend"])
	}
	found = false
	for _, n := range h.must(200, "boosterA", "GET", "/me/notifications", nil)["items"].([]any) {
		found = found || n.(map[string]any)["kind"] == "boost.extend_accepted"
	}
	if !found {
		t.Fatal("booster not notified of accept")
	}

	// 拒绝：截止时间不变
	h.must(200, "boosterA", "POST", bo(oid, "/extend"), ext)
	o = h.must(200, "buyer", "POST", me(oid, "/extend/decline"), nil)
	if d2, _ := time.Parse(time.RFC3339, o["deadline_at"].(string)); !d2.Equal(d1) {
		t.Fatalf("decline moved deadline: %v -> %v", d1, d2)
	}

	// 交付后挂着的申请不再显示，也不能再处理
	h.must(200, "boosterA", "POST", bo(oid, "/extend"), ext)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	if d := h.must(200, "buyer", "GET", me(oid, ""), nil); d["extend"] != nil {
		t.Fatalf("extend shown after delivery: %v", d["extend"])
	}
	h.must(409, "buyer", "POST", me(oid, "/extend/accept"), nil)
}
