package boost_test

import (
	"testing"
)

// 有人下了租号单还在付款时，店铺页就显示出租中、报价也不给，免得别的买家填完下单页才被拒。
// 支付单关闭（取消或超时）后马上恢复。
func TestReservedItemShownBusy(t *testing.T) {
	h := setup(t, 0)
	item := h.rentalItem()
	rented := func() any {
		return h.must(200, "", "GET", "/market/shops/a-boost/boost-items", nil)["items"].([]any)[0].(map[string]any)["rented"]
	}
	o := h.must(201, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "hours": 2})
	if r := rented(); r != true {
		t.Fatalf("unpaid order should reserve: rented=%v", r)
	}
	h.must(409, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 1})

	h.must(200, "buyer", "POST", "/pay/orders/"+o["order_no"].(string)+"/cancel", nil)
	if r := rented(); r != false {
		t.Fatalf("after cancel: rented=%v", r)
	}
	h.must(200, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 1})
}
