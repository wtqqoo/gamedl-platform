package boost_test

import (
	"context"
	"fmt"
	"testing"

	"gameplatform/internal/ledger"
)

func (h *harness) wallet(user, con string) (pending, available, withdrawing float64) {
	h.t.Helper()
	w := h.must(200, user, "GET", con, nil)
	return w["pending_cents"].(float64), w["available_cents"].(float64), w["withdrawing_cents"].(float64)
}

func (h *harness) wantWallet(pending, available, withdrawing float64) {
	h.t.Helper()
	if p, a, w := h.wallet("ownerA", h.conA("/wallet")); p != pending || a != available || w != withdrawing {
		h.t.Fatalf("wallet = %v/%v/%v, want %v/%v/%v", p, a, w, pending, available, withdrawing)
	}
}

// wantBooks 核对总账：平台抽佣、平台手上的钱，并且全部账户相加为 0。
func (h *harness) wantBooks(commission, held float64) {
	h.t.Helper()
	sm := h.must(200, "admin", "GET", "/admin/ledger/summary", nil)
	if sm["balanced"] != true || sm["commission_cents"].(float64) != commission || sm["held_cents"].(float64) != held {
		h.t.Fatalf("summary: %v (want commission %v, held %v)", sm, commission, held)
	}
}

func TestSettlement(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	work := func() uint64 { // 50 元的单，接单并交付
		oid := h.paidOrder("buyer", item, "白银", "铂金")
		h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
		h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
		return oid
	}

	// 付款：进冻结中
	o1 := work()
	h.wantWallet(5000, 0, 0)
	h.wantBooks(0, 5000)
	h.must(404, "ownerB", "GET", h.conA("/wallet"), nil)
	if p, _, _ := h.wallet("ownerB", h.conB("/wallet")); p != 0 {
		t.Fatalf("B wallet pending = %v", p)
	}

	// 完成：按 5% 抽佣，47.5 元进可提现
	h.must(200, "buyer", "POST", me(o1, "/confirm"), nil)
	h.wantWallet(0, 4750, 0)
	h.wantBooks(250, 5000)

	// 部分退款 20 元：实收 30 元，抽佣 1.5 元
	o2 := work()
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 2000})
	h.wantWallet(0, 4750+2850, 0)
	h.wantBooks(250+150, 5000+3000)

	// 全额退款：不分账
	o3 := work()
	h.must(200, "buyer", "POST", me(o3, "/dispute"), map[string]any{"note": "没打"})
	h.wantWallet(5000, 7600, 0) // 申诉期间钱保持冻结
	h.must(200, "admin", "POST", plat(o3, "/resolve"), map[string]any{"refund_cents": 5000, "note": "全额退"})
	h.wantWallet(0, 7600, 0)
	h.wantBooks(400, 8000)

	// 裁定判给商家：全额分账
	o4 := work()
	h.must(200, "buyer", "POST", me(o4, "/dispute"), map[string]any{"note": "不满意"})
	h.must(200, "admin", "POST", plat(o4, "/resolve"), map[string]any{"refund_cents": 0, "note": "已完成"})
	h.wantWallet(0, 12350, 0)
	h.wantBooks(650, 13000)

	// 抽佣按下单时的快照，四舍五入：3.33% × 50 元 = 1.665 元 → 1.67 元
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantA), map[string]any{"commission_bps": 333})
	o5 := work()
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantA), map[string]any{"commission_bps": 2000})
	h.must(200, "buyer", "POST", me(o5, "/confirm"), nil)
	h.wantWallet(0, 12350+4833, 0)
	h.wantBooks(650+167, 18000)

	// 流水：最新一条是 o5 的分账
	es := h.must(200, "ownerA", "GET", h.conA("/wallet/entries?limit=2"), nil)["items"].([]any)
	if len(es) != 2 || es[0].(map[string]any)["kind"] != "settle" || es[0].(map[string]any)["ref_id"].(float64) != float64(o5) {
		t.Fatalf("entries: %v", es)
	}
	next := h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/wallet/entries?before_id=%v", es[1].(map[string]any)["id"])), nil)["items"].([]any)
	if len(next) == 0 {
		t.Fatal("no older entries")
	}
	h.must(403, "ownerA", "GET", "/admin/ledger/summary", nil)

	// 支付后台不能绕过代练订单直接退款
	o6 := h.paidOrder("buyer", item, "白银", "黄金")
	no := h.must(200, "buyer", "GET", me(o6, ""), nil)["order_no"].(string)
	h.must(409, "admin", "POST", "/admin/pay/orders/"+no+"/refund", map[string]any{"reason": "x"})
}

func TestWithdrawal(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	h.wantWallet(0, 4750, 0)

	req := func(amount int64) map[string]any {
		return map[string]any{"amount_cents": amount, "payee_channel": "alipay", "payee_name": "张三", "payee_account": "zhangsan@example.com"}
	}
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), req(999))  // 低于最低提现
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), req(4751)) // 超过可提现
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), map[string]any{"amount_cents": 1000, "payee_channel": "wechat", "payee_name": "张三", "payee_account": "x"})
	h.must(404, "ownerB", "POST", h.conA("/withdrawals"), req(1000))
	// 只有店主能申请提现
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "admin"})
	h.must(403, "buyer2", "POST", h.conA("/withdrawals"), req(1000))
	h.must(200, "buyer2", "GET", h.conA("/withdrawals"), nil)

	w1 := id(h.must(201, "ownerA", "POST", h.conA("/withdrawals"), req(3000)))
	h.wantWallet(0, 1750, 3000)
	w2 := id(h.must(201, "ownerA", "POST", h.conA("/withdrawals"), req(1750)))
	h.wantWallet(0, 0, 4750)
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), req(1000))

	if m := h.must(200, "admin", "GET", "/admin/withdrawals?status=pending", nil); len(m["items"].([]any)) != 2 {
		t.Fatalf("pending withdrawals: %v", m)
	}
	h.must(403, "ownerA", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", w1), map[string]any{"external_ref": "T1"})

	// 打款：要填流水号，处理过不能再处理
	h.must(400, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", w1), map[string]any{})
	w := h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", w1), map[string]any{"external_ref": "ALIPAY-20261025-1"})
	if w["status"] != "paid" || w["external_ref"] != "ALIPAY-20261025-1" || w["reviewed_at"] == nil {
		t.Fatalf("approved: %v", w)
	}
	h.must(409, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/reject", w1), map[string]any{"note": "x"})
	h.wantWallet(0, 0, 1750)
	h.wantBooks(250, 2000) // 平台手上：50 元收款 - 30 元打款

	// 驳回：要写原因，钱回到可提现
	h.must(400, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/reject", w2), map[string]any{"note": ""})
	h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/reject", w2), map[string]any{"note": "收款人和店主实名不一致"})
	h.wantWallet(0, 1750, 0)
	h.wantBooks(250, 2000)

	h.wantNotices("ownerA", "withdrawal.rejected", "withdrawal.paid", "boost.confirmed", "boost.paid")
	ws := h.must(200, "ownerA", "GET", h.conA("/withdrawals"), nil)["items"].([]any)
	if len(ws) != 2 || ws[0].(map[string]any)["status"] != "rejected" {
		t.Fatalf("tenant withdrawals: %v", ws)
	}
	if m := h.must(200, "ownerB", "GET", h.conB("/withdrawals"), nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("B withdrawals: %v", m)
	}
}

func TestLedgerPost(t *testing.T) {
	h := setup(t, 0)
	ctx := context.Background()
	svc := h.led.Service()
	post := func(txn ledger.Txn) (bool, error) {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		ok, err := svc.Post(ctx, tx, txn)
		if err != nil {
			tx.Rollback()
			return ok, err
		}
		return ok, tx.Commit()
	}
	in := ledger.Txn{RefType: "test", RefID: 1, Kind: "in", Legs: []ledger.Leg{
		{Account: ledger.Platform(ledger.Clearing), Delta: -100}, {Account: ledger.Tenant(h.tenantA, ledger.Available), Delta: 100}}}
	if ok, err := post(in); !ok || err != nil {
		t.Fatalf("first post: %v %v", ok, err)
	}
	if ok, err := post(in); ok || err != nil { // 重复提交被忽略
		t.Fatalf("duplicate post: %v %v", ok, err)
	}
	if _, err := post(ledger.Txn{RefType: "test", RefID: 2, Kind: "x", Legs: []ledger.Leg{
		{Account: ledger.Tenant(h.tenantA, ledger.Available), Delta: -100}}}); err != ledger.ErrUnbalanced {
		t.Fatalf("unbalanced: %v", err)
	}
	// 余额不能扣成负数，整笔回滚
	if _, err := post(ledger.Txn{RefType: "test", RefID: 3, Kind: "out", Legs: []ledger.Leg{
		{Account: ledger.Tenant(h.tenantA, ledger.Available), Delta: -101}, {Account: ledger.Platform(ledger.Clearing), Delta: 101}}}); err != ledger.ErrInsufficient {
		t.Fatalf("overdraft: %v", err)
	}
	h.wantWallet(0, 100, 0)
	h.wantBooks(0, 100)
}
