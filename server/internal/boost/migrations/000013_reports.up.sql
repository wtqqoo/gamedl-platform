-- 举报：买家举报店铺、商品或评价，平台处理（下架商品、隐藏评价，或驳回）。
-- target_title 是举报时的店铺名、商品标题或评价内容，之后被改了平台也能看到当时的样子。
-- （版本号跳过 11、12：留给商家入驻和陪玩点单。）
CREATE TABLE content_reports (
  id           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  reporter_id  BIGINT UNSIGNED NOT NULL,
  target_type  VARCHAR(16)     NOT NULL,
  target_id    BIGINT UNSIGNED NOT NULL,
  target_title VARCHAR(255)    NOT NULL,
  tenant_id    BIGINT UNSIGNED NOT NULL,
  shop_id      BIGINT UNSIGNED NOT NULL,
  reason       VARCHAR(32)     NOT NULL,
  detail       VARCHAR(500)    NOT NULL DEFAULT '',
  images       JSON            NOT NULL,
  status       VARCHAR(16)     NOT NULL DEFAULT 'pending',
  action       VARCHAR(16)     NOT NULL DEFAULT '',
  note         VARCHAR(200)    NOT NULL DEFAULT '',
  handled_by   BIGINT UNSIGNED NULL,
  handled_at   DATETIME(3)     NULL,
  created_at   DATETIME(3)     NOT NULL,
  KEY idx_content_reports_status (status, id),
  KEY idx_content_reports_target (target_type, target_id, status),
  KEY idx_content_reports_reporter (reporter_id, created_at),
  CONSTRAINT fk_content_reports_reporter FOREIGN KEY (reporter_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 被平台隐藏的评价：店铺页不显示，也不算进评分；商家后台还能看到。
ALTER TABLE boost_reviews ADD COLUMN hidden BOOLEAN NOT NULL DEFAULT FALSE;
