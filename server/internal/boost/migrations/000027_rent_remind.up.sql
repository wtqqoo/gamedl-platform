-- 租号到期前提醒买家的时间，每笔订单只提醒一次（见 rentremind.go）。
ALTER TABLE boost_orders ADD COLUMN rent_remind_at DATETIME(3) NULL;
