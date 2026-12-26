package boost

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/contact"
	"gameplatform/internal/market"
	"gameplatform/internal/notify"
)

// 改派：代练或陪玩进行中，原打手请假、离职或做不完时，商家把订单换给本店另一个打手接着做。
//
//   - 只能改派进行中的代练、陪玩单（待接单的用派单；租号、卖号没有打手）
//   - 买家点名的陪玩单不能改派：买家选的就是这个人，做不了应该和买家商量退款
//   - 截止时间不变，还是按当初对买家的承诺算
//   - 分成比例换成新打手的；原打手已经做了的部分由商家线下和他结算（平台不给打手打款）
//   - 必须写原因：会出现在订单操作记录里，买家和原打手都看得到
//   - 原打手立刻看不到这笔订单的账号密码（账号只给当前打手看）

const maxReassignReason = 100

// Reassign 把进行中的订单改派给本店另一个在职打手。
func (s *Service) Reassign(ctx context.Context, tenantID, id, boosterID uint64, reason string, a Actor) (Order, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Order{}, invalid("请写改派原因，买家和原打手都会看到")
	}
	if len([]rune(reason)) > maxReassignReason {
		return Order{}, invalid(fmt.Sprintf("改派原因最多 %d 个字", maxReassignReason))
	}
	reason, _ = contact.Mask(reason)
	nb, err := s.tenantBooster(ctx, tenantID, boosterID)
	if err != nil {
		return Order{}, err
	}
	var oldUser uint64
	var title string
	return s.step(ctx, id, a, "reassigned", Evidence{Note: fmt.Sprintf("改派给 %s：%s", nb.Nickname, reason)},
		func(o locked) error {
			if o.TenantID != tenantID {
				return ErrNotFound
			}
			if o.Kind != KindBoost && o.Kind != KindCompanion {
				return ErrWrongState
			}
			if o.Designated != 0 {
				return ErrDesignated
			}
			if err := inStatus(o, StatusInProgress); err != nil {
				return err
			}
			if o.BoosterID == boosterID {
				return invalid("订单已经在这个打手手里")
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			if err := tx.QueryRowContext(ctx, `SELECT IFNULL(u.user_id, 0), b.title FROM boost_orders b LEFT JOIN boosters u ON u.id = b.booster_id WHERE b.id = ?`, o.ID).
				Scan(&oldUser, &title); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE boost_orders SET booster_id = ?, booster_share_bps = (SELECT share_bps FROM boosters WHERE id = ?), updated_at = ? WHERE id = ?`,
				boosterID, boosterID, now, o.ID); err != nil {
				return err
			}
			if oldUser == 0 || oldUser == a.UserID {
				return nil
			}
			// 新打手和买家由 reassigned 事件通知；原打手单独告诉一声
			return s.m.cfg.Notify.Send(ctx, tx, notify.Notice{
				UserIDs: []uint64{oldUser}, Kind: "boost.reassigned_away", Title: "订单已改派给别人",
				Body:    fmt.Sprintf("%s，商家已改派给其他打手：%s。已做的部分请和商家结算", title, reason),
				RefType: "boost_order", RefID: o.ID,
			})
		})
}

func (m *Module) handleReassign(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		BoosterID uint64 `json:"booster_id" binding:"required"`
		Reason    string `json:"reason"`
	}
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().Reassign(c.Request.Context(), market.TenantFrom(c), id, req.BoosterID, req.Reason, actor(c, "tenant"))
	writeOrder(c, o, err)
}
