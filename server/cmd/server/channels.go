package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"common/identity"
	"common/payment"
	"common/payment/alipay"
	"common/payment/wechatpay"
	"common/wechatmp"

	"gameplatform/internal/ledger"
)

// 支付渠道和短信的环境变量。密钥文件放在服务器上（权限 600），不进代码库。
//
// 微信支付（设置了 WECHATPAY_MCH_ID 就启用）：
//
//	WECHATPAY_MCH_ID              商户号
//	WECHATPAY_APP_ID              公众号或网站应用 AppID，用于 H5 支付和电脑扫码
//	WECHATPAY_APP_APP_ID          移动应用 AppID，用于 App 支付；为空时用 WECHATPAY_APP_ID
//	WECHATPAY_CERT_SERIAL         商户 API 证书序列号
//	WECHATPAY_PRIVATE_KEY_FILE    商户 API 证书私钥 apiclient_key.pem 的路径
//	WECHATPAY_APIV3_KEY           APIv3 密钥（32 个字符）
//	WECHATPAY_PUBLIC_KEY_ID       微信支付公钥 ID（PUB_KEY_ID_ 开头）
//	WECHATPAY_PUBLIC_KEY_FILE     微信支付公钥 pub_key.pem 的路径
//
// 支付宝（设置了 ALIPAY_APP_ID 就启用）：
//
//	ALIPAY_APP_ID                 应用 AppID
//	ALIPAY_PRIVATE_KEY_FILE       应用私钥文件（PEM 或开放平台导出的单行 base64）
//	ALIPAY_SANDBOX                设为 1 时连沙箱环境
//	加签方式二选一：
//	ALIPAY_PUBLIC_KEY_FILE        公钥模式：支付宝公钥文件（不是应用公钥）
//	ALIPAY_APP_CERT_FILE          公钥证书模式：appCertPublicKey_{AppID}.crt
//	ALIPAY_CERT_FILE              公钥证书模式：alipayCertPublicKey_RSA2.crt
//	ALIPAY_ROOT_CERT_FILE         公钥证书模式：alipayRootCert.crt
//	ALIPAY_PAYOUT                 设为 1 时提现到支付宝账户可以自动转账（要证书模式，并签约“转账到支付宝账户”）
//	ALIPAY_PAYOUT_BANK            设为 1 时提现到银行卡可以自动转账（要证书模式，并找支付宝商务开通“转账到银行卡”，只支持个人卡）
//
// 微信内网页支付（JSAPI，设置了 WECHAT_MP_APP_SECRET 就启用）：
//
//	WECHAT_MP_APP_SECRET          公众号（服务号）的 AppSecret，用于网页授权取 OpenID
//	WECHAT_MP_APP_ID              公众号 AppID，默认等于 WECHATPAY_APP_ID（JSAPI 下单用的就是它）
//	公众号后台要把 BUYER_WEB_URL 的域名设为“网页授权域名”
//
// 两个渠道共用：
//
//	API_PUBLIC_URL                后端对外的 https 地址，支付通知发到 {API_PUBLIC_URL}/api/v1/pay/notify/{渠道}；默认 PUBLIC_BASE_URL
//	BUYER_WEB_URL                 买家网页的地址，网页支付完成后跳回这里，例如 https://m.example.com
//
// 阿里云短信（设置了 ALIYUN_SMS_ACCESS_KEY_ID 就启用）：
//
//	ALIYUN_SMS_ACCESS_KEY_ID、ALIYUN_SMS_ACCESS_KEY_SECRET  建议用只有短信权限的 RAM 子账号
//	ALIYUN_SMS_SIGN_NAME          短信签名
//	ALIYUN_SMS_TEMPLATE_LOGIN     登录验证码模板 CODE，模板变量名必须是 code
//	ALIYUN_SMS_TEMPLATE_RESET     可选，找回密码的模板；不填用登录模板

func readKeyFile(env string) (string, error) {
	path := os.Getenv(env)
	if path == "" {
		return "", fmt.Errorf("%s is required", env)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", env, err)
	}
	return string(b), nil
}

func notifyURL(channel string) string {
	base := strings.TrimSuffix(cmp.Or(os.Getenv("API_PUBLIC_URL"), os.Getenv("PUBLIC_BASE_URL")), "/")
	return base + "/api/v1/pay/notify/" + channel
}

// newPaymentProviders 按环境变量创建真实支付渠道，没配置的渠道不启用。
// payouts 是能给提现自动打款的渠道，键是收款方式。
func newPaymentProviders() (out []payment.Provider, payouts map[string]payment.Transferer, err error) {
	payouts = map[string]payment.Transferer{}
	if mch := os.Getenv("WECHATPAY_MCH_ID"); mch != "" {
		key, err := readKeyFile("WECHATPAY_PRIVATE_KEY_FILE")
		if err != nil {
			return nil, nil, err
		}
		pub, err := readKeyFile("WECHATPAY_PUBLIC_KEY_FILE")
		if err != nil {
			return nil, nil, err
		}
		p, err := wechatpay.New(wechatpay.Config{
			MchID: mch, AppID: os.Getenv("WECHATPAY_APP_ID"), AppAppID: os.Getenv("WECHATPAY_APP_APP_ID"),
			CertSerial: os.Getenv("WECHATPAY_CERT_SERIAL"), PrivateKeyPEM: key, APIv3Key: os.Getenv("WECHATPAY_APIV3_KEY"),
			PublicKeyID: os.Getenv("WECHATPAY_PUBLIC_KEY_ID"), PublicKeyPEM: pub,
			NotifyURL: notifyURL(payment.ChannelWechat), ReturnBase: os.Getenv("BUYER_WEB_URL"),
		})
		if err != nil {
			return nil, nil, err
		}
		out = append(out, p)
	}
	if appID := os.Getenv("ALIPAY_APP_ID"); appID != "" {
		key, err := readKeyFile("ALIPAY_PRIVATE_KEY_FILE")
		if err != nil {
			return nil, nil, err
		}
		cfg := alipay.Config{AppID: appID, PrivateKeyPEM: key,
			NotifyURL: notifyURL(payment.ChannelAlipay), ReturnBase: os.Getenv("BUYER_WEB_URL")}
		if os.Getenv("ALIPAY_APP_CERT_FILE") != "" {
			if cfg.AppCertPEM, err = readKeyFile("ALIPAY_APP_CERT_FILE"); err != nil {
				return nil, nil, err
			}
			if cfg.AlipayCertPEM, err = readKeyFile("ALIPAY_CERT_FILE"); err != nil {
				return nil, nil, err
			}
			if cfg.AlipayRootCertPEM, err = readKeyFile("ALIPAY_ROOT_CERT_FILE"); err != nil {
				return nil, nil, err
			}
		} else if cfg.AlipayPublicKeyPEM, err = readKeyFile("ALIPAY_PUBLIC_KEY_FILE"); err != nil {
			return nil, nil, err
		}
		cfg.Gateway = alipay.Gateway
		if os.Getenv("ALIPAY_SANDBOX") == "1" {
			cfg.Gateway = alipay.SandboxGateway
		}
		p, err := alipay.New(cfg)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, p)
		toAccount, toBank := os.Getenv("ALIPAY_PAYOUT") == "1", os.Getenv("ALIPAY_PAYOUT_BANK") == "1"
		if (toAccount || toBank) && !p.CertMode() {
			return nil, nil, errors.New("ALIPAY_PAYOUT / ALIPAY_PAYOUT_BANK need certificate mode: set ALIPAY_APP_CERT_FILE, ALIPAY_CERT_FILE and ALIPAY_ROOT_CERT_FILE")
		}
		if toAccount {
			payouts[ledger.PayeeAlipay] = p
		}
		if toBank {
			payouts[ledger.PayeeBank] = p.BankCardTransferer()
		}
	}
	return out, payouts, nil
}

// newSMS 按环境变量创建短信渠道；没配置时开发模式用模拟短信，否则报错。
func newSMS(dev bool) (identity.SMSSender, error) {
	if id := os.Getenv("ALIYUN_SMS_ACCESS_KEY_ID"); id != "" {
		tpl := map[identity.Purpose]string{identity.PurposeLogin: os.Getenv("ALIYUN_SMS_TEMPLATE_LOGIN")}
		if reset := os.Getenv("ALIYUN_SMS_TEMPLATE_RESET"); reset != "" {
			tpl[identity.PurposeResetPassword] = reset
		}
		return identity.NewAliyunSMS(identity.AliyunSMSConfig{
			AccessKeyID: id, AccessKeySecret: os.Getenv("ALIYUN_SMS_ACCESS_KEY_SECRET"),
			SignName: os.Getenv("ALIYUN_SMS_SIGN_NAME"), Templates: tpl,
		})
	}
	if dev {
		return identity.NewMockSMS(), nil
	}
	return nil, errors.New("SMS is not configured: set ALIYUN_SMS_* (or DEV_MODE=1 for development)")
}

// mockPayout 是开发模式的假打款渠道：立即成功，用来在本地试后台的自动打款按钮。
type mockPayout struct{}

func (mockPayout) Transfer(_ context.Context, t payment.Transfer) (payment.TransferResult, error) {
	return payment.TransferResult{Done: true, ChannelRef: "MOCK-" + t.TransferNo}, nil
}

func (mockPayout) QueryTransfer(_ context.Context, t payment.Transfer) (payment.TransferResult, error) {
	return payment.TransferResult{Done: true, ChannelRef: "MOCK-" + t.TransferNo}, nil
}

// newWechatMP 按环境变量创建公众号网页授权；没配置时返回 nil，微信里打开网页仍提示用浏览器付款。
func newWechatMP(db *sql.DB, accounts *identity.Module) (*wechatmp.Module, error) {
	secret := os.Getenv("WECHAT_MP_APP_SECRET")
	if secret == "" {
		return nil, nil
	}
	return wechatmp.New(wechatmp.Config{
		DB: db, Identity: accounts,
		AppID: cmp.Or(os.Getenv("WECHAT_MP_APP_ID"), os.Getenv("WECHATPAY_APP_ID")), AppSecret: secret,
		PublicBase: os.Getenv("BUYER_WEB_URL"), StateSecret: subkey(os.Getenv("JWT_SECRET"), "wechatmp-state"),
	})
}
