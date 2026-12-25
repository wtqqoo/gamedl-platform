-- 商家入驻申请：用户在 App 里提交，平台审核通过后开通商家（租户），申请人是店主，并按申请自动建好第一个店铺。
CREATE TABLE merchant_applications (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id       BIGINT UNSIGNED NOT NULL,
  shop_name     VARCHAR(64)     NOT NULL,
  contact_name  VARCHAR(32)     NOT NULL,
  game_ids      JSON            NOT NULL,
  kinds         JSON            NOT NULL,
  intro         VARCHAR(1000)   NOT NULL DEFAULT '',
  images        JSON            NULL,
  status        VARCHAR(16)     NOT NULL, -- pending | approved | rejected
  reject_reason VARCHAR(200)    NOT NULL DEFAULT '',
  tenant_id     BIGINT UNSIGNED NULL,
  reviewed_by   BIGINT UNSIGNED NULL,
  reviewed_at   DATETIME(3)     NULL,
  created_at    DATETIME(3)     NOT NULL,
  KEY idx_merchant_applications_user (user_id, id),
  KEY idx_merchant_applications_status (status, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
