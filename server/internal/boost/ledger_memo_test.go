package boost_test

import (
	"fmt"
	"slices"
	"testing"
)

// 资金流水的说明写上业务和订单号；平台打款没写备注时也有说明。
func TestLedgerMemo(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	memos := func() []string {
		var out []string
		for _, e := range h.must(200, "ownerA", "GET", h.conA("/wallet/entries?limit=100"), nil)["items"].([]any) {
			out = append(out, e.(map[string]any)["memo"].(string))
		}
		return out
	}
	want := func(memo string) {
		t.Helper()
		if got := memos(); !slices.Contains(got, memo) {
			t.Fatalf("no entry %q in %q", memo, got)
		}
	}
	orderNo := func(oid uint64) string {
		return h.must(200, "buyer", "GET", me(oid, ""), nil)["order_no"].(string)
	}

	// 代练：付款、部分退款（交付后部分退款直接按剩下的钱完成分账）
	boost := h.paidOrder("buyer", h.item(), "白银", "铂金")
	no := orderNo(boost)
	h.must(200, "boosterA", "POST", bo(boost, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(boost, "/deliver"), h.shot("boosterA"))
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", boost)), map[string]any{"amount_cents": 1000})
	want("代练订单付款 " + no)
	want("代练订单退款 " + no)
	want("代练订单完成分账 " + no + "，抽佣 5.00%")

	// 租号：付款写的是租号
	rent := h.rentalOrder("buyer", h.rentalItem(), 2)
	want("租号订单付款 " + orderNo(rent))

	// 提现打款，平台没写备注
	w := h.withdraw(201, "ownerA", h.conA("/withdrawals"), map[string]any{"amount_cents": 1000, "payee_channel": "alipay", "payee_name": "张三",
		"payee_account": "zs@example.com"})
	h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", id(w)), map[string]any{"external_ref": "ALIPAY-1"})
	want("提现已打款")
}
