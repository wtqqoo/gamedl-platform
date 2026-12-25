-- 买家评价：订单完成后评一次，店铺可以回复一次。
CREATE TABLE boost_reviews (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  order_id   BIGINT UNSIGNED  NOT NULL,
  tenant_id  BIGINT UNSIGNED  NOT NULL,
  shop_id    BIGINT UNSIGNED  NOT NULL,
  item_id    BIGINT UNSIGNED  NOT NULL,
  buyer_id   BIGINT UNSIGNED  NOT NULL,
  kind       VARCHAR(16)      NOT NULL,
  rating     TINYINT UNSIGNED NOT NULL,
  content    VARCHAR(500)     NOT NULL DEFAULT '',
  reply      VARCHAR(500)     NOT NULL DEFAULT '',
  replied_at DATETIME(3)      NULL,
  created_at DATETIME(3)      NOT NULL,
  UNIQUE KEY uk_boost_reviews_order (order_id),
  KEY idx_boost_reviews_shop (shop_id, id),
  KEY idx_boost_reviews_tenant (tenant_id, id),
  CONSTRAINT fk_boost_reviews_order FOREIGN KEY (order_id) REFERENCES boost_orders(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
