package boost

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"common/identity"
	"gameplatform/internal/media"
	"gameplatform/internal/notify"
)

// 举报：买家可以举报店铺、商品或评价，平台在后台处理。
//
//	举报      选原因（必填），补充说明和截图可选。同一个人对同一个对象，处理完之前只能举报一次；每人每天最多 20 条
//	处理      平台选“处理”或“驳回”。处理时可以顺手下架商品（item_off）或隐藏评价（review_hide）
//	          同一个对象的其他待处理举报一起结案，每个举报人都会收到结果
//	通知      举报人收到处理结果；商品被下架、评价被隐藏时，商家成员也会收到通知
//	店铺      举报店铺不会自动关店。情节严重的，平台在“商家”里暂停商家

// 举报对象
const (
	ReportShop   = "shop"
	ReportItem   = "item"
	ReportReview = "review"
)

// ReportReasons 是举报原因和中文说明。
var ReportReasons = map[string]string{
	"off_platform": "引导私下交易",
	"fake":         "虚假宣传或货不对板",
	"abuse":        "辱骂、骚扰或歧视",
	"illegal":      "违法违规内容",
	"other":        "其他",
}

// 处理动作
const (
	ReportActionNone       = ""
	ReportActionItemOff    = "item_off"
	ReportActionReviewHide = "review_hide"
)

const maxReportsPerDay = 20

// ErrReportPending：已经举报过这个对象，平台还没处理。
var ErrReportPending = errors.New("boost: report already pending")

// Report 是一条举报。ReporterPhone 只给平台看。
type Report struct {
	ID            uint64     `json:"id"`
	TargetType    string     `json:"target_type"`
	TargetID      uint64     `json:"target_id"`
	TargetTitle   string     `json:"target_title"`
	TenantID      uint64     `json:"tenant_id"`
	ShopID        uint64     `json:"shop_id"`
	ShopName      string     `json:"shop_name"`
	ShopSlug      string     `json:"shop_slug"`
	Reason        string     `json:"reason"`
	Detail        string     `json:"detail"`
	Images        []string   `json:"images"`
	Status        string     `json:"status"` // pending / resolved / dismissed
	Action        string     `json:"action"`
	Note          string     `json:"note"`
	ReporterPhone string     `json:"reporter_phone"`
	HandledAt     *time.Time `json:"handled_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// ReportInput 是买家举报的输入。
type ReportInput struct {
	TargetType string   `json:"target_type" binding:"required"`
	TargetID   uint64   `json:"target_id" binding:"required"`
	Reason     string   `json:"reason" binding:"required"`
	Detail     string   `json:"detail" binding:"max=2000"`
	Images     []string `json:"images" binding:"max=3"`
}

type reportTarget struct {
	title            string
	tenantID, shopID uint64
}

func (s *Service) reportTarget(ctx context.Context, typ string, id uint64) (reportTarget, error) {
	ms := s.m.cfg.Market.Service()
	switch typ {
	case ReportShop:
		sh, err := ms.VisibleShop(ctx, id)
		return reportTarget{sh.Name, sh.TenantID, sh.ID}, mapErr(err)
	case ReportItem:
		it, err := s.GetItem(ctx, id)
		if err != nil || !it.Active {
			return reportTarget{}, ErrNotFound
		}
		return reportTarget{it.Title, it.TenantID, it.ShopID}, nil
	case ReportReview:
		var t reportTarget
		var rating int
		var content string
		err := s.db.QueryRowContext(ctx, `SELECT tenant_id, shop_id, rating, content FROM boost_reviews WHERE id = ? AND NOT hidden`, id).
			Scan(&t.tenantID, &t.shopID, &rating, &content)
		t.title = fmt.Sprintf("%d 星评价：%s", rating, truncate(content, 60))
		if content == "" {
			t.title = fmt.Sprintf("%d 星评价（没有文字）", rating)
		}
		return t, mapErr(err)
	}
	return reportTarget{}, invalid("举报对象只能是店铺、商品或评价")
}

// CreateReport 买家举报。
func (s *Service) CreateReport(ctx context.Context, userID uint64, in ReportInput) (Report, error) {
	in.Detail = strings.TrimSpace(in.Detail)
	if _, ok := ReportReasons[in.Reason]; !ok {
		return Report{}, invalid("请选择举报原因")
	}
	if utf8.RuneCountInString(in.Detail) > 500 {
		return Report{}, invalid("补充说明最多 500 个字")
	}
	if in.Reason == "other" && in.Detail == "" {
		return Report{}, invalid("选“其他”时请写一下具体情况")
	}
	if len(in.Images) > 3 {
		return Report{}, invalid("截图最多 3 张")
	}
	if in.Images == nil {
		in.Images = []string{}
	}
	if err := s.m.cfg.Media.CheckImages(userID, media.PurposeEvidence, in.Images); err != nil {
		return Report{}, invalid("截图请用上传的图片")
	}
	t, err := s.reportTarget(ctx, in.TargetType, in.TargetID)
	if err != nil {
		return Report{}, err
	}
	images, _ := json.Marshal(in.Images)
	var id uint64
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.m.now()
		var today, dup int
		// 锁住这个人的举报记录，防止并发重复提交
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), IFNULL(SUM(target_type = ? AND target_id = ? AND status = 'pending'), 0)
 FROM content_reports WHERE reporter_id = ? AND (created_at > ? OR status = 'pending') FOR UPDATE`,
			in.TargetType, in.TargetID, userID, now.Add(-24*time.Hour)).Scan(&today, &dup); err != nil {
			return err
		}
		if dup > 0 {
			return ErrReportPending
		}
		if today >= maxReportsPerDay {
			return invalid("今天举报太多了，明天再来")
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO content_reports (reporter_id, target_type, target_id, target_title, tenant_id, shop_id, reason, detail, images, created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, userID, in.TargetType, in.TargetID, truncate(t.title, 250), t.tenantID, t.shopID, in.Reason, in.Detail, images, now)
		if err != nil {
			return err
		}
		lid, _ := res.LastInsertId()
		id = uint64(lid)
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	return s.getReport(ctx, id, false)
}

const reportSelect = `SELECT r.id, r.target_type, r.target_id, r.target_title, r.tenant_id, r.shop_id, IFNULL(s.name, ''), IFNULL(s.slug, ''),
 r.reason, r.detail, r.images, r.status, r.action, r.note, IFNULL(u.phone, ''), r.handled_at, r.created_at
 FROM content_reports r LEFT JOIN shops s ON s.id = r.shop_id LEFT JOIN users u ON u.id = r.reporter_id `

func scanReport(r interface{ Scan(...any) error }, withPhone bool) (Report, error) {
	var v Report
	var images []byte
	var handled sql.NullTime
	err := r.Scan(&v.ID, &v.TargetType, &v.TargetID, &v.TargetTitle, &v.TenantID, &v.ShopID, &v.ShopName, &v.ShopSlug,
		&v.Reason, &v.Detail, &images, &v.Status, &v.Action, &v.Note, &v.ReporterPhone, &handled, &v.CreatedAt)
	v.Images = []string{}
	if len(images) > 0 {
		json.Unmarshal(images, &v.Images)
	}
	v.HandledAt, v.CreatedAt = timePtr(handled), v.CreatedAt.UTC()
	if !withPhone {
		v.ReporterPhone = ""
	}
	return v, mapErr(err)
}

func (s *Service) getReport(ctx context.Context, id uint64, withPhone bool) (Report, error) {
	return scanReport(s.db.QueryRowContext(ctx, reportSelect+`WHERE r.id = ?`, id), withPhone)
}

// Reports 是平台后台的举报列表。status：pending 待处理 / handled 已处理 / 空为全部。新的在前。
func (s *Service) Reports(ctx context.Context, status string, beforeID uint64, limit int) ([]Report, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	cond := "1 = 1"
	switch status {
	case "pending":
		cond = "r.status = 'pending'"
	case "handled":
		cond = "r.status <> 'pending'"
	}
	rows, err := s.db.QueryContext(ctx, reportSelect+`WHERE `+cond+` AND (? = 0 OR r.id < ?) ORDER BY r.id DESC LIMIT ?`, beforeID, beforeID, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		v, err := scanReport(rows, true)
		if err != nil {
			return nil, false, err
		}
		out = append(out, v)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, rows.Err()
}

// HandleInput 是平台处理举报的输入。Result：resolved 处理 / dismissed 驳回。
type HandleInput struct {
	Result string `json:"result" binding:"required"`
	Action string `json:"action"`
	Note   string `json:"note" binding:"max=1000"`
}

// HandleReport 平台处理举报：同一个对象的待处理举报一起结案，通知举报人；下架商品或隐藏评价时通知商家。
func (s *Service) HandleReport(ctx context.Context, id, adminID uint64, in HandleInput) (Report, error) {
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case in.Result != "resolved" && in.Result != "dismissed":
		return Report{}, invalid("处理结果只能是处理或驳回")
	case in.Result == "dismissed" && in.Action != ReportActionNone:
		return Report{}, invalid("驳回时不能下架或隐藏")
	case utf8.RuneCountInString(in.Note) > 200:
		return Report{}, invalid("备注最多 200 个字")
	case in.Result == "dismissed" && in.Note == "":
		return Report{}, invalid("驳回时请写一下原因，会告诉举报人")
	}
	r, err := s.getReport(ctx, id, false)
	if err != nil {
		return Report{}, err
	}
	switch in.Action {
	case ReportActionNone:
	case ReportActionItemOff:
		if r.TargetType != ReportItem {
			return Report{}, invalid("只有举报商品时可以下架商品")
		}
	case ReportActionReviewHide:
		if r.TargetType != ReportReview {
			return Report{}, invalid("只有举报评价时可以隐藏评价")
		}
	default:
		return Report{}, invalid("不支持的处理动作")
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.m.now()
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM content_reports WHERE id = ? FOR UPDATE`, id).Scan(&status); err != nil {
			return err
		}
		if status != "pending" {
			return ErrWrongState
		}
		rows, err := tx.QueryContext(ctx, `SELECT reporter_id FROM content_reports WHERE target_type = ? AND target_id = ? AND status = 'pending' FOR UPDATE`,
			r.TargetType, r.TargetID)
		if err != nil {
			return err
		}
		var reporters []uint64
		for rows.Next() {
			var uid uint64
			if err := rows.Scan(&uid); err != nil {
				rows.Close()
				return err
			}
			reporters = append(reporters, uid)
		}
		rows.Close()
		if _, err := tx.ExecContext(ctx, `UPDATE content_reports SET status = ?, action = ?, note = ?, handled_by = ?, handled_at = ?
 WHERE target_type = ? AND target_id = ? AND status = 'pending'`, in.Result, in.Action, in.Note, adminID, now, r.TargetType, r.TargetID); err != nil {
			return err
		}
		var shopNotice *notify.Notice
		switch in.Action {
		case ReportActionItemOff:
			if _, err := tx.ExecContext(ctx, `UPDATE boost_items SET active = FALSE, updated_at = ? WHERE id = ?`, now, r.TargetID); err != nil {
				return err
			}
			shopNotice = &notify.Notice{Kind: "report.item_off", Title: "商品被平台下架",
				Body:    withReason(fmt.Sprintf("「%s」因被举报（%s）已下架，修改后可以重新上架", r.TargetTitle, ReportReasons[r.Reason]), in.Note),
				RefType: "boost_item", RefID: r.TargetID}
		case ReportActionReviewHide:
			if _, err := tx.ExecContext(ctx, `UPDATE boost_reviews SET hidden = TRUE WHERE id = ?`, r.TargetID); err != nil {
				return err
			}
			shopNotice = &notify.Notice{Kind: "report.review_hidden", Title: "一条评价被平台隐藏",
				Body:    withReason(fmt.Sprintf("「%s」因被举报（%s）已隐藏，不再显示在店铺页，也不算进评分", r.TargetTitle, ReportReasons[r.Reason]), in.Note),
				RefType: "boost_review", RefID: r.TargetID}
		}
		if shopNotice != nil {
			members, err := s.m.cfg.Market.Service().ListMembers(ctx, r.TenantID)
			if err != nil {
				return err
			}
			for _, mb := range members {
				shopNotice.UserIDs = append(shopNotice.UserIDs, mb.UserID)
			}
			if err := s.m.cfg.Notify.Send(ctx, tx, *shopNotice, adminID); err != nil {
				return err
			}
		}
		title, body := "举报已处理", fmt.Sprintf("你举报的「%s」，平台核实后已处理", r.TargetTitle)
		switch {
		case in.Result == "dismissed":
			title, body = "举报未成立", fmt.Sprintf("你举报的「%s」，平台核实后没有发现问题", r.TargetTitle)
		case in.Action == ReportActionItemOff:
			body = fmt.Sprintf("你举报的「%s」，平台已下架该商品", r.TargetTitle)
		case in.Action == ReportActionReviewHide:
			body = fmt.Sprintf("你举报的「%s」，平台已隐藏该评价", r.TargetTitle)
		}
		return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{UserIDs: reporters, Kind: "report." + in.Result, Title: title,
			Body: withReason(body, in.Note), RefType: "content_report", RefID: id})
	})
	if err != nil {
		return Report{}, err
	}
	return s.getReport(ctx, id, true)
}

func withReason(body, note string) string {
	if note == "" {
		return body
	}
	return body + "。说明：" + note
}

// ---------- 接口 ----------

// POST /me/reports {target_type, target_id, reason, detail, images} → Report
func (m *Module) handleCreateReport(c *gin.Context) {
	var in ReportInput
	if !bind(c, &in) {
		return
	}
	r, err := m.Service().CreateReport(c.Request.Context(), identity.PrincipalFrom(c).UserID, in)
	if errors.Is(err, ErrReportPending) {
		abort(c, http.StatusConflict, "你已经举报过了，平台正在处理")
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, r)
}

// GET /admin/reports?status=pending|handled&before_id=&limit= → {items, has_more, pending}
func (m *Module) handleReports(c *gin.Context) {
	before, limit := beforeAndLimit(c)
	items, more, err := m.Service().Reports(c.Request.Context(), c.Query("status"), before, limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	var pending int
	if err := m.cfg.DB.QueryRowContext(c.Request.Context(), `SELECT COUNT(*) FROM content_reports WHERE status = 'pending'`).Scan(&pending); err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "has_more": more, "pending": pending, "reasons": ReportReasons})
}

// POST /admin/reports/:id/handle {result, action, note} → Report
func (m *Module) handleHandleReport(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in HandleInput
	if !bind(c, &in) {
		return
	}
	r, err := m.Service().HandleReport(c.Request.Context(), id, identity.PrincipalFrom(c).UserID, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}
