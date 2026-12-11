package identity

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrNotFound       = errors.New("identity: not found")
	ErrDuplicate      = errors.New("identity: already exists")
	ErrInvalidRole    = errors.New("identity: invalid role")
	ErrTenantNotFound = errors.New("identity: tenant not found")
	ErrInvalidPhone   = errors.New("手机号格式不正确")
	ErrInvalidEmail   = errors.New("邮箱格式不正确")
)

// DBTX 是 *sql.DB 和 *sql.Tx 的公共方法，让服务可以在业务事务里使用。
type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type Tenant struct {
	ID        uint64    `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type User struct {
	ID           uint64    `json:"id"`
	TenantID     uint64    `json:"tenant_id"` // 0 表示不属于任何租户
	Role         Role      `json:"role"`
	Username     string    `json:"username"`
	Phone        string    `json:"phone"` // 空表示未设置
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	Disabled     bool      `json:"disabled"`
	HasPassword  bool      `json:"has_password"` // 验证码注册的账号在设置密码前为 false
	CreatedAt    time.Time `json:"created_at"`
	passwordHash string
}

type NewUser struct {
	TenantID    uint64 // 0 表示平台级账号
	Role        Role
	Username    string
	Password    string
	DisplayName string
	Phone       string // 可选，全平台唯一，可用于登录
	Email       string // 可选，全平台唯一，可用于登录
}

// Service 是租户和用户的管理接口。用 Module.Service() 或 Module.ServiceTx(tx) 获取。
type Service struct {
	db DBTX
	m  *Module
}

// ---------- 租户 ----------

func (s *Service) CreateTenant(ctx context.Context, code, name string) (uint64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO tenants (code, name) VALUES (?, ?)`, code, name)
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return uint64(id), err
}

func (s *Service) ListTenants(ctx context.Context) ([]Tenant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, code, name, created_at FROM tenants ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tenant{}
	for rows.Next() {
		var t Tenant
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) GetTenantByCode(ctx context.Context, code string) (Tenant, error) {
	var t Tenant
	err := s.db.QueryRowContext(ctx, `SELECT id, code, name, created_at FROM tenants WHERE code = ?`, code).
		Scan(&t.ID, &t.Code, &t.Name, &t.CreatedAt)
	return t, mapErr(err)
}

// ---------- 用户 ----------

const userCols = `id, IFNULL(tenant_id, 0), role, username, IFNULL(phone, ''), IFNULL(email, ''), display_name, disabled, created_at, IFNULL(password_hash, '')`

func scanUser(r interface{ Scan(...any) error }) (User, error) {
	var u User
	err := r.Scan(&u.ID, &u.TenantID, &u.Role, &u.Username, &u.Phone, &u.Email, &u.DisplayName, &u.Disabled, &u.CreatedAt, &u.passwordHash)
	u.HasPassword = u.passwordHash != ""
	return u, mapErr(err)
}

// CreateUser 创建用户。角色必须在 Config.Roles 里；平台角色不能属于租户，其他角色在多租户模式下必须属于租户。
func (s *Service) CreateUser(ctx context.Context, nu NewUser) (uint64, error) {
	if err := s.m.checkRoleTenant(nu.Role, nu.TenantID); err != nil {
		return 0, err
	}
	phone, email, err := normalizeContact(nu.Phone, nu.Email)
	if err != nil {
		return 0, err
	}
	hash, err := s.hashPassword(nu.Password)
	if err != nil {
		return 0, err
	}
	return s.insertUser(ctx, nu, phone, email, nullStr(hash))
}

// insertUser 写入用户；hash 无效（NULL）表示没有密码，只供验证码注册使用。
func (s *Service) insertUser(ctx context.Context, nu NewUser, phone, email string, hash sql.NullString) (uint64, error) {
	if nu.DisplayName == "" {
		nu.DisplayName = nu.Username
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (tenant_id, role, username, phone, email, password_hash, display_name) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		nullID(nu.TenantID), string(nu.Role), nu.Username, nullStr(phone), nullStr(email), hash, nu.DisplayName)
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return uint64(id), err
}

func (s *Service) GetUser(ctx context.Context, id uint64) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

// FindUserByPhone 按手机号查找用户（手机号全平台唯一）。phone 会先规范化。
func (s *Service) FindUserByPhone(ctx context.Context, phone string) (User, error) {
	phone, err := NormalizePhone(phone)
	if err != nil {
		return User{}, ErrNotFound
	}
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE phone = ?`, phone))
}

// GetTenantUser 只返回属于该租户的用户，用于业务里的租户隔离。
func (s *Service) GetTenantUser(ctx context.Context, tenantID, id uint64) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE id = ? AND tenant_key = ?`, id, tenantID))
}

// FindUser 按租户和账号查找用户。tenantID 为 0 查平台级（或单租户模式下的）账号。
func (s *Service) FindUser(ctx context.Context, tenantID uint64, username string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE tenant_key = ? AND username = ?`, tenantID, username))
}

// ListUsers 列出租户内的用户；role 为空表示所有角色。
func (s *Service) ListUsers(ctx context.Context, tenantID uint64, role Role) ([]User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userCols+` FROM users WHERE tenant_key = ? AND (? = '' OR role = ?) ORDER BY id`,
		tenantID, string(role), string(role))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SetContact 设置手机号和邮箱，空字符串表示清除。已被其他账号使用时返回 ErrDuplicate。
func (s *Service) SetContact(ctx context.Context, userID uint64, phone, email string) error {
	phone, email, err := normalizeContact(phone, email)
	if err != nil {
		return err
	}
	return s.execOne(ctx, `UPDATE users SET phone = ?, email = ? WHERE id = ?`, nullStr(phone), nullStr(email), userID)
}

// SetPhone / SetEmail 单独修改一项联系方式，空字符串表示解绑。已被其他账号使用时返回 ErrDuplicate。
func (s *Service) SetPhone(ctx context.Context, userID uint64, phone string) error {
	phone, _, err := normalizeContact(phone, "")
	if err != nil {
		return err
	}
	return s.execOne(ctx, `UPDATE users SET phone = ? WHERE id = ?`, nullStr(phone), userID)
}

func (s *Service) SetEmail(ctx context.Context, userID uint64, email string) error {
	_, email, err := normalizeContact("", email)
	if err != nil {
		return err
	}
	return s.execOne(ctx, `UPDATE users SET email = ? WHERE id = ?`, nullStr(email), userID)
}

// maxLoginCandidates 限制不带租户代码登录时最多比对多少个同名账号（每次比对都是一次 bcrypt）。
const maxLoginCandidates = 10

// loginCandidates 不带租户代码登录时，按邮箱、手机号或账号在全平台查找可能的账号。
func (s *Service) loginCandidates(ctx context.Context, account string) ([]User, error) {
	var rows *sql.Rows
	var err error
	if strings.Contains(account, "@") {
		email, _ := NormalizeEmail(account)
		rows, err = s.db.QueryContext(ctx, `SELECT `+userCols+` FROM users WHERE email = ?`, email)
	} else {
		phone, perr := NormalizePhone(account)
		if perr != nil {
			phone = "" // 不是手机号，只按账号查
		}
		rows, err = s.db.QueryContext(ctx,
			`SELECT `+userCols+` FROM users WHERE username = ? OR (? <> '' AND phone = ?) ORDER BY id LIMIT ?`,
			account, phone, phone, maxLoginCandidates)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SetPassword 由管理员重置密码；会让该用户所有刷新令牌失效。
func (s *Service) SetPassword(ctx context.Context, userID uint64, newPassword string) error {
	hash, err := s.hashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.execOne(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return err
	}
	return s.RevokeAllSessions(ctx, userID)
}

// SetDisabled 停用或启用账号；停用时让所有刷新令牌失效（访问令牌最多再有效 AccessTTL）。
func (s *Service) SetDisabled(ctx context.Context, userID uint64, disabled bool) error {
	if err := s.execOne(ctx, `UPDATE users SET disabled = ? WHERE id = ?`, disabled, userID); err != nil {
		return err
	}
	if disabled {
		return s.RevokeAllSessions(ctx, userID)
	}
	return nil
}

// RevokeAllSessions 让用户所有刷新令牌失效（所有设备需要重新登录）。
func (s *Service) RevokeAllSessions(ctx context.Context, userID uint64) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE account_sessions SET end_reason='session_expired' WHERE user_id=? AND end_reason=''`, userID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE refresh_tokens SET revoked = TRUE WHERE user_id = ? AND revoked = FALSE`, userID)
	return err
}

func (s *Service) execOne(ctx context.Context, q string, args ...any) error {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return mapErr(err)
	}
	// MySQL 默认返回“实际改变的行数”，值没变时为 0，所以再确认一下用户是否存在。
	if n, _ := res.RowsAffected(); n == 0 {
		var one int
		if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = ?`, args[len(args)-1]).Scan(&one); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

var (
	phoneRe = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// NormalizePhone 规范化中国大陆手机号：去掉空格、短横线和 +86 前缀。
func NormalizePhone(s string) (string, error) {
	s = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "+86"), "86")
	if !phoneRe.MatchString(s) {
		return "", ErrInvalidPhone
	}
	return s, nil
}

// NormalizeEmail 规范化邮箱：去空格、转小写。
func NormalizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 254 || !emailRe.MatchString(s) {
		return "", ErrInvalidEmail
	}
	return s, nil
}

func normalizeContact(phone, email string) (string, string, error) {
	var err error
	if strings.TrimSpace(phone) != "" {
		if phone, err = NormalizePhone(phone); err != nil {
			return "", "", err
		}
	} else {
		phone = ""
	}
	if strings.TrimSpace(email) != "" {
		if email, err = NormalizeEmail(email); err != nil {
			return "", "", err
		}
	} else {
		email = ""
	}
	return phone, email, nil
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func nullID(id uint64) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(id), Valid: id != 0}
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1062:
			return ErrDuplicate
		case 1452:
			return ErrTenantNotFound
		}
	}
	return err
}
