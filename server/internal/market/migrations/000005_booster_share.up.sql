-- 打手分成比例（万分比）：订单完成后，店铺到手收入（扣掉退款和平台抽佣）里归打手的部分。
-- 只是店铺和打手之间的记账，平台不经手这笔钱。默认 70%。
ALTER TABLE boosters
  ADD COLUMN share_bps INT UNSIGNED NOT NULL DEFAULT 7000 AFTER deposit_cents;
