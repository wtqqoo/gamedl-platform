# 更新记录

## v0.1.0（未发布）

第一个独立版本：从普通话项目里拆出来，作为各项目共用的后端基础。

### 新增

- identity：短信验证码登录、自助注册（单租户模式）、忘记密码、用验证码绑定或更换手机号；
  `SMSSender` 渠道接口和开发用 `MockSMS`；人机验证钩子 `CaptchaVerifier`；按 IP、按手机号、每日上限三层防刷。
- identity：单租户模式下也可以用手机号、邮箱登录。
- identity：`User.HasPassword`（JSON `has_password`）、`Service.FindUserByPhone`、`CheckPasswordStrength`。
- ratelimit：`Limiter` 接口和多实例共享的 Redis 令牌桶实现 `NewRedis`；`ratelimit.Allow(nil, key)` 安全写法。
- payment：业务自定价订单 `CreateCustomOrder`，订单可以归属卖方租户。
- payment：部分退款、多次退款 `RefundOrder`；订单新增 `refunded_cents` 和状态 `partially_refunded`。
- storage：前端直传 `Uploader`：阿里云 OSS（PostObject 签名，限定 key、类型和大小）和开发用 `LocalUploader`；
  `NewKey` 生成不可猜的 key，`OwnedURL` 校验前端提交的地址确实是本人上传的。
- payment：`Config.AdminRefundCheck`，业务模块可以挡住管理接口对自己订单的直接退款。
- CI：gofmt、go vet、带 MySQL 8 和 Redis 的全部测试。
- payment/wechatpay：微信支付 APIv3 渠道（微信支付公钥验签），App、H5、Native 扫码、JSAPI，退款和退款查询。
- payment/alipay：支付宝渠道（RSA2 公钥模式），App、手机网站、电脑网站支付，退款和退款查询。
- payment：按端下单 `Service.PayWith` / `PrepayOptions`（场景、用户 IP、站内回跳路径），接口 `POST /pay/orders/:no/pay`
  支持 `scene`、`return_path`；可选接口 `ScenePrepayer`、`RefundQuerier`；`ErrNotifyIgnored`。
- payment：补单 `Service.SyncPending`、异步退款结果查询 `Service.SyncRefunds` 和 `Config.OnRefundFinished`，由业务定时调用。
- payment：下单时告诉渠道支付截止时间（比订单过期早 1 分钟，`ChannelExpireAt`），避免关单后才付款。
- identity：阿里云短信 `NewAliyunSMS`。
- payment：代付接口 `Transferer`（`Transfer` / `QueryTransfer`），用于提现自动打款。
- payment/alipay：公钥证书模式（`AppCertPEM`、`AlipayCertPEM`、`AlipayRootCertPEM`），转账到支付宝账户。
- identity：登录第二步 `Config.SecondFactor`（密码正确后返回 202 和 `mfa_token`，`POST /auth/login/2fa` 用短信验证码换令牌；这类账号不能只用短信登录）；
  敏感操作确认 `POST /auth/sms/send-verify` + `Module.VerifyOwnCode`（验证码只发到本人手机）；验证码用途 `login_2fa`、`verify`。
- identity：`Config.LoginAccountLimiter` 按登录账号限制密码登录次数（默认每 30 秒 1 次、最多连续 10 次），防止换 IP 猜同一个账号。
- payment/alipay：转账到银行卡（对私卡）`Provider.BankCardTransferer()`。
- payment：`Config.OpenID`，`scene=jsapi` 时取用户的 OpenID；没有时接口返回 409 `{"code":"wechat_oauth_required"}`。
- wechatmp：公众号网页授权（snsapi_base）取 OpenID 并按用户保存，接口 `POST /wechat/oauth/url`、`GET /wechat/oauth/callback`，
  `Module.OpenID` 直接用作 `payment.Config.OpenID`；迁移 `wechatmp.Migrate`。
- identity：用户自助注销账号 `GET/POST /auth/delete-account`，业务钩子 `DeleteAccountCheck`、`OnAccountDeleted`；验证码用途 `delete_account`。

### 需要业务项目注意的改动

- **`speecheval` 已移出**（本仓库已删除代码，依赖 `gorilla/websocket` 一并去掉），请把它放回普通话项目（例如 `server/internal/speecheval`），并改掉 import 路径。
- `identity.Config.LoginLimiter` 的类型从 `*ratelimit.Keyed` 改为接口 `ratelimit.Limiter`。原来传 `ratelimit.New(...)` 的代码不用改。
- 迁移会自动执行（`identity.Migrate`、`payment.Migrate`）：
  - identity 000003：新增 `sms_codes` 表；`users.password_hash` 改为可空。
  - payment 000002：`payment_orders.product_id` 可空、`status` 加长到 20、新增 `refunded_cents`（已退款的历史订单会补上全额）。
- payment：订单状态多了 `partially_refunded`，前端或业务里按状态分支的地方要处理它；`product_id` 为 0 表示自定价订单。
- payment：`Provider.Refund` 的约定改为“结果不明时返回处理中、不要返回错误”，由 `SyncRefunds` 查清楚；自己实现渠道时注意。
- identity：已经绑定手机号的账号用新手机号验证码换绑（`POST /auth/contact` 带 `code`）时，还要原手机号的确认验证码
  `verify_code`（`POST /auth/sms/send-verify`）或当前密码，否则返回 400“请先验证原手机号”。改密码、换绑时核对当前密码
  和登录共用按账号的限流（`LoginAccountLimiter`），超了返回 429。
- 全部文件统一为 LF 换行（`.gitattributes` 已配置），Windows 上 git 会自动处理。
