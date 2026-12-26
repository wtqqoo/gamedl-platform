package boost_test

import (
	"fmt"
	"strings"
	"testing"
)

// 租号归还后商家改了密码，只把新密码存回来：账号和备注不变，下一位租客看到新密码；有人正在租时不能改。
func TestUpdateRentalPassword(t *testing.T) {
	h := setup(t, 0)
	item := h.rentalItem()
	path := h.conA(fmt.Sprintf("/boost-items/%d/password", item))

	oid := h.rentalOrder("buyer", item, 2)
	if e := h.must(400, "ownerA", "PUT", path, map[string]any{"password": "new-pass-2"}); !strings.Contains(e["error"].(string), "正在租用") {
		t.Fatalf("renting: %v", e)
	}
	h.must(200, "buyer", "POST", me(oid, "/return"), nil)

	// 待验号时就能改
	h.must(400, "ownerA", "PUT", path, map[string]any{"password": "  "})
	h.must(404, "ownerB", "PUT", h.conB(fmt.Sprintf("/boost-items/%d/password", item)), map[string]any{"password": "x"})
	if it := h.must(200, "ownerA", "PUT", path, map[string]any{"password": "new-pass-2"}); it["has_account"] != true || it["account"] != nil {
		t.Fatalf("item: %v", it)
	}
	if logs, _ := h.logs("ownerA", h.conA("/audit-logs")); logs[0]["action"] != "item.password" || logs[0]["summary"] != "修改租号《星耀号出租》的登录密码" ||
		strings.Contains(fmt.Sprint(logs[0]), "new-pass-2") {
		t.Fatalf("audit: %v", logs[0])
	}
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/release-deposit", oid)), nil)

	// 下一位租客拿到新密码，账号和备注不变
	o2 := h.rentalOrder("buyer2", item, 1)
	acc := h.must(200, "buyer2", "GET", me(o2, "/account"), nil)
	if acc["account"] != rentalAccount["account"] || acc["password"] != "new-pass-2" || acc["note"] != rentalAccount["note"] {
		t.Fatalf("account: %v", acc)
	}

	// 卖号不能这样改
	sale := h.saleItem()
	h.must(400, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d/password", sale)), map[string]any{"password": "x"})
}
