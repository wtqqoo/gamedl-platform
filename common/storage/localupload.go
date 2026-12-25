package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// LocalUploader 在本地开发和测试时模拟直传：表单提交到本服务的 /storage/upload，文件存进 Local，
// 再由 /storage/files/*key 提供下载。字段和签名方式模仿 OSS，前端代码不用区分环境。只用于开发。
type LocalUploader struct {
	store   *Local
	baseURL string // 本服务对外地址加路由前缀，例如 http://localhost:8080/api/v1
	secret  []byte
	now     func() time.Time
}

func NewLocalUploader(store *Local, baseURL string, secret []byte) (*LocalUploader, error) {
	if store == nil || baseURL == "" || len(secret) < 16 {
		return nil, errors.New("storage: local uploader needs a store, a base URL and a secret of at least 16 bytes")
	}
	return &LocalUploader{store: store, baseURL: strings.TrimSuffix(baseURL, "/"), secret: secret, now: time.Now}, nil
}

func (l *LocalUploader) sign(key, contentType string, max, exp int64) string {
	mac := hmac.New(sha256.New, l.secret)
	mac.Write([]byte(key + "\n" + contentType + "\n" + strconv.FormatInt(max, 10) + "\n" + strconv.FormatInt(exp, 10)))
	return hex.EncodeToString(mac.Sum(nil))
}

func (l *LocalUploader) PresignUpload(_ context.Context, p UploadPolicy) (UploadForm, error) {
	if err := p.normalize(); err != nil {
		return UploadForm{}, err
	}
	exp := l.now().UTC().Add(p.Expires).Truncate(time.Second)
	return UploadForm{
		URL: l.baseURL + "/storage/upload",
		Fields: map[string]string{
			"key": p.Key, "Content-Type": p.ContentType, "max": strconv.FormatInt(p.MaxBytes, 10),
			"expires": strconv.FormatInt(exp.Unix(), 10), "signature": l.sign(p.Key, p.ContentType, p.MaxBytes, exp.Unix()),
		},
		FileURL:   l.URL(p.Key),
		Key:       p.Key,
		MaxBytes:  p.MaxBytes,
		ExpiresAt: exp,
	}, nil
}

func (l *LocalUploader) URL(key string) string { return l.baseURL + "/storage/files/" + key }

func (l *LocalUploader) KeyOf(url string) (string, bool) {
	return keyAfter(url, l.baseURL+"/storage/files/")
}

// RegisterRoutes 挂载 POST /storage/upload 和 GET /storage/files/*key。
// 上传允许任意来源跨域（商家后台和买家网页可能不在同一个域名），凭证靠表单里的签名，不靠 Cookie。
func (l *LocalUploader) RegisterRoutes(r gin.IRouter) {
	r.OPTIONS("/storage/upload", func(c *gin.Context) {
		corsUpload(c)
		c.Header("Access-Control-Allow-Methods", "POST")
		c.Header("Access-Control-Allow-Headers", "*")
		c.Header("Access-Control-Max-Age", "86400")
		c.Status(http.StatusNoContent)
	})
	r.POST("/storage/upload", l.handleUpload)
	r.GET("/storage/files/*key", l.handleFile)
}

func corsUpload(c *gin.Context) { c.Header("Access-Control-Allow-Origin", "*") }

func (l *LocalUploader) handleUpload(c *gin.Context) {
	corsUpload(c)
	key, ct := c.PostForm("key"), c.PostForm("Content-Type")
	max, _ := strconv.ParseInt(c.PostForm("max"), 10, 64)
	exp, _ := strconv.ParseInt(c.PostForm("expires"), 10, 64)
	if !hmac.Equal([]byte(c.PostForm("signature")), []byte(l.sign(key, ct, max, exp))) || l.now().Unix() > exp {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "上传凭证无效或已过期"})
		return
	}
	fh, err := c.FormFile("file")
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "缺少文件"})
		return
	}
	if fh.Size <= 0 || fh.Size > max {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "文件太大"})
		return
	}
	f, err := fh.Open()
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(data)) > max {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "文件太大"})
		return
	}
	if http.DetectContentType(data) != ct {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "文件内容和类型不符"})
		return
	}
	if err := l.store.Put(c.Request.Context(), key, bytes.NewReader(data)); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	c.Status(http.StatusNoContent)
}

func (l *LocalUploader) handleFile(c *gin.Context) {
	key := strings.TrimPrefix(c.Param("key"), "/")
	data, err := l.store.Get(c.Request.Context(), key)
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, http.DetectContentType(data), data)
}
