package main

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"gameplatform/internal/market"
)

// `server check` 是上线前的配置自查：按 .env 把启动要用的配置挨个检查一遍，一次列出所有问题，
// 不用改一项、启动一次、看一条报错。和启动时用的是同一套构造函数，检查通过就不会因为配置起不来。
// 只连数据库，不连支付、短信、OSS（这些要真的下单、发短信、传图才知道通不通，见 docs/deploy.md）。
//
//	docker compose run --rm server check（镜像的 ENTRYPOINT 就是 /server）
func preflight(w io.Writer) int {
	var bad, warn int
	line := func(mark, name, detail string) { fmt.Fprintf(w, "%s %s %s\n", mark, padWidth(name, 10), detail) }
	need := func(ok bool, name, good, problem string) {
		if ok {
			line("✓", name, good)
		} else {
			bad++
			line("✗", name, problem)
		}
	}
	suggest := func(ok bool, name, good, problem string) {
		if ok {
			line("✓", name, good)
		} else {
			warn++
			line("!", name, problem+"（建议）")
		}
	}

	need(os.Getenv("DEV_MODE") != "1", "开发模式", "已关闭", "DEV_MODE=1 会用模拟短信、模拟支付，正式环境必须去掉")

	db, dbErr := pingDB(os.Getenv("DATABASE_DSN"))
	if db != nil {
		defer db.Close()
	}
	need(dbErr == nil, "数据库", "连接正常", fmt.Sprint("连不上：", dbErr))

	need(len(os.Getenv("JWT_SECRET")) >= 32, "登录密钥", "JWT_SECRET 已设置", "JWT_SECRET 至少 32 个字符，用 openssl rand -hex 32 生成")
	key, err := hex.DecodeString(os.Getenv("CREDENTIAL_KEY"))
	need(err == nil && len(key) == 32, "账号加密", "CREDENTIAL_KEY 格式正确，记得另外备份",
		"CREDENTIAL_KEY 要正好 64 位十六进制，用 openssl rand -hex 32 生成；上线后不能再改")

	_, _, err = newUploader(false, "check")
	need(err == nil, "图片存储", "OSS 已配置", fmt.Sprint("OSS 没配好：", err))

	_, err = newSMS(false)
	need(err == nil, "短信", "阿里云短信已配置", fmt.Sprint("短信没配好：", err))

	providers, payouts, err := newPaymentProviders()
	var channels []string
	if os.Getenv("WECHATPAY_MCH_ID") != "" {
		channels = append(channels, "微信支付")
	}
	if os.Getenv("ALIPAY_APP_ID") != "" {
		channels = append(channels, "支付宝")
	}
	switch {
	case err != nil:
		need(false, "支付", "", fmt.Sprint("支付没配好：", err))
	case len(providers) == 0:
		need(false, "支付", "", "微信支付、支付宝至少配一个")
	default:
		need(true, "支付", strings.Join(channels, "、")+"已配置", "")
	}

	api := cmp.Or(os.Getenv("API_PUBLIC_URL"), os.Getenv("PUBLIC_BASE_URL"))
	need(realURL(api), "接口地址", api, "PUBLIC_BASE_URL（或 API_PUBLIC_URL）要填自己的 https 买家网页域名（不是 example.com），支付结果通知发到这里")
	need(realURL(os.Getenv("BUYER_WEB_URL")), "买家网页", os.Getenv("BUYER_WEB_URL"), "BUYER_WEB_URL 要填自己的 https 买家网页地址（不是 example.com），付款后跳回这里")

	admin := os.Getenv("BOOTSTRAP_ADMIN_PHONE") != "" && os.Getenv("BOOTSTRAP_ADMIN_PASSWORD") != ""
	if !admin && db != nil {
		// 已经有平台管理员（之前部署过）就不用再配
		_ = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM users WHERE role = ? AND NOT disabled)`, market.PlatformAdmin).Scan(&admin)
	}
	need(admin, "平台管理员", "已有或会在启动时创建", "第一次部署要填 BOOTSTRAP_ADMIN_PHONE 和 BOOTSTRAP_ADMIN_PASSWORD，不然没人能登录平台后台")

	suggest(os.Getenv("REDIS_ADDR") != "", "Redis", "已配置", "没配 REDIS_ADDR，登录、短信限流只记在进程内存里，重启就清零")
	suggest(os.Getenv("ALERT_WEBHOOK") != "", "告警", "已配置群机器人", "没配 ALERT_WEBHOOK，总账不平、打款卡住、接口报错都不会推送")
	suggest(len(payouts) > 0, "自动打款", "提现可以自动转账", "没开 ALIPAY_PAYOUT，商家提现只能人工转账后在后台登记")

	fmt.Fprintln(w)
	switch {
	case bad > 0:
		fmt.Fprintf(w, "有 %d 项必须改好才能上线，改完再运行一次。\n", bad)
		return 1
	case warn > 0:
		fmt.Fprintf(w, "必需的都通过了，可以启动。另有 %d 项建议配置。\n", warn)
	default:
		fmt.Fprintln(w, "全部通过，可以启动。")
	}
	return 0
}

// realURL：https 开头，并且不是 .env.example 里的示例域名。
func realURL(u string) bool {
	return strings.HasPrefix(u, "https://") && !strings.Contains(u, "example.com")
}

// padWidth 按显示宽度（汉字算 2）补空格，让终端里的几列对齐。
func padWidth(s string, width int) string {
	w := 0
	for _, r := range s {
		if r > 0x2e80 {
			w += 2
		} else {
			w++
		}
	}
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// pingDB 连一下数据库，5 秒连不上就算失败（启动时的 openDB 没有超时）。
func pingDB(dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, fmt.Errorf("没设置 DATABASE_DSN")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	cfg.Timeout = 5 * time.Second
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
