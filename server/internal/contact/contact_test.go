package contact

import "testing"

func TestMask(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		// 要隐藏的
		{"加我微信 abc_12345 详聊", "加我" + Hidden + " 详聊"},
		{"vx：Wang-Lei88", Hidden},
		{"V信号是 tim2026x", Hidden},
		{"我的QQ 12345678", "我的" + Hidden},
		{"扣扣：987654321，晚上在", Hidden + "，晚上在"},
		{"电话13800138000", "电话" + Hidden},
		{"打 138 0013 8000 找我", "打 " + Hidden + " 找我"},
		{"138-0013-8000", Hidden},
		{"全角１３８００１３８０００", "全角" + Hidden},
		{"微信同号 13912345678", "微信同号 " + Hidden},
		// 不该动的
		{"游戏 ID 是 小李", ""},
		{"我的游戏ID 2836410925，八点上线", ""},
		{"QQ 区，全英雄，120 个皮肤", ""},
		{"微信区星耀二", ""},
		{"订单号 20261226015213677290", ""},
		{"12 月 25 日 20:00 开黑", ""},
		{"138 个皮肤", ""},
		{"", ""},
	} {
		got, found := Mask(c.in)
		want := c.want
		if want == "" {
			want = c.in
		}
		if got != want || found != (c.want != "") {
			t.Errorf("Mask(%q) = %q, %v; want %q", c.in, got, found, want)
		}
	}
}
