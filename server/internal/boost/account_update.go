package boost

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// 买家修改代练账号：下单时密码填错、后来改过密码，或者打手登录不上要换个账号时，
// 买家在订单详情里重新填账号密码，不用取消重下。
//
//   - 只有下单时交了账号的代练单可以改，待接单和代练中都行（完成、退款后账号已经删了）
//   - 新账号照样加密保存，订单操作记录里只记一条“更新了游戏账号”，不写内容
//   - 代练中时通知接单打手用新的登录

// UpdateAccount 替换订单的游戏账号。
func (s *Service) UpdateAccount(ctx context.Context, buyerID, id uint64, cred Credential) (Order, error) {
	cred.Account = strings.TrimSpace(cred.Account)
	cred.Note = strings.TrimSpace(cred.Note)
	if cred.Account == "" || cred.Password == "" {
		return Order{}, invalid("请填写游戏账号和密码")
	}
	if len(cred.Account) > 128 || len(cred.Password) > 128 || utf8.RuneCountInString(cred.Note) > 200 {
		return Order{}, invalid("账号、密码最多 128 个字符，账号备注最多 200 个字")
	}
	return s.step(ctx, id, Actor{UserID: buyerID, Role: "buyer"}, "account_updated", Evidence{},
		func(o locked) error {
			if err := buyerOwns(buyerID, StatusWaiting, StatusInProgress)(o); err != nil {
				return err
			}
			if o.Kind != KindBoost {
				return ErrWrongState
			}
			return nil
		},
		func(tx *sql.Tx, o locked, now time.Time) error {
			var one int
			err := tx.QueryRowContext(ctx, `SELECT 1 FROM boost_credentials WHERE boost_order_id = ? FOR UPDATE`, o.ID).Scan(&one)
			if errors.Is(err, sql.ErrNoRows) {
				return invalid("这笔订单下单时没有提供游戏账号")
			}
			if err != nil {
				return err
			}
			sealed, err := s.m.seal(cred, o.OrderNo)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `UPDATE boost_credentials SET ciphertext = ? WHERE boost_order_id = ?`, sealed, o.ID)
			return err
		})
}

func (m *Module) handleUpdateAccount(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req Credential
	if !bind(c, &req) {
		return
	}
	o, err := m.Service().UpdateAccount(c.Request.Context(), uid(c), id, req)
	writeOrder(c, o, err)
}
