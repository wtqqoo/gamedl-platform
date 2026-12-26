package boost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/contact"
	"gameplatform/internal/market"
)

// 延长完成时间：代练、陪玩打不完（对手太强、买家没空上号、陪玩约不上时间）时，打手或店铺申请延长几小时，
// 写明原因；买家在订单里同意后截止时间往后延，拒绝就维持原样。比超时后吵架、申诉好。
//
//   - 只有进行中的代练、陪玩单能申请；每笔订单同时只有一条待处理的申请，再申请会覆盖上一条
//   - 一次最多延长 72 小时，必须写原因（联系方式会打码）
//   - 买家不处理就一直挂着，截止时间不变；订单交付或结束后申请自然作废
const maxExtendHours = 72

// ExtendRequest 是待买家处理的延期申请。
type ExtendRequest struct {
	Hours     int       `json:"hours"`
	Reason    string    `json:"reason"`
	Role      string    `json:"role"` // booster | tenant
	CreatedAt time.Time `json:"created_at"`
}

// RequestExtend 打手（role=booster）或店铺（role=tenant）申请延长完成时间。
func (s *Service) RequestExtend(ctx context.Context, a Actor, tenantID, id uint64, hours int, reason string) (Order, error) {
	reason = strings.TrimSpace(reason)
	switch {
	case hours < 1 || hours > maxExtendHours:
		return Order{}, invalid(fmt.Sprintf("一次可以延长 1 到 %d 小时", maxExtendHours))
	case reason == "":
		return Order{}, invalid("请写延期原因，买家会看到")
	case utf8.RuneCountInString(reason) > 100:
		return Order{}, invalid("延期原因最多 100 个字")
	}
	reason, _ = contact.Mask(reason)
	var check func(o locked) error
	if a.Role == "booster" {
		b, err := s.MyBooster(ctx, a.UserID)
		if err != nil {
			return Order{}, err
		}
		check = s.myOrderAsBooster(b, StatusInProgress)
	} else {
		check = func(o locked) error {
			if o.TenantID != tenantID {
				return ErrNotFound
			}
			return inStatus(o, StatusInProgress)
		}
	}
	return s.step(ctx, id, a, "extend_requested", Evidence{Note: fmt.Sprintf("申请延长 %d 小时：%s", hours, reason)},
		func(o locked) error {
			if err := check(o); err != nil {
				return err
			}
			if o.Kind != KindBoost && o.Kind != KindCompanion {
				return ErrWrongState
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO boost_extend_requests (order_id, hours, reason, requested_by, role, created_at) VALUES (?, ?, ?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE hours = VALUES(hours), reason = VALUES(reason), requested_by = VALUES(requested_by), role = VALUES(role), created_at = VALUES(created_at)`,
				o.ID, hours, reason, a.UserID, a.Role, now)
			return err
		})
}

// RespondExtend 买家同意或拒绝延期申请。同意后截止时间和承诺时长都加上申请的小时数。
func (s *Service) RespondExtend(ctx context.Context, buyerID, id uint64, accept bool) (Order, error) {
	typ := "extend_declined"
	if accept {
		typ = "extend_accepted"
	}
	var hours int
	return s.step(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, typ, Evidence{},
		buyerOwns(buyerID, StatusInProgress),
		func(tx *sql.Tx, o locked, now time.Time) error {
			err := tx.QueryRowContext(ctx, `SELECT hours FROM boost_extend_requests WHERE order_id = ? FOR UPDATE`, o.ID).Scan(&hours)
			if errors.Is(err, sql.ErrNoRows) {
				return invalid("没有待处理的延期申请")
			}
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM boost_extend_requests WHERE order_id = ?`, o.ID); err != nil {
				return err
			}
			if !accept {
				return nil
			}
			_, err = tx.ExecContext(ctx, `UPDATE boost_orders SET deadline_at = DATE_ADD(deadline_at, INTERVAL ? HOUR), promised_hours = promised_hours + ?, updated_at = ? WHERE id = ?`,
				hours, hours, now, o.ID)
			return err
		})
}

// pendingExtend 返回进行中订单的待处理延期申请，没有时返回 nil。
func (s *Service) pendingExtend(ctx context.Context, o Order) (*ExtendRequest, error) {
	if o.Status != StatusInProgress || (o.Kind != KindBoost && o.Kind != KindCompanion) {
		return nil, nil
	}
	var r ExtendRequest
	err := s.db.QueryRowContext(ctx, `SELECT hours, reason, role, created_at FROM boost_extend_requests WHERE order_id = ?`, o.ID).
		Scan(&r.Hours, &r.Reason, &r.Role, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	r.CreatedAt = r.CreatedAt.UTC()
	return &r, err
}

type extendReq struct {
	Hours  int    `json:"hours"`
	Reason string `json:"reason"`
}

func (m *Module) handleBoosterExtend(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req extendReq
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().RequestExtend(c.Request.Context(), actor(c, "booster"), 0, id, req.Hours, req.Reason)
	writeOrder(c, o, err)
}

func (m *Module) handleTenantExtend(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req extendReq
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().RequestExtend(c.Request.Context(), actor(c, "tenant"), market.TenantFrom(c), id, req.Hours, req.Reason)
	writeOrder(c, o, err)
}

func (m *Module) extendAnswer(accept bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		o, err := m.Service().RespondExtend(c.Request.Context(), uid(c), id, accept)
		if err != nil {
			writeErr(c, err)
			return
		}
		c.JSON(http.StatusOK, o)
	}
}
