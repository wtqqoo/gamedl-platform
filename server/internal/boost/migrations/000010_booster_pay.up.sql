-- 打手结算：接单时记下打手的分成比例快照；店铺线下给打手打款后登记一笔结算，把这些订单标为已结算。
-- 编号跳过 000009（留给订单消息那个 PR）。
ALTER TABLE boost_orders
  ADD COLUMN booster_share_bps INT UNSIGNED NOT NULL DEFAULT 0 AFTER booster_id,
  ADD COLUMN booster_settlement_id BIGINT UNSIGNED NULL AFTER booster_share_bps,
  ADD KEY idx_boost_orders_booster_settle (booster_id, booster_settlement_id, status);

-- 已经接单的老订单按打手现在的比例补上
UPDATE boost_orders b JOIN boosters s ON s.id = b.booster_id SET b.booster_share_bps = s.share_bps;

CREATE TABLE booster_settlements (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id    BIGINT UNSIGNED NOT NULL,
  booster_id   BIGINT UNSIGNED NOT NULL,
  order_count  INT UNSIGNED    NOT NULL,
  amount_cents BIGINT          NOT NULL,
  note         VARCHAR(200)    NOT NULL DEFAULT '',
  created_by   BIGINT UNSIGNED NOT NULL,
  created_at   DATETIME(3)     NOT NULL,
  KEY idx_booster_settlements_tenant (tenant_id, id),
  KEY idx_booster_settlements_booster (booster_id, id),
  CONSTRAINT fk_booster_settlements_booster FOREIGN KEY (booster_id) REFERENCES boosters(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
