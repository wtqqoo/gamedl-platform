package boost

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/contact"
	"gameplatform/internal/market"
	"gameplatform/internal/media"
)

// Item 是商品。Kind 为 boost（代练）时按 StepPrices 计价：键是段位名，值是从该段位升到下一段位的价格（分）。
// Kind 为 companion（陪玩）时按 HourPriceCents × 小时数计价，小时数在 MinHours..MaxHours 之间（见 companion.go）。
type Item struct {
	ID             uint64           `json:"id"`
	TenantID       uint64           `json:"tenant_id"`
	ShopID         uint64           `json:"shop_id"`
	GameID         uint64           `json:"game_id"`
	Kind           string           `json:"kind"`
	HourPriceCents int64            `json:"hour_price_cents"`
	MinHours       int              `json:"min_hours"`
	MaxHours       int              `json:"max_hours"`
	DepositCents   int64            `json:"deposit_cents"` // 租号押金
	HasAccount     bool             `json:"has_account"`   // 租号：账号密码已保存（内容不返回）
	Rented         bool             `json:"rented"`        // 租号：正在出租中
	PriceCents     int64            `json:"price_cents"`   // 账号买卖：一口价
	Sold           bool             `json:"sold"`          // 账号买卖：已卖出（或有人正在买）
	Title          string           `json:"title"`
	Description    string           `json:"description"`
	Images         []string         `json:"images"` // 商品图片，第一张是封面
	StepPrices     map[string]int64 `json:"step_prices"`
	HoursPerStep   int              `json:"hours_per_step"`
	RequireAccount bool             `json:"require_account"`
	Active         bool             `json:"active"`
	CreatedAt      time.Time        `json:"created_at"`
}

type ItemInput struct {
	ShopID         uint64 `json:"shop_id"` // 只在创建时生效
	GameID         uint64 `json:"game_id"` // 只在创建时生效
	Kind           string `json:"kind"`    // 只在创建时生效；空表示代练
	HourPriceCents int64  `json:"hour_price_cents"`
	MinHours       int    `json:"min_hours"`
	MaxHours       int    `json:"max_hours"`
	DepositCents   int64  `json:"deposit_cents"`
	PriceCents     int64  `json:"price_cents"`
	// Account 是租号、卖号商品的账号密码：发布时必填，修改时不传表示不改
	Account        *Credential      `json:"account"`
	Title          string           `json:"title"`
	Description    string           `json:"description"`
	Images         []string         `json:"images"` // 最多 9 张，新加的图要是本人上传的（复制本店其他商品的图也行）
	StepPrices     map[string]int64 `json:"step_prices"`
	HoursPerStep   int              `json:"hours_per_step"`
	RequireAccount bool             `json:"require_account"`
	Active         bool             `json:"active"`

	Uploader uint64 `json:"-"` // 操作人，用来校验图片是谁上传的
}

// maxStepCents 是单段价格上限（1 万元），防止误填。
const maxStepCents = 1_000_000

// validate 检查商品。代练对照游戏的段位表：价格只能填在“不是最高段位”的段位上。
func (in *ItemInput) validate(g market.Game, kind string) error {
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	switch {
	case in.Title == "" || utf8.RuneCountInString(in.Title) > 64:
		return invalid("商品标题不能为空，最多 64 个字")
	case utf8.RuneCountInString(in.Description) > 2000:
		return invalid("商品介绍最多 2000 个字")
	case contact.Has(in.Title) || contact.Has(in.Description):
		return invalid("商品标题和介绍里不能留手机号、微信号或 QQ 号，买家付款后可以在订单消息里沟通")
	}
	in.DepositCents = max(in.DepositCents, 0)
	if kind != KindSale {
		in.PriceCents = 0
	}
	switch kind {
	case KindCompanion:
		in.DepositCents, in.Account = 0, nil
		return in.validateCompanion()
	case KindRental:
		return in.validateRental()
	case KindSale:
		return in.validateSale()
	}
	in.HourPriceCents, in.MinHours, in.MaxHours, in.DepositCents, in.Account = 0, 0, 0, 0, nil
	switch {
	case in.HoursPerStep < 1 || in.HoursPerStep > 24*30:
		return invalid("每段承诺时长必须在 1 到 720 小时之间")
	case len(g.Attrs.Ranks) < 2:
		return invalid("该游戏还没有配置段位，暂时不能发布代练")
	case len(in.StepPrices) == 0:
		return invalid("至少给一个段位定价")
	}
	top := g.Attrs.Ranks[len(g.Attrs.Ranks)-1]
	for rank, cents := range in.StepPrices {
		switch {
		case !slices.Contains(g.Attrs.Ranks, rank):
			return invalid("段位“" + rank + "”不在该游戏的段位表里")
		case rank == top:
			return invalid("最高段位“" + top + "”不能再往上代练")
		case cents <= 0 || cents > maxStepCents:
			return invalid("每段价格必须在 0.01 到 10000 元之间")
		}
	}
	return nil
}

// busy 是商品的账号被占着（租号出租中，或卖号付款后还没结束）；done 是卖号已成交。
const itemCols = `id, tenant_id, shop_id, game_id, kind, hour_price_cents, min_hours, max_hours, deposit_cents, price_cents,
 EXISTS (SELECT 1 FROM rental_accounts ra WHERE ra.item_id = boost_items.id),
 EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = boost_items.id AND b.status IN ('in_progress', 'delivered', 'disputed', 'refunding')),
 EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = boost_items.id AND b.status = 'completed'),
 title, description, step_prices, hours_per_step, require_account, active, created_at, images`

func scanItem(r interface{ Scan(...any) error }) (Item, error) { return scanItemWith(r) }

// scanItemWith 扫描 itemCols，extra 接在后面额外选的列。
func scanItemWith(r interface{ Scan(...any) error }, extra ...any) (Item, error) {
	var it Item
	var prices, images []byte
	var busy, done bool
	err := r.Scan(append([]any{&it.ID, &it.TenantID, &it.ShopID, &it.GameID, &it.Kind, &it.HourPriceCents, &it.MinHours, &it.MaxHours, &it.DepositCents,
		&it.PriceCents, &it.HasAccount, &busy, &done,
		&it.Title, &it.Description, &prices, &it.HoursPerStep, &it.RequireAccount, &it.Active, &it.CreatedAt, &images}, extra...)...)
	if err == nil {
		err = json.Unmarshal(prices, &it.StepPrices)
	}
	it.Images = []string{}
	if err == nil && len(images) > 0 {
		err = json.Unmarshal(images, &it.Images)
	}
	it.Rented = it.Kind == KindRental && busy
	it.Sold = it.Kind == KindSale && (busy || done)
	return it, mapErr(err)
}

// CreateItem 在租户自己的店铺里发布代练或陪玩商品。店铺必须已上架该游戏并开通对应业务。
func (s *Service) CreateItem(ctx context.Context, tenantID uint64, in ItemInput) (Item, error) {
	if in.Kind == "" {
		in.Kind = KindBoost
	}
	if in.Kind != KindBoost && in.Kind != KindCompanion && in.Kind != KindRental && in.Kind != KindSale {
		return Item{}, invalid("商品类型只能是代练、陪玩、租号或卖号")
	}
	if hasAccount(in.Kind) && in.Account == nil {
		return Item{}, invalid("请填写游戏账号和密码")
	}
	ms := s.m.cfg.Market.Service()
	if _, err := ms.TenantShop(ctx, tenantID, in.ShopID); err != nil {
		return Item{}, mapErr(err)
	}
	sg, err := ms.ShopGame(ctx, in.ShopID, in.GameID)
	if err != nil {
		return Item{}, invalid("店铺还没有上架这个游戏")
	}
	if !sg.Offers(in.Kind) {
		return Item{}, invalid("店铺没有为这个游戏开通" + KindName(in.Kind))
	}
	if err := in.validate(sg.Game, in.Kind); err != nil {
		return Item{}, err
	}
	if err := s.checkItemImages(ctx, tenantID, nil, in); err != nil {
		return Item{}, err
	}
	prices, _ := json.Marshal(in.StepPrices)
	images := imagesJSON(in.Images)
	now := s.m.now()
	var id int64
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO boost_items (tenant_id, shop_id, game_id, kind, hour_price_cents, min_hours, max_hours, deposit_cents, price_cents, title, description, images,
			   step_prices, hours_per_step, require_account, active, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tenantID, in.ShopID, in.GameID, in.Kind, in.HourPriceCents, in.MinHours, in.MaxHours, in.DepositCents, in.PriceCents, in.Title, in.Description, images,
			prices, in.HoursPerStep, in.RequireAccount, in.Active, now, now)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		if !hasAccount(in.Kind) {
			return nil
		}
		return s.saveRentalAccount(ctx, tx, uint64(id), *in.Account, now)
	})
	if err != nil {
		return Item{}, mapErr(err)
	}
	return s.TenantItem(ctx, tenantID, uint64(id))
}

// checkItemImages 校验商品图片：最多 9 张；不在 keep（商品原有的图）里的新图，要么是操作人自己上传的，
// 要么已经用在本店别的商品上（复制商品时带过来的图）。
func (s *Service) checkItemImages(ctx context.Context, tenantID uint64, keep []string, in ItemInput) error {
	if len(in.Images) > 9 {
		return invalid("商品图片最多 9 张")
	}
	for _, u := range in.Images {
		if slices.Contains(keep, u) || s.m.cfg.Media.CheckImages(in.Uploader, media.PurposeShop, []string{u}) == nil {
			continue
		}
		var used bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM boost_items WHERE tenant_id = ? AND JSON_CONTAINS(images, JSON_QUOTE(?)))`,
			tenantID, u).Scan(&used); err != nil {
			return err
		}
		if !used {
			return invalid("商品图片需要通过上传接口上传")
		}
	}
	return nil
}

func imagesJSON(images []string) any {
	if len(images) == 0 {
		return nil
	}
	b, _ := json.Marshal(images)
	return string(b)
}

// UpdateItem 修改商品。已下的订单用的是下单时的快照，不受影响。
func (s *Service) UpdateItem(ctx context.Context, tenantID, itemID uint64, in ItemInput) (Item, error) {
	it, err := s.TenantItem(ctx, tenantID, itemID)
	if err != nil {
		return Item{}, err
	}
	g, err := s.m.cfg.Market.Service().GetGame(ctx, it.GameID)
	if err != nil {
		return Item{}, mapErr(err)
	}
	if err := in.validate(g, it.Kind); err != nil {
		return Item{}, err
	}
	if in.Account != nil && it.Rented {
		return Item{}, invalid("账号正在出租中，租期结束并验号后再改账号密码")
	}
	if it.Sold {
		return Item{}, invalid("账号已经卖出，不能再修改")
	}
	if err := s.checkItemImages(ctx, tenantID, it.Images, in); err != nil {
		return Item{}, err
	}
	prices, _ := json.Marshal(in.StepPrices)
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.m.now()
		if _, err := tx.ExecContext(ctx,
			`UPDATE boost_items SET title = ?, description = ?, images = ?, step_prices = ?, hour_price_cents = ?, min_hours = ?, max_hours = ?, deposit_cents = ?, price_cents = ?,
			   hours_per_step = ?, require_account = ?, active = ?, updated_at = ?
			 WHERE id = ? AND tenant_id = ?`,
			in.Title, in.Description, imagesJSON(in.Images), prices, in.HourPriceCents, in.MinHours, in.MaxHours, in.DepositCents, in.PriceCents,
			in.HoursPerStep, in.RequireAccount, in.Active, now, itemID, tenantID); err != nil {
			return err
		}
		if in.Account == nil {
			return nil
		}
		return s.saveRentalAccount(ctx, tx, itemID, *in.Account, now)
	})
	if err != nil {
		return Item{}, err
	}
	return s.TenantItem(ctx, tenantID, itemID)
}

// TenantItem 只返回属于该租户的商品。
func (s *Service) TenantItem(ctx context.Context, tenantID, itemID uint64) (Item, error) {
	return scanItem(s.db.QueryRowContext(ctx, `SELECT `+itemCols+` FROM boost_items WHERE id = ? AND tenant_id = ?`, itemID, tenantID))
}

func (s *Service) GetItem(ctx context.Context, itemID uint64) (Item, error) {
	return scanItem(s.db.QueryRowContext(ctx, `SELECT `+itemCols+` FROM boost_items WHERE id = ?`, itemID))
}

func (s *Service) ListTenantItems(ctx context.Context, tenantID uint64) ([]Item, error) {
	return s.listItems(ctx, `SELECT `+itemCols+` FROM boost_items WHERE tenant_id = ? ORDER BY id`, tenantID)
}

// ListShopItems 列出店铺上架中的代练和陪玩商品；gameID 为 0 表示所有游戏。
func (s *Service) ListShopItems(ctx context.Context, shopID, gameID uint64) ([]Item, error) {
	return s.listItems(ctx, `SELECT `+itemCols+` FROM boost_items WHERE shop_id = ? AND active AND (? = 0 OR game_id = ?)
		 AND NOT (kind = 'sale' AND EXISTS (SELECT 1 FROM boost_orders b WHERE b.item_id = boost_items.id
		   AND b.status IN ('in_progress', 'delivered', 'disputed', 'refunding', 'completed'))) ORDER BY id`,
		shopID, gameID, gameID)
}

func (s *Service) listItems(ctx context.Context, q string, args ...any) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ---------- 报价 ----------

// Quote 是一次报价的结果。
type Quote struct {
	FromRank      string  `json:"from_rank"`
	ToRank        string  `json:"to_rank"`
	Steps         int     `json:"steps"`
	AmountCents   int64   `json:"amount_cents"`
	PromisedHours int     `json:"promised_hours"`
	Breakdown     []Price `json:"breakdown"`     // 每一段的价格，给买家看明细
	DepositCents  int64   `json:"deposit_cents"` // 租号押金，已含在 AmountCents 里
}

type Price struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Cents int64  `json:"cents"`
}

// quote 按游戏当前的段位表计算从 from 到 to 的价格。中间任何一段商品没定价，都返回 ErrNotOffered。
func quote(it Item, ranks []string, from, to string) (Quote, error) {
	i, j := slices.Index(ranks, from), slices.Index(ranks, to)
	if i < 0 || j < 0 {
		return Quote{}, invalid("段位不存在")
	}
	if j <= i {
		return Quote{}, invalid("目标段位必须高于当前段位")
	}
	q := Quote{FromRank: from, ToRank: to, Steps: j - i, PromisedHours: (j - i) * it.HoursPerStep}
	for k := i; k < j; k++ {
		cents, ok := it.StepPrices[ranks[k]]
		if !ok {
			return Quote{}, ErrNotOffered
		}
		q.AmountCents += cents
		q.Breakdown = append(q.Breakdown, Price{From: ranks[k], To: ranks[k+1], Cents: cents})
	}
	return q, nil
}

// QuoteItem 给买家报代练价：商品要上架，店铺要对买家可见，游戏要上架且店铺仍开通代练。
func (s *Service) QuoteItem(ctx context.Context, itemID uint64, from, to string) (Item, market.Game, Quote, error) {
	it, g, err := s.sellableItem(ctx, itemID, KindBoost)
	if err != nil {
		return Item{}, market.Game{}, Quote{}, err
	}
	q, err := quote(it, g.Attrs.Ranks, from, to)
	return it, g, q, err
}

// sellableItem 取买家能下单的商品：商品上架且类型对，店铺对买家可见，游戏上架且店铺仍开通这项业务。
func (s *Service) sellableItem(ctx context.Context, itemID uint64, kind string) (Item, market.Game, error) {
	it, err := s.GetItem(ctx, itemID)
	if err == nil && (!it.Active || it.Kind != kind) {
		err = ErrNotFound
	}
	if err != nil {
		return Item{}, market.Game{}, err
	}
	ms := s.m.cfg.Market.Service()
	if _, err := ms.VisibleShop(ctx, it.ShopID); err != nil {
		return Item{}, market.Game{}, mapErr(err)
	}
	sg, err := ms.ShopGame(ctx, it.ShopID, it.GameID)
	if err != nil || !sg.Offers(kind) || !sg.Game.Active {
		return Item{}, market.Game{}, ErrNotFound
	}
	return it, sg.Game, nil
}
