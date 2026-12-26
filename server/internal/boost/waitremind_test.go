package boost_test

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWaitRemind(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	ctx := context.Background()
	svc := h.bst.Service()
	b := newBot(t)
	h.must(200, "ownerA", "PUT", h.conA("/webhook"), map[string]any{"url": b.URL})

	idle := h.paidOrder("buyer", h.item(), "白银", "黄金")
	taken := h.paidOrder("buyer", h.item(), "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(taken, "/accept"), nil)
	h.dispatch(2) // 两笔新单
	h.must(204, "ownerA", "POST", "/me/notifications/read", nil)

	// 刚付款：不提醒
	if r, err := svc.Sweep(ctx); err != nil || r.WaitReminded != 0 {
		t.Fatalf("early sweep: %+v %v", r, err)
	}
	// 3 小时后：只提醒没人接的那单
	h.skew.Store(int64(3 * time.Hour))
	if r, err := svc.Sweep(ctx); err != nil || r.WaitReminded != 1 {
		t.Fatalf("3h sweep: %+v %v", r, err)
	}
	items := h.must(200, "ownerA", "GET", "/me/notifications?unread=1", nil)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("owner unread = %v", items)
	}
	n := items[0].(map[string]any)
	if n["kind"] != "boost.wait_remind" || n["ref_id"].(float64) != float64(idle) || !strings.Contains(n["body"].(string), "付款 3 小时还没有打手接单，约 21 小时后会自动退款") {
		t.Fatalf("notice = %v", n)
	}
	for _, x := range h.must(200, "buyer", "GET", "/me/notifications", nil)["items"].([]any) {
		if x.(map[string]any)["kind"] == "boost.wait_remind" {
			t.Fatal("buyer should not be told")
		}
	}
	h.dispatch(1)
	if got := b.texts(); !strings.Contains(got[len(got)-1], "订单付款 3 小时还没有打手接单") {
		t.Fatalf("push: %q", got[len(got)-1])
	}

	// 不重复提醒；之后照常可以接单
	if r, _ := svc.Sweep(ctx); r.WaitReminded != 0 {
		t.Fatalf("repeat sweep: %+v", r)
	}
	h.dispatch(0)
	h.must(200, "boosterA", "POST", bo(idle, "/accept"), nil)
}
