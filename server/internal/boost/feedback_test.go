package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestFeedback(t *testing.T) {
	h := setup(t, 0)
	submit := func(want int, user string, body map[string]any) map[string]any {
		return h.must(want, user, "POST", "/me/feedback", body)
	}
	submit(400, "buyer", map[string]any{"category": "x", "content": "订单页打不开怎么办"})
	submit(400, "buyer", map[string]any{"category": "bug", "content": "打不开"})
	submit(400, "buyer", map[string]any{"category": "bug", "content": strings.Repeat("长", 1001)})
	submit(400, "buyer", map[string]any{"category": "bug", "content": "订单页打不开怎么办", "images": []string{"https://evil.example/x.png"}})

	f := submit(201, "buyer", map[string]any{"category": "bug", "content": "  订单页打不开怎么办  ", "images": []string{h.upload("buyer")}})
	if f["status"] != "open" || f["content"] != "订单页打不开怎么办" || len(f["images"].([]any)) != 1 || f["phone"] != nil {
		t.Fatalf("submitted: %v", f)
	}
	fid := uint64(f["id"].(float64))
	submit(201, "buyer2", map[string]any{"category": "suggest", "content": "希望能按价格排序"})

	// 自己只看到自己的
	mine := h.must(200, "buyer", "GET", "/me/feedback", nil)["items"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["id"] != f["id"] {
		t.Fatalf("mine: %v", mine)
	}

	// 平台后台：带手机号，按状态筛
	h.must(403, "buyer", "GET", "/admin/feedback", nil)
	all := h.must(200, "admin", "GET", "/admin/feedback", nil)["items"].([]any)
	if len(all) != 2 || all[1].(map[string]any)["phone"] != phones["buyer"] {
		t.Fatalf("admin list: %v", all)
	}
	h.must(400, "admin", "POST", fmt.Sprintf("/admin/feedback/%d/reply", fid), map[string]any{"reply": " "})
	h.must(404, "admin", "POST", "/admin/feedback/999999/reply", map[string]any{"reply": "好的"})
	h.must(403, "buyer", "POST", fmt.Sprintf("/admin/feedback/%d/reply", fid), map[string]any{"reply": "自己回自己"})
	r := h.must(200, "admin", "POST", fmt.Sprintf("/admin/feedback/%d/reply", fid), map[string]any{"reply": "已修复，请更新到最新版本再试试"})
	if r["status"] != "replied" || r["reply"] != "已修复，请更新到最新版本再试试" || r["replied_at"] == nil {
		t.Fatalf("replied: %v", r)
	}
	if open := h.must(200, "admin", "GET", "/admin/feedback?status=open", nil)["items"].([]any); len(open) != 1 {
		t.Fatalf("open: %v", open)
	}
	// 用户收到通知，自己的列表里看到回复
	h.wantNotices("buyer", "feedback.replied")
	if m := h.must(200, "buyer", "GET", "/me/feedback", nil)["items"].([]any)[0].(map[string]any); m["reply"] == "" || m["status"] != "replied" {
		t.Fatalf("mine after reply: %v", m)
	}

	// 每天最多 5 条
	for i := 0; i < 4; i++ {
		submit(201, "buyer", map[string]any{"category": "other", "content": fmt.Sprintf("第 %d 条反馈内容", i+2)})
	}
	if _, m := h.call(h.tok["buyer"], "POST", "/me/feedback", map[string]any{"category": "other", "content": "第六条反馈内容"}); !strings.Contains(fmt.Sprint(m["error"]), "5 条") {
		t.Fatalf("daily limit: %v", m)
	}
	// 分页
	p := h.must(200, "buyer", "GET", "/me/feedback?limit=2", nil)
	if len(p["items"].([]any)) != 2 || p["has_more"] != true {
		t.Fatalf("page: %v", p)
	}
}
