# 端到端测试

用浏览器把主流程完整跑一遍：买家登录、下单、模拟付款 → 打手接单、查看账号、上传截图交付 → 买家确认完成 →
店主在商家后台申请提现（短信验证码确认）→ 平台管理员用密码加短信两步登录 → 支付宝自动打款（开发模式是模拟打款）→ 店主看到已到账。

开发模式下短信是模拟的，测试通过后端的 `GET /api/v1/dev/sms/last` 读验证码（只在 `DEV_MODE=1` 时存在）。

CI 每次推送都会跑（`.github/workflows/ci.yml` 的 e2e）。本地运行：

```bash
service mysql start                 # 需要本机 MySQL，root 密码默认 root（E2E_MYSQL_ROOT_PASSWORD 可改）
cd e2e && npm ci && npx playwright test
```

测试会自己启动后端（新建空库 `gameplatform_e2e`，开发模式加演示数据）、买家网页（5173）和后台（5174）；
本地已经开着的服务会直接复用。失败时截图和录屏在 `test-results/`，用 `npx playwright show-trace` 打开。
