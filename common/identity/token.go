package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// Role 是角色名，由使用方在 Config.Roles 里定义。
type Role string

// Principal 是从访问令牌解析出的当前用户。TenantID 为 0 表示不属于任何租户。
type Principal struct {
	SessionID string
	Client    string
	UserID    uint64
	TenantID  uint64
	Role      Role
}

type claims struct {
	SessionID string `json:"sid,omitempty"`
	TenantID  uint64 `json:"tid"`
	Role      Role   `json:"role"`
	Client    string `json:"client,omitempty"`
	jwt.RegisteredClaims
}

var ErrExpiredToken = errors.New("identity: expired token")
var ErrInvalidToken = errors.New("identity: invalid token")

type tokens struct {
	secret    []byte
	issuer    string
	accessTTL time.Duration
	now       func() time.Time
}

func (t *tokens) issueAccess(p Principal) (string, error) {
	now := t.now()
	c := claims{
		Client: p.Client, TenantID: p.TenantID, SessionID: p.SessionID,
		Role: p.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID: uuid.NewString(), Issuer: t.issuer,
			Subject:   strconv.FormatUint(p.UserID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.accessTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.secret)
}

func (t *tokens) parseAccess(token string) (Principal, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(t.issuer), jwt.WithTimeFunc(t.now))
	if errors.Is(err, jwt.ErrTokenExpired) {
		return Principal{}, ErrExpiredToken
	}
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	uid, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil || uid == 0 {
		return Principal{}, ErrInvalidToken
	}
	return Principal{SessionID: c.SessionID, Client: c.Client, UserID: uid, TenantID: c.TenantID, Role: c.Role}, nil
}

// newRefreshToken 返回发给客户端的明文令牌和存入数据库的哈希。
func newRefreshToken() (plain, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(b)
	return plain, hashRefreshToken(plain), nil
}

func hashRefreshToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// MinPasswordLen 是密码最短长度。
const MinPasswordLen = 8

var (
	ErrWeakPassword    = errors.New("密码至少 8 位")
	ErrPasswordTooLong = errors.New("密码过长")
)

// CheckPasswordStrength 检查密码长度，不做加密。
func CheckPasswordStrength(pw string) error {
	if len(pw) < MinPasswordLen {
		return ErrWeakPassword
	}
	if len(pw) > 72 { // bcrypt 只使用前 72 字节
		return ErrPasswordTooLong
	}
	return nil
}

// HashPassword 用 bcrypt 加密密码。
func HashPassword(pw string) (string, error) {
	if err := CheckPasswordStrength(pw); err != nil {
		return "", err
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// AccountPasswordValid is the opt-in policy used for managed accounts.
func AccountPasswordValid(p string) bool {
	n := utf8.RuneCountInString(p)
	return n >= 8 && n <= 32 && strings.IndexFunc(p, unicode.IsLetter) >= 0 && strings.IndexFunc(p, unicode.IsDigit) >= 0
}

// bcrypt has a 72-byte input limit. Prefix the stored format for long Unicode
// passwords so existing bcrypt hashes still verify with their original input.
func (s *Service) hashPassword(p string) (string, error) {
	if !s.m.cfg.RequireSession {
		return HashPassword(p)
	}
	if !AccountPasswordValid(p) {
		return "", ErrWeakPassword
	}
	if len(p) <= 72 {
		return HashPassword(p)
	}
	digest := sha256.Sum256([]byte(p))
	hash, err := HashPassword(hex.EncodeToString(digest[:]))
	return "sha256:" + hash, err
}
func checkPassword(hash, pw string) bool {
	if strings.HasPrefix(hash, "sha256:") {
		sum := sha256.Sum256([]byte(pw))
		pw = hex.EncodeToString(sum[:])
		hash = strings.TrimPrefix(hash, "sha256:")
	} else if len(pw) > 72 {
		return false
	}

	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// dummyHash 用于用户不存在时也做一次比对，避免通过响应时间判断账号是否存在。
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)

func checkPasswordConstantTime(hash string, found bool, pw string) bool {
	if !found {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return false
	}
	return checkPassword(hash, pw)
}
