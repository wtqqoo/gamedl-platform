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
	WithdrawPaying   = "paying"   // 自动打款中，等渠道结果
	WithdrawPaid     = "paid"     // 已打款
	WithdrawRejected = "rejected" // 已驳回，钱退回可提现
)

// 打款有两种方式：平台财务人工转账后填流水号（ApproveWithdrawal），
// 或者渠道自动转账（StartPayout，目前支持支付宝账户）。
const (
	PayeeAlipay = "alipay"
	PayeeBank   = "bank"
)

type Withdrawal struct {
	ID           uint64 `json:"id"`
	TenantID     uint64 `json:"tenant_id"`
	AmountCents  int64  `json:"amount_cents"`
	Status       string `json:"status"`
	PayeeChannel string `json:"payee_channel"`
	PayeeName    string `json:"payee_name"`
	PayeeAccount string `json:"payee_account"`
	Note         string `json:"note"`
	RequestedBy  uint64 `json:"requested_by"`
	ReviewedBy   uint64 `json:"reviewed_by,omitempty"`
	ReviewNote   string `json:"review_note"`
	ExternalRef  string `json:"external_ref"`
	// 自动打款：单号、第几次、上次失败原因（失败后回到待打款）
	PayoutNo       string     `json:"payout_no"`
	PayoutAttempts int        `json:"payout_attempts"`
	PayoutError    string     `json:"payout_error"`
	CreatedAt      time.Time  `json:"created_at"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
	// 只在平台审核列表里有（见 AnnotatePayees）：first 是这个商家第一次提现，
	// changed 是收款账户和上一笔已打款的不一样，PrevPayee 是上一笔的收款账户。
	PayeeHint string `json:"payee_hint,omitempty"`
	PrevPayee *Payee `json:"prev_payee,omitempty"`
}

// Payee 是一笔提现的收款账户。
type Payee struct {
	Channel string `json:"channel"`
	Name    string `json:"name"`
	Account string `json:"account"`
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
	return s.review(ctx, id, adminID, WithdrawPaid, externalRef, note, paidLegs)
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
		w, err := lockWithdrawal(ctx, tx, id)
		if err != nil {
			return err
		}
		switch w.Status {
		case WithdrawPending:
		case WithdrawPaying:
			return ErrPayoutInProgress
		default:
			return ErrWrongState
		}
		return s.finish(ctx, tx, w, status, adminID, externalRef, note, legs(w))
	})
	if err != nil {
		return Withdrawal{}, err
	}
	return s.GetWithdrawal(ctx, id)
}

// lockWithdrawal 在事务里锁住一笔提现。
func lockWithdrawal(ctx context.Context, tx *sql.Tx, id uint64) (Withdrawal, error) {
	w, err := scanWithdrawal(tx.QueryRowContext(ctx, withdrawalSelect+`WHERE id = ? FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return w, ErrNotFound
	}
	return w, err
}

// finish 把提现记成已打款或已驳回：改状态、记账、通知申请人。
func (s *Service) finish(ctx context.Context, tx *sql.Tx, w Withdrawal, status string, adminID uint64, externalRef, note string, legs []Leg) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE withdrawals SET status = ?, reviewed_by = ?, review_note = ?, external_ref = ?, reviewed_at = ? WHERE id = ?`,
		status, adminID, note, externalRef, s.m.now(), w.ID); err != nil {
		return err
	}
	kind := map[string]string{WithdrawPaid: "withdraw_paid", WithdrawRejected: "withdraw_rejected"}[status]
	if _, err := s.Post(ctx, tx, Txn{RefType: "withdrawal", RefID: w.ID, Kind: kind, Memo: note, Legs: legs}); err != nil {
		return err
	}
	n := notify.Notice{UserIDs: []uint64{w.RequestedBy}, Kind: "withdrawal." + status, RefType: "withdrawal", RefID: w.ID,
		Title: "提现已到账", Body: fmt.Sprintf("%d.%02d 元已打款，转账流水号 %s", w.AmountCents/100, w.AmountCents%100, externalRef)}
	if status == WithdrawRejected {
		n.Title, n.Body = "提现被驳回", fmt.Sprintf("%d.%02d 元已退回可提现余额。原因：%s", w.AmountCents/100, w.AmountCents%100, note)
	}
	return s.m.cfg.Notify.Send(ctx, tx, n)
}

func paidLegs(w Withdrawal) []Leg {
	return []Leg{{Tenant(w.TenantID, Withdrawing), -w.AmountCents}, {Platform(Clearing), w.AmountCents}}
}

const withdrawalSelect = `SELECT id, tenant_id, amount_cents, status, payee_channel, payee_name, payee_account, note,
 requested_by, IFNULL(reviewed_by, 0), review_note, external_ref, payout_no, payout_attempts, payout_error, created_at, reviewed_at FROM withdrawals `

func scanWithdrawal(sc interface{ Scan(...any) error }) (Withdrawal, error) {
	var w Withdrawal
	var reviewed sql.NullTime
	err := sc.Scan(&w.ID, &w.TenantID, &w.AmountCents, &w.Status, &w.PayeeChannel, &w.PayeeName, &w.PayeeAccount, &w.Note,
		&w.RequestedBy, &w.ReviewedBy, &w.ReviewNote, &w.ExternalRef, &w.PayoutNo, &w.PayoutAttempts, &w.PayoutError, &w.CreatedAt, &reviewed)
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

// AnnotatePayees 给平台审核提现时提个醒：和这个商家在这笔之前最近一笔已打款的提现比，
// 没有就是第一次提现（first），收款方式、姓名或账号有一样不同就是换了收款账户（changed）。
// 店主账号被盗后，对方通常会把钱提到自己的账户，这时候先联系店主确认再打款。
func (s *Service) AnnotatePayees(ctx context.Context, ws []Withdrawal) error {
	for i := range ws {
		w := &ws[i]
		var p Payee
		err := s.db.QueryRowContext(ctx, `SELECT payee_channel, payee_name, payee_account FROM withdrawals
 WHERE tenant_id = ? AND status = 'paid' AND id < ? ORDER BY id DESC LIMIT 1`, w.TenantID, w.ID).Scan(&p.Channel, &p.Name, &p.Account)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			w.PayeeHint = "first"
		case err != nil:
			return err
		case p.Channel != w.PayeeChannel || p.Name != w.PayeeName || p.Account != w.PayeeAccount:
			w.PayeeHint, w.PrevPayee = "changed", &p
		}
	}
	return nil
}

// ListWithdrawals 按 id 倒序列出提现申请，beforeID 是上一页最后一条。tenantID 为 0 表示全平台，status 为空表示全部。
// 第二个返回值表示后面还有。
func (s *Service) ListWithdrawals(ctx context.Context, tenantID uint64, status string, beforeID uint64, limit int) ([]Withdrawal, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, withdrawalSelect+`WHERE (? = 0 OR tenant_id = ?) AND (? = '' OR status = ?) AND (? = 0 OR id < ?)
		ORDER BY id DESC LIMIT ?`, tenantID, tenantID, status, status, beforeID, beforeID, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Withdrawal{}
	for rows.Next() {
		w, err := scanWithdrawal(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, w)
	}
	if len(out) > limit {
		return out[:limit], true, rows.Err()
	}
	return out, false, rows.Err()
}
