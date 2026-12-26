package boost_test

import (
	"context"
	"testing"
	"time"
)

func TestAutoConfirmRemind(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	ctx := context.Background()
	svc := h.bst.Service()

	waiting := h.paidOrder("buyer", h.item(), "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(waiting, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(waiting, "/deliver"), h.shot("boosterA"))
	confirmed := h.paidOrder("buyer", h.item(), "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(confirmed, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(confirmed, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(confirmed, "/confirm"), nil)
	h.must(204, "buyer", "POST", "/me/notifications/read", nil)

	// 刚交付，离自动验收还有 72 小时：不提醒
	if r, err := svc.Sweep(ctx); err != nil || r.AutoReminded != 0 {
		t.Fatalf("early sweep: %+v %v", r, err)
	}
	// 61 小时后还剩 11 小时：只提醒还没确认的那单
	h.skew.Store(int64(61 * time.Hour))
	if r, err := svc.Sweep(ctx); err != nil || r.AutoReminded != 1 {
		t.Fatalf("61h sweep: %+v %v", r, err)
	}
	items := h.must(200, "buyer", "GET", "/me/notifications?unread=1", nil)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("buyer unread = %v", items)
	}
	n := items[0].(map[string]any)
	if n["kind"] != "boost.auto_remind" || n["title"] != "订单约 11 小时后自动确认完成" || n["ref_id"].(float64) != float64(waiting) {
		t.Fatalf("notice = %v", n)
	}
	for _, u := range []string{"ownerA", "boosterA"} {
		for _, x := range h.must(200, u, "GET", "/me/notifications?unread=1", nil)["items"].([]any) {
			if x.(map[string]any)["kind"] == "boost.auto_remind" {
				t.Fatalf("%s should not be reminded", u)
			}
		}
	}

	// 不重复提醒；到点照常自动验收
	if r, _ := svc.Sweep(ctx); r.AutoReminded != 0 {
		t.Fatalf("repeat sweep: %+v", r)
	}
	h.skew.Store(int64(73 * time.Hour))
	if r, _ := svc.Sweep(ctx); r.AutoConfirmed != 1 || r.AutoReminded != 0 {
		t.Fatalf("auto confirm sweep: %+v", r)
	}
	h.status("buyer", me(waiting, ""), "completed")
}
