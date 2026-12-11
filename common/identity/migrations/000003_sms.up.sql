-- 短信验证码。只存 HMAC，不存明文；用过、过期或试错 5 次即作废。
CREATE TABLE sms_codes (
  id         BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
  phone      VARCHAR(20)      NOT NULL,
  purpose    VARCHAR(16)      NOT NULL,
  code_hash  CHAR(64)         NOT NULL,
  attempts   TINYINT UNSIGNED NOT NULL DEFAULT 0,
  used       BOOLEAN          NOT NULL DEFAULT FALSE,
  client_ip  VARCHAR(45)      NOT NULL DEFAULT '',
  expires_at DATETIME(3)      NOT NULL,
  created_at DATETIME(3)      NOT NULL,
  KEY idx_sms_codes_phone (phone, purpose, id),
  KEY idx_sms_codes_created (phone, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 验证码注册的账号可以暂时没有密码（NULL），之后用 POST /auth/password 设置。
ALTER TABLE users MODIFY password_hash VARCHAR(100) NULL;
