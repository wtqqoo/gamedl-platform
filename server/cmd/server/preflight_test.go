package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 上线前自查：配齐了返回 0；缺了的一次全列出来，返回 1；示例域名不算配好。
func TestPreflight(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	dir := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	priv := filepath.Join(dir, "app_private.pem")
	pub := filepath.Join(dir, "alipay_public.pem")
	pubDER, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	os.WriteFile(priv, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600)
	os.WriteFile(pub, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), 0o600)

	good := map[string]string{
		"DEV_MODE": "", "DATABASE_DSN": dsn,
		"JWT_SECRET":     strings.Repeat("s", 32),
		"CREDENTIAL_KEY": strings.Repeat("ab", 32),
		"OSS_BUCKET":     "b", "OSS_ENDPOINT": "oss-cn-hangzhou.aliyuncs.com", "OSS_ACCESS_KEY_ID": "id", "OSS_ACCESS_KEY_SECRET": "secret",
		"ALIYUN_SMS_ACCESS_KEY_ID": "id", "ALIYUN_SMS_ACCESS_KEY_SECRET": "secret", "ALIYUN_SMS_SIGN_NAME": "签名", "ALIYUN_SMS_TEMPLATE_LOGIN": "SMS_1",
		"WECHATPAY_MCH_ID": "", "ALIPAY_APP_ID": "2021000000000000", "ALIPAY_PRIVATE_KEY_FILE": priv, "ALIPAY_PUBLIC_KEY_FILE": pub,
		"ALIPAY_APP_CERT_FILE": "", "ALIPAY_PAYOUT": "", "ALIPAY_PAYOUT_BANK": "",
		"PUBLIC_BASE_URL": "https://m.mygame.cn", "API_PUBLIC_URL": "", "BUYER_WEB_URL": "https://m.mygame.cn",
		"BOOTSTRAP_ADMIN_PHONE": "13900000000", "BOOTSTRAP_ADMIN_PASSWORD": "adminpass1",
		"REDIS_ADDR": "", "ALERT_WEBHOOK": "",
	}
	run := func(over map[string]string) (int, string) {
		for k, v := range good {
			t.Setenv(k, v)
		}
		for k, v := range over {
			t.Setenv(k, v)
		}
		var b bytes.Buffer
		code := preflight(&b)
		return code, b.String()
	}

	code, out := run(nil)
	if code != 0 || !strings.Contains(out, "✓ 支付       支付宝已配置") || !strings.Contains(out, "另有 3 项建议配置") {
		t.Fatalf("good config: %d\n%s", code, out)
	}

	code, out = run(map[string]string{"DEV_MODE": "1", "JWT_SECRET": "short", "OSS_BUCKET": "", "BUYER_WEB_URL": "https://m.example.com",
		"ALIPAY_PUBLIC_KEY_FILE": filepath.Join(dir, "missing.pem")})
	for _, want := range []string{"✗ 开发模式", "✗ 登录密钥", "✗ 图片存储", "✗ 支付", "✗ 买家网页", "有 5 项必须改好"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if code != 1 {
		t.Fatalf("bad config should fail: %d\n%s", code, out)
	}

	// 没填初始管理员、数据库里也没有管理员
	code, out = run(map[string]string{"BOOTSTRAP_ADMIN_PHONE": ""})
	if code != 1 || !strings.Contains(out, "✗ 平台管理员") {
		t.Fatalf("no admin: %d\n%s", code, out)
	}
	// 数据库连不上
	code, out = run(map[string]string{"DATABASE_DSN": "root:x@tcp(127.0.0.1:1)/"})
	if code != 1 || !strings.Contains(out, "✗ 数据库") {
		t.Fatalf("db down: %d\n%s", code, out)
	}
}
