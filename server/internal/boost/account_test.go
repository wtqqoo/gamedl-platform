package boost_test

import (
	"fmt"
	"testing"

	"common/identity"
)

func (h *harness) deletionCheck(user string) (bool, string) {
	h.t.Helper()
	m := h.must(200, user, "GET", "/auth/delete-account", nil)
	reason, _ := m["reason"].(string)
	return m["ok"] == true, reason
}

func (h *harness) deleteAccount(want int, user string) map[string]any {
	h.t.Helper()
	h.must(204, "", "POST", "/auth/sms/send", map[string]any{"phone": phones[user], "purpose": "delete_account"})
	return h.must(want, user, "POST", "/auth/delete-account", map[string]any{"code": h.sms.LastCode(phones[user], identity.PurposeDeleteAccount)})
}

func TestAccountDeletion(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()

	if ok, reason := h.deletionCheck("admin"); ok || reason != "平台管理员账号不能自助注销" {
		t.Fatalf("admin: %v %q", ok, reason)
	}
	if ok, reason := h.deletionCheck("ownerA"); ok || reason == "" {
		t.Fatalf("owner: %v %q", ok, reason)
	}
	h.deleteAccount(409, "ownerA")

	// 买家有进行中的订单、打手有在做的单：都不能注销
	oid := h.paidOrder("buyer", item, "白银", "铂金")
	if ok, reason := h.deletionCheck("buyer"); ok || reason != "你还有 1 个进行中的代练订单，完成或退款后才能注销" {
		t.Fatalf("buyer: %v %q", ok, reason)
	}
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	if ok, reason := h.deletionCheck("boosterA"); ok || reason != "你作为打手还有 1 个进行中的代练，交付并结束后才能注销" {
		t.Fatalf("booster: %v %q", ok, reason)
	}
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)

	// 待支付的订单不拦，游戏账号密码留着（付款后打手还要用）
	pending := id(h.order("buyer", item, "白银", "黄金"))
	if ok, _ := h.deletionCheck("buyer"); !ok {
		t.Fatal("buyer should be able to delete after the order completed")
	}
	h.deleteAccount(204, "buyer")
	var creds int
	h.db.QueryRow(`SELECT COUNT(*) FROM boost_credentials WHERE boost_order_id = ?`, pending).Scan(&creds)
	if creds != 1 {
		t.Fatalf("pending order credentials = %d", creds)
	}
	// 订单记录还在，商家看到的是“已注销用户”
	o := h.must(200, "ownerA", "GET", h.conA(fmt.Sprintf("/boost-orders/%d", oid)), nil)
	if o["status"] != "completed" {
		t.Fatalf("order after buyer deleted: %v", o)
	}

	// 商家管理员注销：移出商家后台
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "admin"})
	h.deleteAccount(204, "buyer2")
	var members int
	h.db.QueryRow(`SELECT COUNT(*) FROM tenant_members tm JOIN users u ON u.id = tm.user_id WHERE u.username LIKE 'deleted_%'`).Scan(&members)
	if members != 0 {
		t.Fatalf("deleted user still a member: %d", members)
	}

	// 打手注销：打手身份停用
	h.deleteAccount(204, "boosterA")
	var status, nick string
	h.db.QueryRow(`SELECT b.status, b.nickname FROM boosters b JOIN users u ON u.id = b.user_id WHERE u.username LIKE 'deleted_%'`).Scan(&status, &nick)
	if status != "suspended" || nick != "已注销打手" {
		t.Fatalf("booster after delete: %s %s", status, nick)
	}
	// 手机号释放，可以用验证码重新注册成新账号
	h.must(204, "", "POST", "/auth/sms/send", map[string]any{"phone": phones["buyer"], "purpose": "login"})
	m := h.must(200, "", "POST", "/auth/sms/login", map[string]any{"phone": phones["buyer"], "code": h.sms.LastCode(phones["buyer"], identity.PurposeLogin)})
	if m["created"] != true {
		t.Fatalf("re-register: %v", m)
	}
}
