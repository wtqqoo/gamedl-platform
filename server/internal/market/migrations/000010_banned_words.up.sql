-- 平台违禁词：商品标题和介绍、店铺名称和介绍、打手介绍、入驻申请里出现就拦下。平台后台维护。
-- （版本号跳过 7 到 9：留给开着的收藏、公告、陪玩在线状态 PR。）
CREATE TABLE banned_words (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  word       VARCHAR(32)     NOT NULL,
  created_by BIGINT UNSIGNED NOT NULL,
  created_at DATETIME        NOT NULL,
  UNIQUE KEY uk_banned_words_word (word)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
