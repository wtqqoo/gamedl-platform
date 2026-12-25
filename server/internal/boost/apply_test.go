package boost_test

import (
	"fmt"
	"testing"
)

func TestMerchantApplication(t *testing.T) {
	h := setup(t, 0)
	base := func(kv ...any) map[string]any {
		m := map[string]any{"shop_name": "小李陪玩", "contact_name": "李雷", "game_ids": []uint64{h.game}, "kinds": []string{"companion", "boost"},
			"intro": "三个陪玩师，晚上在线"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	const path = "/me/merchant-application"

	if m := h.must(200, "buyer", "GET", path, nil); m["application"] != nil {
		t.Fatalf("no application yet: %v", m)
	}
	// 校验
	h.must(400, "buyer", "POST", path, base("shop_name", ""))
	h.must(400, "buyer", "POST", path, base("shop_name", "加微信 abc12345"))
	h.must(400, "buyer", "POST", path, base("contact_name", ""))
	h.must(400, "buyer", "POST", path, base("game_ids", []uint64{}))
	h.must(400, "buyer", "POST", path, base("game_ids", []uint64{9999}))
	h.must(400, "buyer", "POST", path, base("kinds", []string{"gold"}))
	h.must(400, "buyer", "POST", path, base("images", []string{"https://evil.example/a.png"}))
	// 已经是店主的不能申请
	h.must(400, "ownerA", "POST", path, base())

	a := h.must(201, "buyer", "POST", path, base("images", []string{h.upload("buyer")}, "kinds", []string{"companion", "boost", "companion"}))
	if a["status"] != "pending" || fmt.Sprint(a["kinds"]) != "[boost companion]" || a["phone"] != nil || len(a["images"].([]any)) != 1 {
		t.Fatalf("applied: %v", a)
	}
	h.must(409, "buyer", "POST", path, base())
	if m := h.must(200, "buyer", "GET", path, nil)["application"].(map[string]any); m["id"] != a["id"] {
		t.Fatalf("mine: %v", m)
	}

	// 平台：只有平台管理员能看，带手机号
	h.must(403, "ownerA", "GET", "/admin/merchant-applications", nil)
	list := h.must(200, "admin", "GET", "/admin/merchant-applications?status=pending", nil)["items"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["phone"] != phones["buyer"] {
		t.Fatalf("admin list: %v", list)
	}
	aid := id(a)

	// 拒绝后可以重新申请
	h.must(400, "admin", "POST", fmt.Sprintf("/admin/merchant-applications/%d/reject", aid), map[string]any{"reason": ""})
	r := h.must(200, "admin", "POST", fmt.Sprintf("/admin/merchant-applications/%d/reject", aid), map[string]any{"reason": "请补充身份证照片"})
	if r["status"] != "rejected" || r["reject_reason"] != "请补充身份证照片" {
		t.Fatalf("rejected: %v", r)
	}
	h.must(409, "admin", "POST", fmt.Sprintf("/admin/merchant-applications/%d/reject", aid), map[string]any{"reason": "x"})
	if n := h.must(200, "buyer", "GET", "/me/notifications", nil)["items"].([]any)[0].(map[string]any); n["kind"] != "merchant.rejected" {
		t.Fatalf("notice: %v", n)
	}
	a2 := id(h.must(201, "buyer", "POST", path, base()))

	// 通过：代码被占用时不开通
	approve := fmt.Sprintf("/admin/merchant-applications/%d/approve", a2)
	h.must(409, "admin", "POST", approve, map[string]any{"code": "shop-a"}) // 商家 A 的代码
	h.must(400, "admin", "POST", approve, map[string]any{"code": "X"})
	bps := 800
	ok := h.must(200, "admin", "POST", approve, map[string]any{"code": "xiaoli", "commission_bps": bps})
	if ok["status"] != "approved" || ok["tenant_id"].(float64) == 0 {
		t.Fatalf("approved: %v", ok)
	}
	h.must(409, "admin", "POST", approve, map[string]any{"code": "xiaoli2"})
	tid := uint64(ok["tenant_id"].(float64))

	// 申请人成了店主，有了第一个店铺，开通了陪玩和代练
	me := h.must(200, "buyer", "GET", "/me/tenants", nil)["memberships"].([]any)
	if len(me) != 1 || me[0].(map[string]any)["role"] != "owner" {
		t.Fatalf("memberships: %v", me)
	}
	shop := h.must(200, "", "GET", "/market/shops/xiaoli", nil)
	g := shop["games"].([]any)[0].(map[string]any)
	if shop["shop"].(map[string]any)["name"] != "小李陪玩" || g["boost_enabled"] != true || g["companion_enabled"] != true || g["rental_enabled"] != false {
		t.Fatalf("shop: %v", shop)
	}
	ten := h.must(200, "buyer", "GET", fmt.Sprintf("/console/tenants/%d", tid), nil)
	if ten["effective_commission_bps"].(float64) != float64(bps) {
		t.Fatalf("tenant: %v", ten)
	}
	// 已经是店主，不能再申请
	h.must(400, "buyer", "POST", path, base())
	if logs, _ := h.logs("admin", "/admin/audit-logs"); logs[0]["action"] != "merchant.approve" {
		t.Fatalf("audit: %v", logs[0])
	}
}
