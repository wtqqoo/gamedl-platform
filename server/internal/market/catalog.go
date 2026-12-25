package market

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/contact"
)

// ---------- 游戏字典（平台维护） ----------

// GameAttrs 是游戏的属性模板。Ranks 从低到高排列，代练按段位差计价时使用。
type GameAttrs struct {
	Servers []string `json:"servers"`
	Ranks   []string `json:"ranks"`
}

type Game struct {
	ID        uint64    `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	IconURL   string    `json:"icon_url"`
	Attrs     GameAttrs `json:"attrs"`
	Active    bool      `json:"active"`
	Sort      int       `json:"sort"`
	CreatedAt time.Time `json:"created_at"`
}

type GameInput struct {
	Code    string    `json:"code"` // 只在创建时生效
	Name    string    `json:"name"`
	IconURL string    `json:"icon_url"`
	Attrs   GameAttrs `json:"attrs"`
	Active  bool      `json:"active"`
	Sort    int       `json:"sort"`
}

func (in *GameInput) validate(creating bool) error {
	in.Code, in.Name, in.IconURL = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name), strings.TrimSpace(in.IconURL)
	switch {
	case creating && !codeRe.MatchString(in.Code):
		return invalid("游戏代码只能用小写字母、数字和短横线，3 到 32 位")
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 64:
		return invalid("游戏名称不能为空，最多 64 个字")
	case len(in.IconURL) > 512:
		return invalid("图标地址太长")
	case len(in.Attrs.Ranks) > 200 || len(in.Attrs.Servers) > 200:
		return invalid("段位和区服各最多 200 项")
	}
	seen := map[string]bool{}
	for _, r := range in.Attrs.Ranks {
		if r = strings.TrimSpace(r); r == "" || seen[r] {
			return invalid("段位不能为空或重复")
		}
		seen[r] = true
	}
	if in.Attrs.Servers == nil {
		in.Attrs.Servers = []string{}
	}
	if in.Attrs.Ranks == nil {
		in.Attrs.Ranks = []string{}
	}
	return nil
}

const gameCols = `id, code, name, icon_url, attrs, active, sort, created_at`

func scanGame(r interface{ Scan(...any) error }) (Game, error) {
	var g Game
	var attrs []byte
	err := r.Scan(&g.ID, &g.Code, &g.Name, &g.IconURL, &attrs, &g.Active, &g.Sort, &g.CreatedAt)
	if err == nil {
		err = json.Unmarshal(attrs, &g.Attrs)
	}
	return g, mapErr(err)
}

func (s *Service) CreateGame(ctx context.Context, in GameInput) (Game, error) {
	if err := in.validate(true); err != nil {
		return Game{}, err
	}
	attrs, _ := json.Marshal(in.Attrs)
	now := s.m.now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO games (code, name, icon_url, attrs, active, sort, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Code, in.Name, in.IconURL, attrs, in.Active, in.Sort, now, now)
	if err != nil {
		return Game{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetGame(ctx, uint64(id))
}

func (s *Service) UpdateGame(ctx context.Context, id uint64, in GameInput) (Game, error) {
	if err := in.validate(false); err != nil {
		return Game{}, err
	}
	if _, err := s.GetGame(ctx, id); err != nil {
		return Game{}, err
	}
	attrs, _ := json.Marshal(in.Attrs)
	if _, err := s.db.ExecContext(ctx,
		`UPDATE games SET name = ?, icon_url = ?, attrs = ?, active = ?, sort = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.IconURL, attrs, in.Active, in.Sort, s.m.now(), id); err != nil {
		return Game{}, err
	}
	return s.GetGame(ctx, id)
}

func (s *Service) GetGame(ctx context.Context, id uint64) (Game, error) {
	return scanGame(s.db.QueryRowContext(ctx, `SELECT `+gameCols+` FROM games WHERE id = ?`, id))
}

// ListGames 列出游戏；activeOnly 为 true 时只列上架的。
func (s *Service) ListGames(ctx context.Context, activeOnly bool) ([]Game, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+gameCols+` FROM games WHERE (? = FALSE OR active) ORDER BY sort DESC, id`, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Game{}
	for rows.Next() {
		g, err := scanGame(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Service) GetGameByCode(ctx context.Context, code string) (Game, error) {
	return scanGame(s.db.QueryRowContext(ctx, `SELECT `+gameCols+` FROM games WHERE code = ?`, code))
}

// ---------- 店铺（租户维护） ----------

type Shop struct {
	ID        uint64          `json:"id"`
	TenantID  uint64          `json:"tenant_id"`
	Slug      string          `json:"slug"`
	Name      string          `json:"name"`
	Intro     string          `json:"intro"`
	LogoURL   string          `json:"logo_url"`
	Theme     json.RawMessage `json:"theme"` // 店铺装修配置，平台不解释其内容
	Status    string          `json:"status"`
	CreatedAt time.Time       `json:"created_at"`
}

type ShopInput struct {
	Slug    string          `json:"slug"` // 只在创建时生效
	Name    string          `json:"name"`
	Intro   string          `json:"intro"`
	LogoURL string          `json:"logo_url"`
	Theme   json.RawMessage `json:"theme"`
	Status  string          `json:"status"` // 空表示 open
}

// maxThemeBytes 是装修配置的大小上限。
const maxThemeBytes = 16 << 10

func (in *ShopInput) validate(creating bool) error {
	in.Slug, in.Name, in.Intro, in.LogoURL = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name), strings.TrimSpace(in.Intro), strings.TrimSpace(in.LogoURL)
	if in.Status == "" {
		in.Status = ShopOpen
	}
	switch {
	case creating && !codeRe.MatchString(in.Slug):
		return invalid("店铺地址只能用小写字母、数字和短横线，3 到 32 位")
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 64:
		return invalid("店铺名称不能为空，最多 64 个字")
	case utf8.RuneCountInString(in.Intro) > 1000:
		return invalid("店铺介绍最多 1000 个字")
	case contact.Has(in.Name) || contact.Has(in.Intro):
		return invalid("店铺名称和介绍里不能留手机号、微信号或 QQ 号，买家付款后可以在订单消息里沟通")
	case len(in.LogoURL) > 512:
		return invalid("Logo 地址太长")
	case in.Status != ShopOpen && in.Status != ShopClosed:
		return invalid("店铺状态只能是 open 或 closed")
	case len(in.Theme) > maxThemeBytes:
		return invalid("装修配置太大")
	case themeValue(in.Theme) != nil && !isJSONObject(in.Theme):
		return invalid("装修配置必须是 JSON 对象")
	}
	return nil
}

func isJSONObject(b json.RawMessage) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(b, &m) == nil && m != nil
}

func themeValue(t json.RawMessage) any {
	if len(t) == 0 || string(t) == "null" {
		return nil
	}
	return string(t)
}

const shopCols = `s.id, s.tenant_id, s.slug, s.name, s.intro, s.logo_url, s.theme, s.status, s.created_at`

func scanShop(r interface{ Scan(...any) error }) (Shop, error) {
	var sh Shop
	var theme []byte
	err := r.Scan(&sh.ID, &sh.TenantID, &sh.Slug, &sh.Name, &sh.Intro, &sh.LogoURL, &theme, &sh.Status, &sh.CreatedAt)
	if len(theme) > 0 {
		sh.Theme = theme
	}
	return sh, mapErr(err)
}

func (s *Service) CreateShop(ctx context.Context, tenantID uint64, in ShopInput) (Shop, error) {
	if err := in.validate(true); err != nil {
		return Shop{}, err
	}
	if err := s.CheckBanned(ctx, "店铺名称和介绍", in.Name, in.Intro); err != nil {
		return Shop{}, err
	}
	now := s.m.now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO shops (tenant_id, slug, name, intro, logo_url, theme, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID, in.Slug, in.Name, in.Intro, in.LogoURL, themeValue(in.Theme), in.Status, now, now)
	if err != nil {
		return Shop{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.TenantShop(ctx, tenantID, uint64(id))
}

func (s *Service) UpdateShop(ctx context.Context, tenantID, shopID uint64, in ShopInput) (Shop, error) {
	if err := in.validate(false); err != nil {
		return Shop{}, err
	}
	if err := s.CheckBanned(ctx, "店铺名称和介绍", in.Name, in.Intro); err != nil {
		return Shop{}, err
	}
	if _, err := s.TenantShop(ctx, tenantID, shopID); err != nil {
		return Shop{}, err
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE shops SET name = ?, intro = ?, logo_url = ?, theme = ?, status = ?, updated_at = ? WHERE id = ? AND tenant_id = ?`,
		in.Name, in.Intro, in.LogoURL, themeValue(in.Theme), in.Status, s.m.now(), shopID, tenantID); err != nil {
		return Shop{}, err
	}
	return s.TenantShop(ctx, tenantID, shopID)
}

// TenantShop 只返回属于该租户的店铺，用于租户后台的隔离。
func (s *Service) TenantShop(ctx context.Context, tenantID, shopID uint64) (Shop, error) {
	return scanShop(s.db.QueryRowContext(ctx, `SELECT `+shopCols+` FROM shops s WHERE s.id = ? AND s.tenant_id = ?`, shopID, tenantID))
}

func (s *Service) ListTenantShops(ctx context.Context, tenantID uint64) ([]Shop, error) {
	return s.listShops(ctx, `SELECT `+shopCols+` FROM shops s WHERE s.tenant_id = ? ORDER BY s.id`, tenantID)
}

func (s *Service) listShops(ctx context.Context, q string, args ...any) ([]Shop, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Shop{}
	for rows.Next() {
		sh, err := scanShop(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// ---------- 店铺游戏 ----------

type ShopGame struct {
	ID           uint64 `json:"id"`
	ShopID       uint64 `json:"shop_id"`
	Game         Game   `json:"game"`
	DisplayName  string `json:"display_name"` // 店铺自定义的展示名；空表示用游戏原名
	CoverURL     string `json:"cover_url"`
	Sort         int    `json:"sort"`
	BoostEnabled bool   `json:"boost_enabled"`
	// CompanionEnabled 店铺是否为这个游戏开通陪玩。
	CompanionEnabled bool `json:"companion_enabled"`
	// RentalEnabled 店铺是否为这个游戏开通租号。
	RentalEnabled bool `json:"rental_enabled"`
	// SaleEnabled 店铺是否为这个游戏开通账号买卖。
	SaleEnabled bool `json:"sale_enabled"`
}

type ShopGameInput struct {
	DisplayName  string `json:"display_name"`
	CoverURL     string `json:"cover_url"`
	Sort         int    `json:"sort"`
	BoostEnabled bool   `json:"boost_enabled"`
	// CompanionEnabled 店铺是否为这个游戏开通陪玩。
	CompanionEnabled bool `json:"companion_enabled"`
	// RentalEnabled 店铺是否为这个游戏开通租号。
	RentalEnabled bool `json:"rental_enabled"`
	// SaleEnabled 店铺是否为这个游戏开通账号买卖。
	SaleEnabled bool `json:"sale_enabled"`
}

// Offers 店铺是否为这个游戏开通了某项业务：boost 代练、companion 陪玩、rental 租号、sale 账号买卖。
func (sg ShopGame) Offers(kind string) bool {
	switch kind {
	case "boost":
		return sg.BoostEnabled
	case "companion":
		return sg.CompanionEnabled
	case "rental":
		return sg.RentalEnabled
	case "sale":
		return sg.SaleEnabled
	}
	return false
}

// SetShopGame 把游戏上架到店铺，或修改店铺里这个游戏的展示设置。游戏必须在字典里且已上架。
func (s *Service) SetShopGame(ctx context.Context, tenantID, shopID, gameID uint64, in ShopGameInput) (ShopGame, error) {
	in.DisplayName, in.CoverURL = strings.TrimSpace(in.DisplayName), strings.TrimSpace(in.CoverURL)
	if utf8.RuneCountInString(in.DisplayName) > 64 || len(in.CoverURL) > 512 {
		return ShopGame{}, invalid("展示名最多 64 个字，封面地址最多 512 个字符")
	}
	if _, err := s.TenantShop(ctx, tenantID, shopID); err != nil {
		return ShopGame{}, err
	}
	g, err := s.GetGame(ctx, gameID)
	if err != nil {
		return ShopGame{}, err
	}
	if !g.Active {
		return ShopGame{}, invalid("该游戏已下架")
	}
	now := s.m.now()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO shop_games (shop_id, game_id, display_name, cover_url, sort, boost_enabled, companion_enabled, rental_enabled, sale_enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE display_name = VALUES(display_name), cover_url = VALUES(cover_url), sort = VALUES(sort),
		   boost_enabled = VALUES(boost_enabled), companion_enabled = VALUES(companion_enabled),
		   rental_enabled = VALUES(rental_enabled), sale_enabled = VALUES(sale_enabled), updated_at = VALUES(updated_at)`,
		shopID, gameID, in.DisplayName, in.CoverURL, in.Sort, in.BoostEnabled, in.CompanionEnabled, in.RentalEnabled, in.SaleEnabled, now, now); err != nil {
		return ShopGame{}, mapErr(err)
	}
	return s.shopGame(ctx, shopID, gameID)
}

func (s *Service) RemoveShopGame(ctx context.Context, tenantID, shopID, gameID uint64) error {
	if _, err := s.TenantShop(ctx, tenantID, shopID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM shop_games WHERE shop_id = ? AND game_id = ?`, shopID, gameID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const shopGameSelect = `SELECT sg.id, sg.shop_id, sg.display_name, sg.cover_url, sg.sort, sg.boost_enabled, sg.companion_enabled, sg.rental_enabled, sg.sale_enabled,
 g.id, g.code, g.name, g.icon_url, g.attrs, g.active, g.sort, g.created_at
FROM shop_games sg JOIN games g ON g.id = sg.game_id `

func scanShopGame(r interface{ Scan(...any) error }) (ShopGame, error) {
	var sg ShopGame
	var attrs []byte
	err := r.Scan(&sg.ID, &sg.ShopID, &sg.DisplayName, &sg.CoverURL, &sg.Sort, &sg.BoostEnabled, &sg.CompanionEnabled, &sg.RentalEnabled, &sg.SaleEnabled,
		&sg.Game.ID, &sg.Game.Code, &sg.Game.Name, &sg.Game.IconURL, &attrs, &sg.Game.Active, &sg.Game.Sort, &sg.Game.CreatedAt)
	if err == nil {
		err = json.Unmarshal(attrs, &sg.Game.Attrs)
	}
	return sg, mapErr(err)
}

// ShopGame 取店铺里某个游戏的设置；店铺没上架该游戏时返回 ErrNotFound。
func (s *Service) ShopGame(ctx context.Context, shopID, gameID uint64) (ShopGame, error) {
	return s.shopGame(ctx, shopID, gameID)
}

func (s *Service) shopGame(ctx context.Context, shopID, gameID uint64) (ShopGame, error) {
	return scanShopGame(s.db.QueryRowContext(ctx, shopGameSelect+`WHERE sg.shop_id = ? AND sg.game_id = ?`, shopID, gameID))
}

// ListShopGames 列出店铺的游戏；publicOnly 为 true 时只列字典里已上架的游戏。
func (s *Service) ListShopGames(ctx context.Context, shopID uint64, publicOnly bool) ([]ShopGame, error) {
	rows, err := s.db.QueryContext(ctx, shopGameSelect+`WHERE sg.shop_id = ? AND (? = FALSE OR g.active) ORDER BY sg.sort DESC, sg.id`, shopID, publicOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ShopGame{}
	for rows.Next() {
		sg, err := scanShopGame(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sg)
	}
	return out, rows.Err()
}

// ---------- 买家端（大市场） ----------

// visibleShop 是买家能看到的店铺条件：店铺营业，且租户没有被平台暂停。
// VisibleShopSQL 是买家可见店铺的 SQL 条件（s 是 shops 的别名），给别的模块拼查询用。
const VisibleShopSQL = visibleShop

const visibleShop = `s.status = 'open' AND EXISTS (SELECT 1 FROM tenant_profiles p WHERE p.tenant_id = s.tenant_id AND p.status = 'active')`

// PublicShop 按 slug 取买家可见的店铺。
func (s *Service) PublicShop(ctx context.Context, slug string) (Shop, error) {
	return scanShop(s.db.QueryRowContext(ctx, `SELECT `+shopCols+` FROM shops s WHERE s.slug = ? AND `+visibleShop, slug))
}

// VisibleShop 按 ID 取买家可见的店铺（营业中，且租户未被暂停）。
func (s *Service) VisibleShop(ctx context.Context, shopID uint64) (Shop, error) {
	return scanShop(s.db.QueryRowContext(ctx, `SELECT `+shopCols+` FROM shops s WHERE s.id = ? AND `+visibleShop, shopID))
}

// ShopsForGame 列出提供该游戏代练、陪玩、租号或账号买卖的可见店铺。
func (s *Service) ShopsForGame(ctx context.Context, gameID uint64) ([]Shop, error) {
	return s.listShops(ctx, `SELECT `+shopCols+` FROM shops s JOIN shop_games sg ON sg.shop_id = s.id
		WHERE sg.game_id = ? AND (sg.boost_enabled OR sg.companion_enabled OR sg.rental_enabled OR sg.sale_enabled) AND `+visibleShop+` ORDER BY sg.sort DESC, s.id`, gameID)
}
