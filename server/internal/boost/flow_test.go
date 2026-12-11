package boost_test

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// paidOrder 下单并用模拟渠道付款，返回代练订单 id。
func (h *harness) paidOrder(user string, item uint64, from, to string) uint64 {
	h.t.Helper()
	o := h.order(user, item, from, to)
	no := o["order_no"].(string)
	h.must(200, user, "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, user, "POST", "/pay/mock/"+no+"/confirm", nil)
	return id(o)
}

// boosters 给 A 登记两个打手、给 B 登记一个，返回 A 第一个打手的 id。
func (h *harness) boosters() uint64 {
	h.t.Helper()
	b := id(h.must(201, "ownerA", "POST", h.conA("/boosters"), map[string]any{"phone": phones["boosterA"], "nickname": "阿强"}))
	h.must(201, "ownerA", "POST", h.conA("/boosters"), map[string]any{"phone": phones["boosterA2"], "nickname": "阿伟"})
	h.must(201, "ownerB", "POST", h.conB("/boosters"), map[string]any{"phone": phones["boosterB"], "nickname": "小B"})
	return b
}

func (h *harness) status(user, path string, want string) map[string]any {
	h.t.Helper()
	m := h.must(200, user, "GET", path, nil)
	if m["status"] != want {
		h.t.Fatalf("%s status = %v, want %s: %v", path, m["status"], want, m)
	}
	return m
}

func me(oid uint64, action string) string { return fmt.Sprintf("/me/boost-orders/%d%s", oid, action) }
func bo(oid uint64, action string) string { return fmt.Sprintf("/booster/orders/%d%s", oid, action) }
func plat(oid uint64, action string) string {
	return fmt.Sprintf("/admin/boost-orders/%d%s", oid, action)
}

func TestHappyPath(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")

	// 本租户打手在接单池里能看到，别家打手和普通用户看不到
	if m := h.must(200, "boosterA", "GET", "/booster/pool", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("pool: %v", m)
	}
	if m := h.must(200, "boosterB", "GET", "/booster/pool", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("B pool: %v", m)
	}
	h.must(403, "buyer2", "GET", "/booster/pool", nil)
	h.must(404, "boosterB", "POST", bo(oid, "/accept"), nil)

	// 接单前不能看账号、不能交付
	h.must(404, "boosterA", "GET", bo(oid, "/credential"), nil)

	o := h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	if o["status"] != "in_progress" || o["accepted_at"] == nil || o["deadline_at"] == nil {
		t.Fatalf("accepted: %v", o)
	}
	h.must(409, "boosterA2", "POST", bo(oid, "/accept"), nil) // 已被接走

	// 账号只有接单的打手能看
	cred := h.must(200, "boosterA", "GET", bo(oid, "/credential"), nil)
	if cred["password"] != "game-pass-123" || cred["account"] != "wx_player" {
		t.Fatalf("credential: %v", cred)
	}
	h.must(404, "boosterA2", "GET", bo(oid, "/credential"), nil)
	h.must(403, "buyer2", "GET", bo(oid, "/credential"), nil)

	h.must(400, "boosterA", "POST", bo(oid, "/progress"), map[string]any{"note": "没截图"})
	// 只接受本人上传的截图：外站地址、别人上传的、用途不对的都不行
	h.must(400, "boosterA", "POST", bo(oid, "/progress"), map[string]any{"images": []string{"https://img.example.com/1.png"}})
	h.must(400, "boosterA", "POST", bo(oid, "/progress"), map[string]any{"images": []string{h.upload("buyer")}})
	h.must(400, "buyer", "POST", "/uploads", map[string]any{"purpose": "evidence", "content_type": "text/html"})
	h.must(400, "buyer", "POST", "/uploads", map[string]any{"purpose": "avatar", "content_type": "image/png"})
	h.must(200, "boosterA", "POST", bo(oid, "/progress"), h.shot("boosterA"))
	h.must(409, "buyer", "POST", me(oid, "/confirm"), nil) // 还没交付
	h.must(409, "buyer", "POST", me(oid, "/cancel"), nil)  // 已接单不能直接取消

	o = h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	if o["status"] != "delivered" || o["auto_accept_at"] == nil {
		t.Fatalf("delivered: %v", o)
	}
	h.must(404, "buyer2", "POST", me(oid, "/confirm"), nil)
	o = h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	if o["status"] != "completed" || o["finished_at"] == nil {
		t.Fatalf("completed: %v", o)
	}
	// 完成后账号删除
	h.must(409, "boosterA", "GET", bo(oid, "/credential"), nil)
	var n int
	h.db.QueryRow(`SELECT COUNT(*) FROM boost_credentials WHERE boost_order_id = ?`, oid).Scan(&n)
	if n != 0 {
		t.Fatal("credential not deleted")
	}

	// 操作记录：付款、接单、查看账号、进度、交付、验收
	d := h.must(200, "buyer", "GET", me(oid, ""), nil)
	var types []string
	for _, e := range d["events"].([]any) {
		types = append(types, e.(map[string]any)["type"].(string))
	}
	want := fmt.Sprint([]string{"paid", "accepted", "credential_viewed", "progress", "delivered", "confirmed"})
	if fmt.Sprint(types) != want {
		t.Fatalf("events = %v, want %v", types, want)
	}
	h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/boost-orders/%d", oid)), nil)
	h.must(200, "boosterA", "GET", bo(oid, ""), nil)

	// 通知：买家收到接单、进度、交付；打手收到新单和验收；别家打手什么都没有
	h.wantNotices("buyer", "boost.delivered", "boost.progress", "boost.accepted")
	h.wantNotices("boosterA", "boost.confirmed", "boost.paid")
	h.wantNotices("ownerA", "boost.confirmed", "boost.paid")
	h.wantNotices("boosterB")
	ns := h.must(200, "buyer", "GET", "/me/notifications", nil)["items"].([]any)
	first := ns[0].(map[string]any)
	if first["ref_type"] != "boost_order" || first["ref_id"].(float64) != float64(oid) || first["read_at"] != nil {
		t.Fatalf("notice: %v", first)
	}
	if n := h.must(200, "buyer", "GET", "/me/notifications/unread-count", nil)["count"].(float64); n != 3 {
		t.Fatalf("unread = %v", n)
	}
	h.must(204, "boosterA", "POST", "/me/notifications/read", map[string]any{"ids": []uint64{uint64(first["id"].(float64))}}) // 别人的不受影响
	h.must(204, "buyer", "POST", "/me/notifications/read", map[string]any{"ids": []uint64{uint64(first["id"].(float64))}})
	if n := h.must(200, "buyer", "GET", "/me/notifications/unread-count", nil)["count"].(float64); n != 2 {
		t.Fatalf("unread after one = %v", n)
	}
	h.must(204, "buyer", "POST", "/me/notifications/read", nil)
	if m := h.must(200, "buyer", "GET", "/me/notifications?unread=1", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("unread after all: %v", m)
	}
	h.must(404, "boosterA2", "GET", bo(oid, ""), nil)
	if m := h.must(200, "boosterA", "GET", "/booster/orders?status=completed", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("booster orders: %v", m)
	}
}

func TestAssignAndSuspendedBooster(t *testing.T) {
	h := setup(t, 0)
	bA := h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "黄金")

	// B 的打手不能派给 A 的单；B 也不能给 A 的单派单
	var bB uint64
	h.db.QueryRow(`SELECT id FROM boosters WHERE tenant_id = ?`, h.tenantB).Scan(&bB)
	h.must(403, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/assign", oid)), map[string]any{"booster_id": bB})
	h.must(404, "ownerB", "POST", h.conB(fmt.Sprintf("/boost-orders/%d/assign", oid)), map[string]any{"booster_id": bB})

	// 暂停的打手不能被派单，也不能接单
	h.must(200, "ownerA", "PATCH", h.conA(fmt.Sprintf("/boosters/%d", bA)), map[string]any{"status": "suspended"})
	h.must(403, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/assign", oid)), map[string]any{"booster_id": bA})
	h.must(403, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "ownerA", "PATCH", h.conA(fmt.Sprintf("/boosters/%d", bA)), map[string]any{"status": "active"})

	o := h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/assign", oid)), map[string]any{"booster_id": bA})
	if o["status"] != "in_progress" {
		t.Fatalf("assigned: %v", o)
	}
	h.must(409, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/assign", oid)), map[string]any{"booster_id": bA})
	h.must(200, "boosterA", "GET", bo(oid, "/credential"), nil)
}

func TestCancelAndTenantRefund(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()

	// 接单前买家取消：全额退款
	o1 := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(404, "buyer2", "POST", me(o1, "/cancel"), nil)
	o := h.must(200, "buyer", "POST", me(o1, "/cancel"), nil)
	if o["status"] != "refunded" || o["refunded_cents"].(float64) != 5000 {
		t.Fatalf("cancelled: %v", o)
	}
	_, po := h.call(h.tok["buyer"], "GET", "/pay/orders/"+o["order_no"].(string), nil)
	if po["status"] != "refunded" {
		t.Fatalf("payment after cancel: %v", po)
	}
	h.must(409, "buyer", "POST", me(o1, "/cancel"), nil)

	// 进行中协商部分退款：退 20 元，订单按完成处理
	o2 := h.paidOrder("buyer", item, "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(o2, "/accept"), nil)
	h.must(404, "ownerB", "POST", h.conB(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 2000})
	h.must(400, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 6000})
	o = h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 2000, "note": "只打到黄金"})
	if o["status"] != "completed" || o["refunded_cents"].(float64) != 2000 {
		t.Fatalf("partial refund: %v", o)
	}
	_, po = h.call(h.tok["buyer"], "GET", "/pay/orders/"+o["order_no"].(string), nil)
	if po["status"] != "partially_refunded" || po["refunded_cents"].(float64) != 2000 {
		t.Fatalf("payment after partial: %v", po)
	}
	h.must(409, "boosterA", "GET", bo(o2, "/credential"), nil)
}

func TestDisputeResolution(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	start := func() uint64 {
		oid := h.paidOrder("buyer", item, "白银", "铂金")
		h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
		h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
		return oid
	}

	// 申诉要写理由；申诉后不能验收、不会自动验收
	o1 := start()
	h.must(400, "buyer", "POST", me(o1, "/dispute"), map[string]any{"note": ""})
	h.must(404, "buyer2", "POST", me(o1, "/dispute"), map[string]any{"note": "没打完"})
	o := h.must(200, "buyer", "POST", me(o1, "/dispute"), map[string]any{"note": "实际只到黄金", "images": []string{h.upload("buyer")}})
	if o["status"] != "disputed" || o["dispute_reason"] != "实际只到黄金" {
		t.Fatalf("disputed: %v", o)
	}
	h.must(409, "buyer", "POST", me(o1, "/confirm"), nil)

	// 平台列表能筛出申诉单；只有平台能裁定
	if m := h.must(200, "admin", "GET", "/admin/boost-orders?status=disputed", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("platform disputed: %v", m)
	}
	h.must(403, "ownerA", "POST", plat(o1, "/resolve"), map[string]any{"refund_cents": 0, "note": "x"})
	h.must(400, "admin", "POST", plat(o1, "/resolve"), map[string]any{"refund_cents": 2000}) // 要写说明
	o = h.must(200, "admin", "POST", plat(o1, "/resolve"), map[string]any{"refund_cents": 2000, "note": "黄金到铂金未完成，退 20 元"})
	if o["status"] != "completed" || o["refunded_cents"].(float64) != 2000 {
		t.Fatalf("partial resolve: %v", o)
	}
	h.must(409, "admin", "POST", plat(o1, "/resolve"), map[string]any{"refund_cents": 0, "note": "再判一次"})

	// 判给商家
	o2 := start()
	h.must(200, "buyer", "POST", me(o2, "/dispute"), map[string]any{"note": "不满意"})
	o = h.must(200, "admin", "POST", plat(o2, "/resolve"), map[string]any{"refund_cents": 0, "note": "截图显示已到铂金"})
	if o["status"] != "completed" || o["refunded_cents"].(float64) != 0 {
		t.Fatalf("release: %v", o)
	}

	// 全额退款
	o3 := start()
	h.must(200, "buyer", "POST", me(o3, "/dispute"), map[string]any{"note": "号被封了"})
	o = h.must(200, "admin", "POST", plat(o3, "/resolve"), map[string]any{"refund_cents": 5000, "note": "全额退款"})
	if o["status"] != "refunded" || o["refunded_cents"].(float64) != 5000 {
		t.Fatalf("full resolve: %v", o)
	}
	d := h.must(200, "admin", "GET", plat(o3, ""), nil)
	evs := d["events"].([]any)
	if last := evs[len(evs)-1].(map[string]any); last["actor_role"] != "platform" {
		t.Fatalf("last event: %v", last)
	}
}

func TestSweeper(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	ctx := context.Background()
	svc := h.bst.Service()

	waiting := h.paidOrder("buyer", item, "白银", "黄金")
	delivered := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(delivered, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(delivered, "/deliver"), h.shot("boosterA"))
	disputed := h.paidOrder("buyer", item, "白银", "黄金")
	h.must(200, "boosterA", "POST", bo(disputed, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(disputed, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(disputed, "/dispute"), map[string]any{"note": "有问题"})

	// 还没到时间：什么都不做
	if r, err := svc.Sweep(ctx); err != nil || r.AutoRefunded+r.AutoConfirmed != 0 {
		t.Fatalf("early sweep: %+v %v", r, err)
	}
	// 25 小时后：无人接单的退款；交付的还没到 72 小时
	h.skew.Store(int64(25 * time.Hour))
	if r, err := svc.Sweep(ctx); err != nil || r.AutoRefunded != 1 || r.AutoConfirmed != 0 {
		t.Fatalf("25h sweep: %+v %v", r, err)
	}
	h.status("buyer", me(waiting, ""), "refunded")
	h.status("buyer", me(delivered, ""), "delivered")
	// 73 小时后：交付的自动验收；申诉中的不动
	h.skew.Store(int64(73 * time.Hour))
	if r, err := svc.Sweep(ctx); err != nil || r.AutoRefunded != 0 || r.AutoConfirmed != 1 {
		t.Fatalf("73h sweep: %+v %v", r, err)
	}
	h.status("buyer", me(delivered, ""), "completed")
	h.status("buyer", me(disputed, ""), "disputed")
	// 再跑一次不会重复处理
	if r, _ := svc.Sweep(ctx); r.AutoRefunded+r.AutoConfirmed != 0 {
		t.Fatalf("repeat sweep: %+v", r)
	}
	// 资金：退款的不分账，自动验收的分账，申诉的保持冻结
	h.wantWallet(2000, 1900, 0)
	h.wantBooks(100, 4000)
}

func TestOverdue(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "黄金") // 1 段 12 小时
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	if o := h.status("buyer", me(oid, ""), "in_progress"); o["overdue"] == true {
		t.Fatalf("overdue too early: %v", o)
	}
	h.skew.Store(int64(13 * time.Hour))
	if o := h.status("ownerA", h.conA(fmt.Sprintf("/boost-orders/%d", oid)), "in_progress"); o["overdue"] != true {
		t.Fatalf("not overdue: %v", o)
	}
}

// wantNotices 检查 user 收到的通知类型（新的在前）。
func (h *harness) wantNotices(user string, kinds ...string) {
	h.t.Helper()
	var got []string
	for _, n := range h.must(200, user, "GET", "/me/notifications", nil)["items"].([]any) {
		got = append(got, n.(map[string]any)["kind"].(string))
	}
	if fmt.Sprint(got) != fmt.Sprint(kinds) && !(len(got) == 0 && len(kinds) == 0) {
		h.t.Fatalf("%s notices = %v, want %v", user, got, kinds)
	}
}
