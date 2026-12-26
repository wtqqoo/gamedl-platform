-- 评价晒图：最多 4 张（迁移 13 到 24 留给开着的 PR）
ALTER TABLE boost_reviews ADD COLUMN images JSON NULL AFTER content;
