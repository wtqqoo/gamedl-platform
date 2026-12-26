package boost

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/media"
	"gameplatform/internal/notify"

	"github.com/gin-gonic/gin"
)

// 意见反馈：用户（买家、打手、店主都行）在 App 的“我的 → 意见反馈”里给平台提建议、报问题、投诉，
// 可以附截图。平台在后台看到并回复，用户收到站内通知。应用市场上架也要求有反馈渠道。
//
//	每人每天最多提 5 条；内容 5 到 1000 字；截图最多 4 张
//	平台回复后状态变成“已回复”，可以再改回复

const (
	FeedbackOpen    = "open"
	FeedbackReplied = "replied"

	feedbackDailyLimit = 5
)

var feedbackCategories = []string{"bug", "suggest", "complaint", "other"}

type Feedback struct {
	ID        uint64     `json:"id"`
	UserID    uint64     `json:"user_id"`
	Phone     string     `json:"phone,omitempty"` // 只在平台后台返回
	Category  string     `json:"category"`
	Content   string     `json:"content"`
	Images    []string   `json:"images"`
	Status    string     `json:"status"`
	Reply     string     `json:"reply"`
	RepliedAt *time.Time `json:"replied_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type FeedbackInput struct {
	Category string   `json:"category"`
	Content  string   `json:"content"`
	Images   []string `json:"images"`
}

// SubmitFeedback 提交一条反馈。
func (s *Service) SubmitFeedback(ctx context.Context, userID uint64, in FeedbackInput) (Feedback, error) {
	in.Content = strings.TrimSpace(in.Content)
	n := utf8.RuneCountInString(in.Content)
	switch {
	case !slices.Contains(feedbackCategories, in.Category):
		return Feedback{}, invalid("请选择反馈类型")
	case n < 5 || n > 1000:
		return Feedback{}, invalid("请写 5 到 1000 个字，说清楚遇到了什么问题")
	case len(in.Images) > 4:
		return Feedback{}, invalid("截图最多 4 张")
	}
	if err := s.m.cfg.Media.CheckImages(userID, media.PurposeEvidence, in.Images); err != nil {
		return Feedback{}, invalid("图片需要通过上传接口上传")
	}
	now := s.m.now()
	var today int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM feedback WHERE user_id = ? AND created_at > ?`, userID, now.Add(-24*time.Hour)).Scan(&today); err != nil {
		return Feedback{}, err
	}
	if today >= feedbackDailyLimit {
		return Feedback{}, invalid("今天已经提交了 5 条反馈，我们会尽快处理，明天再来吧")
	}
	var images any
	if len(in.Images) > 0 {
		b, _ := json.Marshal(in.Images)
		images = string(b)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO feedback (user_id, category, content, images, status, created_at) VALUES (?, ?, ?, ?, 'open', ?)`,
		userID, in.Category, in.Content, images, now)
	if err != nil {
		return Feedback{}, err
	}
	id, _ := res.LastInsertId()
	return s.getFeedback(ctx, `WHERE f.id = ?`, false, id)
}

const feedbackCols = `f.id, f.user_id, IFNULL(u.phone, ''), f.category, f.content, f.images, f.status, f.reply, f.replied_at, f.created_at
 FROM feedback f LEFT JOIN users u ON u.id = f.user_id `

func scanFeedback(sc interface{ Scan(...any) error }, withPhone bool) (Feedback, error) {
	var f Feedback
	var images []byte
	var replied sql.NullTime
	if err := sc.Scan(&f.ID, &f.UserID, &f.Phone, &f.Category, &f.Content, &images, &f.Status, &f.Reply, &replied, &f.CreatedAt); err != nil {
		return Feedback{}, err
	}
	if !withPhone {
		f.Phone = ""
	}
	f.Images = []string{}
	if len(images) > 0 {
		json.Unmarshal(images, &f.Images)
	}
	f.RepliedAt = timePtr(replied)
	return f, nil
}

func (s *Service) getFeedback(ctx context.Context, where string, withPhone bool, args ...any) (Feedback, error) {
	f, err := scanFeedback(s.db.QueryRowContext(ctx, `SELECT `+feedbackCols+where, args...), withPhone)
	return f, mapErr(err)
}

func (s *Service) listFeedback(ctx context.Context, where string, args []any, withPhone bool, beforeID uint64, limit int) ([]Feedback, bool, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if beforeID > 0 {
		where += ` AND f.id < ?`
		args = append(args, beforeID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+feedbackCols+where+` ORDER BY f.id DESC LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Feedback{}
	for rows.Next() {
		f, err := scanFeedback(rows, withPhone)
		if err != nil {
			return nil, false, err
		}
		out = append(out, f)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, rows.Err()
}

// MyFeedback 列出自己提交的反馈，新的在前。
func (s *Service) MyFeedback(ctx context.Context, userID, beforeID uint64, limit int) ([]Feedback, bool, error) {
	return s.listFeedback(ctx, `WHERE f.user_id = ?`, []any{userID}, false, beforeID, limit)
}

// AdminFeedback 平台后台的反馈列表，status 为空是全部。带手机号方便联系。
func (s *Service) AdminFeedback(ctx context.Context, status string, beforeID uint64, limit int) ([]Feedback, bool, error) {
	where, args := `WHERE 1 = 1`, []any{}
	if status != "" {
		where += ` AND f.status = ?`
		args = append(args, status)
	}
	return s.listFeedback(ctx, where, args, true, beforeID, limit)
}

// ReplyFeedback 平台回复反馈（可以改回复），通知提交的人。
func (s *Service) ReplyFeedback(ctx context.Context, adminID, id uint64, reply string) (Feedback, error) {
	reply = strings.TrimSpace(reply)
	if reply == "" || utf8.RuneCountInString(reply) > 1000 {
		return Feedback{}, invalid("回复不能为空，最多 1000 个字")
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var userID uint64
		if err := tx.QueryRowContext(ctx, `SELECT user_id FROM feedback WHERE id = ? FOR UPDATE`, id).Scan(&userID); err != nil {
			return mapErr(err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE feedback SET status = 'replied', reply = ?, replied_by = ?, replied_at = ? WHERE id = ?`,
			reply, adminID, s.m.now(), id); err != nil {
			return err
		}
		body := []rune(reply)
		if len(body) > 60 {
			body = append(body[:60], '…')
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
			UserIDs: []uint64{userID}, Kind: "feedback.replied", Title: "平台回复了你的反馈", Body: string(body),
			RefType: "feedback", RefID: id,
		}, adminID)
	})
	if err != nil {
		return Feedback{}, err
	}
	return s.getFeedback(ctx, `WHERE f.id = ?`, true, id)
}

func (m *Module) handleSubmitFeedback(c *gin.Context) {
	var in FeedbackInput
	if !bind(c, &in) {
		return
	}
	f, err := m.Service().SubmitFeedback(c.Request.Context(), uid(c), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, f)
}

func (m *Module) handleMyFeedback(c *gin.Context) {
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, more, err := m.Service().MyFeedback(c.Request.Context(), uid(c), before, limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "has_more": more})
}

func (m *Module) handleAdminFeedback(c *gin.Context) {
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, more, err := m.Service().AdminFeedback(c.Request.Context(), c.Query("status"), before, limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "has_more": more})
}

func (m *Module) handleReplyFeedback(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Reply string `json:"reply"`
	}
	if !bind(c, &in) {
		return
	}
	f, err := m.Service().ReplyFeedback(c.Request.Context(), uid(c), id, in.Reply)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, f)
}
