package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gameplatform/internal/notify"
)

// 提现状态
const (
	WithdrawPending  = "pending"  // 待平台打款
	WithdrawPaid     = "paid"     // 已打款
	WithdrawRejected = "rejected" // 已驳回，钱退回可提现
)

// 一期由平台财务人工转账，审核时填转账流水号；以后接入渠道代付再自动化。
const (
	PayeeAlipay = "alipay"
	PayeeBank   = "bank"
)

type Withdrawal struct {
	ID           uint64     `json:"id"`
	TenantID     uint64     `json:"tenant_id"`
	AmountCents  int64      `json:"amount_cents"`
	Status       string     `json:"status"`
	PayeeChannel string     `json:"payee_channel"`
	PayeeName    string     `json:"payee_name"`
	PayeeAccount string     `json:"payee_account"`
	Note         string     `json:"note"`
	RequestedBy  uint64     `json:"requested_by"`
	ReviewedBy   uint64     `json:"reviewed_by,omitempty"`
	ReviewNote   string     `json:"review_note"`
	ExternalRef  string     `json:"external_ref"`
	CreatedAt    time.Time  `json:"created_at"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
}

type WithdrawInput struct {
	AmountCents  int64  `json:"amount_cents"`
	PayeeChannel string `json:"payee_channel"`
	PayeeName    string `json:"payee_name"`
	PayeeAccount string `json:"payee_account"`
	Note         string `json:"note"`
}

func (in *WithdrawInput) validate(min int64) error {
	in.PayeeName, in.PayeeAccount, in.Note = strings.TrimSpace(in.PayeeName), strings.TrimSpace(in.PayeeAccount), strings.TrimSpace(in.Note)
	switch {
	case in.AmountCents < min:
		return invalid(fmt.Sprintf("单笔最低提现 %d.%02d 元", min/100, min%100))
	case in.PayeeChannel != PayeeAlipay && in.PayeeChannel != PayeeBank:
		return invalid("收款方式只能是支付宝或银行卡")
	case in.PayeeName == "" || utf8.RuneCountInString(in.PayeeName) > 32:
		return invalid("请填写收款人姓名，最多 32 个字")
	case in.PayeeAccount == "" || len(in.PayeeAccount) > 64:
		return invalid("请填写收款账号")
	case utf8.RuneCountInString(in.Note) > 255:
		return invalid("备注最多 255 个字")
	}
	return nil
}

// RequestWithdrawal 租户申请提现：可提现转入提现中，等平台打款。余额不足返回 ErrInsufficient。
func (s *Service) RequestWithdrawal(ctx context.Context, tenantID, userID uint64, in WithdrawInput) (Withdrawal, error) {
	if err := in.validate(s.m.cfg.MinWithdrawCents); err != nil {
		return Withdrawal{}, err
	}
	var id uint64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO withdrawals
 (tenant_id, amount_cents, status, payee_channel, payee_name, payee_account, note, requested_by, created_at)
 VALUES (?, ?, 'pending', ?, ?, ?, ?, ?, ?)`,
			tenantID, in.AmountCents, in.PayeeChannel, in.PayeeName, in.PayeeAccount, in.Note, userID, s.m.now())
		if err != nil {
			return err
		}
		n, _ := res.LastInsertId()
		id = uint64(n)
		_, err = s.Post(ctx, tx, Txn{RefType: "withdrawal", RefID: id, Kind: "withdraw_request", Memo: "申请提现", Legs: []Leg{
			{Tenant(tenantID, Available), -in.AmountCents},
			{Tenant(tenantID, Withdrawing), in.AmountCents},
		}})
		return err
	})
	if err != nil {
		return Withdrawal{}, err
	}
	return s.GetWithdrawal(ctx, id)
}

// ApproveWithdrawal 平台确认已打款。externalRef 是转账流水号。
func (s *Service) ApproveWithdrawal(ctx context.Context, id, adminID uint64, externalRef, note string) (Withdrawal, error) {
	externalRef = strings.TrimSpace(externalRef)
	if externalRef == "" || len(externalRef) > 64 {
		return Withdrawal{}, invalid("请填写转账流水号")
	}
	return s.review(ctx, id, adminID, WithdrawPaid, externalRef, note, func(w Withdrawal) []Leg {
		return []Leg{{Tenant(w.TenantID, Withdrawing), -w.AmountCents}, {Platform(Clearing), w.AmountCents}}
	})
}

// RejectWithdrawal 平台驳回提现，钱退回可提现。
func (s *Service) RejectWithdrawal(ctx context.Context, id, adminID uint64, note string) (Withdrawal, error) {
	if strings.TrimSpace(note) == "" {
		return Withdrawal{}, invalid("请填写驳回原因")
	}
	return s.review(ctx, id, adminID, WithdrawRejected, "", note, func(w Withdrawal) []Leg {
		return []Leg{{Tenant(w.TenantID, Withdrawing), -w.AmountCents}, {Tenant(w.TenantID, Available), w.AmountCents}}
	})
}

func (s *Service) review(ctx context.Context, id, adminID uint64, status, externalRef, note string, legs func(Withdrawal) []Leg) (Withdrawal, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 255 {
		return Withdrawal{}, invalid("说明最多 255 个字")
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var w Withdrawal
		err := tx.QueryRowContext(ctx, `SELECT tenant_id, amount_cents, status, requested_by FROM withdrawals WHERE id = ? FOR UPDATE`, id).
			Scan(&w.TenantID, &w.AmountCents, &w.Status, &w.RequestedBy)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if w.Status != WithdrawPending {
			return ErrWrongState
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE withdrawals SET status = ?, reviewed_by = ?, review_note = ?, external_ref = ?, reviewed_at = ? WHERE id = ?`,
			status, adminID, note, externalRef, s.m.now(), id); err != nil {
			return err
		}
		kind := map[string]string{WithdrawPaid: "withdraw_paid", WithdrawRejected: "withdraw_rejected"}[status]
		if _, err := s.Post(ctx, tx, Txn{RefType: "withdrawal", RefID: id, Kind: kind, Memo: note, Legs: legs(w)}); err != nil {
			return err
		}
		n := notify.Notice{UserIDs: []uint64{w.RequestedBy}, Kind: "withdrawal." + status, RefType: "withdrawal", RefID: id,
			Title: "提现已到账", Body: fmt.Sprintf("%d.%02d 元已打款，转账流水号 %s", w.AmountCents/100, w.AmountCents%100, externalRef)}
		if status == WithdrawRejected {
			n.Title, n.Body = "提现被驳回", fmt.Sprintf("%d.%02d 元已退回可提现余额。原因：%s", w.AmountCents/100, w.AmountCents%100, note)
		}
		return s.m.cfg.Notify.Send(ctx, tx, n)
	})
	if err != nil {
		return Withdrawal{}, err
	}
	return s.GetWithdrawal(ctx, id)
}

const withdrawalSelect = `SELECT id, tenant_id, amount_cents, status, payee_channel, payee_name, payee_account, note,
 requested_by, IFNULL(reviewed_by, 0), review_note, external_ref, created_at, reviewed_at FROM withdrawals `

func scanWithdrawal(sc interface{ Scan(...any) error }) (Withdrawal, error) {
	var w Withdrawal
	var reviewed sql.NullTime
	err := sc.Scan(&w.ID, &w.TenantID, &w.AmountCents, &w.Status, &w.PayeeChannel, &w.PayeeName, &w.PayeeAccount, &w.Note,
		&w.RequestedBy, &w.ReviewedBy, &w.ReviewNote, &w.ExternalRef, &w.CreatedAt, &reviewed)
	if reviewed.Valid {
		w.ReviewedAt = &reviewed.Time
	}
	return w, err
}

func (s *Service) GetWithdrawal(ctx context.Context, id uint64) (Withdrawal, error) {
	w, err := scanWithdrawal(s.db.QueryRowContext(ctx, withdrawalSelect+`WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return w, ErrNotFound
	}
	return w, err
}

// ListWithdrawals 列出提现申请。tenantID 为 0 表示全平台，status 为空表示全部。
func (s *Service) ListWithdrawals(ctx context.Context, tenantID uint64, status string) ([]Withdrawal, error) {
	rows, err := s.db.QueryContext(ctx, withdrawalSelect+`WHERE (? = 0 OR tenant_id = ?) AND (? = '' OR status = ?) ORDER BY id DESC LIMIT 200`,
		tenantID, tenantID, status, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Withdrawal{}
	for rows.Next() {
		w, err := scanWithdrawal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}
