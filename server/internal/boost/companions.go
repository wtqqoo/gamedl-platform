package boost

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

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
}

// ShopCompanions 列出店铺公开了主页的在职打手，按完成单数排。
func (s *Service) ShopCompanions(ctx context.Context, tenantID uint64) ([]Companion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.nickname, d.avatar_url, d.intro,
  (SELECT COUNT(*) FROM boost_orders o WHERE o.booster_id = d.id AND o.kind = 'companion' AND o.status = 'completed'),
  IFNULL((SELECT AVG(r.rating) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = d.id AND o.kind = 'companion'), 0),
  (SELECT COUNT(*) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = d.id AND o.kind = 'companion')
FROM boosters d WHERE d.tenant_id = ? AND d.status = 'active' AND d.listed
ORDER BY 5 DESC, d.id LIMIT 50`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Companion{}
	for rows.Next() {
		var c Companion
		if err := rows.Scan(&c.ID, &c.Nickname, &c.AvatarURL, &c.Intro, &c.Completed, &c.RatingAvg, &c.Ratings); err != nil {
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

// ---------- 跨店铺找陪玩师 ----------

// CompanionListing 是首页陪玩分栏里的一位陪玩师：带上 Ta 所在店铺里这个游戏最便宜的陪玩商品，点了直接用它下单。
type CompanionListing struct {
	Companion
	Item MarketItem `json:"item"`
}

type CompanionPage struct {
	Items   []CompanionListing `json:"items"`
	HasMore bool               `json:"has_more"`
}

// GameCompanions 列出某个游戏所有可下陪玩单的店铺里公开了主页的陪玩师。
// 一个商家有多个店铺或多个陪玩商品时，用这个游戏最便宜的那个（同价取先发布的）。
// sort 为空时完成单多的在前；rating 按评分（没评价的排后面）；price_asc 按每小时价格从低到高。
func (s *Service) GameCompanions(ctx context.Context, gameID uint64, sort string, offset, limit int) (CompanionPage, error) {
	order := `t.completed DESC, t.id`
	switch sort {
	case "":
	case "rating":
		order = `t.rating_count > 0 DESC, t.rating_avg DESC, t.completed DESC, t.id`
	case "price_asc":
		order = `i.hour_price_cents, t.completed DESC, t.id`
	default:
		return CompanionPage{}, invalid("排序方式不正确")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	offset = max(offset, 0)
	rows, err := s.db.QueryContext(ctx, `SELECT t.id, t.nickname, t.avatar_url, t.intro, t.completed, t.rating_avg, t.rating_count, t.item_id
FROM (SELECT d.id, d.nickname, d.avatar_url, d.intro,
  (SELECT COUNT(*) FROM boost_orders o WHERE o.booster_id = d.id AND o.kind = 'companion' AND o.status = 'completed') AS completed,
  IFNULL((SELECT AVG(r.rating) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = d.id AND o.kind = 'companion'), 0) AS rating_avg,
  (SELECT COUNT(*) FROM boost_reviews r JOIN boost_orders o ON o.id = r.order_id WHERE o.booster_id = d.id AND o.kind = 'companion') AS rating_count,
  (SELECT i.id FROM boost_items i
     JOIN shops s ON s.id = i.shop_id
     JOIN shop_games sg ON sg.shop_id = i.shop_id AND sg.game_id = i.game_id
    WHERE i.tenant_id = d.tenant_id AND i.game_id = ? AND i.kind = 'companion' AND i.active AND sg.companion_enabled AND `+market.VisibleShopSQL+`
    ORDER BY i.hour_price_cents, i.id LIMIT 1) AS item_id
FROM boosters d WHERE d.status = 'active' AND d.listed) t
JOIN boost_items i ON i.id = t.item_id
ORDER BY `+order+` LIMIT ? OFFSET ?`, gameID, limit+1, offset)
	if err != nil {
		return CompanionPage{}, err
	}
	defer rows.Close()
	page := CompanionPage{Items: []CompanionListing{}}
	itemIDs := []uint64{}
	for rows.Next() {
		var l CompanionListing
		var itemID uint64
		if err := rows.Scan(&l.ID, &l.Nickname, &l.AvatarURL, &l.Intro, &l.Completed, &l.RatingAvg, &l.Ratings, &itemID); err != nil {
			return CompanionPage{}, err
		}
		page.Items = append(page.Items, l)
		itemIDs = append(itemIDs, itemID)
	}
	if err := rows.Err(); err != nil {
		return CompanionPage{}, err
	}
	rows.Close()
	if len(page.Items) > limit {
		page.Items, itemIDs, page.HasMore = page.Items[:limit], itemIDs[:limit], true
	}
	items := make([]MarketItem, len(itemIDs))
	for i, id := range itemIDs {
		it, err := s.GetItem(ctx, id)
		if err != nil {
			return CompanionPage{}, err
		}
		items[i] = MarketItem{Item: it}
	}
	if err := s.attachShops(ctx, items); err != nil {
		return CompanionPage{}, err
	}
	for i := range page.Items {
		page.Items[i].Item = items[i]
	}
	return page, nil
}

// GET /market/games/:code/companions?sort=&offset=&limit= → CompanionPage
func (m *Module) handleGameCompanions(c *gin.Context) {
	ctx := c.Request.Context()
	g, err := m.cfg.Market.Service().GetGameByCode(ctx, c.Param("code"))
	if err == nil && !g.Active {
		err = ErrNotFound
	}
	if err != nil {
		writeErr(c, mapErr(err))
		return
	}
	offset, _ := strconv.Atoi(c.Query("offset"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	page, err := m.Service().GameCompanions(ctx, g.ID, c.Query("sort"), offset, limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}
