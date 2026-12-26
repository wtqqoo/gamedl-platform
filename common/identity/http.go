package identity

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"common/ratelimit"
)

const principalKey = "identity.principal"

// RegisterRoutes 在 r 下挂载账号接口：
//
//	POST /auth/login     {tenant_code, username, password}
//	POST /auth/refresh   {refresh_token}
//	POST /auth/logout    {refresh_token}
//	POST /auth/password  {old_password, new_password}（需登录）
//	POST /auth/contact   {kind: phone|email, value, password}（需登录，value 为空表示解绑）
//	POST /auth/logout-all                             （需登录，所有设备退出）
//	GET  /auth/delete-account                         （需登录，能否注销：{ok, reason}）
//	POST /auth/delete-account {code | password}       （需登录，注销账号，见 delete.go）
//	GET  /me                                          （需登录）
//
// 配置了 SMS 时另外挂载（见 sms_http.go）：
//
//	POST /auth/sms/send        {phone, purpose, captcha_token}
//	POST /auth/sms/login       {phone, code}
//	POST /auth/register        {phone, code, password, display_name}（需开启 AllowSignup）
//	POST /auth/password/reset  {phone, code, new_password}
func (m *Module) RegisterRoutes(r gin.IRouter) {
	r.POST("/auth/login", m.handleLogin)
	r.POST("/auth/refresh", m.handleRefresh)
	r.POST("/auth/logout", m.handleLogout)
	r.POST("/auth/password", m.Authenticate(), m.handleChangePassword)
	r.POST("/auth/contact", m.Authenticate(), m.handleBindContact)
	r.POST("/auth/logout-all", m.Authenticate(), m.handleLogoutAll)
	r.GET("/auth/delete-account", m.Authenticate(), m.handleDeletionCheck)
	r.POST("/auth/delete-account", m.Authenticate(), m.handleDeleteAccount)
	r.GET("/me", m.Authenticate(), m.handleMe)
	if m.cfg.SMS != nil {
		m.registerSMSRoutes(r)
		r.POST("/auth/login/2fa", m.handleSecondFactor)
		r.POST("/auth/login/2fa/resend", m.handleSecondFactorResend)
		r.POST("/auth/sms/send-verify", m.Authenticate(), m.handleSendVerify)
	}
}

// Authenticate 校验 Authorization: Bearer <access_token>，通过后可用 PrincipalFrom 取当前用户。
func (m *Module) Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || token == "" {
			authFail(c, 401, "unauthorized", "未登录")
			return
		}
		p, err := m.tok.parseAccess(token)
		if err != nil {
			if errors.Is(err, ErrExpiredToken) {
				authFail(c, 401, "session_expired", "登录已过期，请重新登录")
			} else {
				authFail(c, 401, "unauthorized", "登录令牌无效")
			}
			return
		}
		if m.cfg.RequireSession && !m.currentSession(c, p) {
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// RequireRole 只允许指定角色访问，必须放在 Authenticate 之后。
func RequireRole(roles ...Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := c.Get(principalKey)
		if !ok || !slices.Contains(roles, p.(Principal).Role) {
			authFail(c, 403, "forbidden", "没有权限")
			return
		}
		c.Next()
	}
}

// OptionalPrincipal 读取当前登录身份。路由允许匿名访问时，可通过第二个返回值区分匿名请求。
func OptionalPrincipal(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(principalKey)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}

// PrincipalFrom 取当前登录身份，调用方须先通过 Authenticate 中间件。
func PrincipalFrom(c *gin.Context) Principal {
	return c.MustGet(principalKey).(Principal)
}

func abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func internalError(c *gin.Context, err error) {
	slog.Error("identity: internal error", "path", c.FullPath(), "err", err)
	abort(c, http.StatusInternalServerError, "服务器内部错误")
}

// ---------- 登录 ----------

type loginReq struct {
	TenantCode string `json:"tenant_code"`
	// Username 是登录名：账号；开启 GlobalLogin 且不填 tenant_code 时，也可以是手机号或邮箱。
	Username string `json:"username" binding:"required,max=254"`
	Password string `json:"password" binding:"required,max=128"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         User   `json:"user"`
}

func (m *Module) handleLogin(c *gin.Context) {
	if !ratelimit.Allow(m.login, c.ClientIP()) {
		abort(c, http.StatusTooManyRequests, "尝试次数过多，请稍后再试")
		return
	}
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请输入账号和密码")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if !ratelimit.Allow(m.loginAccount, req.TenantCode+"|"+strings.ToLower(req.Username)) {
		abort(c, http.StatusTooManyRequests, "这个账号尝试次数过多，请稍后再试，或用短信验证码登录")
		return
	}
	svc := m.Service()
	var u User
	var ok bool
	var err error
	// 单租户模式下账号、手机号、邮箱都全平台唯一，直接按三者查找。
	if !m.tenant || (req.TenantCode == "" && m.cfg.GlobalLogin) {
		u, ok, err = m.loginGlobal(c, svc, req)
	} else {
		u, ok, err = m.loginInTenant(c, svc, req)
	}
	if errors.Is(err, errAmbiguous) {
		msg := "这个账号在多个" + m.cfg.TenantLabel + "都存在，请改用手机号或邮箱登录"
		if !m.tenant {
			msg = "这个账号对应多个用户，请改用手机号或邮箱登录"
		}
		abort(c, http.StatusConflict, msg)
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	// 租户、账号不存在和密码错误返回同样的提示，不暴露是哪一项错了。
	if !ok || u.Disabled {
		msg := "账号或密码错误"
		if m.tenant && !(m.cfg.GlobalLogin && req.TenantCode == "") {
			msg = m.cfg.TenantLabel + "代码、账号或密码错误"
		}
		abort(c, http.StatusUnauthorized, msg)
		return
	}
	if m.needsSecondFactor(u) {
		m.startSecondFactor(c, svc, u)
		return
	}
	m.issue(c, svc, u)
}

var errAmbiguous = errors.New("identity: account matches several users")

// loginInTenant 按租户代码 + 账号登录。多租户时不带租户代码只允许平台角色。
func (m *Module) loginInTenant(c *gin.Context, svc *Service, req loginReq) (User, bool, error) {
	ctx := c.Request.Context()
	var tenantID uint64
	var err error
	if m.tenant && req.TenantCode != "" {
		var t Tenant
		if t, err = svc.GetTenantByCode(ctx, req.TenantCode); err == nil {
			tenantID = t.ID
		}
	}
	var u User
	if err == nil {
		u, err = svc.FindUser(ctx, tenantID, req.Username)
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return u, false, err
	}
	found := err == nil
	if found && m.tenant && tenantID == 0 && (m.cfg.PlatformRole == "" || u.Role != m.cfg.PlatformRole) {
		found = false
	}
	return u, checkPasswordConstantTime(u.passwordHash, found, req.Password), nil
}

// loginGlobal 不带租户代码登录：按手机号、邮箱或账号在全平台查找，再用密码确定是哪一个。
// 同名账号的密码也相同（极少见）时无法区分，返回 errAmbiguous。
func (m *Module) loginGlobal(c *gin.Context, svc *Service, req loginReq) (User, bool, error) {
	cands, err := svc.loginCandidates(c.Request.Context(), req.Username)
	if err != nil {
		return User{}, false, err
	}
	if len(cands) == 0 {
		return User{}, checkPasswordConstantTime("", false, req.Password), nil
	}
	var match []User
	for _, u := range cands {
		if checkPassword(u.passwordHash, req.Password) {
			match = append(match, u)
		}
	}
	switch len(match) {
	case 0:
		return User{}, false, nil
	case 1:
		return match[0], true, nil
	default:
		return User{}, false, errAmbiguous
	}
}

func (m *Module) issue(c *gin.Context, svc *Service, u User) {
	resp, err := m.newTokens(c.Request.Context(), svc, u)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// newTokens 为用户签发访问令牌和刷新令牌。所有登录方式最终都走这里。
func (m *Module) newTokens(ctx context.Context, svc *Service, u User) (TokenResponse, error) {
	access, err := m.tok.issueAccess(Principal{UserID: u.ID, TenantID: u.TenantID, Role: u.Role})
	if err != nil {
		return TokenResponse{}, err
	}
	plain, hash, err := newRefreshToken()
	if err != nil {
		return TokenResponse{}, err
	}
	if _, err := svc.db.ExecContext(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		hash, u.ID, time.Now().UTC().Add(m.cfg.RefreshTTL)); err != nil {
		return TokenResponse{}, err
	}
	return TokenResponse{
		AccessToken: access, RefreshToken: plain, ExpiresIn: int(m.cfg.AccessTTL.Seconds()), User: u,
	}, nil
}

// ---------- 刷新 / 退出 ----------

type refreshReq struct {
	RefreshToken string `json:"refresh_token" binding:"required,max=128"`
}

// handleRefresh 用刷新令牌换一对新令牌，旧令牌立即作废（轮换）。
// 如果已作废的令牌又被使用，说明令牌可能被盗，作废该用户的全部令牌。
func (m *Module) handleRefresh(c *gin.Context) {
	var req refreshReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "缺少刷新令牌")
		return
	}
	ctx := c.Request.Context()
	tx, err := m.cfg.DB.BeginTx(ctx, nil)
	if err != nil {
		internalError(c, err)
		return
	}
	defer tx.Rollback()
	svc := m.ServiceTx(tx)

	hash := hashRefreshToken(req.RefreshToken)
	var userID uint64
	var expires time.Time
	var revoked bool
	err = tx.QueryRowContext(ctx,
		`SELECT user_id, expires_at, revoked FROM refresh_tokens WHERE token_hash = ? FOR UPDATE`, hash).
		Scan(&userID, &expires, &revoked)
	expired := abort401(c)
	if errors.Is(err, sql.ErrNoRows) {
		expired()
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	if revoked {
		if err := svc.RevokeAllSessions(ctx, userID); err == nil {
			tx.Commit()
		}
		slog.Warn("identity: revoked refresh token reused, all sessions revoked", "user", userID)
		expired()
		return
	}
	if time.Now().After(expires) {
		expired()
		return
	}
	u, err := svc.GetUser(ctx, userID)
	if err != nil || u.Disabled {
		expired()
		return
	}
	if _, err := tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked = TRUE WHERE token_hash = ?`, hash); err != nil {
		internalError(c, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(c, err)
		return
	}
	m.issue(c, m.Service(), u)
}

func abort401(c *gin.Context) func() {
	return func() { abort(c, http.StatusUnauthorized, "登录已过期，请重新登录") }
}

func (m *Module) handleLogout(c *gin.Context) {
	var req refreshReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "缺少刷新令牌")
		return
	}
	if _, err := m.cfg.DB.ExecContext(c.Request.Context(),
		`UPDATE refresh_tokens SET revoked = TRUE WHERE token_hash = ?`, hashRefreshToken(req.RefreshToken)); err != nil {
		internalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ---------- 修改密码 / 当前用户 ----------

type changePasswordReq struct {
	// OldPassword 在账号还没有密码（验证码注册）时可以不填。
	OldPassword string `json:"old_password" binding:"max=128"`
	NewPassword string `json:"new_password" binding:"required,max=128"`
}

// handleChangePassword 修改自己的密码，成功后其他设备需要重新登录。
func (m *Module) handleChangePassword(c *gin.Context) {
	var req changePasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请输入原密码和新密码")
		return
	}
	svc := m.Service()
	u, err := svc.GetUser(c.Request.Context(), PrincipalFrom(c).UserID)
	if err != nil {
		internalError(c, err)
		return
	}
	if u.HasPassword && !m.allowPasswordTry(c, u.ID) {
		return
	}
	if u.HasPassword && !checkPassword(u.passwordHash, req.OldPassword) {
		abort(c, http.StatusBadRequest, "原密码不正确")
		return
	}
	if err := svc.SetPassword(c.Request.Context(), u.ID, req.NewPassword); err != nil {
		if errors.Is(err, ErrWeakPassword) || errors.Is(err, ErrPasswordTooLong) {
			abort(c, http.StatusBadRequest, err.Error())
			return
		}
		internalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// allowPasswordTry 限制已登录用户核对当前密码的次数（改密码、换绑），和登录共用按账号的限流，
// 免得拿到登录状态的人一直猜原密码。超了直接回 429。
func (m *Module) allowPasswordTry(c *gin.Context, userID uint64) bool {
	if ratelimit.Allow(m.loginAccount, "uid|"+strconv.FormatUint(userID, 10)) {
		return true
	}
	abort(c, http.StatusTooManyRequests, "尝试太频繁，请稍后再试")
	return false
}

type bindContactReq struct {
	Kind     string `json:"kind" binding:"required,oneof=phone email"`
	Value    string `json:"value" binding:"max=254"`
	Password string `json:"password" binding:"max=128"`
	// Code 是发到新手机号的验证码（用途 bind_phone）。绑定或更换手机号时可以用它代替密码。
	Code string `json:"code" binding:"max=8"`
	// VerifyCode 是发到原手机号的确认验证码（POST /auth/sms/send-verify）。已经绑定手机号的账号用 Code 换绑时，
	// 还要它或当前密码：只凭新手机号的验证码，登录被盗用的人就能把手机号换成自己的，再重置密码。
	VerifyCode string `json:"verify_code" binding:"max=8"`
}

// handleBindContact 绑定、更换或解绑自己的手机号/邮箱。
// 身份确认：用当前密码；或者绑定新手机号时，用发到新手机号的验证码。
func (m *Module) handleBindContact(c *gin.Context) {
	var req bindContactReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请填写完整并输入当前密码")
		return
	}
	svc := m.Service()
	ctx := c.Request.Context()
	u, err := svc.GetUser(ctx, PrincipalFrom(c).UserID)
	if err != nil {
		internalError(c, err)
		return
	}
	byCode := req.Kind == "phone" && req.Value != "" && req.Code != "" && m.cfg.SMS != nil
	switch {
	case byCode:
		phone, err := NormalizePhone(req.Value)
		if err != nil {
			abort(c, http.StatusBadRequest, err.Error())
			return
		}
		if u.Phone != "" {
			switch {
			case req.VerifyCode != "":
				if err := m.VerifyOwnCode(ctx, u.ID, req.VerifyCode); err != nil {
					codeError(c, err)
					return
				}
			case req.Password != "" && u.HasPassword:
				if !m.allowPasswordTry(c, u.ID) {
					return
				}
				if !checkPassword(u.passwordHash, req.Password) {
					abort(c, http.StatusBadRequest, "当前密码不正确")
					return
				}
			default:
				abort(c, http.StatusBadRequest, "请先验证原手机号")
				return
			}
		}
		if err := m.VerifyCode(ctx, phone, PurposeBindPhone, req.Code); err != nil {
			codeError(c, err)
			return
		}
	case !u.HasPassword:
		// 没有密码的账号只能靠手机号登录，解绑手机号会把自己锁在外面。
		abort(c, http.StatusBadRequest, "请先设置密码，或使用发到新手机号的验证码")
		return
	case !m.allowPasswordTry(c, u.ID):
		return
	case !checkPassword(u.passwordHash, req.Password):
		abort(c, http.StatusBadRequest, "当前密码不正确")
		return
	}
	if req.Kind == "phone" {
		err = svc.SetPhone(ctx, u.ID, req.Value)
	} else {
		err = svc.SetEmail(ctx, u.ID, req.Value)
	}
	switch {
	case err == nil:
	case errors.Is(err, ErrDuplicate):
		abort(c, http.StatusConflict, "已被其他账号绑定")
		return
	case errors.Is(err, ErrInvalidPhone), errors.Is(err, ErrInvalidEmail):
		abort(c, http.StatusBadRequest, err.Error())
		return
	default:
		internalError(c, err)
		return
	}
	if u, err = svc.GetUser(ctx, u.ID); err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// handleLogoutAll 让自己所有设备的登录失效（当前访问令牌到期前仍可用）。
func (m *Module) handleLogoutAll(c *gin.Context) {
	if err := m.Service().RevokeAllSessions(c.Request.Context(), PrincipalFrom(c).UserID); err != nil {
		internalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type meResp struct {
	User
	TenantName string `json:"tenant_name,omitempty"`
}

func (m *Module) handleMe(c *gin.Context) {
	u, err := m.Service().GetUser(c.Request.Context(), PrincipalFrom(c).UserID)
	if err != nil {
		abort(c, http.StatusUnauthorized, "账号不存在")
		return
	}
	resp := meResp{User: u}
	if u.TenantID != 0 {
		_ = m.cfg.DB.QueryRowContext(c.Request.Context(), `SELECT name FROM tenants WHERE id = ?`, u.TenantID).Scan(&resp.TenantName)
	}
	c.JSON(http.StatusOK, resp)
}
