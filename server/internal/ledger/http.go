package ledger

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"common/identity"
	"gameplatform/internal/market"
)

// RegisterRoutes 挂载钱包和提现接口：
//
// 租户后台（/console/tenants/:tid 下）：
//
//	GET  /wallet                                     冻结中、可提现、提现中余额   admin
//	GET  /wallet/entries?before_id=&limit=           资金流水（倒序翻页）         admin
//	GET  /withdrawals?before_id=&limit=              提现记录（倒序翻页，has_more 表示还有）  admin
//	POST /withdrawals {amount_cents, payee_channel, payee_name, payee_account, note}  申请提现  owner
//
// 平台后台（platform_admin）：
//
//	GET  /admin/withdrawals?status=&before_id=&limit=  提现申请（倒序翻页），payout_channels 是能自动打款的收款方式，
//	                                                   payee_hint 提示第一次提现或换了收款账户
//	POST /admin/withdrawals/:id/approve {external_ref, note}  人工转账后确认已打款
//	POST /admin/withdrawals/:id/payout {note}        渠道自动打款
//	POST /admin/withdrawals/:id/reject {note}        驳回
//	GET  /admin/ledger/summary                       总账核对
//	GET  /admin/ledger/entries?before_id=            平台账户流水
func (m *Module) RegisterRoutes(r gin.IRouter) {
	mk := m.cfg.Market
	con := mk.ConsoleGroup(r)
	admin, owner := mk.RequireTenantRole(market.RoleAdmin), mk.RequireTenantRole(market.RoleOwner)
	con.GET("/wallet", admin, m.handleWallet)
	con.GET("/wallet/entries", admin, m.handleTenantEntries)
	con.GET("/withdrawals", admin, m.handleTenantWithdrawals)
	con.POST("/withdrawals", owner, m.handleRequestWithdrawal)

	adm := r.Group("/admin", m.cfg.Identity.Authenticate(), identity.RequireRole(market.PlatformAdmin))
	adm.GET("/withdrawals", m.handleAdminWithdrawals)
	adm.POST("/withdrawals/:id/approve", m.handleApprove)
	adm.POST("/withdrawals/:id/payout", m.handlePayout)
	adm.POST("/withdrawals/:id/reject", m.handleReject)
	adm.GET("/ledger/summary", m.handleSummary)
	adm.GET("/ledger/entries", m.handlePlatformEntries)
}

func abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		abort(c, http.StatusNotFound, "不存在")
	case errors.Is(err, ErrInsufficient):
		abort(c, http.StatusBadRequest, "可提现余额不足")
	case errors.Is(err, ErrWrongState):
		abort(c, http.StatusConflict, "这笔提现已经处理过了")
	case errors.Is(err, ErrPayoutInProgress):
		abort(c, http.StatusConflict, "正在自动打款，等结果出来再处理")
	case errors.Is(err, ErrInvalid):
		msg, _ := strings.CutPrefix(err.Error(), ErrInvalid.Error()+": ")
		abort(c, http.StatusBadRequest, msg)
	default:
		slog.Error("ledger: internal error", "path", c.FullPath(), "err", err)
		abort(c, http.StatusInternalServerError, "服务器内部错误")
	}
}

func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		abort(c, http.StatusBadRequest, "请求格式不正确")
		return false
	}
	return true
}

func idParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		abort(c, http.StatusNotFound, "不存在")
		return 0, false
	}
	return id, true
}

func reply(c *gin.Context, status int, v any, err error) {
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(status, v)
}

func (m *Module) handleWallet(c *gin.Context) {
	w, err := m.Service().TenantWallet(c.Request.Context(), market.TenantFrom(c))
	reply(c, http.StatusOK, w, err)
}

func (m *Module) entries(c *gin.Context, ownerType string, ownerID uint64) {
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := m.Service().Entries(c.Request.Context(), ownerType, ownerID, before, limit)
	reply(c, http.StatusOK, gin.H{"items": items}, err)
}

func (m *Module) handleTenantEntries(c *gin.Context)   { m.entries(c, OwnerTenant, market.TenantFrom(c)) }
func (m *Module) handlePlatformEntries(c *gin.Context) { m.entries(c, OwnerPlatform, 0) }

// pageArgs 读倒序翻页参数 before_id、limit；格式不对时当没传。
func pageArgs(c *gin.Context) (uint64, int) {
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	return before, limit
}

func (m *Module) handleTenantWithdrawals(c *gin.Context) {
	before, limit := pageArgs(c)
	items, more, err := m.Service().ListWithdrawals(c.Request.Context(), market.TenantFrom(c), c.Query("status"), before, limit)
	reply(c, http.StatusOK, gin.H{"items": items, "has_more": more}, err)
}

func (m *Module) handleRequestWithdrawal(c *gin.Context) {
	// 平台管理员可以进任何商家的后台查看，但提现只能由商家店主自己申请：收款账号由申请人填写，
	// 平台审核打款，同一个人不能既填收款账号又批准打款。
	if identity.PrincipalFrom(c).Role == market.PlatformAdmin {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "提现要由店主本人申请，平台管理员不能代申请"})
		return
	}
	var req struct {
		WithdrawInput
		SMSCode string `json:"sms_code"`
	}
	if !bind(c, &req) {
		return
	}
	in := req.WithdrawInput
	// 先检查填写的内容，免得验证码被用掉后才提示金额不对
	if err := in.validate(m.cfg.MinWithdrawCents); err != nil {
		writeErr(c, err)
		return
	}
	// 收款账号由申请人填写，店主账号被盗时钱可能被提走：要用发到店主本人手机的验证码确认
	if strings.TrimSpace(req.SMSCode) == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "请输入发到你手机上的验证码"})
		return
	}
	switch err := m.cfg.Identity.VerifyOwnCode(c.Request.Context(), identity.PrincipalFrom(c).UserID, req.SMSCode); {
	case errors.Is(err, identity.ErrCodeInvalid):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	case errors.Is(err, identity.ErrNoPhone):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "请先绑定手机号再申请提现"})
		return
	case err != nil:
		writeErr(c, err)
		return
	}
	w, err := m.Service().RequestWithdrawal(c.Request.Context(), market.TenantFrom(c), identity.PrincipalFrom(c).UserID, in)
	reply(c, http.StatusCreated, w, err)
}

func (m *Module) handleAdminWithdrawals(c *gin.Context) {
	before, limit := pageArgs(c)
	items, more, err := m.Service().ListWithdrawals(c.Request.Context(), 0, c.Query("status"), before, limit)
	if err == nil {
		err = m.Service().AnnotatePayees(c.Request.Context(), items)
	}
	reply(c, http.StatusOK, gin.H{"items": items, "has_more": more, "payout_channels": m.PayoutChannels()}, err)
}

func (m *Module) handlePayout(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if !bind(c, &req) {
		return
	}
	w, err := m.Service().StartPayout(c.Request.Context(), id, identity.PrincipalFrom(c).UserID, req.Note)
	reply(c, http.StatusOK, w, err)
}

func (m *Module) handleApprove(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		ExternalRef string `json:"external_ref"`
		Note        string `json:"note"`
	}
	if !bind(c, &req) {
		return
	}
	w, err := m.Service().ApproveWithdrawal(c.Request.Context(), id, identity.PrincipalFrom(c).UserID, req.ExternalRef, req.Note)
	reply(c, http.StatusOK, w, err)
}

func (m *Module) handleReject(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if !bind(c, &req) {
		return
	}
	w, err := m.Service().RejectWithdrawal(c.Request.Context(), id, identity.PrincipalFrom(c).UserID, req.Note)
	reply(c, http.StatusOK, w, err)
}

func (m *Module) handleSummary(c *gin.Context) {
	sm, err := m.Service().Summary(c.Request.Context())
	reply(c, http.StatusOK, sm, err)
}
