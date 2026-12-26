-- 自动确认前提醒买家：记下提醒过的时间，只提醒一次（迁移 13 到 22 留给开着的 PR）
ALTER TABLE boost_orders ADD COLUMN auto_remind_at DATETIME(3) NULL AFTER auto_accept_at;
