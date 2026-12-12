package tenantpush

import "testing"

func TestPlatform(t *testing.T) {
	for raw, want := range map[string]string{
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc":             "wecom",
		"https://oapi.dingtalk.com/robot/send?access_token=abc":                "dingtalk",
		"https://open.feishu.cn/open-apis/bot/v2/hook/abc":                     "feishu",
		"https://open.larksuite.com/open-apis/bot/v2/hook/abc":                 "feishu",
		" https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc ":           "wecom",
		"http://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc":              "",
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send":                     "",
		"https://qyapi.weixin.qq.com:8443/cgi-bin/webhook/send?key=abc":        "",
		"https://u:p@qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc":         "",
		"https://qyapi.weixin.qq.com.evil.com/cgi-bin/webhook/send?key=abc":    "",
		"https://evil.com/?x=https://qyapi.weixin.qq.com/cgi-bin/webhook/send": "",
		"https://open.feishu.cn/open-apis/bot/v2/hook/":                        "",
		"https://127.0.0.1/robot/send?access_token=abc":                        "",
		"not a url": "",
	} {
		if got := Platform(raw); got != want {
			t.Errorf("Platform(%q) = %q, want %q", raw, got, want)
		}
		if err := ValidateURL(raw); (err == nil) != (want != "") {
			t.Errorf("ValidateURL(%q) = %v", raw, err)
		}
	}
}

func TestMask(t *testing.T) {
	got := mask("https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=0123456789abcdef")
	if got != "https://qyapi.weixin.qq.com/…cdef" {
		t.Fatalf("mask = %q", got)
	}
}
