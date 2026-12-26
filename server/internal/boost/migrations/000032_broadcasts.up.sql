-- 平台群发通知：平台给所有商家成员或所有打手发站内通知（规则变更、维护公告等），这里留发送记录。
CREATE TABLE platform_broadcasts (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  audience   VARCHAR(16)     NOT NULL, -- merchants 商家成员 | boosters 打手
  title      VARCHAR(64)     NOT NULL,
  body       VARCHAR(1000)   NOT NULL,
  recipients INT UNSIGNED    NOT NULL,
  sent_by    BIGINT UNSIGNED NOT NULL,
  created_at DATETIME(3)     NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
