-- 买家收藏的店铺。（版本号跳过 6：6 留给陪玩师主页。）
CREATE TABLE shop_favorites (
  user_id    BIGINT UNSIGNED NOT NULL,
  shop_id    BIGINT UNSIGNED NOT NULL,
  created_at DATETIME(3)     NOT NULL,
  PRIMARY KEY (user_id, shop_id),
  KEY idx_shop_favorites_shop (shop_id),
  CONSTRAINT fk_shop_favorites_user FOREIGN KEY (user_id) REFERENCES users(id),
  CONSTRAINT fk_shop_favorites_shop FOREIGN KEY (shop_id) REFERENCES shops(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
