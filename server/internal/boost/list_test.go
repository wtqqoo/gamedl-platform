package boost_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// pageAll 依次翻页取完，返回所有订单 id
func (h *harness) pageAll(user, path string) (ids []uint64, pages int) {
	h.t.Helper()
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	before := uint64(0)
	for {
		p := path + sep + "limit=2"
		if before != 0 {
			p += fmt.Sprintf("&before_id=%d", before)
		}
		m := h.must(200, user, "GET", p, nil)
		pages++
		items := m["items"].([]any)
		for _, it := range items {
			ids = append(ids, id(it.(map[string]any)))
		}
		if m["has_more"] != true {
			return ids, pages
		}
		if len(items) != 2 || pages > 20 {
			h.t.Fatalf("%s: has_more with %d items", path, len(items))
		}
		before = ids[len(ids)-1]
	}
}

func TestOrderListPaging(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	var paid []uint64
	for range 5 {
		paid = append(paid, h.paidOrder("buyer", item, "白银", "铂金"))
	}
	unpaid := h.order("buyer", item, "白银", "铂金")
	for _, oid := range paid[:3] {
		h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	}

	// 买家：倒序翻页拿全，未付款的也在
	ids, pages := h.pageAll("buyer", "/me/boost-orders")
	if len(ids) != 6 || pages != 3 || ids[0] != id(unpaid) || ids[5] != paid[0] {
		t.Fatalf("buyer pages: %v (%d pages)", ids, pages)
	}
	m := h.must(200, "buyer", "GET", "/me/boost-orders?status=waiting,in_progress&limit=2", nil)
	counts := m["counts"].(map[string]any)
	if len(m["items"].([]any)) != 2 || m["has_more"] != true || counts["pending_payment"].(float64) != 1 ||
		counts["in_progress"].(float64) != 3 || counts["waiting"].(float64) != 2 {
		t.Fatalf("buyer filtered: %v", m)
	}
	if ids, _ := h.pageAll("buyer", "/me/boost-orders?status=in_progress"); len(ids) != 3 {
		t.Fatalf("in_progress: %v", ids)
	}
	h.must(400, "buyer", "GET", "/me/boost-orders?status=bogus", nil)
	h.must(400, "buyer", "GET", "/me/boost-orders?before_id=x", nil)

	// 搜索：订单号、店铺名、商品标题；% 按字面匹配
	no := h.must(200, "buyer", "GET", fmt.Sprintf("/me/boost-orders/%d", paid[1]), nil)["order_no"].(string)
	if items := h.must(200, "buyer", "GET", "/me/boost-orders?keyword="+no[len(no)-8:], nil)["items"].([]any); len(items) != 1 || id(items[0].(map[string]any)) != paid[1] {
		t.Fatalf("search by order no: %v", items)
	}
	if items := h.must(200, "buyer", "GET", "/me/boost-orders?keyword=A%20%E4%BB%A3%E7%BB%83", nil)["items"].([]any); len(items) != 6 {
		t.Fatalf("search by shop: %d", len(items))
	}
	if items := h.must(200, "buyer", "GET", "/me/boost-orders?keyword=%E7%8E%8B%E8%80%85%E8%8D%A3%E8%80%80", nil)["items"].([]any); len(items) != 6 { // 订单标题里的游戏名“王者荣耀”
		t.Fatalf("search by title: %d", len(items))
	}
	if items := h.must(200, "buyer", "GET", "/me/boost-orders?keyword=%25", nil)["items"].([]any); len(items) != 0 {
		t.Fatalf("%% should match literally: %d", len(items))
	}
	if items := h.must(200, "buyer2", "GET", "/me/boost-orders", nil)["items"].([]any); len(items) != 0 {
		t.Fatalf("other buyer sees %d", len(items))
	}

	// 商家：不含未付款，计数也不含
	ids, _ = h.pageAll("ownerA", h.conA("/boost-orders"))
	m = h.must(200, "ownerA", "GET", h.conA("/boost-orders"), nil)
	if len(ids) != 5 || m["counts"].(map[string]any)["pending_payment"] != nil {
		t.Fatalf("tenant: %v %v", ids, m["counts"])
	}
	if items := h.must(200, "ownerB", "GET", h.conB("/boost-orders"), nil)["items"].([]any); len(items) != 0 {
		t.Fatalf("tenant B sees %d", len(items))
	}

	// 平台：按商家筛选
	if ids, _ := h.pageAll("admin", "/admin/boost-orders"); len(ids) != 6 {
		t.Fatalf("admin all: %v", ids)
	}
	if ids, _ := h.pageAll("admin", fmt.Sprintf("/admin/boost-orders?tenant_id=%d", h.tenantB)); len(ids) != 0 {
		t.Fatalf("admin tenant B: %v", ids)
	}
	if ids, _ := h.pageAll("admin", fmt.Sprintf("/admin/boost-orders?tenant_id=%d&status=waiting", h.tenantA)); len(ids) != 2 {
		t.Fatalf("admin tenant A waiting: %v", ids)
	}

	// 打手
	if ids, _ := h.pageAll("boosterA", "/booster/orders"); len(ids) != 3 || ids[0] != paid[2] {
		t.Fatalf("booster: %v", ids)
	}

	// 提现记录也翻页
	for i := range 3 {
		if _, err := h.db.Exec(`INSERT INTO withdrawals (tenant_id, amount_cents, status, payee_channel, payee_name, payee_account,
			requested_by, created_at) VALUES (?, ?, 'pending', 'alipay', '张三', 'a@example.com', 1, ?)`, h.tenantA, 10000+i, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	if ids, pages := h.pageAll("admin", "/admin/withdrawals?status=pending"); len(ids) != 3 || pages != 2 {
		t.Fatalf("admin withdrawals: %v (%d pages)", ids, pages)
	}
	if ids, _ := h.pageAll("ownerA", h.conA("/withdrawals")); len(ids) != 3 {
		t.Fatalf("tenant withdrawals: %v", ids)
	}
}
