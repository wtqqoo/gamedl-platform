# server：游戏交易平台后端

多租户游戏交易大市场：平台开通租户（商家），租户开店、上架游戏，买家在大市场里逛所有店铺。
一期业务是代练；账号买卖、租号、陪玩在数据模型里留了位置。

登录、支付、限流都来自 [common](../common)（取自 pth-platform 的 common），`server` 只放平台自己的业务。

## 目录

| 路径 | 内容 |
|---|---|
| `cmd/server` | HTTP 服务入口，环境变量见 `main.go` 顶部注释；`seed.go` 是开发用演示数据 |
| `docs/openapi.yaml` | 接口文档（OpenAPI 3），测试保证和实际路由一致 |
| `deploy/` | Dockerfile 和本地一键运行的 Docker Compose |
| `internal/market` | 租户、租户成员、打手、游戏字典、店铺、店铺游戏，以及平台后台 / 租户后台 / 买家端接口 |
| `internal/ledger` | 资金账本：复式记账、租户钱包（冻结中 / 可提现 / 提现中）、提现审核、总账核对 |
| `internal/media` | 图片直传凭证（`POST /uploads`），校验业务接口里的图片是本人上传的 |
| `internal/notify` | 站内通知：业务在自己的事务里发，用户查看、标记已读 |
| `internal/boost` | 代练：商品（按段位分段定价）、报价、下单、支付回调、订单流转（接单到验收、申诉、退款）、超时自动处理 |

## 关键设计

- **账号**：identity 用单租户模式，所有用户都是平台级账号，手机号验证码登录即注册。
- **租户**：就是 identity 的 `tenants` 行（支付订单的 `tenant_id` 外键指向它），`tenant_profiles` 补充状态和抽佣。
- **租户内身份**：`tenant_members`（owner / admin / staff），由 `market.RequireTenantRole` 校验；一个人可以在多个租户里有不同身份。
  非成员访问租户后台一律 404。平台管理员可以进任何租户后台。
- **打手**：`boosters` 单独建表，`tenant_id` 有值表示挂靠租户，为空表示平台公共打手（一期不开放）。一个用户最多一个打手身份。
- **游戏字典**：平台统一维护（含区服、段位，段位从低到高，代练计价用），店铺只引用并自定义展示名、封面、排序和开通的业务。
- **大市场可见性**：店铺营业且租户未被暂停才对买家可见。
- **抽佣**：平台默认 5%（`market.Config.DefaultCommissionBps`），每个租户可以单独设置。

- **代练计价**：店铺给每一段单独定价（`step_prices` 以段位名为键，平台调整段位表不会错位），
  订单金额 = 起始段位到目标段位之间每段价格之和，全部在服务端计算。
- **代练下单**：`payment.CreateCustomOrder` 建一笔归属卖方租户的支付订单，同时建“待支付”的代练订单；
  价格、段位、抽佣比例、承诺时长都存成快照。支付成功时 `boost.OnPaid` 在支付事务里把代练订单改为“待接单”。
- **游戏账号**：AES-256-GCM 加密存储（密钥 `CREDENTIAL_KEY`，订单号作为附加数据）。只有接单的打手在进行中能查看，
  每次查看都记一条操作记录；订单完成或退款后删除。
- **订单流转**：待接单 →（打手接单 / 租户派单）进行中 →（交付，至少一张截图）待验收 →（买家确认 / 超时自动确认）已完成。
  进行中和待验收时买家可以申诉，由平台裁定：判给商家、部分退款或全额退款。待接单时买家可以直接取消。
  租户可以在完成前协商退款；部分退款后订单按完成处理。每一步都写 `boost_events`，前端可以直接展示时间线。
- **退款**：先把订单改为“退款中”防止并发接单或验收，再调支付退款，成功后结束订单，失败就恢复原状态。
- **超时**：付款后 24 小时没人接单自动全额退款，交付后 72 小时买家不确认自动验收（`boost.Config` 可调）。
  服务每分钟扫一次，更新都带状态条件，多实例同时跑也不会重复处理。超过承诺时长的订单在接口里标 `overdue`。

- **资金**：平台统一收款，钱在账本里流转（`internal/ledger`，复式记账，全部账户相加永远为 0）：
  付款进租户“冻结中”；退款从冻结中扣；订单完成时扣掉退款后的实收按下单时的抽佣快照分账，
  商家所得进“可提现”，抽佣进平台收入（四舍五入到分）。记账和订单状态在同一个事务里，每种操作只记一次。
  平台的支付后台不能直接退代练订单（`payment.Config.AdminRefundCheck`），必须走代练的退款或裁定。
- **提现**：店主申请（单笔最低 100 元，`ledger.Config.MinWithdrawCents`），钱从可提现转到提现中；
  收款方式是支付宝的可以由支付宝自动转账（`ledger.Config.Payouts`，状态多一个“打款中”，结果不明时定时查询，
  不会重复打款）；银行卡由平台财务人工转账后填流水号。驳回则退回可提现。`GET /admin/ledger/summary` 随时核对总账。

- **图片**：前端直传对象存储（线上阿里云 OSS，开发环境存本地目录，前端代码不用区分）。key 带上传人和用途，
  代练截图只接受本人上传的，外站地址和别人的图都会被拒绝。
- **通知**：订单和提现的关键节点给相关的人发站内通知（和业务状态在同一个事务里）。以后接短信、
  小程序订阅消息、App 推送时在 `notify.Config.Push` 里投递异步任务。

接口文档见 `docs/openapi.yaml`（本地运行时 http://localhost:8081 可以直接浏览），也可以看各模块 `RegisterRoutes` 的注释。

## 本地运行

### 一键运行（推荐，需要 Docker）

在 `server` 目录下运行（构建时用仓库根目录作为上下文，会带上 `common`）：

```bash
cd server
docker compose -f deploy/docker-compose.yml up --build
```

- 服务：http://localhost:8080/api/v1 ，接口文档：http://localhost:8081 ，MySQL 映射在 3307 端口。
- 开发模式：模拟短信（验证码打在服务日志里）、模拟支付（`POST /pay/mock/{no}/confirm`）、图片存在本地卷。
- 自动建演示数据（密码都是 `password123`）：店主 13800000001、打手 13800000002、买家 13800000003，
  店铺 `xingyao`（王者荣耀代练）；平台管理员 13900000000 / `adminpass1`。
- 清空数据：`docker compose -f deploy/docker-compose.yml down -v`。

### 直接运行

在 `server` 目录下运行（`go.mod` 里 `replace common => ../common`，指向仓库里的 `common`）：

```bash
DATABASE_DSN='root:root@tcp(127.0.0.1:3306)/gameplatform' \
JWT_SECRET=0123456789abcdef0123456789abcdef \
CREDENTIAL_KEY=$(openssl rand -hex 32) \
DEV_MODE=1 DEV_SEED=1 \
BOOTSTRAP_ADMIN_PHONE=13900000000 BOOTSTRAP_ADMIN_PASSWORD=adminpass1 \
go run ./cmd/server
```

`DEV_MODE=1` 启用模拟短信（验证码打印在日志里）和模拟支付。不设时服务会拒绝启动，直到接入真实短信渠道。

## 测试

```bash
TEST_DATABASE_DSN='root:root@tcp(127.0.0.1:3306)/' go test ./...
```

浏览器端到端测试（买家下单到店主提现到账的主流程）见 `../e2e/README.md`。

## 下一步

1. ~~代练商品和下单~~（已完成）
2. ~~代练订单流转：接单、交付、验收、申诉、退款、超时处理~~（已完成）
3. ~~账本和分账：资金冻结、按抽佣快照分账、提现~~（已完成）
4. ~~前端开工前的补齐：图片直传、站内通知、接口文档、一键运行~~（已完成）
5. ~~前端：买家端和打手端（`../buyer-app`），租户后台和平台后台（`../console`）~~（第一版已完成）
6. ~~接入真实短信和支付渠道~~（代码已完成，配置方法见 `../docs/payment-sms-setup.md`，等商户号）
7. ~~人机验证~~（图形验证码，`common/captcha`）、~~生产部署配置~~（`../deploy`，见 `../docs/deploy.md`）
8. ~~微信内网页支付（JSAPI）、提现自动打款到银行卡~~（已完成，配置见 `../docs/payment-sms-setup.md`）
