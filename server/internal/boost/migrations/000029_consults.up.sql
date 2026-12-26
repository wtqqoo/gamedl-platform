-- 售前咨询：买家下单前在店铺页问商家问题。每个买家和每家店一段对话（见 consult.go）。
CREATE TABLE shop_consults (
  id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  shop_id         BIGINT UNSIGNED NOT NULL,
  tenant_id       BIGINT UNSIGNED NOT NULL,
  buyer_id        BIGINT UNSIGNED NOT NULL,
  last_preview    VARCHAR(100)    NOT NULL DEFAULT '',
  last_message_at DATETIME(3)     NOT NULL,
  buyer_unread    INT UNSIGNED    NOT NULL DEFAULT 0,
  shop_unread     INT UNSIGNED    NOT NULL DEFAULT 0,
  created_at      DATETIME(3)     NOT NULL,
  UNIQUE KEY uk_shop_consults (shop_id, buyer_id),
  KEY idx_shop_consults_tenant (tenant_id, last_message_at),
  KEY idx_shop_consults_buyer (buyer_id, last_message_at),
  CONSTRAINT fk_shop_consults_shop FOREIGN KEY (shop_id) REFERENCES shops (id),
  CONSTRAINT fk_shop_consults_buyer FOREIGN KEY (buyer_id) REFERENCES users (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE shop_consult_messages (
  id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  consult_id  BIGINT UNSIGNED NOT NULL,
  sender_id   BIGINT UNSIGNED NOT NULL,
  sender_role VARCHAR(16)     NOT NULL, -- buyer | shop
  content     VARCHAR(2000)   NOT NULL,
  created_at  DATETIME(3)     NOT NULL,
  KEY idx_shop_consult_messages (consult_id, id),
  KEY idx_shop_consult_messages_sender (sender_id, created_at),
  CONSTRAINT fk_shop_consult_messages_consult FOREIGN KEY (consult_id) REFERENCES shop_consults (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
