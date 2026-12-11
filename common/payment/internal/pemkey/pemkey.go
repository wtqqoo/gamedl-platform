// Package pemkey 读取支付渠道用的 RSA 密钥。支持带 PEM 头的文本，也支持支付宝开放平台导出的
// 不带头尾的 base64 单行密钥。
package pemkey

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"strings"
)

func der(text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if b, _ := pem.Decode([]byte(text)); b != nil {
		return b.Bytes, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		return nil, errors.New("pemkey: not PEM or base64")
	}
	return raw, nil
}

// PrivateKey 读取 PKCS#8 或 PKCS#1 格式的 RSA 私钥。
func PrivateKey(text string) (*rsa.PrivateKey, error) {
	b, err := der(text)
	if err != nil {
		return nil, err
	}
	if k, err := x509.ParsePKCS8PrivateKey(b); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("pemkey: not an RSA private key")
	}
	if k, err := x509.ParsePKCS1PrivateKey(b); err == nil {
		return k, nil
	}
	return nil, errors.New("pemkey: cannot parse private key")
}

// PublicKey 读取 PKIX 或 PKCS#1 格式的 RSA 公钥。
func PublicKey(text string) (*rsa.PublicKey, error) {
	b, err := der(text)
	if err != nil {
		return nil, err
	}
	if k, err := x509.ParsePKIXPublicKey(b); err == nil {
		if rk, ok := k.(*rsa.PublicKey); ok {
			return rk, nil
		}
		return nil, errors.New("pemkey: not an RSA public key")
	}
	if k, err := x509.ParsePKCS1PublicKey(b); err == nil {
		return k, nil
	}
	return nil, errors.New("pemkey: cannot parse public key")
}
