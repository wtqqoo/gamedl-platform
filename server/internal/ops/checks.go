package ops

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"common/payment"
	"gameplatform/internal/boost"
	"gameplatform/internal/ledger"
)

// 告警阈值
const (
	PayoutStuckAfter     = time.Hour      // 渠道打款超过这么久没结果
	RefundStuckAfter     = 2 * time.Hour  // 退款处理中超过这么久
	WithdrawPendingAfter = 24 * time.Hour // 提现待审核超过这么久
	DisputeWaitAfter     = 24 * time.Hour // 申诉等平台裁定超过这么久
	ApplyWaitAfter       = 24 * time.Hour // 商家入驻申请等审核超过这么久
	RecentFailureWindow  = time.Hour      // 退款失败这类一次性事件，只看最近这么久的
)

// DBChecks 是查数据库的那组检查，只读。
func DBChecks(db *sql.DB) []Check {
	return []Check{
		{Name: "总账", Run: func(ctx context.Context, _ time.Time) ([]Problem, error) {
			// 复式记账，所有账户余额相加必须为 0
			var sum int64
			if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(balance_cents), 0) FROM ledger_accounts`).Scan(&sum); err != nil {
				return nil, err
			}
			if sum != 0 {
				return []Problem{{Key: "ledger:unbalanced", Text: fmt.Sprintf("总账不平衡：所有账户合计 %s，请立即暂停打款并排查资金流水", yuan(sum))}}, nil
			}
			return nil, nil
		}},
		{Name: "提现打款", Run: func(ctx context.Context, now time.Time) ([]Problem, error) {
			ids, err := ids(ctx, db, `SELECT id FROM withdrawals WHERE status = ? AND payout_started_at < ? ORDER BY id LIMIT 6`,
				ledger.WithdrawPaying, now.Add(-PayoutStuckAfter).UTC())
			if err != nil || len(ids) == 0 {
				return nil, err
			}
			return []Problem{{Key: "withdraw:paying", Text: fmt.Sprintf("提现自动打款超过 1 小时没有结果：%s，请到支付宝商家后台核对转账状态", list("提现", ids))}}, nil
		}},
		{Name: "提现审核", Run: func(ctx context.Context, now time.Time) ([]Problem, error) {
			n, err := count(ctx, db, `SELECT COUNT(*) FROM withdrawals WHERE status = ? AND created_at < ?`,
				ledger.WithdrawPending, now.Add(-WithdrawPendingAfter).UTC())
			if err != nil || n == 0 {
				return nil, err
			}
			return []Problem{{Key: "withdraw:pending", Text: fmt.Sprintf("有 %d 笔提现申请超过 24 小时没审核", n)}}, nil
		}},
		{Name: "退款", Run: func(ctx context.Context, now time.Time) ([]Problem, error) {
			var ps []Problem
			n, err := count(ctx, db, `SELECT COUNT(*) FROM payment_refunds WHERE status = ? AND created_at < ?`,
				payment.RefundProcessing, now.Add(-RefundStuckAfter).UTC())
			if err != nil {
				return nil, err
			}
			if n > 0 {
				ps = append(ps, Problem{Key: "refund:processing", Text: fmt.Sprintf("有 %d 笔退款处理超过 2 小时还没结果，请到支付渠道后台核对", n)})
			}
			rows, err := db.QueryContext(ctx, `SELECT refund_no, amount_cents FROM payment_refunds WHERE status = ? AND finished_at >= ? ORDER BY id LIMIT 20`,
				payment.RefundFailed, now.Add(-RecentFailureWindow).UTC())
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			for rows.Next() {
				var no string
				var cents int64
				if err := rows.Scan(&no, &cents); err != nil {
					return nil, err
				}
				ps = append(ps, Problem{Key: "refund:failed:" + no, Once: true,
					Text: fmt.Sprintf("退款失败：退款单 %s，%s。订单已恢复到退款前的状态，需要重新发起", no, yuan(cents))})
			}
			return ps, rows.Err()
		}},
		{Name: "申诉", Run: func(ctx context.Context, now time.Time) ([]Problem, error) {
			n, err := count(ctx, db, `SELECT COUNT(*) FROM boost_orders WHERE status = ? AND updated_at < ?`,
				boost.StatusDisputed, now.Add(-DisputeWaitAfter).UTC())
			if err != nil || n == 0 {
				return nil, err
			}
			return []Problem{{Key: "dispute:waiting", Text: fmt.Sprintf("有 %d 个申诉超过 24 小时没裁定", n)}}, nil
		}},
		{Name: "入驻审核", Run: func(ctx context.Context, now time.Time) ([]Problem, error) {
			n, err := count(ctx, db, `SELECT COUNT(*) FROM merchant_applications WHERE status = ? AND created_at < ?`,
				boost.ApplyPending, now.Add(-ApplyWaitAfter).UTC())
			if err != nil || n == 0 {
				return nil, err
			}
			return []Problem{{Key: "apply:pending", Text: fmt.Sprintf("有 %d 个商家入驻申请超过 24 小时没审核，请到平台后台“入驻申请”处理", n)}}, nil
		}},
	}
}

// ErrorCounter 统计接口 5xx 次数，由访问日志中间件累加，检查时取走清零。
type ErrorCounter struct{ n atomic.Int64 }

func (c *ErrorCounter) Add() { c.n.Add(1) }

// Check 在一轮检查间隔里 5xx 达到 threshold 次时报一次。
func (c *ErrorCounter) Check(threshold int64) Check {
	return Check{Name: "接口报错", Run: func(_ context.Context, now time.Time) ([]Problem, error) {
		n := c.n.Swap(0)
		if n < threshold {
			return nil, nil
		}
		return []Problem{{Key: "http5xx:" + now.Format(time.RFC3339), Once: true,
			Text: fmt.Sprintf("接口报错（5xx）%d 次，请看后端日志里 level=ERROR 的记录", n)}}, nil
	}}
}

func count(ctx context.Context, db *sql.DB, q string, args ...any) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

func ids(ctx context.Context, db *sql.DB, q string, args ...any) ([]uint64, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// list 最多列 5 个编号，多的写“等”
func list(what string, ids []uint64) string {
	var parts []string
	for i, id := range ids {
		if i == 5 {
			return what + " " + strings.Join(parts, "、") + " 等"
		}
		parts = append(parts, fmt.Sprintf("#%d", id))
	}
	return what + " " + strings.Join(parts, "、")
}

func yuan(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d 元", sign, cents/100, cents%100)
}
