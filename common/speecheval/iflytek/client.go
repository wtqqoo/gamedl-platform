// Package iflytek 实现科大讯飞语音评测（ISE，流式 WebSocket 版）。
//
// 协议参考讯飞开放平台“语音评测（流式版）”文档。本实现尚未用真实密钥联调，
// 拿到 APPID 后需要先跑一次 cmd/evalcli 验证，并对照最新文档核对字段。
package iflytek

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/gorilla/websocket"

	"common/speecheval"
)

const (
	defaultHost = "ise-api.xfyun.cn"
	path        = "/v2/open-ise"
	frameSize   = 1280 // 16kHz 16bit 单声道下 40ms 一帧
	frameGap    = 40 * time.Millisecond
)

type Config struct {
	AppID     string
	APIKey    string
	APISecret string
	Host      string // 留空用默认地址
}

type Provider struct {
	cfg    Config
	dialer *websocket.Dialer
}

func New(cfg Config) (*Provider, error) {
	if cfg.AppID == "" || cfg.APIKey == "" || cfg.APISecret == "" {
		return nil, errors.New("iflytek: missing AppID/APIKey/APISecret")
	}
	if cfg.Host == "" {
		cfg.Host = defaultHost
	}
	return &Provider{cfg: cfg, dialer: websocket.DefaultDialer}, nil
}

func (*Provider) Name() string { return "iflytek" }

// authURL 按讯飞的 HMAC-SHA256 鉴权规则生成带签名的 wss 地址。
func (p *Provider) authURL(now time.Time) string {
	date := now.UTC().Format(time.RFC1123)
	date = date[:len(date)-3] + "GMT"
	signOrigin := fmt.Sprintf("host: %s\ndate: %s\nGET %s HTTP/1.1", p.cfg.Host, date, path)
	mac := hmac.New(sha256.New, []byte(p.cfg.APISecret))
	mac.Write([]byte(signOrigin))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	authOrigin := fmt.Sprintf(`api_key="%s", algorithm="hmac-sha256", headers="host date request-line", signature="%s"`, p.cfg.APIKey, sig)
	q := url.Values{}
	q.Set("authorization", base64.StdEncoding.EncodeToString([]byte(authOrigin)))
	q.Set("date", date)
	q.Set("host", p.cfg.Host)
	return "wss://" + p.cfg.Host + path + "?" + q.Encode()
}

// Probe opens the signed ISE connection without submitting audio for scoring.
func (p *Provider) Probe(ctx context.Context) error {
	conn, resp, err := p.dialer.DialContext(ctx, p.authURL(time.Now()), nil)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return errors.New("讯飞连接或鉴权失败")
	}
	return conn.Close()
}

type frame struct {
	Common   map[string]any `json:"common,omitempty"`
	Business map[string]any `json:"business"`
	Data     map[string]any `json:"data"`
}

type response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Sid     string `json:"sid"`
	Data    struct {
		Status int    `json:"status"`
		Data   string `json:"data"`
	} `json:"data"`
}

func (p *Provider) Evaluate(ctx context.Context, req speecheval.Request) (*speecheval.Result, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	conn, _, err := p.dialer.DialContext(ctx, p.authURL(time.Now()), nil)
	if err != nil {
		return nil, fmt.Errorf("iflytek: dial: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetReadDeadline(dl)
	}

	// 第一帧：参数（ssb），不带音频。
	text := req.RefText
	if req.AnnotatedText != "" {
		text = req.AnnotatedText
	}
	first := frame{
		Common: map[string]any{"app_id": p.cfg.AppID},
		Business: map[string]any{
			"sub": "ise", "ent": "cn_vip", "category": string(req.Category),
			"cmd": "ssb", "aue": "raw", "auf": "audio/L16;rate=16000",
			"tte": "utf-8", "rstcd": "utf8",
			"text": "\uFEFF" + text,
		},
		Data: map[string]any{"status": 0},
	}
	if req.Detailed {
		first.Business["ise_unite"] = "1"
		first.Business["rst"] = "entirety"
		first.Business["extra_ability"] = "syll_phone_err_msg;multi_dimension"
	}
	if err := conn.WriteJSON(first); err != nil {
		return nil, fmt.Errorf("iflytek: write params: %w", err)
	}

	// 发送音频，读写分开避免互相阻塞。
	writeErr := make(chan error, 1)
	go func() { writeErr <- p.sendAudio(ctx, conn, req.Audio) }()

	for {
		var resp response
		if err := conn.ReadJSON(&resp); err != nil {
			return nil, fmt.Errorf("iflytek: read: %w", err)
		}
		if resp.Code != 0 {
			return nil, fmt.Errorf("iflytek: code=%d msg=%s sid=%s", resp.Code, resp.Message, resp.Sid)
		}
		if resp.Data.Status == 2 {
			if err := <-writeErr; err != nil {
				return nil, err
			}
			xmlBytes, err := base64.StdEncoding.DecodeString(resp.Data.Data)
			if err != nil {
				return nil, fmt.Errorf("iflytek: decode result: %w", err)
			}
			return ParseXML(xmlBytes)
		}
	}
}

func (p *Provider) sendAudio(ctx context.Context, conn *websocket.Conn, audio []byte) error {
	for off := 0; off < len(audio); off += frameSize {
		end := min(off+frameSize, len(audio))
		aus, status := 2, 1
		if off == 0 {
			aus = 1
		}
		if end == len(audio) {
			aus, status = 4, 2
		}
		f := frame{
			Business: map[string]any{"cmd": "auw", "aus": aus},
			Data: map[string]any{
				"status":   status,
				"data":     base64.StdEncoding.EncodeToString(audio[off:end]),
				"encoding": "raw",
			},
		}
		b, _ := json.Marshal(f)
		if err := conn.WriteMessage(websocket.TextMessage, b); err != nil {
			return fmt.Errorf("iflytek: write audio: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(frameGap):
		}
	}
	return nil
}
