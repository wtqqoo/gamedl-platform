package identity_test

import (
	"context"
	"errors"
	"testing"

	"common/identity"
)

func TestSecondFactorLogin(t *testing.T) {
	sms := identity.NewMockSMS()
	cfg := smsConfig(sms)
	cfg.SecondFactor = func(u identity.User) bool { return u.Role == "admin" }
	h := newHarness(t, cfg)
	ctx := context.Background()
	svc := h.mod.Service()
	const adminPhone = "13900139000"
	must(t)(svc.CreateUser(ctx, identity.NewUser{Role: "admin", Username: "boss", Password: "bosspass1", Phone: adminPhone}))
	must(t)(svc.CreateUser(ctx, identity.NewUser{Role: "admin", Username: "nophone", Password: "bosspass1"}))
	must(t)(svc.CreateUser(ctx, identity.NewUser{Role: "user", Username: "plain", Password: "userpass1", Phone: "13900139001"}))

	// 普通用户不受影响
	if code, tok, _ := h.login("", "plain", "userpass1"); code != 200 || tok == "" {
		t.Fatalf("plain login = %d", code)
	}
	// 密码错误照常 401，不发验证码
	if code, _, _ := h.login("", "boss", "wrongpass1"); code != 401 || sms.LastCode(adminPhone, identity.PurposeLogin2FA) != "" {
		t.Fatalf("wrong password = %d", code)
	}
	// 密码对：202，不给令牌，验证码发到本人手机
	code, m := h.call("", "POST", "/auth/login", map[string]string{"username": "boss", "password": "bosspass1"})
	if code != 202 || m["access_token"] != nil || m["second_factor"] != "sms" || m["phone"] != "139****9000" {
		t.Fatalf("password step: %d %v", code, m)
	}
	mfa := m["mfa_token"].(string)
	otp := sms.LastCode(adminPhone, identity.PurposeLogin2FA)
	if len(otp) != 6 {
		t.Fatalf("2fa code = %q", otp)
	}
	// 验证码错误、mfa_token 被改都不行
	if code, _ := h.call("", "POST", "/auth/login/2fa", map[string]string{"mfa_token": mfa, "code": "000000"}); code != 400 && otp != "000000" {
		t.Fatalf("wrong code = %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/login/2fa", map[string]string{"mfa_token": mfa + "0", "code": otp}); code != 401 {
		t.Fatalf("tampered token = %d", code)
	}
	code, m = h.call("", "POST", "/auth/login/2fa", map[string]string{"mfa_token": mfa, "code": otp})
	if code != 200 || m["access_token"] == nil {
		t.Fatalf("2fa: %d %v", code, m)
	}
	// 验证码只能用一次
	if code, _ := h.call("", "POST", "/auth/login/2fa", map[string]string{"mfa_token": mfa, "code": otp}); code != 400 {
		t.Fatalf("reused code = %d", code)
	}
	// 登录验证码不能拿去当确认验证码用，反之亦然（用途隔离）
	if err := h.mod.VerifyOwnCode(ctx, 1, otp); !errors.Is(err, identity.ErrCodeInvalid) && !errors.Is(err, identity.ErrNoPhone) {
		t.Fatalf("cross purpose: %v", err)
	}

	// 这类账号不能只用短信验证码登录
	if c := h.sendCode(adminPhone, identity.PurposeLogin); c != 204 {
		t.Fatalf("send login code = %d", c)
	}
	if code, _ := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": adminPhone, "code": sms.LastCode(adminPhone, identity.PurposeLogin)}); code != 403 {
		t.Fatalf("sms-only admin login = %d", code)
	}
	// 没绑定手机的管理员无法完成登录
	if code, _, _ := h.login("", "nophone", "bosspass1"); code != 403 {
		t.Fatalf("no-phone admin = %d", code)
	}
}

func TestVerifyOwnCode(t *testing.T) {
	sms := identity.NewMockSMS()
	h := newHarness(t, smsConfig(sms))
	ctx := context.Background()
	svc := h.mod.Service()
	const phone = "13900139002"
	uid, err := svc.CreateUser(ctx, identity.NewUser{Role: "user", Username: "owner", Password: "ownerpass1", Phone: phone})
	if err != nil {
		t.Fatal(err)
	}
	_, tok, _ := h.login("", "owner", "ownerpass1")

	if code, _ := h.call("", "POST", "/auth/sms/send-verify", nil); code != 401 {
		t.Fatalf("anonymous send = %d", code)
	}
	code, m := h.call(tok, "POST", "/auth/sms/send-verify", nil)
	if code != 200 || m["phone"] != "139****9002" {
		t.Fatalf("send verify: %d %v", code, m)
	}
	otp := sms.LastCode(phone, identity.PurposeVerify)
	if err := h.mod.VerifyOwnCode(ctx, uid, "999999"); !errors.Is(err, identity.ErrCodeInvalid) && otp != "999999" {
		t.Fatalf("wrong code: %v", err)
	}
	if err := h.mod.VerifyOwnCode(ctx, uid, otp); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := h.mod.VerifyOwnCode(ctx, uid, otp); !errors.Is(err, identity.ErrCodeInvalid) {
		t.Fatalf("reuse: %v", err)
	}
}

func TestSecondFactorNeedsSMS(t *testing.T) {
	cfg := identity.Config{DB: openDB(t), JWTSecret: secret, Roles: []identity.Role{"admin"},
		SecondFactor: func(identity.User) bool { return true }}
	if _, err := identity.New(cfg); err == nil {
		t.Fatal("want error without SMS")
	}
}
