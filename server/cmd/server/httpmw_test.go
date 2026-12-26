package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/ops"
)

func TestLimitBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(limitBody())
	echo := func(c *gin.Context) {
		b, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		c.String(http.StatusOK, "%d", len(b))
	}
	r.POST("/api/v1/x", echo)
	r.POST("/api/v1/storage/upload", echo)
	do := func(path string, n int, chunked bool) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("a", n)))
		if chunked {
			req.ContentLength = -1 // 不带长度，只能靠读取时截断
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	cases := []struct {
		path    string
		n       int
		chunked bool
		want    int
	}{
		{"/api/v1/x", 1000, false, 200},
		{"/api/v1/x", maxBodyBytes + 1, false, 413},
		{"/api/v1/x", maxBodyBytes + 1, true, 400},
		{"/api/v1/storage/upload", 5 << 20, false, 200},
		{"/api/v1/storage/upload", maxUploadBodyBytes + 1, false, 413},
	}
	for _, c := range cases {
		if got := do(c.path, c.n, c.chunked); got != c.want {
			t.Errorf("%s %d bytes chunked=%v: got %d, want %d", c.path, c.n, c.chunked, got, c.want)
		}
	}
}

func TestTrustedProxies(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	if got := trustedProxies(); len(got) != len(defaultTrustedProxies) {
		t.Fatalf("default = %v", got)
	}
	t.Setenv("TRUSTED_PROXIES", " 10.1.0.0/16, 192.168.1.10 ,")
	if got := strings.Join(trustedProxies(), "|"); got != "10.1.0.0/16|192.168.1.10" {
		t.Fatalf("parsed = %q", got)
	}

	// 直接连到后端的请求伪造 X-Forwarded-For 不起作用；经过内网代理时才采用
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := r.SetTrustedProxies(defaultTrustedProxies); err != nil {
		t.Fatal(err)
	}
	r.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
	ip := func(remote string) string {
		req := httptest.NewRequest(http.MethodGet, "/ip", nil)
		req.RemoteAddr = remote + ":5000"
		req.Header.Set("X-Forwarded-For", "1.2.3.4")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Body.String()
	}
	if got := ip("203.0.113.9"); got != "203.0.113.9" {
		t.Errorf("public peer: client ip = %s", got)
	}
	if got := ip("172.18.0.5"); got != "1.2.3.4" {
		t.Errorf("proxy peer: client ip = %s", got)
	}
}

func TestSubkey(t *testing.T) {
	a, b := subkey("s3cr3t", "wechatmp-state"), subkey("s3cr3t", "local-upload")
	if a == b || len(a) != 64 || a == "s3cr3t" {
		t.Fatalf("subkeys %s %s", a, b)
	}
}

func TestRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(accessLog(&ops.ErrorCounter{}), gin.Recovery())
	r.GET("/boom", func(*gin.Context) { panic("boom") })
	get := func(given string) string {
		req := httptest.NewRequest(http.MethodGet, "/boom", nil)
		if given != "" {
			req.Header.Set("X-Request-Id", given)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("code %d", w.Code)
		}
		return w.Header().Get("X-Request-Id")
	}
	a, b := get(""), get("")
	if len(a) != 8 || a == b {
		t.Fatalf("generated ids: %q %q", a, b)
	}
	if id := get("caddy-1234abcd"); id != "caddy-1234abcd" {
		t.Fatalf("upstream id not kept: %q", id)
	}
	for _, bad := range []string{"short", "has space 12345", "line\nbreak12", strings.Repeat("a", 65)} {
		if id := get(bad); id == bad || len(id) != 8 {
			t.Fatalf("bad upstream id %q kept or malformed: %q", bad, id)
		}
	}
}
