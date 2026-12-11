package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
)

// Uploader 支持前端直传：服务端只签发一张有效期很短的上传表单，文件不经过业务服务器。
//
// 前端拿到 UploadForm 后，向 URL 发一个 multipart/form-data 的 POST：先按原样放 Fields 里的每个字段，
// 最后放文件字段 "file"。上传成功后用 FileURL 访问文件，业务接口里提交的也是 FileURL。
type Uploader interface {
	PresignUpload(ctx context.Context, p UploadPolicy) (UploadForm, error)
	// URL 返回对象的访问地址。
	URL(key string) string
	// KeyOf 从访问地址里取回对象 key；不是本存储的地址返回 false。用来校验前端提交的地址。
	KeyOf(url string) (string, bool)
}

// UploadPolicy 限定一次上传：只能写这个 key、只能是这些类型、不能超过这个大小。
type UploadPolicy struct {
	Key          string
	ContentType  string        // 必须是 AllowedTypes 之一，上传时原样作为 Content-Type
	MaxBytes     int64         // 默认 10 MB
	Expires      time.Duration // 表单有效期，默认 10 分钟
	AllowedTypes []string      // 默认 ImageTypes
}

type UploadForm struct {
	URL       string            `json:"url"`
	Fields    map[string]string `json:"fields"`
	FileURL   string            `json:"file_url"`
	Key       string            `json:"key"`
	MaxBytes  int64             `json:"max_bytes"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// ImageTypes 是默认允许的图片类型及扩展名。
var ImageTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}

var ErrBadUpload = errors.New("storage: upload not allowed")

func (p *UploadPolicy) normalize() error {
	if p.MaxBytes <= 0 {
		p.MaxBytes = 10 << 20
	}
	if p.Expires <= 0 {
		p.Expires = 10 * time.Minute
	}
	allowed := p.AllowedTypes
	if allowed == nil {
		for t := range ImageTypes {
			allowed = append(allowed, t)
		}
	}
	ok := false
	for _, t := range allowed {
		ok = ok || t == p.ContentType
	}
	switch {
	case !ok:
		return fmt.Errorf("%w: content type %q", ErrBadUpload, p.ContentType)
	case p.Key == "" || strings.Contains(p.Key, "..") || strings.HasPrefix(p.Key, "/") || path.Clean(p.Key) != p.Key:
		return fmt.Errorf("%w: key %q", ErrBadUpload, p.Key)
	}
	return nil
}

// NewKey 生成一个不可猜测的对象 key：prefix/年月/随机串+扩展名。prefix 建议带上用户 ID，方便校验归属。
func NewKey(prefix, contentType string, now time.Time) string {
	b := make([]byte, 16)
	rand.Read(b)
	ext := ImageTypes[contentType]
	return path.Join(prefix, now.UTC().Format("200601"), hex.EncodeToString(b)+ext)
}

// OwnedURL 检查 url 是这个存储里、key 以 prefix/ 开头的对象（例如只接受本人上传的截图）。
func OwnedURL(u Uploader, url, prefix string) bool {
	key, ok := u.KeyOf(url)
	return ok && strings.HasPrefix(key, strings.TrimSuffix(prefix, "/")+"/")
}
