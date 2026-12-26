package boost

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"gameplatform/internal/contact"
)

// Release 打手退单：接了打不了（临时有事、段位太高、和买家约不上时间），把订单退回抢单池让别人接。
//
//	谁       接单的打手本人，只限代练中的代练、陪玩单
//	不能退   买家点名的陪玩单（只有他能接，退回去没人接得了，请联系店铺处理）；已经点了“开始陪玩”的陪玩单
//	原因     必填，最多 100 字，买家和店铺都看得到，联系方式打码
//	效果     订单回到“待接单”，清掉打手、接单时间、截止时间和分成快照；下一个人接单时重新算截止时间
//	通知     买家、店铺成员和本店其他在职打手（有单可接），商家群机器人也推一条
func (s *Service) Release(ctx context.Context, userID, id uint64, reason string) (Order, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Order{}, invalid("请写退单原因")
	}
	if utf8.RuneCountInString(reason) > 100 {
		return Order{}, invalid("退单原因最多 100 字")
	}
	reason, _ = contact.Mask(reason)
	b, err := s.MyBooster(ctx, userID)
	if err != nil {
		return Order{}, err
	}
	mine := s.myOrderAsBooster(b, StatusInProgress)
	return s.step(ctx, id, Actor{UserID: userID, Role: "booster"}, "released", Evidence{Note: "退单原因：" + reason},
		func(o locked) error {
			if err := mine(o); err != nil {
				return err
			}
			if o.Kind != KindBoost && o.Kind != KindCompanion {
				return ErrWrongState
			}
			if o.Designated != 0 {
				return invalid("这是买家点名的单，不能退回抢单池，请联系店铺处理")
			}
			if o.StartedAt.Valid {
				return invalid("已经开始陪玩，不能退单，请联系店铺处理")
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			_, err := tx.ExecContext(ctx,
				`UPDATE boost_orders SET status = 'waiting', booster_id = NULL, booster_share_bps = 0, accepted_at = NULL, deadline_at = NULL, updated_at = ? WHERE id = ?`,
				now, o.ID)
			return err
		})
}

func (m *Module) handleRelease(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !bind(c, &in) {
		return
	}
	o, err := m.Service().Release(c.Request.Context(), uid(c), id, in.Reason)
	writeOrder(c, o, err)
}
