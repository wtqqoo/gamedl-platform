-- 陪玩：店铺可以为每个游戏单独开通陪玩。老数据默认不开通。
ALTER TABLE shop_games
  ADD COLUMN companion_enabled BOOLEAN NOT NULL DEFAULT FALSE AFTER boost_enabled;
