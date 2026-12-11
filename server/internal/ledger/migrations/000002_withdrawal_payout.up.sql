-- 提现自动打款（支付宝转账）
ALTER TABLE withdrawals
  ADD COLUMN payout_no         VARCHAR(32)  NOT NULL DEFAULT '' AFTER external_ref,
  ADD COLUMN payout_attempts   INT          NOT NULL DEFAULT 0 AFTER payout_no,
  ADD COLUMN payout_error      VARCHAR(255) NOT NULL DEFAULT '' AFTER payout_attempts,
  ADD COLUMN payout_started_at DATETIME(3)  NULL AFTER payout_error;
