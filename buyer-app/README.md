# buyer-app：买家端

uni-app（Vue 3 + TypeScript）写的买家端，网页和 App 用同一套代码。页面按宽度适配：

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
| 订单详情 | `pages/orders/detail` | 状态、进度时间线和截图，付款、取消、确认完成、申请平台介入 |
| 消息 | `pages/messages/list` | 订单通知，点开跳到对应订单 |
| 我的 | `pages/me/me` | 账号信息，退出登录 |
| 登录 | `pages/login/login` | 验证码登录（没注册自动注册）或密码登录，登录后回到原来的页面 |

## 开发

需要 Node.js 20 以上，后端先按 [server/README.md](../server/README.md) 跑起来（默认 8080 端口）。

```bash
npm ci
npm run dev:h5          # 网页版，http://localhost:5173 ，/api 转发到本机 8080
API_TARGET=http://192.168.1.10:8080 npm run dev:h5   # 后端在别的机器上
npm run type-check      # 类型检查
```

开发模式下验证码打印在后端日志里；付款走模拟渠道，会弹出“模拟支付”确认框。
演示买家账号 13800000003，密码 password123。

App 版本：`npm run dev:app` 或 `npm run build:app` 生成 `dist/build/app`，用 HBuilderX 导入后真机运行或云打包。
打包 App 前要在 `.env` 里填后端完整地址（见 `.env.example`），在 `src/manifest.json` 填 DCloud appid。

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
| `src/components/AppShell.vue` | 页面外壳：电脑端顶部导航，手机和平板的标题栏、底部导航、底部操作栏 |
| `src/App.vue` | 全局样式和颜色、字号变量 |

## 样式规范

中性灰（Radix slate）加一个强调色橙（填充和价格用 #CC4E00，深色底上用 #F76B15），0.5px 细线，
字号只用 12、14、17、28（电脑端 12、14、20、32），系统字体，不用渐变和紫色。
颜色、字号在 `src/App.vue` 里用 CSS 变量定义，页面里只引用变量。

## 还没做

- 真实支付：微信、支付宝的 App 支付，网页端的微信内支付、H5 支付和扫码，要等商户号和后端渠道接入。
- 申诉时上传截图（后端已支持，前端目前只填文字说明）。
- 平台名称、图标、用户协议和隐私政策页面。
