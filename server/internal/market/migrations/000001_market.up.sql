-- 游戏交易平台的业务表。依赖 identity 的 tenants / users，要在 identity.Migrate 之后执行。
-- 租户（商家）本身就是 identity 的 tenants 行；这里只补充平台业务需要的信息。

-- 租户资料。status: active 营业 / suspended 被平台暂停
CREATE TABLE tenant_profiles (
  tenant_id      BIGINT UNSIGNED  NOT NULL PRIMARY KEY,
  status         VARCHAR(16)      NOT NULL DEFAULT 'active',
  -- 平台抽佣，单位万分之一（500 = 5%）；NULL 表示用平台默认比例
  commission_bps INT UNSIGNED     NULL,
  created_at     DATETIME(3)      NOT NULL,
  updated_at     DATETIME(3)      NOT NULL,
  CONSTRAINT fk_tenant_profiles_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 租户成员（后台身份）：一个用户可以在多个租户里有不同身份。
-- role: owner 店主 / admin 管理员 / staff 客服。打手不在这里，见 boosters。
CREATE TABLE tenant_members (
  tenant_id  BIGINT UNSIGNED NOT NULL,
  user_id    BIGINT UNSIGNED NOT NULL,
  role       VARCHAR(16)     NOT NULL,
  created_at DATETIME(3)     NOT NULL,
  PRIMARY KEY (tenant_id, user_id),
  KEY idx_tenant_members_user (user_id),
  CONSTRAINT fk_tenant_members_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
  CONSTRAINT fk_tenant_members_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 打手。tenant_id 有值表示挂靠该租户，由租户派单、平台和租户结算；
-- tenant_id 为 NULL 表示平台公共打手（一期不开放，留给公共打手池）。一个用户最多一个打手身份。
-- status: active 可接单 / suspended 暂停
CREATE TABLE boosters (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  user_id       BIGINT UNSIGNED NOT NULL,
  tenant_id     BIGINT UNSIGNED NULL,
  nickname      VARCHAR(64)     NOT NULL,
  status        VARCHAR(16)     NOT NULL DEFAULT 'active',
  credit_score  INT             NOT NULL DEFAULT 100,
  deposit_cents INT UNSIGNED    NOT NULL DEFAULT 0,
  created_at    DATETIME(3)     NOT NULL,
  updated_at    DATETIME(3)     NOT NULL,
  UNIQUE KEY uk_boosters_user (user_id),
  KEY idx_boosters_tenant (tenant_id, status),
  CONSTRAINT fk_boosters_user FOREIGN KEY (user_id) REFERENCES users(id),
  CONSTRAINT fk_boosters_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 游戏字典，由平台统一维护，保证跨店铺可以按游戏聚合搜索。
-- attrs: {"servers": [...], "ranks": [...]}，ranks 从低到高排列，代练按段位差计价时使用。
CREATE TABLE games (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  code       VARCHAR(32)  NOT NULL,
  name       VARCHAR(64)  NOT NULL,
  icon_url   VARCHAR(512) NOT NULL DEFAULT '',
  attrs      JSON         NOT NULL,
  active     BOOLEAN      NOT NULL DEFAULT TRUE,
  sort       INT          NOT NULL DEFAULT 0,
  created_at DATETIME(3)  NOT NULL,
  updated_at DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_games_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 店铺。slug 用在店铺地址里，全平台唯一。theme 是店铺装修配置（JSON），平台不解释其内容。
-- status: open 营业 / closed 店主关闭
CREATE TABLE shops (
  id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id   BIGINT UNSIGNED NOT NULL,
  slug        VARCHAR(32)     NOT NULL,
  name        VARCHAR(64)     NOT NULL,
  intro       VARCHAR(1000)   NOT NULL DEFAULT '',
  logo_url    VARCHAR(512)    NOT NULL DEFAULT '',
  theme       JSON            NULL,
  status      VARCHAR(16)     NOT NULL DEFAULT 'open',
  created_at  DATETIME(3)     NOT NULL,
  updated_at  DATETIME(3)     NOT NULL,
  UNIQUE KEY uk_shops_slug (slug),
  KEY idx_shops_tenant (tenant_id),
  CONSTRAINT fk_shops_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 店铺上架的游戏：店铺可以改展示名、封面和排序，并选择开通哪些业务。
-- 一期只有代练（boost_enabled）；账号买卖、租号、陪玩以后加列。
CREATE TABLE shop_games (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  shop_id       BIGINT UNSIGNED NOT NULL,
  game_id       BIGINT UNSIGNED NOT NULL,
  display_name  VARCHAR(64)     NOT NULL DEFAULT '',
  cover_url     VARCHAR(512)    NOT NULL DEFAULT '',
  sort          INT             NOT NULL DEFAULT 0,
  boost_enabled BOOLEAN         NOT NULL DEFAULT TRUE,
  created_at    DATETIME(3)     NOT NULL,
  updated_at    DATETIME(3)     NOT NULL,
  UNIQUE KEY uk_shop_games (shop_id, game_id),
  KEY idx_shop_games_game (game_id),
  CONSTRAINT fk_shop_games_shop FOREIGN KEY (shop_id) REFERENCES shops(id),
  CONSTRAINT fk_shop_games_game FOREIGN KEY (game_id) REFERENCES games(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
