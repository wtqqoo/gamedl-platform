-- 延长完成时间的申请：打手或店铺申请，买家同意后截止时间往后延（见 extend.go）。每笔订单同时只有一条待处理的申请。
CREATE TABLE boost_extend_requests (
  order_id     BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  hours        INT UNSIGNED    NOT NULL,
  reason       VARCHAR(300)    NOT NULL,
  requested_by BIGINT UNSIGNED NOT NULL,
  role         VARCHAR(16)     NOT NULL, -- booster | tenant
  created_at   DATETIME(3)     NOT NULL,
  CONSTRAINT fk_boost_extend_order FOREIGN KEY (order_id) REFERENCES boost_orders (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
