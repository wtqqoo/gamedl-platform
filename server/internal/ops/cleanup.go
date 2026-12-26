package ops

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// 定期清理只会越积越多、过了时间就没用的数据。订单、账本、支付回调、操作日志都不删。
//
//	sms_codes          7 天前发的验证码（每日限额只看 24 小时）
//	refresh_tokens     过期 1 天以上的登录令牌（每 15 分钟换一次，涨得最快）
//	password_failures  30 天前的密码错误记录
//	notifications      已读且 180 天前的站内通知；未读的 365 天后也删
//
// 每条规则一次删一批，一轮最多删 cleanupMaxBatches 批，剩下的下一轮再删，不长时间锁表。
type cleanupRule struct {
	Name  string
	Query string // 参数是截止时间，必须带 LIMIT cleanupBatch
	Keep  time.Duration
}

const (
	cleanupBatch      = 5000
	cleanupMaxBatches = 20
)

var cleanupRules = []cleanupRule{
	{"sms_codes", `DELETE FROM sms_codes WHERE created_at < ? ORDER BY id LIMIT 5000`, 7 * 24 * time.Hour},
	{"refresh_tokens", `DELETE FROM refresh_tokens WHERE expires_at < ? LIMIT 5000`, 24 * time.Hour},
	{"password_failures", `DELETE FROM password_failures WHERE failed_at < ? LIMIT 5000`, 30 * 24 * time.Hour},
	{"notifications_read", `DELETE FROM notifications WHERE read_at IS NOT NULL AND created_at < ? ORDER BY id LIMIT 5000`, 180 * 24 * time.Hour},
	{"notifications", `DELETE FROM notifications WHERE created_at < ? ORDER BY id LIMIT 5000`, 365 * 24 * time.Hour},
}

// Cleanup 按上面的规则清理一轮，返回每条规则删了多少行（没删的不出现）。
func Cleanup(ctx context.Context, db *sql.DB, now time.Time) (map[string]int64, error) {
	out := map[string]int64{}
	for _, r := range cleanupRules {
		cutoff := now.Add(-r.Keep)
		for i := 0; i < cleanupMaxBatches; i++ {
			res, err := db.ExecContext(ctx, r.Query, cutoff)
			if err != nil {
				return out, err
			}
			n, _ := res.RowsAffected()
			if n > 0 {
				out[r.Name] += n
			}
			if n < cleanupBatch {
				break
			}
		}
	}
	return out, nil
}

// RunCleanup 每隔 every 清理一次，直到 ctx 结束。启动后先等一轮，避免和迁移、启动检查挤在一起。
func RunCleanup(ctx context.Context, db *sql.DB, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := Cleanup(ctx, db, time.Now().UTC())
			if err != nil {
				slog.Error("ops: cleanup", "err", err)
			} else if len(n) > 0 {
				slog.Info("ops: cleanup", "deleted", n)
			}
		}
	}
}
