package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// AliyunSMSConfig 是阿里云短信服务（dysmsapi）的配置。
type AliyunSMSConfig struct {
	AccessKeyID     string // 建议用只授权了短信发送的 RAM 子账号
	AccessKeySecret string
	SignName        string // 短信签名，例如“代练市场”
	// Templates 是各用途的模板 CODE，模板里的验证码变量名必须是 code。
	// 没配置的用途用 PurposeLogin 的模板。
	Templates map[Purpose]string

	Endpoint   string // 默认 https://dysmsapi.aliyuncs.com
	HTTPClient *http.Client
	Now        func() time.Time
}

// AliyunSMS 用阿里云短信发送验证码，实现 SMSSender。
type AliyunSMS struct {
	cfg  AliyunSMSConfig
	http *http.Client
}

func NewAliyunSMS(cfg AliyunSMSConfig) (*AliyunSMS, error) {
	if cfg.AccessKeyID == "" || cfg.AccessKeySecret == "" || cfg.SignName == "" {
		return nil, errors.New("identity: aliyun sms needs AccessKeyID, AccessKeySecret and SignName")
	}
	if cfg.Templates[PurposeLogin] == "" {
		return nil, errors.New("identity: aliyun sms needs a login template")
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = "https://dysmsapi.aliyuncs.com"
	}
	cfg.Endpoint = strings.TrimSuffix(cfg.Endpoint, "/")
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &AliyunSMS{cfg: cfg, http: hc}, nil
}

// aliyunEscape 是阿里云 RPC 签名要求的编码：空格编码成 %20，* 编码成 %2A，~ 不编码。
func aliyunEscape(s string) string {
	return strings.NewReplacer("+", "%20", "*", "%2A", "%7E", "~").Replace(url.QueryEscape(s))
}

// aliyunSign 计算 RPC 风格签名（HMAC-SHA1），返回规范化的查询串和签名。
func aliyunSign(params map[string]string, secret string) (query, signature string) {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = aliyunEscape(k) + "=" + aliyunEscape(params[k])
	}
	query = strings.Join(parts, "&")
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte("GET&" + aliyunEscape("/") + "&" + aliyunEscape(query)))
	return query, base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (s *AliyunSMS) Send(ctx context.Context, phone string, purpose Purpose, code string) error {
	tpl := s.cfg.Templates[purpose]
	if tpl == "" {
		tpl = s.cfg.Templates[PurposeLogin]
	}
	tplParam, _ := json.Marshal(map[string]string{"code": code})
	params := map[string]string{
		"AccessKeyId":      s.cfg.AccessKeyID,
		"Action":           "SendSms",
		"Format":           "JSON",
		"PhoneNumbers":     phone,
		"RegionId":         "cn-hangzhou",
		"SignName":         s.cfg.SignName,
		"SignatureMethod":  "HMAC-SHA1",
		"SignatureNonce":   uuid.NewString(),
		"SignatureVersion": "1.0",
		"TemplateCode":     tpl,
		"TemplateParam":    string(tplParam),
		"Timestamp":        s.cfg.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"Version":          "2017-05-25",
	}
	query, sig := aliyunSign(params, s.cfg.AccessKeySecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.Endpoint+"/?Signature="+aliyunEscape(sig)+"&"+query, nil)
	if err != nil {
		return err
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var r struct {
		Code      string `json:"Code"`
		Message   string `json:"Message"`
		RequestID string `json:"RequestId"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return fmt.Errorf("identity: aliyun sms: http %d", resp.StatusCode)
	}
	if r.Code != "OK" {
		return fmt.Errorf("identity: aliyun sms: %s %s (request %s)", r.Code, r.Message, r.RequestID)
	}
	return nil
}
