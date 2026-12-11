-- 退款期间订单是 refunding；渠道异步退款失败时要恢复到退款前的状态，所以记下来。
ALTER TABLE boost_orders
  ADD COLUMN refund_prev_status VARCHAR(16) NOT NULL DEFAULT '' AFTER status;
