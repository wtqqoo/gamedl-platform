package identity_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"common/identity"
)

func TestDeleteAccount(t *testing.T) {
	sms := identity.NewMockSMS()
	cfg := smsConfig(sms)
	var blocked bool
	var cleaned []uint64
	cfg.DeleteAccountCheck = func(ctx context.Context, tx *sql.Tx, u identity.User) error {
		if blocked {
			return identity.DeletionBlocked("还有 %d 个进行中的订单", 2)
		}
		return nil
	}
	cfg.OnAccountDeleted = func(ctx context.Context, tx *sql.Tx, u identity.User) error {
		cleaned = append(cleaned, u.ID)
		return nil
	}
	h := newHarness(t, cfg)
	const phone = "13800138000"
	smsLogin := func() (string, string, uint64) {
		t.Helper()
		h.sendCode(phone, identity.PurposeLogin)
		code, m := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": phone, "code": sms.LastCode(phone, identity.PurposeLogin)})
		if code != 200 {
			t.Fatalf("login: %d %v", code, m)
		}
		return m["access_token"].(string), m["refresh_token"].(string), uint64(m["user"].(map[string]any)["id"].(float64))
	}
	tok, refresh, uid := smsLogin()

	// 业务拦住
	blocked = true
	if code, m := h.call(tok, "GET", "/auth/delete-account", nil); code != 200 || m["ok"] != false || m["reason"] != "还有 2 个进行中的订单" {
		t.Fatalf("check blocked: %d %v", code, m)
	}
	h.sendCode(phone, identity.PurposeDeleteAccount)
	if code, m := h.call(tok, "POST", "/auth/delete-account", map[string]string{"code": sms.LastCode(phone, identity.PurposeDeleteAccount)}); code != 409 || m["error"] != "还有 2 个进行中的订单" {
		t.Fatalf("delete blocked: %d %v", code, m)
	}
	blocked = false
	if code, m := h.call(tok, "GET", "/auth/delete-account", nil); code != 200 || m["ok"] != true {
		t.Fatalf("check ok: %d %v", code, m)
	}
	// 要本人手机号的验证码：没填、填错、用别的用途的都不行
	if code, _ := h.call(tok, "POST", "/auth/delete-account", map[string]string{}); code != 400 {
		t.Fatalf("no code = %d", code)
	}
	if code, _ := h.call(tok, "POST", "/auth/delete-account", map[string]string{"code": "000000"}); code != 400 {
		t.Fatalf("wrong code = %d", code)
	}
	h.sendCode(phone, identity.PurposeLogin)
	if code, _ := h.call(tok, "POST", "/auth/delete-account", map[string]string{"code": sms.LastCode(phone, identity.PurposeLogin)}); code != 400 {
		t.Fatalf("login code accepted for deletion = %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/delete-account", map[string]string{}); code != 401 {
		t.Fatalf("anonymous = %d", code)
	}

	h.sendCode(phone, identity.PurposeDeleteAccount)
	if code, m := h.call(tok, "POST", "/auth/delete-account", map[string]string{"code": sms.LastCode(phone, identity.PurposeDeleteAccount)}); code != 204 {
		t.Fatalf("delete: %d %v", code, m)
	}
	if len(cleaned) != 1 || cleaned[0] != uid {
		t.Fatalf("OnAccountDeleted calls: %v", cleaned)
	}
	u, err := h.mod.Service().GetUser(context.Background(), uid)
	if err != nil || u.Phone != "" || u.Email != "" || u.HasPassword || !u.Disabled || u.DisplayName != "已注销用户" || u.Username != fmt.Sprint("deleted_", uid) {
		t.Fatalf("anonymized user: %+v %v", u, err)
	}
	// 刷新令牌失效，再注销一次报账号不存在
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": refresh}); code != 401 {
		t.Fatalf("refresh after delete = %d", code)
	}
	if err := h.mod.DeleteAccount(context.Background(), uid); err == nil {
		t.Fatal("deleting twice should fail")
	}
	// 手机号可以重新注册，是一个新账号
	_, _, uid2 := smsLogin()
	if uid2 == uid {
		t.Fatal("re-registered phone reused the deleted account")
	}
}

func TestDeleteAccountByPassword(t *testing.T) {
	h := newHarness(t, identity.Config{Roles: []identity.Role{"user"}})
	uid := must(t)(h.mod.Service().CreateUser(context.Background(), identity.NewUser{Role: "user", Username: "alice", Password: "password123"}))
	code, tok2, _ := h.login("", "alice", "password123")
	if code != 200 {
		t.Fatal("login")
	}
	if code, _ := h.call(tok2, "POST", "/auth/delete-account", map[string]string{"password": "wrong-pass1"}); code != 400 {
		t.Fatalf("wrong password = %d", code)
	}
	if code, m := h.call(tok2, "POST", "/auth/delete-account", map[string]string{"password": "password123"}); code != 204 {
		t.Fatalf("delete: %d %v", code, m)
	}
	if code, _, _ := h.login("", "alice", "password123"); code == 200 {
		t.Fatal("deleted account can still log in")
	}
	if u, _ := h.mod.Service().GetUser(context.Background(), uid); !u.Disabled {
		t.Fatalf("user: %+v", u)
	}
}
