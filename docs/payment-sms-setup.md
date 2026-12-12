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
| 微信里打开网页也能付（可选） | 微信公众平台的服务号（已认证、和商户号关联），设置网页授权域名 | `WECHAT_MP_APP_SECRET` |
| 支付宝提现打款（可选） | 同一个应用再签约“转账到支付宝账户” | `ALIPAY_PAYOUT=1` |
| 提现打到银行卡（可选） | 找支付宝商务开通“转账到银行卡”（要企业支付宝） | `ALIPAY_PAYOUT_BANK=1` |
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
   WECHATPAY_PRIVATE_KEY_FILE=/keys/wechat/apiclient_key.pem
   WECHATPAY_APIV3_KEY=32位APIv3密钥
   WECHATPAY_PUBLIC_KEY_ID=PUB_KEY_ID_...
   WECHATPAY_PUBLIC_KEY_FILE=/keys/wechat/pub_key.pem
   ```

### 微信里打开网页也能付款（JSAPI）

不配的话，在微信里打开买家网页点付款，会提示用浏览器打开。要在微信里直接付：

1. 微信支付商户号关联一个**已认证的服务号**，`WECHATPAY_APP_ID` 就填这个服务号的 AppID；商户平台开通 JSAPI 支付，
   “JSAPI 支付授权目录”填买家网页的域名（和 `BUYER_WEB_URL` 一致，例如 `https://m.example.com/`）。
2. 微信公众平台 > 设置与开发 > 公众号设置 > 功能设置：“网页授权域名”填买家网页的域名，按提示下载
   `MP_verify_xxx.txt` 放到服务器的 `deploy/wechat/` 目录（Caddy 会在域名根路径下提供它）。
3. 公众平台 > 设置与开发 > 基本配置里拿到 AppSecret，服务器上：

   ```bash
   WECHAT_MP_APP_SECRET=公众号AppSecret
   # WECHAT_MP_APP_ID=  默认等于 WECHATPAY_APP_ID，一般不用填
   ```

买家第一次在微信里付款时会跳一下微信授权（静默授权，不弹确认框），回来自动接着拉起支付；以后不用再授权。

## 支付宝

接口加签方式有两种，**建议直接选“公钥证书”**：支付宝规定转账接口只能用证书模式，
选了“公钥”以后想开提现自动打款还得改加签方式。

**公钥证书（推荐）**

1. 用支付宝密钥工具生成应用私钥和 CSR，开放平台上传 CSR 后下载三个证书：
   `appCertPublicKey_{AppID}.crt`、`alipayCertPublicKey_RSA2.crt`、`alipayRootCert.crt`。
2. 服务器上：

   ```bash
   ALIPAY_APP_ID=2021...
   ALIPAY_PRIVATE_KEY_FILE=/keys/alipay/app_private_key.txt
   ALIPAY_APP_CERT_FILE=/keys/alipay/appCertPublicKey.crt
   ALIPAY_CERT_FILE=/keys/alipay/alipayCertPublicKey_RSA2.crt
   ALIPAY_ROOT_CERT_FILE=/keys/alipay/alipayRootCert.crt
   ALIPAY_PAYOUT=1       # 签约了“转账到支付宝账户”才打开
   ALIPAY_PAYOUT_BANK=1  # 开通了“转账到银行卡”才打开
   # ALIPAY_SANDBOX=1   先用沙箱联调
   ```

支付宝公钥证书有有效期，到期前支付宝会换新证书。后端发现应答用的证书和配置的不一致时会报错
“download the new alipay public key cert”，这时去开放平台下载新的 `alipayCertPublicKey_RSA2.crt` 替换后重启。

**公钥**

1. 用支付宝密钥工具生成应用私钥和应用公钥，上传应用公钥后得到支付宝公钥。
2. 服务器上：

   ```bash
   ALIPAY_APP_ID=2021...
   ALIPAY_PRIVATE_KEY_FILE=/keys/alipay/app_private_key.txt
   ALIPAY_PUBLIC_KEY_FILE=/keys/alipay/alipay_public_key.txt
   ```

### 提现自动打款

开了 `ALIPAY_PAYOUT=1` 后，平台后台的提现审核里，收款方式是支付宝的提现会多一个“支付宝自动打款”按钮，
点了直接从平台的支付宝账户余额转给商家（买家用支付宝付的钱就结算在这个账户里）。
开了 `ALIPAY_PAYOUT_BANK=1` 后，收款方式是银行卡的提现也有这个按钮，从支付宝余额转到对方的银行卡。

- 支付宝会核对收款人姓名，对不上、账户异常、余额不够时明确拒绝：提现回到待处理，页面上显示原因，可以重试、人工打款或驳回。
- 网络超时这类结果不明的情况，提现停在“打款中”，后端每分钟按同一个单号向支付宝查询，不会重复打款。
- 转到银行卡只支持个人卡（对私），户名要和开户名一致；公司账户还是人工转账后填流水号。
  银行卡转账到账后银行还可能退票，钱会退回平台的支付宝账户，这种情况后台不会自动改回，看到支付宝的退票通知要人工处理。
- 没开通的收款方式还是人工转账后填流水号。
- 支付宝对单笔和单日转账有限额，以签约页面为准。
- 微信支付收的钱在微信商户号里，不会自动用来打款。需要时在商户平台提现到公司银行账户，再给支付宝账户充值。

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
| 微信里打开的网页 | 公众号网页支付（配了 `WECHAT_MP_APP_SECRET`，没配时提示用浏览器打开） | 微信里打不开支付宝 |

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
平台管理员登录的第二步和店主申请提现的确认也用短信验证码，默认和登录共用同一个模板，不用另外申请。
以后被专门刷的话，可以换成阿里云验证码的滑块，只要替换后端的 `CaptchaVerifier`。

## 没有做的

- 提现打到微信零钱：微信新版“商家转账”要求收款人在微信里点“确认收款”，还要按转账场景单独申请、单笔额度有限，
  面向的是给普通用户发小额款项，不适合商家提现。商家提现用支付宝账户或银行卡即可。
