-- 租号：店铺可以为每个游戏单独开通租号。老数据默认不开通。
ALTER TABLE shop_games
  ADD COLUMN rental_enabled BOOLEAN NOT NULL DEFAULT FALSE AFTER companion_enabled;
