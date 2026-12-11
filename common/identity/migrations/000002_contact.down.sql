ALTER TABLE users DROP INDEX idx_users_username, DROP INDEX uk_users_email, DROP INDEX uk_users_phone, DROP COLUMN email, DROP COLUMN phone;
