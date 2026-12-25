package boost

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"common/identity"
	"gameplatform/internal/market"
)

// RegisterRoutes 挂载代练和陪玩接口（两者共用，商品和订单上的 kind 区分：boost 代练 / companion 陪玩）：
//
// 买家端：
//
//	GET  /market/shops/:slug/boost-items?game=wzry   店铺的商品（不需要登录；已卖出的卖号商品不列出）
//	GET  /market/games/:code/boost-items?kind=sale&sort=price_asc&q=&offset=&limit=  跨店铺逛陪玩、租号、买号（不需要登录，见 browse.go）
//	POST /market/boost/quote {item_id, from_rank, to_rank}  代练报价（不需要登录）
//	POST /market/boost/quote {item_id, hours}        陪玩、租号报价（不需要登录）
//	POST /market/boost/quote {item_id}               卖号报价（不需要登录）
//	POST /market/boost/orders                        下单（需登录），代练传段位，陪玩和租号传 hours，卖号只传 item_id；再用 /pay/orders/:order_no/pay 付款
//	GET  /me/boost-orders?status=&keyword=&before_id=&limit=  我的代练订单（倒序翻页，见 list.go）
//	GET  /me/boost-orders/:id                        订单详情（含操作记录）
//	POST /me/boost-orders/:id/confirm                验收，订单完成
//	POST /me/boost-orders/:id/dispute {note, images} 申诉，等平台裁定
//	POST /me/boost-orders/:id/review {rating, content}  评价已完成的订单（1 到 5 星，30 天内，只能一次，见 reviews.go）
//	GET  /market/shops/:slug/reviews?before_id=&limit=  店铺的评价（第一页带评分汇总）
//	GET  /market/shop-ratings?ids=1,2,3              批量取店铺评分
//	GET  /market/shops/:slug/companions              店铺公开了主页的陪玩师（见 companions.go）
//	POST /me/boost-orders/:id/cancel                 接单前取消，全额退款
//	GET  /me/boost-orders/:id/account                租号租期内、卖号确认收货前查看账号密码（每次查看都会记录）
//	POST /me/boost-orders/:id/return                 租号：提前归还
//	GET  /me/boost-orders/:id/messages?after=        订单消息（见 messages.go；after 之后的，用来轮询）
//	POST /me/boost-orders/:id/messages {content, images}  给店铺和打手发消息
//
// 打手端（登录用户本人是打手）：
//
//	GET  /me/merchant-application                    我最近的商家入驻申请（没有时 application 为 null，见 apply.go）
//	POST /me/merchant-application {shop_name, contact_name, game_ids, kinds, intro, images}  提交入驻申请
//
//	GET  /booster/pool                               本租户待接的订单
//	GET  /booster/orders?status=&before_id=&limit=   我接的订单（倒序翻页）
//	GET  /booster/orders/:id                         订单详情（含操作记录）
//	POST /booster/orders/:id/accept                  接单
//	GET  /booster/orders/:id/credential              查看游戏账号（每次查看都会记录）
//	POST /booster/orders/:id/progress {note, images} 上报进度（至少一张截图）
//	POST /booster/orders/:id/start                   陪玩：开始陪玩（记录开始时间）
//	POST /booster/orders/:id/deliver {note, images}  交付（陪玩是结束陪玩，截图可选），买家超时不验收会自动完成
//	GET  /booster/orders/:id/messages?after=         订单消息
//	POST /booster/orders/:id/messages {content, images}  给买家发消息
//	GET  /booster/earnings                           我的收入：分成比例、待结算、已结算、最近的订单和结算（见 earnings.go）
//	PUT  /booster/profile {avatar_url, intro, listed} 修改我的陪玩师主页，listed 公开到店铺页、接受点名
//
// 租户后台（/console/tenants/:tid 下）：
//
//	GET  /boost-items                                商品列表          staff
//	POST /boost-items                                发布商品          admin
//	PUT  /boost-items/:id                            修改商品          admin
//	GET  /boost-orders?status=&keyword=&before_id=   代练订单（倒序翻页）  staff
//	GET  /boost-orders/:id                           订单详情          staff
//	POST /boost-orders/:id/assign {booster_id}       派单              admin
//	POST /boost-orders/:id/refund {amount_cents, note}  退款（0 为退全部剩余）  admin
//	POST /boost-orders/:id/release-deposit           租号验号通过，退还押金  admin
//	POST /boost-orders/:id/claim-deposit {amount_cents, note, images}  租号申请扣押金，转平台裁定  admin
//	GET  /reviews?before_id=&limit=                  买家评价（这个商家所有店铺）  staff
//	GET  /booster-earnings                           每个打手的待结算和已结算收入  admin
//	GET  /booster-earnings/:bid/orders               打手待结算的订单和每单收入    admin
//	POST /booster-settlements {booster_id, expected_cents, note}  登记给打手的结算（线下打款后）  admin
//	GET  /booster-settlements?booster_id=&before_id=&limit=  结算记录  admin
//	POST /reviews/:id/reply {reply}                  回复评价，只能一次  admin
//	GET  /boost-orders/:id/messages?after=           订单消息          staff
//	POST /boost-orders/:id/messages {content, images}  以店铺身份发消息  staff
//	GET  /dashboard?days=7|30|90                     经营看板：本店的成交、到手收入、抽佣、退款，打手排行，待办  admin
//	GET  /export?from=2026-12-01&to=2026-12-31       对账表 Excel（汇总、订单、资金流水、提现），日期是北京时间，都含  admin
//
// 平台后台（platform_admin）：
//
//	GET  /admin/boost-orders?status=&keyword=&tenant_id=&before_id=  全平台代练订单（倒序翻页）
//	GET  /admin/boost-orders/:id                     订单详情
//	POST /admin/boost-orders/:id/resolve {refund_cents, note, images}  裁定申诉（0 为判给商家）
//	GET  /admin/boost-orders/:id/messages            订单消息（只读，处理申诉时看）
//	GET  /admin/merchant-applications?status=pending&before_id=&limit=  入驻申请
//	POST /admin/merchant-applications/:id/approve {code, name, commission_bps}  通过：开通商家和第一个店铺
//	POST /admin/merchant-applications/:id/reject {reason}  不通过
//	GET  /admin/boost-items?keyword=&kind=&status=active|blocked&tenant_id=&before_id=&limit=  全平台商品（倒序翻页，见 moderation.go）
//	POST /admin/boost-items/:id/block {reason}       下架违规商品，商家不能自己重新上架
//	POST /admin/boost-items/:id/unblock              恢复商品（仍是未上架，商家自己打开）
//	GET  /admin/dashboard?days=7|30|90               运营看板：按天的订单、成交额、退款、抽佣，加当前待办
//	GET  /admin/export?from=&to=&tenant_id=          平台对账表 Excel（汇总、商家汇总、订单、提现）；带 tenant_id 时导出这个商家的
func (m *Module) RegisterRoutes(r gin.IRouter) {
	auth := m.cfg.Identity.Authenticate()
	r.GET("/market/shops/:slug/boost-items", m.handleShopItems)
	r.GET("/market/games/:code/boost-items", m.handleBrowse)
	r.POST("/market/boost/quote", m.handleQuote)
	r.POST("/market/boost/orders", auth, m.handlePlaceOrder)
	r.GET("/me/boost-orders", auth, m.handleMyOrders)
	r.GET("/me/boost-orders/:id", auth, m.handleMyOrder)
	r.POST("/me/boost-orders/:id/confirm", auth, m.handleConfirm)
	r.POST("/me/boost-orders/:id/dispute", auth, m.handleDispute)
	r.POST("/me/boost-orders/:id/cancel", auth, m.handleCancel)
	r.GET("/me/boost-orders/:id/account", auth, m.handleRentalAccount)
	r.POST("/me/boost-orders/:id/return", auth, m.handleReturn)
	r.POST("/me/boost-orders/:id/review", auth, m.handleCreateReview)
	r.GET("/market/shops/:slug/reviews", m.handleShopReviews)
	r.GET("/market/shop-ratings", m.handleShopRatings)
	r.GET("/market/shops/:slug/companions", m.handleShopCompanions)
	r.GET("/me/boost-orders/:id/messages", auth, m.messagesHandler(MsgBuyer))
	r.POST("/me/boost-orders/:id/messages", auth, m.sendHandler(MsgBuyer))

	r.GET("/me/merchant-application", auth, m.handleMyApplication)
	r.POST("/me/merchant-application", auth, m.handleApply)

	bg := r.Group("/booster", auth)
	bg.GET("/pool", m.handlePool)
	bg.GET("/orders", m.handleBoosterOrders)
	bg.GET("/orders/:id", m.handleBoosterOrder)
	bg.POST("/orders/:id/accept", m.handleAccept)
	bg.GET("/orders/:id/credential", m.handleCredential)
	bg.POST("/orders/:id/progress", m.handleProgress)
	bg.POST("/orders/:id/start", m.handleStart)
	bg.POST("/orders/:id/deliver", m.handleDeliver)
	bg.GET("/orders/:id/messages", m.messagesHandler(MsgBooster))
	bg.POST("/orders/:id/messages", m.sendHandler(MsgBooster))
	bg.GET("/earnings", m.handleMyEarnings)
	bg.PUT("/profile", m.handleSetProfile)

	mk := m.cfg.Market
	con := mk.ConsoleGroup(r)
	staff, admin := mk.RequireTenantRole(market.RoleStaff), mk.RequireTenantRole(market.RoleAdmin)
	con.GET("/boost-items", staff, m.handleTenantItems)
	con.POST("/boost-items", admin, m.handleCreateItem)
	con.PUT("/boost-items/:id", admin, m.handleUpdateItem)
	con.GET("/boost-orders", staff, m.handleTenantOrders)
	con.GET("/boost-orders/:id", staff, m.handleTenantOrder)
	con.GET("/dashboard", admin, m.handleTenantDashboard)
	con.GET("/export", admin, m.handleTenantExport)
	con.POST("/boost-orders/:id/assign", admin, m.handleAssign)
	con.POST("/boost-orders/:id/refund", admin, m.handleTenantRefund)
	con.POST("/boost-orders/:id/release-deposit", admin, m.handleReleaseDeposit)
	con.POST("/boost-orders/:id/claim-deposit", admin, m.handleClaimDeposit)
	con.GET("/reviews", staff, m.handleTenantReviews)
	con.GET("/booster-earnings", admin, m.handleTenantEarnings)
	con.GET("/booster-earnings/:bid/orders", admin, m.handleUnsettled)
	con.POST("/booster-settlements", admin, m.handleSettle)
	con.GET("/booster-settlements", admin, m.handleSettlements)
	con.POST("/reviews/:id/reply", admin, m.handleReplyReview)
	con.GET("/boost-orders/:id/messages", staff, m.messagesHandler(MsgShop))
	con.POST("/boost-orders/:id/messages", staff, m.sendHandler(MsgShop))

	adm := r.Group("/admin", auth, identity.RequireRole(market.PlatformAdmin))
	adm.GET("/boost-orders", m.handlePlatformOrders)
	adm.GET("/boost-orders/:id", m.handlePlatformOrder)
	adm.POST("/boost-orders/:id/resolve", m.handleResolve)
	adm.GET("/boost-orders/:id/messages", m.messagesHandler(""))
	adm.GET("/merchant-applications", m.handleApplications)
	adm.POST("/merchant-applications/:id/approve", m.handleApprove)
	adm.POST("/merchant-applications/:id/reject", m.handleReject)
	adm.GET("/boost-items", m.handleAdminItems)
	adm.POST("/boost-items/:id/block", m.handleBlockItem)
	adm.POST("/boost-items/:id/unblock", m.handleUnblockItem)
	adm.GET("/dashboard", m.handleDashboard)
	adm.GET("/export", m.handleExport)
}

func abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		abort(c, http.StatusNotFound, "不存在或已下架")
	case errors.Is(err, ErrNotOffered):
		abort(c, http.StatusBadRequest, "该店铺不接这个段位区间或时长")
	case errors.Is(err, ErrReviewed):
		abort(c, http.StatusConflict, "已经评价过了")
	case errors.Is(err, ErrSold):
		abort(c, http.StatusConflict, "这个账号已经卖出了")
	case errors.Is(err, ErrRented):
		abort(c, http.StatusConflict, "这个账号正在出租中，请稍后再来")
	case errors.Is(err, ErrSettleChanged):
		abort(c, http.StatusConflict, "待结算金额有变化，请刷新后再结算")
	case errors.Is(err, ErrApplyPending):
		abort(c, http.StatusConflict, "你已经提交过申请，正在审核")
	case errors.Is(err, market.ErrDuplicate):
		abort(c, http.StatusConflict, "商家代码已被占用，请换一个")
	case errors.Is(err, market.ErrInvalid):
		msg, _ := strings.CutPrefix(err.Error(), market.ErrInvalid.Error()+": ")
		abort(c, http.StatusBadRequest, msg)
	case errors.Is(err, ErrWrongState):
		abort(c, http.StatusConflict, "订单当前状态不能执行这个操作")
	case errors.Is(err, ErrDesignated):
		abort(c, http.StatusConflict, "买家点名要了别的陪玩师，只能派给 Ta")
	case errors.Is(err, ErrNotBooster):
		abort(c, http.StatusForbidden, "你不是这家店的在职打手")
	case errors.Is(err, ErrInvalid):
		msg, _ := strings.CutPrefix(err.Error(), ErrInvalid.Error()+": ")
		abort(c, http.StatusBadRequest, msg)
	default:
		slog.Error("boost: internal error", "path", c.FullPath(), "err", err)
		abort(c, http.StatusInternalServerError, "服务器内部错误")
	}
}

func idParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		abort(c, http.StatusNotFound, "不存在")
		return 0, false
	}
	return id, true
}

func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		abort(c, http.StatusBadRequest, "请求格式不正确")
		return false
	}
	return true
}

// ---------- 买家端 ----------

func (m *Module) handleShopItems(c *gin.Context) {
	ctx := c.Request.Context()
	ms := m.cfg.Market.Service()
	shop, err := ms.PublicShop(ctx, c.Param("slug"))
	if err != nil {
		writeErr(c, mapErr(err))
		return
	}
	var gameID uint64
	if code := c.Query("game"); code != "" {
		g, err := ms.GetGameByCode(ctx, code)
		if err != nil {
			writeErr(c, mapErr(err))
			return
		}
		gameID = g.ID
	}
	items, err := m.Service().ListShopItems(ctx, shop.ID, gameID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type quoteReq struct {
	ItemID   uint64 `json:"item_id" binding:"required"`
	FromRank string `json:"from_rank" binding:"max=64"`
	ToRank   string `json:"to_rank" binding:"max=64"`
	Hours    int    `json:"hours" binding:"min=0,max=168"`
}

func (m *Module) handleQuote(c *gin.Context) {
	var req quoteReq
	if !bind(c, &req) {
		return
	}
	var q Quote
	var err error
	switch {
	case req.Hours > 0:
		q, err = m.Service().QuoteHours(c.Request.Context(), req.ItemID, req.Hours)
	case req.FromRank == "" && req.ToRank == "":
		_, q, err = m.Service().QuoteSale(c.Request.Context(), req.ItemID)
	default:
		_, _, q, err = m.Service().QuoteItem(c.Request.Context(), req.ItemID, req.FromRank, req.ToRank)
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, q)
}

type placeOrderReq struct {
	ItemID    uint64      `json:"item_id" binding:"required"`
	Server    string      `json:"server" binding:"max=64"`
	FromRank  string      `json:"from_rank" binding:"max=64"`
	ToRank    string      `json:"to_rank" binding:"max=64"`
	Hours     int         `json:"hours" binding:"min=0,max=168"`
	BoosterID uint64      `json:"booster_id"` // 陪玩单可选：点名的陪玩师
	Account   *Credential `json:"account"`
	Note      string      `json:"note" binding:"max=2000"`
}

func (m *Module) handlePlaceOrder(c *gin.Context) {
	var req placeOrderReq
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().PlaceOrder(c.Request.Context(), PlaceOrderInput{
		BuyerID: identity.PrincipalFrom(c).UserID, ItemID: req.ItemID, Server: req.Server,
		FromRank: req.FromRank, ToRank: req.ToRank, Hours: req.Hours, Account: req.Account, Note: req.Note,
		BoosterID: req.BoosterID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, o)
}

func (m *Module) handleMyOrders(c *gin.Context) {
	q, err := parseListQuery(c)
	if err != nil {
		writeErr(c, err)
		return
	}
	pg, err := m.Service().ListBuyerOrders(c.Request.Context(), identity.PrincipalFrom(c).UserID, q)
	writePage(c, pg, err)
}

func writePage(c *gin.Context, pg OrderPage, err error) {
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, pg)
}

func (m *Module) handleMyOrder(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	o, err := m.Service().BuyerOrder(c.Request.Context(), identity.PrincipalFrom(c).UserID, id)
	m.writeDetail(c, o, err)
}

// ---------- 租户后台 ----------

func (m *Module) handleTenantItems(c *gin.Context) {
	items, err := m.Service().ListTenantItems(c.Request.Context(), market.TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleCreateItem(c *gin.Context) {
	var in ItemInput
	if !bind(c, &in) {
		return
	}
	it, err := m.Service().CreateItem(c.Request.Context(), market.TenantFrom(c), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, it)
}

func (m *Module) handleUpdateItem(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in ItemInput
	if !bind(c, &in) {
		return
	}
	it, err := m.Service().UpdateItem(c.Request.Context(), market.TenantFrom(c), id, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, it)
}

func (m *Module) handleTenantOrders(c *gin.Context) {
	q, err := parseListQuery(c)
	if err != nil {
		writeErr(c, err)
		return
	}
	pg, err := m.Service().ListTenantOrders(c.Request.Context(), market.TenantFrom(c), q)
	writePage(c, pg, err)
}

func (m *Module) handleTenantOrder(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	o, err := m.Service().TenantOrder(c.Request.Context(), market.TenantFrom(c), id)
	m.writeDetail(c, o, err)
}

func (m *Module) handleAssign(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		BoosterID uint64 `json:"booster_id" binding:"required"`
	}
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().Assign(c.Request.Context(), market.TenantFrom(c), id, req.BoosterID, actor(c, "tenant"))
	writeOrder(c, o, err)
}

type refundReq struct {
	AmountCents int64    `json:"amount_cents"`
	Note        string   `json:"note"`
	Images      []string `json:"images"`
}

func (m *Module) handleTenantRefund(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req refundReq
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().TenantRefund(c.Request.Context(), market.TenantFrom(c), id, req.AmountCents,
		actor(c, "tenant"), Evidence{Note: req.Note, Images: req.Images})
	writeOrder(c, o, err)
}

func (m *Module) handleReleaseDeposit(c *gin.Context) {
	if id, ok := idParam(c); ok {
		o, err := m.Service().ReleaseDeposit(c.Request.Context(), market.TenantFrom(c), id, actor(c, "tenant"))
		writeOrder(c, o, err)
	}
}

func (m *Module) handleClaimDeposit(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req refundReq
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().ClaimDeposit(c.Request.Context(), market.TenantFrom(c), id, req.AmountCents,
		actor(c, "tenant"), Evidence{Note: req.Note, Images: req.Images})
	writeOrder(c, o, err)
}

// ---------- 订单流转公共 ----------

// orderDetail 是订单详情加操作记录。
type orderDetail struct {
	Order
	Events []Event `json:"events"`
	Review *Review `json:"review"` // 买家的评价，没评价时为 null
}

func (m *Module) writeDetail(c *gin.Context, o Order, err error) {
	if err != nil {
		writeErr(c, err)
		return
	}
	evs, err := m.Service().Events(c.Request.Context(), o.ID)
	if err != nil {
		writeErr(c, err)
		return
	}
	rv, err := m.Service().OrderReview(c.Request.Context(), o.ID, false)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, orderDetail{Order: o, Events: evs, Review: rv})
}

func writeOrder(c *gin.Context, o Order, err error) {
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}

func actor(c *gin.Context, role string) Actor {
	return Actor{UserID: identity.PrincipalFrom(c).UserID, Role: role}
}

func uid(c *gin.Context) uint64 { return identity.PrincipalFrom(c).UserID }

// bindEvidence 读取 {note, images}；请求体为空时当作没有说明。
func bindEvidence(c *gin.Context) (Evidence, bool) {
	var ev Evidence
	if c.Request.ContentLength == 0 {
		return ev, true
	}
	return ev, bind(c, &ev)
}

// ---------- 买家流转 ----------

func (m *Module) handleConfirm(c *gin.Context) {
	if id, ok := idParam(c); ok {
		o, err := m.Service().Confirm(c.Request.Context(), uid(c), id)
		writeOrder(c, o, err)
	}
}

func (m *Module) handleRentalAccount(c *gin.Context) {
	if id, ok := idParam(c); ok {
		cred, err := m.Service().RentalAccount(c.Request.Context(), uid(c), id)
		if err != nil {
			writeErr(c, err)
			return
		}
		c.JSON(http.StatusOK, cred)
	}
}

func (m *Module) handleReturn(c *gin.Context) {
	if id, ok := idParam(c); ok {
		o, err := m.Service().ReturnRental(c.Request.Context(), uid(c), id)
		writeOrder(c, o, err)
	}
}

func (m *Module) handleDispute(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ev, ok := bindEvidence(c)
	if !ok {
		return
	}
	o, err := m.Service().Dispute(c.Request.Context(), uid(c), id, ev)
	writeOrder(c, o, err)
}

func (m *Module) handleCancel(c *gin.Context) {
	if id, ok := idParam(c); ok {
		o, err := m.Service().Cancel(c.Request.Context(), uid(c), id)
		writeOrder(c, o, err)
	}
}

// ---------- 打手端 ----------

func (m *Module) handlePool(c *gin.Context) {
	items, err := m.Service().Pool(c.Request.Context(), uid(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleBoosterOrders(c *gin.Context) {
	q, err := parseListQuery(c)
	if err != nil {
		writeErr(c, err)
		return
	}
	pg, err := m.Service().BoosterOrders(c.Request.Context(), uid(c), q)
	writePage(c, pg, err)
}

func (m *Module) handleBoosterOrder(c *gin.Context) {
	if id, ok := idParam(c); ok {
		o, err := m.Service().BoosterOrder(c.Request.Context(), uid(c), id)
		m.writeDetail(c, o, err)
	}
}

func (m *Module) handleAccept(c *gin.Context) {
	if id, ok := idParam(c); ok {
		o, err := m.Service().Accept(c.Request.Context(), uid(c), id)
		writeOrder(c, o, err)
	}
}

func (m *Module) handleCredential(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	cred, err := m.Service().Credential(c.Request.Context(), uid(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, cred)
}

func (m *Module) handleProgress(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ev, ok := bindEvidence(c)
	if !ok {
		return
	}
	o, err := m.Service().Progress(c.Request.Context(), uid(c), id, ev)
	writeOrder(c, o, err)
}

func (m *Module) handleStart(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	o, err := m.Service().Start(c.Request.Context(), uid(c), id)
	writeOrder(c, o, err)
}

func (m *Module) handleDeliver(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ev, ok := bindEvidence(c)
	if !ok {
		return
	}
	o, err := m.Service().Deliver(c.Request.Context(), uid(c), id, ev)
	writeOrder(c, o, err)
}

// ---------- 平台后台 ----------

func (m *Module) handlePlatformOrders(c *gin.Context) {
	q, err := parseListQuery(c)
	if err != nil {
		writeErr(c, err)
		return
	}
	if v := c.Query("tenant_id"); v != "" {
		if q.TenantID, err = strconv.ParseUint(v, 10, 64); err != nil {
			abort(c, http.StatusBadRequest, "tenant_id 不对")
			return
		}
	}
	pg, err := m.Service().PlatformOrders(c.Request.Context(), q)
	writePage(c, pg, err)
}

func (m *Module) handlePlatformOrder(c *gin.Context) {
	if id, ok := idParam(c); ok {
		o, err := m.Service().GetOrder(c.Request.Context(), id)
		m.writeDetail(c, o, err)
	}
}

func (m *Module) handleDashboard(c *gin.Context) { m.dashboard(c, 0) }

func (m *Module) handleTenantDashboard(c *gin.Context) { m.dashboard(c, market.TenantFrom(c)) }

// dashboard 是平台看板和商家看板共用的处理，tenantID 为 0 是全平台。
func (m *Module) dashboard(c *gin.Context, tenantID uint64) {
	days := 30
	if v := c.Query("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || !slices.Contains(DashboardDays, n) {
			abort(c, http.StatusBadRequest, "days 只能是 7、30 或 90")
			return
		}
		days = n
	}
	d, err := m.Service().Dashboard(c.Request.Context(), days, tenantID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

func (m *Module) handleResolve(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		RefundCents int64    `json:"refund_cents"`
		Note        string   `json:"note"`
		Images      []string `json:"images"`
	}
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().Resolve(c.Request.Context(), id, req.RefundCents, actor(c, "platform"),
		Evidence{Note: req.Note, Images: req.Images})
	writeOrder(c, o, err)
}

func (m *Module) handleTenantExport(c *gin.Context) { m.export(c, market.TenantFrom(c)) }

// handleExport 是平台对账表；带 tenant_id 时只导出这个商家（格式和商家自己导出的一样）。
func (m *Module) handleExport(c *gin.Context) {
	var tid uint64
	if v := c.Query("tenant_id"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil || n == 0 {
			abort(c, http.StatusBadRequest, "tenant_id 不正确")
			return
		}
		tid = n
	}
	m.export(c, tid)
}

// export 生成 Excel 对账表下载。先在内存里写完再发，出错时还能返回 JSON 错误。
func (m *Module) export(c *gin.Context, tenantID uint64) {
	r, err := ParseExportRange(c.Query("from"), c.Query("to"))
	if err != nil {
		writeErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if tenantID != 0 {
		t, err := m.cfg.Market.Service().GetTenant(ctx, tenantID)
		if err != nil {
			abort(c, http.StatusNotFound, "商家不存在")
			return
		}
		r.TenantID, r.TenantName = tenantID, t.Name
	}
	var buf bytes.Buffer
	if err := m.Service().Export(ctx, r, &buf); err != nil {
		writeErr(c, err)
		return
	}
	slog.Info("boost: export", "user", identity.PrincipalFrom(c).UserID, "tenant", tenantID, "from", r.FromDay, "to", r.ToDay, "bytes", buf.Len())
	c.Header("Content-Disposition", "attachment; filename=\"export.xlsx\"; filename*=UTF-8''"+url.PathEscape(r.Filename()))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// ---------- 打手收入和结算 ----------

func (m *Module) handleMyEarnings(c *gin.Context) {
	e, err := m.Service().MyEarnings(c.Request.Context(), uid(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, e)
}

func (m *Module) handleTenantEarnings(c *gin.Context) {
	items, err := m.Service().TenantEarnings(c.Request.Context(), market.TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleUnsettled(c *gin.Context) {
	bid, err := strconv.ParseUint(c.Param("bid"), 10, 64)
	if err != nil || bid == 0 {
		abort(c, http.StatusNotFound, "不存在")
		return
	}
	items, err := m.Service().UnsettledOrders(c.Request.Context(), market.TenantFrom(c), bid)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleSettle(c *gin.Context) {
	var in SettleInput
	if !bind(c, &in) {
		return
	}
	st, err := m.Service().Settle(c.Request.Context(), market.TenantFrom(c), uid(c), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, st)
}

func (m *Module) handleSettlements(c *gin.Context) {
	bid, _ := strconv.ParseUint(c.Query("booster_id"), 10, 64)
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, more, err := m.Service().Settlements(c.Request.Context(), market.TenantFrom(c), bid, before, limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "has_more": more})
}

// ---------- 订单消息 ----------

// msgTenant 是店铺身份时的租户；其他角色不用。
func msgTenant(c *gin.Context, role string) uint64 {
	if role == MsgShop {
		return market.TenantFrom(c)
	}
	return 0
}

func (m *Module) messagesHandler(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		after, _ := strconv.ParseUint(c.Query("after"), 10, 64)
		pg, err := m.Service().Messages(c.Request.Context(), role, uid(c), msgTenant(c, role), id, after)
		if err != nil {
			writeErr(c, err)
			return
		}
		c.JSON(http.StatusOK, pg)
	}
}

func (m *Module) sendHandler(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		var in MessageInput
		if !bind(c, &in) {
			return
		}
		msg, err := m.Service().SendMessage(c.Request.Context(), role, uid(c), msgTenant(c, role), id, in)
		if err != nil {
			writeErr(c, err)
			return
		}
		c.JSON(http.StatusCreated, msg)
	}
}

// ---------- 商家入驻 ----------

func (m *Module) handleMyApplication(c *gin.Context) {
	a, err := m.Service().MyApplication(c.Request.Context(), uid(c))
	if errors.Is(err, ErrNotFound) {
		c.JSON(http.StatusOK, gin.H{"application": nil})
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"application": a})
}

func (m *Module) handleApply(c *gin.Context) {
	var in ApplyInput
	if !bind(c, &in) {
		return
	}
	a, err := m.Service().Apply(c.Request.Context(), uid(c), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, a)
}

func (m *Module) handleApplications(c *gin.Context) {
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, more, err := m.Service().Applications(c.Request.Context(), c.Query("status"), before, limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "has_more": more})
}

func (m *Module) handleApprove(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in ApproveInput
	if !bind(c, &in) {
		return
	}
	a, err := m.Service().ApproveApplication(c.Request.Context(), uid(c), id, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

func (m *Module) handleReject(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !bind(c, &in) {
		return
	}
	a, err := m.Service().RejectApplication(c.Request.Context(), uid(c), id, in.Reason)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

func (m *Module) handleAdminItems(c *gin.Context) {
	q := AdminItemQuery{Keyword: c.Query("keyword"), Kind: c.Query("kind"), Status: c.Query("status")}
	q.TenantID, _ = strconv.ParseUint(c.Query("tenant_id"), 10, 64)
	q.BeforeID, _ = strconv.ParseUint(c.Query("before_id"), 10, 64)
	q.Limit, _ = strconv.Atoi(c.Query("limit"))
	items, more, err := m.Service().AdminItems(c.Request.Context(), q)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "has_more": more})
}

func (m *Module) handleBlockItem(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !bind(c, &in) {
		return
	}
	it, err := m.Service().BlockItem(c.Request.Context(), id, in.Reason)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, it)
}

func (m *Module) handleUnblockItem(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	it, err := m.Service().UnblockItem(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, it)
}
