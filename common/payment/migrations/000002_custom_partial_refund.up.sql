-- 1. 业务自定价订单（例如按段位差计价的代练单）不关联商品目录，product_id 可以为空。
-- 2. 支持部分退款：refunded_cents 是已成功退款的累计金额；
--    status 增加 partially_refunded（部分退款），全部退完才是 refunded。
ALTER TABLE payment_orders
  MODIFY product_id BIGINT UNSIGNED NULL,
  MODIFY status VARCHAR(20) NOT NULL,
  ADD COLUMN refunded_cents INT UNSIGNED NOT NULL DEFAULT 0 AFTER amount_cents;

-- 历史数据：已退款订单都是全额退款。
UPDATE payment_orders SET refunded_cents = amount_cents WHERE status = 'refunded';
