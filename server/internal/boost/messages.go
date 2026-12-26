package boost

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/contact"
	"gameplatform/internal/media"
	"gameplatform/internal/notify"
)

// 订单消息：买家、接单的打手（陪玩师）和店铺成员在订单里沟通，比如约开黑时间、要登录验证码、
// 说明账号问题。平台在申诉时也能看到全部消息。
//
//	谁能发    买家、接单的打手、店铺成员（平台只读）
//	什么时候  付款后到订单结束后 7 天；未付款、已关闭的订单不能发
//	通知      买家发：店铺成员和打手；打手发：买家；店铺发：买家和打手。
//	          同一个人 10 分钟内连发只通知第一条，免得刷屏
//	联系方式  手机号、微信号、QQ 号自动换成“[联系方式已隐藏]”（见 internal/contact）
const (
	MsgBuyer   = "buyer"
	MsgBooster = "booster"
	MsgShop    = "shop"

	msgWindow = 7 * 24 * time.Hour
	msgQuiet  = 10 * time.Minute
	// msgBurst：同一个人在同一笔订单里一分钟最多发这么多条，防止刷屏
	msgBurst    = 20
	msgPageSize = 100
)

type Message struct {
	ID         uint64    `json:"id"`
	SenderRole string    `json:"sender_role"` // buyer | booster | shop
	Content    string    `json:"content"`
	Images     []string  `json:"images"`
	CreatedAt  time.Time `json:"created_at"`
}

type MessageInput struct {
	Content string   `json:"content"`
	Images  []string `json:"images"`
}

// MessagePage 是按时间正序的消息；open 表示现在还能不能发。
type MessagePage struct {
	Items []Message `json:"items"`
	Open  bool      `json:"open"`
}

// msgOpen 说明订单现在能不能发消息。
func (s *Service) msgOpen(o Order) bool {
	switch o.Status {
	case StatusPendingPayment, StatusClosed:
		return false
	case StatusCompleted, StatusRefunded:
		return o.FinishedAt == nil || s.m.now().Before(o.FinishedAt.Add(msgWindow))
	}
	return true
}

// msgOrder 按角色取订单，看不到的订单返回 ErrNotFound。
func (s *Service) msgOrder(ctx context.Context, role string, userID, tenantID, id uint64) (Order, error) {
	switch role {
	case MsgBuyer:
		return s.getOrder(ctx, `WHERE b.id = ? AND b.buyer_id = ?`, id, userID)
	case MsgBooster:
		return s.BoosterOrder(ctx, userID, id)
	case MsgShop:
		return s.TenantOrder(ctx, tenantID, id)
	}
	return s.getOrder(ctx, `WHERE b.id = ?`, id) // 平台
}

// Messages 列出订单消息。after 为 0 时返回最近的 100 条，否则返回 after 之后的（最多 100 条），给前端轮询用。
// role 为空是平台查看。
func (s *Service) Messages(ctx context.Context, role string, userID, tenantID, id, after uint64) (MessagePage, error) {
	o, err := s.msgOrder(ctx, role, userID, tenantID, id)
	if err != nil {
		return MessagePage{}, err
	}
	q := `SELECT id, sender_role, content, images, created_at FROM boost_messages WHERE order_id = ? AND id > ? ORDER BY id LIMIT ?`
	if after == 0 {
		q = `SELECT * FROM (SELECT id, sender_role, content, images, created_at FROM boost_messages
 WHERE order_id = ? AND id > ? ORDER BY id DESC LIMIT ?) t ORDER BY id`
	}
	rows, err := s.db.QueryContext(ctx, q, o.ID, after, msgPageSize)
	if err != nil {
		return MessagePage{}, err
	}
	defer rows.Close()
	pg := MessagePage{Items: []Message{}, Open: s.msgOpen(o)}
	for rows.Next() {
		var m Message
		var images []byte
		if err := rows.Scan(&m.ID, &m.SenderRole, &m.Content, &images, &m.CreatedAt); err != nil {
			return MessagePage{}, err
		}
		m.CreatedAt = m.CreatedAt.UTC()
		m.Images = []string{}
		if len(images) > 0 {
			json.Unmarshal(images, &m.Images)
		}
		pg.Items = append(pg.Items, m)
	}
	return pg, rows.Err()
}

// SendMessage 发一条订单消息，并按上面的规则通知对方。
func (s *Service) SendMessage(ctx context.Context, role string, userID, tenantID, id uint64, in MessageInput) (Message, error) {
	in.Content = strings.TrimSpace(in.Content)
	in.Content, _ = contact.Mask(in.Content) // 不让交换联系方式，防止私下交易
	switch {
	case in.Content == "" && len(in.Images) == 0:
		return Message{}, invalid("请输入消息内容")
	case utf8.RuneCountInString(in.Content) > 500:
		return Message{}, invalid("一条消息最多 500 个字")
	case len(in.Images) > 3:
		return Message{}, invalid("一条消息最多 3 张图片")
	}
	for _, u := range in.Images {
		if u == "" || len(u) > 512 {
			return Message{}, invalid("图片地址不正确")
		}
	}
	if err := s.m.cfg.Media.CheckImages(userID, media.PurposeEvidence, in.Images); err != nil {
		return Message{}, invalid("图片需要通过上传接口上传")
	}
	o, err := s.msgOrder(ctx, role, userID, tenantID, id)
	if err != nil {
		return Message{}, err
	}
	if !s.msgOpen(o) {
		return Message{}, ErrWrongState
	}
	now := s.m.now()
	msg := Message{SenderRole: role, Content: in.Content, Images: in.Images, CreatedAt: now}
	if msg.Images == nil {
		msg.Images = []string{}
	}
	var images any
	if len(in.Images) > 0 {
		b, _ := json.Marshal(in.Images)
		images = string(b)
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var lastMinute int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM boost_messages WHERE order_id = ? AND sender_id = ? AND created_at > ?`,
			o.ID, userID, now.Add(-time.Minute)).Scan(&lastMinute); err != nil {
			return err
		}
		if lastMinute >= msgBurst {
			return errMsgTooFast
		}
		var recent bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM boost_messages WHERE order_id = ? AND sender_id = ? AND created_at > ?)`,
			o.ID, userID, now.Add(-msgQuiet)).Scan(&recent); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO boost_messages (order_id, tenant_id, sender_id, sender_role, content, images, created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?)`, o.ID, o.TenantID, userID, role, in.Content, images, now)
		if err != nil {
			return err
		}
		mid, _ := res.LastInsertId()
		msg.ID = uint64(mid)
		if recent {
			return nil
		}
		return s.notifyMessage(ctx, tx, o, role, userID, in)
	})
	if err != nil {
		return Message{}, err
	}
	return msg, nil
}

var errMsgTooFast = invalid("发得太快了，歇一会儿再发")

func (s *Service) notifyMessage(ctx context.Context, tx *sql.Tx, o Order, role string, userID uint64, in MessageInput) error {
	var booster uint64
	if o.BoosterID != 0 {
		if err := tx.QueryRowContext(ctx, `SELECT user_id FROM boosters WHERE id = ?`, o.BoosterID).Scan(&booster); err != nil {
			return err
		}
	}
	var to []uint64
	if role == MsgBuyer {
		members, err := s.m.cfg.Market.Service().ListMembers(ctx, o.TenantID)
		if err != nil {
			return err
		}
		for _, mb := range members {
			to = append(to, mb.UserID)
		}
		to = append(to, booster)
	} else {
		to = append(to, o.BuyerID)
		if role == MsgShop {
			to = append(to, booster)
		}
	}
	from := map[string]string{MsgBuyer: "买家", MsgBooster: boosterName(o.Kind), MsgShop: "店铺"}[role]
	preview := []rune(in.Content)
	if len(preview) > 40 {
		preview = append(preview[:40], '…')
	}
	if len(preview) == 0 {
		preview = []rune("[图片]")
	}
	return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
		UserIDs: to, Kind: "boost.message", Title: from + "发来新消息",
		Body: fmt.Sprintf("%s：%s", o.Title, string(preview)), RefType: "boost_order", RefID: o.ID,
	}, userID)
}

// boosterName 是订单里打手的叫法。
func boosterName(kind string) string {
	if kind == KindCompanion {
		return "陪玩师"
	}
	return "打手"
}
