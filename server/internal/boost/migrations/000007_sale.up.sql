-- 账号买卖（kind = sale）：一个商品是店铺的一个游戏账号，一口价 price_cents，卖出一次。
-- 账号密码和租号一样存在 rental_accounts（按商品加密），成交后删除。
ALTER TABLE boost_items
  ADD COLUMN price_cents INT UNSIGNED NOT NULL DEFAULT 0 AFTER deposit_cents;
