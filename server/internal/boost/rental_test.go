package boost_test

import (
	"context"
	"fmt"
	"testing"
	"time"
)

var rentalAccount = map[string]string{"account": "wx_shop_acc", "password": "shop-pass-1", "note": "别改密码"}

// rentalItem 开通租号并发布一个每小时 5 元、一次 1 到 24 小时、押金 50 元的租号商品。
func (h *harness) rentalItem() uint64 {
	h.t.Helper()
	h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)),
		map[string]any{"boost_enabled": true, "rental_enabled": true})
	return id(h.must(201, "ownerA", "POST", h.conA("/boost-items"), map[string]any{
		"shop_id": h.shopA, "game_id": h.game, "kind": "rental", "title": "星耀号出租", "active": true,
		"hour_price_cents": 500, "min_hours": 1, "max_hours": 24, "deposit_cents": 5000, "account": rentalAccount,
	}))
}

// rentalOrder 下单租 hours 小时并付款，返回订单 id。
func (h *harness) rentalOrder(user string, item uint64, hours int) uint64 {
	h.t.Helper()
	o := h.must(201, user, "POST", "/market/boost/orders", map[string]any{"item_id": item, "hours": hours})
	no := o["order_no"].(string)
	h.must(200, user, "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, user, "POST", "/pay/mock/"+no+"/confirm", nil)
	return id(o)
}

func TestRentalItem(t *testing.T) {
	h := setup(t, 0)
	sg := fmt.Sprintf("/shops/%d/games/%d", h.shopA, h.game)
	base := func(kv ...any) map[string]any {
		m := map[string]any{"shop_id": h.shopA, "game_id": h.game, "kind": "rental", "title": "号", "active": true,
			"hour_price_cents": 500, "min_hours": 1, "max_hours": 24, "deposit_cents": 5000, "account": rentalAccount}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base()) // 没开通租号
	h.must(200, "ownerA", "PUT", h.conA(sg), map[string]any{"rental_enabled": true})
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("account", nil))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("account", map[string]string{"account": "x"}))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("max_hours", 169))
	h.must(400, "ownerA", "POST", h.conA("/boost-items"), base("deposit_cents", 500001))
	it := h.must(201, "ownerA", "POST", h.conA("/boost-items"), base())
	if it["kind"] != "rental" || it["has_account"] != true || it["rented"] != false || it["account"] != nil {
		t.Fatalf("item: %v", it)
	}
	// 修改时不传账号就不改，账号密码从不返回
	it = h.must(200, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", id(it))), base("account", nil, "deposit_cents", 0))
	if it["has_account"] != true || it["deposit_cents"].(float64) != 0 {
		t.Fatalf("updated: %v", it)
	}
	if m := h.must(200, "", "GET", "/market/games/wzry/shops", nil); len(m["items"].([]any)) != 1 {
		t.Fatalf("shops for game: %v", m)
	}
}

func TestRentalFlow(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.rentalItem()

	q := h.must(200, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 4})
	if q["amount_cents"].(float64) != 7000 || q["deposit_cents"].(float64) != 5000 {
		t.Fatalf("quote: %v", q)
	}
	h.must(400, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 25})

	// 下单后没付款，别人也不能下单（账号被占着）
	pending := h.must(201, "buyer", "POST", "/market/boost/orders", map[string]any{"item_id": item, "hours": 4})
	if pending["kind"] != "rental" || pending["amount_cents"].(float64) != 7000 || pending["deposit_cents"].(float64) != 5000 {
		t.Fatalf("order: %v", pending)
	}
	h.must(409, "buyer2", "POST", "/market/boost/orders", map[string]any{"item_id": item, "hours": 2})
	no := pending["order_no"].(string)
	h.must(200, "buyer", "POST", "/pay/orders/"+no+"/pay", map[string]any{"channel": "mock"})
	h.must(200, "buyer", "POST", "/pay/mock/"+no+"/confirm", nil)
	oid := id(pending)

	// 付款即开始租期，不进接单池
	o := h.status("buyer", me(oid, ""), "in_progress")
	if o["started_at"] == nil || o["deadline_at"] == nil {
		t.Fatalf("rental started: %v", o)
	}
	if m := h.must(200, "boosterA", "GET", "/booster/pool", nil); len(m["items"].([]any)) != 0 {
		t.Fatalf("rental in pool: %v", m)
	}
	h.must(409, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 1}) // 出租中
	if m := h.must(200, "", "GET", "/market/shops/a-boost/boost-items", nil); m["items"].([]any)[0].(map[string]any)["rented"] != true {
		t.Fatalf("listing: %v", m)
	}
	// 出租中不能改账号密码
	h.must(400, "ownerA", "PUT", h.conA(fmt.Sprintf("/boost-items/%d", item)), map[string]any{"title": "号", "active": true,
		"hour_price_cents": 500, "min_hours": 1, "max_hours": 24, "deposit_cents": 5000, "account": rentalAccount})

	// 只有租客在租期内能看账号
	cred := h.must(200, "buyer", "GET", me(oid, "/account"), nil)
	if cred["account"] != "wx_shop_acc" || cred["password"] != "shop-pass-1" {
		t.Fatalf("credential: %v", cred)
	}
	h.must(404, "buyer2", "GET", me(oid, "/account"), nil)
	h.must(409, "buyer", "POST", me(oid, "/confirm"), nil) // 租号由商家验号，买家不能确认

	h.must(200, "buyer", "POST", me(oid, "/return"), nil)
	h.status("buyer", me(oid, ""), "delivered")
	h.must(409, "buyer", "GET", me(oid, "/account"), nil) // 归还后看不到了
	h.wantNotices("ownerA", "boost.returned", "boost.paid")

	// 商家验号通过，押金原路退回，租金 20 元抽 5% 后 19 元到可提现
	h.must(404, "ownerB", "POST", h.conB(fmt.Sprintf("/boost-orders/%d/release-deposit", oid)), nil)
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/release-deposit", oid)), nil)
	o = h.status("buyer", me(oid, ""), "completed")
	if o["refunded_cents"].(float64) != 5000 {
		t.Fatalf("deposit not refunded: %v", o)
	}
	h.wantWallet(0, 1900, 0)
	h.wantBooks(100, 2000)

	// 账号空出来，可以再租
	h.must(200, "", "POST", "/market/boost/quote", map[string]any{"item_id": item, "hours": 1})
}

func TestRentalExpireAndAutoRelease(t *testing.T) {
	h := setup(t, 0)
	ctx := context.Background()
	svc := h.bst.Service()
	oid := h.rentalOrder("buyer", h.rentalItem(), 2)

	if r, _ := svc.Sweep(ctx); r.RentalsExpired != 0 {
		t.Fatalf("expired too early: %+v", r)
	}
	h.skew.Store(int64(2*time.Hour + time.Minute))
	if r, err := svc.Sweep(ctx); err != nil || r.RentalsExpired != 1 || r.AutoConfirmed != 0 {
		t.Fatalf("expire sweep: %+v %v", r, err)
	}
	h.status("buyer", me(oid, ""), "delivered")
	// 商家 24 小时不验号，自动退押金
	h.skew.Store(int64(27 * time.Hour))
	if r, err := svc.Sweep(ctx); err != nil || r.AutoConfirmed != 1 {
		t.Fatalf("auto release: %+v %v", r, err)
	}
	if o := h.status("buyer", me(oid, ""), "completed"); o["refunded_cents"].(float64) != 5000 {
		t.Fatalf("auto release: %v", o)
	}
}

func TestRentalClaimDeposit(t *testing.T) {
	h := setup(t, 0)
	oid := h.rentalOrder("buyer", h.rentalItem(), 4) // 租金 20 + 押金 50
	path := h.conA(fmt.Sprintf("/boost-orders/%d/claim-deposit", oid))
	h.must(409, "ownerA", "POST", path, map[string]any{"amount_cents": 2000, "note": "皮肤被分解", "images": []string{h.upload("ownerA")}}) // 还在租期
	h.must(200, "buyer", "POST", me(oid, "/return"), nil)

	h.must(400, "ownerA", "POST", path, map[string]any{"amount_cents": 2000}) // 没写原因
	h.must(400, "ownerA", "POST", path, map[string]any{"amount_cents": 0, "note": "金额为 0"})
	h.must(400, "ownerA", "POST", path, map[string]any{"amount_cents": 5001, "note": "太多", "images": []string{h.upload("ownerA")}})
	o := h.must(200, "ownerA", "POST", path, map[string]any{"amount_cents": 2000, "note": "皮肤被分解", "images": []string{h.upload("ownerA")}})
	if o["status"] != "disputed" || o["deposit_claim_cents"].(float64) != 2000 {
		t.Fatalf("claim: %v", o)
	}
	h.wantNotices("buyer", "boost.deposit_claimed")
	// 平台裁定：押金退 30 元，扣的 20 元归商家；商家收入 40 元抽 5%
	h.must(200, "admin", "POST", plat(oid, "/resolve"), map[string]any{"refund_cents": 3000, "note": "截图属实"})
	if o := h.status("buyer", me(oid, ""), "completed"); o["refunded_cents"].(float64) != 3000 {
		t.Fatalf("resolved: %v", o)
	}
	h.wantWallet(0, 3800, 0)
}
