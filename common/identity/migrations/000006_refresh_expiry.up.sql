-- 定期清理过期的登录令牌时按过期时间查。
ALTER TABLE refresh_tokens ADD KEY idx_refresh_expires (expires_at);
