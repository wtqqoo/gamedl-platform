-- 平台公告和首页横幅，由平台后台维护。（版本号跳过 6、7：留给陪玩师主页和收藏。）
-- kind: banner 首页横幅（要图片，可带链接）/ notice 文字公告
-- audience: buyer 买家 App / tenant 商家后台 / all 都显示（横幅只在买家 App）
CREATE TABLE announcements (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  kind       VARCHAR(16)   NOT NULL,
  audience   VARCHAR(16)   NOT NULL DEFAULT 'buyer',
  title      VARCHAR(64)   NOT NULL,
  body       VARCHAR(1000) NOT NULL DEFAULT '',
  image_url  VARCHAR(512)  NOT NULL DEFAULT '',
  link       VARCHAR(255)  NOT NULL DEFAULT '',
  sort       INT           NOT NULL DEFAULT 0,
  active     BOOLEAN       NOT NULL DEFAULT TRUE,
  starts_at  DATETIME(3)   NULL,
  ends_at    DATETIME(3)   NULL,
  created_at DATETIME(3)   NOT NULL,
  updated_at DATETIME(3)   NOT NULL,
  KEY idx_announcements_live (active, kind)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
