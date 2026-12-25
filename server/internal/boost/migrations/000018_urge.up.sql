-- 买家催单：记下上次催的时间，一小时内只能催一次。
-- （版本号跳过 13 到 17：留给还没合并的 PR。）
ALTER TABLE boost_orders
  ADD COLUMN last_urged_at DATETIME(3) NULL;
