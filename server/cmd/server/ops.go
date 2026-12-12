package main

// 运维：健康检查和告警。
//
//	ALERT_WEBHOOK          可选；企业微信、钉钉或飞书群机器人的 Webhook 地址，出问题时推送到群里。没设时告警只写日志
//	ALERT_TITLE            可选；每条告警开头的标题，默认“【平台告警】”。钉钉、飞书机器人的“自定义关键词”填“告警”
//	ALERT_5XX_THRESHOLD    可选；每 5 分钟接口报错（5xx）达到多少次就告警，默认 10

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"gameplatform/internal/ops"
)

const alertEvery = 5 * time.Minute

// health 是 GET /healthz：数据库和 Redis（配置了的话）都能连上返回 200，否则 503。
// 只给容器健康检查和负载均衡用，Caddy 不对外转发它。
func health(db *sql.DB, rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		checks := gin.H{}
		ok := true
		if err := db.PingContext(ctx); err != nil {
			checks["mysql"], ok = err.Error(), false
		} else {
			checks["mysql"] = "ok"
		}
		if rdb != nil {
			if err := rdb.Ping(ctx).Err(); err != nil {
				checks["redis"], ok = err.Error(), false
			} else {
				checks["redis"] = "ok"
			}
		}
		status := http.StatusOK
		if !ok {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{"ok": ok, "checks": checks})
	}
}

// healthcheck 是 `server healthcheck` 子命令：请求本机的 /healthz，正常退出 0，否则 1。
// 运行镜像里没有 curl，docker compose 的 healthcheck 用它。
func healthcheck() int {
	url := "http://" + localAddr(os.Getenv("ADDR")) + "/healthz"
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, url, resp.Status)
		return 1
	}
	return 0
}

// localAddr 把监听地址（:8080、0.0.0.0:8080）换成本机能连的地址。
func localAddr(addr string) string {
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "127.0.0.1:8080"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// newMonitor 按环境变量配置告警。
func newMonitor(db *sql.DB, errs *ops.ErrorCounter) (*ops.Monitor, error) {
	var notifier ops.Notifier = ops.LogNotifier{}
	if u := os.Getenv("ALERT_WEBHOOK"); u != "" {
		wh, err := ops.NewWebhook(u)
		if err != nil {
			return nil, err
		}
		notifier = wh
	}
	threshold := int64(10)
	if v := os.Getenv("ALERT_5XX_THRESHOLD"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("ALERT_5XX_THRESHOLD 要是正整数")
		}
		threshold = n
	}
	title := os.Getenv("ALERT_TITLE")
	if title == "" {
		title = "【平台告警】"
	}
	return &ops.Monitor{Notifier: notifier, Title: title, Checks: append(ops.DBChecks(db), errs.Check(threshold))}, nil
}
