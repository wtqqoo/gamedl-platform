-- 陪玩师在线状态：打手在工作台点“开始接单”后到 online_until 之前算在线，到点自动下线。
-- （版本号跳过 7、8：留给收藏和公告。）
ALTER TABLE boosters ADD COLUMN online_until DATETIME NULL AFTER listed;
