-- 用户在公众号下的 OpenID（网页授权取得），微信内网页支付（JSAPI）要用。
CREATE TABLE wechat_openids (
  user_id    BIGINT UNSIGNED NOT NULL,
  app_id     VARCHAR(32)     NOT NULL,
  openid     VARCHAR(64)     NOT NULL,
  created_at DATETIME(3)     NOT NULL,
  updated_at DATETIME(3)     NOT NULL,
  PRIMARY KEY (user_id, app_id),
  CONSTRAINT fk_wechat_openids_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
