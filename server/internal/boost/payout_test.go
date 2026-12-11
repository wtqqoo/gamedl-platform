package boost_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"common/payment"

	"gameplatform/internal/ledger"
)

// fakePayout 是可控的打款渠道：transfer 和 query 依次返回预设结果，记下每次调用的单号。
type fakePayout struct {
	mu        sync.Mutex
	transfers []payment.Transfer
	queries   []string
	next      []payoutReply // Transfer 的结果
	query     payoutReply   // QueryTransfer 的结果
}

type payoutReply struct {
	r   payment.TransferResult
	err error
}

func (f *fakePayout) Transfer(_ context.Context, t payment.Transfer) (payment.TransferResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.transfers = append(f.transfers, t)
	if len(f.next) == 0 {
		return payment.TransferResult{}, errors.New("unexpected transfer")
	}
	r := f.next[0]
	f.next = f.next[1:]
	return r.r, r.err
}

func (f *fakePayout) QueryTransfer(_ context.Context, t payment.Transfer) (payment.TransferResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, t.TransferNo)
	return f.query.r, f.query.err
}

func (f *fakePayout) nos() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, t := range f.transfers {
		out = append(out, t.TransferNo)
	}
	return out
}

func (h *harness) syncPayouts(want int) {
	h.t.Helper()
	n, err := h.led.Service().SyncPayouts(context.Background(), 0)
	if err != nil || n != want {
		h.t.Fatalf("SyncPayouts = %d %v, want %d", n, err, want)
	}
}

func TestWithdrawalPayout(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	h.wantWallet(0, 4750, 0)

	req := func(amount int64, channel string) map[string]any {
		return map[string]any{"amount_cents": amount, "payee_channel": channel, "payee_name": "张三", "payee_account": "13800000000"}
	}
	w1 := id(h.must(201, "ownerA", "POST", h.conA("/withdrawals"), req(3000, "alipay")))
	w2 := id(h.must(201, "ownerA", "POST", h.conA("/withdrawals"), req(1000, "bank")))
	payout := func(id uint64) string { return fmt.Sprintf("/admin/withdrawals/%d/payout", id) }
	delete(h.payouts, ledger.PayeeBank) // 这个测试里银行卡没开自动打款

	if m := h.must(200, "admin", "GET", "/admin/withdrawals", nil); fmt.Sprint(m["payout_channels"]) != "[alipay]" {
		t.Fatalf("payout_channels: %v", m["payout_channels"])
	}
	h.must(403, "ownerA", "POST", payout(w1), map[string]any{})
	h.must(400, "admin", "POST", payout(w2), map[string]any{}) // 银行卡不能自动打款

	// 第一次：支付宝明确拒绝，回到待打款，记下原因，钱还在提现中
	h.payout.next = []payoutReply{{r: payment.TransferResult{Failed: true, Reason: "支付宝账号和姓名不匹配"}}}
	w := h.must(200, "admin", "POST", payout(w1), map[string]any{"note": "自动打款"})
	if w["status"] != "pending" || w["payout_error"] != "支付宝账号和姓名不匹配" || w["payout_no"] != fmt.Sprintf("W%d-1", w1) {
		t.Fatalf("failed payout: %v", w)
	}
	h.wantWallet(0, 750, 4000)
	if tr := h.payout.transfers[0]; tr.AmountCents != 3000 || tr.PayeeAccount != "13800000000" || tr.PayeeName != "张三" {
		t.Fatalf("transfer: %+v", tr)
	}

	// 第二次：结果不明，保持打款中；这时不能人工打款、驳回或再次自动打款
	h.payout.next = []payoutReply{{err: errors.New("timeout")}}
	w = h.must(200, "admin", "POST", payout(w1), map[string]any{})
	if w["status"] != "paying" || w["payout_no"] != fmt.Sprintf("W%d-2", w1) || w["payout_error"] != "" {
		t.Fatalf("unknown payout: %v", w)
	}
	h.must(409, "admin", "POST", payout(w1), map[string]any{})
	h.must(409, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", w1), map[string]any{"external_ref": "X"})
	h.must(409, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/reject", w1), map[string]any{"note": "x"})

	// 定时查询：渠道还在处理，什么都不变
	h.payout.query = payoutReply{r: payment.TransferResult{}}
	h.syncPayouts(0)
	// 渠道查不到（请求没到）：用同一个单号重新打款，这次成功
	h.payout.query = payoutReply{r: payment.TransferResult{NotFound: true}}
	h.payout.next = []payoutReply{{r: payment.TransferResult{Done: true, ChannelRef: "20261211110070000006210012345678"}}}
	h.syncPayouts(1)
	if got := fmt.Sprint(h.payout.nos()); got != fmt.Sprintf("[W%d-1 W%d-2 W%d-2]", w1, w1, w1) {
		t.Fatalf("transfer numbers: %s", got)
	}
	w = h.must(200, "ownerA", "GET", h.conA("/withdrawals"), nil)["items"].([]any)[1].(map[string]any)
	if w["status"] != "paid" || w["external_ref"] != "20261211110070000006210012345678" || w["reviewed_at"] == nil {
		t.Fatalf("paid: %v", w)
	}
	h.wantWallet(0, 750, 1000)
	h.wantBooks(250, 2000)
	h.syncPayouts(0) // 没有打款中的了
	h.must(409, "admin", "POST", payout(w1), map[string]any{})
	h.wantNotices("ownerA", "withdrawal.paid", "boost.confirmed", "boost.paid")
}

func TestWithdrawalPayoutImmediate(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	// 平台管理员能进商家后台，但不能替店主申请提现
	h.must(403, "admin", "POST", h.conA("/withdrawals"),
		map[string]any{"amount_cents": 4750, "payee_channel": "alipay", "payee_name": "李四", "payee_account": "ls@example.com"})
	w1 := id(h.must(201, "ownerA", "POST", h.conA("/withdrawals"),
		map[string]any{"amount_cents": 4750, "payee_channel": "alipay", "payee_name": "张三", "payee_account": "zs@example.com"}))

	// 渠道直接成功
	h.payout.next = []payoutReply{{r: payment.TransferResult{Done: true, ChannelRef: "A1"}}}
	w := h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/payout", w1), map[string]any{})
	if w["status"] != "paid" || w["external_ref"] != "A1" {
		t.Fatalf("payout: %v", w)
	}
	h.wantWallet(0, 0, 0)
	h.wantBooks(250, 250) // 平台手上：50 元收款 - 47.5 元打款
}

// 提现到银行卡走银行卡的打款渠道，收款账号是卡号
func TestWithdrawalPayoutBankCard(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	w1 := id(h.must(201, "ownerA", "POST", h.conA("/withdrawals"),
		map[string]any{"amount_cents": 4750, "payee_channel": "bank", "payee_name": "张三", "payee_account": "6222021234567890"}))

	list := h.must(200, "admin", "GET", "/admin/withdrawals?status=pending", nil)
	if fmt.Sprint(list["payout_channels"]) != "[alipay bank]" {
		t.Fatalf("payout_channels = %v", list["payout_channels"])
	}
	h.bank.next = []payoutReply{{r: payment.TransferResult{Done: true, ChannelRef: "B1"}}}
	w := h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/payout", w1), map[string]any{})
	if w["status"] != "paid" || w["external_ref"] != "B1" {
		t.Fatalf("payout: %v", w)
	}
	if len(h.bank.transfers) != 1 || h.bank.transfers[0].PayeeAccount != "6222021234567890" || len(h.payout.transfers) != 0 {
		t.Fatalf("bank transfers %v, alipay transfers %v", h.bank.transfers, h.payout.transfers)
	}
	h.wantWallet(0, 0, 0)
}
