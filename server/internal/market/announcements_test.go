package market_test

import (
	"fmt"
	"testing"
	"time"
)

func TestAnnouncements(t *testing.T) {
	h := setup(t)
	w := h.world()
	ann := func(kv ...any) map[string]any {
		m := map[string]any{"kind": "notice", "audience": "buyer", "title": "春节期间客服时间调整", "body": "除夕到初三 10:00-18:00", "active": true}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	live := func() (banners, notices []any) {
		m := h.must(200, "", "GET", "/market/announcements", nil)
		return m["banners"].([]any), m["notices"].([]any)
	}

	h.must(403, "ownerA", "POST", "/admin/announcements", ann())
	h.must(400, "admin", "POST", "/admin/announcements", ann("kind", "popup"))
	h.must(400, "admin", "POST", "/admin/announcements", ann("title", ""))
	h.must(400, "admin", "POST", "/admin/announcements", ann("kind", "banner")) // 横幅要图片
	h.must(400, "admin", "POST", "/admin/announcements", ann("link", "javascript:alert(1)"))
	h.must(400, "admin", "POST", "/admin/announcements", ann("audience", "everyone"))
	now := time.Now().UTC()
	h.must(400, "admin", "POST", "/admin/announcements", ann("starts_at", now, "ends_at", now.Add(-time.Hour)))

	n1 := h.must(201, "admin", "POST", "/admin/announcements", ann())
	b1 := h.must(201, "admin", "POST", "/admin/announcements", ann("kind", "banner", "title", "新店开业", "image_url", "https://img.example/b.png",
		"link", "/pages/shop/shop?slug=a-boost", "audience", "tenant", "sort", 5))
	if b1["audience"] != "buyer" { // 横幅只给买家
		t.Fatalf("banner audience: %v", b1)
	}
	h.must(201, "admin", "POST", "/admin/announcements", ann("title", "下周起提现改为 T+1", "audience", "tenant"))
	h.must(201, "admin", "POST", "/admin/announcements", ann("title", "全体通知", "audience", "all", "sort", 9))
	h.must(201, "admin", "POST", "/admin/announcements", ann("title", "还没到时间", "starts_at", now.Add(time.Hour)))
	h.must(201, "admin", "POST", "/admin/announcements", ann("title", "已经过期", "ends_at", now.Add(-time.Minute)))
	h.must(201, "admin", "POST", "/admin/announcements", ann("title", "已下线", "active", false))

	banners, notices := live()
	if len(banners) != 1 || banners[0].(map[string]any)["title"] != "新店开业" {
		t.Fatalf("banners: %v", banners)
	}
	if len(notices) != 2 || notices[0].(map[string]any)["title"] != "全体通知" || notices[1].(map[string]any)["title"] != "春节期间客服时间调整" {
		t.Fatalf("buyer notices: %v", notices)
	}
	con := fmt.Sprintf("/console/tenants/%d/announcements", w.tenantA)
	h.must(404, "buyer", "GET", con, nil) // 不是商家成员
	h.must(204, "ownerA", "PUT", fmt.Sprintf("/console/tenants/%d/members", w.tenantA), map[string]any{"phone": phones["staffA"], "role": "staff"})
	tn := h.must(200, "staffA", "GET", con, nil)["notices"].([]any)
	if len(tn) != 2 || tn[0].(map[string]any)["title"] != "全体通知" || tn[1].(map[string]any)["title"] != "下周起提现改为 T+1" {
		t.Fatalf("tenant notices: %v", tn)
	}
	if all := h.must(200, "admin", "GET", "/admin/announcements", nil)["items"].([]any); len(all) != 7 {
		t.Fatalf("admin list: %d", len(all))
	}

	// 下线、删除
	h.must(200, "admin", "PUT", fmt.Sprintf("/admin/announcements/%v", n1["id"]), ann("active", false))
	h.must(404, "admin", "PUT", "/admin/announcements/99999", ann())
	h.must(204, "admin", "DELETE", fmt.Sprintf("/admin/announcements/%v", b1["id"]), nil)
	h.must(404, "admin", "DELETE", fmt.Sprintf("/admin/announcements/%v", b1["id"]), nil)
	banners, notices = live()
	if len(banners) != 0 || len(notices) != 1 {
		t.Fatalf("after: %v %v", banners, notices)
	}
}
