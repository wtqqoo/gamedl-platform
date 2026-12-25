package boost

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"common/identity"
	"gameplatform/internal/market"
	"gameplatform/internal/media"
)

// 陪玩点单：打手在工作台填头像和自我介绍、公开主页后，出现在店铺页的陪玩师列表里；
// 买家下陪玩单时可以点名要 Ta。点名单只有被点的陪玩师能看到、能接，店铺也只能派给 Ta；
// 没人接的话和普通单一样，付款后 AcceptTimeout 内没接就自动全额退款，接单前买家也可以随时取消。
// 店铺可以撤下打手的主页（比如介绍不合适），打手改好后自己重新公开。

// Companion 是店铺页上展示的陪玩师。
type Companion struct {
	ID        uint64  `json:"id"`
	Nickname  string  `json:"nickname"`
	AvatarURL string  `json:"avatar_url"`
	Intro     string  `json:"intro"`
	Completed int     `json:"completed"`    // 完成的陪玩单数
	RatingAvg float64 `json:"rating_avg"`   // 陪玩单的平均星级，没有评价时为 0
	Ratings   int     `json:"rating_count"` // 评价数
	Online    bool    `json:"online"`       // 打手点了“开始接单”且还没到自动下线时间
}

// ShopCompanions 列出店铺公开了主页的在职打手，在线的在前，再按完成单数排。
func (s *Service) ShopCompanions(ctx context.Context, tenantID uint64) ([]Companion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.nickname, d.avatar_url, d.intro, IFNULL(d.online_until > ?, FALSE) AS online,
  (SELECT COUNT(*) FROM boost_orders o WHERE o.booster_id = d.id AND o.kind = 'companion' AND o.status = 'completed'),
  IFNULL((SELECT AVG(r.rating) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = d.id AND o.kind = 'companion'), 0),
  (SELECT COUNT(*) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = d.id AND o.kind = 'companion')
FROM boosters d WHERE d.tenant_id = ? AND d.status = 'active' AND d.listed
ORDER BY online DESC, 6 DESC, d.id LIMIT 50`, s.m.now(), tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Companion{}
	for rows.Next() {
		var c Companion
		if err := rows.Scan(&c.ID, &c.Nickname, &c.AvatarURL, &c.Intro, &c.Online, &c.Completed, &c.RatingAvg, &c.Ratings); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ProfileInput 是打手修改自己主页的输入。
type ProfileInput struct {
	AvatarURL string `json:"avatar_url" binding:"max=512"`
	Intro     string `json:"intro" binding:"max=2000"`
	Listed    bool   `json:"listed"`
}

// SetProfile 打手修改自己的主页。头像必须是本人上传的图片。
func (s *Service) SetProfile(ctx context.Context, userID uint64, in ProfileInput) (any, error) {
	b, err := s.m.cfg.Market.Service().BoosterOfUser(ctx, userID)
	if err != nil || b.TenantID == 0 {
		return nil, ErrNotBooster
	}
	if in.AvatarURL != "" && in.AvatarURL != b.AvatarURL {
		if err := s.m.cfg.Media.CheckImages(userID, media.PurposeShop, []string{in.AvatarURL}); err != nil {
			return nil, invalid("头像请用上传的图片")
		}
	}
	nb, err := s.m.cfg.Market.Service().SetBoosterProfile(ctx, b.ID, in.AvatarURL, in.Intro, in.Listed)
	if errors.Is(err, market.ErrInvalid) {
		msg, _ := strings.CutPrefix(err.Error(), market.ErrInvalid.Error()+": ")
		return nil, invalid(msg)
	}
	return nb, mapErr(err)
}

// OnlineHours 是“开始接单”后保持在线的时长，到点自动下线，免得忘了关还显示在线。
const OnlineHours = 8

// SetOnline 打手开始或停止接单（陪玩师在线状态）。被暂停的打手不能上线。
func (s *Service) SetOnline(ctx context.Context, userID uint64, online bool) (market.Booster, error) {
	ms := s.m.cfg.Market.Service()
	b, err := ms.BoosterOfUser(ctx, userID)
	if err != nil || b.TenantID == 0 {
		return market.Booster{}, ErrNotBooster
	}
	var until *time.Time
	if online {
		if b.Status != "active" {
			return market.Booster{}, invalid("打手身份已被店铺暂停，不能上线接单")
		}
		t := s.m.now().Add(OnlineHours * time.Hour)
		until = &t
	}
	nb, err := ms.SetBoosterOnline(ctx, b.ID, until)
	return nb, mapErr(err)
}

// PUT /booster/online {online} → 打手信息（online_until 是自动下线时间）
func (m *Module) handleSetOnline(c *gin.Context) {
	var in struct {
		Online bool `json:"online"`
	}
	if !bind(c, &in) {
		return
	}
	b, err := m.Service().SetOnline(c.Request.Context(), identity.PrincipalFrom(c).UserID, in.Online)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, b)
}

// GET /market/shops/:slug/companions → {items: [Companion]}
func (m *Module) handleShopCompanions(c *gin.Context) {
	shop, err := m.cfg.Market.Service().PublicShop(c.Request.Context(), c.Param("slug"))
	if err != nil {
		writeErr(c, mapErr(err))
		return
	}
	items, err := m.Service().ShopCompanions(c.Request.Context(), shop.TenantID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// PUT /booster/profile {avatar_url, intro, listed} → 打手信息
func (m *Module) handleSetProfile(c *gin.Context) {
	var in ProfileInput
	if !bind(c, &in) {
		return
	}
	b, err := m.Service().SetProfile(c.Request.Context(), identity.PrincipalFrom(c).UserID, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, b)
}
