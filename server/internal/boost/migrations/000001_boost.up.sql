-- 代练业务表。依赖 market（shops、games、tenants）、payment（payment_orders）和 identity（users），要在它们之后执行。

-- 代练商品：店铺为某个游戏发布的代练服务。
-- step_prices: {"钻石": 3000, ...} 表示从该段位升到下一段位的价格（分）；没有的段位表示不接这一段。
-- 按段位名而不是下标存，平台调整段位列表时，已有价格不会错位。
CREATE TABLE boost_items (
  id               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id        BIGINT UNSIGNED NOT NULL,
  shop_id          BIGINT UNSIGNED NOT NULL,
  game_id          BIGINT UNSIGNED NOT NULL,
  title            VARCHAR(64)     NOT NULL,
  description      VARCHAR(2000)   NOT NULL DEFAULT '',
  step_prices      JSON            NOT NULL,
  hours_per_step   INT UNSIGNED    NOT NULL DEFAULT 24,
  require_account  BOOLEAN         NOT NULL DEFAULT TRUE,
  active           BOOLEAN         NOT NULL DEFAULT TRUE,
  created_at       DATETIME(3)     NOT NULL,
  updated_at       DATETIME(3)     NOT NULL,
  KEY idx_boost_items_shop (shop_id, game_id),
  KEY idx_boost_items_tenant (tenant_id),
  CONSTRAINT fk_boost_items_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
  CONSTRAINT fk_boost_items_shop FOREIGN KEY (shop_id) REFERENCES shops(id),
  CONSTRAINT fk_boost_items_game FOREIGN KEY (game_id) REFERENCES games(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 代练订单。一笔代练订单对应一笔支付订单（order_no）。
-- status: pending_payment 待支付 / waiting 待接单 / in_progress 代练中 / delivered 待验收 /
--         completed 已完成 / disputed 申诉中 / refunded 已退款 / closed 已关闭
-- 下单时把价格、段位、抽佣比例都存成快照，之后改商品或改抽佣都不影响这笔订单。
CREATE TABLE boost_orders (
  id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  order_no        VARCHAR(32)     NOT NULL,
  tenant_id       BIGINT UNSIGNED NOT NULL,
  shop_id         BIGINT UNSIGNED NOT NULL,
  game_id         BIGINT UNSIGNED NOT NULL,
  item_id         BIGINT UNSIGNED NOT NULL,
  buyer_id        BIGINT UNSIGNED NOT NULL,
  booster_id      BIGINT UNSIGNED NULL,
  title           VARCHAR(128)    NOT NULL,
  server          VARCHAR(64)     NOT NULL DEFAULT '',
  from_rank       VARCHAR(64)     NOT NULL,
  to_rank         VARCHAR(64)     NOT NULL,
  steps           INT UNSIGNED    NOT NULL,
  amount_cents    INT UNSIGNED    NOT NULL,
  commission_bps  INT UNSIGNED    NOT NULL,
  promised_hours  INT UNSIGNED    NOT NULL,
  buyer_note      VARCHAR(500)    NOT NULL DEFAULT '',
  status          VARCHAR(20)     NOT NULL,
  paid_at         DATETIME(3)     NULL,
  created_at      DATETIME(3)     NOT NULL,
  updated_at      DATETIME(3)     NOT NULL,
  UNIQUE KEY uk_boost_orders_no (order_no),
  KEY idx_boost_orders_buyer (buyer_id, id),
  KEY idx_boost_orders_tenant (tenant_id, status, id),
  KEY idx_boost_orders_booster (booster_id, status),
  CONSTRAINT fk_boost_orders_pay FOREIGN KEY (order_no) REFERENCES payment_orders(order_no),
  CONSTRAINT fk_boost_orders_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
  CONSTRAINT fk_boost_orders_shop FOREIGN KEY (shop_id) REFERENCES shops(id),
  CONSTRAINT fk_boost_orders_game FOREIGN KEY (game_id) REFERENCES games(id),
  CONSTRAINT fk_boost_orders_item FOREIGN KEY (item_id) REFERENCES boost_items(id),
  CONSTRAINT fk_boost_orders_buyer FOREIGN KEY (buyer_id) REFERENCES users(id),
  CONSTRAINT fk_boost_orders_booster FOREIGN KEY (booster_id) REFERENCES boosters(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 买家交给打手的游戏账号，AES-256-GCM 加密（附加数据是订单号），只对接单打手解密，订单结束后删除。
CREATE TABLE boost_credentials (
  boost_order_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  ciphertext     VARBINARY(4096) NOT NULL,
  created_at     DATETIME(3)     NOT NULL,
  CONSTRAINT fk_boost_credentials_order FOREIGN KEY (boost_order_id) REFERENCES boost_orders(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
