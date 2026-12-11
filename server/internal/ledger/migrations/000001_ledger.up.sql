-- 账户：租户三个余额（冻结中、可提现、提现中），平台两个（外部资金、抽佣收入）
CREATE TABLE ledger_accounts (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  owner_type    VARCHAR(16)  NOT NULL,
  owner_id      BIGINT UNSIGNED NOT NULL,
  bucket        VARCHAR(16)  NOT NULL,
  balance_cents BIGINT       NOT NULL DEFAULT 0,
  updated_at    DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_ledger_accounts (owner_type, owner_id, bucket)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 一笔记账（借贷相加为 0）。同一业务对象的同一种操作只能记一次。
CREATE TABLE ledger_txns (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  ref_type   VARCHAR(32)  NOT NULL,
  ref_id     BIGINT UNSIGNED NOT NULL,
  kind       VARCHAR(32)  NOT NULL,
  memo       VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_ledger_txns (ref_type, ref_id, kind)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE ledger_entries (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  txn_id        BIGINT UNSIGNED NOT NULL,
  account_id    BIGINT UNSIGNED NOT NULL,
  delta_cents   BIGINT      NOT NULL,
  balance_after BIGINT      NOT NULL,
  created_at    DATETIME(3) NOT NULL,
  KEY idx_ledger_entries_account (account_id, id),
  CONSTRAINT fk_ledger_entries_txn FOREIGN KEY (txn_id) REFERENCES ledger_txns (id),
  CONSTRAINT fk_ledger_entries_account FOREIGN KEY (account_id) REFERENCES ledger_accounts (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE withdrawals (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id     BIGINT UNSIGNED NOT NULL,
  amount_cents  BIGINT       NOT NULL,
  status        VARCHAR(16)  NOT NULL,
  payee_channel VARCHAR(16)  NOT NULL,
  payee_name    VARCHAR(64)  NOT NULL,
  payee_account VARCHAR(64)  NOT NULL,
  note          VARCHAR(255) NOT NULL DEFAULT '',
  requested_by  BIGINT UNSIGNED NOT NULL,
  reviewed_by   BIGINT UNSIGNED NULL,
  review_note   VARCHAR(255) NOT NULL DEFAULT '',
  external_ref  VARCHAR(64)  NOT NULL DEFAULT '',
  created_at    DATETIME(3)  NOT NULL,
  reviewed_at   DATETIME(3)  NULL,
  KEY idx_withdrawals_tenant (tenant_id, id),
  KEY idx_withdrawals_status (status, id),
  CONSTRAINT fk_withdrawals_tenant FOREIGN KEY (tenant_id) REFERENCES tenants (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
