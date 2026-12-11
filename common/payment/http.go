package payment

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"common/identity"
)

const scopeKey = "payment.scope"

// RegisterRoutes 在 r（一般是 /api/v1）下挂载支付接口：
//
//	GET  /pay/products                       可购买的商品和已启用的支付渠道（需登录）
//	POST /pay/orders               {product_id}  下单，价格取自商品目录（需登录）
//	GET  /pay/orders                         我的订单 ?status=&page=&page_size=
//	GET  /pay/orders/:no                     订单详情 ?sync=1 时向渠道补查
//	POST /pay/orders/:no/pay       {channel, scene, return_path}  发起支付，返回客户端拉起支付的参数；
//	                               scene=jsapi 且用户没有 OpenID 时返回 409 {code: "wechat_oauth_required"}
//	POST /pay/orders/:no/cancel              取消待支付订单
//	POST /pay/mock/:no/confirm               模拟支付成功（仅 EnableMock 时注册）
//	POST /pay/notify/:channel                渠道支付结果通知（不需要登录，靠渠道验签）
//	GET  /admin/pay/orders                   订单管理 ?status=&keyword=&tenant_id=&page=&page_size=
//	GET  /admin/pay/orders/:no               订单详情、流水和退款记录
//	POST /admin/pay/orders/:no/refund {reason} 全额退款（平台范围）
//	GET  /admin/pay/products                 全部商品（平台范围）
//	POST /admin/pay/products                 新建商品（平台范围）
//	PUT  /admin/pay/products/:id             修改商品（平台范围）
func (m *Module) RegisterRoutes(r gin.IRouter) {
	r.POST("/pay/notify/:channel", m.handleNotify)

	user := r.Group("/pay", m.cfg.Identity.Authenticate())
	user.GET("/products", m.handleProducts)
	user.POST("/orders", m.handleCreateOrder)
	user.GET("/orders", m.handleMyOrders)
	user.GET("/orders/:no", m.handleMyOrder)
	user.POST("/orders/:no/pay", m.handlePay)
	user.POST("/orders/:no/cancel", m.handleCancel)
	if m.mock != nil {
		user.POST("/mock/:no/confirm", m.handleMockConfirm)
	}

	admin := r.Group("/admin/pay", m.cfg.Identity.Authenticate(), m.requireScope(ScopeTenant))
	admin.GET("/orders", m.handleAdminOrders)
	admin.GET("/orders/:no", m.handleAdminOrder)
	platform := admin.Group("", m.requireScope(ScopePlatform))
	platform.POST("/orders/:no/refund", m.handleRefund)
	platform.GET("/products", m.handleAdminProducts)
	platform.POST("/products", m.handleCreateProduct)
	platform.PUT("/products/:id", m.handleUpdateProduct)
}

func abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

// writeErr 把业务错误翻译成给用户看的提示，未知错误只记日志。
func writeErr(c *gin.Context, err error) {
	var refusal Refusal
	switch {
	case errors.As(err, &refusal):
		c.AbortWithStatusJSON(refusal.Status, gin.H{"code": refusal.Code, "error": refusal.Message})
	case errors.Is(err, ErrNotFound):
		abort(c, http.StatusNotFound, "订单不存在")
	case errors.Is(err, ErrProductUnavailable):
		abort(c, http.StatusBadRequest, "商品不存在或已下架")
	case errors.Is(err, ErrOrderExpired):
		abort(c, http.StatusConflict, "订单已超时关闭，请重新下单")
	case errors.Is(err, ErrOrderNotPending):
		abort(c, http.StatusConflict, "订单不是待支付状态")
	case errors.Is(err, ErrNotPaid):
		abort(c, http.StatusConflict, "订单未支付，不能退款")
	case errors.Is(err, ErrRefundInProgress):
		abort(c, http.StatusConflict, "该订单已退款或退款处理中")
	case errors.Is(err, ErrRefundExceeds):
		abort(c, http.StatusBadRequest, "退款金额超过可退金额")
	case errors.Is(err, ErrChannelUnavailable):
		abort(c, http.StatusBadRequest, "该支付方式暂不可用")
	case errors.Is(err, ErrSceneUnsupported):
		abort(c, http.StatusBadRequest, "当前设备不支持这种支付方式，请换一种")
	case errors.Is(err, ErrAmountMismatch):
		abort(c, http.StatusBadRequest, "支付金额与订单不符")
	case errors.Is(err, ErrInvalidProduct):
		msg, _ := strings.CutPrefix(err.Error(), ErrInvalidProduct.Error()+": ")
		abort(c, http.StatusBadRequest, msg)
	case errors.Is(err, ErrTenantNotFound):
		abort(c, http.StatusBadRequest, "所属租户不存在")
	case errors.Is(err, ErrDuplicate):
		abort(c, http.StatusConflict, "商品编码已存在")
	default:
		slog.Error("payment: internal error", "path", c.FullPath(), "err", err)
		abort(c, http.StatusInternalServerError, "服务器内部错误")
	}
}

func (m *Module) requireScope(min Scope) gin.HandlerFunc {
	return func(c *gin.Context) {
		sc := ScopeNone
		if m.cfg.AdminScope != nil {
			sc = m.cfg.AdminScope(identity.PrincipalFrom(c))
		}
		if sc < min {
			abort(c, http.StatusForbidden, "没有权限")
			return
		}
		c.Set(scopeKey, sc)
		c.Next()
	}
}

func pageArgs(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("page_size"))
	return page, size
}

// ---------- 用户接口 ----------

func (m *Module) handleProducts(c *gin.Context) {
	items, err := m.Service().ListAvailableProducts(c.Request.Context(), identity.PrincipalFrom(c).TenantID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "channels": m.Channels()})
}

type createOrderReq struct {
	ProductID uint64 `json:"product_id" binding:"required"`
}

func (m *Module) handleCreateOrder(c *gin.Context) {
	p := identity.PrincipalFrom(c)
	if m.cfg.CanBuy != nil && !m.cfg.CanBuy(p) {
		abort(c, http.StatusForbidden, "当前账号不能购买")
		return
	}
	var req createOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请选择商品")
		return
	}
	o, err := m.Service().CreateOrder(c.Request.Context(), NewOrder{UserID: p.UserID, TenantID: p.TenantID, ProductID: req.ProductID})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, o)
}

func (m *Module) handleMyOrders(c *gin.Context) {
	page, size := pageArgs(c)
	items, total, err := m.Service().ListOrders(c.Request.Context(), OrderFilter{
		AnyTenant: true, UserID: identity.PrincipalFrom(c).UserID, Status: c.Query("status"), Page: page, PageSize: size,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// myOrder 取当前用户自己的订单；别人的订单一律当作不存在。
func (m *Module) myOrder(c *gin.Context) (Order, bool) {
	o, err := m.Service().GetOrder(c.Request.Context(), c.Param("no"))
	if err == nil && o.UserID != identity.PrincipalFrom(c).UserID {
		err = ErrNotFound
	}
	if err != nil {
		writeErr(c, err)
		return o, false
	}
	return o, true
}

func (m *Module) handleMyOrder(c *gin.Context) {
	o, ok := m.myOrder(c)
	if !ok {
		return
	}
	if c.Query("sync") == "1" && (o.Status == StatusPending || o.Status == StatusClosed) {
		var err error
		if o, err = m.Service().Sync(c.Request.Context(), o.OrderNo); err != nil {
			writeErr(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, o)
}

type payReq struct {
	Channel    string `json:"channel" binding:"required,max=16"`
	Scene      string `json:"scene" binding:"max=16"`
	ReturnPath string `json:"return_path" binding:"max=256"`
}

func (m *Module) handlePay(c *gin.Context) {
	var req payReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请选择支付方式")
		return
	}
	o, ok := m.myOrder(c)
	if !ok {
		return
	}
	if check := m.cfg.CheckPrepay; check != nil {
		if err := check(c.Request.Context(), identity.PrincipalFrom(c), o, req.Channel); err != nil {
			writeErr(c, err)
			return
		}
	}
	opt := PrepayOptions{Scene: req.Scene, ClientIP: c.ClientIP(), ReturnPath: req.ReturnPath}
	if req.Scene == SceneJSAPI {
		if m.cfg.OpenID == nil {
			writeErr(c, ErrSceneUnsupported)
			return
		}
		openid, err := m.cfg.OpenID(c.Request.Context(), identity.PrincipalFrom(c).UserID, req.Channel)
		if err != nil {
			writeErr(c, err)
			return
		}
		if openid == "" {
			// 前端收到这个 code 后走公众号网页授权，拿到 OpenID 再重新发起支付
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "需要先授权微信", "code": "wechat_oauth_required"})
			return
		}
		opt.OpenID = openid
	}
	o, res, err := m.Service().PayWith(c.Request.Context(), c.Param("no"), req.Channel, opt)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"order": o, "prepay": res})
}

func (m *Module) handleCancel(c *gin.Context) {
	if _, ok := m.myOrder(c); !ok {
		return
	}
	svc := m.Service()
	if err := svc.Cancel(c.Request.Context(), c.Param("no")); err != nil {
		writeErr(c, err)
		return
	}
	o, err := svc.GetOrder(c.Request.Context(), c.Param("no"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}

// handleMockConfirm 模拟“用户在渠道付款成功、渠道回调到账”。只有订单本人、且已选择模拟支付时可以调用。
func (m *Module) handleMockConfirm(c *gin.Context) {
	o, ok := m.myOrder(c)
	if !ok {
		return
	}
	if o.Channel != MockChannel {
		abort(c, http.StatusConflict, "请先选择模拟支付")
		return
	}
	if o.Status != StatusPending && o.Status != StatusPaid {
		writeErr(c, ErrOrderNotPending)
		return
	}
	o, _, err := m.Service().MarkPaid(c.Request.Context(), MockChannel, Notify{
		OrderNo: o.OrderNo, TradeNo: "MOCK" + o.OrderNo, AmountCents: o.AmountCents, Raw: `{"source":"mock_confirm"}`,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}

// handleNotify 接收渠道的支付结果通知。已记录、但业务上拒绝的通知（金额不符、重复支付）也应答成功，
// 避免渠道反复重发；这些情况在订单流水里，需要人工处理。
func (m *Module) handleNotify(c *gin.Context) {
	channel := c.Param("channel")
	prov, ok := m.Provider(channel)
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	n, err := prov.ParseNotify(c.Request)
	if errors.Is(err, ErrNotifyIgnored) {
		prov.AckNotify(c.Writer, nil)
		return
	}
	if err != nil {
		slog.Warn("payment: bad notify", "channel", channel, "ip", c.ClientIP(), "err", err)
		prov.AckNotify(c.Writer, err)
		return
	}
	_, _, err = m.Service().MarkPaid(c.Request.Context(), channel, n)
	switch {
	case err == nil, errors.Is(err, ErrAmountMismatch), errors.Is(err, ErrTradeNoConflict):
		if err != nil {
			slog.Error("payment: notify rejected", "channel", channel, "order", n.OrderNo, "err", err)
		}
		prov.AckNotify(c.Writer, nil)
	default:
		slog.Error("payment: notify failed", "channel", channel, "order", n.OrderNo, "err", err)
		prov.AckNotify(c.Writer, err)
	}
}

// ---------- 管理接口 ----------

func (m *Module) handleAdminOrders(c *gin.Context) {
	f := OrderFilter{Status: c.Query("status"), Keyword: c.Query("keyword")}
	f.Page, f.PageSize = pageArgs(c)
	if c.MustGet(scopeKey).(Scope) == ScopePlatform {
		if tid, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64); err == nil && c.Query("tenant_id") != "" {
			f.TenantID = tid
		} else {
			f.AnyTenant = true
		}
	} else {
		f.TenantID = identity.PrincipalFrom(c).TenantID // 租户范围：只看本租户，忽略请求参数
	}
	items, total, err := m.Service().ListOrders(c.Request.Context(), f)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

func (m *Module) handleAdminOrder(c *gin.Context) {
	svc := m.Service()
	ctx := c.Request.Context()
	o, err := svc.GetOrder(ctx, c.Param("no"))
	if err == nil && c.MustGet(scopeKey).(Scope) != ScopePlatform && o.TenantID != identity.PrincipalFrom(c).TenantID {
		err = ErrNotFound
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	events, err := svc.ListEvents(ctx, o.ID)
	if err != nil {
		writeErr(c, err)
		return
	}
	refunds, err := svc.ListRefunds(ctx, o.ID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"order": o, "events": events, "refunds": refunds})
}

type refundReq struct {
	Reason string `json:"reason" binding:"max=255"`
	// AmountCents 是本次退款金额（分），不填或 0 表示退还全部剩余可退金额。
	AmountCents int64 `json:"amount_cents" binding:"min=0"`
}

func (m *Module) handleRefund(c *gin.Context) {
	var req refundReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "退款金额不正确，或退款原因超过 255 个字")
		return
	}
	rf, err := m.Service().RefundOrder(c.Request.Context(), RefundRequest{
		OrderNo: c.Param("no"), AmountCents: req.AmountCents, OperatorID: identity.PrincipalFrom(c).UserID, Reason: req.Reason,
	})
	if err != nil {
		if rf.ID != 0 { // 已建退款单、渠道返回失败
			slog.Error("payment: refund failed", "order", c.Param("no"), "err", err)
			abort(c, http.StatusBadGateway, "退款失败，请稍后重试或查看订单流水")
			return
		}
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, rf)
}

func (m *Module) handleAdminProducts(c *gin.Context) {
	items, err := m.Service().ListAllProducts(c.Request.Context())
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type productReq struct {
	TenantID    uint64 `json:"tenant_id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents"`
	Active      *bool  `json:"active"`
}

func (r productReq) input() ProductInput {
	active := r.Active == nil || *r.Active
	return ProductInput{TenantID: r.TenantID, Code: r.Code, Name: r.Name, Description: r.Description, PriceCents: r.PriceCents, Active: active}
}

func (m *Module) handleCreateProduct(c *gin.Context) {
	var req productReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请求参数不合法")
		return
	}
	svc := m.Service()
	id, err := svc.CreateProduct(c.Request.Context(), req.input())
	if err != nil {
		writeErr(c, err)
		return
	}
	p, err := svc.GetProduct(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (m *Module) handleUpdateProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		abort(c, http.StatusBadRequest, "ID 不合法")
		return
	}
	var req productReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请求参数不合法")
		return
	}
	svc := m.Service()
	if err := svc.UpdateProduct(c.Request.Context(), id, req.input()); err != nil {
		if errors.Is(err, ErrNotFound) {
			abort(c, http.StatusNotFound, "商品不存在")
			return
		}
		writeErr(c, err)
		return
	}
	p, err := svc.GetProduct(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}
