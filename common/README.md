# common：通用服务器组件库

与具体业务无关的 Go 后端组件，是各个项目（普通话学习、游戏交易平台……）共用的基础：登录、支付、存储、队列、限流。

它是一个独立的 Go 模块（`module common`），**不依赖**任何业务项目的代码。

收录原则：只放至少两个项目都用得上、且不含业务概念的代码。只有一个项目用的东西先留在那个项目里，稳定后再下沉。

| 包 | 作用 |
|---|---|
| `identity` | 账号模块：账号密码登录、短信验证码登录、自助注册、找回密码、访问令牌 + 可轮换刷新令牌、退出、修改密码、鉴权和角色中间件、租户与用户管理。自带数据表和迁移 |
| `payment` | 支付模块：商品目录订单和业务自定价订单、流水、部分退款和多次退款；渠道接口 `Provider` + 开发用模拟渠道；幂等回调、超时关单、按租户隔离的订单管理接口。依赖 `identity`，自带数据表和迁移 |
| `wechatmp` | 微信公众号网页授权（静默授权）取 OpenID，供 `payment` 在微信内网页支付（JSAPI）时使用。依赖 `identity`，自带数据表和迁移 |
| `storage` | 对象存储：服务端读写接口 `Storage`（本地文件实现）；前端直传接口 `Uploader`，有阿里云 OSS 实现和开发用的本地实现 |
| `queue` | 基于 Redis 的异步任务队列（Asynq 封装）：投递、消费、重试、不重试的永久错误 |
| `ratelimit` | 按 IP / 用户 / 手机号限流：`Limiter` 接口，单实例内存实现 `Keyed` 和多实例共享的 Redis 实现 |
| `dbtypes` | 数据库自定义列类型（可为 NULL 的 JSON） |

## 在新项目里使用

同一个仓库里，用 `replace` 引用本地目录：

```
// 新项目的 go.mod
require common v0.0.0
replace common => ../common
```

以后放到单独仓库时，把模块路径改成仓库地址（例如 `github.com/xxx/common`），新项目直接 `go get`。

## identity：账号模块

### 接入

```go
accounts, err := identity.New(identity.Config{
    DB:           db,                       // MySQL，连接需开启 parseTime=true、multiStatements=true
    JWTSecret:    os.Getenv("JWT_SECRET"),  // 至少 32 字节
    Roles:        []identity.Role{"platform_admin", "org_admin", "member"},
    MultiTenant:  true,                     // 账号属于某个租户（学校、公司、商家……）
    PlatformRole: "platform_admin",         // 不属于任何租户的平台管理员，可留空
    TenantLabel:  "学校",                    // 用在提示语里：“学校代码、账号或密码错误”
})

identity.Migrate(db)                        // 先建账号表（tenants / users / refresh_tokens），再跑业务迁移

api := router.Group("/api/v1")
accounts.RegisterRoutes(api)                // 挂载登录相关接口

authed := api.Group("", accounts.Authenticate())
authed.GET("/orders", identity.RequireRole("org_admin"), func(c *gin.Context) {
    p := identity.PrincipalFrom(c)          // p.UserID、p.TenantID、p.Role
    // 业务查询一律带上 p.TenantID，不要信任请求参数里的租户 ID
})
```

单租户项目（账号不属于任何租户，例如面向所有用户的交易市场）：`MultiTenant: false`，不设 `PlatformRole`，登录不需要 `tenant_code`，账号、手机号、邮箱都可以直接登录。业务里的“商家”“店铺成员”等关系放在业务表里，不要塞进 identity。

### 提供的接口

| 接口 | 说明 |
|---|---|
| `POST /auth/login` | `{tenant_code, username, password}` → 访问令牌、刷新令牌、用户信息。平台管理员 `tenant_code` 留空 |
| `POST /auth/refresh` | `{refresh_token}` → 一对新令牌，旧刷新令牌立即作废 |
| `POST /auth/logout` | `{refresh_token}` → 作废该刷新令牌 |
| `POST /auth/password` | 需登录。`{old_password, new_password}`，成功后其他设备需重新登录 |
| `GET /me` | 需登录。当前用户信息 |

### 服务方法（在业务代码里调用）

`accounts.Service()` 使用模块的数据库连接；`accounts.ServiceTx(tx)` 在业务事务里执行（例如“批量建账号并加入班级”要么全成功要么全不生效）。

- 租户：`CreateTenant`、`ListTenants`、`GetTenantByCode`
- 用户：`CreateUser`、`GetUser`、`GetTenantUser`（只查本租户，用于隔离）、`FindUser`、`ListUsers`
- 管理：`SetPassword`（管理员重置）、`SetDisabled`（停用/启用）、`RevokeAllSessions`（踢下线）
- 错误：`ErrNotFound`、`ErrDuplicate`、`ErrInvalidRole`、`ErrTenantNotFound`、`ErrWeakPassword`

业务表可以用外键引用 `tenants(id)` 和 `users(id)`。

### 安全设计

- 密码 bcrypt；最短 8 位。
- 访问令牌默认 15 分钟；刷新令牌默认 30 天，数据库只存 SHA-256 哈希。
- 刷新令牌每次使用都轮换。**已作废的令牌再次出现时，判定为可能被盗，作废该用户全部令牌。**
- 修改密码、重置密码、停用账号都会作废该用户全部刷新令牌。
- 登录失败不区分“租户不存在 / 账号不存在 / 密码错误”，并且做等时比对，防止探测账号。
- 登录按 IP 限流（默认每 6 秒恢复 1 次，最多连续 5 次）。
- 同一租户内账号唯一；平台级账号之间也唯一。

### 短信验证码、自助注册、找回密码

配置了 `SMS` 才会挂载这些接口；不配置时行为和以前完全一样。

```go
accounts, err := identity.New(identity.Config{
    DB:              db,
    JWTSecret:       os.Getenv("JWT_SECRET"),
    Roles:           []identity.Role{"user", "admin"},
    SMS:             aliyunSMS,              // 实现 identity.SMSSender；开发环境用 identity.NewMockSMS()
    CaptchaVerifier: captcha.Verify,         // 发验证码前的人机验证；不设只能用于开发环境
    AllowSignup:     true,                   // 开放自助注册（仅单租户模式）
    SignupRole:      "user",
    SMSPhoneLimiter: phoneLimiter,           // 多实例部署时换成 ratelimit.NewRedis(...)
    SMSIPLimiter:    ipLimiter,
})
```

| 接口 | 说明 |
|---|---|
| `POST /auth/sms/send` | `{phone, purpose, captcha_token}`，`purpose` 为 `login` / `signup` / `reset_password` / `bind_phone` / `delete_account`。不需要发送的情况（例如给未注册号码发找回密码验证码）同样返回 204，不暴露号码是否注册 |
| `POST /auth/sms/login` | `{phone, code}` → 与 `/auth/login` 相同的令牌，外加 `created`。开启 `AllowSignup` 时新手机号自动注册（没有密码） |
| `POST /auth/register` | `{phone, code, password, display_name}`，需开启 `AllowSignup`，成功即登录 |
| `POST /auth/password/reset` | `{phone, code, new_password}`，成功后所有设备需重新登录 |
| `POST /auth/password` | 没有密码的账号（`has_password: false`）可以不填 `old_password`，直接设置 |
| `POST /auth/contact` | 绑定或更换手机号时，可以用发到新号码的验证码（`code`）代替密码 |
| `GET /auth/delete-account` | 能否注销：`{ok, reason}`，`reason` 来自业务的 `DeleteAccountCheck`（例如还有进行中的订单） |
| `POST /auth/delete-account` | `{code}`（发到本人手机号、用途 `delete_account` 的验证码），没有手机号的账号用 `{password}`。账号匿名化保留（订单等记录还引用它）：清空手机号、邮箱、密码，停用并退出所有设备，手机号可以重新注册。业务在 `OnAccountDeleted` 里清理自己的个人信息 |

安全设计：

- 验证码 6 位，默认 5 分钟有效；数据库只存 HMAC（密钥是 JWT 密钥），泄露也无法离线穷举。
- 同一手机号同一用途只有最新一条有效；用过即作废；试错 5 次作废。不同用途的验证码不通用。
- 三层防刷：人机验证、按 IP 和按手机号限流（默认每分钟 1 条）、每个手机号 24 小时最多 10 条（数据库计数，多实例也有效）。
- 自助注册只支持单租户模式（多租户时不知道新账号属于哪个租户），`New` 会拒绝错误的组合。

### 以后可以加的

微信登录：在 `users` 之外加绑定表，登录成功后同样调用内部的 `newTokens` 签发，业务项目无需改动。

## payment：支付模块

基本用法见 `payment/payment.go` 的包注释。这一版新增：

- **业务自定价订单**：`Service().CreateCustomOrder(ctx, payment.CustomOrder{UserID, TenantID, Title, AmountCents, Metadata})`。
  金额由服务端业务代码计算（例如按段位差计价），不经过商品目录，也不提供 HTTP 接口。
  `TenantID` 是订单归属的租户，租户管理接口按它过滤；在交易市场里填卖方商家的租户，而不是买家的。
- **部分退款、多次退款**：`Service().RefundOrder(ctx, payment.RefundRequest{OrderNo, AmountCents, OperatorID, Reason})`，
  `AmountCents` 为 0 表示退还全部剩余金额；管理接口 `POST /admin/pay/orders/:no/refund` 也接受 `amount_cents`。
  订单新增 `refunded_cents`（累计已退）和状态 `partially_refunded`；全部退完才是 `refunded`。
  同一订单同一时间只能有一笔处理中的退款。原来的 `Refund(...)` 保留，等于退还全部剩余金额。

## ratelimit：限流

```go
// 单机
l := ratelimit.New(time.Minute, 10)                 // 每分钟恢复 1 次，最多连续 10 次
// 多实例：所有实例共享计数（需要 Redis 5 及以上）
l := ratelimit.NewRedis(ratelimit.RedisConfig{
    Client: redisClient, Prefix: "rl:sms:ip", Every: time.Minute, Burst: 10,
    FailOpen: false,                                 // Redis 故障时拒绝（默认），适合会花钱的场景
})
ok := l.Allow(key)
```

两种实现都满足 `ratelimit.Limiter` 接口，可以直接传给 `identity.Config` 的各个限流字段。

## storage：前端直传

图片等文件由前端直接传到对象存储，不经过业务服务器：

```go
up, _ := storage.NewOSS(storage.OSSConfig{Bucket: "...", Endpoint: "oss-cn-hangzhou.aliyuncs.com",
    AccessKeyID: os.Getenv("OSS_ACCESS_KEY_ID"), AccessKeySecret: os.Getenv("OSS_ACCESS_KEY_SECRET")})
// 开发环境：up, _ := storage.NewLocalUploader(local, "http://localhost:8080/api/v1", secret); up.RegisterRoutes(api)

key := storage.NewKey(fmt.Sprintf("u/%d/evidence", userID), "image/png", time.Now())
form, err := up.PresignUpload(ctx, storage.UploadPolicy{Key: key, ContentType: "image/png", MaxBytes: 10 << 20})
// 前端：向 form.URL POST multipart 表单，先放 form.Fields 的每个字段，最后放文件字段 "file"；
// 成功后把 form.FileURL 交给业务接口。

storage.OwnedURL(up, submittedURL, fmt.Sprintf("u/%d/evidence", userID)) // 业务接口校验：只接受本人上传的文件
```

OSS 的 Bucket 需要配置跨域（允许 POST），AccessKey 建议用只能往这个 Bucket 写文件的 RAM 子账号。

## 测试

```bash
cd common
go test ./...                                                    # 单元测试
TEST_DATABASE_DSN='root:root@tcp(127.0.0.1:3306)/' go test ./... # 加上账号、支付模块集成测试（MySQL 8，自动建临时库）
TEST_REDIS_ADDR=127.0.0.1:6379 go test ./ratelimit/             # 加上 Redis 限流测试
```

CI（`.github/workflows/ci.yml`）在每次推送时跑 gofmt、go vet 和带 MySQL、Redis 的全部测试。

## 版本

推到独立仓库后按语义化版本打 tag（从 `v0.1.0` 开始），各项目在自己的 `go.mod` 里锁定版本。
有破坏性改动时升次版本号，并在 `CHANGELOG.md` 里写清楚迁移步骤。
