package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestBoosterInvite(t *testing.T) {
	h := setup(t, 0)
	h.must(404, "buyer", "GET", h.conA("/booster-invite"), nil) // 不是本店成员
	inv := h.must(200, "ownerA", "GET", h.conA("/booster-invite"), nil)
	code := inv["code"].(string)
	if len(code) != 8 || strings.ContainsAny(code, "01OIL") {
		t.Fatalf("code %q", code)
	}
	if again := h.must(200, "ownerA", "GET", h.conA("/booster-invite"), nil)["code"]; again != code {
		t.Fatalf("code changed on read: %v -> %v", code, again)
	}

	h.must(404, "boosterA", "GET", "/market/booster-invites/NOPE2345", nil)
	if s := h.must(200, "boosterA", "GET", "/market/booster-invites/"+strings.ToLower(code), nil); s["tenant_name"] != "A" {
		t.Fatalf("lookup: %v", s)
	}
	h.must(400, "boosterA", "POST", "/me/booster-invites/"+code+"/accept", map[string]any{"nickname": strings.Repeat("强", 21)})
	b := h.must(201, "boosterA", "POST", "/me/booster-invites/"+code+"/accept", map[string]any{"nickname": " 阿强 "})
	if b["nickname"] != "阿强" || b["status"] != "active" || b["tenant_id"] != float64(h.tenantA) {
		t.Fatalf("joined booster: %v", b)
	}
	h.must(409, "boosterA", "POST", "/me/booster-invites/"+code+"/accept", map[string]any{"nickname": "阿强"}) // 已经是打手
	// 店主收到通知，打手列表里有他，他能看抢单池
	if n := h.must(200, "ownerA", "GET", "/me/notifications", nil)["items"].([]any)[0].(map[string]any); n["kind"] != "booster.joined" || !strings.Contains(n["body"].(string), "阿强") {
		t.Fatalf("owner notice: %v", n)
	}
	if bs := h.must(200, "ownerA", "GET", h.conA("/boosters"), nil)["items"].([]any); len(bs) != 1 {
		t.Fatalf("boosters: %v", bs)
	}
	h.must(200, "boosterA", "GET", "/booster/pool", nil)

	// 换新码：旧码作废，新码能用
	h.must(404, "buyer", "POST", h.conA("/booster-invite/reset"), nil)
	code2 := h.must(200, "ownerA", "POST", h.conA("/booster-invite/reset"), nil)["code"].(string)
	if code2 == code {
		t.Fatal("reset kept the same code")
	}
	h.must(404, "boosterA2", "POST", "/me/booster-invites/"+code+"/accept", map[string]any{"nickname": "阿伟"})
	h.must(201, "boosterA2", "POST", "/me/booster-invites/"+code2+"/accept", map[string]any{"nickname": "阿伟"})

	// 别家的码各是各的；商家被暂停后码不能用
	codeB := h.must(200, "ownerB", "GET", h.conB("/booster-invite"), nil)["code"].(string)
	h.must(200, "admin", "PATCH", fmt.Sprintf("/admin/tenants/%d", h.tenantB), map[string]any{"status": "suspended"})
	h.must(404, "boosterB", "GET", "/market/booster-invites/"+codeB, nil)
	h.must(404, "boosterB", "POST", "/me/booster-invites/"+codeB+"/accept", map[string]any{"nickname": "小B"})
}
