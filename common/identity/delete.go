package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// 用户自助注销账号（应用商店要求 App 内可以注销）。
//
// 账号不物理删除，因为订单、资金流水等业务记录还引用它（交易记录有法定保存期限）。注销做的是：
// 清空手机号、邮箱、密码，账号名改成 deleted_{id}，昵称改成“已注销用户”，停用并让所有登录失效。
// 手机号释放后可以重新注册，得到的是一个全新的账号。
//
// 业务通过 Config.DeleteAccountCheck 拦住不能注销的情况（例如还有进行中的订单），
// 通过 Config.OnAccountDeleted 清理自己保存的个人信息。两个钩子都在注销的同一个事务里运行。

// DeletionBlockedError 由 DeleteAccountCheck 返回，Msg 原样展示给用户。
type DeletionBlockedError struct{ Msg string }

func (e *DeletionBlockedError) Error() string { return e.Msg }

// DeletionBlocked 返回一个展示给用户的“不能注销”原因。
func DeletionBlocked(format string, args ...any) error {
	return &DeletionBlockedError{Msg: fmt.Sprintf(format, args...)}
}

const deletedDisplayName = "已注销用户"

func (m *Module) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := m.cfg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func lockUser(ctx context.Context, tx *sql.Tx, id uint64) (User, error) {
	return scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id))
}

// CheckAccountDeletion 只检查能不能注销，不做任何修改。能注销返回 nil；
// 不能注销返回 *DeletionBlockedError。
func (m *Module) CheckAccountDeletion(ctx context.Context, userID uint64) error {
	tx, err := m.cfg.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	u, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ? AND deleted_at IS NULL`, userID))
	if err != nil {
		return err
	}
	if m.cfg.DeleteAccountCheck != nil {
		return m.cfg.DeleteAccountCheck(ctx, tx, u)
	}
	return nil
}

// DeleteAccount 注销账号。调用方负责先确认是本人操作（验证码或密码）。
func (m *Module) DeleteAccount(ctx context.Context, userID uint64) error {
	return m.inTx(ctx, func(tx *sql.Tx) error {
		u, err := lockUser(ctx, tx, userID)
		if err != nil {
			return err
		}
		if m.cfg.DeleteAccountCheck != nil {
			if err := m.cfg.DeleteAccountCheck(ctx, tx, u); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET username = CONCAT('deleted_', id), phone = NULL, email = NULL,
 display_name = ?, password_hash = NULL, must_change_password = FALSE, disabled = TRUE, deleted_at = CURRENT_TIMESTAMP(3) WHERE id = ?`,
			deletedDisplayName, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM password_failures WHERE user_id = ?`, userID); err != nil {
			return err
		}
		if err := m.ServiceTx(tx).RevokeAllSessions(ctx, userID); err != nil {
			return err
		}
		if m.cfg.OnAccountDeleted != nil {
			return m.cfg.OnAccountDeleted(ctx, tx, u)
		}
		return nil
	})
}

type deleteAccountReq struct {
	// Code 是发到本人手机号的验证码（用途 delete_account）；没有绑定手机号的账号用 Password。
	Code     string `json:"code" binding:"max=8"`
	Password string `json:"password" binding:"max=128"`
}

func deletionError(c *gin.Context, err error) bool {
	var blocked *DeletionBlockedError
	switch {
	case err == nil:
		return false
	case errors.As(err, &blocked):
		abort(c, http.StatusConflict, blocked.Msg)
	case errors.Is(err, ErrNotFound):
		abort(c, http.StatusUnauthorized, "账号不存在")
	default:
		internalError(c, err)
	}
	return true
}

// handleDeletionCheck 注销前检查：可以注销返回 {ok: true}；不能注销返回 {ok: false, reason}。
// 页面先调这个，避免用户收了验证码才发现注销不了。
func (m *Module) handleDeletionCheck(c *gin.Context) {
	err := m.CheckAccountDeletion(c.Request.Context(), PrincipalFrom(c).UserID)
	var blocked *DeletionBlockedError
	if errors.As(err, &blocked) {
		c.JSON(http.StatusOK, gin.H{"ok": false, "reason": blocked.Msg})
		return
	}
	if deletionError(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// handleDeleteAccount 注销自己的账号。身份确认：有手机号的用验证码，否则用密码。
func (m *Module) handleDeleteAccount(c *gin.Context) {
	var req deleteAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		abort(c, http.StatusBadRequest, "请输入验证码")
		return
	}
	ctx := c.Request.Context()
	u, err := m.Service().GetUser(ctx, PrincipalFrom(c).UserID)
	if deletionError(c, err) {
		return
	}
	switch {
	case u.Phone != "" && m.cfg.SMS != nil:
		if req.Code == "" {
			abort(c, http.StatusBadRequest, "请输入验证码")
			return
		}
		if err := m.VerifyCode(ctx, u.Phone, PurposeDeleteAccount, req.Code); err != nil {
			codeError(c, err)
			return
		}
	case u.HasPassword:
		if !checkPassword(u.passwordHash, req.Password) {
			abort(c, http.StatusBadRequest, "密码不正确")
			return
		}
	default:
		abort(c, http.StatusBadRequest, "无法确认身份，请联系客服注销")
		return
	}
	if deletionError(c, m.DeleteAccount(ctx, u.ID)) {
		return
	}
	c.Status(http.StatusNoContent)
}
