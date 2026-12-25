// Package contact 识别文字里的手机号、微信号、QQ 号，防止买家和商家绕开平台私下交易。
//
// 只认明显的联系方式：11 位手机号（中间可以有空格或短横线），以及跟在“微信、vx、QQ、扣扣”等字样后面的号码。
// 单独的一串数字（游戏 ID、订单号、QQ 区）不算，免得误伤陪玩约游戏 ID 这类正常沟通。
package contact

import (
	"regexp"
	"strings"
)

// Hidden 是替换联系方式的文字。
const Hidden = "[联系方式已隐藏]"

var patterns = []*regexp.Regexp{
	// 微信号：字母开头 6 到 20 位，或者手机号；前面要有“微信”一类字样
	regexp.MustCompile(`(?i)(?:微信|威信|薇信|维信|v信|vx|wx|weixin|wechat|加v|v号|绿泡泡)\s*(?:号|id)?\s*[:：是为]?\s*(?:[a-z][-_a-z0-9]{5,19}|1[3-9]\d{9})`),
	// QQ 号：5 到 11 位数字，前面要有“QQ、扣扣”一类字样
	regexp.MustCompile(`(?i)(?:qq|扣扣|企鹅|q号|球球)\s*(?:号|id)?\s*[:：是为]?\s*[1-9]\d{4,10}`),
	// 手机号：1 开头 11 位，前后不能紧挨着数字
	regexp.MustCompile(`(?:^|[^\d])(1[3-9]\d[\s-]?\d{4}[\s-]?\d{4})(?:$|[^\d])`),
}

// normalize 把全角数字、字母和空格换成半角，免得用全角字符绕过（全角和半角的码位差一样）。
func normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' || r >= 'Ａ' && r <= 'Ｚ' || r >= 'ａ' && r <= 'ｚ' {
			return r - '０' + '0'
		}
		if r == '　' {
			return ' '
		}
		return r
	}, s)
}

// Has 报告 s 里有没有联系方式。
func Has(s string) bool {
	_, found := Mask(s)
	return found
}

// Mask 把 s 里的联系方式换成 Hidden，返回替换后的文字和有没有替换。
// 有联系方式时返回的文字里全角数字和字母会变成半角。
func Mask(s string) (string, bool) {
	n := normalize(s)
	found := false
	for i, p := range patterns {
		if i == 2 {
			// 手机号：只替换数字部分，保留前后的字
			n = p.ReplaceAllStringFunc(n, func(m string) string {
				found = true
				sub := p.FindStringSubmatch(m)
				return strings.Replace(m, sub[1], Hidden, 1)
			})
			continue
		}
		n = p.ReplaceAllStringFunc(n, func(string) string {
			found = true
			return Hidden
		})
	}
	if !found {
		return s, false
	}
	return n, true
}
