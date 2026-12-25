DROP TABLE IF EXISTS booster_settlements;
ALTER TABLE boost_orders
  DROP KEY idx_boost_orders_booster_settle,
  DROP COLUMN booster_settlement_id,
  DROP COLUMN booster_share_bps;
