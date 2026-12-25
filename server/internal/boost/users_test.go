package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestAdminUsers(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	find := func(q string) []any {
		return h.must(200, "admin", "GET", "/admin/users?q="+q, nil)["items"].([]any)
	}

	h.must(403, "ownerA", "GET", "/admin/users", nil)
	if n := len(find("1390000")); n < 8 {
		t.Fatalf("prefix: %d", n)
	}
	owner := find(phones["ownerA"])
	if len(owner) != 1 || fmt.Sprint(owner[0].(map[string]any)["members"]) != "[A（店主）]" {
		t.Fatalf("owner: %v", owner)
	}
	booster := find(phones["boosterA"])
	if len(booster) != 1 || len(booster[0].(map[string]any)["boosters"].([]any)) != 1 {
		t.Fatalf("booster: %v", booster)
	}
	buyer := find(phones["buyer"])[0].(map[string]any)
	if buyer["disabled"] != false || buyer["orders"] != float64(0) {
		t.Fatalf("buyer: %v", buyer)
	}
	bid := id(buyer)
	admin := id(find(phones["admin"])[0].(map[string]any))

	// 停用要写原因；不能停用自己和平台管理员
	h.must(400, "admin", "POST", fmt.Sprintf("/admin/users/%d/disable", bid), map[string]any{"reason": ""})
	h.must(400, "admin", "POST", fmt.Sprintf("/admin/users/%d/disable", admin), map[string]any{"reason": "测试一下"})
	h.must(404, "admin", "POST", "/admin/users/999999/disable", map[string]any{"reason": "测试一下"})
	h.must(200, "buyer", "GET", "/me/boost-orders", nil)
	h.must(204, "admin", "POST", fmt.Sprintf("/admin/users/%d/disable", bid), map[string]any{"reason": "多次恶意申诉"})
	// 停用后马上不能用了
	if code, _ := h.call(h.tok["buyer"], "GET", "/me/boost-orders", nil); code != 401 {
		t.Fatalf("disabled buyer still works: %d", code)
	}
	if u := find(phones["buyer"])[0].(map[string]any); u["disabled"] != true {
		t.Fatalf("not disabled: %v", u)
	}
	login := func() int {
		code, _ := h.call("", "POST", "/auth/login", map[string]string{"username": phones["buyer"], "password": "password123"})
		return code
	}
	if code := login(); code == 200 {
		t.Fatal("disabled buyer can log in")
	}
	h.must(204, "admin", "POST", fmt.Sprintf("/admin/users/%d/enable", bid), nil)
	if u := find(phones["buyer"])[0].(map[string]any); u["disabled"] != false {
		t.Fatalf("not enabled: %v", u)
	}
	if code := login(); code != 200 {
		t.Fatalf("enabled buyer login = %d", code)
	}

	logs := h.must(200, "admin", "GET", "/admin/audit-logs", nil)["items"].([]any)
	var sums []string
	for _, l := range logs {
		if a := l.(map[string]any)["action"]; a == "user.disable" || a == "user.enable" {
			sums = append(sums, fmt.Sprint(l.(map[string]any)["summary"]))
		}
	}
	if len(sums) != 2 || !strings.Contains(strings.Join(sums, "|"), "多次恶意申诉") || !strings.Contains(strings.Join(sums, "|"), phones["buyer"]) {
		t.Fatalf("audit: %v", sums)
	}
}
