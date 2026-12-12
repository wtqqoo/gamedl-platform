package ops_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gameplatform/internal/ops"
)

type fakeNotifier struct{ sent []string }

func (f *fakeNotifier) Notify(_ context.Context, text string) error {
	f.sent = append(f.sent, text)
	return nil
}

func (f *fakeNotifier) take() string {
	if len(f.sent) == 0 {
		return ""
	}
	s := f.sent[len(f.sent)-1]
	f.sent = nil
	return s
}

func TestMonitor(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	var problems []ops.Problem
	var checkErr error
	n := &fakeNotifier{}
	m := &ops.Monitor{Notifier: n, Title: "【平台告警】", Now: func() time.Time { return now },
		Checks: []ops.Check{{Name: "测试", Run: func(context.Context, time.Time) ([]ops.Problem, error) { return problems, checkErr }}}}
	step := func(d time.Duration) string {
		t.Helper()
		now = now.Add(d)
		if err := m.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		return n.take()
	}

	if got := step(0); got != "" {
		t.Fatalf("no problems, sent %q", got)
	}
	// 新问题马上发
	problems = []ops.Problem{{Key: "a", Text: "提现卡住"}}
	if got := step(5 * time.Minute); got != "【平台告警】\n新问题：\n- 提现卡住" {
		t.Fatalf("fresh: %q", got)
	}
	// 没解决也不重复发，到 6 小时再提醒
	if got := step(5 * time.Minute); got != "" {
		t.Fatalf("repeat: %q", got)
	}
	if got := step(6 * time.Hour); !strings.Contains(got, "仍未解决：\n- 提现卡住（已持续 6 小时）") {
		t.Fatalf("remind: %q", got)
	}
	// 一次性事件只发一次，不发恢复
	problems = append(problems, ops.Problem{Key: "once", Text: "退款失败", Once: true})
	if got := step(5 * time.Minute); got != "【平台告警】\n新问题：\n- 退款失败" {
		t.Fatalf("once: %q", got)
	}
	// 解决了发恢复
	problems = nil
	if got := step(5 * time.Minute); got != "【平台告警】\n已恢复：\n- 提现卡住" {
		t.Fatalf("resolved: %q", got)
	}
	if got := step(5 * time.Minute); got != "" {
		t.Fatalf("after resolve: %q", got)
	}
	// 检查本身出错也报
	checkErr = errors.New("connection refused")
	if got := step(5 * time.Minute); !strings.Contains(got, "检查“测试”执行失败：connection refused") {
		t.Fatalf("check error: %q", got)
	}
	checkErr = nil
	if got := step(5 * time.Minute); !strings.Contains(got, "已恢复") {
		t.Fatalf("check recovered: %q", got)
	}
}

func TestErrorCounter(t *testing.T) {
	c := &ops.ErrorCounter{}
	check := c.Check(3)
	for range 2 {
		c.Add()
	}
	if ps, _ := check.Run(context.Background(), time.Now()); len(ps) != 0 {
		t.Fatalf("below threshold: %v", ps)
	}
	for range 3 {
		c.Add()
	}
	ps, _ := check.Run(context.Background(), time.Now())
	if len(ps) != 1 || !ps[0].Once || !strings.Contains(ps[0].Text, "3 次") {
		t.Fatalf("over threshold: %v", ps)
	}
	if ps, _ := check.Run(context.Background(), time.Now()); len(ps) != 0 {
		t.Fatalf("counter not reset: %v", ps)
	}
}

func TestWebhook(t *testing.T) {
	var got map[string]any
	reply := `{"errcode":0,"errmsg":"ok"}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = nil
		json.Unmarshal(b, &got)
		io.WriteString(w, reply)
	}))
	defer ts.Close()

	wh := &ops.Webhook{URL: ts.URL, Client: ts.Client()}
	if err := wh.Notify(context.Background(), "你好"); err != nil {
		t.Fatal(err)
	}
	if got["msgtype"] != "text" || got["text"].(map[string]any)["content"] != "你好" {
		t.Fatalf("wecom/dingtalk body: %v", got)
	}
	reply = `{"errcode":310000,"errmsg":"keywords not in content"}`
	if err := wh.Notify(context.Background(), "你好"); err == nil || !strings.Contains(err.Error(), "keywords") {
		t.Fatalf("errcode not reported: %v", err)
	}

	wh.Feishu = true
	reply = `{"code":0,"msg":"success"}`
	if err := wh.Notify(context.Background(), "你好"); err != nil {
		t.Fatal(err)
	}
	if got["msg_type"] != "text" || got["content"].(map[string]any)["text"] != "你好" {
		t.Fatalf("feishu body: %v", got)
	}
	reply = `{"code":19024,"msg":"Key Words Not Found"}`
	if err := wh.Notify(context.Background(), "你好"); err == nil {
		t.Fatal("feishu code not reported")
	}

	for raw, feishu := range map[string]bool{
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=x": false,
		"https://oapi.dingtalk.com/robot/send?access_token=x":    false,
		"https://open.feishu.cn/open-apis/bot/v2/hook/x":         true,
		"https://open.larksuite.com/open-apis/bot/v2/hook/x":     true,
	} {
		wh, err := ops.NewWebhook(raw)
		if err != nil || wh.Feishu != feishu {
			t.Errorf("%s: feishu=%v err=%v", raw, wh != nil && wh.Feishu, err)
		}
	}
	if _, err := ops.NewWebhook("http://example.com/hook"); err == nil {
		t.Error("http webhook accepted")
	}
}
