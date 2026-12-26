-- 意见反馈：用户在 App 里给平台提建议、报问题、投诉，平台在后台回复。
-- （版本号跳过 13 到 21：留给还没合并的 PR。）
CREATE TABLE feedback (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id    BIGINT UNSIGNED NOT NULL,
  category   VARCHAR(16)     NOT NULL,  -- bug | suggest | complaint | other
  content    VARCHAR(1000)   NOT NULL,
  images     JSON            NULL,
  status     VARCHAR(16)     NOT NULL DEFAULT 'open',  -- open | replied
  reply      VARCHAR(1000)   NOT NULL DEFAULT '',
  replied_by BIGINT UNSIGNED NULL,
  replied_at DATETIME(3)     NULL,
  created_at DATETIME(3)     NOT NULL,
  KEY idx_feedback_user (user_id, id),
  KEY idx_feedback_status (status, id),
  CONSTRAINT fk_feedback_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
