-- 平台下架违规商品：下架后 active 置 0，商家不能自己重新上架，要平台恢复。
-- （版本号跳过 13、14：留给开着的举报和店铺访客 PR。）
ALTER TABLE boost_items
  ADD COLUMN blocked_at DATETIME NULL AFTER active,
  ADD COLUMN blocked_reason VARCHAR(200) NOT NULL DEFAULT '' AFTER blocked_at;
