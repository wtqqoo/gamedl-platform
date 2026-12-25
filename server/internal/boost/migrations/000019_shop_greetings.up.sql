-- 店铺的下单欢迎语：买家付款后自动以店铺身份发到订单消息里。没有这一行或内容为空就不发。
-- （版本号跳过 13 到 18：留给还没合并的 PR。）
CREATE TABLE shop_greetings (
  shop_id    BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  tenant_id  BIGINT UNSIGNED NOT NULL,
  content    VARCHAR(500)    NOT NULL,
  updated_at DATETIME(3)     NOT NULL,
  KEY idx_shop_greetings_tenant (tenant_id),
  CONSTRAINT fk_shop_greetings_shop FOREIGN KEY (shop_id) REFERENCES shops(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
