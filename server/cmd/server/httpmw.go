package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/ops"
)

// 默认只信任本机和内网地址转发来的 X-Forwarded-For：部署时后端在 Caddy 后面，
// 直接连到后端的请求伪造这个头也改不了限流用的客户端 IP。
var defaultTrustedProxies = []string{"127.0.0.1/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}

// trustedProxies 读 TRUSTED_PROXIES（逗号分隔的 IP 或网段），没设时用 defaultTrustedProxies。
func trustedProxies() []string {
	v := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if v == "" {
		return defaultTrustedProxies
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// 请求体上限：接口都是 JSON，1 MB 足够；本地开发的图片直传另算（图片本身最大 5 MB）。
const (
	maxBodyBytes       = 1 << 20
	maxUploadBodyBytes = 8 << 20
)

// limitBody 限制请求体大小，防止大请求占满内存。超出时读取会报错，绑定 JSON 失败返回 400。
func limitBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := int64(maxBodyBytes)
		if strings.HasSuffix(c.Request.URL.Path, "/storage/upload") {
			limit = maxUploadBodyBytes
		}
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "请求内容太大"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

// accessLog 记录每个请求的方法、路径、状态码、耗时和客户端 IP。不记查询参数：
// 里面可能有微信授权的 code 这类一次性凭证。
func accessLog(errs *ops.ErrorCounter) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		rid := requestID(c.GetHeader("X-Request-Id"))
		c.Header("X-Request-Id", rid)
		c.Next()
		status := c.Writer.Status()
		if status < 500 && c.Request.URL.Path == "/healthz" { // 容器每隔几秒查一次，不记日志
			return
		}
		attrs := []any{"method", c.Request.Method, "path", c.Request.URL.Path, "status", status,
			"ms", time.Since(start).Milliseconds(), "ip", c.ClientIP(), "rid", rid}
		if status >= 500 {
			errs.Add()
			slog.Error("http", attrs...)
		} else {
			slog.Info("http", attrs...)
		}
	}
}

// requestID 给每个请求一个编号，写进响应头 X-Request-Id 和访问日志。
// 前端在“服务器内部错误”的提示后面带上这个编号，用户截图报错时，按编号在日志里就能找到那一行
// （同一时间、同一路径的报错详情就在它上面一行）。
// 上游（例如以后在 Caddy 前面再加一层）已经给了编号就沿用，但只接受字母、数字和横线，避免往日志里注入内容。
func requestID(given string) string {
	if n := len(given); n >= 8 && n <= 64 && strings.Trim(given, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-") == "" {
		return given
	}
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// subkey 从一个主密钥派生出不同用途的密钥，避免同一个密钥既签登录令牌又签别的东西。
func subkey(secret, purpose string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("gameplatform/" + purpose))
	return hex.EncodeToString(mac.Sum(nil))
}
