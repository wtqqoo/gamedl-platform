ALTER TABLE users ADD must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
 ADD auto_created BOOLEAN NOT NULL DEFAULT FALSE, ADD locked_until DATETIME(3);
CREATE TABLE password_failures(user_id BIGINT UNSIGNED NOT NULL, failed_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),KEY(user_id,failed_at), FOREIGN KEY(user_id) REFERENCES users(id));
ALTER TABLE tenants ADD suspended BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE account_sessions (
 id CHAR(36) PRIMARY KEY, user_id BIGINT UNSIGNED NOT NULL, client VARCHAR(8) NOT NULL,
 end_reason VARCHAR(20) NOT NULL DEFAULT '', KEY idx_user_client(user_id,client,end_reason),
 FOREIGN KEY(user_id) REFERENCES users(id)
);
ALTER TABLE refresh_tokens ADD session_id CHAR(36), ADD CONSTRAINT fk_refresh_session FOREIGN KEY(session_id) REFERENCES account_sessions(id);
ALTER TABLE sms_codes MODIFY phone VARCHAR(254) NOT NULL, ADD KEY idx_code_ip(client_ip,created_at);
