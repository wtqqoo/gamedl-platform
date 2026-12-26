package boost_test

import "testing"

func TestOrderListKindFilter(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	h.paidOrder("buyer", h.item(), "白银", "铂金") // 代练，待接单
	h.rentalOrder("buyer", h.rentalItem(), 2)     // 租号，租用中

	kinds := func(m map[string]any) (out []string) {
		for _, it := range m["items"].([]any) {
			out = append(out, it.(map[string]any)["kind"].(string))
		}
		return out
	}
	for _, path := range []string{h.conA("/boost-orders"), "/me/boost-orders", "/admin/boost-orders"} {
		user := map[string]string{h.conA("/boost-orders"): "ownerA", "/me/boost-orders": "buyer", "/admin/boost-orders": "admin"}[path]
		if k := kinds(h.must(200, user, "GET", path, nil)); len(k) != 2 {
			t.Fatalf("%s all: %v", path, k)
		}
		m := h.must(200, user, "GET", path+"?kind=rental", nil)
		if k := kinds(m); len(k) != 1 || k[0] != "rental" {
			t.Fatalf("%s rental: %v", path, k)
		}
		// 标签页数量也只算租号
		counts := m["counts"].(map[string]any)
		if counts["in_progress"] != 1.0 || counts["waiting"] != nil {
			t.Fatalf("%s rental counts: %v", path, counts)
		}
		if k := kinds(h.must(200, user, "GET", path+"?kind=boost&status=waiting", nil)); len(k) != 1 || k[0] != "boost" {
			t.Fatalf("%s boost waiting: %v", path, k)
		}
		if k := kinds(h.must(200, user, "GET", path+"?kind=sale", nil)); len(k) != 0 {
			t.Fatalf("%s sale: %v", path, k)
		}
		h.must(400, user, "GET", path+"?kind=game", nil)
	}
}
