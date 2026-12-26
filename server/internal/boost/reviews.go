package boost

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"

	"common/identity"
	"gameplatform/internal/contact"
	"gameplatform/internal/market"
	"gameplatform/internal/media"
	"gameplatform/internal/notify"
)

// 买家评价：订单完成后（含部分退款后完成）30 天内，买家可以给 1 到 5 星加一段文字，只能评一次、不能改。
// 店铺管理员可以回复一次。评价公开显示在店铺页，买家名字打码。全额退款、关闭的订单不能评价。

const (
	reviewWindow     = 30 * 24 * time.Hour
	maxReviewRunes   = 500
	maxReviewsPage   = 50
	reviewOrderLimit = 20
	maxReviewImages  = 4
)

var ErrReviewed = errors.New("boost: already reviewed")

type Review struct {
	ID        uint64     `json:"id"`
	OrderID   uint64     `json:"order_id"`
	OrderNo   string     `json:"order_no,omitempty"` // 只在商家后台返回
	ShopID    uint64     `json:"shop_id"`
	ItemID    uint64     `json:"item_id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"` // 订单标题，例如“王者荣耀 代练 黄金→钻石”
	Rating    int        `json:"rating"`
	Content   string     `json:"content"`
	Images    []string   `json:"images"` // 买家晒的图，最多 4 张
	Reply     string     `json:"reply"`
	RepliedAt *time.Time `json:"replied_at"`
	BuyerName string     `json:"buyer_name"` // 打码后的买家名字
	CreatedAt time.Time  `json:"created_at"`
}

// ReviewSummary 是店铺的评分汇总。Avg 保留一位小数，没有评价时为 0。
type ReviewSummary struct {
	Count    int     `json:"count"`
	Avg      float64 `json:"avg"`
	GoodRate int     `json:"good_rate"` // 4 星及以上的百分比
}

type ReviewPage struct {
	Summary *ReviewSummary `json:"summary,omitempty"`
	Items   []Review       `json:"items"`
	HasMore bool           `json:"has_more"`
}

// maskName 只留第一个字：“小王” → “小***”。
func maskName(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if r == utf8.RuneError {
		return "匿名用户"
	}
	return string(r) + "***"
}

// CreateReview 买家评价自己已完成的订单。
func (s *Service) CreateReview(ctx context.Context, buyerID, orderID uint64, rating int, content string, images []string) (Review, error) {
	content = strings.TrimSpace(content)
	content, _ = contact.Mask(content)
	switch {
	case rating < 1 || rating > 5:
		return Review{}, invalid("请选择 1 到 5 星")
	case utf8.RuneCountInString(content) > maxReviewRunes:
		return Review{}, invalid("评价最多 500 个字")
	case len(images) > maxReviewImages:
		return Review{}, invalid("最多晒 4 张图")
	}
	for _, u := range images {
		if u == "" || len(u) > 512 {
			return Review{}, invalid("图片地址不正确")
		}
	}
	if err := s.m.cfg.Media.CheckImages(buyerID, media.PurposeEvidence, images); err != nil {
		return Review{}, invalid("图片需要通过上传接口上传")
	}
	var imagesJSON any
	if len(images) > 0 {
		b, _ := json.Marshal(images)
		imagesJSON = string(b)
	}
	var id uint64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var tenantID, shopID, itemID, owner uint64
		var kind, status, title, shop string
		var finished sql.NullTime
		err := tx.QueryRowContext(ctx, `SELECT b.tenant_id, b.shop_id, b.item_id, b.buyer_id, b.kind, b.status, b.finished_at, b.title, s.name
 FROM boost_orders b JOIN shops s ON s.id = b.shop_id WHERE b.id = ? FOR UPDATE`, orderID).
			Scan(&tenantID, &shopID, &itemID, &owner, &kind, &status, &finished, &title, &shop)
		if err != nil {
			return mapErr(err)
		}
		if owner != buyerID {
			return ErrNotFound
		}
		if status != StatusCompleted || !finished.Valid {
			return invalid("订单完成后才能评价")
		}
		if s.m.now().Sub(finished.Time) > reviewWindow {
			return invalid("订单完成超过 30 天，不能再评价了")
		}
		now := s.m.now()
		res, err := tx.ExecContext(ctx, `INSERT INTO boost_reviews (order_id, tenant_id, shop_id, item_id, buyer_id, kind, rating, content, images, created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, orderID, tenantID, shopID, itemID, buyerID, kind, rating, content, imagesJSON, now)
		if isDuplicate(err) {
			return ErrReviewed
		}
		if err != nil {
			return err
		}
		v, _ := res.LastInsertId()
		id = uint64(v)
		staff, err := s.m.cfg.Market.Service().ListMembers(ctx, tenantID)
		if err != nil {
			return err
		}
		to := make([]uint64, 0, len(staff))
		for _, mb := range staff {
			to = append(to, mb.UserID)
		}
		body := fmt.Sprintf("%s，%d 星", title, rating)
		if content != "" {
			body += "：" + truncate(content, 60)
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: to, Kind: "boost.reviewed", Title: shop + " 收到新评价", Body: body, RefType: "boost_order", RefID: orderID,
		}, buyerID)
	})
	if err != nil {
		return Review{}, err
	}
	return s.getReview(ctx, `WHERE r.id = ?`, false, id)
}

// ReplyReview 店铺回复评价，只能回复一次。
func (s *Service) ReplyReview(ctx context.Context, tenantID, reviewID, userID uint64, reply string) (Review, error) {
	reply = strings.TrimSpace(reply)
	reply, _ = contact.Mask(reply)
	if reply == "" || utf8.RuneCountInString(reply) > maxReviewRunes {
		return Review{}, invalid("回复不能为空，最多 500 个字")
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var orderID, buyerID uint64
		var replied sql.NullTime
		var shop string
		err := tx.QueryRowContext(ctx, `SELECT r.order_id, r.buyer_id, r.replied_at, s.name FROM boost_reviews r JOIN shops s ON s.id = r.shop_id
 WHERE r.id = ? AND r.tenant_id = ? FOR UPDATE`, reviewID, tenantID).Scan(&orderID, &buyerID, &replied, &shop)
		if err != nil {
			return mapErr(err)
		}
		if replied.Valid {
			return invalid("已经回复过了")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE boost_reviews SET reply = ?, replied_at = ? WHERE id = ?`, reply, s.m.now(), reviewID); err != nil {
			return err
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: []uint64{buyerID}, Kind: "boost.review_replied", Title: shop + " 回复了你的评价", Body: truncate(reply, 60),
			RefType: "boost_order", RefID: orderID,
		}, userID)
	})
	if err != nil {
		return Review{}, err
	}
	return s.getReview(ctx, `WHERE r.id = ?`, true, reviewID)
}

func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

const reviewSelect = `SELECT r.id, r.order_id, b.order_no, r.shop_id, r.item_id, r.kind, b.title, r.rating, r.content, r.reply, r.replied_at,
 IFNULL(u.display_name, ''), r.created_at
 FROM boost_reviews r JOIN boost_orders b ON b.id = r.order_id LEFT JOIN users u ON u.id = r.buyer_id `

func scanReview(r interface{ Scan(...any) error }, withOrderNo bool) (Review, error) {
	var v Review
	var replied sql.NullTime
	var name string
	err := r.Scan(&v.ID, &v.OrderID, &v.OrderNo, &v.ShopID, &v.ItemID, &v.Kind, &v.Title, &v.Rating, &v.Content, &v.Reply, &replied, &name, &v.CreatedAt)
	v.RepliedAt, v.BuyerName = timePtr(replied), maskName(name)
	v.CreatedAt = v.CreatedAt.UTC()
	if !withOrderNo {
		v.OrderNo = ""
	}
	return v, mapErr(err)
}

func (s *Service) getReview(ctx context.Context, where string, withOrderNo bool, args ...any) (Review, error) {
	v, err := scanReview(s.db.QueryRowContext(ctx, reviewSelect+where, args...), withOrderNo)
	if err != nil {
		return v, err
	}
	list := []Review{v}
	err = s.attachReviewImages(ctx, list)
	return list[0], err
}

// attachReviewImages 补上评价的晒图（单独查，列表查询不用改）。没有图的是空数组。
func (s *Service) attachReviewImages(ctx context.Context, list []Review) error {
	if len(list) == 0 {
		return nil
	}
	idx := make(map[uint64]int, len(list))
	args := make([]any, 0, len(list))
	for i := range list {
		list[i].Images = []string{}
		idx[list[i].ID] = i
		args = append(args, list[i].ID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, images FROM boost_reviews WHERE images IS NOT NULL AND id IN (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uint64
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		if i, ok := idx[id]; ok {
			_ = json.Unmarshal(raw, &list[i].Images)
		}
	}
	return rows.Err()
}

// OrderReview 取订单的评价，没有时返回 nil。
func (s *Service) OrderReview(ctx context.Context, orderID uint64, withOrderNo bool) (*Review, error) {
	v, err := s.getReview(ctx, `WHERE r.order_id = ?`, withOrderNo, orderID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (s *Service) listReviews(ctx context.Context, col string, owner, beforeID uint64, limit int, withOrderNo bool) (ReviewPage, error) {
	if limit <= 0 || limit > maxReviewsPage {
		limit = reviewOrderLimit
	}
	rows, err := s.db.QueryContext(ctx, reviewSelect+`WHERE r.`+col+` = ? AND (? = 0 OR r.id < ?) ORDER BY r.id DESC LIMIT ?`,
		owner, beforeID, beforeID, limit+1)
	if err != nil {
		return ReviewPage{}, err
	}
	defer rows.Close()
	pg := ReviewPage{Items: []Review{}}
	for rows.Next() {
		v, err := scanReview(rows, withOrderNo)
		if err != nil {
			return ReviewPage{}, err
		}
		pg.Items = append(pg.Items, v)
	}
	if len(pg.Items) > limit {
		pg.Items, pg.HasMore = pg.Items[:limit], true
	}
	if err := rows.Err(); err != nil {
		return ReviewPage{}, err
	}
	return pg, s.attachReviewImages(ctx, pg.Items)
}

// ShopReviews 是店铺页的评价列表（新的在前），第一页带评分汇总。
func (s *Service) ShopReviews(ctx context.Context, shopID, beforeID uint64, limit int) (ReviewPage, error) {
	pg, err := s.listReviews(ctx, "shop_id", shopID, beforeID, limit, false)
	if err == nil && beforeID == 0 {
		var sum ReviewSummary
		sums, err2 := s.ReviewSummaries(ctx, []uint64{shopID})
		if sum = sums[shopID]; err2 != nil {
			return ReviewPage{}, err2
		}
		pg.Summary = &sum
	}
	return pg, err
}

// TenantReviews 是商家后台的评价列表，跨这个商家的所有店铺。
func (s *Service) TenantReviews(ctx context.Context, tenantID, beforeID uint64, limit int) (ReviewPage, error) {
	return s.listReviews(ctx, "tenant_id", tenantID, beforeID, limit, true)
}

// ReviewSummaries 批量取店铺评分，没有评价的店铺不在结果里（取到的是零值）。
func (s *Service) ReviewSummaries(ctx context.Context, shopIDs []uint64) (map[uint64]ReviewSummary, error) {
	out := map[uint64]ReviewSummary{}
	if len(shopIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(shopIDs))
	for i, id := range shopIDs {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT shop_id, COUNT(*), SUM(rating), SUM(rating >= 4) FROM boost_reviews
 WHERE shop_id IN (?`+strings.Repeat(", ?", len(shopIDs)-1)+`) GROUP BY shop_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uint64
		var n, total, good int
		if err := rows.Scan(&id, &n, &total, &good); err != nil {
			return nil, err
		}
		out[id] = ReviewSummary{Count: n, Avg: math.Round(float64(total)/float64(n)*10) / 10, GoodRate: good * 100 / n}
	}
	return out, rows.Err()
}

// ---------- 接口 ----------

func beforeAndLimit(c *gin.Context) (uint64, int) {
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	return before, limit
}

func writeReviews(c *gin.Context, pg ReviewPage, err error) {
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, pg)
}

// POST /me/boost-orders/:id/review {rating, content}
func (m *Module) handleCreateReview(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Rating  int      `json:"rating"`
		Content string   `json:"content"`
		Images  []string `json:"images"`
	}
	if !bind(c, &req) {
		return
	}
	v, err := m.Service().CreateReview(c.Request.Context(), identity.PrincipalFrom(c).UserID, id, req.Rating, req.Content, req.Images)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, v)
}

// GET /market/shops/:slug/reviews?before_id=&limit=
func (m *Module) handleShopReviews(c *gin.Context) {
	shop, err := m.cfg.Market.Service().PublicShop(c.Request.Context(), c.Param("slug"))
	if err != nil {
		writeErr(c, mapErr(err))
		return
	}
	before, limit := beforeAndLimit(c)
	pg, err := m.Service().ShopReviews(c.Request.Context(), shop.ID, before, limit)
	writeReviews(c, pg, err)
}

// GET /market/shop-ratings?ids=1,2,3 → {ratings: {"1": {count, avg, good_rate}}}，首页店铺列表用
func (m *Module) handleShopRatings(c *gin.Context) {
	var ids []uint64
	for _, p := range strings.Split(c.Query("ids"), ",") {
		if id, err := strconv.ParseUint(strings.TrimSpace(p), 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) > 100 {
		abort(c, http.StatusBadRequest, "一次最多查 100 家店铺")
		return
	}
	sums, err := m.Service().ReviewSummaries(c.Request.Context(), ids)
	if err != nil {
		writeErr(c, err)
		return
	}
	out := make(map[string]ReviewSummary, len(sums))
	for id, v := range sums {
		out[strconv.FormatUint(id, 10)] = v
	}
	c.JSON(http.StatusOK, gin.H{"ratings": out})
}

// GET /console/tenants/:tid/reviews?before_id=&limit=
func (m *Module) handleTenantReviews(c *gin.Context) {
	before, limit := beforeAndLimit(c)
	pg, err := m.Service().TenantReviews(c.Request.Context(), market.TenantFrom(c), before, limit)
	writeReviews(c, pg, err)
}

// POST /console/tenants/:tid/reviews/:id/reply {reply}
func (m *Module) handleReplyReview(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Reply string `json:"reply"`
	}
	if !bind(c, &req) {
		return
	}
	v, err := m.Service().ReplyReview(c.Request.Context(), market.TenantFrom(c), id, identity.PrincipalFrom(c).UserID, req.Reply)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}
