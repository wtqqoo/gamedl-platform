-- 商家拉黑的买家：被拉黑的买家不能再在这家商家的店铺下单（已有的订单照常进行）。
-- （版本号跳过 13 到 16：留给还没合并的 PR。）
CREATE TABLE blocked_buyers (
  tenant_id  BIGINT UNSIGNED NOT NULL,
  buyer_id   BIGINT UNSIGNED NOT NULL,
  order_id   BIGINT UNSIGNED NOT NULL,  -- 从哪笔订单拉黑的，列表里给商家认人
  note       VARCHAR(200)    NOT NULL DEFAULT '',
  created_by BIGINT UNSIGNED NOT NULL,
  created_at DATETIME(3)     NOT NULL,
  PRIMARY KEY (tenant_id, buyer_id),
  CONSTRAINT fk_blocked_buyers_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
  CONSTRAINT fk_blocked_buyers_buyer FOREIGN KEY (buyer_id) REFERENCES users(id),
  CONSTRAINT fk_blocked_buyers_order FOREIGN KEY (order_id) REFERENCES boost_orders(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
