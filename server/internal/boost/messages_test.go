package boost_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// msgNotices 返回 user 收到的“新消息”通知（新的在前）。
func (h *harness) msgNotices(user string) []map[string]any {
	h.t.Helper()
	var out []map[string]any
	for _, n := range h.must(200, user, "GET", "/me/notifications", nil)["items"].([]any) {
		if n := n.(map[string]any); n["kind"] == "boost.message" {
			out = append(out, n)
		}
	}
	return out
}

func msgs(m map[string]any) []string {
	var out []string
	for _, it := range m["items"].([]any) {
		it := it.(map[string]any)
		out = append(out, it["sender_role"].(string)+":"+it["content"].(string))
	}
	return out
}

func TestMessages(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item()
	oid := h.paidOrder("buyer", item, "白银", "黄金")
	path := me(oid, "/messages")
	con := h.conA(fmt.Sprintf("/boost-orders/%d/messages", oid))

	// 未付款的订单不能发
	unpaid := id(h.order("buyer", item, "白银", "黄金"))
	h.must(409, "buyer", "POST", me(unpaid, "/messages"), map[string]any{"content": "在吗"})
	if m := h.must(200, "buyer", "GET", me(unpaid, "/messages"), nil); m["open"] != false {
		t.Fatalf("unpaid open: %v", m)
	}

	// 校验
	h.must(400, "buyer", "POST", path, map[string]any{"content": "  "})
	h.must(400, "buyer", "POST", path, map[string]any{"content": strings.Repeat("字", 501)})
	h.must(400, "buyer", "POST", path, map[string]any{"images": []string{"https://evil.example/a.png"}})
	h.must(400, "buyer", "POST", path, map[string]any{"images": []string{"a", "b", "c", "d"}})
	// 别人的订单、别的店看不到
	h.must(404, "buyer2", "POST", path, map[string]any{"content": "x"})
	h.must(404, "buyer2", "GET", path, nil)
	h.must(404, "ownerB", "GET", h.conB(fmt.Sprintf("/boost-orders/%d/messages", oid)), nil)

	// 买家先发：店铺成员收到通知；还没打手
	m := h.must(201, "buyer", "POST", path, map[string]any{"content": " 晚上八点后方便上号 "})
	if m["sender_role"] != "buyer" || m["content"] != "晚上八点后方便上号" {
		t.Fatalf("sent: %v", m)
	}
	if n := h.msgNotices("ownerA"); len(n) != 1 || n[0]["title"] != "买家发来新消息" ||
		n[0]["body"] != "王者荣耀 代练 白银→黄金：晚上八点后方便上号" {
		t.Fatalf("owner notices: %v", n)
	}
	// 10 分钟内连发只通知第一条
	h.must(201, "buyer", "POST", path, map[string]any{"content": "验证码会发到我手机"})
	if n := h.msgNotices("ownerA"); len(n) != 1 {
		t.Fatalf("throttle: %v", n)
	}

	// 没接单的打手看不到
	h.must(404, "boosterA", "GET", bo(oid, "/messages"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	if got := msgs(h.must(200, "boosterA", "GET", bo(oid, "/messages"), nil)); len(got) != 2 {
		t.Fatalf("booster sees: %v", got)
	}
	h.must(404, "boosterA2", "GET", bo(oid, "/messages"), nil)

	// 打手发：买家收到
	h.must(201, "boosterA", "POST", bo(oid, "/messages"), map[string]any{"content": "好的，八点上号", "images": []string{h.upload("boosterA")}})
	if n := h.msgNotices("buyer"); len(n) != 1 || n[0]["title"] != "打手发来新消息" {
		t.Fatalf("buyer notices: %v", n)
	}
	// 店铺发：买家和打手收到（打手是第一次收到店铺的）
	h.must(201, "ownerA", "POST", con, map[string]any{"content": "有问题随时找店铺"})
	if n := h.msgNotices("boosterA"); len(n) != 1 || n[0]["title"] != "店铺发来新消息" {
		t.Fatalf("booster notices: %v", n)
	}
	// 买家 10 分钟后再发，打手和店铺都收到
	h.skew.Store(int64(11 * time.Minute))
	h.must(201, "buyer", "POST", path, map[string]any{"images": []string{h.upload("buyer")}})
	if n := h.msgNotices("boosterA"); len(n) != 2 || !strings.HasSuffix(n[0]["body"].(string), "：[图片]") {
		t.Fatalf("booster notices: %v", n)
	}
	if n := h.msgNotices("ownerA"); len(n) != 2 {
		t.Fatalf("owner notices: %v", n)
	}

	// 四方看到同样的消息，按时间正序
	want := "[buyer:晚上八点后方便上号 buyer:验证码会发到我手机 booster:好的，八点上号 shop:有问题随时找店铺 buyer:]"
	for _, view := range []struct{ user, path string }{{"buyer", path}, {"boosterA", bo(oid, "/messages")}, {"ownerA", con}, {"admin", plat(oid, "/messages")}} {
		m := h.must(200, view.user, "GET", view.path, nil)
		if fmt.Sprint(msgs(m)) != want || m["open"] != true {
			t.Fatalf("%s sees %v", view.user, m)
		}
	}
	all := h.must(200, "buyer", "GET", path, nil)["items"].([]any)
	if imgs := all[2].(map[string]any)["images"].([]any); len(imgs) != 1 {
		t.Fatalf("images: %v", all[2])
	}
	// 轮询：after 之后的
	third := uint64(all[2].(map[string]any)["id"].(float64))
	if got := msgs(h.must(200, "buyer", "GET", fmt.Sprintf("%s?after=%d", path, third), nil)); len(got) != 2 || got[0] != "shop:有问题随时找店铺" {
		t.Fatalf("after: %v", got)
	}
	// 平台只读
	h.must(404, "admin", "POST", plat(oid, "/messages"), map[string]any{"content": "x"})

	// 订单结束后 7 天内还能发，之后关闭
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	h.must(201, "buyer", "POST", path, map[string]any{"content": "谢谢"})
	h.skew.Store(int64(8 * 24 * time.Hour))
	h.must(409, "buyer", "POST", path, map[string]any{"content": "还在吗"})
	h.must(409, "ownerA", "POST", con, map[string]any{"content": "在"})
	if m := h.must(200, "buyer", "GET", path, nil); m["open"] != false || len(m["items"].([]any)) != 6 {
		t.Fatalf("closed: %v", m)
	}
}

// 同一个人在同一笔订单里一分钟最多发 20 条；别人不受影响，过一分钟又能发
func TestMessageBurst(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "黄金")
	path := me(oid, "/messages")
	for i := 0; i < 20; i++ {
		h.must(201, "buyer", "POST", path, map[string]any{"content": fmt.Sprintf("第 %d 条", i+1)})
	}
	if m := h.must(400, "buyer", "POST", path, map[string]any{"content": "第 21 条"}); !strings.Contains(m["error"].(string), "发得太快了") {
		t.Fatalf("burst error = %v", m)
	}
	h.must(201, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/messages", oid)), map[string]any{"content": "收到"})
	h.skew.Store(int64(61 * time.Second))
	h.must(201, "buyer", "POST", path, map[string]any{"content": "第 21 条"})
}
