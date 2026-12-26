package boost

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/notify"
)

// 平台群发通知：平台管理员给所有商家成员（店主、管理员、客服）或所有在职打手发一条站内通知，
// 用于规则变更、维护公告、活动通知等。只发站内通知，不发短信；发出后不能撤回。
//
//	商家成员   正常营业（没被暂停）的商家的全部成员，一个人在几家店也只收一条
//	打手       正常营业的商家里状态为“接单中”的打手
const (
	AudienceMerchants = "merchants"
	AudienceBoosters  = "boosters"
)

var audienceSQL = map[string]string{
	AudienceMerchants: `SELECT DISTINCT m.user_id FROM tenant_members m JOIN tenant_profiles p ON p.tenant_id = m.tenant_id WHERE p.status = 'active'`,
	AudienceBoosters: `SELECT DISTINCT b.user_id FROM boosters b JOIN tenant_profiles p ON p.tenant_id = b.tenant_id
 WHERE p.status = 'active' AND b.status = 'active'`,
}

type Broadcast struct {
	ID         uint64    `json:"id"`
	Audience   string    `json:"audience"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Recipients int       `json:"recipients"`
	CreatedAt  time.Time `json:"created_at"`
}

// broadcastBatch 每次插入的通知条数，避免一条 SQL 的占位符太多。
const broadcastBatch = 1000

func (s *Service) audience(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, audience string) ([]uint64, error) {
	rows, err := q.QueryContext(ctx, audienceSQL[audience])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// AudienceCounts 是现在发出去各会有多少人收到，给后台发送前确认用。
func (s *Service) AudienceCounts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for a := range audienceSQL {
		ids, err := s.audience(ctx, s.db, a)
		if err != nil {
			return nil, err
		}
		out[a] = len(ids)
	}
	return out, nil
}

// SendBroadcast 群发并留记录。
func (s *Service) SendBroadcast(ctx context.Context, adminID uint64, audience, title, body string) (Broadcast, error) {
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	switch {
	case audienceSQL[audience] == "":
		return Broadcast{}, invalid("请选择发给商家还是打手")
	case title == "" || utf8.RuneCountInString(title) > 30:
		return Broadcast{}, invalid("标题不能为空，最多 30 个字")
	case body == "" || utf8.RuneCountInString(body) > 500:
		return Broadcast{}, invalid("内容不能为空，最多 500 个字")
	}
	b := Broadcast{Audience: audience, Title: title, Body: body, CreatedAt: s.m.now()}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		ids, err := s.audience(ctx, tx, audience)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return invalid("现在没有可以收到的人")
		}
		b.Recipients = len(ids)
		res, err := tx.ExecContext(ctx, `INSERT INTO platform_broadcasts (audience, title, body, recipients, sent_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			audience, title, body, b.Recipients, adminID, b.CreatedAt)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		b.ID = uint64(id)
		for i := 0; i < len(ids); i += broadcastBatch {
			n := notify.Notice{UserIDs: ids[i:min(i+broadcastBatch, len(ids))], Kind: "platform.broadcast", Title: title, Body: body,
				RefType: "platform_broadcast", RefID: b.ID}
			if err := s.m.cfg.Notify.Send(ctx, tx, n); err != nil {
				return err
			}
		}
		return nil
	})
	return b, err
}

// Broadcasts 最近 50 条发送记录，新的在前。
func (s *Service) Broadcasts(ctx context.Context) ([]Broadcast, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, audience, title, body, recipients, created_at FROM platform_broadcasts ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Broadcast{}
	for rows.Next() {
		var b Broadcast
		if err := rows.Scan(&b.ID, &b.Audience, &b.Title, &b.Body, &b.Recipients, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (m *Module) handleBroadcasts(c *gin.Context) {
	ctx := c.Request.Context()
	items, err := m.Service().Broadcasts(ctx)
	if err != nil {
		writeErr(c, err)
		return
	}
	counts, err := m.Service().AudienceCounts(ctx)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "audience_counts": counts})
}

func (m *Module) handleSendBroadcast(c *gin.Context) {
	var in struct {
		Audience string `json:"audience"`
		Title    string `json:"title"`
		Body     string `json:"body"`
	}
	if !bind(c, &in) {
		return
	}
	b, err := m.Service().SendBroadcast(c.Request.Context(), uid(c), in.Audience, in.Title, in.Body)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, b)
}
