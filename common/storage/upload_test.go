package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestOSSPresign(t *testing.T) {
	now := time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)
	o, err := NewOSS(OSSConfig{Bucket: "b", Endpoint: "oss-cn-hangzhou.aliyuncs.com", AccessKeyID: "id", AccessKeySecret: "secret",
		Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.PresignUpload(context.Background(), UploadPolicy{Key: "a/b.png", ContentType: "text/html"}); err == nil {
		t.Fatal("html allowed")
	}
	for _, key := range []string{"", "/a.png", "a/../b.png", "a//b.png"} {
		if _, err := o.PresignUpload(context.Background(), UploadPolicy{Key: key, ContentType: "image/png"}); err == nil {
			t.Fatalf("key %q allowed", key)
		}
	}
	f, err := o.PresignUpload(context.Background(), UploadPolicy{Key: "boost/7/202610/x.png", ContentType: "image/png", MaxBytes: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if f.URL != "https://b.oss-cn-hangzhou.aliyuncs.com" || f.FileURL != "https://b.oss-cn-hangzhou.aliyuncs.com/boost/7/202610/x.png" ||
		!f.ExpiresAt.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("form: %+v", f)
	}
	raw, _ := base64.StdEncoding.DecodeString(f.Fields["policy"])
	var policy struct {
		Expiration string `json:"expiration"`
		Conditions []any  `json:"conditions"`
	}
	json.Unmarshal(raw, &policy)
	if policy.Expiration != "2026-10-25T08:10:00.000Z" || !strings.Contains(string(raw), `["content-length-range",1,1000]`) ||
		!strings.Contains(string(raw), `["eq","$key","boost/7/202610/x.png"]`) {
		t.Fatalf("policy: %s", raw)
	}
	mac := hmac.New(sha1.New, []byte("secret"))
	mac.Write([]byte(f.Fields["policy"]))
	if f.Fields["Signature"] != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatal("signature mismatch")
	}
	if !OwnedURL(o, f.FileURL, "boost/7") || OwnedURL(o, f.FileURL, "boost/8") || OwnedURL(o, "https://evil.com/boost/7/x.png", "boost/7") ||
		OwnedURL(o, f.FileURL+"?x=1", "boost/7") {
		t.Fatal("OwnedURL")
	}
}

func pngBytes() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.White)
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func TestLocalUpload(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	store, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	ts := httptest.NewServer(r)
	defer ts.Close()
	l, err := NewLocalUploader(store, ts.URL+"/api", []byte("0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	l.RegisterRoutes(r.Group("/api"))

	post := func(f UploadForm, override map[string]string, data []byte) int {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		for k, v := range f.Fields {
			if o, ok := override[k]; ok {
				v = o
			}
			w.WriteField(k, v)
		}
		fw, _ := w.CreateFormFile("file", "a.png")
		fw.Write(data)
		w.Close()
		res, err := http.Post(f.URL, w.FormDataContentType(), &body)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	key := NewKey("boost/7", "image/png", time.Now())
	f, err := l.PresignUpload(context.Background(), UploadPolicy{Key: key, ContentType: "image/png", MaxBytes: 1 << 10})
	if err != nil {
		t.Fatal(err)
	}
	img := pngBytes()
	if code := post(f, map[string]string{"key": "boost/8/x.png"}, img); code != 403 { // 改 key 签名失效
		t.Fatalf("tampered key: %d", code)
	}
	if code := post(f, nil, []byte("<html>not an image</html>")); code != 400 {
		t.Fatalf("fake image: %d", code)
	}
	if code := post(f, nil, append(img, make([]byte, 2<<10)...)); code != 400 {
		t.Fatalf("too large: %d", code)
	}
	if code := post(f, nil, img); code != 204 {
		t.Fatalf("upload: %d", code)
	}
	// 商家后台在另一个域名，浏览器要看到允许跨域的响应头
	req, _ := http.NewRequest(http.MethodOptions, f.URL, nil)
	req.Header.Set("Origin", "http://console.example")
	pre, err := http.DefaultClient.Do(req)
	if err != nil || pre.StatusCode != 204 || pre.Header.Get("Access-Control-Allow-Origin") != "*" || pre.Header.Get("Access-Control-Allow-Methods") != "POST" {
		t.Fatalf("preflight: %v %v", pre, err)
	}
	pre.Body.Close()
	res, err := http.Get(f.FileURL)
	if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("download: %v %v", res, err)
	}
	res.Body.Close()
	if k, ok := l.KeyOf(f.FileURL); !ok || k != key || !strings.HasSuffix(key, ".png") {
		t.Fatalf("KeyOf: %q %v", k, ok)
	}

	l.now = func() time.Time { return time.Now().Add(time.Hour) }
	if code := post(f, nil, img); code != 403 {
		t.Fatalf("expired: %d", code)
	}
}
