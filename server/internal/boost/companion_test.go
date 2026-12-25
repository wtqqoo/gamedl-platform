package boost_test

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// companionItem 开通陪玩并发布一个每小时 30 元、一次 1 到 4 小时的陪玩商品。
func (h *harness) companionItem() uint64 {
	h.t.Helper()
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)),
		map[string]any{"boost_enabled": true, "companion_enabled": true})
	return id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "companion", "title": "王者陪玩", "active": true,
		"hour_price_cents": 3000, "min_hours": 1, "max_hours": 4,
		// 陪玩不需要这些，传了也会被忽略
		"require_account": true, "step_prices": map[string]int64{"黄金": 1},
	}))
}

func (h *harness) companionOrder(user string, item uint64, hours int) uint64 {
	h.t.Helper()
	o := h.must(201, user, "POST", "/market/boost/orders", map[string]any{
		"item_id": item, "server": "微信区", "hours": hours, "note": "游戏昵称 小李，今晚 8 点后",
	})
	no := o["order_no"].(string)
	h.must(200, user, "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, user, "POST", "/pay/mock/"+no+"/confirm", nil)
	return id(o)
}

func TestCompanionItem(t *testing.T) {
	h := setup(t, 0)
	sg := fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)
	base := func(kv ...any) map[string]any {
		m := map[string]any{"shop_id": h.shopA, "game_id": h.game, "kind": "companion", "title": "陪玩", "active": true,
			"hour_price_cents": 3000, "min_hours": 1, "max_hours": 4}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	// 店铺没开通陪玩时不能发布
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base())
	h.must(200, "ownerA", "PUT", h.conA(sg), map[string]any{"companion_enabled": true})
	if m := h.must(200, "", "GET", "/market/shops/a-boost", nil); m["games"].([]any)[0].(map[string]any)["companion_enabled"] != true {
		t.Fatalf("shop games: %v", m)
	}
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("hour_price_cents", 0))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("min_hours", 0))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("min_hours", 5))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("max_hours", 13))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("kind", "rental"))

	it := h.must(201, "ownerA", "POST", h.conA("/boost-items"), base("require_account", true))
	if it["kind"] != "companion" || it["require_account"] != false || len(it["step_prices"].(map[string]any)) != 0 {
		t.Fatalf("item: %v", it)
	}
	// 修改时类型不变
	it = h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", id(it))), base("kind", "boost", "hour_price_cents", 4000))
	if it["kind"] != "companion" || it["hour_price_cents"].(float64) != 4000 {
		t.Fatalf("updated: %v", it)
	}
	// 只开陪玩、不开代练的店铺也出现在游戏的店铺列表里
	h.must(200, "ownerA", "PUT", h.conA(sg), map[string]any{"companion_enabled": true, "boost_enabled": false})
	if m := h.must(200, "", "GET", "/market/games/wzry/shops", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("shops for game: %v", m)
	}
}

func TestCompanionQuoteAndOrder(t *testing.T) {
	h := setup(t, 0)
	item := h.companionItem()
	boostItem := h.item()

	q := h.must(200, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 3})
	if q["amount_cents"].(float64) != 9000 || q["steps"].(float64) != 3 || q["promised_hours"].(float64) != 27 {
		t.Fatalf("quote: %v", q)
	}
	h.must(400, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 5})
	// 代练商品不能按小时报价，陪玩商品不能按段位报价
	h.must(404, "", "POST", "/market/boost/quote", map[string]any{"item_id": boostItem, "hours": 2})
	h.must(404, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "from_rank": "白银", "to_rank": "黄金"})

	// 备注必填（陪玩师靠它联系买家）
	h.must(400, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "微信区", "hours": 2})
	h.must(400, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "微信区", "hours": 0, "note": "x"})
	o := h.must(201, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "微信区", "hours": 2, "note": "昵称 小李"})
	if o["kind"] != "companion" || o["title"] != "王者荣耀 陪玩 2 小时" || o["amount_cents"].(float64) != 6000 ||
		o["steps"].(float64) != 2 || o["from_rank"] != "" || o["has_account"] != false {
		t.Fatalf("order: %v", o)
	}

	// 店铺关掉陪玩后不能再下单
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)), map[string]any{"boost_enabled": true})
	h.must(404, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "微信区", "hours": 2, "note": "x"})
}

func TestCompanionFlow(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	boostOrder := h.paidOrder("buyer", h.item(), "白银", "黄金")
	oid := h.companionOrder("buyer", h.companionItem(), 2) // 60 元

	h.must(404, "boosterA", "POST", bo(oid, "/start"), nil) // 没接单，还不是自己的单
	o := h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	accepted, _ := time.Parse(time.RFC3339, o["accepted_at"].(string))
	deadline, _ := time.Parse(time.RFC3339, o["deadline_at"].(string))
	if d := deadline.Sub(accepted); d < 25*time.Hour || d > 27*time.Hour {
		t.Fatalf("deadline = accepted + %v, want 26h", d)
	}
	h.must(404, "boosterA2", "POST", bo(oid, "/start"), nil) // 不是自己的单
	// 没开始不能结束
	h.must(400, "boosterA", "POST", bo(oid, "/deliver"), map[string]any{"note": "打完了"})
	o = h.must(200, "boosterA", "POST", bo(oid, "/start"), nil)
	if o["started_at"] == nil {
		t.Fatalf("started: %v", o)
	}
	h.must(409, "boosterA", "POST", bo(oid, "/start"), nil) // 只能开始一次
	// 结束陪玩截图可选
	o = h.must(200, "boosterA", "POST", bo(oid, "/deliver"), map[string]any{"note": "陪了 2 小时，赢 5 把"})
	autoAt, _ := time.Parse(time.RFC3339, o["auto_accept_at"].(string))
	if o["status"] != "delivered" || autoAt.Sub(time.Now()) > 25*time.Hour {
		t.Fatalf("delivered: %v", o)
	}
	h.wantNotices("buyer", "boost.delivered", "boost.started", "boost.accepted")
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	h.status("buyer", me(oid, ""), "completed")
	h.wantWallet(2000, 5700, 0) // 代练 20 元还在冻结；陪玩 60 元抽 5% 后 57 元到可提现
	h.wantBooks(300, 8000)

	// 代练订单没有“开始”，交付仍然必须有截图
	h.must(200, "boosterA", "POST", bo(boostOrder, "/accept"), nil)
	h.must(409, "boosterA", "POST", bo(boostOrder, "/start"), nil)
	h.must(400, "boosterA", "POST", bo(boostOrder, "/deliver"), map[string]any{"note": "没截图"})
}

func TestCompanionAutoAccept(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.companionOrder("buyer", h.companionItem(), 1)
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/start"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), nil)
	// 陪玩 24 小时自动验收（代练是 72 小时）
	h.skew.Store(int64(25 * time.Hour))
	if r, err := h.bst.Service().Sweep(context.Background()); err != nil || r.AutoConfirmed != 1 {
		t.Fatalf("sweep: %+v %v", r, err)
	}
	h.status("buyer", me(oid, ""), "completed")
}
