// Package wechatmp 是微信公众号网页授权：在微信里打开的网页拿到用户的 OpenID，用于微信内网页支付（JSAPI）。
//
// 流程：
//  1. 前端（已登录）POST /wechat/oauth/url {return_path}，拿到微信授权地址后整页跳转；
//  2. 微信静默授权（snsapi_base，用户无感知）后回到 GET /wechat/oauth/callback?code&state&r=；
//  3. 后端用 code 换 OpenID，存到 wechat_openids，再跳回 PublicBase + return_path，
//     地址上带 wx_oauth=ok 或 wx_oauth=fail；
//  4. 之后 payment.Config.OpenID 就能查到这个用户的 OpenID，JSAPI 下单不用再授权。
//
// 公众号后台要设置“网页授权域名”为 PublicBase 的域名（并放上校验文件），回调接口要能从这个域名访问。
package wechatmp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"common/identity"
	"common/payment"
)

const (
	AuthorizeURL = "https://open.weixin.qq.com/connect/oauth2/authorize"
	TokenURL     = "https://api.weixin.qq.com/sns/oauth2/access_token"
)

type Config struct {
	DB       *sql.DB
	Identity *identity.Module
	// AppID、AppSecret 是公众号（服务号）的，AppID 要和微信支付商户号关联，JSAPI 下单用的也是它。
	AppID     string
	AppSecret string
	// PublicBase 是买家网页的地址，例如 https://m.example.com。授权回调和授权后跳回的页面都在这个域名下。
	PublicBase string
	// CallbackPath 是回调接口在 PublicBase 下的路径，默认 /api/v1/wechat/oauth/callback。
	CallbackPath string
	// StateSecret 用来签名 state，防止回调被伪造，至少 32 字节（可以用 JWT 密钥）。
	StateSecret string

	// 测试用
	AuthorizeURL string
	TokenURL     string
	HTTPClient   *http.Client
	Now          func() time.Time
}

type Module struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) (*Module, error) {
	switch {
	case cfg.DB == nil || cfg.Identity == nil:
		return nil, errors.New("wechatmp: DB and Identity are required")
	case cfg.AppID == "" || cfg.AppSecret == "":
		return nil, errors.New("wechatmp: AppID and AppSecret are required")
	case !strings.HasPrefix(cfg.PublicBase, "https://") && !strings.HasPrefix(cfg.PublicBase, "http://"):
		return nil, errors.New("wechatmp: PublicBase must be an absolute URL")
	case len(cfg.StateSecret) < 32:
		return nil, errors.New("wechatmp: StateSecret must be at least 32 bytes")
	}
	cfg.PublicBase = strings.TrimSuffix(cfg.PublicBase, "/")
	if cfg.CallbackPath == "" {
		cfg.CallbackPath = "/api/v1/wechat/oauth/callback"
	}
	if cfg.AuthorizeURL == "" {
		cfg.AuthorizeURL = AuthorizeURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = TokenURL
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &Module{cfg: cfg, http: hc}, nil
}

//go:embed migrations/*.sql
var migrations embed.FS

const MigrationsTable = "wechatmp_schema_migrations"

// Migrate 创建或升级本模块的表，要在 identity.Migrate 之后调用。
func Migrate(db *sql.DB) error {
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	defer src.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	drv, err := migratemysql.WithConnection(ctx, conn, &migratemysql.Config{MigrationsTable: MigrationsTable})
	if err != nil {
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "mysql", drv)
	if err != nil {
		return err
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("wechatmp: migrate: %w", err)
	}
	return nil
}

// ---------- OpenID 存取 ----------

// OpenID 返回用户在这个公众号下的 OpenID，没有授权过返回空字符串。
// 签名和 payment.Config.OpenID 一致，可以直接传过去。
func (m *Module) OpenID(ctx context.Context, userID uint64, channel string) (string, error) {
	if channel != payment.ChannelWechat {
		return "", nil
	}
	var openid string
	err := m.cfg.DB.QueryRowContext(ctx, `SELECT openid FROM wechat_openids WHERE user_id = ? AND app_id = ?`, userID, m.cfg.AppID).Scan(&openid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return openid, err
}

func (m *Module) saveOpenID(ctx context.Context, userID uint64, openid string) error {
	now := m.cfg.Now().UTC()
	_, err := m.cfg.DB.ExecContext(ctx, `INSERT INTO wechat_openids (user_id, app_id, openid, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
 ON DUPLICATE KEY UPDATE openid = VALUES(openid), updated_at = VALUES(updated_at)`, userID, m.cfg.AppID, openid, now, now)
	return err
}

// OnAccountDeleted 注销账号时删除 OpenID，在注销的事务里调用。
func (m *Module) OnAccountDeleted(ctx context.Context, tx *sql.Tx, u identity.User) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM wechat_openids WHERE user_id = ?`, u.ID)
	return err
}

// ---------- state ----------

const stateTTL = 10 * time.Minute

// state 是 "用户ID.过期时间.签名"，签名同时覆盖回跳路径（回跳路径放在回调地址的 r 参数里，
// 因为微信限制 state 最长 128 字节）。
func (m *Module) sign(userID uint64, exp int64, returnPath string) string {
	mac := hmac.New(sha256.New, []byte(m.cfg.StateSecret))
	fmt.Fprintf(mac, "wechatmp|%s|%d|%d|%s", m.cfg.AppID, userID, exp, returnPath)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

func (m *Module) makeState(userID uint64, returnPath string) string {
	exp := m.cfg.Now().Add(stateTTL).Unix()
	return fmt.Sprintf("%d.%d.%s", userID, exp, m.sign(userID, exp, returnPath))
}

func (m *Module) checkState(state, returnPath string) (uint64, bool) {
	parts := strings.Split(state, ".")
	if len(parts) != 3 {
		return 0, false
	}
	uid, err1 := strconv.ParseUint(parts[0], 10, 64)
	exp, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || m.cfg.Now().Unix() > exp {
		return 0, false
	}
	if !hmac.Equal([]byte(parts[2]), []byte(m.sign(uid, exp, returnPath))) {
		return 0, false
	}
	return uid, true
}

// AuthURL 生成微信授权地址。returnPath 是授权后回到的站内路径（以 / 开头）。
func (m *Module) AuthURL(userID uint64, returnPath string) string {
	cb := m.cfg.PublicBase + m.cfg.CallbackPath + "?r=" + url.QueryEscape(returnPath)
	// 微信要求参数按这个顺序，并以 #wechat_redirect 结尾
	return m.cfg.AuthorizeURL + "?appid=" + url.QueryEscape(m.cfg.AppID) + "&redirect_uri=" + url.QueryEscape(cb) +
		"&response_type=code&scope=snsapi_base&state=" + url.QueryEscape(m.makeState(userID, returnPath)) + "#wechat_redirect"
}

// exchange 用授权 code 换 OpenID。
func (m *Module) exchange(ctx context.Context, code string) (string, error) {
	q := url.Values{"appid": {m.cfg.AppID}, "secret": {m.cfg.AppSecret}, "code": {code}, "grant_type": {"authorization_code"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.cfg.TokenURL+"?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	var r struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", fmt.Errorf("wechatmp: bad response (http %d)", resp.StatusCode)
	}
	if r.ErrCode != 0 || r.OpenID == "" {
		return "", fmt.Errorf("wechatmp: %d %s", r.ErrCode, r.ErrMsg)
	}
	return r.OpenID, nil
}

// ---------- 接口 ----------

// RegisterRoutes 挂载：
//
//	POST /wechat/oauth/url {return_path}   （需登录）返回 {url}，前端整页跳过去
//	GET  /wechat/oauth/callback            微信授权回调，处理完跳回 return_path
func (m *Module) RegisterRoutes(r gin.IRouter) {
	r.POST("/wechat/oauth/url", m.cfg.Identity.Authenticate(), m.handleURL)
	r.GET("/wechat/oauth/callback", m.handleCallback)
}

func (m *Module) handleURL(c *gin.Context) {
	var req struct {
		ReturnPath string `json:"return_path" binding:"required,max=256"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !payment.ValidReturnPath(req.ReturnPath) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "回跳地址不正确"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": m.AuthURL(identity.PrincipalFrom(c).UserID, req.ReturnPath)})
}

func withFlag(path, result string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "wx_oauth=" + result
}

func (m *Module) handleCallback(c *gin.Context) {
	returnPath := c.Query("r")
	if !payment.ValidReturnPath(returnPath) || returnPath == "" {
		returnPath = "/"
	}
	uid, ok := m.checkState(c.Query("state"), returnPath)
	code := c.Query("code")
	if !ok || code == "" {
		// 用户拒绝授权时微信不带 code；state 过期或被篡改也走这里
		c.Redirect(http.StatusFound, m.cfg.PublicBase+withFlag(returnPath, "fail"))
		return
	}
	openid, err := m.exchange(c.Request.Context(), code)
	if err == nil {
		err = m.saveOpenID(c.Request.Context(), uid, openid)
	}
	if err != nil {
		slog.Warn("wechatmp: oauth callback failed", "user", uid, "err", err)
		c.Redirect(http.StatusFound, m.cfg.PublicBase+withFlag(returnPath, "fail"))
		return
	}
	c.Redirect(http.StatusFound, m.cfg.PublicBase+withFlag(returnPath, "ok"))
}
