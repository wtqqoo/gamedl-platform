package boost_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestOverdueNotice(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	ctx := context.Background()
	svc := h.bst.Service()
	b := newBot(t)
	h.must(200, "ownerA", "PUT", h.conA("/webhook"), map[string]any{"url": b.URL})

	late := h.paidOrder("buyer", h.item(), "白银", "黄金") // 1 段 12 小时
	h.must(200, "boosterA", "POST", bo(late, "/accept"), nil)
	done := h.paidOrder("buyer", h.item(), "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(done, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(done, "/deliver"), h.shot("boosterA"))
	h.dispatch(2) // 两笔新单
	for _, u := range []string{"ownerA", "boosterA"} {
		h.must(204, u, "POST", "/me/notifications/read", nil)
	}

	// 还没到承诺时间：不提醒
	if r, err := svc.Sweep(ctx); err != nil || r.OverdueNotified != 0 {
		t.Fatalf("early sweep: %+v %v", r, err)
	}
	// 13 小时后：代练中的提醒一次，已交付的不提醒
	h.skew.Store(int64(13 * time.Hour))
	if r, err := svc.Sweep(ctx); err != nil || r.OverdueNotified != 1 {
		t.Fatalf("13h sweep: %+v %v", r, err)
	}
	unread := func(user string) []string {
		var kinds []string
		for _, n := range h.must(200, user, "GET", "/me/notifications?unread=1", nil)["items"].([]any) {
			kinds = append(kinds, n.(map[string]any)["kind"].(string))
		}
		return kinds
	}
	for _, u := range []string{"ownerA", "boosterA"} {
		if got := unread(u); fmt.Sprint(got) != "[boost.overdue]" {
			t.Fatalf("%s unread = %v", u, got)
		}
	}
	for _, n := range h.must(200, "buyer", "GET", "/me/notifications", nil)["items"].([]any) {
		if n.(map[string]any)["kind"] == "boost.overdue" {
			t.Fatal("buyer should not be told")
		}
	}
	h.dispatch(1)
	if got := b.texts(); !strings.HasPrefix(got[len(got)-1], "【订单提醒】代练已超过承诺时间") {
		t.Fatalf("overdue push: %q", got[len(got)-1])
	}
	d := h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/boost-orders/%d", late)), nil)
	evs := d["events"].([]any)
	if last := evs[len(evs)-1].(map[string]any); last["type"] != "overdue" || last["actor_role"] != "system" {
		t.Fatalf("last event: %v", last)
	}

	// 再跑不会重复提醒；交付后照常验收
	if r, _ := svc.Sweep(ctx); r.OverdueNotified != 0 {
		t.Fatalf("repeat sweep: %+v", r)
	}
	h.dispatch(0)
	h.must(200, "boosterA", "POST", bo(late, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(late, "/confirm"), nil)
	h.status("buyer", me(late, ""), "completed")
}
