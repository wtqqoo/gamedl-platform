package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestReassign(t *testing.T) {
	h := setup(t, 0)
	a := h.boosters()
	var a2, bB uint64
	for _, b := range h.must(200, "ownerA", "GET", h.conA("/boosters"), nil)["items"].([]any) {
		if m := b.(map[string]any); m["nickname"] == "阿伟" {
			a2 = id(m)
		}
	}
	for _, b := range h.must(200, "ownerB", "GET", h.conB("/boosters"), nil)["items"].([]any) {
		bB = id(b.(map[string]any))
	}
	if a2 == 0 || bB == 0 {
		t.Fatal("boosters not found")
	}
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	path := h.conA(fmt.Sprintf("/boost-orders/%d/reassign", oid))

	// 待接单的不能改派（用派单）
	h.must(409, "ownerA", "POST", path, map[string]any{"booster_id": a2, "reason": "原打手请假"})
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	deadline := h.must(200, "buyer", "GET", me(oid, ""), nil)["deadline_at"]

	h.must(400, "ownerA", "POST", path, map[string]any{"booster_id": a2, "reason": "  "})                     // 必须写原因
	h.must(400, "ownerA", "POST", path, map[string]any{"booster_id": a2, "reason": strings.Repeat("字", 101)}) // 太长
	h.must(400, "ownerA", "POST", path, map[string]any{"booster_id": a, "reason": "换人"})                      // 已经是他
	h.must(403, "ownerA", "POST", path, map[string]any{"booster_id": bB, "reason": "换人"})                     // 别家的打手
	h.must(404, "ownerB", "POST", h.conB(fmt.Sprintf("/boost-orders/%d/reassign", oid)), map[string]any{"booster_id": bB, "reason": "换人"})

	o := h.must(200, "ownerA", "POST", path, map[string]any{"booster_id": a2, "reason": "阿强临时有事，加我微信 abc12345 联系"})
	if id(map[string]any{"id": o["booster_id"]}) != a2 || o["status"] != "in_progress" || o["deadline_at"] != deadline {
		t.Fatalf("reassigned: %v", o)
	}

	// 账号只给新打手看；原打手看不到这笔订单了
	h.must(404, "boosterA", "GET", bo(oid, "/credential"), nil)
	h.must(200, "boosterA2", "GET", bo(oid, "/credential"), nil)
	h.must(404, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))

	// 操作记录写着原因（联系方式打码），买家看得到
	var note string
	for _, e := range h.must(200, "buyer", "GET", me(oid, ""), nil)["events"].([]any) {
		if m := e.(map[string]any); m["type"] == "reassigned" {
			note = m["note"].(string)
		}
	}
	if !strings.Contains(note, "改派给 阿伟") || !strings.Contains(note, "阿强临时有事") || strings.Contains(note, "abc12345") {
		t.Fatalf("event note: %q", note)
	}

	// 通知：买家、新打手收到“更换打手”，原打手收到“已改派给别人”
	kinds := func(user string) map[string]bool {
		out := map[string]bool{}
		for _, n := range h.must(200, user, "GET", "/me/notifications", nil)["items"].([]any) {
			out[n.(map[string]any)["kind"].(string)] = true
		}
		return out
	}
	if !kinds("buyer")["boost.reassigned"] || !kinds("boosterA2")["boost.reassigned"] || !kinds("boosterA")["boost.reassigned_away"] {
		t.Fatalf("notices: buyer %v, A2 %v, A %v", kinds("buyer"), kinds("boosterA2"), kinds("boosterA"))
	}

	// 新打手可以照常交付
	h.must(200, "boosterA2", "POST", bo(oid, "/deliver"), h.shot("boosterA2"))
}
