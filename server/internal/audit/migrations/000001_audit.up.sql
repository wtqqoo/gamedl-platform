-- 操作日志：动钱、改权限、改设置的后台操作，谁在什么时候做了什么。只增不改。
CREATE TABLE audit_logs (
  id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  actor_id    BIGINT UNSIGNED NOT NULL,
  actor_role  VARCHAR(16)     NOT NULL,             -- platform 平台管理员 / owner / admin / staff
  tenant_id   BIGINT UNSIGNED NULL,                 -- 和哪个商家有关；平台自己的操作为空
  action      VARCHAR(48)     NOT NULL,             -- 例如 boost.refund、withdrawal.approve
  target_type VARCHAR(32)     NOT NULL DEFAULT '',
  target_id   VARCHAR(64)     NOT NULL DEFAULT '',
  ref         VARCHAR(64)     NOT NULL DEFAULT '',  -- 给人看的编号，例如订单号
  summary     VARCHAR(500)    NOT NULL,
  detail      JSON            NULL,                 -- 请求里留下的字段（敏感字段已打码或不留）
  ip          VARCHAR(64)     NOT NULL DEFAULT '',
  created_at  DATETIME(3)     NOT NULL,
  KEY idx_audit_tenant (tenant_id, id),
  KEY idx_audit_action (action, id),
  KEY idx_audit_actor (actor_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
