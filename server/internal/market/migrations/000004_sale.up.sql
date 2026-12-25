-- 账号买卖：店铺可以为每个游戏单独开通。老数据默认不开通。
ALTER TABLE shop_games
  ADD COLUMN sale_enabled BOOLEAN NOT NULL DEFAULT FALSE AFTER rental_enabled;
