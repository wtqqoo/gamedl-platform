-- 回滚前必须先处理掉自定价订单（product_id 为 NULL）和部分退款订单（status = partially_refunded），否则会失败。
-- product_id 上有外键，改回 NOT NULL 需要先删外键再加回来。
ALTER TABLE payment_orders DROP FOREIGN KEY fk_payment_orders_product;
ALTER TABLE payment_orders
  DROP COLUMN refunded_cents,
  MODIFY product_id BIGINT UNSIGNED NOT NULL,
  MODIFY status VARCHAR(16) NOT NULL;
ALTER TABLE payment_orders
  ADD CONSTRAINT fk_payment_orders_product FOREIGN KEY (product_id) REFERENCES payment_products(id);
