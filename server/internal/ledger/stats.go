package ledger

import (
	"context"
	"time"
)

// CST 是北京时间。按天统计都按北京时间切日（中国不用夏令时，固定 +8 小时），数据库里的时间是 UTC。
var CST = time.FixedZone("CST", 8*3600)

// DayOf 返回把 UTC 时间列换成北京时间日期（2006-01-02）的 SQL 表达式。
func DayOf(col string) string {
	return "DATE_FORMAT(DATE_ADD(" + col + ", INTERVAL 8 HOUR), '%Y-%m-%d')"
}

// Stats 是运营看板要的资金数字。Daily 的键是北京时间的日期（2006-01-02）。
type Stats struct {
	CommissionDaily   map[string]int64 // 每天记进平台抽佣的金额
	RefundDaily       map[string]int64 // 每天退给买家的金额（所有业务）
	WithdrawPaidCents int64            // 期间打款完成的提现
	WithdrawPaidCount int
	WithdrawPending   int // 当前待审核
	WithdrawPaying    int // 当前渠道打款中
}

// Stats 统计 from 之后的资金数字，提现待办是当前数量，不受 from 影响。
func (s *Service) Stats(ctx context.Context, from time.Time) (Stats, error) {
	st := Stats{}
	var err error
	if st.CommissionDaily, err = s.platformDaily(ctx, Commission, "", from); err != nil {
		return st, err
	}
	if st.RefundDaily, err = s.platformDaily(ctx, Clearing, "refund", from); err != nil {
		return st, err
	}
	if err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(amount_cents), 0) FROM withdrawals WHERE status = ? AND reviewed_at >= ?`,
		WithdrawPaid, from).Scan(&st.WithdrawPaidCount, &st.WithdrawPaidCents); err != nil {
		return st, err
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(status = ?), 0), COALESCE(SUM(status = ?), 0) FROM withdrawals WHERE status IN (?, ?)`,
		WithdrawPending, WithdrawPaying, WithdrawPending, WithdrawPaying).Scan(&st.WithdrawPending, &st.WithdrawPaying)
	return st, err
}

// platformDaily 按天汇总平台某个账户的分录；kind 不为空时只算这种记账。
func (s *Service) platformDaily(ctx context.Context, bucket, kind string, from time.Time) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+DayOf("e.created_at")+` AS d, SUM(e.delta_cents)
		FROM ledger_entries e
		JOIN ledger_accounts a ON a.id = e.account_id
		JOIN ledger_txns t ON t.id = e.txn_id
		WHERE a.owner_type = ? AND a.owner_id = 0 AND a.bucket = ? AND (? = '' OR t.kind = ?) AND e.created_at >= ?
		GROUP BY d`, OwnerPlatform, bucket, kind, kind, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var d string
		var cents int64
		if err := rows.Scan(&d, &cents); err != nil {
			return nil, err
		}
		out[d] = cents
	}
	return out, rows.Err()
}
