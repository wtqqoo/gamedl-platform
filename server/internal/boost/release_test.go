package boost_test

import (
	"strings"
	"testing"
)

func TestBoosterRelease(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	why := map[string]any{"reason": "段位太高打不动，加我微信 abc12345 聊"}

	h.must(404, "boosterA", "POST", bo(oid, "/release"), why) // 还没接
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(400, "boosterA", "POST", bo(oid, "/release"), map[string]any{"reason": "  "})
	h.must(400, "boosterA", "POST", bo(oid, "/release"), map[string]any{"reason": strings.Repeat("忙", 101)})
	h.must(404, "boosterA2", "POST", bo(oid, "/release"), why) // 不是他的单
	h.must(403, "buyer", "POST", bo(oid, "/release"), why)     // 不是打手

	o := h.must(200, "boosterA", "POST", bo(oid, "/release"), why)
	if o["status"] != "waiting" || o["booster_id"] != 0.0 || o["accepted_at"] != nil || o["deadline_at"] != nil {
		t.Fatalf("released order: %v", o)
	}
	// 进度里有原因，联系方式打码
	d := h.must(200, "buyer", "GET", me(oid, ""), nil)
	evs := d["events"].([]any)
	last := evs[len(evs)-1].(map[string]any)
	if last["type"] != "released" || !strings.Contains(last["note"].(string), "段位太高") || strings.Contains(last["note"].(string), "abc12345") {
		t.Fatalf("release event: %v", last)
	}
	// 买家、店主、其他打手收到通知；退单的打手自己没有
	h.wantNotices("buyer", "boost.released", "boost.accepted")
	for _, u := range []string{"ownerA", "boosterA2"} {
		if k := h.must(200, u, "GET", "/me/notifications", nil)["items"].([]any)[0].(map[string]any)["kind"]; k != "boost.released" {
			t.Fatalf("%s latest notice %v", u, k)
		}
	}
	for _, n := range h.must(200, "boosterA", "GET", "/me/notifications", nil)["items"].([]any) {
		if n.(map[string]any)["kind"] == "boost.released" {
			t.Fatal("releasing booster notified")
		}
	}
	// 回到抢单池，别人能接，截止时间重新算；原打手看不到了
	h.must(404, "boosterA", "GET", bo(oid, ""), nil)
	o = h.must(200, "boosterA2", "POST", bo(oid, "/accept"), nil)
	if o["status"] != "in_progress" || o["deadline_at"] == nil {
		t.Fatalf("re-accepted: %v", o)
	}
	// 交付后不能退
	h.must(200, "boosterA2", "POST", bo(oid, "/deliver"), h.shot("boosterA2"))
	h.must(409, "boosterA2", "POST", bo(oid, "/release"), why)

	// 陪玩：开始陪玩之前能退，开始之后不能
	ci := h.companionItem()
	c1 := h.companionOrder("buyer", ci, 2)
	h.must(200, "boosterA", "POST", bo(c1, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(c1, "/release"), map[string]any{"reason": "今晚临时有事"})
	h.must(200, "boosterA", "POST", bo(c1, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(c1, "/start"), nil)
	h.must(400, "boosterA", "POST", bo(c1, "/release"), map[string]any{"reason": "不想陪了"})

	// 点名单不能退
	c2 := h.companionOrder("buyer", ci, 1)
	var aq uint64
	if err := h.db.QueryRow(`SELECT id FROM boosters WHERE nickname = '阿强'`).Scan(&aq); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE boost_orders SET designated_booster_id = ? WHERE id = ?`, aq, c2); err != nil {
		t.Fatal(err)
	}
	h.must(200, "boosterA", "POST", bo(c2, "/accept"), nil)
	h.must(400, "boosterA", "POST", bo(c2, "/release"), map[string]any{"reason": "约不上时间"})

	// 租号不用接单，也就不能退
	r := h.rentalOrder("buyer", h.rentalItem(), 2)
	h.must(404, "boosterA", "POST", bo(r, "/release"), why)
}
