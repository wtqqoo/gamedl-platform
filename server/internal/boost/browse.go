package boost

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/market"
)

// 买家按游戏和业务跨店铺逛商品（陪玩、租号、买号）。代练按段位分段定价，各店不好直接比价，仍然按店铺逛。

// MarketItem 是市场列表里的一个商品，带上所属店铺。
type MarketItem struct {
	Item
	Shop MarketShop `json:"shop"`
}

type MarketShop struct {
	Slug    string        `json:"slug"`
	Name    string        `json:"name"`
	LogoURL string        `json:"logo_url"`
	Rating  ReviewSummary `json:"rating"`
}

// BrowseQuery 是市场列表的筛选条件。
type BrowseQuery struct {
	GameID  uint64
	Kind    string // companion、rental、sale
	Sort    string // 空：可下单的在前、新发布的在前；price_asc、price_desc
	Keyword string // 标题或介绍包含即可
	Offset  int
	Limit   int // 默认 20，最多 50
}

type MarketPage struct {
	Items   []MarketItem `json:"items"`
	HasMore bool         `json:"has_more"`
}

// browseKinds 是能跨店铺逛的业务和店铺开关的列名。
var browseKinds = map[string]string{KindCompanion: "companion_enabled", KindRental: "rental_enabled", KindSale: "sale_enabled"}

// Browse 列出该游戏所有可见店铺里上架的某类商品。已卖出的卖号商品不列出，出租中的租号排在后面。
func (s *Service) Browse(ctx context.Context, q BrowseQuery) (MarketPage, error) {
	col, ok := browseKinds[q.Kind]
	if !ok {
		return MarketPage{}, invalid("只能按陪玩、租号或买号逛")
	}
	if q.Limit <= 0 || q.Limit > 50 {
		q.Limit = 20
	}
	q.Offset = max(q.Offset, 0)
	q.Keyword = strings.TrimSpace(q.Keyword)
	if len([]rune(q.Keyword)) > 32 {
		return MarketPage{}, invalid("搜索词最多 32 个字")
	}
	price := "hour_price_cents"
	if q.Kind == KindSale {
		price = "price_cents"
	}
	order := `busy, id DESC`
	switch q.Sort {
	case "price_asc":
		order = `busy, ` + price + `, id DESC`
	case "price_desc":
		order = `busy, ` + price + ` DESC, id DESC`
	case "":
	default:
		return MarketPage{}, invalid("排序方式不正确")
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q.Keyword) + "%"
	// busy：租号出租中或有人正在下单，卖号有人正在买；已成交的卖号直接排除
	rows, err := s.db.QueryContext(ctx, `SELECT `+itemCols+`,
 EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = boost_items.id AND `+activeRental+`) AS busy
 FROM boost_items
 WHERE game_id = ? AND kind = ? AND active
   AND EXISTS (SELECT 1 FROM shops s WHERE s.id = boost_items.shop_id AND `+market.VisibleShopSQL+`)
   AND EXISTS (SELECT 1 FROM shop_games sg WHERE sg.shop_id = boost_items.shop_id AND sg.game_id = boost_items.game_id AND sg.`+col+`)
   AND NOT (kind = 'sale' AND EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = boost_items.id AND b.status = 'completed'))
   AND (? = '' OR title LIKE ? OR description LIKE ?)
 ORDER BY `+order+` LIMIT ? OFFSET ?`,
		q.GameID, q.Kind, q.Keyword, like, like, q.Limit+1, q.Offset)
	if err != nil {
		return MarketPage{}, err
	}
	defer rows.Close()
	page := MarketPage{Items: []MarketItem{}}
	for rows.Next() {
		var busy bool
		it, err := scanItemWith(rows, &busy)
		if err != nil {
			return MarketPage{}, err
		}
		if it.Kind == KindSale && busy {
			it.Sold = true
		}
		page.Items = append(page.Items, MarketItem{Item: it})
	}
	if err := rows.Err(); err != nil {
		return MarketPage{}, err
	}
	if len(page.Items) > q.Limit {
		page.Items, page.HasMore = page.Items[:q.Limit], true
	}
	if err := s.attachShops(ctx, page.Items); err != nil {
		return MarketPage{}, err
	}
	return page, nil
}

// attachShops 给商品填上所属店铺的名字、头像和评分。
func (s *Service) attachShops(ctx context.Context, items []MarketItem) error {
	ms := s.m.cfg.Market.Service()
	ids := make([]uint64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ShopID)
	}
	ratings, err := s.ReviewSummaries(ctx, ids)
	if err != nil {
		return err
	}
	shops := map[uint64]MarketShop{}
	for i, it := range items {
		sh, ok := shops[it.ShopID]
		if !ok {
			v, err := ms.VisibleShop(ctx, it.ShopID)
			if err != nil {
				return mapErr(err)
			}
			sh = MarketShop{Slug: v.Slug, Name: v.Name, LogoURL: v.LogoURL, Rating: ratings[it.ShopID]}
			shops[it.ShopID] = sh
		}
		items[i].Shop = sh
	}
	return nil
}

// handleBrowse 是 GET /market/games/:code/boost-items?kind=&sort=&q=&offset=&limit=
func (m *Module) handleBrowse(c *gin.Context) {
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
	page, err := m.Service().Browse(ctx, BrowseQuery{
		GameID: g.ID, Kind: c.Query("kind"), Sort: c.Query("sort"), Keyword: c.Query("q"), Offset: offset, Limit: limit,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}
