// Package ops 是上线后的运维告警：定时跑一组检查（总账、打款、退款、积压、接口报错），
// 发现问题推送到企业微信、钉钉或飞书群机器人，问题解决后再发一条“已恢复”。
//
// 告警状态记在进程内存里，按单实例部署设计；多实例时每个实例都会发，需要时再换成 Redis 去重。
package ops

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

// Problem 是一条检查发现的问题。Key 相同视为同一个问题，用来去重和判断恢复。
type Problem struct {
	Key  string
	Text string
	// Once 表示这是一次性事件（例如某笔退款失败、一段时间内报错过多）：只发一次，不发“已恢复”。
	Once bool
}

// Check 返回当前存在的问题；出错时 Monitor 会把“检查本身失败”当成一个问题报出来。
type Check struct {
	Name string
	Run  func(ctx context.Context, now time.Time) ([]Problem, error)
}

// Notifier 把一段文字发出去。
type Notifier interface {
	Notify(ctx context.Context, text string) error
}

// LogNotifier 只写日志，没配机器人时用。
type LogNotifier struct{}

func (LogNotifier) Notify(_ context.Context, text string) error {
	slog.Warn("ops alert", "text", text)
	return nil
}

type Monitor struct {
	Notifier Notifier
	Checks   []Check
	// Title 写在每条消息开头。钉钉、飞书机器人的“自定义关键词”安全设置填这里的词即可。
	Title string
	// Remind：问题一直没解决时，隔这么久再提醒一次。默认 6 小时。
	Remind time.Duration
	Now    func() time.Time

	mu     sync.Mutex
	active map[string]*state
}

type state struct {
	text     string
	since    time.Time
	lastSent time.Time
	once     bool
}

func (m *Monitor) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// Run 每隔 every 检查一次，直到 ctx 结束。
func (m *Monitor) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := m.RunOnce(ctx); err != nil {
				slog.Error("ops: send alert", "err", err)
			}
		}
	}
}

// RunOnce 跑一轮检查，把新问题、需要再提醒的问题和已恢复的问题合成一条消息发出去。
func (m *Monitor) RunOnce(ctx context.Context) error {
	now := m.now()
	current := map[string]Problem{}
	for _, c := range m.Checks {
		ps, err := c.Run(ctx, now)
		if err != nil {
			slog.Error("ops: check failed", "check", c.Name, "err", err)
			ps = []Problem{{Key: "check:" + c.Name, Text: fmt.Sprintf("检查“%s”执行失败：%v", c.Name, err)}}
		}
		for _, p := range ps {
			current[p.Key] = p
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		m.active = map[string]*state{}
	}
	remind := m.Remind
	if remind <= 0 {
		remind = 6 * time.Hour
	}
	var fresh, still, resolved []string
	for _, k := range sortedKeys(current) {
		p := current[k]
		s := m.active[k]
		switch {
		case s == nil:
			m.active[k] = &state{text: p.Text, since: now, lastSent: now, once: p.Once}
			fresh = append(fresh, p.Text)
		case !s.once && now.Sub(s.lastSent) >= remind:
			s.text, s.lastSent = p.Text, now
			still = append(still, fmt.Sprintf("%s（已持续 %s）", p.Text, since(now.Sub(s.since))))
		default:
			s.text = p.Text
		}
	}
	for _, k := range sortedKeys(m.active) {
		s := m.active[k]
		if _, ok := current[k]; ok {
			continue
		}
		// 一次性事件过了提醒间隔才忘掉，免得同一件事在查询窗口里反复出现时重复发
		if s.once {
			if now.Sub(s.since) >= remind {
				delete(m.active, k)
			}
			continue
		}
		delete(m.active, k)
		resolved = append(resolved, s.text)
	}
	if len(fresh)+len(still)+len(resolved) == 0 {
		return nil
	}

	var b strings.Builder
	b.WriteString(m.Title)
	section := func(head string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("\n" + head)
		for _, l := range lines {
			b.WriteString("\n- " + l)
		}
	}
	section("新问题：", fresh)
	section("仍未解决：", still)
	section("已恢复：", resolved)
	return m.Notifier.Notify(ctx, b.String())
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func since(d time.Duration) string {
	if d >= time.Hour {
		return fmt.Sprintf("%d 小时", int(d.Hours()))
	}
	return fmt.Sprintf("%d 分钟", int(d.Minutes()))
}
