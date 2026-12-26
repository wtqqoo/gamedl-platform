package boost_test

import (
	"fmt"
	"testing"
)

// 平台审核提现时的提醒：商家第一次提现、收款账户和上一笔已打款的不一样（店主账号被盗时常见）。
// 只和已打款的比，驳回的、还没处理的不算。
func TestWithdrawalPayeeHint(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)

	alipay := map[string]any{"amount_cents": 1000, "payee_channel": "alipay", "payee_name": "张三", "payee_account": "zs@example.com"}
	pending := func() []map[string]any {
		var out []map[string]any
		for _, it := range h.must(200, "admin", "GET", "/admin/withdrawals?status=pending", nil)["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		return out
	}

	// 第一次提现
	w1 := h.withdraw(201, "ownerA", h.conA("/withdrawals"), alipay)
	if l := pending(); len(l) != 1 || l[0]["payee_hint"] != "first" || l[0]["prev_payee"] != nil {
		t.Fatalf("first: %v", l)
	}
	// 商家自己看不到这个提醒
	if mine := h.must(200, "ownerA", "GET", h.conA("/withdrawals"), nil)["items"].([]any)[0].(map[string]any); mine["payee_hint"] != nil {
		t.Fatalf("tenant sees hint: %v", mine)
	}
	// 第一笔还没打款时第二笔也算第一次；驳回后第三笔还是第一次
	w2 := h.withdraw(201, "ownerA", h.conA("/withdrawals"), alipay)
	if l := pending(); len(l) != 2 || l[0]["payee_hint"] != "first" {
		t.Fatalf("second before paid: %v", l)
	}
	h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/reject", id(w2)), map[string]any{"note": "重复申请"})
	h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", id(w1)), map[string]any{"external_ref": "ALIPAY-1"})

	// 同一个账户：没有提醒
	h.withdraw(201, "ownerA", h.conA("/withdrawals"), alipay)
	if l := pending(); len(l) != 1 || l[0]["payee_hint"] != nil {
		t.Fatalf("same payee: %v", l)
	}
	// 换成银行卡：提醒换了收款账户，并给出上一笔的账户
	h.withdraw(201, "ownerA", h.conA("/withdrawals"), map[string]any{"amount_cents": 1000, "payee_channel": "bank", "payee_name": "李四",
		"payee_account": "6222020000000000"})
	l := pending()
	if len(l) != 2 || l[0]["payee_hint"] != "changed" || l[1]["payee_hint"] != nil {
		t.Fatalf("changed: %v", l)
	}
	if p := l[0]["prev_payee"].(map[string]any); p["channel"] != "alipay" || p["name"] != "张三" || p["account"] != "zs@example.com" {
		t.Fatalf("prev payee: %v", p)
	}
	// 只改了姓名也算换了
	h.withdraw(201, "ownerA", h.conA("/withdrawals"), map[string]any{"amount_cents": 1000, "payee_channel": "alipay", "payee_name": "张叁",
		"payee_account": "zs@example.com"})
	if l := pending(); l[0]["payee_hint"] != "changed" {
		t.Fatalf("name changed: %v", l[0])
	}
}
