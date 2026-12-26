-- 打手邀请码：每个商家一个，打手在 App 里输入就能加入这家当打手。商家可以随时换新码，旧码作废。
CREATE TABLE booster_invites (
  tenant_id  BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  code       VARCHAR(16)     NOT NULL,
  created_by BIGINT UNSIGNED NOT NULL,
  created_at DATETIME(3)     NOT NULL,
  UNIQUE KEY uk_booster_invites_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
