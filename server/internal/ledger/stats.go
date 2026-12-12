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

// Stats 是看板要的资金数字。Daily 的键是北京时间的日期（2006-01-02）。
type Stats struct {
	CommissionDaily   map[string]int64 // 每天的抽佣：平台看是抽佣收入，商家看是被抽走的
	RefundDaily       map[string]int64 // 每天退给买家的金额
	IncomeDaily       map[string]int64 // 商家才有：每天订单完成后扣掉抽佣进可提现的钱
	WithdrawPaidCents int64            // 期间打款完成的提现
	WithdrawPaidCount int
	WithdrawPending   int // 当前待审核
	WithdrawPaying    int // 当前渠道打款中
}

// Stats 统计 from 之后的资金数字；tenantID 为 0 是全平台，否则只算这个商家。提现待办是当前数量，不受 from 影响。
func (s *Service) Stats(ctx context.Context, tenantID uint64, from time.Time) (Stats, error) {
	st := Stats{}
	var err error
	if tenantID == 0 {
		if st.CommissionDaily, err = s.daily(ctx, OwnerPlatform, 0, Commission, "", from); err != nil {
			return st, err
		}
		if st.RefundDaily, err = s.daily(ctx, OwnerPlatform, 0, Clearing, "refund", from); err != nil {
			return st, err
		}
	} else {
		// 订单完成分账：冻结中 -实收，可提现 +(实收-抽佣)；退款：冻结中 -退款
		if st.IncomeDaily, err = s.daily(ctx, OwnerTenant, tenantID, Available, "settle", from); err != nil {
			return st, err
		}
		gross, err := s.daily(ctx, OwnerTenant, tenantID, Pending, "settle", from)
		if err != nil {
			return st, err
		}
		st.CommissionDaily = map[string]int64{}
		for d, v := range gross {
			st.CommissionDaily[d] = -v - st.IncomeDaily[d]
		}
		refunds, err := s.daily(ctx, OwnerTenant, tenantID, Pending, "refund", from)
		if err != nil {
			return st, err
		}
		st.RefundDaily = map[string]int64{}
		for d, v := range refunds {
			st.RefundDaily[d] = -v
		}
	}
	if err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(amount_cents), 0) FROM withdrawals WHERE (? = 0 OR tenant_id = ?) AND status = ? AND reviewed_at >= ?`,
		tenantID, tenantID, WithdrawPaid, from).Scan(&st.WithdrawPaidCount, &st.WithdrawPaidCents); err != nil {
		return st, err
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(status = ?), 0), COALESCE(SUM(status = ?), 0) FROM withdrawals WHERE (? = 0 OR tenant_id = ?) AND status IN (?, ?)`,
		WithdrawPending, WithdrawPaying, tenantID, tenantID, WithdrawPending, WithdrawPaying).Scan(&st.WithdrawPending, &st.WithdrawPaying)
	return st, err
}

// daily 按天汇总某个账户的分录；kind 不为空时只算这种记账。
func (s *Service) daily(ctx context.Context, ownerType string, ownerID uint64, bucket, kind string, from time.Time) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+DayOf("e.created_at")+` AS d, SUM(e.delta_cents)
		FROM ledger_entries e
		JOIN ledger_accounts a ON a.id = e.account_id
		JOIN ledger_txns t ON t.id = e.txn_id
		WHERE a.owner_type = ? AND a.owner_id = ? AND a.bucket = ? AND (? = '' OR t.kind = ?) AND e.created_at >= ?
		GROUP BY d`, ownerType, ownerID, bucket, kind, kind, from)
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
