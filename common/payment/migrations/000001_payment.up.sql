-- 支付模块自带的表。依赖账号模块的 tenants / users，要在 identity.Migrate 之后执行。
-- 金额一律用“分”存整数，避免浮点误差。时间一律存 UTC。

-- 商品目录。tenant_id 为 NULL 表示全平台可买；否则只有该租户的用户能看到和购买。
CREATE TABLE payment_products (
  id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id   BIGINT UNSIGNED NULL,
  tenant_key  BIGINT UNSIGNED AS (IFNULL(tenant_id, 0)) STORED,
  code        VARCHAR(64)   NOT NULL,
  name        VARCHAR(128)  NOT NULL,
  description VARCHAR(1000) NOT NULL DEFAULT '',
  price_cents INT UNSIGNED  NOT NULL,
  active      BOOLEAN       NOT NULL DEFAULT TRUE,
  created_at  DATETIME(3)   NOT NULL,
  updated_at  DATETIME(3)   NOT NULL,
  UNIQUE KEY uk_payment_products_code (tenant_key, code),
  CONSTRAINT fk_payment_products_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 订单。title / amount_cents 是下单时商品的快照，商品改价不影响已下的单。
-- status: pending 待支付 / paid 已支付 / closed 已关闭（取消或超时） / refunded 已退款
-- channel: 发起支付时选择的渠道（mock / wechat / alipay），未发起支付时为空。
CREATE TABLE payment_orders (
  id               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  order_no         VARCHAR(32)  NOT NULL,
  tenant_id        BIGINT UNSIGNED NULL,
  user_id          BIGINT UNSIGNED NOT NULL,
  product_id       BIGINT UNSIGNED NOT NULL,
  title            VARCHAR(128) NOT NULL,
  amount_cents     INT UNSIGNED NOT NULL,
  currency         CHAR(3)      NOT NULL DEFAULT 'CNY',
  status           VARCHAR(16)  NOT NULL,
  channel          VARCHAR(16)  NOT NULL DEFAULT '',
  channel_trade_no VARCHAR(64)  NULL,
  paid_at          DATETIME(3)  NULL,
  closed_at        DATETIME(3)  NULL,
  refunded_at      DATETIME(3)  NULL,
  expires_at       DATETIME(3)  NOT NULL,
  metadata         JSON         NULL,
  created_at       DATETIME(3)  NOT NULL,
  updated_at       DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_payment_orders_no (order_no),
  UNIQUE KEY uk_payment_orders_trade (channel, channel_trade_no),
  KEY idx_payment_orders_user (user_id, id),
  KEY idx_payment_orders_tenant (tenant_id, id),
  KEY idx_payment_orders_status_expires (status, expires_at),
  CONSTRAINT fk_payment_orders_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
  CONSTRAINT fk_payment_orders_user FOREIGN KEY (user_id) REFERENCES users(id),
  CONSTRAINT fk_payment_orders_product FOREIGN KEY (product_id) REFERENCES payment_products(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 订单流水：创建、发起支付、回调原文、支付成功、重复回调、金额不符、关闭、退款等，只增不改，用于对账和排查。
CREATE TABLE payment_events (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  order_id   BIGINT UNSIGNED NOT NULL,
  type       VARCHAR(32) NOT NULL,
  channel    VARCHAR(16) NOT NULL DEFAULT '',
  detail     MEDIUMTEXT  NOT NULL,
  created_at DATETIME(3) NOT NULL,
  KEY idx_payment_events_order (order_id, id),
  CONSTRAINT fk_payment_events_order FOREIGN KEY (order_id) REFERENCES payment_orders(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 退款。目前只支持全额退款，一个订单最多一笔进行中或成功的退款。
-- status: processing 处理中 / success 成功 / failed 失败（失败后可以重新发起）
CREATE TABLE payment_refunds (
  id                BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  refund_no         VARCHAR(32)  NOT NULL,
  order_id          BIGINT UNSIGNED NOT NULL,
  amount_cents      INT UNSIGNED NOT NULL,
  reason            VARCHAR(255) NOT NULL DEFAULT '',
  status            VARCHAR(16)  NOT NULL,
  channel_refund_no VARCHAR(64)  NULL,
  operator_id       BIGINT UNSIGNED NULL,
  created_at        DATETIME(3)  NOT NULL,
  finished_at       DATETIME(3)  NULL,
  UNIQUE KEY uk_payment_refunds_no (refund_no),
  KEY idx_payment_refunds_order (order_id),
  CONSTRAINT fk_payment_refunds_order FOREIGN KEY (order_id) REFERENCES payment_orders(id),
  CONSTRAINT fk_payment_refunds_operator FOREIGN KEY (operator_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
