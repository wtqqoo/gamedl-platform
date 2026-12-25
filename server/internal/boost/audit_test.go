package boost_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func (h *harness) logs(user, path string) ([]map[string]any, bool) {
	h.t.Helper()
	m := h.must(200, user, "GET", path, nil)
	var out []map[string]any
	for _, x := range m["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	if _, ok := m["actions"].(map[string]any)["boost.refund"]; !ok {
		h.t.Fatalf("actions missing: %v", m["actions"])
	}
	return out, m["has_more"].(bool)
}

func actions(ls []map[string]any) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l["action"].(string))
	}
	return out
}

func find(ls []map[string]any, action string) map[string]any {
	for _, l := range ls {
		if l["action"] == action {
			return l
		}
	}
	return nil
}

// 每条要记日志的接口都真的存在（改了路由忘了改 specs 会在这里发现）
func TestAuditSpecsMatchRoutes(t *testing.T) {
	h := setup(t, 0)
	routes := map[string]bool{}
	for _, r := range h.r.Routes() {
		routes[r.Method+" "+r.Path] = true
	}
	for _, k := range h.audit.Covered() {
		if !routes[k] {
			t.Errorf("audit spec %q has no route", k)
		}
	}
}

func TestAuditLog(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()

	// 动钱：退款、申请提现、平台确认打款
	oid := h.paidOrder("buyer", item, "白银", "铂金")
	var orderNo string
	h.db.QueryRow(`SELECT order_no FROM boost_orders WHERE id = ?`, oid).Scan(&orderNo)
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", oid)), map[string]any{"amount_cents": 1500, "note": "买家不要了"})
	// 失败的操作不记：已退过款的单再退
	h.must(409, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", oid)), map[string]any{"amount_cents": 100})

	o2 := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(o2, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(o2, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(o2, "/confirm"), nil)
	w := h.withdraw(201, "ownerA", h.conA("/withdrawals"), map[string]any{"amount_cents": 4000, "payee_channel": "alipay", "payee_name": "张三",
		"payee_account": "zhangsan@example.com"})
	h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", id(w)), map[string]any{"external_ref": "ALIPAY-9", "note": "已转"})

	// 改设置和权限
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantA), map[string]any{"commission_bps": 800})
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "admin"})
	// 买家、打手的操作不记
	h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", item)), map[string]any{
		"title": "王者上分", "hours_per_step": 12, "require_account": true, "active": false, "step_prices": map[string]int64{"白银": 2500, "黄金": 3500},
	})
	// 商家 B 的操作
	h.must(201, "ownerB", "POST", h.conB("/boosters"), map[string]any{"phone": phones["buyer"], "nickname": "小买"})

	// 商家 A 看到自己的（含平台对自己的操作），看不到 B 的；没有 IP
	ls, more := h.logs("ownerA", h.conA("/audit-logs"))
	want := []string{"item.update", "member.set", "tenant.update", "withdrawal.approve", "withdrawal.request", "boost.refund", "item.create", "booster.add", "booster.add", "tenant.create"}
	if strings.Join(actions(ls), ",") != strings.Join(want, ",") || more {
		t.Fatalf("tenant A logs %v (more=%v), want %v", actions(ls), more, want)
	}
	for _, l := range ls {
		if l["ip"] != nil {
			t.Fatalf("tenant view shows ip: %v", l)
		}
	}

	refund := find(ls, "boost.refund")
	if refund["summary"] != "订单 "+orderNo+" 退款 ¥15，备注：买家不要了" || refund["ref"] != orderNo || refund["actor_role"] != "owner" ||
		refund["target_id"] != fmt.Sprint(oid) {
		t.Errorf("refund log %v", refund)
	}
	wr := find(ls, "withdrawal.request")
	raw, _ := json.Marshal(wr)
	if strings.Contains(string(raw), "zhangsan@example.com") || strings.Contains(string(raw), "sms_code") ||
		!strings.Contains(wr["summary"].(string), "申请提现 ¥40 到支付宝 张三（zha****.com）") || wr["target_id"] != fmt.Sprint(id(w)) {
		t.Errorf("withdrawal request log leaks or wrong: %s", raw)
	}
	if ap := find(ls, "withdrawal.approve"); ap["actor_role"] != "platform" || !strings.Contains(ap["summary"].(string), "转账单号 ALIPAY-9") ||
		ap["ref"] != fmt.Sprintf("提现单 %d", id(w)) {
		t.Errorf("approve log %v", ap)
	}
	if tu := find(ls, "tenant.update"); tu["summary"] != "抽佣改为 8%" {
		t.Errorf("tenant update log %v", tu)
	}
	if ms := find(ls, "member.set"); ms["summary"] != "把 139****0006 设为管理员" {
		t.Errorf("member log %v", ms)
	}
	if iu := find(ls, "item.update"); iu["summary"] != "修改商品《王者上分》，价格：白银 ¥25、黄金 ¥35，已下架" {
		t.Errorf("item log %v", iu)
	}

	// 权限：客服看不到，别的商家看不到
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})
	h.must(403, "buyer2", "GET", h.conA("/audit-logs"), nil)
	h.must(404, "ownerB", "GET", h.conA("/audit-logs"), nil)
	h.must(403, "ownerA", "GET", "/admin/audit-logs", nil)
	bl, _ := h.logs("ownerB", h.conB("/audit-logs"))
	if strings.Join(actions(bl), ",") != "booster.add,booster.add,tenant.create" || !strings.Contains(bl[0]["summary"].(string), "添加打手 小买（139****0005）") {
		t.Errorf("tenant B logs %v", bl)
	}

	// 平台：全部，带 IP，能按商家、操作筛选，能翻页
	all, _ := h.logs("admin", "/admin/audit-logs")
	if len(all) != 14 || all[0]["ip"] == "" || all[0]["tenant_name"] == nil {
		t.Fatalf("platform logs %d %v", len(all), all[0])
	}
	only, _ := h.logs("admin", "/admin/audit-logs?action=boost.refund")
	if len(only) != 1 {
		t.Errorf("filter by action: %v", actions(only))
	}
	onlyB, _ := h.logs("admin", fmt.Sprintf("/admin/audit-logs?tenant_id=%d", h.tenantB))
	if len(onlyB) != 3 {
		t.Errorf("filter by tenant: %v", actions(onlyB))
	}
	p1, more := h.logs("admin", "/admin/audit-logs?limit=4")
	p2, _ := h.logs("admin", fmt.Sprintf("/admin/audit-logs?limit=4&before_id=%v", p1[3]["id"]))
	if len(p1) != 4 || !more || p2[0]["id"].(float64) >= p1[3]["id"].(float64) {
		t.Errorf("paging %v %v", actions(p1), actions(p2))
	}
}
