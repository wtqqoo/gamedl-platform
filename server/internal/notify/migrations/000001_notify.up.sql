CREATE TABLE notifications (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  user_id    BIGINT UNSIGNED NOT NULL,
  kind       VARCHAR(32)  NOT NULL,
  title      VARCHAR(128) NOT NULL,
  body       VARCHAR(500) NOT NULL DEFAULT '',
  ref_type   VARCHAR(32)  NOT NULL DEFAULT '',
  ref_id     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  read_at    DATETIME(3)  NULL,
  created_at DATETIME(3)  NOT NULL,
  KEY idx_notifications_user (user_id, id),
  KEY idx_notifications_unread (user_id, read_at),
  CONSTRAINT fk_notifications_user FOREIGN KEY (user_id) REFERENCES users (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
