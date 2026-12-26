-- 商品图片：卖号、租号放皮肤、英雄、战绩截图，代练、陪玩放案例截图。JSON 数组，第一张是封面。
ALTER TABLE boost_items ADD COLUMN images JSON NULL AFTER description;
