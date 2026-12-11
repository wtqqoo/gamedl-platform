// Package media 签发图片上传凭证，并校验业务接口里提交的图片确实是本人上传的。
//
// 文件存在对象存储（common/storage），前端直传。key 形如 u/<用户ID>/<用途>/<年月>/<随机串>.png，
// 业务接口用 CheckImages 拒绝别人的或外站的地址。
package media

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"common/identity"
	"common/ratelimit"
	"common/storage"
)

// 上传用途
const (
	PurposeEvidence = "evidence" // 代练进度、交付、申诉、裁定的截图
	PurposeShop     = "shop"     // 店铺头像、横幅等装修图片
)

var purposes = map[string]bool{PurposeEvidence: true, PurposeShop: true}

var ErrNotOwned = errors.New("media: image not uploaded by this user")

type Config struct {
	Identity *identity.Module
	Uploader storage.Uploader
	MaxBytes int64 // 单张图片上限，默认 5 MB
	// Limiter 按用户限制签发上传凭证的频率，防止被刷爆存储；nil 时默认每 2 秒 1 次、最多连续 30 次。
	Limiter ratelimit.Limiter
	Now     func() time.Time
}

type Module struct{ cfg Config }

func New(cfg Config) (*Module, error) {
	if cfg.Identity == nil || cfg.Uploader == nil {
		return nil, errors.New("media: Identity and Uploader are required")
	}
	if cfg.MaxBytes == 0 {
		cfg.MaxBytes = 5 << 20
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Limiter == nil {
		cfg.Limiter = ratelimit.New(2*time.Second, 30)
	}
	return &Module{cfg: cfg}, nil
}

func prefix(userID uint64, purpose string) string { return fmt.Sprintf("u/%d/%s", userID, purpose) }

// CheckImages 确认每个地址都是 userID 以 purpose 用途上传的。
func (m *Module) CheckImages(userID uint64, purpose string, urls []string) error {
	for _, u := range urls {
		if !storage.OwnedURL(m.cfg.Uploader, u, prefix(userID, purpose)) {
			return ErrNotOwned
		}
	}
	return nil
}

// RegisterRoutes 挂载：
//
//	POST /uploads {purpose: evidence|shop, content_type: image/png}  签发直传表单（需登录）
//
// 返回 {url, fields, file_url, key, max_bytes, expires_at}：向 url POST multipart 表单，先放 fields 的每个字段，
// 最后放文件字段 file；成功后把 file_url 交给业务接口。
func (m *Module) RegisterRoutes(r gin.IRouter) {
	r.POST("/uploads", m.cfg.Identity.Authenticate(), m.handlePresign)
}

func (m *Module) handlePresign(c *gin.Context) {
	var req struct {
		Purpose     string `json:"purpose" binding:"required"`
		ContentType string `json:"content_type" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !purposes[req.Purpose] {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "用途不正确"})
		return
	}
	if _, ok := storage.ImageTypes[req.ContentType]; !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "只支持 jpg、png、webp、gif 图片"})
		return
	}
	uid := identity.PrincipalFrom(c).UserID
	if !ratelimit.Allow(m.cfg.Limiter, strconv.FormatUint(uid, 10)) {
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "上传太频繁，请稍后再试"})
		return
	}
	form, err := m.cfg.Uploader.PresignUpload(c.Request.Context(), storage.UploadPolicy{
		Key: storage.NewKey(prefix(uid, req.Purpose), req.ContentType, m.cfg.Now()), ContentType: req.ContentType, MaxBytes: m.cfg.MaxBytes,
	})
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(http.StatusOK, form)
}
