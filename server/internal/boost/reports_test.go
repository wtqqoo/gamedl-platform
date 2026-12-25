package boost_test

import (
	"fmt"
	"testing"
)

func TestReports(t *testing.T) {
	h := setup(t, 0)
	item := h.item()
	sale := h.saleItem()
	oid := h.saleOrder("buyer", sale)
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	rv := id(h.must(201, "buyer", "POST", me(oid, "/review"), map[string]any{"rating": 1, "content": "垃圾店，老板是骗子"}))
	report := func(want int, user, typ string, target uint64, reason, detail string) map[string]any {
		return h.must(want, user, "POST", "/me/reports", map[string]any{"target_type": typ, "target_id": target, "reason": reason, "detail": detail})
	}

	// 校验
	h.must(401, "", "POST", "/me/reports", map[string]any{"target_type": "item", "target_id": item, "reason": "fake"})
	report(400, "buyer2", "user", 1, "fake", "")
	report(400, "buyer2", "item", item, "bad", "")
	report(400, "buyer2", "item", item, "other", "") // 其他要写说明
	report(404, "buyer2", "item", 999999, "fake", "")
	h.must(400, "buyer2", "POST", "/me/reports", map[string]any{"target_type": "item", "target_id": item, "reason": "fake",
		"images": []string{h.upload("buyer")}}) // 截图要是自己上传的

	r1 := report(201, "buyer2", "item", item, "off_platform", "描述里让加私聊")
	if r1["target_title"] != "王者上分" || r1["status"] != "pending" || r1["reporter_phone"] != "" {
		t.Fatalf("report: %v", r1)
	}
	report(409, "buyer2", "item", item, "fake", "") // 处理完之前只能举报一次
	report(201, "buyer", "item", item, "fake", "")
	report(201, "buyer2", "shop", h.shopA, "fake", "")
	r4 := report(201, "ownerB", "review", rv, "abuse", "")

	// 只有平台能看和处理
	h.must(403, "ownerA", "GET", "/admin/reports", nil)
	l := h.must(200, "admin", "GET", "/admin/reports?status=pending", nil)
	if l["pending"].(float64) != 4 || len(l["items"].([]any)) != 4 || l["items"].([]any)[3].(map[string]any)["reporter_phone"] != phones["buyer2"] {
		t.Fatalf("list: %v", l)
	}
	h.must(403, "buyer", "POST", fmt.Sprintf("/admin/reports/%v/handle", r1["id"]), map[string]any{"result": "resolved"})

	// 处理动作要和对象匹配；驳回要写原因
	handle := func(want int, r map[string]any, body map[string]any) map[string]any {
		return h.must(want, "admin", "POST", fmt.Sprintf("/admin/reports/%v/handle", r["id"]), body)
	}
	handle(400, r1, map[string]any{"result": "resolved", "action": "review_hide"})
	handle(400, r1, map[string]any{"result": "dismissed", "action": "item_off", "note": "x"})
	handle(400, r1, map[string]any{"result": "dismissed"})

	// 下架商品：同一商品的两条举报一起结案，两个举报人和商家都收到通知
	done := handle(200, r1, map[string]any{"result": "resolved", "action": "item_off", "note": "描述里有引流"})
	if done["status"] != "resolved" || done["action"] != "item_off" || done["handled_at"] == nil {
		t.Fatalf("handled: %v", done)
	}
	handle(409, r1, map[string]any{"result": "resolved"})
	if it := h.must(200, "ownerA", "GET", h.conA("/boost-items"), nil)["items"].([]any); func() bool {
		for _, x := range it {
			if m := x.(map[string]any); id(m) == item {
				return m["active"] != false
			}
		}
		return true
	}() {
		t.Fatalf("item should be off: %v", it)
	}
	h.wantNotices("buyer2", "report.resolved")
	if l := h.must(200, "admin", "GET", "/admin/reports?status=pending", nil); l["pending"].(float64) != 2 {
		t.Fatalf("pending after: %v", l)
	}
	report(404, "buyer2", "item", item, "fake", "") // 已下架的商品不能再举报
	var ownerKinds []string
	for _, n := range h.must(200, "ownerA", "GET", "/me/notifications", nil)["items"].([]any) {
		ownerKinds = append(ownerKinds, n.(map[string]any)["kind"].(string))
	}
	if ownerKinds[0] != "report.item_off" {
		t.Fatalf("owner notices: %v", ownerKinds)
	}

	// 隐藏评价：店铺页不显示，不算评分；商家后台还能看到
	handle(200, r4, map[string]any{"result": "resolved", "action": "review_hide"})
	if pg := h.must(200, "", "GET", "/market/shops/a-boost/reviews", nil); len(pg["items"].([]any)) != 0 || pg["summary"].(map[string]any)["count"].(float64) != 0 {
		t.Fatalf("hidden review still public: %v", pg)
	}
	if pg := h.must(200, "ownerA", "GET", h.conA("/reviews"), nil); pg["items"].([]any)[0].(map[string]any)["hidden"] != true {
		t.Fatalf("console reviews: %v", pg)
	}
	report(404, "buyer2", "review", rv, "abuse", "")

	// 驳回：告诉举报人原因；驳回后可以再举报
	shopReport := h.must(200, "admin", "GET", "/admin/reports?status=pending", nil)["items"].([]any)[0].(map[string]any)
	handle(200, shopReport, map[string]any{"result": "dismissed", "note": "店铺资料正常"})
	n := h.must(200, "buyer2", "GET", "/me/notifications", nil)["items"].([]any)[0].(map[string]any)
	if n["kind"] != "report.dismissed" || n["body"] != "你举报的「A 代练」，平台核实后没有发现问题。说明：店铺资料正常" {
		t.Fatalf("dismiss notice: %v", n)
	}
	report(201, "buyer2", "shop", h.shopA, "fake", "")

	logs, _ := h.logs("admin", "/admin/audit-logs")
	if logs[0]["summary"] != "驳回举报「A 代练」，备注：店铺资料正常" {
		t.Fatalf("audit: %v", logs[0])
	}
}
