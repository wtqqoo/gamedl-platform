package boost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/contact"
	"gameplatform/internal/market"
	"gameplatform/internal/notify"
)

// 售前咨询：买家下单前在店铺页点“咨询商家”问问题（能不能打某个英雄、什么时候能开始），
// 店铺成员在商家后台“咨询”页回复。每个买家和每家店只有一段对话，接着上次聊。
//
//	谁能发    买家（登录即可，不用下单）、店铺成员（客服及以上）
//	通知      对方没有未读时发一条通知，有未读就不再重复通知，免得刷屏；
//	          买家发起的第一条未读还会推到商家群机器人
//	联系方式  手机号、微信号、QQ 号自动隐藏，和订单消息一样（见 internal/contact）
//	频率      同一个人在一段对话里每分钟最多 20 条
const (
	consultMaxLen   = 500
	consultPerMin   = 20
	consultPageSize = 100
	consultListSize = 100
)

// Consult 是一段咨询对话的概要。买家列表里有店铺信息，商家列表里有买家名字。
type Consult struct {
	ID            uint64    `json:"id"`
	ShopID        uint64    `json:"shop_id"`
	ShopSlug      string    `json:"shop_slug"`
	ShopName      string    `json:"shop_name"`
	ShopLogoURL   string    `json:"shop_logo_url"`
	BuyerName     string    `json:"buyer_name,omitempty"`
	LastPreview   string    `json:"last_preview"`
	LastMessageAt time.Time `json:"last_message_at"`
	Unread        int       `json:"unread"` // 看的这一方的未读数
}

// ConsultPage 是一段对话的消息（按时间正序）。买家第一次打开、还没说过话时 Consult.ID 为 0。
type ConsultPage struct {
	Consult Consult   `json:"consult"`
	Items   []Message `json:"items"`
}

// ---------- 买家 ----------

// consultShop 取买家要咨询的店铺。
func (s *Service) consultShop(ctx context.Context, shopID uint64) (Consult, uint64, error) {
	var c Consult
	var tenantID uint64
	err := s.db.QueryRowContext(ctx, `SELECT id, tenant_id, slug, name, logo_url FROM shops WHERE id = ?`, shopID).
		Scan(&c.ShopID, &tenantID, &c.ShopSlug, &c.ShopName, &c.ShopLogoURL)
	return c, tenantID, mapErr(err)
}

// BuyerConsult 返回买家和这家店的对话，并把买家的未读清零。after 用法同订单消息。
func (s *Service) BuyerConsult(ctx context.Context, buyerID, shopID, after uint64) (ConsultPage, error) {
	c, _, err := s.consultShop(ctx, shopID)
	if err != nil {
		return ConsultPage{}, err
	}
	pg := ConsultPage{Consult: c, Items: []Message{}}
	err = s.db.QueryRowContext(ctx, `SELECT id, last_preview, last_message_at FROM shop_consults WHERE shop_id = ? AND buyer_id = ?`, shopID, buyerID).
		Scan(&pg.Consult.ID, &pg.Consult.LastPreview, &pg.Consult.LastMessageAt)
	if errors.Is(err, sql.ErrNoRows) {
		return pg, nil
	}
	if err != nil {
		return pg, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE shop_consults SET buyer_unread = 0 WHERE id = ? AND buyer_unread > 0`, pg.Consult.ID); err != nil {
		return pg, err
	}
	pg.Items, err = s.consultMessages(ctx, pg.Consult.ID, after)
	return pg, err
}

// MyConsults 列出买家的咨询，最近有消息的在前。
func (s *Service) MyConsults(ctx context.Context, buyerID uint64) ([]Consult, error) {
	return s.listConsults(ctx, `c.buyer_id = ?`, buyerID, "c.buyer_unread")
}

// BuyerSendConsult 买家发一条咨询，第一次发时建立对话。
func (s *Service) BuyerSendConsult(ctx context.Context, buyerID, shopID uint64, content string) (Message, error) {
	content, err := cleanConsult(content)
	if err != nil {
		return Message{}, err
	}
	c, tenantID, err := s.consultShop(ctx, shopID)
	if err != nil {
		return Message{}, err
	}
	now := s.m.now()
	var msg Message
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_consults (shop_id, tenant_id, buyer_id, last_message_at, created_at) VALUES (?, ?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE id = id`, shopID, tenantID, buyerID, now, now); err != nil {
			return err
		}
		var id uint64
		var shopUnread int
		if err := tx.QueryRowContext(ctx, `SELECT id, shop_unread FROM shop_consults WHERE shop_id = ? AND buyer_id = ? FOR UPDATE`, shopID, buyerID).
			Scan(&id, &shopUnread); err != nil {
			return err
		}
		if msg, err = s.addConsultMessage(ctx, tx, id, buyerID, MsgBuyer, content, now); err != nil {
			return err
		}
		if shopUnread > 0 {
			return nil // 店铺还没看上一条，不重复通知
		}
		var buyerName string
		if err := tx.QueryRowContext(ctx, `SELECT display_name FROM users WHERE id = ?`, buyerID).Scan(&buyerName); err != nil {
			return err
		}
		members, err := s.m.cfg.Market.Service().ListMembers(ctx, tenantID)
		if err != nil {
			return err
		}
		to := make([]uint64, 0, len(members))
		for _, mb := range members {
			to = append(to, mb.UserID)
		}
		if err := s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: to, Kind: "consult.buyer", Title: "有买家咨询",
			Body: fmt.Sprintf("%s 在 %s 问：%s", nameOr(buyerName, "买家"), c.ShopName, preview(content, 40)), RefType: "shop_consult", RefID: id,
		}, buyerID); err != nil {
			return err
		}
		if s.m.cfg.Push != nil {
			text := fmt.Sprintf("有买家咨询，请到商家后台“咨询”回复\n店铺：%s\n内容：%s", c.ShopName, preview(content, 60))
			return s.m.cfg.Push.Enqueue(ctx, tx, tenantID, "consult.buyer", text)
		}
		return nil
	})
	return msg, err
}

// ---------- 店铺 ----------

// TenantConsults 列出商家收到的咨询，最近有消息的在前。
func (s *Service) TenantConsults(ctx context.Context, tenantID uint64) ([]Consult, error) {
	return s.listConsults(ctx, `c.tenant_id = ?`, tenantID, "c.shop_unread")
}

// tenantConsult 取商家的一段对话，别家的返回 ErrNotFound。
func (s *Service) tenantConsult(ctx context.Context, tenantID, id uint64) (Consult, error) {
	cs, err := s.listConsults(ctx, `c.tenant_id = ? AND c.id = ?`, tenantID, "c.shop_unread", id)
	if err != nil {
		return Consult{}, err
	}
	if len(cs) == 0 {
		return Consult{}, ErrNotFound
	}
	return cs[0], nil
}

// TenantConsult 返回一段对话的消息，并把店铺的未读清零。
func (s *Service) TenantConsult(ctx context.Context, tenantID, id, after uint64) (ConsultPage, error) {
	c, err := s.tenantConsult(ctx, tenantID, id)
	if err != nil {
		return ConsultPage{}, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE shop_consults SET shop_unread = 0 WHERE id = ? AND shop_unread > 0`, id); err != nil {
		return ConsultPage{}, err
	}
	c.Unread = 0
	items, err := s.consultMessages(ctx, id, after)
	return ConsultPage{Consult: c, Items: items}, err
}

// TenantReplyConsult 店铺成员回复咨询。
func (s *Service) TenantReplyConsult(ctx context.Context, tenantID, userID, id uint64, content string) (Message, error) {
	content, err := cleanConsult(content)
	if err != nil {
		return Message{}, err
	}
	c, err := s.tenantConsult(ctx, tenantID, id)
	if err != nil {
		return Message{}, err
	}
	now := s.m.now()
	var msg Message
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var buyerID uint64
		var buyerUnread int
		if err := tx.QueryRowContext(ctx, `SELECT buyer_id, buyer_unread FROM shop_consults WHERE id = ? FOR UPDATE`, id).Scan(&buyerID, &buyerUnread); err != nil {
			return err
		}
		if msg, err = s.addConsultMessage(ctx, tx, id, userID, MsgShop, content, now); err != nil {
			return err
		}
		if buyerUnread > 0 {
			return nil
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: []uint64{buyerID}, Kind: "consult.reply", Title: c.ShopName + " 回复了你的咨询",
			Body: preview(content, 40), RefType: "consult_shop", RefID: c.ShopID, // 买家按店铺打开对话
		}, userID)
	})
	return msg, err
}

// ---------- 共用 ----------

func cleanConsult(content string) (string, error) {
	content = strings.TrimSpace(content)
	content, _ = contact.Mask(content)
	switch {
	case content == "":
		return "", invalid("请输入消息内容")
	case utf8.RuneCountInString(content) > consultMaxLen:
		return "", invalid(fmt.Sprintf("一条消息最多 %d 个字", consultMaxLen))
	}
	return content, nil
}

// addConsultMessage 在对话里加一条消息，更新预览和对方的未读数。调用前已经锁住对话。
func (s *Service) addConsultMessage(ctx context.Context, tx *sql.Tx, id, senderID uint64, role, content string, now time.Time) (Message, error) {
	var recent int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_consult_messages WHERE consult_id = ? AND sender_id = ? AND created_at > ?`,
		id, senderID, now.Add(-time.Minute)).Scan(&recent); err != nil {
		return Message{}, err
	}
	if recent >= consultPerMin {
		return Message{}, invalid("发得太快了，请稍后再发")
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO shop_consult_messages (consult_id, sender_id, sender_role, content, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, senderID, role, content, now)
	if err != nil {
		return Message{}, err
	}
	unread := "shop_unread"
	if role == MsgShop {
		unread = "buyer_unread"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shop_consults SET last_preview = ?, last_message_at = ?, `+unread+` = `+unread+` + 1 WHERE id = ?`,
		preview(content, 40), now, id); err != nil {
		return Message{}, err
	}
	mid, _ := res.LastInsertId()
	return Message{ID: uint64(mid), SenderRole: role, Content: content, Images: []string{}, CreatedAt: now.UTC()}, nil
}

func (s *Service) consultMessages(ctx context.Context, id, after uint64) ([]Message, error) {
	q := `SELECT id, sender_role, content, created_at FROM shop_consult_messages WHERE consult_id = ? AND id > ? ORDER BY id LIMIT ?`
	if after == 0 {
		q = `SELECT * FROM (SELECT id, sender_role, content, created_at FROM shop_consult_messages WHERE consult_id = ? AND id > ? ORDER BY id DESC LIMIT ?) t ORDER BY id`
	}
	rows, err := s.db.QueryContext(ctx, q, id, after, consultPageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		m := Message{Images: []string{}}
		if err := rows.Scan(&m.ID, &m.SenderRole, &m.Content, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.CreatedAt = m.CreatedAt.UTC()
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) listConsults(ctx context.Context, where string, arg any, unreadCol string, more ...any) ([]Consult, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.shop_id, s.slug, s.name, s.logo_url, IFNULL(u.display_name, ''), c.last_preview, c.last_message_at, `+unreadCol+`
 FROM shop_consults c JOIN shops s ON s.id = c.shop_id LEFT JOIN users u ON u.id = c.buyer_id
 WHERE `+where+` ORDER BY c.last_message_at DESC, c.id DESC LIMIT `+strconv.Itoa(consultListSize), append([]any{arg}, more...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Consult{}
	for rows.Next() {
		var c Consult
		if err := rows.Scan(&c.ID, &c.ShopID, &c.ShopSlug, &c.ShopName, &c.ShopLogoURL, &c.BuyerName, &c.LastPreview, &c.LastMessageAt, &c.Unread); err != nil {
			return nil, err
		}
		c.LastMessageAt = c.LastMessageAt.UTC()
		c.BuyerName = nameOr(c.BuyerName, "买家")
		if unreadCol == "c.buyer_unread" {
			c.BuyerName = "" // 买家自己的列表不用显示自己
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func preview(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func nameOr(name, fallback string) string {
	if strings.TrimSpace(name) == "" {
		return fallback
	}
	return name
}

// ---------- 接口 ----------

func (m *Module) handleMyConsults(c *gin.Context) {
	cs, err := m.Service().MyConsults(c.Request.Context(), uid(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": cs})
}

func (m *Module) handleBuyerConsult(c *gin.Context) {
	shopID, ok := idParam(c)
	if !ok {
		return
	}
	after, _ := strconv.ParseUint(c.Query("after"), 10, 64)
	pg, err := m.Service().BuyerConsult(c.Request.Context(), uid(c), shopID, after)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, pg)
}

type consultReq struct {
	Content string `json:"content"`
}

func (m *Module) handleBuyerSendConsult(c *gin.Context) {
	shopID, ok := idParam(c)
	if !ok {
		return
	}
	var req consultReq
	if !bind(c, &req) {
		return
	}
	msg, err := m.Service().BuyerSendConsult(c.Request.Context(), uid(c), shopID, req.Content)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, msg)
}

func (m *Module) handleTenantConsults(c *gin.Context) {
	cs, err := m.Service().TenantConsults(c.Request.Context(), market.TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": cs})
}

func (m *Module) handleTenantConsult(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	after, _ := strconv.ParseUint(c.Query("after"), 10, 64)
	pg, err := m.Service().TenantConsult(c.Request.Context(), market.TenantFrom(c), id, after)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, pg)
}

func (m *Module) handleTenantReplyConsult(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req consultReq
	if !bind(c, &req) {
		return
	}
	msg, err := m.Service().TenantReplyConsult(c.Request.Context(), market.TenantFrom(c), uid(c), id, req.Content)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, msg)
}
