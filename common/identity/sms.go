package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sync"
	"time"

	"common/ratelimit"
)

// Purpose 是验证码的用途。不同用途的验证码互不通用。
type Purpose string

const (
	PurposeLogin         Purpose = "login"          // 验证码登录（开启 AllowSignup 时新手机号自动注册）
	PurposeSignup        Purpose = "signup"         // 手机号 + 验证码 + 密码注册
	PurposeResetPassword Purpose = "reset_password" // 忘记密码
	PurposeBindPhone     Purpose = "bind_phone"     // 绑定或更换手机号
	PurposeDeleteAccount Purpose = "delete_account" // 注销账号
	PurposeLogin2FA      Purpose = "login_2fa"      // 密码登录后的第二步验证（Config.SecondFactor）
	PurposeVerify        Purpose = "verify"         // 已登录用户确认敏感操作（例如提现），只发到本人手机
)

// SMSSender 是短信渠道（阿里云、腾讯云……）。实现要点：
//   - AccessKey 等密钥只从环境变量读取，不进代码库和数据库；
//   - 按 purpose 选择短信模板，code 填进模板变量；
//   - 返回错误表示没有发出去，接口会提示用户稍后再试。
type SMSSender interface {
	Send(ctx context.Context, phone string, purpose Purpose, code string) error
}

// MockSMS 是开发用的短信渠道：不真正发送，只把验证码写进日志，并记下最近一条供测试读取。
type MockSMS struct {
	mu   sync.Mutex
	last map[string]string
}

func NewMockSMS() *MockSMS { return &MockSMS{last: map[string]string{}} }

func (s *MockSMS) Send(_ context.Context, phone string, purpose Purpose, code string) error {
	s.mu.Lock()
	s.last[phone+"|"+string(purpose)] = code
	s.mu.Unlock()
	slog.Info("identity: mock sms", "phone", phone, "purpose", purpose, "code", code)
	return nil
}

// LastCode 返回最近发给该手机号、该用途的验证码；没有时返回空字符串。
func (s *MockSMS) LastCode(phone string, purpose Purpose) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last[phone+"|"+string(purpose)]
}

var (
	ErrCodeInvalid = errors.New("验证码错误或已过期")
	ErrSMSTooOften = errors.New("发送太频繁，请稍后再试")
	ErrSMSDailyCap = errors.New("今天发送次数已达上限，请明天再试")
	ErrSMSSendFail = errors.New("短信发送失败，请稍后再试")
	errSMSDisabled = errors.New("identity: SMS is not configured")
	errBadPurpose  = errors.New("identity: unknown purpose")
)

// maxCodeAttempts 是一条验证码最多试错几次。
const maxCodeAttempts = 5

func validPurpose(p Purpose) bool {
	switch p {
	case PurposeLogin, PurposeSignup, PurposeResetPassword, PurposeBindPhone, PurposeDeleteAccount, PurposeLogin2FA, PurposeVerify:
		return true
	}
	return false
}

// codeHash 用 JWT 密钥做 HMAC：数据库泄露时也无法离线穷举 6 位验证码。
func (m *Module) codeHash(phone string, p Purpose, code string) string {
	mac := hmac.New(sha256.New, []byte(m.cfg.JWTSecret))
	fmt.Fprintf(mac, "sms|%s|%s|%s", phone, p, code)
	return hex.EncodeToString(mac.Sum(nil))
}

// Proof 生成与用途和标识绑定的 HMAC，例如将验证码摘要限定在指定的接收地址和用途内。
func (m *Module) Proof(namespace, key, value string) string {
	return m.codeHash(key, Purpose(namespace), value)
}
func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// SendCode 生成验证码、入库并通过短信发送。phone 需已规范化。
// 调用方负责人机验证和按 IP 限流；这里负责按手机号限流和每日上限。
func (s *Service) SendCode(ctx context.Context, phone string, p Purpose, clientIP string) error {
	m := s.m
	if m.cfg.SMS == nil {
		return errSMSDisabled
	}
	if !validPurpose(p) {
		return errBadPurpose
	}
	if !ratelimit.Allow(m.smsUser, phone) {
		return ErrSMSTooOften
	}
	now := time.Now().UTC()
	var sent int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sms_codes WHERE phone = ? AND created_at > ?`, phone, now.Add(-24*time.Hour)).Scan(&sent); err != nil {
		return err
	}
	if sent >= m.cfg.SMSDailyLimit {
		return ErrSMSDailyCap
	}
	code, err := newCode()
	if err != nil {
		return err
	}
	// 新验证码发出后，同手机号同用途的旧验证码作废。
	if _, err := s.db.ExecContext(ctx,
		`UPDATE sms_codes SET used = TRUE WHERE phone = ? AND purpose = ? AND used = FALSE`, phone, string(p)); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO sms_codes (phone, purpose, code_hash, client_ip, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		phone, string(p), m.codeHash(phone, p, code), clientIP, now.Add(m.cfg.SMSCodeTTL), now); err != nil {
		return err
	}
	if err := m.cfg.SMS.Send(ctx, phone, p, code); err != nil {
		slog.Error("identity: sms send failed", "phone", phone, "purpose", p, "err", err)
		return ErrSMSSendFail
	}
	return nil
}

// VerifyCode 校验并作废验证码。成功返回 nil；错误、过期、已用过或试错太多次返回 ErrCodeInvalid。
// 校验在自己的事务里完成并提交（试错次数要记下来），所以不能放进调用方的业务事务。
func (m *Module) VerifyCode(ctx context.Context, phone string, p Purpose, code string) error {
	tx, err := m.cfg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = m.ServiceTx(tx).VerifyCodeTx(ctx, phone, p, code)
	if err != nil && !errors.Is(err, ErrCodeInvalid) {
		return err
	}
	if e := tx.Commit(); e != nil {
		return e
	}
	return err
}

// VerifyCodeTx 在调用方的事务中消费验证码。返回 ErrCodeInvalid 时仍需提交已记录的错误次数。
func (s *Service) VerifyCodeTx(ctx context.Context, phone string, p Purpose, code string) error {
	var id uint64
	var hash string
	var attempts int
	var expires time.Time
	err := s.db.QueryRowContext(ctx,
		`SELECT id, code_hash, attempts, expires_at FROM sms_codes
		 WHERE phone = ? AND purpose = ? AND used = FALSE ORDER BY id DESC LIMIT 1 FOR UPDATE`, phone, string(p)).
		Scan(&id, &hash, &attempts, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCodeInvalid
	}
	if err != nil {
		return err
	}
	if time.Now().After(expires) || attempts >= maxCodeAttempts {
		return ErrCodeInvalid
	}
	if !hmac.Equal([]byte(hash), []byte(s.m.codeHash(phone, p, code))) {
		attempts++
		if _, err := s.db.ExecContext(ctx,
			`UPDATE sms_codes SET attempts = ?, used = ? WHERE id = ?`, attempts, attempts >= maxCodeAttempts, id); err != nil {
			return err
		}
		return ErrCodeInvalid
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE sms_codes SET used = TRUE WHERE id = ?`, id); err != nil {
		return err
	}
	return nil
}
