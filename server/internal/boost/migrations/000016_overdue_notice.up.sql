-- 代练/陪玩超过承诺时间后提醒商家和打手一次，记下提醒时间避免重复。
-- （版本号跳过 13 到 15：留给还没合并的举报、店铺访问、商品巡查。）
ALTER TABLE boost_orders
  ADD COLUMN overdue_notified_at DATETIME(3) NULL AFTER deadline_at;
