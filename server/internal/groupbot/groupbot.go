// Package groupbot 给企业微信、钉钉、飞书的群机器人发文本消息。平台告警（ops）和商家订单提醒（tenantpush）都用它。
package groupbot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Webhook 推送到群机器人。按地址认格式：
//
//	企业微信 https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...
//	钉钉     https://oapi.dingtalk.com/robot/send?access_token=...
//	飞书     https://open.feishu.cn/open-apis/bot/v2/hook/...
//
// 企业微信和钉钉用同一种文本消息格式，飞书不同。钉钉、飞书机器人要在安全设置里加“自定义关键词”，
// 填消息里一定会出现的词（平台告警是“告警”，商家订单提醒是“提醒”）。
type Webhook struct {
	URL    string
	Feishu bool // 飞书（含 Lark）格式
	Client *http.Client
}

func NewWebhook(raw string) (*Webhook, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("ALERT_WEBHOOK 要是 https 地址")
	}
	feishu := strings.HasSuffix(u.Hostname(), "feishu.cn") || strings.HasSuffix(u.Hostname(), "larksuite.com")
	return &Webhook{URL: raw, Feishu: feishu, Client: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (w *Webhook) Notify(ctx context.Context, text string) error {
	var body any = map[string]any{"msgtype": "text", "text": map[string]string{"content": text}}
	if w.Feishu {
		body = map[string]any{"msg_type": "text", "content": map[string]string{"text": text}}
	}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("webhook: HTTP %d: %s", resp.StatusCode, raw)
	}
	// 三家都是 HTTP 200 加业务错误码：企业微信、钉钉是 errcode，飞书是 code
	var r struct {
		ErrCode *int   `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		Code    *int   `json:"code"`
		Msg     string `json:"msg"`
	}
	if json.Unmarshal(raw, &r) == nil {
		if r.ErrCode != nil && *r.ErrCode != 0 {
			return fmt.Errorf("webhook: errcode %d: %s", *r.ErrCode, r.ErrMsg)
		}
		if r.Code != nil && *r.Code != 0 {
			return fmt.Errorf("webhook: code %d: %s", *r.Code, r.Msg)
		}
	}
	return nil
}
