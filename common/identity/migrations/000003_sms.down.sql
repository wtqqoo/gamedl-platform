-- 回滚前没有密码的账号会得到一个无法匹配任何密码的值，只能由管理员重置密码。
UPDATE users SET password_hash = '!' WHERE password_hash IS NULL;
ALTER TABLE users MODIFY password_hash VARCHAR(100) NOT NULL;
DROP TABLE sms_codes;
