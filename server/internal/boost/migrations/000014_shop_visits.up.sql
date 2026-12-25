-- 店铺访客统计：买家打开店铺页时记一次。按北京时间的日期汇总浏览数和访客数（同一访客一天只算一个访客）。
-- shop_visitors 只用来给访客去重，访客 ID 存的是哈希，只保留最近几天。
-- （版本号跳过 13：13 留给举报。）
CREATE TABLE shop_visits (
  shop_id   BIGINT UNSIGNED NOT NULL,
  tenant_id BIGINT UNSIGNED NOT NULL,
  day       DATE NOT NULL,
  views     INT UNSIGNED NOT NULL DEFAULT 0,
  visitors  INT UNSIGNED NOT NULL DEFAULT 0,
  PRIMARY KEY (shop_id, day),
  KEY idx_shop_visits_tenant (tenant_id, day),
  KEY idx_shop_visits_day (day)
);

CREATE TABLE shop_visitors (
  shop_id BIGINT UNSIGNED NOT NULL,
  day     DATE NOT NULL,
  visitor BINARY(16) NOT NULL,
  views   INT UNSIGNED NOT NULL DEFAULT 1,
  PRIMARY KEY (shop_id, day, visitor),
  KEY idx_shop_visitors_day (day)
);
