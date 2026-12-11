package ledger

import (
	"context"
	"time"
)

// Wallet 是租户的三个余额（分）。
type Wallet struct {
	PendingCents     int64 `json:"pending_cents"`
	AvailableCents   int64 `json:"available_cents"`
	WithdrawingCents int64 `json:"withdrawing_cents"`
}

func (s *Service) balances(ctx context.Context, ownerType string, ownerID uint64) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT bucket, balance_cents FROM ledger_accounts WHERE owner_type = ? AND owner_id = ?`, ownerType, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var b string
		var v int64
		if err := rows.Scan(&b, &v); err != nil {
			return nil, err
		}
		out[b] = v
	}
	return out, rows.Err()
}

func (s *Service) TenantWallet(ctx context.Context, tenantID uint64) (Wallet, error) {
	b, err := s.balances(ctx, OwnerTenant, tenantID)
	return Wallet{PendingCents: b[Pending], AvailableCents: b[Available], WithdrawingCents: b[Withdrawing]}, err
}

// Entry 是账户的一条流水。
type Entry struct {
	ID           uint64    `json:"id"`
	Bucket       string    `json:"bucket"`
	DeltaCents   int64     `json:"delta_cents"`
	BalanceAfter int64     `json:"balance_after"`
	Kind         string    `json:"kind"`
	RefType      string    `json:"ref_type"`
	RefID        uint64    `json:"ref_id"`
	Memo         string    `json:"memo"`
	CreatedAt    time.Time `json:"created_at"`
}

// Entries 按时间倒序列出账户流水。beforeID 为 0 表示从最新开始，用上一页最后一条的 id 翻页。
func (s *Service) Entries(ctx context.Context, ownerType string, ownerID, beforeID uint64, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT e.id, a.bucket, e.delta_cents, e.balance_after, t.kind, t.ref_type, t.ref_id, t.memo, e.created_at
FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id JOIN ledger_txns t ON t.id = e.txn_id
WHERE a.owner_type = ? AND a.owner_id = ? AND (? = 0 OR e.id < ?)
ORDER BY e.id DESC LIMIT ?`, ownerType, ownerID, beforeID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.Bucket, &e.DeltaCents, &e.BalanceAfter, &e.Kind, &e.RefType, &e.RefID, &e.Memo, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Summary 是全平台总账。Balanced 为 false 说明账本出了问题（所有账户之和应为 0）。
type Summary struct {
	TenantPendingCents     int64 `json:"tenant_pending_cents"`
	TenantAvailableCents   int64 `json:"tenant_available_cents"`
	TenantWithdrawingCents int64 `json:"tenant_withdrawing_cents"`
	CommissionCents        int64 `json:"commission_cents"`
	// HeldCents 是平台手上的资金（-clearing），应该等于以上四项之和。
	HeldCents int64 `json:"held_cents"`
	Balanced  bool  `json:"balanced"`
}

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT owner_type, bucket, SUM(balance_cents) FROM ledger_accounts GROUP BY owner_type, bucket`)
	if err != nil {
		return Summary{}, err
	}
	defer rows.Close()
	var sm Summary
	var total int64
	for rows.Next() {
		var ot, b string
		var v int64
		if err := rows.Scan(&ot, &b, &v); err != nil {
			return Summary{}, err
		}
		total += v
		switch ot + "/" + b {
		case OwnerTenant + "/" + Pending:
			sm.TenantPendingCents = v
		case OwnerTenant + "/" + Available:
			sm.TenantAvailableCents = v
		case OwnerTenant + "/" + Withdrawing:
			sm.TenantWithdrawingCents = v
		case OwnerPlatform + "/" + Commission:
			sm.CommissionCents = v
		case OwnerPlatform + "/" + Clearing:
			sm.HeldCents = -v
		}
	}
	sm.Balanced = total == 0
	return sm, rows.Err()
}
