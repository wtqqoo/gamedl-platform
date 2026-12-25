package boost

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/market"
)

// 平台用户管理：按手机号或昵称找人，看 Ta 是哪些商家的成员、打手，下过多少单；
// 违规的账号可以停用（马上退出所有设备、不能再登录），之后也可以恢复。
// 停用原因记在操作日志里。平台管理员账号不能在这里停用。

// AdminUser 是平台后台用户列表的一行。
type AdminUser struct {
	ID          uint64    `json:"id"`
	Phone       string    `json:"phone"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	Disabled    bool      `json:"disabled"`
	Deleted     bool      `json:"deleted"` // 用户自己注销了
	CreatedAt   time.Time `json:"created_at"`
	Orders      int       `json:"orders"`  // 作为买家下过的单（付款后的）
	Members     []string  `json:"members"` // 在哪些商家当店主、管理员或客服，例如“星耀代练工作室（店主）”
	Boosters    []string  `json:"boosters"`
}

var memberRole = map[string]string{"owner": "店主", "admin": "管理员", "staff": "客服"}

// AdminUsers 按 id 倒序列出用户。q 是 11 位以内的数字时按手机号前缀找，否则按昵称找。
func (s *Service) AdminUsers(ctx context.Context, q string, beforeID uint64, limit int) ([]AdminUser, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	where, args := `WHERE TRUE`, []any{}
	if q = strings.TrimSpace(q); q != "" {
		like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		if isDigits(q) {
			where, args = where+` AND u.phone LIKE ?`, append(args, like+"%")
		} else {
			where, args = where+` AND u.display_name LIKE ?`, append(args, "%"+like+"%")
		}
	}
	if beforeID != 0 {
		where, args = where+` AND u.id < ?`, append(args, beforeID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, IFNULL(u.phone, ''), u.display_name, u.role, u.disabled, u.deleted_at IS NOT NULL, u.created_at,
		 (SELECT COUNT(*) FROM boost_orders b WHERE b.buyer_id = u.id AND b.status NOT IN ('pending_payment', 'closed'))
		 FROM users u `+where+` ORDER BY u.id DESC LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return nil, false, err
	}
	out := []AdminUser{}
	for rows.Next() {
		var u AdminUser
		if err := rows.Scan(&u.ID, &u.Phone, &u.DisplayName, &u.Role, &u.Disabled, &u.Deleted, &u.CreatedAt, &u.Orders); err != nil {
			rows.Close()
			return nil, false, err
		}
		u.Members, u.Boosters = []string{}, []string{}
		out = append(out, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	for i := range out {
		if err := s.userRoles(ctx, &out[i]); err != nil {
			return nil, false, err
		}
	}
	return out, more, nil
}

// userRoles 填上用户在各商家的身份。
func (s *Service) userRoles(ctx context.Context, u *AdminUser) error {
	rows, err := s.db.QueryContext(ctx, `SELECT t.name, m.role FROM tenant_members m JOIN tenants t ON t.id = m.tenant_id WHERE m.user_id = ? ORDER BY m.tenant_id`, u.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name, role string
		if err := rows.Scan(&name, &role); err != nil {
			rows.Close()
			return err
		}
		u.Members = append(u.Members, name+"（"+memberRole[role]+"）")
	}
	rows.Close()
	rows, err = s.db.QueryContext(ctx, `SELECT t.name, b.nickname FROM boosters b JOIN tenants t ON t.id = b.tenant_id WHERE b.user_id = ? ORDER BY b.id`, u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, nick string
		if err := rows.Scan(&name, &nick); err != nil {
			return err
		}
		u.Boosters = append(u.Boosters, name+"（"+nick+"）")
	}
	return rows.Err()
}

func isDigits(s string) bool {
	if s == "" || len(s) > 11 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// SetUserDisabled 停用或恢复账号。停用要写原因（记在操作日志里），平台管理员和已注销的账号不能操作。
func (s *Service) SetUserDisabled(ctx context.Context, adminID, userID uint64, disabled bool, reason string) error {
	var role string
	var deleted bool
	err := s.db.QueryRowContext(ctx, `SELECT role, deleted_at IS NOT NULL FROM users WHERE id = ?`, userID).Scan(&role, &deleted)
	switch {
	case err == sql.ErrNoRows:
		return ErrNotFound
	case err != nil:
		return err
	case userID == adminID:
		return invalid("不能停用自己")
	case role == string(market.PlatformAdmin):
		return invalid("平台管理员账号不能在这里停用")
	case deleted:
		return invalid("这个账号已经注销了")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(reason)); disabled && (n < 2 || n > 200) {
		return invalid("请写明停用原因，2 到 200 个字")
	}
	if err := s.m.cfg.Identity.Service().SetDisabled(ctx, userID, disabled); err != nil {
		return err
	}
	s.m.disabled.reset()
	return nil
}

// ---------- 停用马上生效 ----------

// 登录令牌要 15 分钟才过期，停用时虽然吊销了刷新令牌，手上的访问令牌还能用一阵。
// BlockDisabled 中间件让停用马上生效：被停用的用户带令牌访问任何接口都返回 401。
// 被停用的人很少，整张名单缓存在内存里，最多 disabledRefresh 刷新一次；本机停用时立刻刷新。

const disabledRefresh = 10 * time.Second

type disabledUsers struct {
	mu  sync.Mutex
	ids map[uint64]bool
	at  time.Time
}

func (d *disabledUsers) reset() {
	d.mu.Lock()
	d.at = time.Time{}
	d.mu.Unlock()
}

func (m *Module) isDisabled(ctx context.Context, userID uint64) bool {
	d := &m.disabled
	d.mu.Lock()
	defer d.mu.Unlock()
	if now := time.Now(); now.Sub(d.at) > disabledRefresh {
		rows, err := m.cfg.DB.QueryContext(ctx, `SELECT id FROM users WHERE disabled AND deleted_at IS NULL`)
		if err != nil {
			slog.Warn("boost: load disabled users", "err", err)
			return d.ids[userID] // 查不到时沿用上一次的名单
		}
		ids := map[uint64]bool{}
		for rows.Next() {
			var id uint64
			if rows.Scan(&id) == nil {
				ids[id] = true
			}
		}
		rows.Close()
		d.ids, d.at = ids, now
	}
	return d.ids[userID]
}

// BlockDisabled 挂在所有接口前面：带着被停用用户的令牌访问时返回 401。令牌无效的交给各接口自己的鉴权处理。
func (m *Module) BlockDisabled() gin.HandlerFunc {
	return func(c *gin.Context) {
		if token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok && token != "" {
			if p, err := m.cfg.Identity.ParseAccessToken(token); err == nil && m.isDisabled(c.Request.Context(), p.UserID) {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "账号已停用", "code": "account_disabled"})
				return
			}
		}
		c.Next()
	}
}
