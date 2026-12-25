package boost_test

import (
	"fmt"
	"testing"
)

func TestItemModeration(t *testing.T) {
	h := setup(t, 0)
	item := h.item()
	block := fmt.Sprintf("/admin/boost-items/%d/block", item)
	unblock := fmt.Sprintf("/admin/boost-items/%d/unblock", item)
	update := h.conA(fmt.Sprintf("/boost-items/%d", item))
	body := func(active bool) map[string]any {
		return map[string]any{"title": "王者上分", "hours_per_step": 12, "require_account": true, "active": active,
			"step_prices": map[string]int64{"白银": 2000, "黄金": 3000}}
	}
	shopItems := func() int {
		return len(h.must(200, "", "GET", "/market/shops/a-boost/boost-items?game=wzry", nil)["items"].([]any))
	}

	// 只有平台管理员能看、能下架
	h.must(403, "ownerA", "GET", "/admin/boost-items", nil)
	h.must(403, "ownerA", "POST", block, map[string]any{"reason": "违规"})
	list := h.must(200, "admin", "GET", "/admin/boost-items?keyword=上分&kind=boost&status=active", nil)["items"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["shop_name"] != "A 代练" || list[0].(map[string]any)["tenant_name"] != "A" || list[0].(map[string]any)["game_name"] == "" {
		t.Fatalf("admin list: %v", list)
	}
	h.must(400, "admin", "GET", "/admin/boost-items?kind=gold", nil)
	h.must(400, "admin", "GET", "/admin/boost-items?status=x", nil)
	if n := len(h.must(200, "admin", "GET", "/admin/boost-items?keyword=没有", nil)["items"].([]any)); n != 0 {
		t.Fatalf("keyword: %d", n)
	}

	// 下架要写原因；下架后买家看不到，商家不能自己上架，但能改
	h.must(400, "admin", "POST", block, map[string]any{"reason": " "})
	h.must(404, "admin", "POST", "/admin/boost-items/99999/block", map[string]any{"reason": "违规内容"})
	if shopItems() != 1 {
		t.Fatal("visible before block")
	}
	it := h.must(200, "admin", "POST", block, map[string]any{"reason": "标题夸大宣传"})
	if it["active"] != false || it["blocked"] != true || it["blocked_reason"] != "标题夸大宣传" {
		t.Fatalf("blocked: %v", it)
	}
	if shopItems() != 0 {
		t.Fatal("blocked item still visible")
	}
	h.must(400, "ownerA", "PUT", update, body(true))
	it = h.must(200, "ownerA", "PUT", update, body(false))
	if it["blocked"] != true || it["blocked_reason"] != "标题夸大宣传" {
		t.Fatalf("edited: %v", it)
	}
	if n := len(h.must(200, "admin", "GET", "/admin/boost-items?status=blocked", nil)["items"].([]any)); n != 1 {
		t.Fatalf("blocked list: %d", n)
	}
	// 商家后台列表能看到下架原因
	mine := h.must(200, "ownerA", "GET", h.conA("/boost-items"), nil)["items"].([]any)[0].(map[string]any)
	if mine["blocked"] != true || mine["blocked_reason"] != "标题夸大宣传" {
		t.Fatalf("tenant list: %v", mine)
	}

	// 恢复后仍未上架，商家自己打开
	it = h.must(200, "admin", "POST", unblock, nil)
	if it["blocked"] != false || it["active"] != false {
		t.Fatalf("unblocked: %v", it)
	}
	h.must(400, "admin", "POST", unblock, nil)
	h.must(200, "ownerA", "PUT", update, body(true))
	if shopItems() != 1 {
		t.Fatal("not visible after re-enable")
	}

	// 操作日志：商家也能看到平台对自己商品的处理
	logs := h.must(200, "ownerA", "GET", h.conA("/audit-logs"), nil)["items"].([]any)
	found := 0
	for _, l := range logs {
		if a := l.(map[string]any)["action"]; a == "item.block" || a == "item.unblock" {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("audit: %d in %v", found, logs)
	}
}
