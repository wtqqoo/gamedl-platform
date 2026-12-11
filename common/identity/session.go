package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// StartSession 替换该用户在同一端的旧会话。调用方须在持有用户行锁的事务中调用，
// 以便同时提交旧会话的失效原因和新令牌。
func (s *Service) StartSession(ctx context.Context, u User, client string) (TokenResponse, error) {
	if _, err := s.db.ExecContext(ctx, "UPDATE account_sessions SET end_reason='session_replaced' WHERE user_id=? AND client=? AND end_reason=''", u.ID, client); err != nil {
		return TokenResponse{}, err
	}
	sid := uuid.NewString()
	if _, err := s.db.ExecContext(ctx, "INSERT INTO account_sessions(id,user_id,client) VALUES(?,?,?)", sid, u.ID, client); err != nil {
		return TokenResponse{}, err
	}
	return s.RotateSession(ctx, u, client, sid)
}

// RotateSession 为指定会话签发一对令牌。刷新时，调用方须在同一事务中锁定用户并作废旧刷新令牌。
func (s *Service) RotateSession(ctx context.Context, u User, client, sid string) (TokenResponse, error) {
	p := Principal{UserID: u.ID, TenantID: u.TenantID, Role: u.Role, SessionID: sid, Client: client}
	access, err := s.m.tok.issueAccess(p)
	if err != nil {
		return TokenResponse{}, err
	}
	plain, hash, err := newRefreshToken()
	if err != nil {
		return TokenResponse{}, err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO refresh_tokens(token_hash,user_id,expires_at,session_id) VALUES(?,?,?,?)", hash, u.ID, time.Now().UTC().Add(s.m.cfg.RefreshTTL), sid)
	return TokenResponse{AccessToken: access, RefreshToken: plain, ExpiresIn: int(s.m.cfg.AccessTTL.Seconds()), User: u}, err
}

// RefreshDigest 返回数据库用于查找刷新令牌的摘要。
func RefreshDigest(token string) string { return hashRefreshToken(token) }

// MatchesPassword 校验登录密码。没有密码的账号也执行一次哈希比对，以减少耗时差异。
func (u User) MatchesPassword(password string) bool {
	return checkPasswordConstantTime(u.passwordHash, u.HasPassword, password)
}

// CreatePasswordless 创建通过验证码或企业身份登录的账号。调用方须先验证对应身份。
func (s *Service) CreatePasswordless(ctx context.Context, u NewUser) (uint64, error) {
	if err := s.m.checkRoleTenant(u.Role, u.TenantID); err != nil {
		return 0, err
	}
	phone, email, err := normalizeContact(u.Phone, u.Email)
	if err != nil {
		return 0, err
	}
	return s.insertUser(ctx, u, phone, email, sql.NullString{})
}

func authFail(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg, "code": code})
}

// UseSessionCache 在 Redis 中缓存已失效会话的原因。缓存未命中或读取失败时，鉴权仍以数据库为准。
func (m *Module) UseSessionCache(client redis.Cmdable) { m.closedSessions = client }

func (m *Module) currentSession(c *gin.Context, p Principal) bool {
	var reason string
	cacheKey := "identity:" + m.cfg.Issuer + ":closed:" + p.SessionID
	if m.closedSessions != nil {
		cached, e := m.closedSessions.Get(c.Request.Context(), cacheKey).Result()
		if e == nil && cached == "session_replaced" {
			authFail(c, 401, cached, "账号已在其他设备登录")
			return false
		}
		if e == nil && cached == "session_expired" {
			authFail(c, 401, cached, "登录已过期，请重新登录")
			return false
		}
	}
	var disabled, suspended, change bool
	err := m.cfg.DB.QueryRowContext(c.Request.Context(), `SELECT s.end_reason,u.disabled,IFNULL(t.suspended,0),u.must_change_password
 FROM account_sessions s JOIN users u ON u.id=s.user_id LEFT JOIN tenants t ON t.id=u.tenant_id
 WHERE s.id=? AND s.user_id=? AND s.client=? AND u.role=? AND u.tenant_key=?`, p.SessionID, p.UserID, p.Client, p.Role, p.TenantID).Scan(&reason, &disabled, &suspended, &change)
	if err == nil && reason != "" && m.closedSessions != nil {
		m.closedSessions.Set(c.Request.Context(), cacheKey, reason, m.cfg.AccessTTL)
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		authFail(c, 401, "session_expired", "登录已过期，请重新登录")
	case err != nil:
		internalError(c, err)
	case reason == "session_replaced":
		authFail(c, 401, reason, "账号已在其他设备登录")
	case reason != "" || disabled:
		authFail(c, 401, "session_expired", "登录已过期，请重新登录")
	case suspended:
		authFail(c, 403, "school_suspended", "学校已停用")
	case change && c.FullPath() != "/api/v1/me/password":
		authFail(c, 403, "must_change_password", "请先设置新密码")
	default:
		return true
	}
	return false
}
