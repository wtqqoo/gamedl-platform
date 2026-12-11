-- 用户自助注销：账号匿名化保留（订单、流水还引用它），记下注销时间。
ALTER TABLE users ADD COLUMN deleted_at DATETIME(3) NULL;
