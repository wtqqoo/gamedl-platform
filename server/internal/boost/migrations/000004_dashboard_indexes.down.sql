ALTER TABLE boost_orders
  DROP KEY idx_boost_orders_paid,
  DROP KEY idx_boost_orders_tenant_paid,
  DROP KEY idx_boost_orders_finished;
