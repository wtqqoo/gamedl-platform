package boost

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/market"
	"gameplatform/internal/notify"
)

// 打手邀请码：原来商家加打手要对方先注册，再在后台填手机号。现在商家把邀请码发给打手，
// 打手在 App“我的 → 加入店铺当打手”里输入，确认后就成了这家的打手（接单中，分成比例用默认值）。
//
//	每个商家一个码，后台“打手”页查看，随时可以换新码，旧码马上作废
//	码被外传时：换新码，再在打手列表里暂停或移除不认识的人
//	一个人只能有一个打手身份，已经是打手（本店或别家）不能再加入
//	加入后通知商家的店主、管理员和客服
type BoosterInvite struct {
	Code      string    `json:"code"`
	CreatedAt time.Time `json:"created_at"`
}

// InviteShop 是打手输入邀请码后看到的商家信息。
type InviteShop struct {
	TenantName string `json:"tenant_name"`
}

// 去掉容易看错的 0 O 1 I L
const inviteAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

func newInviteCode() string {
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = inviteAlphabet[int(b[i])%len(inviteAlphabet)]
	}
	return string(b)
}

// BoosterInvite 返回商家的邀请码，没有就生成一个。
func (s *Service) BoosterInvite(ctx context.Context, tenantID, userID uint64) (BoosterInvite, error) {
	var inv BoosterInvite
	err := s.db.QueryRowContext(ctx, `SELECT code, created_at FROM booster_invites WHERE tenant_id = ?`, tenantID).Scan(&inv.Code, &inv.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return s.ResetBoosterInvite(ctx, tenantID, userID)
	}
	return inv, err
}

// ResetBoosterInvite 换一个新码，旧码作废。
func (s *Service) ResetBoosterInvite(ctx context.Context, tenantID, userID uint64) (BoosterInvite, error) {
	inv := BoosterInvite{Code: newInviteCode(), CreatedAt: s.m.now()}
	_, err := s.db.ExecContext(ctx, `INSERT INTO booster_invites (tenant_id, code, created_by, created_at) VALUES (?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE code = VALUES(code), created_by = VALUES(created_by), created_at = VALUES(created_at)`,
		tenantID, inv.Code, userID, inv.CreatedAt)
	return inv, err
}

// inviteTenant 找到邀请码所属的正常营业的商家。
func (s *Service) inviteTenant(ctx context.Context, code string) (market.Tenant, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	var tid uint64
	if err := s.db.QueryRowContext(ctx, `SELECT tenant_id FROM booster_invites WHERE code = ?`, code).Scan(&tid); err != nil {
		return market.Tenant{}, mapErr(err)
	}
	t, err := s.m.cfg.Market.Service().GetTenant(ctx, tid)
	if err != nil {
		return t, mapErr(err)
	}
	if t.Status != "active" {
		return t, ErrNotFound
	}
	return t, nil
}

func (s *Service) LookupInvite(ctx context.Context, code string) (InviteShop, error) {
	t, err := s.inviteTenant(ctx, code)
	return InviteShop{TenantName: t.Name}, err
}

// AcceptInvite 用邀请码加入商家当打手。nickname 为空时用账号昵称。
func (s *Service) AcceptInvite(ctx context.Context, userID uint64, code, nickname string) (market.Booster, error) {
	t, err := s.inviteTenant(ctx, code)
	if err != nil {
		return market.Booster{}, err
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		u, err := s.m.cfg.Identity.Service().GetUser(ctx, userID)
		if err != nil {
			return market.Booster{}, err
		}
		nickname = u.DisplayName
	}
	if nickname == "" || utf8.RuneCountInString(nickname) > 20 {
		return market.Booster{}, invalid("请填写打手昵称，最多 20 个字")
	}
	ms := s.m.cfg.Market.Service()
	b, err := ms.AddBooster(ctx, t.ID, userID, nickname)
	if err != nil {
		return b, err
	}
	members, err := ms.ListMembers(ctx, t.ID)
	if err != nil {
		return b, err
	}
	ids := make([]uint64, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{UserIDs: ids, Kind: "booster.joined", Title: "新打手加入",
			Body: nickname + " 用邀请码加入了，可以在“打手”页调整分成或暂停", RefType: "booster", RefID: b.ID}, userID)
	})
	return b, err
}

func (m *Module) handleBoosterInvite(c *gin.Context) {
	inv, err := m.Service().BoosterInvite(c.Request.Context(), market.TenantFrom(c), uid(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, inv)
}

func (m *Module) handleResetBoosterInvite(c *gin.Context) {
	inv, err := m.Service().ResetBoosterInvite(c.Request.Context(), market.TenantFrom(c), uid(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, inv)
}

func (m *Module) handleLookupInvite(c *gin.Context) {
	shop, err := m.Service().LookupInvite(c.Request.Context(), c.Param("code"))
	if errors.Is(err, ErrNotFound) {
		abort(c, http.StatusNotFound, "邀请码不对，或者商家已经换了新码")
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, shop)
}

func (m *Module) handleAcceptInvite(c *gin.Context) {
	var in struct {
		Nickname string `json:"nickname"`
	}
	if !bind(c, &in) {
		return
	}
	b, err := m.Service().AcceptInvite(c.Request.Context(), uid(c), c.Param("code"), in.Nickname)
	switch {
	case errors.Is(err, ErrNotFound):
		abort(c, http.StatusNotFound, "邀请码不对，或者商家已经换了新码")
	case errors.Is(err, market.ErrDuplicate):
		abort(c, http.StatusConflict, "你已经是打手了，一个账号只能在一家店当打手")
	case err != nil:
		writeErr(c, err)
	default:
		c.JSON(http.StatusCreated, b)
	}
}
