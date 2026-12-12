package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// 两种需要手机验证码再确认一次的场景：
//
//  1. 登录第二步（Config.SecondFactor）：密码对了以后不直接发令牌，而是返回 202 和一个 10 分钟有效的
//     mfa_token，同时给本人手机发验证码；前端再用 mfa_token + 验证码换令牌。
//
//	POST /auth/login             密码正确且需要第二步 → 202 {second_factor: "sms", mfa_token, phone}
//	POST /auth/login/2fa         {mfa_token, code} → 令牌
//	POST /auth/login/2fa/resend  {mfa_token} → 204，重新发验证码
//
//  2. 已登录用户确认敏感操作（例如提现）：验证码只发到账号绑定的手机，业务接口用 VerifyOwnCode 校验。
//
//	POST /auth/sms/send-verify   （需登录）→ 200 {phone}

const mfaTTL = 10 * time.Minute

var ErrNoPhone = errors.New("请先绑定手机号")

func (m *Module) needsSecondFactor(u User) bool {
	return m.cfg.SecondFactor != nil && m.cfg.SecondFactor(u)
}

// MaskPhone 把手机号中间 4 位换成星号，例如 139****0000。
func MaskPhone(p string) string {
	if len(p) < 7 {
		return p
	}
	return p[:3] + "****" + p[len(p)-4:]
}

func (m *Module) mfaSign(userID uint64, exp int64) string {
	// 用从 JWTSecret 派生的密钥，不和登录令牌共用同一个密钥
	k := hmac.New(sha256.New, []byte(m.cfg.JWTSecret))
	k.Write([]byte("identity/mfa-token"))
	mac := hmac.New(sha256.New, k.Sum(nil))
	fmt.Fprintf(mac, "%s|%d|%d", m.cfg.Issuer, userID, exp)
	return hex.EncodeToString(mac.Sum(nil))
}

func (m *Module) mfaToken(userID uint64) string {
	exp := time.Now().Add(mfaTTL).Unix()
	return fmt.Sprintf("%d.%d.%s", userID, exp, m.mfaSign(userID, exp))
}

func (m *Module) checkMFAToken(tok string) (uint64, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return 0, false
	}
	uid, err1 := strconv.ParseUint(parts[0], 10, 64)
	exp, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || uid == 0 || time.Now().Unix() > exp {
		return 0, false
	}
	return uid, hmac.Equal([]byte(parts[2]), []byte(m.mfaSign(uid, exp)))
}

// startSecondFactor 密码已经校验通过：发验证码，返回 mfa_token。
func (m *Module) startSecondFactor(c *gin.Context, svc *Service, u User) {
	if u.Phone == "" {
		abort(c, http.StatusForbidden, "这个账号需要手机验证，但还没有绑定手机号，请联系管理员")
		return
	}
	sent := true
	if err := svc.SendCode(c.Request.Context(), u.Phone, PurposeLogin2FA, c.ClientIP()); err != nil {
		// 刚发过（60 秒内）时沿用上一条验证码；其他错误照常报
		if !errors.Is(err, ErrSMSTooOften) {
			codeError(c, err)
			return
		}
		sent = false
	}
	c.JSON(http.StatusAccepted, gin.H{"second_factor": "sms", "mfa_token": m.mfaToken(u.ID), "phone": MaskPhone(u.Phone), "sent": sent})
}

func (m *Module) mfaUser(c *gin.Context, tok string) (User, bool) {
	uid, ok := m.checkMFAToken(tok)
	if !ok {
		abort(c, http.StatusUnauthorized, "验证已过期，请重新输入密码登录")
		return User{}, false
	}
	u, err := m.Service().GetUser(c.Request.Context(), uid)
	if err != nil || u.Disabled || u.Phone == "" {
		abort(c, http.StatusUnauthorized, "验证已过期，请重新输入密码登录")
		return User{}, false
	}
	return u, true
}

func (m *Module) handleSecondFactor(c *gin.Context) {
	var req struct {
		MFAToken string `json:"mfa_token" binding:"required,max=256"`
		Code     string `json:"code" binding:"required,max=8"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请输入验证码")
		return
	}
	u, ok := m.mfaUser(c, req.MFAToken)
	if !ok {
		return
	}
	if err := m.VerifyCode(c.Request.Context(), u.Phone, PurposeLogin2FA, req.Code); err != nil {
		codeError(c, err)
		return
	}
	m.issue(c, m.Service(), u)
}

func (m *Module) handleSecondFactorResend(c *gin.Context) {
	var req struct {
		MFAToken string `json:"mfa_token" binding:"required,max=256"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "验证已过期，请重新输入密码登录")
		return
	}
	u, ok := m.mfaUser(c, req.MFAToken)
	if !ok {
		return
	}
	if err := m.Service().SendCode(c.Request.Context(), u.Phone, PurposeLogin2FA, c.ClientIP()); err != nil {
		codeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// handleSendVerify 给当前登录用户本人的手机发确认验证码。
func (m *Module) handleSendVerify(c *gin.Context) {
	u, err := m.Service().GetUser(c.Request.Context(), PrincipalFrom(c).UserID)
	if err != nil {
		internalError(c, err)
		return
	}
	if u.Phone == "" {
		abort(c, http.StatusBadRequest, ErrNoPhone.Error())
		return
	}
	if err := m.Service().SendCode(c.Request.Context(), u.Phone, PurposeVerify, c.ClientIP()); err != nil {
		codeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"phone": MaskPhone(u.Phone)})
}

// VerifyOwnCode 校验发到用户本人手机的确认验证码（POST /auth/sms/send-verify 发的），校验后作废。
// 验证码不对返回 ErrCodeInvalid，没有绑定手机返回 ErrNoPhone。
func (m *Module) VerifyOwnCode(ctx context.Context, userID uint64, code string) error {
	u, err := m.Service().GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if u.Phone == "" {
		return ErrNoPhone
	}
	return m.VerifyCode(ctx, u.Phone, PurposeVerify, strings.TrimSpace(code))
}
