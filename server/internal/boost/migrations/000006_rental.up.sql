-- 租号（kind = rental）也共用商品表、订单表和流转，差别见 rental.go。
-- 商品：一个租号商品就是店铺的一个游戏账号，按小时计价（hour_price_cents、min_hours..max_hours），另收押金 deposit_cents。
-- 订单：amount_cents = 租金 + 押金，deposit_cents 是其中的押金；deposit_claim_cents 是商家申请扣的押金（等平台裁定）。
ALTER TABLE boost_items
  ADD COLUMN deposit_cents INT UNSIGNED NOT NULL DEFAULT 0 AFTER max_hours;

ALTER TABLE boost_orders
  ADD COLUMN deposit_cents       INT UNSIGNED NOT NULL DEFAULT 0 AFTER amount_cents,
  ADD COLUMN deposit_claim_cents INT UNSIGNED NOT NULL DEFAULT 0 AFTER deposit_cents,
  ADD KEY idx_boost_orders_item (item_id, status),
  ADD KEY idx_boost_orders_deadline (status, deadline_at);

-- 租号商品的账号密码：商家发布时填写，AES-256-GCM 加密（附加数据是 rental-item-商品ID），
-- 只有付款后租期内的买家能解密查看，每次查看都记录。
CREATE TABLE rental_accounts (
  item_id    BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  ciphertext VARBINARY(4096) NOT NULL,
  updated_at DATETIME(3)     NOT NULL,
  CONSTRAINT fk_rental_accounts_item FOREIGN KEY (item_id) REFERENCES boost_items(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
