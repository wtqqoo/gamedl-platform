package market

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/contact"
)

// Booster 是打手。TenantID 为 0 表示平台公共打手（一期不开放）。
type Booster struct {
	ID           uint64 `json:"id"`
	UserID       uint64 `json:"user_id"`
	TenantID     uint64 `json:"tenant_id"`
	Nickname     string `json:"nickname"`
	Status       string `json:"status"`
	CreditScore  int    `json:"credit_score"`
	DepositCents int64  `json:"deposit_cents"`
	ShareBps     int    `json:"share_bps"` // 分成比例（万分比）：店铺到手收入里归打手的部分，接单时记到订单上
	// 陪玩师主页：Listed 时出现在店铺页的陪玩师列表里，买家下陪玩单可以点名要 Ta
	AvatarURL string    `json:"avatar_url"`
	Intro     string    `json:"intro"`
	Listed    bool      `json:"listed"`
	// OnlineUntil 之前算在线（打手点了“开始接单”），空或已过表示不在线
	OnlineUntil *time.Time `json:"online_until"`
	CreatedAt   time.Time  `json:"created_at"`
}

const boosterCols = `id, user_id, IFNULL(tenant_id, 0), nickname, status, credit_score, deposit_cents, share_bps, avatar_url, intro, listed, online_until, created_at`

func scanBooster(r interface{ Scan(...any) error }) (Booster, error) {
	var b Booster
	err := r.Scan(&b.ID, &b.UserID, &b.TenantID, &b.Nickname, &b.Status, &b.CreditScore, &b.DepositCents, &b.ShareBps, &b.AvatarURL, &b.Intro, &b.Listed, &b.OnlineUntil, &b.CreatedAt)
	return b, mapErr(err)
}

// AddBooster 把用户登记为租户的打手。一个用户最多一个打手身份，已经是别家打手时返回 ErrDuplicate。
func (s *Service) AddBooster(ctx context.Context, tenantID, userID uint64, nickname string) (Booster, error) {
	if tenantID == 0 {
		return Booster{}, invalid("一期只支持租户打手")
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" || utf8.RuneCountInString(nickname) > 64 {
		return Booster{}, invalid("打手昵称不能为空，最多 64 个字")
	}
	now := s.m.now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO boosters (user_id, tenant_id, nickname, status, created_at, updated_at) VALUES (?, ?, ?, 'active', ?, ?)`,
		userID, tenantID, nickname, now, now)
	if err != nil {
		return Booster{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetBooster(ctx, uint64(id))
}

func (s *Service) GetBooster(ctx context.Context, id uint64) (Booster, error) {
	return scanBooster(s.db.QueryRowContext(ctx, `SELECT `+boosterCols+` FROM boosters WHERE id = ?`, id))
}

// BoosterOfUser 返回用户的打手身份；不是打手返回 ErrNotFound。
func (s *Service) BoosterOfUser(ctx context.Context, userID uint64) (Booster, error) {
	return scanBooster(s.db.QueryRowContext(ctx, `SELECT `+boosterCols+` FROM boosters WHERE user_id = ?`, userID))
}

func (s *Service) ListBoosters(ctx context.Context, tenantID uint64) ([]Booster, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+boosterCols+` FROM boosters WHERE tenant_id = ? ORDER BY id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booster{}
	for rows.Next() {
		b, err := scanBooster(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SetBoosterStatus 暂停或恢复租户自己的打手。
func (s *Service) SetBoosterStatus(ctx context.Context, tenantID, boosterID uint64, status string) (Booster, error) {
	if status != BoosterActive && status != BoosterPaused {
		return Booster{}, invalid("状态只能是 active 或 suspended")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE boosters SET status = ?, updated_at = ? WHERE id = ? AND tenant_id = ?`,
		status, s.m.now(), boosterID, tenantID)
	if err != nil {
		return Booster{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.boosterInTenant(ctx, tenantID, boosterID); err != nil {
			return Booster{}, err
		}
	}
	return s.GetBooster(ctx, boosterID)
}

// SetBoosterShare 修改打手的分成比例（0 到 100%）。只影响以后接的单，已接的单按接单时的比例算。
func (s *Service) SetBoosterShare(ctx context.Context, tenantID, boosterID uint64, bps int) (Booster, error) {
	if bps < 0 || bps > 10000 {
		return Booster{}, invalid("分成比例要在 0 到 100% 之间")
	}
	if _, err := s.boosterInTenant(ctx, tenantID, boosterID); err != nil {
		return Booster{}, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE boosters SET share_bps = ?, updated_at = ? WHERE id = ? AND tenant_id = ?`,
		bps, s.m.now(), boosterID, tenantID); err != nil {
		return Booster{}, err
	}
	return s.GetBooster(ctx, boosterID)
}

// MaxBoosterIntro 是陪玩师自我介绍的字数上限。
const MaxBoosterIntro = 200

// SetBoosterProfile 打手修改自己的主页。头像由调用方校验是本人上传的；介绍里不能留联系方式。
func (s *Service) SetBoosterProfile(ctx context.Context, boosterID uint64, avatarURL, intro string, listed bool) (Booster, error) {
	intro = strings.TrimSpace(intro)
	switch {
	case utf8.RuneCountInString(intro) > MaxBoosterIntro:
		return Booster{}, invalid(fmt.Sprintf("自我介绍最多 %d 个字", MaxBoosterIntro))
	case contact.Has(intro):
		return Booster{}, invalid("自我介绍里不能留手机号、微信、QQ 等联系方式")
	case len(avatarURL) > 512:
		return Booster{}, invalid("头像地址太长")
	case listed && avatarURL == "":
		return Booster{}, invalid("公开主页前请先上传头像")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE boosters SET avatar_url = ?, intro = ?, listed = ?, updated_at = ? WHERE id = ?`,
		avatarURL, intro, listed, s.m.now(), boosterID); err != nil {
		return Booster{}, err
	}
	return s.GetBooster(ctx, boosterID)
}

// SetBoosterOnline 设置打手在线到什么时候；nil 表示下线。
func (s *Service) SetBoosterOnline(ctx context.Context, boosterID uint64, until *time.Time) (Booster, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE boosters SET online_until = ?, updated_at = ? WHERE id = ?`,
		until, s.m.now(), boosterID); err != nil {
		return Booster{}, err
	}
	return s.GetBooster(ctx, boosterID)
}

// HideBooster 店铺把打手的主页从店铺页撤下（不影响接单）。打手可以改好介绍后自己重新公开。
func (s *Service) HideBooster(ctx context.Context, tenantID, boosterID uint64) (Booster, error) {
	if _, err := s.boosterInTenant(ctx, tenantID, boosterID); err != nil {
		return Booster{}, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE boosters SET listed = FALSE, updated_at = ? WHERE id = ? AND tenant_id = ?`,
		s.m.now(), boosterID, tenantID); err != nil {
		return Booster{}, err
	}
	return s.GetBooster(ctx, boosterID)
}

func (s *Service) boosterInTenant(ctx context.Context, tenantID, boosterID uint64) (Booster, error) {
	return scanBooster(s.db.QueryRowContext(ctx, `SELECT `+boosterCols+` FROM boosters WHERE id = ? AND tenant_id = ?`, boosterID, tenantID))
}
