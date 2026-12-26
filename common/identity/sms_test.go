package identity_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"common/identity"
	"common/ratelimit"
)

func smsConfig(sms *identity.MockSMS) identity.Config {
	return identity.Config{
		Roles:       []identity.Role{"user", "admin"},
		SMS:         sms,
		AllowSignup: true,
		SignupRole:  "user",
	}
}

func (h *harness) sendCode(phone string, purpose identity.Purpose) int {
	h.t.Helper()
	code, _ := h.call("", "POST", "/auth/sms/send", map[string]string{"phone": phone, "purpose": string(purpose)})
	return code
}

func TestSMSLoginAutoSignupAndSetPassword(t *testing.T) {
	sms := identity.NewMockSMS()
	h := newHarness(t, smsConfig(sms))
	const phone = "13800138000"

	if code := h.sendCode("+86 138-0013-8000", identity.PurposeLogin); code != 204 {
		t.Fatalf("send = %d", code)
	}
	otp := sms.LastCode(phone, identity.PurposeLogin)
	if len(otp) != 6 {
		t.Fatalf("code = %q", otp)
	}
	code, m := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": phone, "code": otp})
	if code != 200 || m["created"] != true {
		t.Fatalf("sms login: %d %v", code, m)
	}
	user := m["user"].(map[string]any)
	if user["phone"] != phone || user["has_password"] != false || user["role"] != "user" || user["display_name"] != "用户8000" {
		t.Fatalf("new user: %v", user)
	}
	tok := m["access_token"].(string)

	// 同一个验证码不能再用
	if code, _ := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": phone, "code": otp}); code != 400 {
		t.Fatalf("reused code = %d", code)
	}
	// 没有密码时可以不填原密码直接设置
	if code, m := h.call(tok, "POST", "/auth/password", map[string]string{"new_password": "newpass123"}); code != 204 {
		t.Fatalf("set password: %d %v", code, m)
	}
	// 单租户模式下可以用手机号 + 密码登录
	if code, _, _ := h.login("", phone, "newpass123"); code != 200 {
		t.Fatalf("password login by phone = %d", code)
	}
	// 有密码之后，修改密码必须带原密码
	if code, _ := h.call(tok, "POST", "/auth/password", map[string]string{"new_password": "another123"}); code != 400 {
		t.Fatalf("change without old password = %d", code)
	}
	// 再次验证码登录：不会重复建号
	h.sendCode(phone, identity.PurposeLogin)
	code, m = h.call("", "POST", "/auth/sms/login", map[string]string{"phone": phone, "code": sms.LastCode(phone, identity.PurposeLogin)})
	if code != 200 || m["created"] != false {
		t.Fatalf("second sms login: %d %v", code, m)
	}
}

func TestRegisterWithPassword(t *testing.T) {
	sms := identity.NewMockSMS()
	h := newHarness(t, smsConfig(sms))
	const phone = "13700137000"
	h.sendCode(phone, identity.PurposeSignup)
	otp := sms.LastCode(phone, identity.PurposeSignup)
	reg := func(pw string) (int, map[string]any) {
		return h.call("", "POST", "/auth/register", map[string]string{"phone": phone, "code": otp, "password": pw, "display_name": "小明"})
	}
	// 密码太短：直接拒绝，验证码不被消耗
	if code, _ := reg("short"); code != 400 {
		t.Fatalf("weak password = %d", code)
	}
	code, m := reg("goodpass1")
	if code != 200 || m["user"].(map[string]any)["display_name"] != "小明" || m["user"].(map[string]any)["has_password"] != true {
		t.Fatalf("register: %d %v", code, m)
	}
	if code, _, _ := h.login("", phone, "goodpass1"); code != 200 {
		t.Fatalf("login after register = %d", code)
	}
	// 已注册的号码：发送接口同样返回 204，但不真正发短信
	if code := h.sendCode(phone, identity.PurposeSignup); code != 204 {
		t.Fatalf("send for registered = %d", code)
	}
	if sms.LastCode(phone, identity.PurposeSignup) != otp {
		t.Fatal("code must not be sent to a registered phone for signup")
	}
}

func TestSignupDisabled(t *testing.T) {
	sms := identity.NewMockSMS()
	cfg := smsConfig(sms)
	cfg.AllowSignup = false
	h := newHarness(t, cfg)
	svc := h.mod.Service()
	ctx := context.Background()
	must(t)(svc.CreateUser(ctx, identity.NewUser{Role: "user", Username: "old", Password: "pass12345", Phone: "13600136000"}))

	if code, _ := h.call("", "POST", "/auth/register", map[string]string{}); code != 404 {
		t.Fatalf("register route = %d", code)
	}
	if code := h.sendCode("13600136001", identity.PurposeSignup); code != 400 {
		t.Fatalf("send signup = %d", code)
	}
	// 未注册号码的登录验证码不发，已注册的照常
	h.sendCode("13600136001", identity.PurposeLogin)
	if sms.LastCode("13600136001", identity.PurposeLogin) != "" {
		t.Fatal("login code sent to unknown phone while signup is off")
	}
	h.sendCode("13600136000", identity.PurposeLogin)
	code, m := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": "13600136000", "code": sms.LastCode("13600136000", identity.PurposeLogin)})
	if code != 200 || m["created"] != false {
		t.Fatalf("existing user sms login: %d %v", code, m)
	}
}

func TestCodeAttemptsAndReplacement(t *testing.T) {
	sms := identity.NewMockSMS()
	h := newHarness(t, smsConfig(sms))
	const phone = "13500135000"
	login := func(otp string) int {
		code, _ := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": phone, "code": otp})
		return code
	}
	wrong := func(otp string) string {
		if otp == "000000" {
			return "111111"
		}
		return "000000"
	}

	// 新验证码发出后，旧的作废
	h.sendCode(phone, identity.PurposeLogin)
	first := sms.LastCode(phone, identity.PurposeLogin)
	h.sendCode(phone, identity.PurposeLogin)
	second := sms.LastCode(phone, identity.PurposeLogin)
	if first != second && login(first) != 400 {
		t.Fatal("old code still valid")
	}

	// 试错 5 次后，正确的验证码也失效
	for i := 0; i < 5; i++ {
		if code := login(wrong(second)); code != 400 {
			t.Fatalf("wrong code #%d = %d", i, code)
		}
	}
	if code := login(second); code != 400 {
		t.Fatalf("code after 5 failures = %d", code)
	}

	// 不同用途的验证码不通用
	h.sendCode(phone, identity.PurposeSignup)
	if code := login(sms.LastCode(phone, identity.PurposeSignup)); code != 400 {
		t.Fatalf("signup code used for login = %d", code)
	}
}

func TestCodeExpiry(t *testing.T) {
	sms := identity.NewMockSMS()
	cfg := smsConfig(sms)
	cfg.SMSCodeTTL = 50 * time.Millisecond
	h := newHarness(t, cfg)
	const phone = "13400134000"
	h.sendCode(phone, identity.PurposeLogin)
	time.Sleep(100 * time.Millisecond)
	if code, _ := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": phone, "code": sms.LastCode(phone, identity.PurposeLogin)}); code != 400 {
		t.Fatalf("expired code = %d", code)
	}
}

func TestResetPasswordMultiTenant(t *testing.T) {
	sms := identity.NewMockSMS()
	cfg := multi
	cfg.GlobalLogin = true
	cfg.SMS = sms
	h := newHarness(t, cfg)
	svc := h.mod.Service()
	ctx := context.Background()
	a := must(t)(svc.CreateTenant(ctx, "a", "甲校"))
	must(t)(svc.CreateUser(ctx, identity.NewUser{TenantID: a, Role: "teacher", Username: "li", Password: "oldpass12", Phone: "13300133000"}))
	_, _, refresh := h.login("a", "li", "oldpass12")

	// 多租户模式没有注册接口，但验证码登录和找回密码可用
	if code, _ := h.call("", "POST", "/auth/register", map[string]string{}); code != 404 {
		t.Fatalf("register route in multi-tenant = %d", code)
	}
	h.sendCode("13300133000", identity.PurposeResetPassword)
	otp := sms.LastCode("13300133000", identity.PurposeResetPassword)
	if code, _ := h.call("", "POST", "/auth/password/reset", map[string]string{"phone": "13300133000", "code": otp, "new_password": "newpass12"}); code != 204 {
		t.Fatalf("reset = %d", code)
	}
	if code, _ := h.call("", "POST", "/auth/refresh", map[string]string{"refresh_token": refresh}); code != 401 {
		t.Fatalf("old session after reset = %d", code)
	}
	if code, _, _ := h.login("a", "li", "newpass12"); code != 200 {
		t.Fatalf("login with new password = %d", code)
	}
	// 未注册号码：返回 204，但不发短信
	if code := h.sendCode("13300133999", identity.PurposeResetPassword); code != 204 || sms.LastCode("13300133999", identity.PurposeResetPassword) != "" {
		t.Fatalf("reset for unknown phone = %d", code)
	}
	// 验证码登录（已有账号）
	h.sendCode("13300133000", identity.PurposeLogin)
	code, m := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": "13300133000", "code": sms.LastCode("13300133000", identity.PurposeLogin)})
	if code != 200 || m["user"].(map[string]any)["username"] != "li" {
		t.Fatalf("sms login multi-tenant: %d %v", code, m)
	}
}

func TestSMSRateLimitsAndDailyCap(t *testing.T) {
	sms := identity.NewMockSMS()
	cfg := smsConfig(sms)
	cfg.LoginLimiter = ratelimit.New(time.Hour, 100) // 让 harness 保留限流
	cfg.SMSIPLimiter = ratelimit.New(time.Hour, 3)
	h := newHarness(t, cfg)

	// 默认按手机号每 60 秒 1 条
	if c1, c2 := h.sendCode("13200132000", identity.PurposeLogin), h.sendCode("13200132000", identity.PurposeLogin); c1 != 204 || c2 != 429 {
		t.Fatalf("phone limit: %d %d", c1, c2)
	}
	// 按 IP 每小时 3 条（上面已经用掉 2 次）
	if c1, c2 := h.sendCode("13200132001", identity.PurposeLogin), h.sendCode("13200132002", identity.PurposeLogin); c1 != 204 || c2 != 429 {
		t.Fatalf("ip limit: %d %d", c1, c2)
	}

	// 每日上限按数据库计数
	cfg = smsConfig(identity.NewMockSMS())
	cfg.SMSDailyLimit = 2
	h = newHarness(t, cfg) // 关闭了内存限流，只剩每日上限
	codes := []int{}
	for range 3 {
		codes = append(codes, h.sendCode("13200132000", identity.PurposeLogin))
	}
	if fmt.Sprint(codes) != "[204 204 429]" {
		t.Fatalf("daily cap: %v", codes)
	}
}

func TestCaptchaRequired(t *testing.T) {
	sms := identity.NewMockSMS()
	cfg := smsConfig(sms)
	cfg.CaptchaVerifier = func(_ context.Context, token, _ string) error {
		if token != "ok" {
			return errors.New("bad captcha")
		}
		return nil
	}
	h := newHarness(t, cfg)
	if code := h.sendCode("13100131000", identity.PurposeLogin); code != 400 {
		t.Fatalf("without captcha = %d", code)
	}
	code, _ := h.call("", "POST", "/auth/sms/send", map[string]string{"phone": "13100131000", "purpose": "login", "captcha_token": "ok"})
	if code != 204 || sms.LastCode("13100131000", identity.PurposeLogin) == "" {
		t.Fatalf("with captcha = %d", code)
	}
}

func TestBindPhoneByCode(t *testing.T) {
	sms := identity.NewMockSMS()
	h := newHarness(t, smsConfig(sms))
	h.sendCode("13000130000", identity.PurposeLogin)
	_, m := h.call("", "POST", "/auth/sms/login", map[string]string{"phone": "13000130000", "code": sms.LastCode("13000130000", identity.PurposeLogin)})
	tok := m["access_token"].(string)

	// 没有密码时不能解绑手机号，也不能用密码方式绑定
	if code, _ := h.call(tok, "POST", "/auth/contact", map[string]string{"kind": "phone", "value": ""}); code != 400 {
		t.Fatalf("unbind without password = %d", code)
	}
	// 用发到新手机号的验证码更换手机号
	h.sendCode("13000130001", identity.PurposeBindPhone)
	otp := sms.LastCode("13000130001", identity.PurposeBindPhone)
	if code, _ := h.call(tok, "POST", "/auth/contact", map[string]string{"kind": "phone", "value": "13000130001", "code": "000000"}); code != 400 && otp != "000000" {
		t.Fatalf("wrong bind code = %d", code)
	}
	// 已经有手机号：只凭新手机号的验证码不能换绑，还要原手机号的确认验证码
	if code, m := h.call(tok, "POST", "/auth/contact", map[string]string{"kind": "phone", "value": "13000130001", "code": otp}); code != 400 || m["error"] != "请先验证原手机号" {
		t.Fatalf("change without old phone: %d %v", code, m)
	}
	if code, _ := h.call(tok, "POST", "/auth/sms/send-verify", map[string]string{}); code != 200 {
		t.Fatalf("send verify = %d", code)
	}
	verify := sms.LastCode("13000130000", identity.PurposeVerify)
	if code, _ := h.call(tok, "POST", "/auth/contact", map[string]string{"kind": "phone", "value": "13000130001", "code": otp, "verify_code": "000000"}); code != 400 && verify != "000000" {
		t.Fatalf("wrong verify code = %d", code)
	}
	h.call(tok, "POST", "/auth/sms/send-verify", map[string]string{})
	verify = sms.LastCode("13000130000", identity.PurposeVerify)
	code, m := h.call(tok, "POST", "/auth/contact", map[string]string{"kind": "phone", "value": "13000130001", "code": otp, "verify_code": verify})
	if code != 200 || m["phone"] != "13000130001" {
		t.Fatalf("bind by code: %d %v", code, m)
	}
}

func TestSMSConfigValidation(t *testing.T) {
	db := &sql.DB{}
	sms := identity.NewMockSMS()
	bad := []identity.Config{
		{DB: db, JWTSecret: secret, Roles: []identity.Role{"user"}, AllowSignup: true, SignupRole: "user"},                              // 没有 SMS
		{DB: db, JWTSecret: secret, Roles: []identity.Role{"user"}, AllowSignup: true, SignupRole: "user", SMS: sms, MultiTenant: true}, // 多租户
		{DB: db, JWTSecret: secret, Roles: []identity.Role{"user"}, AllowSignup: true, SignupRole: "nobody", SMS: sms},                  // 角色不存在
	}
	for i, c := range bad {
		if _, err := identity.New(c); err == nil {
			t.Errorf("config %d accepted", i)
		}
	}
}
