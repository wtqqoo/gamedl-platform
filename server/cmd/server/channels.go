package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"strings"

	"common/identity"
	"common/payment"
	"common/payment/alipay"
	"common/payment/wechatpay"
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
//	ALIPAY_PUBLIC_KEY_FILE        支付宝公钥文件（不是应用公钥）
//	ALIPAY_SANDBOX                设为 1 时连沙箱环境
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
func newPaymentProviders() ([]payment.Provider, error) {
	var out []payment.Provider
	if mch := os.Getenv("WECHATPAY_MCH_ID"); mch != "" {
		key, err := readKeyFile("WECHATPAY_PRIVATE_KEY_FILE")
		if err != nil {
			return nil, err
		}
		pub, err := readKeyFile("WECHATPAY_PUBLIC_KEY_FILE")
		if err != nil {
			return nil, err
		}
		p, err := wechatpay.New(wechatpay.Config{
			MchID: mch, AppID: os.Getenv("WECHATPAY_APP_ID"), AppAppID: os.Getenv("WECHATPAY_APP_APP_ID"),
			CertSerial: os.Getenv("WECHATPAY_CERT_SERIAL"), PrivateKeyPEM: key, APIv3Key: os.Getenv("WECHATPAY_APIV3_KEY"),
			PublicKeyID: os.Getenv("WECHATPAY_PUBLIC_KEY_ID"), PublicKeyPEM: pub,
			NotifyURL: notifyURL(payment.ChannelWechat), ReturnBase: os.Getenv("BUYER_WEB_URL"),
		})
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if appID := os.Getenv("ALIPAY_APP_ID"); appID != "" {
		key, err := readKeyFile("ALIPAY_PRIVATE_KEY_FILE")
		if err != nil {
			return nil, err
		}
		pub, err := readKeyFile("ALIPAY_PUBLIC_KEY_FILE")
		if err != nil {
			return nil, err
		}
		gw := alipay.Gateway
		if os.Getenv("ALIPAY_SANDBOX") == "1" {
			gw = alipay.SandboxGateway
		}
		p, err := alipay.New(alipay.Config{
			AppID: appID, PrivateKeyPEM: key, AlipayPublicKeyPEM: pub, Gateway: gw,
			NotifyURL: notifyURL(payment.ChannelAlipay), ReturnBase: os.Getenv("BUYER_WEB_URL"),
		})
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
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
