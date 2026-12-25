package boost_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestBannedWords(t *testing.T) {
	h := setup(t, 0)
	item := h.item()
	h.boosters()
	itemBody := func(title string) map[string]any {
		return map[string]any{"shop_id": h.shopA, "game_id": h.game, "title": title, "hours_per_step": 12, "active": true,
			"step_prices": map[string]int64{"白银": 2000}}
	}

	// 只有平台管理员能管
	h.must(403, "ownerA", "GET", "/admin/banned-words", nil)
	h.must(403, "ownerA", "POST", "/admin/banned-words", map[string]any{"words": []string{"外挂"}})
	h.must(400, "admin", "POST", "/admin/banned-words", map[string]any{"words": []string{" ", ""}})
	h.must(400, "admin", "POST", "/admin/banned-words", map[string]any{"words": []string{strings.Repeat("长", 33)}})

	// 统一写法：全角、大小写、空格都折叠，重复的只算一次
	r := h.must(200, "admin", "POST", "/admin/banned-words", map[string]any{"words": []string{"外挂", "外 挂", "ＡＢ脚本", "代打包赢"}})
	if r["added"] != float64(3) {
		t.Fatalf("added: %v", r)
	}
	if r := h.must(200, "admin", "POST", "/admin/banned-words", map[string]any{"words": []string{"外挂"}}); r["added"] != float64(0) {
		t.Fatalf("dup: %v", r)
	}
	list := h.must(200, "admin", "GET", "/admin/banned-words", nil)["items"].([]any)
	if len(list) != 3 || list[0].(map[string]any)["word"] != "代打包赢" || list[1].(map[string]any)["word"] != "ab脚本" {
		t.Fatalf("list: %v", list)
	}

	// 商品：发布和修改都拦，换写法也拦，提示是哪个词
	_, m := h.call(h.tok["ownerA"], "POST", h.conA("/boost-items"), itemBody("王者代练 外-挂辅助"))
	if !strings.Contains(fmt.Sprint(m["error"]), "外挂") {
		t.Fatalf("create item: %v", m)
	}
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), itemBody("王者代练 ab 脚本"))
	h.must(400, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", item)), itemBody("王者上分，代打包赢"))
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", item)), itemBody("王者上分，技术代练"))

	// 店铺、打手介绍、入驻申请
	h.must(400, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d", h.shopA)), map[string]any{"name": "A 代练", "intro": "提供外挂"})
	h.must(400, "ownerA", "POST", h.conA("/shops"), map[string]any{"slug": "a-two", "name": "外挂店"})
	h.must(400, "boosterA", "PUT", "/booster/profile", map[string]any{"intro": "外挂带飞"})
	h.must(400, "buyer", "POST", "/me/merchant-application", map[string]any{"shop_name": "小李陪玩", "contact_name": "李雷",
		"game_ids": []uint64{h.game}, "kinds": []string{"companion"}, "intro": "外挂上分"})

	// 删除后就不拦了；删除不存在的词 404
	h.must(204, "admin", "DELETE", "/admin/banned-words?word="+url.QueryEscape("外挂"), nil)
	h.must(404, "admin", "DELETE", "/admin/banned-words?word="+url.QueryEscape("外挂"), nil)
	h.must(200, "boosterA", "PUT", "/booster/profile", map[string]any{"intro": "外挂带飞"})

	// 操作日志
	logs := h.must(200, "admin", "GET", "/admin/audit-logs", nil)["items"].([]any)
	var sums []string
	for _, l := range logs {
		if a := l.(map[string]any)["action"]; a == "banned.add" || a == "banned.remove" {
			sums = append(sums, fmt.Sprint(l.(map[string]any)["summary"]))
		}
	}
	if len(sums) != 3 || !strings.Contains(strings.Join(sums, "|"), "删除违禁词：外挂") || !strings.Contains(strings.Join(sums, "|"), "添加违禁词：外挂、外 挂、ＡＢ脚本、代打包赢") {
		t.Fatalf("audit: %v", sums)
	}
}
