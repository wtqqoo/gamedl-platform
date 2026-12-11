-- 代练订单流转：接单、交付、验收、申诉、退款的时间点和操作记录。
ALTER TABLE boost_orders
  ADD COLUMN accepted_at    DATETIME(3)  NULL AFTER paid_at,
  ADD COLUMN deadline_at    DATETIME(3)  NULL AFTER accepted_at,     -- 接单时间 + 承诺时长
  ADD COLUMN delivered_at   DATETIME(3)  NULL AFTER deadline_at,
  ADD COLUMN auto_accept_at DATETIME(3)  NULL AFTER delivered_at,    -- 交付后买家不确认，到点自动验收
  ADD COLUMN finished_at    DATETIME(3)  NULL AFTER auto_accept_at,  -- 完成或退款的时间
  ADD COLUMN refunded_cents INT UNSIGNED NOT NULL DEFAULT 0 AFTER amount_cents,
  ADD COLUMN dispute_reason VARCHAR(500) NOT NULL DEFAULT '' AFTER buyer_note,
  ADD KEY idx_boost_orders_sweep (status, paid_at),
  ADD KEY idx_boost_orders_auto_accept (status, auto_accept_at);

-- 操作记录：谁在什么时候做了什么，附带说明和截图地址。只增不改，是申诉仲裁的依据。
-- actor_id 为 NULL 表示系统自动操作。
CREATE TABLE boost_events (
  id             BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  boost_order_id BIGINT UNSIGNED NOT NULL,
  actor_id       BIGINT UNSIGNED NULL,
  actor_role     VARCHAR(16)     NOT NULL,  -- buyer / booster / tenant / platform / system
  type           VARCHAR(32)     NOT NULL,
  note           VARCHAR(1000)   NOT NULL DEFAULT '',
  images         JSON            NULL,
  created_at     DATETIME(3)     NOT NULL,
  KEY idx_boost_events_order (boost_order_id, id),
  CONSTRAINT fk_boost_events_order FOREIGN KEY (boost_order_id) REFERENCES boost_orders(id),
  CONSTRAINT fk_boost_events_actor FOREIGN KEY (actor_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
