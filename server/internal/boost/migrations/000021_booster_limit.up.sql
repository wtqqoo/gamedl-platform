-- 商家的打手接单规则：每个打手同时最多做几单（0 表示不限）。只限制打手自己接单，店铺派单不受限。
-- （版本号跳过 13 到 20：留给还没合并的 PR。）
CREATE TABLE boost_tenant_settings (
  tenant_id          BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  booster_max_active INT UNSIGNED    NOT NULL DEFAULT 0,
  updated_at         DATETIME(3)     NOT NULL,
  CONSTRAINT fk_boost_tenant_settings_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
