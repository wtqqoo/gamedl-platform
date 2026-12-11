package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// OSS 是阿里云 OSS 的前端直传（PostObject + Policy 签名）。只签发表单，不需要 SDK。
//
// Bucket 需要开启跨域（CORS，允许 POST），文件要能直接访问就设为公共读，或在 PublicBaseURL 配 CDN。
type OSS struct {
	cfg OSSConfig
}

type OSSConfig struct {
	Bucket          string // 例如 gameplatform-media
	Endpoint        string // 例如 oss-cn-hangzhou.aliyuncs.com
	AccessKeyID     string // 建议用只能 PutObject 到这个 Bucket 的 RAM 子账号
	AccessKeySecret string
	PublicBaseURL   string // 文件访问地址前缀，默认 https://<bucket>.<endpoint>；配了 CDN 就填 CDN 域名
	Now             func() time.Time
}

func NewOSS(cfg OSSConfig) (*OSS, error) {
	if cfg.Bucket == "" || cfg.Endpoint == "" || cfg.AccessKeyID == "" || cfg.AccessKeySecret == "" {
		return nil, errors.New("storage: OSS bucket, endpoint and access key are required")
	}
	if cfg.PublicBaseURL == "" {
		cfg.PublicBaseURL = "https://" + cfg.Bucket + "." + cfg.Endpoint
	}
	cfg.PublicBaseURL = strings.TrimSuffix(cfg.PublicBaseURL, "/")
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &OSS{cfg: cfg}, nil
}

func (o *OSS) PresignUpload(_ context.Context, p UploadPolicy) (UploadForm, error) {
	if err := p.normalize(); err != nil {
		return UploadForm{}, err
	}
	exp := o.cfg.Now().UTC().Add(p.Expires).Truncate(time.Second)
	policy, _ := json.Marshal(map[string]any{
		"expiration": exp.Format("2006-01-02T15:04:05.000Z"),
		"conditions": []any{
			map[string]string{"bucket": o.cfg.Bucket},
			[]any{"eq", "$key", p.Key},
			[]any{"eq", "$Content-Type", p.ContentType},
			[]any{"content-length-range", 1, p.MaxBytes},
		},
	})
	encoded := base64.StdEncoding.EncodeToString(policy)
	mac := hmac.New(sha1.New, []byte(o.cfg.AccessKeySecret))
	mac.Write([]byte(encoded))
	return UploadForm{
		URL: "https://" + o.cfg.Bucket + "." + o.cfg.Endpoint,
		Fields: map[string]string{
			"key":                   p.Key,
			"Content-Type":          p.ContentType,
			"OSSAccessKeyId":        o.cfg.AccessKeyID,
			"policy":                encoded,
			"Signature":             base64.StdEncoding.EncodeToString(mac.Sum(nil)),
			"success_action_status": "204",
		},
		FileURL:   o.URL(p.Key),
		Key:       p.Key,
		MaxBytes:  p.MaxBytes,
		ExpiresAt: exp,
	}, nil
}

func (o *OSS) URL(key string) string { return o.cfg.PublicBaseURL + "/" + key }

func (o *OSS) KeyOf(url string) (string, bool) {
	return keyAfter(url, o.cfg.PublicBaseURL+"/")
}

func keyAfter(url, prefix string) (string, bool) {
	key, ok := strings.CutPrefix(url, prefix)
	if !ok || key == "" || strings.ContainsAny(key, "?#") || strings.Contains(key, "..") {
		return "", false
	}
	return key, true
}
