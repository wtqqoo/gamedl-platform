package boost_test

import (
	"strings"
	"testing"
	"time"
)

// 买家最多 3 笔没付款的订单：付了款、支付超时关闭的不算。防止一个买家下单不付款占住一家店的租号、卖号。
func TestUnpaidOrderLimit(t *testing.T) {
	h := setup(t, 0)
	item := h.item()
	body := map[string]any{"item_id": item, "server": "微信区", "from_rank": "白银", "to_rank": "铂金", "account": account, "note": "晚上打"}

	for i := 0; i < 3; i++ {
		h.order("buyer", item, "白银", "铂金")
	}
	if e := h.must(400, "buyer", "POST", "/market/boost/orders", body); !strings.Contains(e["error"].(string), "3 笔订单还没付款") {
		t.Fatalf("limit: %v", e)
	}
	// 别的买家不受影响
	h.order("buyer2", item, "白银", "铂金")

	// 付掉一笔就能再下一单
	h.paidOrder("buyer2", item, "白银", "铂金")
	var no string
	if err := h.db.QueryRow(`SELECT order_no FROM boost_orders b JOIN users u ON u.id = b.buyer_id WHERE u.phone = ? ORDER BY b.id LIMIT 1`,
		phones["buyer"]).Scan(&no); err != nil {
		t.Fatal(err)
	}
	h.must(200, "buyer", "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, "buyer", "POST", "/pay/mock/"+no+"/confirm", nil)
	h.order("buyer", item, "白银", "铂金")
	h.must(400, "buyer", "POST", "/market/boost/orders", body)

	// 30 分钟没付的支付单过期后不再算（关单任务还没跑也一样）
	h.skew.Store(int64(31 * time.Minute))
	h.order("buyer", item, "白银", "铂金")
}
