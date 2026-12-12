package identity

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"common/ratelimit"
)

func (m *Module) registerSMSRoutes(r gin.IRouter) {
	r.POST("/auth/sms/send", m.handleSendCode)
	r.POST("/auth/sms/login", m.handleSMSLogin)
	r.POST("/auth/password/reset", m.handleResetPassword)
	if m.cfg.AllowSignup {
		r.POST("/auth/register", m.handleRegister)
	}
}

// codeError 把验证码相关错误转成响应。
func codeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrCodeInvalid):
		abort(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrSMSTooOften), errors.Is(err, ErrSMSDailyCap):
		abort(c, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, ErrSMSSendFail):
		abort(c, http.StatusBadGateway, err.Error())
	default:
		internalError(c, err)
	}
}

type sendCodeReq struct {
	Phone        string  `json:"phone" binding:"required,max=32"`
	Purpose      Purpose `json:"purpose" binding:"required,oneof=login signup reset_password bind_phone delete_account"`
	CaptchaToken string  `json:"captcha_token" binding:"max=2048"`
}

// handleSendCode 发送验证码。
// 为了不暴露手机号是否注册，“该手机号不需要发”（例如给未注册的号码发找回密码验证码）
// 和真正发出时返回同样的 204，只是不发短信。
func (m *Module) handleSendCode(c *gin.Context) {
	var req sendCodeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请输入手机号")
		return
	}
	ctx := c.Request.Context()
	if m.cfg.CaptchaVerifier != nil {
		if err := m.cfg.CaptchaVerifier(ctx, req.CaptchaToken, c.ClientIP()); err != nil {
			abort(c, http.StatusBadRequest, "图形验证码不对或已过期，请重新输入")
			return
		}
	}
	if !ratelimit.Allow(m.smsIP, c.ClientIP()) {
		abort(c, http.StatusTooManyRequests, ErrSMSTooOften.Error())
		return
	}
	phone, err := NormalizePhone(req.Phone)
	if err != nil {
		abort(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.Purpose == PurposeSignup && !m.cfg.AllowSignup {
		abort(c, http.StatusBadRequest, "暂不开放注册")
		return
	}
	svc := m.Service()
	_, err = svc.FindUserByPhone(ctx, phone)
	if err != nil && !errors.Is(err, ErrNotFound) {
		internalError(c, err)
		return
	}
	registered := err == nil
	needed := true
	switch req.Purpose {
	case PurposeLogin:
		needed = registered || m.cfg.AllowSignup
	case PurposeResetPassword, PurposeDeleteAccount:
		needed = registered
	case PurposeSignup, PurposeBindPhone:
		// 已注册的号码不能再注册或被绑定，但同样不提示，交给下一步的接口报错。
		needed = !registered
	}
	if needed {
		if err := svc.SendCode(ctx, phone, req.Purpose, c.ClientIP()); err != nil {
			codeError(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

type smsLoginReq struct {
	Phone string `json:"phone" binding:"required,max=32"`
	Code  string `json:"code" binding:"required,max=8"`
}

type smsLoginResp struct {
	TokenResponse
	Created bool `json:"created"` // true 表示这次自动注册了新账号
}

// handleSMSLogin 验证码登录。开启 AllowSignup 时，新手机号自动注册（没有密码，之后可以设置）。
func (m *Module) handleSMSLogin(c *gin.Context) {
	var req smsLoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请输入手机号和验证码")
		return
	}
	ctx := c.Request.Context()
	phone, err := NormalizePhone(req.Phone)
	if err != nil {
		abort(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.VerifyCode(ctx, phone, PurposeLogin, req.Code); err != nil {
		codeError(c, err)
		return
	}
	svc := m.Service()
	u, err := svc.FindUserByPhone(ctx, phone)
	created := false
	if errors.Is(err, ErrNotFound) && m.cfg.AllowSignup {
		u, err = m.signupUser(c, svc, phone, "", "")
		created = err == nil
	}
	switch {
	case errors.Is(err, ErrNotFound):
		abort(c, http.StatusBadRequest, ErrCodeInvalid.Error())
		return
	case err != nil:
		internalError(c, err)
		return
	case u.Disabled:
		abort(c, http.StatusForbidden, "账号已停用")
		return
	case m.needsSecondFactor(u):
		// 只凭手机验证码只有一重验证，这类账号必须用密码加验证码登录
		abort(c, http.StatusForbidden, "这个账号请用密码登录")
		return
	}
	resp, err := m.newTokens(ctx, svc, u)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, smsLoginResp{TokenResponse: resp, Created: created})
}

type registerReq struct {
	Phone       string `json:"phone" binding:"required,max=32"`
	Code        string `json:"code" binding:"required,max=8"`
	Password    string `json:"password" binding:"required,max=128"`
	DisplayName string `json:"display_name" binding:"max=64"`
}

// handleRegister 手机号 + 验证码 + 密码注册，成功后直接登录。
func (m *Module) handleRegister(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请填写手机号、验证码和密码")
		return
	}
	ctx := c.Request.Context()
	phone, err := NormalizePhone(req.Phone)
	if err != nil {
		abort(c, http.StatusBadRequest, err.Error())
		return
	}
	// 先检查密码强度，免得验证码被消耗后才提示密码不合格。
	if err := CheckPasswordStrength(req.Password); err != nil {
		abort(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.VerifyCode(ctx, phone, PurposeSignup, req.Code); err != nil {
		codeError(c, err)
		return
	}
	svc := m.Service()
	u, err := m.signupUser(c, svc, phone, req.Password, strings.TrimSpace(req.DisplayName))
	switch {
	case errors.Is(err, ErrDuplicate):
		abort(c, http.StatusConflict, "该手机号已注册，请直接登录")
		return
	case err != nil:
		internalError(c, err)
		return
	}
	m.issue(c, svc, u)
}

// signupUser 自助注册一个账号。password 为空表示暂不设密码。
// 账号名随机生成（用户用手机号登录），显示名默认“用户”+手机号后 4 位。
func (m *Module) signupUser(c *gin.Context, svc *Service, phone, password, displayName string) (User, error) {
	ctx := c.Request.Context()
	if displayName == "" {
		displayName = "用户" + phone[len(phone)-4:]
	}
	var hash string
	if password != "" {
		var err error
		if hash, err = HashPassword(password); err != nil {
			return User{}, err
		}
	}
	nu := NewUser{Role: m.cfg.SignupRole, Phone: phone, DisplayName: displayName}
	for range 3 { // 随机账号名撞车时重试
		nu.Username = "u" + randomName(12)
		id, err := svc.insertUser(ctx, nu, phone, "", nullStr(hash))
		if errors.Is(err, ErrDuplicate) {
			// 手机号被占用（并发注册）就不再重试；否则是账号名撞车，换一个。
			if _, ferr := svc.FindUserByPhone(ctx, phone); ferr == nil {
				return User{}, ErrDuplicate
			}
			continue
		}
		if err != nil {
			return User{}, err
		}
		return svc.GetUser(ctx, id)
	}
	return User{}, errors.New("identity: could not allocate username")
}

const nameAlphabet = "abcdefghijkmnpqrstuvwxyz23456789"

func randomName(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	for i := range b {
		b[i] = nameAlphabet[int(b[i])%len(nameAlphabet)]
	}
	return string(b)
}

type resetPasswordReq struct {
	Phone       string `json:"phone" binding:"required,max=32"`
	Code        string `json:"code" binding:"required,max=8"`
	NewPassword string `json:"new_password" binding:"required,max=128"`
}

// handleResetPassword 忘记密码：用手机验证码设置新密码，成功后所有设备需要重新登录。
func (m *Module) handleResetPassword(c *gin.Context) {
	var req resetPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请填写手机号、验证码和新密码")
		return
	}
	ctx := c.Request.Context()
	phone, err := NormalizePhone(req.Phone)
	if err != nil {
		abort(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := CheckPasswordStrength(req.NewPassword); err != nil {
		abort(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.VerifyCode(ctx, phone, PurposeResetPassword, req.Code); err != nil {
		codeError(c, err)
		return
	}
	svc := m.Service()
	u, err := svc.FindUserByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		abort(c, http.StatusBadRequest, ErrCodeInvalid.Error())
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	if err := svc.SetPassword(ctx, u.ID, req.NewPassword); err != nil {
		internalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
