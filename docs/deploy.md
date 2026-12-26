# 生产部署

一台云服务器就能跑起来：MySQL、Redis、后端、网页都在 Docker 里，Caddy 负责 HTTPS 证书和转发。
配置文件在 `deploy/`。

## 上线前要准备

| 事项 | 说明 |
|---|---|
| 云服务器 | 2 核 4G 起步，Ubuntu 22.04 或 24.04，装好 Docker。国内服务器拉不动 Docker Hub 镜像，要在 Docker 里配置镜像加速（阿里云容器镜像服务里有专属加速地址），并在 `.env` 里打开 `GOPROXY`、`NPM_REGISTRY` 两行 |
| 域名和备案 | 两个子域名，例如 `m.example.com`（买家网页和接口）、`admin.example.com`（后台）。服务器在国内的话，域名要先完成 ICP 备案 |
| 阿里云 OSS | 存截图和店铺图片。建 Bucket（读写权限选“公共读”），在“跨域设置”里允许两个网页域名、方法 POST、允许头 `*` |
| 阿里云短信 | 签名和验证码模板，见 [payment-sms-setup.md](payment-sms-setup.md) |
| 支付 | 微信支付或支付宝至少一个，见 [payment-sms-setup.md](payment-sms-setup.md) |

## 第一次部署

```bash
git clone https://github.com/wtqqoo/gamedl-platform.git
cd gamedl-platform/deploy
cp .env.example .env
chmod 600 .env
# 编辑 .env：域名、数据库密码、JWT_SECRET、CREDENTIAL_KEY、OSS、短信、支付
#   随机值用 openssl rand -hex 32 生成；CREDENTIAL_KEY 正好是它的输出
mkdir -p keys/wechat keys/alipay   # 放支付证书和密钥文件
# 后端容器以 uid 65532 运行，密钥文件要归它所有且只有它能读
sudo chown -R 65532:65532 keys && sudo chmod -R u=rwX,go= keys
docker compose up -d --build
docker compose logs -f server      # 看到 listening 就是起来了
```

域名解析到服务器、安全组放开 80 和 443 端口后，Caddy 会自动申请 HTTPS 证书。然后：

- 买家网页：`https://m.example.com`
- 后台：`https://admin.example.com`，用 `.env` 里 `BOOTSTRAP_ADMIN_PHONE` 和密码登录，再输入发到这个手机的短信验证码（平台管理员要两步验证，所以短信要先配好），进平台后台开商家、加游戏。

## 必须保管好的东西

- **`CREDENTIAL_KEY`**：加密买家游戏账号的密钥。丢了或改了，已保存的游戏账号都解不开。把 `.env` 备份到安全的地方（例如密码管理器）。
- **数据库**：`deploy/backup.sh` 每天导出一份，保留 14 天。加到 crontab，并把 `deploy/backups` 同步到 OSS 等异地存储：

  ```bash
  0 4 * * * cd /path/to/gamedl-platform/deploy && ./backup.sh >> backups/backup.log 2>&1
  ```

  备份失败（数据库没起来、磁盘满了、导出中断）时不会留下半截文件，并且会往 `ALERT_WEBHOOK` 的告警群发一条“数据库备份失败”。

  恢复用 `deploy/restore.sh`：

  ```bash
  # 演练：恢复到临时库，对比几张关键表的行数，再删掉临时库，线上不受影响。建议每月做一次
  ./restore.sh backups/gameplatform-20270101-040000.sql.gz
  # 真的恢复：先自动备份当前库，停后端，导入，再启动后端（会让你输入 yes 确认）
  ./restore.sh --live backups/gameplatform-20270101-040000.sql.gz
  ```

## 健康检查和告警

- 后端有 `GET /healthz`（只在容器内网，Caddy 不对外转发），数据库和 Redis 都连得上才返回 200。docker compose 用它判断后端是否正常，`docker compose ps` 里能看到 healthy。
- 后端每 5 分钟自查一次，发现下面的问题就推送到群机器人，问题解决后再发一条“已恢复”；一直没解决的每 6 小时提醒一次：

  | 告警 | 说明 |
  |---|---|
  | 总账不平衡 | 所有账户合计不为 0，先暂停打款再排查 |
  | 提现打款超过 1 小时没结果 | 到支付宝商家后台核对转账状态 |
  | 提现申请超过 24 小时没审核 | |
  | 退款处理超过 2 小时没结果、退款失败 | 失败的订单已恢复原状态，需要重新发起退款 |
  | 申诉超过 24 小时没裁定 | |
  | 接口报错 | 5 分钟内 5xx 达到 `ALERT_5XX_THRESHOLD` 次（默认 10），看后端日志 |

- 配置：在 `.env` 里填 `ALERT_WEBHOOK`，支持企业微信、钉钉、飞书的群机器人（在群设置里添加“自定义机器人”拿到 Webhook 地址）。
  钉钉和飞书机器人的安全设置选“自定义关键词”，填 **告警**。没配时告警只写在后端日志里（`docker compose logs server | grep "ops alert"`）。
- 告警状态记在后端进程里，后端重启后仍存在的问题会再报一次。
- 商家自己的订单提醒（新订单、申诉、退款、完成）不用在这里配：店主在商家后台“消息提醒”页填自己群的机器人地址。服务器要能访问 `qyapi.weixin.qq.com`、`oapi.dingtalk.com`、`open.feishu.cn`（出站 HTTPS）。发送失败的消息会重试 5 次，后端日志里搜 `tenantpush`。

## 更新版本

```bash
cd gamedl-platform && git pull
cd deploy && docker compose up -d --build
```

数据库表结构的升级在后端启动时自动执行。

## App

App 用买家域名的接口：打包前在 `buyer-app/.env` 里设 `VITE_API_BASE=https://m.example.com/api/v1`，
然后在 HBuilderX 里云打包。微信支付需要在 manifest 里勾选 Payment 模块并填移动应用 AppID。

## 以后用户多了

- 数据库换成阿里云 RDS MySQL 8（自带备份），把 `docker-compose.yml` 里的 mysql 服务去掉，`DATABASE_DSN` 写 RDS 地址。
- 后端可以开多个实例，登录限流、图形验证码都存在 Redis 里，多实例共享。
