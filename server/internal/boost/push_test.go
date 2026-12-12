package boost_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// bot 是假的群机器人：记下收到的文字，fail 时返回钉钉的关键词错误。
type bot struct {
	*httptest.Server
	mu   sync.Mutex
	got  []string
	fail bool
}

func newBot(t *testing.T) *bot {
	b := &bot{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text struct {
				Content string `json:"content"`
			} `json:"text"`
		}
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.fail {
			io.WriteString(w, `{"errcode":310000,"errmsg":"keywords not in content"}`)
			return
		}
		b.got = append(b.got, body.Text.Content)
		io.WriteString(w, `{"errcode":0,"errmsg":"ok"}`)
	}))
	t.Cleanup(b.Close)
	return b
}

func (b *bot) setFail(v bool) { b.mu.Lock(); b.fail = v; b.mu.Unlock() }

func (b *bot) texts() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.got...)
}

func (h *harness) dispatch(want int) {
	h.t.Helper()
	n, err := h.push.Dispatch(context.Background())
	if err != nil || n != want {
		h.t.Fatalf("dispatch = %d, %v; want %d", n, err, want)
	}
}

func (h *harness) pushCount(tenant uint64) (n int) {
	h.t.Helper()
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM tenant_pushes WHERE tenant_id = ?`, tenant).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func TestTenantPush(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item() // 白银到铂金 50 元
	b := newBot(t)

	// 权限：别的商家看不到，客服不能改
	h.must(404, "ownerB", "GET", h.conA("/webhook"), nil)
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})
	h.must(403, "buyer2", "GET", h.conA("/webhook"), nil)
	h.must(403, "buyer2", "PUT", h.conA("/webhook"), map[string]any{"url": b.URL})

	s := h.must(200, "ownerA", "GET", h.conA("/webhook"), nil)
	if s["configured"] != false || s["keyword"] != "提醒" || len(s["recent"].([]any)) != 0 {
		t.Fatalf("initial settings: %v", s)
	}
	h.must(404, "ownerA", "POST", h.conA("/webhook/test"), nil)

	// 没设置时不记推送
	h.paidOrder("buyer", item, "白银", "铂金")
	if n := h.pushCount(h.tenantA); n != 0 {
		t.Fatalf("pushes without webhook = %d", n)
	}

	// 测试消息发不出去就不保存，错误里带渠道原因
	b.setFail(true)
	m := h.must(400, "ownerA", "PUT", h.conA("/webhook"), map[string]any{"url": b.URL})
	if msg := m["error"].(string); !strings.Contains(msg, "测试消息没有发出去") || !strings.Contains(msg, "keywords") {
		t.Fatalf("save error: %v", msg)
	}
	if s := h.must(200, "ownerA", "GET", h.conA("/webhook"), nil); s["configured"] != false {
		t.Fatalf("saved despite failed test: %v", s)
	}
	b.setFail(false)
	s = h.must(200, "ownerA", "PUT", h.conA("/webhook"), map[string]any{"url": b.URL})
	if s["configured"] != true || s["url_masked"] == "" || strings.Contains(s["url_masked"].(string), b.URL) {
		t.Fatalf("saved settings: %v", s)
	}
	if got := b.texts(); len(got) != 1 || !strings.Contains(got[0], "【订单提醒】群机器人已连接") {
		t.Fatalf("test message: %q", got)
	}
	h.must(204, "ownerA", "POST", h.conA("/webhook/test"), nil)

	// 新订单：和订单一起写入，后台发出
	oid := h.paidOrder("buyer", item, "白银", "铂金")
	var orderNo string
	h.db.QueryRow(`SELECT order_no FROM boost_orders WHERE id = ?`, oid).Scan(&orderNo)
	h.dispatch(1)
	got := b.texts()
	want := []string{"【订单提醒】有新的代练订单", "店铺：A 代练", "金额：¥50", "订单号：" + orderNo}
	for _, w := range want {
		if !strings.Contains(got[len(got)-1], w) {
			t.Fatalf("new order push %q missing %q", got[len(got)-1], w)
		}
	}
	h.dispatch(0) // 发过的不再发

	// 接单、交付不推；申诉推
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/dispute"), map[string]any{"note": "没打"})
	h.dispatch(1)
	if got := b.texts(); !strings.HasPrefix(got[len(got)-1], "【订单提醒】买家发起申诉") {
		t.Fatalf("dispute push: %q", got[len(got)-1])
	}

	// 别的商家的订单不推到 A 的群
	h.must(201, "ownerB", "POST", h.conB("/shops"), map[string]any{"slug": "b-boost", "name": "B 代练"})
	if n := h.pushCount(h.tenantB); n != 0 {
		t.Fatalf("tenant B pushes = %d", n)
	}

	// 发送失败：记下错误，按间隔重试，次数用完放弃
	b.setFail(true)
	h.paidOrder("buyer2", item, "白银", "铂金")
	h.dispatch(0)
	var attempts int
	var lastErr, status string
	var next time.Time
	row := `SELECT attempts, last_error, status, next_at FROM tenant_pushes WHERE tenant_id = ? ORDER BY id DESC LIMIT 1`
	h.db.QueryRow(row, h.tenantA).Scan(&attempts, &lastErr, &status, &next)
	if attempts != 1 || status != "pending" || !strings.Contains(lastErr, "keywords") || !next.After(time.Now().UTC().Add(20*time.Second)) {
		t.Fatalf("after failure: attempts=%d status=%s err=%q next=%v", attempts, status, lastErr, next)
	}
	h.dispatch(0) // 还没到重试时间
	if n := len(b.texts()); n != 4 {
		t.Fatalf("bot got %d messages, want 4", n)
	}
	h.db.Exec(`UPDATE tenant_pushes SET attempts = 5, next_at = ? WHERE status = 'pending'`, time.Now().UTC().Add(-time.Second))
	h.dispatch(0)
	h.db.QueryRow(row, h.tenantA).Scan(&attempts, &lastErr, &status, &next)
	if attempts != 6 || status != "failed" {
		t.Fatalf("after retries: attempts=%d status=%s", attempts, status)
	}

	// 恢复后正常发送
	b.setFail(false)
	h.paidOrder("buyer2", item, "白银", "铂金")
	h.dispatch(1)

	// 关闭后：已记下没发的消息放弃，之后不再记
	h.paidOrder("buyer2", item, "白银", "铂金")
	h.must(204, "ownerA", "DELETE", h.conA("/webhook"), nil)
	h.dispatch(0)
	h.db.QueryRow(row, h.tenantA).Scan(&attempts, &lastErr, &status, &next)
	if status != "failed" || lastErr != "商家已关闭群推送" {
		t.Fatalf("after remove: status=%s err=%q", status, lastErr)
	}
	before := h.pushCount(h.tenantA)
	h.paidOrder("buyer2", item, "白银", "铂金")
	if h.pushCount(h.tenantA) != before {
		t.Fatal("pushed after remove")
	}

	s = h.must(200, "ownerA", "GET", h.conA("/webhook"), nil)
	recent := s["recent"].([]any)
	if s["configured"] != false || len(recent) != 5 || recent[0].(map[string]any)["status"] != "failed" {
		t.Fatalf("recent after remove: %v", s)
	}
}
