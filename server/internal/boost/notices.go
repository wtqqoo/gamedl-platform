package boost

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"gameplatform/internal/market"
	"gameplatform/internal/notify"
)

// 谁会收到通知（操作人自己除外）：
//
//	付款           店铺成员、本店在职打手（有新单可接）；点名的陪玩单只通知被点的陪玩师
//	派单           打手；买家
//	接单           买家
//	进度、交付     买家
//	申请延期       买家；买家同意或拒绝：店铺成员、打手
//	验收、自动验收 打手、店铺成员
//	申诉           店铺成员、打手
//	退款、裁定     买家、店铺成员、打手
var noticeText = map[string]struct{ title, body string }{
	"paid":             {"有新的代练订单", "%s，等待接单"},
	"assigned":         {"订单已安排打手", "%s，打手开始代练"},
	"accepted":         {"打手已接单", "%s，打手开始代练"},
	"progress":         {"代练有新进度", "%s，打手上传了进度截图"},
	"extend_requested": {"店铺申请延长完成时间", "%s，请到订单里看原因，同意或拒绝"},
	"extend_accepted":  {"买家同意延期", "%s，完成时间已延后"},
	"extend_declined":  {"买家拒绝延期", "%s，完成时间不变"},
	"delivered":        {"代练已完成，请验收", "%s，确认无误后点击验收；超时未处理将自动验收"},
	"confirmed":        {"买家已验收", "%s，订单完成"},
	"auto_confirmed":   {"订单已自动验收", "%s，订单完成"},
	"disputed":         {"买家发起申诉", "%s，等待平台处理"},
	"refunded":         {"订单已退款", "%s，退款已原路退回"},
	"resolved_release": {"申诉已处理", "%s，平台判定代练已完成"},
}

// companionText 是陪玩订单和代练说法不同的通知，其余沿用 noticeText。
var companionText = map[string]struct{ title, body string }{
	"paid":             {"有新的陪玩订单", "%s，等待接单"},
	"assigned":         {"订单已安排陪玩师", "%s，陪玩师会按备注联系你约时间"},
	"accepted":         {"陪玩师已接单", "%s，陪玩师会按备注联系你约时间"},
	"started":          {"陪玩已开始", "%s，陪玩师已开始计时"},
	"delivered":        {"陪玩已结束，请确认", "%s，确认无误后点击验收；超时未处理将自动验收"},
	"resolved_release": {"申诉已处理", "%s，平台判定陪玩已完成"},
}

// rentalText 是租号订单的通知。租号没有打手，付款即发货，结束后由商家验号。
var rentalText = map[string]struct{ title, body string }{
	"paid":             {"有新的租号订单", "%s，账号已自动发给买家"},
	"returned":         {"买家已归还账号，请验号", "%s，请尽快登录检查并修改密码；超时未处理将自动退还押金"},
	"expired":          {"租期已到，请验号", "%s，账号已收回，请尽快登录检查并修改密码；超时未处理将自动退还押金"},
	"deposit_claimed":  {"商家申请扣押金", "%s，等待平台裁定"},
	"resolved_release": {"申诉已处理", "%s，平台判定押金归商家"},
}

// saleText 是卖号订单的通知。卖号没有打手，付款即发货，买家确认收货后成交。
var saleText = map[string]struct{ title, body string }{
	"paid":             {"账号已售出", "%s，账号已自动发给买家，等待买家确认收货"},
	"confirmed":        {"买家已确认收货", "%s，订单完成"},
	"auto_confirmed":   {"订单已自动确认收货", "%s，订单完成"},
	"resolved_release": {"申诉已处理", "%s，平台判定交易完成"},
}

// kindText 按业务取通知文案，没有的沿用 noticeText。
var kindText = map[string]map[string]struct{ title, body string }{KindCompanion: companionText, KindRental: rentalText, KindSale: saleText}

// pushHead 是推到商家群机器人的事件和第一行文字（见 tenantpush）。
var pushHead = map[string]string{
	"paid":             "有新的代练订单，等待接单",
	"disputed":         "买家发起申诉，请尽快处理",
	"refunded":         "订单已退款",
	"resolved_release": "申诉已处理，平台判定代练已完成",
	"confirmed":        "买家已验收，订单完成",
	"auto_confirmed":   "订单已自动验收，订单完成",
	"returned":         "买家已归还账号，请尽快验号并改密码",
	"expired":          "租期已到，请尽快验号并改密码",
}

// yuan 把分写成“¥240”或“¥240.50”。
func yuan(cents int64) string {
	if cents%100 == 0 {
		return fmt.Sprintf("¥%d", cents/100)
	}
	return fmt.Sprintf("¥%d.%02d", cents/100, cents%100)
}

func (m *Module) notifyEvent(ctx context.Context, tx *sql.Tx, orderID uint64, a Actor, typ string) error {
	_, ok := noticeText[typ]
	_, ok2 := companionText[typ]
	_, ok3 := rentalText[typ]
	if !ok && !ok2 && !ok3 {
		return nil
	}
	var buyer, tenant, boosterUser, designatedUser uint64
	var title, orderNo, shop, kind string
	var amount int64
	if err := tx.QueryRowContext(ctx, `SELECT b.buyer_id, b.tenant_id, IFNULL(u.user_id, 0), IFNULL(d.user_id, 0), b.title, b.order_no, b.amount_cents, s.name, b.kind
 FROM boost_orders b JOIN shops s ON s.id = b.shop_id LEFT JOIN boosters u ON u.id = b.booster_id LEFT JOIN boosters d ON d.id = b.designated_booster_id
 WHERE b.id = ?`, orderID).
		Scan(&buyer, &tenant, &boosterUser, &designatedUser, &title, &orderNo, &amount, &shop, &kind); err != nil {
		return err
	}
	text, ok := noticeText[typ]
	if t, ok2 := kindText[kind][typ]; ok2 {
		text, ok = t, true
	}
	if !ok {
		return nil
	}
	if head, ok := pushHead[typ]; ok && m.cfg.Push != nil {
		if kind != KindBoost {
			head = strings.ReplaceAll(head, "代练", KindName(kind))
		}
		if typ == "paid" && hasAccount(kind) {
			head = "有新的" + KindName(kind) + "订单，账号已自动发给买家"
		}
		text := fmt.Sprintf("%s\n店铺：%s\n订单：%s\n金额：%s\n订单号：%s", head, shop, title, yuan(amount), orderNo)
		if err := m.cfg.Push.Enqueue(ctx, tx, tenant, "boost."+typ, text); err != nil {
			return err
		}
	}
	ms := m.cfg.Market.Service()
	staff := func() ([]uint64, error) {
		members, err := ms.ListMembers(ctx, tenant)
		ids := make([]uint64, 0, len(members))
		for _, mb := range members {
			ids = append(ids, mb.UserID)
		}
		return ids, err
	}
	var to []uint64
	add := func(ids ...uint64) { to = append(to, ids...) }
	switch typ {
	case "paid":
		ids, err := staff()
		if err != nil {
			return err
		}
		add(ids...)
		if hasAccount(kind) {
			break // 租号、卖号不用打手
		}
		if designatedUser != 0 {
			add(designatedUser) // 点名单只有被点的陪玩师能接
			break
		}
		bs, err := ms.ListBoosters(ctx, tenant)
		if err != nil {
			return err
		}
		for _, b := range bs {
			if b.Status == market.BoosterActive {
				add(b.UserID)
			}
		}
	case "assigned":
		add(buyer, boosterUser)
	case "accepted", "started", "progress", "delivered", "extend_requested":
		add(buyer)
	case "extend_accepted", "extend_declined":
		ids, err := staff()
		if err != nil {
			return err
		}
		add(ids...)
		add(boosterUser)
	case "returned", "expired":
		ids, err := staff()
		if err != nil {
			return err
		}
		add(ids...)
	case "deposit_claimed":
		add(buyer)
	case "confirmed", "auto_confirmed", "disputed", "refunded", "resolved_release":
		ids, err := staff()
		if err != nil {
			return err
		}
		add(ids...)
		add(boosterUser)
		if typ == "refunded" || typ == "resolved_release" {
			add(buyer)
		}
	}
	return m.cfg.Notify.Send(ctx, tx, notify.Notice{
		UserIDs: to, Kind: "boost." + typ, Title: text.title, Body: fmt.Sprintf(text.body, title),
		RefType: "boost_order", RefID: orderID,
	}, a.UserID)
}
