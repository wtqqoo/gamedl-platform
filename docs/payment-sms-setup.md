# 接入微信支付、支付宝和阿里云短信

代码已经写好，拿到商户号和密钥后只需要在后台和服务器上配置，不用改代码。环境变量的完整说明在
`server/cmd/server/channels.go` 顶部。

## 需要准备的东西

| 渠道 | 在哪里申请 | 拿到后填什么 |
|---|---|---|
| 微信支付 | 微信支付商户平台（需要营业执照） | `WECHATPAY_*` |
| 微信 App 支付 | 微信开放平台，创建移动应用并关联商户号 | `WECHATPAY_APP_APP_ID`，App 打包时填 manifest |
| 微信 H5 支付、扫码 | 商户平台开通产品，AppID 用已关联的公众号 | `WECHATPAY_APP_ID` |
| 支付宝 | 支付宝开放平台，创建应用，签约 App 支付、手机网站支付、电脑网站支付 | `ALIPAY_*` |
| 阿里云短信 | 阿里云短信服务，申请签名和验证码模板 | `ALIYUN_SMS_*` |

## 微信支付

1. 商户平台 > 账户中心 > API 安全：申请 API 证书（得到 `apiclient_key.pem` 和证书序列号），设置 APIv3 密钥，
   下载微信支付公钥（得到 `pub_key.pem` 和公钥 ID）。
2. 产品中心开通 App 支付、H5 支付、Native 支付。H5 支付要填买家网页的域名（和 `BUYER_WEB_URL` 一致）。
3. 服务器上：

   ```bash
   WECHATPAY_MCH_ID=1900000001
   WECHATPAY_APP_ID=wx公众号AppID
   WECHATPAY_APP_APP_ID=wx移动应用AppID
   WECHATPAY_CERT_SERIAL=证书序列号
   WECHATPAY_PRIVATE_KEY_FILE=/etc/gamedl/wechat/apiclient_key.pem
   WECHATPAY_APIV3_KEY=32位APIv3密钥
   WECHATPAY_PUBLIC_KEY_ID=PUB_KEY_ID_...
   WECHATPAY_PUBLIC_KEY_FILE=/etc/gamedl/wechat/pub_key.pem
   ```

## 支付宝

1. 开放平台创建应用，接口加签方式选“公钥”，用支付宝密钥工具生成应用私钥和应用公钥，上传应用公钥后得到支付宝公钥。
2. 服务器上：

   ```bash
   ALIPAY_APP_ID=2021...
   ALIPAY_PRIVATE_KEY_FILE=/etc/gamedl/alipay/app_private_key.txt
   ALIPAY_PUBLIC_KEY_FILE=/etc/gamedl/alipay/alipay_public_key.txt
   # ALIPAY_SANDBOX=1   先用沙箱联调
   ```

## 两个渠道共用

```bash
API_PUBLIC_URL=https://api.example.com     # 支付通知发到 /api/v1/pay/notify/wechat 和 /alipay，必须是 https
BUYER_WEB_URL=https://m.example.com        # 网页付完跳回这里的订单详情
```

后端每分钟会向渠道补查一次：支付通知丢了也能到账，微信退款这种先受理后出结果的，查到结果后自动写回代练订单和账本。
退款失败时订单回到退款前的状态，平台可以重新发起。

## 各端怎么付

| 端 | 微信 | 支付宝 |
|---|---|---|
| App | App 支付 | App 支付 |
| 手机浏览器 | H5 支付，付完回到订单详情 | 手机网站支付 |
| 电脑浏览器 | 弹出二维码，微信扫码 | 跳转电脑网站支付 |
| 微信里打开的网页 | 暂不支持（需要公众号网页授权），提示用浏览器打开 | 微信里打不开支付宝 |

App 打包前，在 HBuilderX 的 manifest.json > App 模块配置里勾选 Payment，填微信移动应用 AppID 和 iOS 通用链接。

## 阿里云短信

1. 申请短信签名（例如平台名称）和验证码模板，模板里的变量名必须是 `code`，例如“您的验证码为 ${code}，5 分钟内有效”。
2. 建一个只授权 `AliyunDysmsFullAccess` 的 RAM 子账号，用它的 AccessKey：

   ```bash
   ALIYUN_SMS_ACCESS_KEY_ID=...
   ALIYUN_SMS_ACCESS_KEY_SECRET=...
   ALIYUN_SMS_SIGN_NAME=代练市场
   ALIYUN_SMS_TEMPLATE_LOGIN=SMS_123456789
   ```

发短信前要先输入图形验证码（自建，不需要第三方账号），再加上按手机号、IP 和每日次数的限流。
以后被专门刷的话，可以换成阿里云验证码的滑块，只要替换后端的 `CaptchaVerifier`。

## 还没做

- 微信内网页支付（JSAPI）：需要公众号和网页授权取 OpenID。
- 商家提现目前是平台人工打款后在后台登记，没有接企业付款到银行卡或零钱。
