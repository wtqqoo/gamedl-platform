// Package captcha 是自建的图形验证码，用来在发短信前挡住脚本（配合 identity.Config.CaptchaVerifier）。
//
// 流程：前端 GET /auth/captcha 拿到 {id, image}，用户看图输入 4 位数字，
// 发验证码时带上 captcha_token = "id:答案"。每个验证码只能校验一次，答对答错都作废，2 分钟过期。
//
// 图形验证码挡不住专门的打码平台，只是把刷短信的成本抬高；配合 identity 里按手机号、IP、每日次数的限流使用。
// 以后要换成阿里云、腾讯云的滑块验证，只要换掉 CaptchaVerifier。
package captcha

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math/big"
	mrand "math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

var ErrInvalid = errors.New("captcha: invalid or expired")

// Store 保存验证码答案。Take 取出并删除（只能用一次）。
type Store interface {
	Put(ctx context.Context, id, answer string, ttl time.Duration) error
	Take(ctx context.Context, id string) (string, error)
}

type Config struct {
	// Store 为 nil 时用进程内存，只适合单实例部署；多实例要用 NewRedisStore。
	Store Store
	TTL   time.Duration // 默认 2 分钟
	// Limit 限制同一个 IP 获取验证码的频率，返回 false 时拒绝；nil 不限制。
	Limit func(ip string) bool
}

type Captcha struct {
	cfg Config
}

func New(cfg Config) *Captcha {
	if cfg.Store == nil {
		cfg.Store = NewMemoryStore()
	}
	if cfg.TTL == 0 {
		cfg.TTL = 2 * time.Minute
	}
	return &Captcha{cfg: cfg}
}

// Challenge 是一道验证码。
type Challenge struct {
	ID    string `json:"id"`
	Image string `json:"image"` // data:image/png;base64,...
}

func randomDigits(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		d, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			panic(err)
		}
		b.WriteByte(byte('0' + d.Int64()))
	}
	return b.String()
}

// New 生成一道新的验证码。
func (c *Captcha) New(ctx context.Context) (Challenge, string, error) {
	idb := make([]byte, 16)
	if _, err := rand.Read(idb); err != nil {
		return Challenge{}, "", err
	}
	id, answer := hex.EncodeToString(idb), randomDigits(4)
	if err := c.cfg.Store.Put(ctx, id, answer, c.cfg.TTL); err != nil {
		return Challenge{}, "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, render(answer)); err != nil {
		return Challenge{}, "", err
	}
	return Challenge{ID: id, Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, answer, nil
}

// Verify 校验 "id:答案"，可以直接用作 identity.Config.CaptchaVerifier。
func (c *Captcha) Verify(ctx context.Context, token, _ string) error {
	id, answer, ok := strings.Cut(strings.TrimSpace(token), ":")
	if !ok || id == "" || answer == "" || len(id) > 64 {
		return ErrInvalid
	}
	want, err := c.cfg.Store.Take(ctx, id)
	if err != nil || want == "" {
		return ErrInvalid
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(strings.TrimSpace(answer))) != 1 {
		return ErrInvalid
	}
	return nil
}

// RegisterRoutes 挂载 GET /auth/captcha。
func (c *Captcha) RegisterRoutes(r gin.IRouter) {
	r.GET("/auth/captcha", func(g *gin.Context) {
		if c.cfg.Limit != nil && !c.cfg.Limit(g.ClientIP()) {
			g.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "操作太频繁，请稍后再试"})
			return
		}
		ch, _, err := c.New(g.Request.Context())
		if err != nil {
			g.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
			return
		}
		g.Header("Cache-Control", "no-store")
		g.JSON(http.StatusOK, ch)
	})
}

// ---------- 存储 ----------

type memoryStore struct {
	mu sync.Mutex
	m  map[string]memEntry
}

type memEntry struct {
	answer string
	exp    time.Time
}

func NewMemoryStore() Store { return &memoryStore{m: map[string]memEntry{}} }

func (s *memoryStore) Put(_ context.Context, id, answer string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.m) > 10000 { // 顺手清理过期的，防止被刷爆内存
		for k, e := range s.m {
			if now.After(e.exp) {
				delete(s.m, k)
			}
		}
		if len(s.m) > 10000 {
			return errors.New("captcha: too many pending challenges")
		}
	}
	s.m[id] = memEntry{answer, now.Add(ttl)}
	return nil
}

func (s *memoryStore) Take(_ context.Context, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[id]
	delete(s.m, id)
	if !ok || time.Now().After(e.exp) {
		return "", ErrInvalid
	}
	return e.answer, nil
}

type redisStore struct {
	rdb    redis.UniversalClient
	prefix string
}

// NewRedisStore 用 Redis 保存答案，多实例共享。
func NewRedisStore(rdb redis.UniversalClient, prefix string) Store {
	return &redisStore{rdb: rdb, prefix: prefix}
}

func (s *redisStore) Put(ctx context.Context, id, answer string, ttl time.Duration) error {
	return s.rdb.Set(ctx, s.prefix+id, answer, ttl).Err()
}

func (s *redisStore) Take(ctx context.Context, id string) (string, error) {
	v, err := s.rdb.GetDel(ctx, s.prefix+id).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrInvalid
	}
	return v, err
}

// ---------- 画图 ----------

// 5x7 点阵数字
var glyphs = [10][7]string{
	{"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	{"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	{"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
	{"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
	{"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	{"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	{"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	{"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	{"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	{"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
}

const imgW, imgH = 240, 88 // 前端按 120x44 显示，2 倍图在高清屏上不糊

func render(digits string) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))
	bg := color.NRGBA{0xF9, 0xF9, 0xFB, 0xFF}
	for y := 0; y < imgH; y++ {
		for x := 0; x < imgW; x++ {
			img.Set(x, y, bg)
		}
	}
	// 干扰点
	for i := 0; i < 700; i++ {
		img.Set(mrand.IntN(imgW), mrand.IntN(imgH), color.NRGBA{uint8(150 + mrand.IntN(80)), uint8(150 + mrand.IntN(80)), uint8(150 + mrand.IntN(80)), 0xFF})
	}
	inks := []color.NRGBA{{0x1C, 0x20, 0x24, 0xFF}, {0xCC, 0x4E, 0x00, 0xFF}, {0x3A, 0x3F, 0x45, 0xFF}, {0x60, 0x64, 0x6C, 0xFF}}
	for i, ch := range digits {
		g := glyphs[ch-'0']
		const scale = 8
		ox := 22 + i*52 + mrand.IntN(8)
		oy := 10 + mrand.IntN(16)
		shear := (mrand.Float64() - 0.5) * 0.5 // 每个字随机倾斜
		ink := inks[mrand.IntN(len(inks))]
		for row := 0; row < 7; row++ {
			for col := 0; col < 5; col++ {
				if g[row][col] != '1' {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						y := oy + row*scale + dy
						x := ox + col*scale + dx + int(shear*float64(oy+28-y))
						if x >= 0 && x < imgW && y >= 0 && y < imgH {
							img.Set(x, y, ink)
						}
					}
				}
			}
		}
	}
	// 干扰线
	for i := 0; i < 2; i++ {
		x0, y0 := 0, mrand.IntN(imgH)
		x1, y1 := imgW-1, mrand.IntN(imgH)
		ink := inks[mrand.IntN(len(inks))]
		steps := imgW
		for s := 0; s <= steps; s++ {
			x := x0 + (x1-x0)*s/steps
			y := y0 + (y1-y0)*s/steps
			for t := 0; t < 3 && y+t < imgH; t++ {
				img.Set(x, y+t, ink)
			}
		}
	}
	return img
}
