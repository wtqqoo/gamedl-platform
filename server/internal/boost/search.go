package boost

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/market"
)

// 全站搜索：首页搜索框回车后一次搜游戏、店铺和商品，不用先选游戏和业务。
// 游戏按名称或代码匹配，店铺按名称或简介匹配，商品按标题或介绍匹配（标题匹配的排前面）。

// SearchShop 是搜索结果里的店铺，带上它开通的游戏名。
type SearchShop struct {
	ID      uint64        `json:"id"`
	Slug    string        `json:"slug"`
	Name    string        `json:"name"`
	Intro   string        `json:"intro"`
	LogoURL string        `json:"logo_url"`
	Rating  ReviewSummary `json:"rating"`
	Games   []string      `json:"games"`
}

// SearchItem 是搜索结果里的商品，带上所属店铺和游戏。
type SearchItem struct {
	MarketItem
	GameCode string `json:"game_code"`
	GameName string `json:"game_name"`
}

type SearchQuery struct {
	Keyword string
	Kind    string // 空为全部业务
	Offset  int
	Limit   int // 默认 20，最多 50
}

// SearchResult 的游戏和店铺只在第一页（Offset 为 0）返回，翻页只翻商品。
type SearchResult struct {
	Games   []market.Game `json:"games"`
	Shops   []SearchShop  `json:"shops"`
	Items   []SearchItem  `json:"items"`
	HasMore bool          `json:"has_more"`
}

// maxSearchShops 是一次返回的店铺数，搜得太泛时让买家换个词。
const maxSearchShops = 10

// shopServes 是店铺开通了某个上架游戏的任一业务。s 是 shops 的别名。
const shopServes = `EXISTS (SELECT 1 FROM shop_games sg JOIN games g ON g.id = sg.game_id
 WHERE sg.shop_id = s.id AND g.active AND (sg.boost_enabled OR sg.companion_enabled OR sg.rental_enabled OR sg.sale_enabled))`

// kindEnabled 是商品所在店铺开通了这个游戏的这项业务。
const kindEnabled = `EXISTS (SELECT 1 FROM shop_games sg WHERE sg.shop_id = boost_items.shop_id AND sg.game_id = boost_items.game_id
 AND CASE boost_items.kind WHEN 'boost' THEN sg.boost_enabled WHEN 'companion' THEN sg.companion_enabled
 WHEN 'rental' THEN sg.rental_enabled WHEN 'sale' THEN sg.sale_enabled ELSE FALSE END)`

func likePattern(kw string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw) + "%"
}

// Search 全站搜索。
func (s *Service) Search(ctx context.Context, q SearchQuery) (SearchResult, error) {
	q.Keyword = strings.TrimSpace(q.Keyword)
	switch {
	case q.Keyword == "":
		return SearchResult{}, invalid("请输入要搜的内容")
	case utf8.RuneCountInString(q.Keyword) > 32:
		return SearchResult{}, invalid("搜索词最多 32 个字")
	case q.Kind != "" && !slices.Contains(allKinds, q.Kind):
		return SearchResult{}, invalid("业务类型不正确")
	}
	if q.Limit <= 0 || q.Limit > 50 {
		q.Limit = 20
	}
	q.Offset = max(q.Offset, 0)
	like := likePattern(q.Keyword)

	games, err := s.m.cfg.Market.Service().ListGames(ctx, true)
	if err != nil {
		return SearchResult{}, err
	}
	gameByID := make(map[uint64]market.Game, len(games))
	for _, g := range games {
		gameByID[g.ID] = g
	}
	res := SearchResult{Games: []market.Game{}, Shops: []SearchShop{}, Items: []SearchItem{}}
	if q.Offset == 0 {
		low := strings.ToLower(q.Keyword)
		for _, g := range games {
			if strings.Contains(strings.ToLower(g.Name), low) || strings.Contains(strings.ToLower(g.Code), low) {
				res.Games = append(res.Games, g)
			}
		}
		if res.Shops, err = s.searchShops(ctx, like); err != nil {
			return SearchResult{}, err
		}
	}

	// busy 的含义和市场列表一样：租号出租中、卖号有人正在买；已成交的卖号不列出
	rows, err := s.db.QueryContext(ctx, `SELECT `+itemCols+`,
 EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = boost_items.id AND `+activeRental+`) AS busy
 FROM boost_items
 WHERE active AND (? = '' OR kind = ?) AND (title LIKE ? OR description LIKE ?)
   AND EXISTS (SELECT 1 FROM games g WHERE g.id = boost_items.game_id AND g.active)
   AND EXISTS (SELECT 1 FROM shops s WHERE s.id = boost_items.shop_id AND `+market.VisibleShopSQL+`)
   AND `+kindEnabled+`
   AND NOT (kind = 'sale' AND EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = boost_items.id AND b.status = 'completed'))
 ORDER BY title LIKE ? DESC, busy, id DESC LIMIT ? OFFSET ?`,
		q.Kind, q.Kind, like, like, like, q.Limit+1, q.Offset)
	if err != nil {
		return SearchResult{}, err
	}
	defer rows.Close()
	items := []MarketItem{}
	for rows.Next() {
		var busy bool
		it, err := scanItemWith(rows, &busy)
		if err != nil {
			return SearchResult{}, err
		}
		if it.Kind == KindSale && busy {
			it.Sold = true
		}
		items = append(items, MarketItem{Item: it})
	}
	if err := rows.Err(); err != nil {
		return SearchResult{}, err
	}
	if len(items) > q.Limit {
		items, res.HasMore = items[:q.Limit], true
	}
	if err := s.attachShops(ctx, items); err != nil {
		return SearchResult{}, err
	}
	for _, it := range items {
		g := gameByID[it.GameID]
		res.Items = append(res.Items, SearchItem{MarketItem: it, GameCode: g.Code, GameName: g.Name})
	}
	return res, nil
}

// searchShops 按名称或简介找买家可见、开通了至少一个上架游戏的店铺，名称匹配的排前面。
func (s *Service) searchShops(ctx context.Context, like string) ([]SearchShop, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.slug, s.name, s.intro, s.logo_url FROM shops s
 WHERE (s.name LIKE ? OR s.intro LIKE ?) AND `+market.VisibleShopSQL+` AND `+shopServes+`
 ORDER BY s.name LIKE ? DESC, s.id LIMIT ?`, like, like, like, maxSearchShops)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SearchShop{}
	ids := []uint64{}
	for rows.Next() {
		var sh SearchShop
		if err := rows.Scan(&sh.ID, &sh.Slug, &sh.Name, &sh.Intro, &sh.LogoURL); err != nil {
			return nil, err
		}
		sh.Games = []string{}
		out = append(out, sh)
		ids = append(ids, sh.ID)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	ratings, err := s.ReviewSummaries(ctx, ids)
	if err != nil {
		return nil, err
	}
	at := make(map[uint64]int, len(out))
	for i := range out {
		out[i].Rating = ratings[out[i].ID]
		at[out[i].ID] = i
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	grows, err := s.db.QueryContext(ctx, `SELECT sg.shop_id, g.name FROM shop_games sg JOIN games g ON g.id = sg.game_id
 WHERE sg.shop_id IN (?`+strings.Repeat(",?", len(ids)-1)+`) AND g.active
   AND (sg.boost_enabled OR sg.companion_enabled OR sg.rental_enabled OR sg.sale_enabled)
 ORDER BY sg.sort DESC, g.sort DESC, g.id`, args...)
	if err != nil {
		return nil, err
	}
	defer grows.Close()
	for grows.Next() {
		var shopID uint64
		var name string
		if err := grows.Scan(&shopID, &name); err != nil {
			return nil, err
		}
		out[at[shopID]].Games = append(out[at[shopID]].Games, name)
	}
	return out, grows.Err()
}

// handleSearch 是 GET /market/search?q=&kind=&offset=&limit=
func (m *Module) handleSearch(c *gin.Context) {
	offset, _ := strconv.Atoi(c.Query("offset"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	res, err := m.Service().Search(c.Request.Context(), SearchQuery{Keyword: c.Query("q"), Kind: c.Query("kind"), Offset: offset, Limit: limit})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
