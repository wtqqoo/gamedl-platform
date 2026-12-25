-- 陪玩师主页：头像、自我介绍，以及是否在店铺页公开、接受买家点名下单（listed）。
ALTER TABLE boosters
  ADD COLUMN avatar_url VARCHAR(512) NOT NULL DEFAULT '' AFTER share_bps,
  ADD COLUMN intro      VARCHAR(600) NOT NULL DEFAULT '' AFTER avatar_url,
  ADD COLUMN listed     BOOLEAN      NOT NULL DEFAULT FALSE AFTER intro;
