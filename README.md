# gamedl-platform：游戏交易平台

多租户游戏交易大市场：平台开通租户（商家），租户开店、上架游戏，买家在大市场里逛所有店铺下单。
平台统一收款，订单完成后按抽佣比例给商家分账。一期业务是代练，账号买卖、租号、陪玩在数据模型里留了位置。

## 目录

| 路径 | 内容 |
|---|---|
| `server/` | 平台后端（Go + Gin + MySQL），代练、店铺、资金账本、提现、通知、图片直传。说明见 [server/README.md](server/README.md) |
| `buyer-app/` | 买家端（uni-app，Vue 3 + TypeScript），网页和 App 一套代码，按宽度适配手机、平板和电脑。说明见 [buyer-app/README.md](buyer-app/README.md) |
| `console/` | 电脑端后台（React + Ant Design v6）：租户后台和平台后台。说明见 [console/README.md](console/README.md) |
| `common/` | 共用后端基础：登录（identity）、支付（payment）、限流、对象存储、队列。取自 pth-platform 的 `common`，说明见 [common/README.md](common/README.md) |
| `deploy/` | 生产部署：Docker Compose（MySQL、Redis、后端、Caddy 网页和自动 HTTPS）、`.env` 模板、数据库备份脚本。步骤见 [docs/deploy.md](docs/deploy.md) |
| `docs/payment-sms-setup.md` | 接入微信支付、支付宝和阿里云短信要准备什么、怎么配置 |
| `.github/workflows/ci.yml` | CI：`common` 和 `server` 分别跑 gofmt、go vet 和带 MySQL、Redis 的全部测试；`buyer-app` 跑类型检查和网页、App 两种打包；`console` 跑类型检查和打包 |

`server/go.mod` 里 `replace common => ../common`，直接用仓库里的 `common`。

## 快速开始

```bash
cd server
docker compose -f deploy/docker-compose.yml up --build
```

服务在 http://localhost:8080/api/v1 ，接口文档在 http://localhost:8081 。开发模式下短信和支付都是模拟的，
会自动建演示数据，账号见 [server/README.md](server/README.md)。

买家端（需要 Node.js 20 以上）：

```bash
cd buyer-app
npm ci
npm run dev:h5
```

打开 http://localhost:5173 ，接口请求会转发到本机 8080 的后端。

后台：`cd console && npm ci && npm run dev`，打开 http://localhost:5174 。

## 关于 common

`common` 目前是从 pth-platform 复制过来的一份，两边各自修改会慢慢不一致。
计划把它拆成独立仓库，两个项目按版本号引用。拆之前，改 `common` 时请同步到另一边。
本仓库在 `common` 里新增了微信支付（`payment/wechatpay`）、支付宝（`payment/alipay`、含转账打款）、阿里云短信（`identity/sms_aliyun.go`）、
图形验证码（`captcha`）、公众号授权（`wechatmp`）、注销账号和两步验证，pth-platform 需要时可以直接拿过去。
`speecheval`（普通话评测）跟游戏无关，已经从本仓库的 `common` 里删掉，它只留在 pth-platform。

## 原型

买家端、打手端、租户后台和平台后台的界面原型在 Claude 的设计画布里，样式规范：
买家端用中性灰加单一橙色强调色、细线边框、最多 4 种字号，一套页面按宽度适配手机、平板和电脑；
后台按 Ant Design v6 规范。
