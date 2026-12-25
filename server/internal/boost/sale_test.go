package boost_test

import (
	"context"
	"fmt"
	"testing"
	"time"
)

var saleAccount = map[string]string{"account": "wx_sale_acc", "password": "sale-pass-1", "note": "绑定手机可换绑"}

// saleItem 开通卖号并发布一个一口价 100 元的账号。
func (h *harness) saleItem() uint64 {
	h.t.Helper()
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)),
		map[string]any{"boost_enabled": true, "sale_enabled": true})
	return id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "sale", "title": "星耀 V 全英雄号", "active": true,
		"price_cents": 10000, "account": saleAccount,
	}))
}

// saleOrder 下单买号并付款，返回订单 id。
func (h *harness) saleOrder(user string, item uint64) uint64 {
	h.t.Helper()
	o := h.must(201, user, "POST", "/market/boost/orders", map[string]any{"item_id": item})
	no := o["order_no"].(string)
	h.must(200, user, "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, user, "POST", "/pay/mock/"+no+"/confirm", nil)
	return id(o)
}

func TestSaleItem(t *testing.T) {
	h := setup(t, 0)
	sg := fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)
	base := func(kv ...any) map[string]any {
		m := map[string]any{"shop_id": h.shopA, "game_id": h.game, "kind": "sale", "title": "号", "active": true,
			"price_cents": 10000, "account": saleAccount}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base()) // 没开通卖号
	if g := h.must(200, "ownerA", "PUT", h.conA(sg), map[string]any{"sale_enabled": true}); g["sale_enabled"] != true {
		t.Fatalf("shop game: %v", g)
	}
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("account", nil))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("price_cents", 0))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("price_cents", 10_000_001))
	it := h.must(201, "ownerA", "POST", h.conA("/boost-items"), base("hour_price_cents", 500, "deposit_cents", 100))
	if it["kind"] != "sale" || it["price_cents"].(float64) != 10000 || it["has_account"] != true || it["sold"] != false ||
		it["hour_price_cents"].(float64) != 0 || it["deposit_cents"].(float64) != 0 || it["account"] != nil {
		t.Fatalf("item: %v", it)
	}
	it = h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", id(it))), base("account", nil, "price_cents", 8800))
	if it["has_account"] != true || it["price_cents"].(float64) != 8800 {
		t.Fatalf("updated: %v", it)
	}
	if m := h.must(200, "", "GET", "/market/games/wzry/shops", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("shops for game: %v", m)
	}
}

func TestSaleFlow(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.saleItem()

	if q := h.must(200, "", "POST", "/market/boost/quote", map[string]any{"item_id": item}); q["amount_cents"].(float64) != 10000 {
		t.Fatalf("quote: %v", q)
	}
	// 下单后没付款，别人也不能下单
	pending := h.must(201, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "server": "随便"})
	if pending["kind"] != "sale" || pending["amount_cents"].(float64) != 10000 || pending["server"] != "" {
		t.Fatalf("order: %v", pending)
	}
	h.must(409, "buyer2", "POST", "/market/boost/orders", map[string]any{"item_id": item})
	no := pending["order_no"].(string)
	h.must(200, "buyer", "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, "buyer", "POST", "/pay/mock/"+no+"/confirm", nil)
	oid := id(pending)

	// 付款即发货，不进接单池，店铺里也不再列出
	o := h.status("buyer", me(oid, ""), "delivered")
	if o["delivered_at"] == nil || o["auto_accept_at"] == nil {
		t.Fatalf("sale delivered: %v", o)
	}
	if m := h.must(200, "boosterA", "GET", "/booster/pool", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("sale in pool: %v", m)
	}
	h.must(409, "", "POST", "/market/boost/quote", map[string]any{"item_id": item})
	if m := h.must(200, "", "GET", "/market/shops/a-boost/boost-items", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("listing: %v", m)
	}
	if it := h.must(200, "ownerA", "GET", h.conA("/boost-items"), nil)["items"].([]any)[0].(map[string]any); it["sold"] != true {
		t.Fatalf("tenant item: %v", it)
	}
	h.must(400, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", item)), map[string]any{"title": "号", "active": true, "price_cents": 1})
	h.wantNotices("ownerA", "boost.paid")
	h.wantNotices("boosterA")

	// 买家看账号，别人看不到
	cred := h.must(200, "buyer", "GET", me(oid, "/account"), nil)
	if cred["account"] != "wx_sale_acc" || cred["password"] != "sale-pass-1" || cred["note"] != "绑定手机可换绑" {
		t.Fatalf("credential: %v", cred)
	}
	h.must(404, "buyer2", "GET", me(oid, "/account"), nil)
	h.must(409, "buyer", "POST", me(oid, "/return"), nil) // 不是租号

	// 确认收货：100 元抽 5%，95 元到可提现；成交后看不到账号了，也不能再买
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	h.status("buyer", me(oid, ""), "completed")
	h.must(409, "buyer", "GET", me(oid, "/account"), nil)
	h.wantWallet(0, 9500, 0)
	h.wantBooks(500, 10000)
	h.must(409, "buyer2", "POST", "/market/boost/orders", map[string]any{"item_id": item})
	h.wantNotices("ownerA", "boost.confirmed", "boost.paid")
}

func TestSaleAutoConfirmAndDispute(t *testing.T) {
	h := setup(t, 0)
	ctx := context.Background()
	svc := h.bst.Service()
	item := h.saleItem()
	oid := h.saleOrder("buyer", item)

	// 申诉后平台全额退款，账号重新可买
	h.must(200, "buyer", "POST", me(oid, "/dispute"), map[string]any{"note": "登录提示密码错误", "images": []string{h.upload("buyer")}})
	h.must(200, "admin", "POST", plat(oid, "/resolve"), map[string]any{"refund_cents": 10000, "note": "卖家没给对密码"})
	h.status("buyer", me(oid, ""), "refunded")
	h.must(200, "", "POST", "/market/boost/quote", map[string]any{"item_id": item})

	// 72 小时不确认也不申诉，自动确认收货
	oid = h.saleOrder("buyer2", item)
	if r, _ := svc.Sweep(ctx); r.AutoConfirmed != 0 || r.AutoRefunded != 0 {
		t.Fatalf("confirmed too early: %+v", r)
	}
	h.skew.Store(int64(72*time.Hour + time.Minute))
	if r, err := svc.Sweep(ctx); err != nil || r.AutoConfirmed != 1 {
		t.Fatalf("auto confirm: %+v %v", r, err)
	}
	h.status("buyer2", me(oid, ""), "completed")
	h.wantWallet(0, 9500, 0)
}
