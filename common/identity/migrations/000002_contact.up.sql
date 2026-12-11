-- 手机号和邮箱：可选，全平台唯一，可以用来登录（不用填租户代码）。NULL 不参与唯一约束。
ALTER TABLE users
  ADD COLUMN phone VARCHAR(20)  NULL AFTER username,
  ADD COLUMN email VARCHAR(254) NULL AFTER phone,
  ADD UNIQUE KEY uk_users_phone (phone),
  ADD UNIQUE KEY uk_users_email (email),
  ADD KEY idx_users_username (username);
