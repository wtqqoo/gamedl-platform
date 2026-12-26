package boost_test

import (
	"testing"
)

// 买家取消没付款的订单（取消支付单）：订单显示已关闭，占住的租号马上放出来，别人能租。
func TestCancelUnpaidOrder(t *testing.T) {
	h := setup(t, 0)
	item := h.rentalItem()
	o := h.must(201, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "hours": 2})
	no := o["order_no"].(string)
	// 没付款也占着号：别人下不了单
	h.must(409, "buyer2", "POST", "/market/boost/orders", map[string]any{"item_id": item, "hours": 1})
	// 别人不能取消
	h.must(404, "buyer2", "POST", "/pay/orders/"+no+"/cancel", nil)

	h.must(200, "buyer", "POST", "/pay/orders/"+no+"/cancel", nil)
	h.status("buyer", me(id(o), ""), "closed")
	l := h.must(200, "buyer", "GET", "/me/boost-orders?status=closed", nil)
	if items := l["items"].([]any); len(items) != 1 || items[0].(map[string]any)["status"] != "closed" {
		t.Fatalf("closed list: %v", l)
	}
	if n := h.must(200, "buyer", "GET", "/me/boost-orders?status=pending_payment", nil)["items"].([]any); len(n) != 0 {
		t.Fatalf("still pending: %v", n)
	}
	// 号放出来了，别人可以租
	h.rentalOrder("buyer2", item, 1)
	// 已取消的不能再付款
	h.must(409, "buyer", "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
}
