package market

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// 平台公告和首页横幅：平台后台维护，可以设上下线时间。
//
//	横幅（banner）  买家 App 首页顶部轮播，要图片；链接可选，点了跳到 App 里的页面（/pages/ 开头）或 https 网页
//	公告（notice）  文字公告。对象是买家的显示在首页公告条，是商家的显示在商家后台顶部；可以两边都显示
//	排序            sort 大的在前，一样的新建的在前
//	时间            starts_at / ends_at 可选，不在时间内的不显示；active 是总开关

const (
	AnnBanner = "banner"
	AnnNotice = "notice"

	AudienceBuyer  = "buyer"
	AudienceTenant = "tenant"
	AudienceAll    = "all"
)

// Announcement 是一条公告或横幅。
type Announcement struct {
	ID        uint64     `json:"id"`
	Kind      string     `json:"kind"`
	Audience  string     `json:"audience"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ImageURL  string     `json:"image_url"`
	Link      string     `json:"link"`
	Sort      int        `json:"sort"`
	Active    bool       `json:"active"`
	StartsAt  *time.Time `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// AnnouncementInput 是平台新建或修改公告的输入。
type AnnouncementInput struct {
	Kind     string     `json:"kind"`
	Audience string     `json:"audience"`
	Title    string     `json:"title"`
	Body     string     `json:"body"`
	ImageURL string     `json:"image_url"`
	Link     string     `json:"link"`
	Sort     int        `json:"sort"`
	Active   bool       `json:"active"`
	StartsAt *time.Time `json:"starts_at"`
	EndsAt   *time.Time `json:"ends_at"`
}

func (in *AnnouncementInput) validate() error {
	in.Title, in.Body, in.Link = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body), strings.TrimSpace(in.Link)
	switch {
	case in.Kind != AnnBanner && in.Kind != AnnNotice:
		return invalid("类型只能是横幅或公告")
	case in.Title == "" || utf8.RuneCountInString(in.Title) > 64:
		return invalid("标题必填，最多 64 个字")
	case utf8.RuneCountInString(in.Body) > 1000:
		return invalid("内容最多 1000 个字")
	case len(in.ImageURL) > 512 || len(in.Link) > 255:
		return invalid("图片或链接地址太长")
	case in.Link != "" && !strings.HasPrefix(in.Link, "/pages/") && !strings.HasPrefix(in.Link, "https://"):
		return invalid("链接要以 /pages/ 开头（App 里的页面）或是 https 网址")
	case in.StartsAt != nil && in.EndsAt != nil && !in.EndsAt.After(*in.StartsAt):
		return invalid("下线时间要晚于上线时间")
	}
	if in.Kind == AnnBanner {
		if in.ImageURL == "" {
			return invalid("横幅要上传图片")
		}
		in.Audience = AudienceBuyer // 横幅只在买家 App 首页
	}
	if in.Audience != AudienceBuyer && in.Audience != AudienceTenant && in.Audience != AudienceAll {
		return invalid("显示对象只能是买家、商家或全部")
	}
	return nil
}

const annCols = `id, kind, audience, title, body, image_url, link, sort, active, starts_at, ends_at, created_at`

func scanAnn(r interface{ Scan(...any) error }) (Announcement, error) {
	var a Announcement
	var starts, ends sql.NullTime
	err := r.Scan(&a.ID, &a.Kind, &a.Audience, &a.Title, &a.Body, &a.ImageURL, &a.Link, &a.Sort, &a.Active, &starts, &ends, &a.CreatedAt)
	if starts.Valid {
		t := starts.Time.UTC()
		a.StartsAt = &t
	}
	if ends.Valid {
		t := ends.Time.UTC()
		a.EndsAt = &t
	}
	a.CreatedAt = a.CreatedAt.UTC()
	return a, err
}

func (s *Service) listAnn(ctx context.Context, q string, args ...any) ([]Announcement, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+annCols+` FROM announcements `+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Announcement{}
	for rows.Next() {
		a, err := scanAnn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LiveAnnouncements 是现在该给 audience（buyer 或 tenant）看的公告和横幅。
func (s *Service) LiveAnnouncements(ctx context.Context, audience string) ([]Announcement, error) {
	now := s.m.now()
	return s.listAnn(ctx, `WHERE active AND audience IN (?, 'all') AND (starts_at IS NULL OR starts_at <= ?) AND (ends_at IS NULL OR ends_at > ?)
 ORDER BY sort DESC, id DESC LIMIT 20`, audience, now, now)
}

// AllAnnouncements 是平台后台的列表，含已下线的。
func (s *Service) AllAnnouncements(ctx context.Context) ([]Announcement, error) {
	return s.listAnn(ctx, `ORDER BY kind, sort DESC, id DESC LIMIT 200`)
}

// SaveAnnouncement 新建（id 为 0）或修改公告。
func (s *Service) SaveAnnouncement(ctx context.Context, id uint64, in AnnouncementInput) (Announcement, error) {
	if err := in.validate(); err != nil {
		return Announcement{}, err
	}
	now := s.m.now()
	if id == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO announcements (kind, audience, title, body, image_url, link, sort, active, starts_at, ends_at, created_at, updated_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.Kind, in.Audience, in.Title, in.Body, in.ImageURL, in.Link, in.Sort, in.Active, in.StartsAt, in.EndsAt, now, now)
		if err != nil {
			return Announcement{}, err
		}
		lid, _ := res.LastInsertId()
		id = uint64(lid)
	} else {
		res, err := s.db.ExecContext(ctx, `UPDATE announcements SET kind = ?, audience = ?, title = ?, body = ?, image_url = ?, link = ?, sort = ?, active = ?,
 starts_at = ?, ends_at = ?, updated_at = ? WHERE id = ?`, in.Kind, in.Audience, in.Title, in.Body, in.ImageURL, in.Link, in.Sort, in.Active, in.StartsAt, in.EndsAt, now, id)
		if err != nil {
			return Announcement{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := s.getAnn(ctx, id); err != nil {
				return Announcement{}, err
			}
		}
	}
	return s.getAnn(ctx, id)
}

func (s *Service) getAnn(ctx context.Context, id uint64) (Announcement, error) {
	a, err := scanAnn(s.db.QueryRowContext(ctx, `SELECT `+annCols+` FROM announcements WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return a, ErrNotFound
	}
	return a, err
}

// DeleteAnnouncement 删除公告。
func (s *Service) DeleteAnnouncement(ctx context.Context, id uint64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM announcements WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- 接口 ----------

// splitAnn 把公告分成横幅和文字公告两组。
func splitAnn(items []Announcement) gin.H {
	banners, notices := []Announcement{}, []Announcement{}
	for _, a := range items {
		if a.Kind == AnnBanner {
			banners = append(banners, a)
		} else {
			notices = append(notices, a)
		}
	}
	return gin.H{"banners": banners, "notices": notices}
}

// GET /market/announcements → {banners, notices}，买家 App 首页用
func (m *Module) handlePublicAnnouncements(c *gin.Context) {
	items, err := m.Service().LiveAnnouncements(c.Request.Context(), AudienceBuyer)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, splitAnn(items))
}

// GET /console/tenants/:tid/announcements → {notices}，商家后台顶部用
func (m *Module) handleTenantAnnouncements(c *gin.Context) {
	items, err := m.Service().LiveAnnouncements(c.Request.Context(), AudienceTenant)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"notices": items})
}

// GET /admin/announcements → {items}
func (m *Module) handleAdminAnnouncements(c *gin.Context) {
	items, err := m.Service().AllAnnouncements(c.Request.Context())
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// POST /admin/announcements、PUT /admin/announcements/:aid
func (m *Module) handleSaveAnnouncement(c *gin.Context) {
	var id uint64
	if c.Param("aid") != "" {
		var ok bool
		if id, ok = idParam(c, "aid"); !ok {
			return
		}
	}
	var in AnnouncementInput
	if !bind(c, &in) {
		return
	}
	a, err := m.Service().SaveAnnouncement(c.Request.Context(), id, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	status := http.StatusOK
	if id == 0 {
		status = http.StatusCreated
	}
	c.JSON(status, a)
}

// DELETE /admin/announcements/:aid
func (m *Module) handleDeleteAnnouncement(c *gin.Context) {
	id, ok := idParam(c, "aid")
	if !ok {
		return
	}
	if err := m.Service().DeleteAnnouncement(c.Request.Context(), id); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
