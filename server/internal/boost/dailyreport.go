package boost

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gameplatform/internal/ledger"
)

// 商家群每日经营日报：每天北京时间 9 点后，给设置了群机器人的商家推一条昨天的经营情况和现在的待办，
// 店主不用每天登录后台也知道生意怎么样、有没有单子卡着。
// 昨天没订单、没收入、没退款，现在也没有待办的商家不发，免得天天刷一条全是 0 的消息。
// 每个商家每天只处理一次（boost_daily_reports 记着），多个实例同时跑也不会重复。
const dailyReportHour = 9

// SendDailyReports 发还没发过的昨日日报，返回这次推送了几家。还没到 9 点时什么也不做。
func (s *Service) SendDailyReports(ctx context.Context) (int, error) {
	if s.m.cfg.Push == nil {
		return 0, nil
	}
	now := s.m.now()
	bj := now.In(ledger.CST)
	if bj.Hour() < dailyReportHour {
		return 0, nil
	}
	yesterday := bj.AddDate(0, 0, -1)
	date := yesterday.Format(time.DateOnly)
	ids, err := s.ids(ctx, `SELECT w.tenant_id FROM tenant_webhooks w
 LEFT JOIN boost_daily_reports r ON r.tenant_id = w.tenant_id AND r.report_date = ?
 WHERE r.tenant_id IS NULL ORDER BY w.tenant_id LIMIT 500`, date)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, tid := range ids {
		d, err := s.Dashboard(ctx, 2, tid)
		if err != nil {
			slog.Error("boost: daily report", "tenant", tid, "err", err)
			continue
		}
		text := dailyReportText(yesterday, d.Daily[0], d.Todo)
		err = s.inTx(ctx, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO boost_daily_reports (tenant_id, report_date, created_at) VALUES (?, ?, ?)`, tid, date, now)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 || text == "" {
				return nil // 别的实例已经发了，或者昨天没什么可说的
			}
			sent++
			return s.m.cfg.Push.Enqueue(ctx, tx, tid, "boost.daily", text)
		})
		if err != nil {
			slog.Error("boost: daily report", "tenant", tid, "err", err)
		}
	}
	if sent > 0 {
		slog.Info("boost: daily reports", "date", date, "tenants", sent)
	}
	return sent, nil
}

// dailyReportText 写日报正文；昨天和现在都没什么可说的时返回空字符串。
func dailyReportText(day time.Time, y DashboardDay, todo DashboardTodo) string {
	if y.Orders == 0 && y.IncomeCents == 0 && y.RefundCents == 0 && todo.Waiting+todo.Disputed+todo.Overdue == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "昨日经营日报（%d月%d日）\n", day.Month(), day.Day())
	fmt.Fprintf(&b, "新订单：%d 笔，成交 %s\n", y.Orders, yuan(y.GMVCents))
	fmt.Fprintf(&b, "到手收入：%s（订单完成后扣掉平台抽佣）", yuan(y.IncomeCents))
	if y.RefundCents > 0 {
		fmt.Fprintf(&b, "\n退款：%s", yuan(y.RefundCents))
	}
	var todos []string
	if todo.Waiting > 0 {
		todos = append(todos, fmt.Sprintf("没人接单 %d 笔", todo.Waiting))
	}
	if todo.Overdue > 0 {
		todos = append(todos, fmt.Sprintf("超时未完成 %d 笔", todo.Overdue))
	}
	if todo.Disputed > 0 {
		todos = append(todos, fmt.Sprintf("申诉中 %d 笔", todo.Disputed))
	}
	if len(todos) > 0 {
		b.WriteString("\n现在待处理：" + strings.Join(todos, "，") + "，请到商家后台处理")
	}
	return b.String()
}

// RunDailyReports 每隔 every 检查一次要不要发日报，直到 ctx 结束。
func (s *Service) RunDailyReports(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.SendDailyReports(ctx); err != nil {
				slog.Error("boost: daily reports", "err", err)
			}
		}
	}
}
