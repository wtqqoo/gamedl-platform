package boost

import (
	"context"
	"database/sql"
	"fmt"

	"gameplatform/internal/market"
	"gameplatform/internal/notify"
)

// 谁会收到通知（操作人自己除外）：
//
//	付款           店铺成员、本店在职打手（有新单可接）
//	派单           打手；买家
//	接单           买家
//	进度、交付     买家
//	验收、自动验收 打手、店铺成员
//	申诉           店铺成员、打手
//	退款、裁定     买家、店铺成员、打手
var noticeText = map[string]struct{ title, body string }{
	"paid":             {"有新的代练订单", "%s，等待接单"},
	"assigned":         {"订单已安排打手", "%s，打手开始代练"},
	"accepted":         {"打手已接单", "%s，打手开始代练"},
	"progress":         {"代练有新进度", "%s，打手上传了进度截图"},
	"delivered":        {"代练已完成，请验收", "%s，确认无误后点击验收；超时未处理将自动验收"},
	"confirmed":        {"买家已验收", "%s，订单完成"},
	"auto_confirmed":   {"订单已自动验收", "%s，订单完成"},
	"disputed":         {"买家发起申诉", "%s，等待平台处理"},
	"refunded":         {"订单已退款", "%s，退款已原路退回"},
	"resolved_release": {"申诉已处理", "%s，平台判定代练已完成"},
}

func (m *Module) notifyEvent(ctx context.Context, tx *sql.Tx, orderID uint64, a Actor, typ string) error {
	text, ok := noticeText[typ]
	if !ok {
		return nil
	}
	var buyer, tenant, boosterUser uint64
	var title string
	if err := tx.QueryRowContext(ctx, `SELECT b.buyer_id, b.tenant_id, IFNULL(u.user_id, 0), b.title
 FROM boost_orders b LEFT JOIN boosters u ON u.id = b.booster_id WHERE b.id = ?`, orderID).Scan(&buyer, &tenant, &boosterUser, &title); err != nil {
		return err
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
	case "accepted", "progress", "delivered":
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
