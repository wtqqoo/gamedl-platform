package captcha

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestVerifySingleUse(t *testing.T) {
	c := New(Config{})
	ctx := context.Background()
	ch, answer, err := c.New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(answer) != 4 || len(ch.ID) != 32 {
		t.Fatalf("challenge %v %q", ch.ID, answer)
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(ch.Image, "data:image/png;base64,"))
	if img, err := png.Decode(strings.NewReader(string(raw))); err != nil || img.Bounds().Dx() != imgW {
		t.Fatalf("image: %v", err)
	}
	if err := c.Verify(ctx, ch.ID+":"+answer, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.Verify(ctx, ch.ID+":"+answer, ""); err == nil {
		t.Fatal("reused captcha accepted")
	}

	// 答错一次就作废，不能接着试
	ch, answer, _ = c.New(ctx)
	wrong := "0000"
	if answer == wrong {
		wrong = "1111"
	}
	if err := c.Verify(ctx, ch.ID+":"+wrong, ""); err == nil {
		t.Fatal("wrong answer accepted")
	}
	if err := c.Verify(ctx, ch.ID+":"+answer, ""); err == nil {
		t.Fatal("captcha usable after a wrong guess")
	}
	for _, bad := range []string{"", ":", "abc", ch.ID + ":"} {
		if err := c.Verify(ctx, bad, ""); err == nil {
			t.Fatalf("token %q accepted", bad)
		}
	}
}

func TestExpiry(t *testing.T) {
	c := New(Config{TTL: 10 * time.Millisecond})
	ch, answer, _ := c.New(context.Background())
	time.Sleep(20 * time.Millisecond)
	if err := c.Verify(context.Background(), ch.ID+":"+answer, ""); err == nil {
		t.Fatal("expired captcha accepted")
	}
}

func TestRoute(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	n := 0
	c := New(Config{Limit: func(string) bool { n++; return n <= 1 }})
	r := gin.New()
	c.RegisterRoutes(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/captcha", nil))
	var ch Challenge
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ch) != nil || ch.ID == "" || !strings.HasPrefix(ch.Image, "data:image/png") {
		t.Fatalf("route: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/captcha", nil))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("limit: %d", w.Code)
	}
}
