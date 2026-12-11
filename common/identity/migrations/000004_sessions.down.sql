ALTER TABLE refresh_tokens DROP FOREIGN KEY fk_refresh_session, DROP COLUMN session_id;
DROP TABLE account_sessions,password_failures;
ALTER TABLE tenants DROP COLUMN suspended;
ALTER TABLE users DROP COLUMN must_change_password, DROP COLUMN auto_created, DROP COLUMN locked_until;
-- 保留加宽后的联系方式列，回退时仍可保存已有邮箱记录。
ALTER TABLE sms_codes DROP KEY idx_code_ip;
