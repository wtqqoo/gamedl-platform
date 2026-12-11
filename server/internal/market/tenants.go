package market

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"common/identity"
)

// codeRe 是租户代码和店铺 slug 的格式：小写字母、数字和短横线，3 到 32 位。
var codeRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,31}$`)

type Tenant struct {
	ID            uint64    `json:"id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Status        string    `json:"status"`
	CommissionBps *int      `json:"commission_bps"` // nil 表示用平台默认
	CreatedAt     time.Time `json:"created_at"`
}

type NewTenant struct {
	Code        string
	Name        string
	OwnerUserID uint64 // 店主，必须是已注册用户
}

// CreateTenant 开通一个租户（商家）：建 identity 的 tenants 行、租户资料，并把店主加为 owner。
func (s *Service) CreateTenant(ctx context.Context, in NewTenant) (Tenant, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if !codeRe.MatchString(in.Code) {
		return Tenant{}, invalid("租户代码只能用小写字母、数字和短横线，3 到 32 位")
	}
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 128 {
		return Tenant{}, invalid("租户名称不能为空，最多 128 个字")
	}
	if in.OwnerUserID == 0 {
		return Tenant{}, invalid("请指定店主")
	}
	var id uint64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = s.m.cfg.Identity.ServiceTx(tx).CreateTenant(ctx, in.Code, in.Name); err != nil {
			return mapErr(err)
		}
		now := s.m.now()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO tenant_profiles (tenant_id, status, created_at, updated_at) VALUES (?, 'active', ?, ?)`, id, now, now); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO tenant_members (tenant_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, id, in.OwnerUserID, now)
		return mapErr(err)
	})
	if err != nil {
		return Tenant{}, err
	}
	return s.GetTenant(ctx, id)
}

const tenantSelect = `SELECT t.id, t.code, t.name, p.status, p.commission_bps, t.created_at
FROM tenants t JOIN tenant_profiles p ON p.tenant_id = t.id `

func scanTenant(r interface{ Scan(...any) error }) (Tenant, error) {
	var t Tenant
	var bps sql.NullInt64
	err := r.Scan(&t.ID, &t.Code, &t.Name, &t.Status, &bps, &t.CreatedAt)
	if bps.Valid {
		v := int(bps.Int64)
		t.CommissionBps = &v
	}
	return t, mapErr(err)
}

func (s *Service) GetTenant(ctx context.Context, id uint64) (Tenant, error) {
	return scanTenant(s.db.QueryRowContext(ctx, tenantSelect+`WHERE t.id = ?`, id))
}

func (s *Service) ListTenants(ctx context.Context) ([]Tenant, error) {
	rows, err := s.db.QueryContext(ctx, tenantSelect+`ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tenant{}
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TenantUpdate 是平台对租户的管理操作；nil 字段不修改。
type TenantUpdate struct {
	Status *string
	// CommissionBps 设为 -1 表示恢复平台默认。
	CommissionBps *int
}

func (s *Service) UpdateTenant(ctx context.Context, id uint64, u TenantUpdate) (Tenant, error) {
	if u.Status != nil && *u.Status != TenantActive && *u.Status != TenantSuspended {
		return Tenant{}, invalid("状态只能是 active 或 suspended")
	}
	if u.CommissionBps != nil && (*u.CommissionBps < -1 || *u.CommissionBps > 10000) {
		return Tenant{}, invalid("抽佣比例必须在 0 到 10000（万分之一）之间")
	}
	if _, err := s.GetTenant(ctx, id); err != nil {
		return Tenant{}, err
	}
	now := s.m.now()
	if u.Status != nil {
		if _, err := s.db.ExecContext(ctx, `UPDATE tenant_profiles SET status = ?, updated_at = ? WHERE tenant_id = ?`, *u.Status, now, id); err != nil {
			return Tenant{}, err
		}
	}
	if u.CommissionBps != nil {
		var v sql.NullInt64
		if *u.CommissionBps >= 0 {
			v = sql.NullInt64{Int64: int64(*u.CommissionBps), Valid: true}
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE tenant_profiles SET commission_bps = ?, updated_at = ? WHERE tenant_id = ?`, v, now, id); err != nil {
			return Tenant{}, err
		}
	}
	return s.GetTenant(ctx, id)
}

// CommissionBps 返回租户实际生效的抽佣比例。
func (s *Service) CommissionBps(ctx context.Context, tenantID uint64) (int, error) {
	t, err := s.GetTenant(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	if t.CommissionBps != nil {
		return *t.CommissionBps, nil
	}
	return s.m.cfg.DefaultCommissionBps, nil
}

// ---------- 成员 ----------

type Member struct {
	UserID      uint64     `json:"user_id"`
	Role        MemberRole `json:"role"`
	DisplayName string     `json:"display_name"`
	Phone       string     `json:"phone"`
	CreatedAt   time.Time  `json:"created_at"`
}

// RoleIn 返回用户在租户里的角色；不是成员返回 ErrNotFound。
func (s *Service) RoleIn(ctx context.Context, tenantID, userID uint64) (MemberRole, error) {
	var r MemberRole
	err := s.db.QueryRowContext(ctx, `SELECT role FROM tenant_members WHERE tenant_id = ? AND user_id = ?`, tenantID, userID).Scan(&r)
	return r, mapErr(err)
}

func (s *Service) ListMembers(ctx context.Context, tenantID uint64) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.user_id, m.role, u.display_name, IFNULL(u.phone, ''), m.created_at
		 FROM tenant_members m JOIN users u ON u.id = m.user_id WHERE m.tenant_id = ? ORDER BY m.created_at, m.user_id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var mb Member
		if err := rows.Scan(&mb.UserID, &mb.Role, &mb.DisplayName, &mb.Phone, &mb.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, mb)
	}
	return out, rows.Err()
}

// SetMember 添加成员或修改成员角色。店主（owner）只在开通租户时指定，这里不能设。
func (s *Service) SetMember(ctx context.Context, tenantID, userID uint64, role MemberRole) error {
	if role != RoleAdmin && role != RoleStaff {
		return invalid("成员角色只能是 admin 或 staff")
	}
	cur, err := s.RoleIn(ctx, tenantID, userID)
	if err == nil && cur == RoleOwner {
		return invalid("不能修改店主的角色")
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO tenant_members (tenant_id, user_id, role, created_at) VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE role = VALUES(role)`, tenantID, userID, string(role), s.m.now())
	return mapErr(err)
}

func (s *Service) RemoveMember(ctx context.Context, tenantID, userID uint64) error {
	cur, err := s.RoleIn(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if cur == RoleOwner {
		return invalid("不能移除店主")
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM tenant_members WHERE tenant_id = ? AND user_id = ?`, tenantID, userID)
	return err
}

// Membership 是用户在某个租户里的身份。
type Membership struct {
	Tenant Tenant     `json:"tenant"`
	Role   MemberRole `json:"role"`
}

// MembershipsOf 列出用户所在的全部租户。
func (s *Service) MembershipsOf(ctx context.Context, userID uint64) ([]Membership, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.code, t.name, p.status, p.commission_bps, t.created_at, m.role
		 FROM tenant_members m JOIN tenants t ON t.id = m.tenant_id JOIN tenant_profiles p ON p.tenant_id = t.id
		 WHERE m.user_id = ? ORDER BY t.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Membership{}
	for rows.Next() {
		var ms Membership
		var bps sql.NullInt64
		if err := rows.Scan(&ms.Tenant.ID, &ms.Tenant.Code, &ms.Tenant.Name, &ms.Tenant.Status, &bps, &ms.Tenant.CreatedAt, &ms.Role); err != nil {
			return nil, err
		}
		if bps.Valid {
			v := int(bps.Int64)
			ms.Tenant.CommissionBps = &v
		}
		out = append(out, ms)
	}
	return out, rows.Err()
}

// findUserByPhone 用于“按手机号添加成员 / 打手 / 店主”。
func (s *Service) findUserByPhone(ctx context.Context, phone string) (identity.User, error) {
	u, err := s.m.cfg.Identity.Service().FindUserByPhone(ctx, phone)
	if errors.Is(err, identity.ErrNotFound) {
		return u, invalid("该手机号还没有注册")
	}
	return u, err
}
