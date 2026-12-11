package ledger

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"common/payment"
)

// 提现自动打款。状态流转：
//
//	pending --StartPayout--> paying --渠道成功--> paid
//	                           |--渠道明确失败--> pending（记下失败原因，可以重试或驳回）
//	                           `--结果不明------> 保持 paying，SyncPayouts 定时查询
//
// 防止重复打款：同一次打款始终用同一个单号（渠道按单号幂等）；只有渠道明确说没打款，
// 才回到 pending，下次打款换新单号。打款中的提现不能人工打款或驳回。

// PayoutChannels 返回能自动打款的收款方式。
func (m *Module) PayoutChannels() []string {
	out := make([]string, 0, len(m.cfg.Payouts))
	for ch := range m.cfg.Payouts {
		out = append(out, ch)
	}
	slices.Sort(out)
	return out
}

func (m *Module) transfer(w Withdrawal) payment.Transfer {
	title := m.cfg.PayoutTitle
	if title == "" {
		title = "提现"
	}
	return payment.Transfer{
		TransferNo: w.PayoutNo, AmountCents: w.AmountCents,
		PayeeAccount: w.PayeeAccount, PayeeName: w.PayeeName,
		Title: title, Remark: fmt.Sprintf("提现单 %d", w.ID),
	}
}

// StartPayout 平台确认后由渠道自动打款。返回时可能已到账（paid）、仍在处理（paying），
// 或者渠道拒绝（回到 pending，payout_error 写着原因）。
func (s *Service) StartPayout(ctx context.Context, id, adminID uint64, note string) (Withdrawal, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 255 {
		return Withdrawal{}, invalid("说明最多 255 个字")
	}
	var w Withdrawal
	var tr payment.Transferer
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if w, err = lockWithdrawal(ctx, tx, id); err != nil {
			return err
		}
		switch w.Status {
		case WithdrawPending:
		case WithdrawPaying:
			return ErrPayoutInProgress
		default:
			return ErrWrongState
		}
		if tr = s.m.cfg.Payouts[w.PayeeChannel]; tr == nil {
			return invalid("这种收款方式不能自动打款，请人工转账后填写流水号")
		}
		w.PayoutAttempts++
		w.PayoutNo = fmt.Sprintf("W%d-%d", w.ID, w.PayoutAttempts)
		w.Status = WithdrawPaying
		_, err = tx.ExecContext(ctx, `UPDATE withdrawals SET status = 'paying', payout_no = ?, payout_attempts = ?, payout_error = '',
 payout_started_at = ?, reviewed_by = ?, review_note = ? WHERE id = ?`,
			w.PayoutNo, w.PayoutAttempts, s.m.now(), adminID, note, id)
		return err
	})
	if err != nil {
		return Withdrawal{}, err
	}
	// 管理员关掉页面也要把这次调用做完，否则结果只能等定时查询
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	r, err := tr.Transfer(callCtx, s.m.transfer(w))
	if err != nil {
		slog.Warn("ledger: payout result unknown", "withdrawal", id, "payout_no", w.PayoutNo, "err", err)
	} else if err := s.applyPayout(callCtx, id, w.PayoutNo, r); err != nil {
		return Withdrawal{}, err
	}
	return s.GetWithdrawal(ctx, id)
}

// applyPayout 记下渠道返回的打款结果。只处理仍在用这个单号打款的提现，重复调用没有影响。
func (s *Service) applyPayout(ctx context.Context, id uint64, payoutNo string, r payment.TransferResult) error {
	if !r.Done && !r.Failed {
		return nil
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		w, err := lockWithdrawal(ctx, tx, id)
		if err != nil {
			return err
		}
		if w.Status != WithdrawPaying || w.PayoutNo != payoutNo {
			return nil
		}
		if r.Failed {
			reason := strings.TrimSpace(r.Reason)
			if reason == "" {
				reason = "渠道没有返回原因"
			}
			if utf8.RuneCountInString(reason) > 255 {
				reason = string([]rune(reason)[:255])
			}
			slog.Warn("ledger: payout failed", "withdrawal", id, "payout_no", payoutNo, "reason", reason)
			_, err := tx.ExecContext(ctx, `UPDATE withdrawals SET status = 'pending', payout_error = ? WHERE id = ?`, reason, id)
			return err
		}
		ref := r.ChannelRef
		if ref == "" {
			ref = payoutNo
		}
		return s.finish(ctx, tx, w, WithdrawPaid, w.ReviewedBy, ref, w.ReviewNote, paidLegs(w))
	})
}

// SyncPayouts 向渠道查询打款中、且发起超过 olderThan 的提现，返回处理完的笔数。
// 渠道查不到的（请求没到渠道）用同一个单号重新打款。
func (s *Service) SyncPayouts(ctx context.Context, olderThan time.Duration) (int, error) {
	rows, err := s.db.QueryContext(ctx, withdrawalSelect+`WHERE status = 'paying' AND payout_started_at <= ? ORDER BY id LIMIT 100`,
		s.m.now().Add(-olderThan))
	if err != nil {
		return 0, err
	}
	var list []Withdrawal
	for rows.Next() {
		w, err := scanWithdrawal(rows)
		if err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	done := 0
	for _, w := range list {
		tr := s.m.cfg.Payouts[w.PayeeChannel]
		if tr == nil {
			slog.Error("ledger: paying withdrawal but channel has no payout configured", "withdrawal", w.ID, "channel", w.PayeeChannel)
			continue
		}
		t := s.m.transfer(w)
		r, err := tr.QueryTransfer(ctx, t)
		if err == nil && r.NotFound {
			r, err = tr.Transfer(ctx, t)
		}
		if err != nil {
			slog.Warn("ledger: payout query failed", "withdrawal", w.ID, "payout_no", w.PayoutNo, "err", err)
			continue
		}
		if err := s.applyPayout(ctx, w.ID, w.PayoutNo, r); err != nil {
			return done, err
		}
		if r.Done || r.Failed {
			done++
		}
	}
	return done, nil
}
