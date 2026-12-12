package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/ops"
)

func TestLocalAddr(t *testing.T) {
	for in, want := range map[string]string{"": "127.0.0.1:8080", ":9000": "127.0.0.1:9000", "0.0.0.0:8080": "127.0.0.1:8080",
		"127.0.0.1:8081": "127.0.0.1:8081", "[::]:8080": "127.0.0.1:8080", "bad": "127.0.0.1:8080"} {
		if got := localAddr(in); got != want {
			t.Errorf("localAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHealthAndErrorCount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	get := func(db *sql.DB) int {
		errs := &ops.ErrorCounter{}
		r := gin.New()
		r.Use(accessLog(errs), gin.Recovery())
		r.GET("/healthz", health(db, nil))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		return w.Code
	}
	down, _ := sql.Open("mysql", "root:x@tcp(127.0.0.1:1)/none")
	defer down.Close()
	if code := get(down); code != http.StatusServiceUnavailable {
		t.Fatalf("db down: %d", code)
	}
	if dsn := os.Getenv("TEST_DATABASE_DSN"); dsn != "" {
		up, _ := sql.Open("mysql", dsn)
		defer up.Close()
		if code := get(up); code != http.StatusOK {
			t.Fatalf("db up: %d", code)
		}
	}

	// panic 变成的 500 也计入告警的报错次数
	errs := &ops.ErrorCounter{}
	r := gin.New()
	r.Use(accessLog(errs), gin.Recovery())
	r.GET("/boom", func(*gin.Context) { panic("boom") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/boom", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("panic: %d", w.Code)
	}
	if ps, _ := errs.Check(1).Run(t.Context(), time.Now()); len(ps) != 1 {
		t.Fatalf("5xx not counted: %v", ps)
	}
}
