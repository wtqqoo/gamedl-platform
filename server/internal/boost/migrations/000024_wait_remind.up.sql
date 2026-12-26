-- 付款后迟迟没人接单时提醒商家：记下提醒过的时间，只提醒一次（迁移 13 到 23 留给开着的 PR）
ALTER TABLE boost_orders ADD COLUMN wait_remind_at DATETIME(3) NULL AFTER paid_at;
