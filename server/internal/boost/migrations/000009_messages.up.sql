-- 订单消息：买家、打手（陪玩师）、店铺在订单里沟通。编号跳过 000008（留给买家评价那个 PR）。
CREATE TABLE boost_messages (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  order_id    BIGINT UNSIGNED NOT NULL,
  tenant_id   BIGINT UNSIGNED NOT NULL,
  sender_id   BIGINT UNSIGNED NOT NULL,
  sender_role VARCHAR(16)     NOT NULL, -- buyer | booster | shop
  content     VARCHAR(500)    NOT NULL DEFAULT '',
  images      JSON            NULL,
  created_at  DATETIME(3)     NOT NULL,
  KEY idx_boost_messages_order (order_id, id),
  CONSTRAINT fk_boost_messages_order FOREIGN KEY (order_id) REFERENCES boost_orders (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
