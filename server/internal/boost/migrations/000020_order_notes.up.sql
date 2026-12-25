-- 商家给订单写的内部备注：只有本店成员看得到，买家、打手、平台都看不到。
-- （版本号跳过 13 到 19：留给还没合并的 PR。）
CREATE TABLE boost_order_notes (
  order_id   BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  tenant_id  BIGINT UNSIGNED NOT NULL,
  content    VARCHAR(500)    NOT NULL,
  updated_by BIGINT UNSIGNED NOT NULL,
  updated_at DATETIME(3)     NOT NULL,
  CONSTRAINT fk_boost_order_notes_order FOREIGN KEY (order_id) REFERENCES boost_orders(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
