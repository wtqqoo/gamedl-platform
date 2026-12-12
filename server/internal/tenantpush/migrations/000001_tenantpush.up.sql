-- 商家群机器人：每个商家一个地址（企业微信、钉钉、飞书），订单事件推到群里。
CREATE TABLE tenant_webhooks (
  tenant_id  BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  url        VARCHAR(512)    NOT NULL,
  updated_by BIGINT UNSIGNED NOT NULL,
  updated_at DATETIME(3)     NOT NULL,
  CONSTRAINT fk_tenant_webhooks_tenant FOREIGN KEY (tenant_id) REFERENCES tenants (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 待推送的消息：业务事务里写入，后台任务发送，失败按间隔重试。
-- status: pending 待发送 / sent 已发送 / failed 放弃
CREATE TABLE tenant_pushes (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id  BIGINT UNSIGNED NOT NULL,
  kind       VARCHAR(32)     NOT NULL,
  text       VARCHAR(2000)   NOT NULL,
  status     VARCHAR(16)     NOT NULL DEFAULT 'pending',
  attempts   INT UNSIGNED    NOT NULL DEFAULT 0,
  next_at    DATETIME(3)     NOT NULL,
  last_error VARCHAR(500)    NOT NULL DEFAULT '',
  created_at DATETIME(3)     NOT NULL,
  sent_at    DATETIME(3)     NULL,
  KEY idx_tenant_pushes_due (status, next_at),
  KEY idx_tenant_pushes_tenant (tenant_id, id),
  CONSTRAINT fk_tenant_pushes_tenant FOREIGN KEY (tenant_id) REFERENCES tenants (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
