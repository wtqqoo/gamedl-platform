package boost

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/contact"
	"gameplatform/internal/market"
	"gameplatform/internal/media"
	"gameplatform/internal/notify"
)

// 商家入驻：用户在 App 里填申请（店铺名、联系人、主营游戏和业务、介绍、资质图片），平台在后台审核。
// 审核通过时开通商家（租户），申请人是店主；再按申请建好第一个店铺（店铺地址用商家代码），
// 开通申请里的游戏和业务。商家之后用申请人的手机号登录商家后台上架商品。
//
//	一个人同时只能有一个待审核的申请；被拒绝后可以改了再交；已经是店主的不能再申请。

const (
	ApplyPending  = "pending"
	ApplyApproved = "approved"
	ApplyRejected = "rejected"
)

// ErrApplyPending 表示已经有一个待审核的申请。
var ErrApplyPending = errors.New("boost: application pending")

type Application struct {
	ID           uint64     `json:"id"`
	UserID       uint64     `json:"user_id"`
	Phone        string     `json:"phone,omitempty"` // 只在平台后台返回
	ShopName     string     `json:"shop_name"`
	ContactName  string     `json:"contact_name"`
	GameIDs      []uint64   `json:"game_ids"`
	Kinds        []string   `json:"kinds"`
	Intro        string     `json:"intro"`
	Images       []string   `json:"images"`
	Status       string     `json:"status"`
	RejectReason string     `json:"reject_reason"`
	TenantID     uint64     `json:"tenant_id"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

type ApplyInput struct {
	ShopName    string   `json:"shop_name"`
	ContactName string   `json:"contact_name"`
	GameIDs     []uint64 `json:"game_ids"`
	Kinds       []string `json:"kinds"`
	Intro       string   `json:"intro"`
	Images      []string `json:"images"`
}

var allKinds = []string{KindBoost, KindCompanion, KindRental, KindSale}

func (s *Service) validateApply(ctx context.Context, userID uint64, in *ApplyInput) error {
	in.ShopName, in.ContactName, in.Intro = strings.TrimSpace(in.ShopName), strings.TrimSpace(in.ContactName), strings.TrimSpace(in.Intro)
	switch {
	case in.ShopName == "" || utf8.RuneCountInString(in.ShopName) > 64:
		return invalid("店铺名称不能为空，最多 64 个字")
	case contact.Has(in.ShopName):
		return invalid("店铺名称里不能有联系方式")
	case in.ContactName == "" || utf8.RuneCountInString(in.ContactName) > 32:
		return invalid("请填联系人姓名，最多 32 个字")
	case utf8.RuneCountInString(in.Intro) > 1000:
		return invalid("介绍最多 1000 个字")
	case len(in.GameIDs) == 0 || len(in.GameIDs) > 20:
		return invalid("请选择主营的游戏")
	case len(in.Kinds) == 0:
		return invalid("请选择要做的业务")
	case len(in.Images) > 6:
		return invalid("资质图片最多 6 张")
	}
	in.GameIDs = slices.Compact(slices.Sorted(slices.Values(in.GameIDs)))
	for _, id := range in.GameIDs {
		if g, err := s.m.cfg.Market.Service().GetGame(ctx, id); err != nil || !g.Active {
			return invalid("选择的游戏不存在或已下线")
		}
	}
	in.Kinds = slices.Compact(slices.Sorted(slices.Values(in.Kinds)))
	for _, k := range in.Kinds {
		if !slices.Contains(allKinds, k) {
			return invalid("业务只能是代练、陪玩、租号、卖号")
		}
	}
	if err := s.m.cfg.Media.CheckImages(userID, media.PurposeEvidence, in.Images); err != nil {
		return invalid("图片需要通过上传接口上传")
	}
	return s.m.cfg.Market.Service().CheckBanned(ctx, "店铺名称和介绍", in.ShopName, in.Intro)
}

// Apply 提交入驻申请。
func (s *Service) Apply(ctx context.Context, userID uint64, in ApplyInput) (Application, error) {
	if err := s.validateApply(ctx, userID, &in); err != nil {
		return Application{}, err
	}
	ms, err := s.m.cfg.Market.Service().MembershipsOf(ctx, userID)
	if err != nil {
		return Application{}, err
	}
	for _, mb := range ms {
		if mb.Role == market.RoleOwner {
			return Application{}, invalid("你已经是商家店主了，请直接登录商家后台")
		}
	}
	games, _ := json.Marshal(in.GameIDs)
	kinds, _ := json.Marshal(in.Kinds)
	var images any
	if len(in.Images) > 0 {
		b, _ := json.Marshal(in.Images)
		images = string(b)
	}
	var id uint64
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		// 锁住这个人的申请，防止连点交出两份
		var pending bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM merchant_applications WHERE user_id = ? AND status = 'pending' FOR UPDATE)`, userID).
			Scan(&pending); err != nil {
			return err
		}
		if pending {
			return ErrApplyPending
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO merchant_applications (user_id, shop_name, contact_name, game_ids, kinds, intro, images, status, created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', ?)`, userID, in.ShopName, in.ContactName, string(games), string(kinds), in.Intro, images, s.m.now())
		if err != nil {
			return err
		}
		n, _ := res.LastInsertId()
		id = uint64(n)
		return nil
	})
	if err != nil {
		return Application{}, err
	}
	return s.getApplication(ctx, `WHERE a.id = ?`, false, id)
}

const applySelect = `SELECT a.id, a.user_id, IFNULL(u.phone, ''), a.shop_name, a.contact_name, a.game_ids, a.kinds, a.intro, a.images,
 a.status, a.reject_reason, IFNULL(a.tenant_id, 0), a.reviewed_at, a.created_at
 FROM merchant_applications a JOIN users u ON u.id = a.user_id `

func scanApplication(r interface{ Scan(...any) error }, withPhone bool) (Application, error) {
	var a Application
	var games, kinds, images []byte
	var reviewed sql.NullTime
	if err := r.Scan(&a.ID, &a.UserID, &a.Phone, &a.ShopName, &a.ContactName, &games, &kinds, &a.Intro, &images,
		&a.Status, &a.RejectReason, &a.TenantID, &reviewed, &a.CreatedAt); err != nil {
		return a, mapErr(err)
	}
	if !withPhone {
		a.Phone = ""
	}
	a.GameIDs, a.Kinds, a.Images = []uint64{}, []string{}, []string{}
	json.Unmarshal(games, &a.GameIDs)
	json.Unmarshal(kinds, &a.Kinds)
	if len(images) > 0 {
		json.Unmarshal(images, &a.Images)
	}
	a.ReviewedAt = timePtr(reviewed)
	a.CreatedAt = a.CreatedAt.UTC()
	return a, nil
}

func (s *Service) getApplication(ctx context.Context, where string, withPhone bool, args ...any) (Application, error) {
	return scanApplication(s.db.QueryRowContext(ctx, applySelect+where, args...), withPhone)
}

// MyApplication 返回用户最近的一份申请；没有申请时返回 ErrNotFound。
func (s *Service) MyApplication(ctx context.Context, userID uint64) (Application, error) {
	return s.getApplication(ctx, `WHERE a.user_id = ? ORDER BY a.id DESC LIMIT 1`, false, userID)
}

// Applications 平台按状态列出申请（新的在前）；status 为空列出全部。
func (s *Service) Applications(ctx context.Context, status string, beforeID uint64, limit int) ([]Application, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	where, args := `WHERE TRUE`, []any{}
	if status != "" {
		where, args = where+` AND a.status = ?`, append(args, status)
	}
	if beforeID != 0 {
		where, args = where+` AND a.id < ?`, append(args, beforeID)
	}
	rows, err := s.db.QueryContext(ctx, applySelect+where+` ORDER BY a.id DESC LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Application{}
	for rows.Next() {
		a, err := scanApplication(rows, true)
		if err != nil {
			return nil, false, err
		}
		out = append(out, a)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, rows.Err()
}

// ApproveInput：Code 是商家代码（也用作第一个店铺的地址），Name 为空时用申请的店铺名，CommissionBps 为空用平台默认抽佣。
type ApproveInput struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	CommissionBps *int   `json:"commission_bps"`
}

// ApproveApplication 审核通过：开通商家、建第一个店铺、开通申请的游戏和业务，并通知申请人。
// 建店或开通游戏失败不影响开通商家（商家可以自己在后台补），只记日志。
func (s *Service) ApproveApplication(ctx context.Context, adminID, id uint64, in ApproveInput) (Application, error) {
	a, err := s.getApplication(ctx, `WHERE a.id = ?`, true, id)
	if err != nil {
		return Application{}, err
	}
	if a.Status != ApplyPending {
		return Application{}, ErrWrongState
	}
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = a.ShopName
	}
	ms := s.m.cfg.Market.Service()
	t, err := ms.CreateTenant(ctx, market.NewTenant{Code: in.Code, Name: in.Name, OwnerUserID: a.UserID})
	if err != nil {
		return Application{}, err
	}
	if in.CommissionBps != nil {
		if _, err := ms.UpdateTenant(ctx, t.ID, market.TenantUpdate{CommissionBps: in.CommissionBps}); err != nil {
			slog.Error("boost: approve application: set commission", "application", id, "err", err)
		}
	}
	now := s.m.now()
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE merchant_applications SET status = 'approved', tenant_id = ?, reviewed_by = ?, reviewed_at = ?
 WHERE id = ? AND status = 'pending'`, t.ID, adminID, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrWrongState
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: []uint64{a.UserID}, Kind: "merchant.approved", Title: "商家入驻已通过",
			Body:    fmt.Sprintf("「%s」已开通，用这个手机号登录商家后台就可以上架商品", in.Name),
			RefType: "merchant_application", RefID: id,
		}, adminID)
	})
	if err != nil {
		return Application{}, err
	}
	intro := a.Intro
	if contact.Has(intro) || utf8.RuneCountInString(intro) > 1000 {
		intro = ""
	}
	if w, _ := ms.FindBanned(ctx, intro); w != "" {
		intro = "" // 申请后才加的违禁词：介绍不带过去，店主开店后再写
	}
	if shop, err := ms.CreateShop(ctx, t.ID, market.ShopInput{Slug: in.Code, Name: a.ShopName, Intro: intro}); err != nil {
		slog.Warn("boost: approve application: create shop", "application", id, "err", err)
	} else {
		sg := market.ShopGameInput{
			BoostEnabled:     slices.Contains(a.Kinds, KindBoost),
			CompanionEnabled: slices.Contains(a.Kinds, KindCompanion),
			RentalEnabled:    slices.Contains(a.Kinds, KindRental),
			SaleEnabled:      slices.Contains(a.Kinds, KindSale),
		}
		for _, g := range a.GameIDs {
			if _, err := ms.SetShopGame(ctx, t.ID, shop.ID, g, sg); err != nil {
				slog.Warn("boost: approve application: shop game", "application", id, "game", g, "err", err)
			}
		}
	}
	return s.getApplication(ctx, `WHERE a.id = ?`, true, id)
}

// RejectApplication 审核不通过，理由会告诉申请人。
func (s *Service) RejectApplication(ctx context.Context, adminID, id uint64, reason string) (Application, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 200 {
		return Application{}, invalid("请填写不通过的理由，最多 200 个字")
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var userID uint64
		var shop string
		err := tx.QueryRowContext(ctx, `SELECT user_id, shop_name FROM merchant_applications WHERE id = ? AND status = 'pending' FOR UPDATE`, id).Scan(&userID, &shop)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := s.getApplication(ctx, `WHERE a.id = ?`, false, id); err != nil {
				return err
			}
			return ErrWrongState
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE merchant_applications SET status = 'rejected', reject_reason = ?, reviewed_by = ?, reviewed_at = ? WHERE id = ?`,
			reason, adminID, s.m.now(), id); err != nil {
			return err
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: []uint64{userID}, Kind: "merchant.rejected", Title: "商家入驻没有通过",
			Body:    fmt.Sprintf("「%s」：%s。可以修改后重新申请", shop, reason),
			RefType: "merchant_application", RefID: id,
		}, adminID)
	})
	if err != nil {
		return Application{}, err
	}
	return s.getApplication(ctx, `WHERE a.id = ?`, true, id)
}
