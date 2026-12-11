# console：后台

React 19 + Ant Design v6 写的电脑端后台。现在有租户后台（商家用），平台后台以后放在同一个工程里（`/admin` 路由，深色侧栏）。

## 租户后台页面

路径都在 `/t/{租户 ID}/` 下，一个账号属于多个租户时可以在顶栏切换。

| 页面 | 路径 | 内容 | 需要的角色 |
|---|---|---|---|
| 代练订单 | `orders` | 按状态筛选、搜订单号，详情抽屉里看操作记录和截图；派单给本店打手；协商退款（全额或部分） | 查看：客服；派单、退款：管理员 |
| 代练商品 | `items` | 发布和编辑商品，按段定价（不填的段不接单），上下架 | 管理员 |
| 店铺和游戏 | `shops` | 开店、编辑店铺和营业状态，开通或下架游戏的代练 | 管理员 |
| 打手 | `boosters` | 按手机号添加打手，暂停或恢复 | 管理员 |
| 成员 | `members` | 添加成员、改角色、移除 | 店主 |
| 钱包和提现 | `wallet` | 可提现、冻结中、提现中余额，资金流水，提现记录，申请提现 | 查看：管理员；提现：店主 |

角色由后端校验，前端只是把没权限的按钮藏起来。

## 开发

需要 Node.js 22 以上，后端先按 [server/README.md](../server/README.md) 跑起来。

```bash
npm ci
npm run dev        # http://localhost:5174 ，/api 转发到本机 8080
npm run build      # 类型检查并打包到 dist
```

开发模式的演示店主账号 13800000001，密码 password123。

## 部署

`npm run build` 生成 `dist`，和后端放在同一个域名下（`/api` 转发给后端），找不到的路径返回 `index.html`。
nginx 配置可以参考 `../buyer-app/deploy/nginx.conf`，把 `root` 换成这里的 `dist`。

## 代码结构

| 路径 | 内容 |
|---|---|
| `src/api/client.ts` | 统一请求：带登录令牌，过期时自动刷新一次，失败退出登录 |
| `src/api/index.ts` | 接口和数据类型，字段说明见 `server/docs/openapi.yaml` |
| `src/session.tsx` | 当前用户和所属租户 |
| `src/layouts/TenantLayout.tsx` | 租户后台布局（浅色侧栏），提供 `useTenant()`：租户、我的角色、接口、`can(角色)` |
| `src/pages/tenant/` | 各页面 |
