package boost_test

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRentEndingReminder(t *testing.T) {
	h := setup(t, 0)
	ctx := context.Background()
	svc := h.bst.Service()
	oid := h.rentalOrder("buyer", h.rentalItem(), 2)

	rentNotices := func() []map[string]any {
		var out []map[string]any
		for _, n := range h.must(200, "buyer", "GET", "/me/notifications", nil)["items"].([]any) {
			if m := n.(map[string]any); m["kind"] == "boost.rent_ending" {
				out = append(out, m)
			}
		}
		return out
	}

	// 离到期还早：不提醒
	h.skew.Store(int64(time.Hour))
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if n := rentNotices(); len(n) != 0 {
		t.Fatalf("reminded too early: %v", n)
	}

	// 还剩 10 分钟：提醒一次
	h.skew.Store(int64(110 * time.Minute))
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	n := rentNotices()
	if len(n) != 1 || !strings.Contains(n[0]["body"].(string), "10 分钟") {
		t.Fatalf("remind: %v", n)
	}

	// 再扫一次不重复
	h.skew.Store(int64(115 * time.Minute))
	svc.Sweep(ctx)
	if n := rentNotices(); len(n) != 1 {
		t.Fatalf("reminded twice: %v", n)
	}

	// 到期照常收回
	h.skew.Store(int64(2*time.Hour + time.Minute))
	if r, err := svc.Sweep(ctx); err != nil || r.RentalsExpired != 1 {
		t.Fatalf("expire: %+v %v", r, err)
	}
	h.status("buyer", me(oid, ""), "delivered")
}

func TestRentEndingReminderSkipsReturned(t *testing.T) {
	h := setup(t, 0)
	ctx := context.Background()
	svc := h.bst.Service()
	oid := h.rentalOrder("buyer", h.rentalItem(), 2)
	h.must(200, "buyer", "POST", me(oid, "/return"), nil)

	h.skew.Store(int64(110 * time.Minute))
	if _, err := svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	for _, n := range h.must(200, "buyer", "GET", "/me/notifications", nil)["items"].([]any) {
		if n.(map[string]any)["kind"] == "boost.rent_ending" {
			t.Fatalf("reminded a returned rental: %v", n)
		}
	}
}
