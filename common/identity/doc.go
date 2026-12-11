// Package identity 是可复用的账号模块：账号密码登录、访问令牌（JWT）、可轮换的刷新令牌、
// 修改密码、鉴权和角色检查中间件，以及租户和用户的管理服务。
//
// 它自带数据表（tenants、users、refresh_tokens）和迁移，不依赖任何具体业务。
// 业务项目只需要：
//
//	id, _ := identity.New(identity.Config{
//		DB:           db,
//		JWTSecret:    os.Getenv("JWT_SECRET"),
//		Roles:        []identity.Role{"platform_admin", "teacher", "student"},
//		PlatformRole: "platform_admin", // 多租户时不属于任何租户的管理员；不需要可留空
//		MultiTenant:  true,
//	})
//	_ = identity.Migrate(db)               // 先建账号表，再跑业务迁移
//	api := router.Group("/api/v1")
//	id.RegisterRoutes(api)                 // /auth/login /auth/refresh /auth/logout /auth/password /me
//	authed := api.Group("", id.Authenticate())
//	authed.GET("/teacher/x", identity.RequireRole("teacher"), handler)
//	// 在 handler 里：p := identity.PrincipalFrom(c)  → p.UserID / p.TenantID / p.Role
//
// 多租户约定：业务代码的租户 ID 一律取自 Principal.TenantID，不要信任请求参数。
package identity
