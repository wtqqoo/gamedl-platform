# buyer-app：买家端和打手端

uni-app（Vue 3 + TypeScript）写的买家端，网页和 App 用同一套代码。打手也用这个 App，登录后在“我的”里进入打手工作台。页面按宽度适配：

| 宽度 | 布局 |
|---|---|
| 小于 768 | 手机：底部导航，下单页底部固定合计和付款按钮 |
| 768 到 1023 | 平板：店铺和订单两列，表单加宽 |
| 1024 以上 | 电脑：顶部导航铺满全宽，店铺四列（1680 以上六列），下单页和订单详情左右两栏，右栏固定 |

## 页面

| 页面 | 路径 | 内容 |
|---|---|---|
| 首页 | `pages/index/index` | 切换游戏，搜店铺，交易保障说明 |
| 店铺 | `pages/shop/shop` | 店铺介绍和代练商品，按游戏筛选 |
| 下单 | `pages/order/create` | 选区服和段位，按段算价，填游戏账号，提交后直接付款 |
| 我的订单 | `pages/orders/list` | 按状态筛选，待付款和待验收可以直接操作 |
| 订单详情 | `pages/orders/detail` | 状态、进度时间线和截图，付款、取消、确认完成、申请平台介入（填说明，可附截图） |
| 消息 | `pages/messages/list` | 订单通知，点开跳到对应订单 |
| 我的 | `pages/me/me` | 账号信息，用户协议和隐私政策，注销账号，退出登录；打手账号多一个“打手工作台”入口 |
| 打手工作台 | `pages/booster/index` | 接单池、进行中、待验收、已结束，接单 |
| 代练任务 | `pages/booster/task` | 查看买家账号（每次查看都记录）、上报进度、提交验收，都要上传截图 |
| 登录 | `pages/login/login` | 验证码登录（没注册自动注册）或密码登录，须勾选同意协议（默认不勾选，没勾时弹窗确认），登录后回到原来的页面 |
| 协议 | `pages/legal/legal?doc=terms` 或 `doc=privacy` | 用户协议、隐私政策 |
| 注销账号 | `pages/account/delete` | 先检查能不能注销（有进行中的订单、是店主时显示原因），再用发到本人手机号的验证码确认 |

## 开发

需要 Node.js 20 以上，后端先按 [server/README.md](../server/README.md) 跑起来（默认 8080 端口）。

```bash
npm ci
npm run dev:h5          # 网页版，http://localhost:5173 ，/api 转发到本机 8080
API_TARGET=http://192.168.1.10:8080 npm run dev:h5   # 后端在别的机器上
npm run type-check      # 类型检查
```

开发模式下验证码打印在后端日志里；付款走模拟渠道，会弹出“模拟支付”确认框。
演示账号密码都是 password123：买家 13800000003，打手 13800000002。

上传截图在开发环境存在后端本地目录。网页版要让上传也走代理，启动后端时加 `PUBLIC_BASE_URL=http://localhost:5173`
（后端用它拼上传地址和图片地址）；线上用阿里云 OSS，需要在 Bucket 上允许跨域 POST。

App 版本：`npm run dev:app` 或 `npm run build:app` 生成 `dist/build/app`，用 HBuilderX 导入后真机运行或云打包。
打包 App 前要在 `.env` 里填后端完整地址（见 `.env.example`），在 `src/manifest.json` 填 DCloud appid。

Android 首次启动会弹出“用户协议和隐私政策”（`src/androidPrivacy.json`，应用商店上架要求），不同意就退出。
弹窗里的两个链接打开安装包内的 `static/legal/*.html`，由 `legal-pages.ts` 在打包 App 时用 `src/legal.ts` 生成，
不需要网络。隐私政策有重大变化时把 `androidPrivacy.json` 的 `version` 加 1，老用户会重新确认。

## 部署网页版

`npm run build:h5` 生成 `dist/build/h5`，和后端放在同一个域名下（`/api` 转发给后端），
路由是 history 模式，需要把找不到的路径都返回 `index.html`。示例配置见 `deploy/nginx.conf`。

## 代码结构

| 路径 | 内容 |
|---|---|
| `src/config.ts` | 平台名称（还没定，现在是占位名）和接口地址 |
| `src/api/index.ts` | 用到的后端接口和数据类型，字段说明见 `server/docs/openapi.yaml` |
| `src/utils/request.ts` | 统一请求：带登录令牌，过期时自动刷新一次（同一时间只刷新一次），失败退出登录 |
| `src/utils/pay.ts` | 付款：按端选择支付方式。目前后端只有模拟渠道，接入微信、支付宝后在这里补拉起方式 |
| `src/utils/upload.ts` | 选图和直传：先向后端要上传表单，再把文件直接传到对象存储 |
| `src/components/AppShell.vue` | 页面外壳：电脑端顶部导航，手机和平板的标题栏、底部导航、底部操作栏 |
| `src/App.vue` | 全局样式和颜色、字号变量 |
| `src/legal.ts` | 用户协议和隐私政策正文（草稿，法务审定后把 `LEGAL_DRAFT` 改为 false） |
| `src/brand.ts` | 平台名称（改名时还要改 `manifest.json` 和 `androidPrivacy.json`） |

## 样式规范

中性灰（Radix slate）加一个强调色橙（填充和价格用 #CC4E00，深色底上用 #F76B15），0.5px 细线，
字号只用 12、14、17、28（电脑端 12、14、20、32），系统字体，不用渐变和紫色。
颜色、字号在 `src/App.vue` 里用 CSS 变量定义，页面里只引用变量。

## 还没做

- 真实支付代码已接好（App 支付、手机网页跳转支付、电脑端微信扫码和支付宝网页支付，见 `src/utils/pay.ts`），等商户号；
  微信里打开的网页暂时提示用浏览器打开。配置见 `../docs/payment-sms-setup.md`。
- 平台名称、图标、运营主体和客服联系方式。
- 用户协议和隐私政策目前是草稿，需要法务审定。
