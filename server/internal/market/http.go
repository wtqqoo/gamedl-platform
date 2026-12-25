package market

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"common/identity"
	"common/payment"
)

// RegisterRoutes 挂载三组接口：
//
// 买家端（不需要登录）：
//
//	GET  /market/games                       上架的游戏
//	GET  /market/games/:code/shops           提供该游戏代练、陪玩、租号或卖号的店铺
//	GET  /market/shops/:slug                 店铺首页：店铺信息 + 游戏
//
// 当前用户（需登录）：
//
//	GET  /me/tenants                         我所在的租户和角色，以及我的打手身份
//
// 租户后台（需登录，且是该租户成员；平台管理员视同店主）：
//
//	GET    /console/tenants/:tid                         租户信息和我的角色            staff
//	GET    /console/tenants/:tid/members                 成员列表                      staff
//	PUT    /console/tenants/:tid/members {phone, role}   添加成员或改角色              owner
//	DELETE /console/tenants/:tid/members/:uid            移除成员                      owner
//	GET    /console/tenants/:tid/boosters                打手列表                      staff
//	POST   /console/tenants/:tid/boosters {phone, nickname} 登记打手                   admin
//	PATCH  /console/tenants/:tid/boosters/:bid {status, share_bps, listed:false}  暂停 / 恢复打手，改分成比例，撤下陪玩师主页（都可选）  admin
//	GET    /console/tenants/:tid/shops                   店铺列表                      staff
//	POST   /console/tenants/:tid/shops                   开店                          admin
//	PUT    /console/tenants/:tid/shops/:sid              修改店铺（含装修配置）        admin
//	GET    /console/tenants/:tid/shops/:sid/games        店铺游戏                      staff
//	PUT    /console/tenants/:tid/shops/:sid/games/:gid   上架游戏或修改展示设置        admin
//	DELETE /console/tenants/:tid/shops/:sid/games/:gid   下架游戏                      admin
//	GET    /console/tenants/:tid/orders                  本租户的支付订单              staff
//
// 平台后台（需登录，角色 platform_admin）：
//
//	GET   /admin/tenants                                 租户列表
//	POST  /admin/tenants {code, name, owner_phone}       开通租户
//	PATCH /admin/tenants/:tid {status, commission_bps}   暂停租户、调整抽佣（-1 恢复默认）
//	GET   /admin/games                                   游戏字典（含下架）
//	POST  /admin/games                                   新增游戏
//	PUT   /admin/games/:gid                              修改游戏
//	GET   /admin/banned-words                            违禁词表（见 banned.go）
//	POST  /admin/banned-words {words}                    加违禁词，已有的跳过
//	DELETE /admin/banned-words?word=                     删除违禁词
func (m *Module) RegisterRoutes(r gin.IRouter) {
	auth := m.cfg.Identity.Authenticate()

	pub := r.Group("/market")
	pub.GET("/games", m.handlePublicGames)
	pub.GET("/games/:code/shops", m.handleShopsForGame)
	pub.GET("/shops/:slug", m.handlePublicShop)

	r.GET("/me/tenants", auth, m.handleMyTenants)

	con := m.ConsoleGroup(r)
	staff, admin, owner := m.RequireTenantRole(RoleStaff), m.RequireTenantRole(RoleAdmin), m.RequireTenantRole(RoleOwner)
	con.GET("", staff, m.handleConsoleTenant)
	con.GET("/members", staff, m.handleListMembers)
	con.PUT("/members", owner, m.handleSetMember)
	con.DELETE("/members/:uid", owner, m.handleRemoveMember)
	con.GET("/boosters", staff, m.handleListBoosters)
	con.POST("/boosters", admin, m.handleAddBooster)
	con.PATCH("/boosters/:bid", admin, m.handleSetBoosterStatus)
	con.GET("/shops", staff, m.handleListShops)
	con.POST("/shops", admin, m.handleCreateShop)
	con.PUT("/shops/:sid", admin, m.handleUpdateShop)
	con.GET("/shops/:sid/games", staff, m.handleListShopGames)
	con.PUT("/shops/:sid/games/:gid", admin, m.handleSetShopGame)
	con.DELETE("/shops/:sid/games/:gid", admin, m.handleRemoveShopGame)
	con.GET("/orders", staff, m.handleTenantOrders)

	adm := r.Group("/admin", auth, identity.RequireRole(PlatformAdmin))
	adm.GET("/tenants", m.handleListTenants)
	adm.POST("/tenants", m.handleCreateTenant)
	adm.PATCH("/tenants/:tid", m.handleUpdateTenant)
	adm.GET("/games", m.handleAdminGames)
	adm.POST("/games", m.handleCreateGame)
	adm.PUT("/games/:gid", m.handleUpdateGame)
	adm.GET("/banned-words", m.handleBannedWords)
	adm.POST("/banned-words", m.handleAddBannedWords)
	adm.DELETE("/banned-words", m.handleDeleteBannedWord)
}

// ---------- 权限 ----------

// ConsoleGroup 返回租户后台分组 /console/tenants/:tid：已登录、已校验是该租户成员。
// 其他业务模块（代练等）用它挂自己的后台接口，再配合 RequireTenantRole 和 TenantFrom。
func (m *Module) ConsoleGroup(r gin.IRouter) *gin.RouterGroup {
	return r.Group("/console/tenants/:tid", m.cfg.Identity.Authenticate(), m.loadTenant())
}

const (
	tenantKey = "market.tenant"
	roleKey   = "market.role"
)

// loadTenant 解析路径里的租户 ID，取出当前用户在其中的角色；不是成员时一律 404，不暴露租户是否存在。
func (m *Module) loadTenant() gin.HandlerFunc {
	return func(c *gin.Context) {
		tid, ok := idParam(c, "tid")
		if !ok {
			return
		}
		p := identity.PrincipalFrom(c)
		svc := m.Service()
		var role MemberRole
		if p.Role == PlatformAdmin {
			if _, err := svc.GetTenant(c.Request.Context(), tid); err != nil {
				writeErr(c, err)
				return
			}
			role = RoleOwner
		} else {
			var err error
			if role, err = svc.RoleIn(c.Request.Context(), tid, p.UserID); err != nil {
				writeErr(c, err)
				return
			}
		}
		c.Set(tenantKey, tid)
		c.Set(roleKey, role)
		c.Next()
	}
}

// RequireTenantRole 要求当前用户在路径里的租户中至少是 min 角色。必须放在租户后台分组里（loadTenant 之后）。
// 以后的业务模块（代练订单等）挂到租户后台时也用它。
func (m *Module) RequireTenantRole(min MemberRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.MustGet(roleKey).(MemberRole).rank() < min.rank() {
			abort(c, http.StatusForbidden, "没有权限")
			return
		}
		c.Next()
	}
}

// TenantIfAny 在租户后台路径里返回已校验过的租户 ID，别的路径返回 false。
func TenantIfAny(c *gin.Context) (uint64, bool) {
	v, ok := c.Get(tenantKey)
	if !ok {
		return 0, false
	}
	return v.(uint64), true
}

// RoleIfAny 在租户后台路径里返回当前用户在这个租户里的角色（平台管理员是 owner）。
func RoleIfAny(c *gin.Context) (MemberRole, bool) {
	v, ok := c.Get(roleKey)
	if !ok {
		return "", false
	}
	return v.(MemberRole), true
}

// TenantFrom 取租户后台路径里已校验过的租户 ID。
func TenantFrom(c *gin.Context) uint64 { return c.MustGet(tenantKey).(uint64) }

// ---------- 工具 ----------

func abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		abort(c, http.StatusNotFound, "不存在")
	case errors.Is(err, ErrDuplicate):
		abort(c, http.StatusConflict, "已存在")
	case errors.Is(err, ErrForbidden):
		abort(c, http.StatusForbidden, "没有权限")
	case errors.Is(err, ErrInvalid):
		msg, _ := strings.CutPrefix(err.Error(), ErrInvalid.Error()+": ")
		abort(c, http.StatusBadRequest, msg)
	default:
		slog.Error("market: internal error", "path", c.FullPath(), "err", err)
		abort(c, http.StatusInternalServerError, "服务器内部错误")
	}
}

func idParam(c *gin.Context, name string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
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

func (m *Module) handlePublicGames(c *gin.Context) {
	items, err := m.Service().ListGames(c.Request.Context(), true)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleShopsForGame(c *gin.Context) {
	svc := m.Service()
	g, err := svc.GetGameByCode(c.Request.Context(), c.Param("code"))
	if err == nil && !g.Active {
		err = ErrNotFound
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	items, err := svc.ShopsForGame(c.Request.Context(), g.ID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"game": g, "items": items})
}

func (m *Module) handlePublicShop(c *gin.Context) {
	svc := m.Service()
	sh, err := svc.PublicShop(c.Request.Context(), c.Param("slug"))
	if err != nil {
		writeErr(c, err)
		return
	}
	games, err := svc.ListShopGames(c.Request.Context(), sh.ID, true)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shop": sh, "games": games})
}

// ---------- 当前用户 ----------

func (m *Module) handleMyTenants(c *gin.Context) {
	ctx := c.Request.Context()
	uid := identity.PrincipalFrom(c).UserID
	svc := m.Service()
	ms, err := svc.MembershipsOf(ctx, uid)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp := gin.H{"memberships": ms, "booster": nil}
	if b, err := svc.BoosterOfUser(ctx, uid); err == nil {
		resp["booster"] = b
	} else if !errors.Is(err, ErrNotFound) {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// ---------- 租户后台 ----------

func (m *Module) handleConsoleTenant(c *gin.Context) {
	svc := m.Service()
	t, err := svc.GetTenant(c.Request.Context(), TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	bps, err := svc.CommissionBps(c.Request.Context(), t.ID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tenant": t, "my_role": c.MustGet(roleKey), "effective_commission_bps": bps})
}

func (m *Module) handleListMembers(c *gin.Context) {
	items, err := m.Service().ListMembers(c.Request.Context(), TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type setMemberReq struct {
	Phone string     `json:"phone" binding:"required,max=32"`
	Role  MemberRole `json:"role" binding:"required"`
}

func (m *Module) handleSetMember(c *gin.Context) {
	var req setMemberReq
	if !bind(c, &req) {
		return
	}
	svc := m.Service()
	u, err := svc.findUserByPhone(c.Request.Context(), req.Phone)
	if err == nil {
		err = svc.SetMember(c.Request.Context(), TenantFrom(c), u.ID, req.Role)
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) handleRemoveMember(c *gin.Context) {
	uid, ok := idParam(c, "uid")
	if !ok {
		return
	}
	if err := m.Service().RemoveMember(c.Request.Context(), TenantFrom(c), uid); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) handleListBoosters(c *gin.Context) {
	items, err := m.Service().ListBoosters(c.Request.Context(), TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type addBoosterReq struct {
	Phone    string `json:"phone" binding:"required,max=32"`
	Nickname string `json:"nickname" binding:"max=64"`
}

func (m *Module) handleAddBooster(c *gin.Context) {
	var req addBoosterReq
	if !bind(c, &req) {
		return
	}
	svc := m.Service()
	u, err := svc.findUserByPhone(c.Request.Context(), req.Phone)
	if err != nil {
		writeErr(c, err)
		return
	}
	if req.Nickname == "" {
		req.Nickname = u.DisplayName
	}
	b, err := svc.AddBooster(c.Request.Context(), TenantFrom(c), u.ID, req.Nickname)
	if errors.Is(err, ErrDuplicate) {
		abort(c, http.StatusConflict, "该用户已经是打手（可能挂靠在别的租户）")
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, b)
}

type boosterStatusReq struct {
	Status   *string `json:"status"`
	ShareBps *int    `json:"share_bps"`
	Listed   *bool   `json:"listed"` // 只能传 false：店铺撤下打手的陪玩师主页；公开由打手自己操作
}

func (m *Module) handleSetBoosterStatus(c *gin.Context) {
	bid, ok := idParam(c, "bid")
	if !ok {
		return
	}
	var req boosterStatusReq
	if !bind(c, &req) {
		return
	}
	if (req.Status == nil && req.ShareBps == nil && req.Listed == nil) || (req.Listed != nil && *req.Listed) {
		abort(c, http.StatusBadRequest, "请求格式不正确")
		return
	}
	var b Booster
	var err error
	if req.ShareBps != nil {
		b, err = m.Service().SetBoosterShare(c.Request.Context(), TenantFrom(c), bid, *req.ShareBps)
	}
	if err == nil && req.Status != nil {
		b, err = m.Service().SetBoosterStatus(c.Request.Context(), TenantFrom(c), bid, *req.Status)
	}
	if err == nil && req.Listed != nil {
		b, err = m.Service().HideBooster(c.Request.Context(), TenantFrom(c), bid)
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, b)
}

func (m *Module) handleListShops(c *gin.Context) {
	items, err := m.Service().ListTenantShops(c.Request.Context(), TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleCreateShop(c *gin.Context) {
	var in ShopInput
	if !bind(c, &in) {
		return
	}
	sh, err := m.Service().CreateShop(c.Request.Context(), TenantFrom(c), in)
	if errors.Is(err, ErrDuplicate) {
		abort(c, http.StatusConflict, "店铺地址已被占用")
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, sh)
}

func (m *Module) handleUpdateShop(c *gin.Context) {
	sid, ok := idParam(c, "sid")
	if !ok {
		return
	}
	var in ShopInput
	if !bind(c, &in) {
		return
	}
	sh, err := m.Service().UpdateShop(c.Request.Context(), TenantFrom(c), sid, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, sh)
}

func (m *Module) handleListShopGames(c *gin.Context) {
	sid, ok := idParam(c, "sid")
	if !ok {
		return
	}
	svc := m.Service()
	if _, err := svc.TenantShop(c.Request.Context(), TenantFrom(c), sid); err != nil {
		writeErr(c, err)
		return
	}
	items, err := svc.ListShopGames(c.Request.Context(), sid, false)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleSetShopGame(c *gin.Context) {
	sid, ok := idParam(c, "sid")
	if !ok {
		return
	}
	gid, ok := idParam(c, "gid")
	if !ok {
		return
	}
	var in ShopGameInput
	if !bind(c, &in) {
		return
	}
	sg, err := m.Service().SetShopGame(c.Request.Context(), TenantFrom(c), sid, gid, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, sg)
}

func (m *Module) handleRemoveShopGame(c *gin.Context) {
	sid, ok := idParam(c, "sid")
	if !ok {
		return
	}
	gid, ok := idParam(c, "gid")
	if !ok {
		return
	}
	if err := m.Service().RemoveShopGame(c.Request.Context(), TenantFrom(c), sid, gid); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// handleTenantOrders 列出归属本租户的支付订单（买家付给本租户的钱）。
func (m *Module) handleTenantOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("page_size"))
	items, total, err := m.cfg.Payment.Service().ListOrders(c.Request.Context(), payment.OrderFilter{
		TenantID: TenantFrom(c), Status: c.Query("status"), Keyword: c.Query("keyword"), Page: page, PageSize: size,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// ---------- 平台后台 ----------

func (m *Module) handleListTenants(c *gin.Context) {
	items, err := m.Service().ListTenants(c.Request.Context())
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "default_commission_bps": m.cfg.DefaultCommissionBps})
}

type createTenantReq struct {
	Code       string `json:"code" binding:"required,max=32"`
	Name       string `json:"name" binding:"required,max=128"`
	OwnerPhone string `json:"owner_phone" binding:"required,max=32"`
}

func (m *Module) handleCreateTenant(c *gin.Context) {
	var req createTenantReq
	if !bind(c, &req) {
		return
	}
	svc := m.Service()
	u, err := svc.findUserByPhone(c.Request.Context(), req.OwnerPhone)
	if err != nil {
		writeErr(c, err)
		return
	}
	t, err := svc.CreateTenant(c.Request.Context(), NewTenant{Code: req.Code, Name: req.Name, OwnerUserID: u.ID})
	if errors.Is(err, ErrDuplicate) {
		abort(c, http.StatusConflict, "租户代码已被占用")
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, t)
}

type updateTenantReq struct {
	Status        *string `json:"status"`
	CommissionBps *int    `json:"commission_bps"`
}

func (m *Module) handleUpdateTenant(c *gin.Context) {
	tid, ok := idParam(c, "tid")
	if !ok {
		return
	}
	var req updateTenantReq
	if !bind(c, &req) {
		return
	}
	t, err := m.Service().UpdateTenant(c.Request.Context(), tid, TenantUpdate{Status: req.Status, CommissionBps: req.CommissionBps})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

func (m *Module) handleAdminGames(c *gin.Context) {
	items, err := m.Service().ListGames(c.Request.Context(), false)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) handleCreateGame(c *gin.Context) {
	var in GameInput
	if !bind(c, &in) {
		return
	}
	g, err := m.Service().CreateGame(c.Request.Context(), in)
	if errors.Is(err, ErrDuplicate) {
		abort(c, http.StatusConflict, "游戏代码已存在")
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, g)
}

func (m *Module) handleUpdateGame(c *gin.Context) {
	gid, ok := idParam(c, "gid")
	if !ok {
		return
	}
	var in GameInput
	if !bind(c, &in) {
		return
	}
	g, err := m.Service().UpdateGame(c.Request.Context(), gid, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, g)
}

func (m *Module) handleBannedWords(c *gin.Context) {
	words, err := m.Service().BannedWords(c.Request.Context())
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": words})
}

func (m *Module) handleAddBannedWords(c *gin.Context) {
	var in struct {
		Words []string `json:"words"`
	}
	if !bind(c, &in) {
		return
	}
	n, err := m.Service().AddBannedWords(c.Request.Context(), identity.PrincipalFrom(c).UserID, in.Words)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"added": n})
}

func (m *Module) handleDeleteBannedWord(c *gin.Context) {
	if err := m.Service().DeleteBannedWord(c.Request.Context(), c.Query("word")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
