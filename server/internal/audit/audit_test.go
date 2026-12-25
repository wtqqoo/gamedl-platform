package audit

import "testing"

func TestMaskValue(t *testing.T) {
	for in, want := range map[string]string{
		"13800000001":          "138****0001",
		"zhangsan@example.com": "zha****.com",
		"6222021234":           "62****34",
		"abcd":                 "a**d",
		"ab":                   "**",
		"":                     "",
	} {
		if got := maskValue(in); got != want {
			t.Errorf("maskValue(%q) = %q, want %q", in, got, want)
		}
	}
}
