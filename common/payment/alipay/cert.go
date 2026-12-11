package alipay

import (
	"crypto/md5"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"strings"
)

// 公钥证书模式：开放平台下载三个证书文件
//
//	appCertPublicKey_{AppID}.crt   应用公钥证书
//	alipayCertPublicKey_RSA2.crt   支付宝公钥证书
//	alipayRootCert.crt             支付宝根证书
//
// 请求里带上应用证书和根证书的 SN，应答和通知用支付宝公钥证书里的公钥验签。
// 转账到支付宝账户（提现自动打款）只支持这种模式。

func parseCerts(pemText string) []*x509.Certificate {
	var out []*x509.Certificate
	rest := []byte(strings.TrimSpace(pemText))
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return out
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		// 根证书文件里有国密 SM2 证书，Go 解析不了，跳过；算 SN 时本来也不算它
		if c, err := x509.ParseCertificate(block.Bytes); err == nil {
			out = append(out, c)
		}
	}
}

// certSN 是支付宝定义的证书 SN：md5(签发者 DN + 十进制序列号)。
func certSN(c *x509.Certificate) string {
	h := md5.Sum([]byte(c.Issuer.String() + c.SerialNumber.String()))
	return hex.EncodeToString(h[:])
}

// singleCert 解析只有一张证书的文件。
func singleCert(pemText string) (*x509.Certificate, error) {
	certs := parseCerts(pemText)
	if len(certs) == 0 {
		return nil, errors.New("no certificate found")
	}
	return certs[0], nil
}

// rootCertSN 是根证书文件里 RSA 签名的证书 SN 用下划线连起来。
func rootCertSN(pemText string) (string, error) {
	var sns []string
	for _, c := range parseCerts(pemText) {
		if c.SignatureAlgorithm == x509.SHA256WithRSA || c.SignatureAlgorithm == x509.SHA1WithRSA {
			sns = append(sns, certSN(c))
		}
	}
	if len(sns) == 0 {
		return "", errors.New("no RSA certificate found")
	}
	return strings.Join(sns, "_"), nil
}

func certPublicKey(c *x509.Certificate) (*rsa.PublicKey, error) {
	pub, ok := c.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("certificate public key is not RSA")
	}
	return pub, nil
}
