-- 商家群每日经营日报：记下每个商家哪天的日报已经处理过，多个实例同时跑也只发一次（见 dailyreport.go）。
CREATE TABLE boost_daily_reports (
  tenant_id   BIGINT UNSIGNED NOT NULL,
  report_date DATE            NOT NULL,
  created_at  DATETIME(3)     NOT NULL,
  PRIMARY KEY (tenant_id, report_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
