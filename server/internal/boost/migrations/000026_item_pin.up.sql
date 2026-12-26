-- 商品置顶：数字大的排前面，0 表示没置顶。店铺页和商家后台都按它排序。
ALTER TABLE boost_items ADD COLUMN sort INT NOT NULL DEFAULT 0;
