-- 看板按付款时间、完成时间统计（全平台和单个商家），加索引免得订单多了以后全表扫描。
ALTER TABLE boost_orders
  ADD KEY idx_boost_orders_paid (paid_at),
  ADD KEY idx_boost_orders_tenant_paid (tenant_id, paid_at),
  ADD KEY idx_boost_orders_finished (status, finished_at);
