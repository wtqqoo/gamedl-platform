package iflytek

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// 按讯飞文档结构手写的样例，联调后应换成真实返回。
const sampleXML = `<?xml version="1.0" ?>
<xml_result><read_syllable lan="cn" type="study" version="7,0,0,1024">
<rec_paper><read_syllable beg_pos="0" content="八 坡" end_pos="200" except_info="0" is_rejected="false" total_score="85.5" phone_score="90" tone_score="80" fluency_score="0" integrity_score="100">
<sentence content="八坡">
<word content="八" symbol="ba1"><syll content="八" dp_message="0"><phone content="b" perr_msg="0"/><phone content="a" is_yun="1" perr_msg="2"/></syll></word>
<word content="坡" symbol="po1"><syll content="坡" dp_message="16"><phone content="p" perr_msg="1"/></syll></word>
</sentence></read_syllable></rec_paper></read_syllable></xml_result>`

func TestParseXML(t *testing.T) {
	res, err := ParseXML([]byte(sampleXML))
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalScore != 85.5 || res.ToneScore != 80 {
		t.Fatalf("scores = %+v", res)
	}
	if len(res.Words) != 2 {
		t.Fatalf("words = %d", len(res.Words))
	}
	if !slices.Equal(res.Words[0].Errors, []string{"声调"}) {
		t.Errorf("word0 errors = %v", res.Words[0].Errors)
	}
	if !slices.Equal(res.Words[1].Errors, []string{"漏读", "声母"}) {
		t.Errorf("word1 errors = %v", res.Words[1].Errors)
	}
}

func TestAuthURLHasSignature(t *testing.T) {
	p, _ := New(Config{AppID: "a", APIKey: "k", APISecret: "s"})
	u := p.authURL(time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC))
	for _, want := range []string{"wss://ise-api.xfyun.cn/v2/open-ise?", "authorization=", "date=Wed%2C+14+Oct+2026+00%3A00%3A00+GMT"} {
		if !strings.Contains(u, want) {
			t.Errorf("url %q missing %q", u, want)
		}
	}
}

func TestParseWordsWithoutPaperTotal(t *testing.T) {
	input := strings.Replace(sampleXML, `total_score="85.5"`, "", 1)
	input = strings.Replace(input, `<sentence content="八坡">`, `<sentence total_score="80" content="八坡">`, 1)
	res, err := ParseXML([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if !res.NoTotalScore || len(res.Words) != 2 || !slices.Equal(res.Words[0].Syllables[0].Errors, []string{"声调"}) {
		t.Fatalf("expected syllable details without a paper total, got %+v", res)
	}
}
