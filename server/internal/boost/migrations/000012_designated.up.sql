-- 买家下陪玩单时点名的陪玩师：只有 Ta 能接，店铺也只能派给 Ta。
-- （版本号跳过 11：11 留给商家入驻申请。）
ALTER TABLE boost_orders
  ADD COLUMN designated_booster_id BIGINT UNSIGNED NULL AFTER booster_id,
  ADD KEY idx_boost_orders_designated (designated_booster_id, status);
