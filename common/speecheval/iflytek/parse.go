package iflytek

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"common/speecheval"
)

// dp_message 取值（讯飞文档）：0 正常，16 漏读，32 增读，64 回读，128 替换。
var dpMessages = map[string]string{"16": "漏读", "32": "增读", "64": "回读", "128": "替换"}

// ParseXML 把讯飞返回的 XML 转成统一结果。结构大致为：
//
//	xml_result > read_xxx > rec_paper > read_xxx(带总分) > sentence > word > syll > phone
//
// 为了少受层级差异影响，这里流式扫描：取第一个带 total_score 的元素作为总分，
// 每个 word 收集其下 syll/phone 的错误信息。
func ParseXML(data []byte) (*speecheval.Result, error) {
	res := &speecheval.Result{Provider: "iflytek", Raw: string(data)}
	dec := xml.NewDecoder(bytes.NewReader(data))
	gotTotal := false
	var cur *speecheval.Word
	var syllable *speecheval.Syllable
	seen := map[string]bool{}

	addErr := func(e string) {
		if syllable != nil && !slices.Contains(syllable.Errors, e) {
			syllable.Errors = append(syllable.Errors, e)
		}
		if cur != nil && !seen[e] {
			seen[e] = true
			cur.Errors = append(cur.Errors, e)
		}
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("iflytek: parse xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			attrs := map[string]string{}
			for _, a := range t.Attr {
				attrs[a.Name.Local] = a.Value
			}
			if !gotTotal && (strings.HasPrefix(t.Name.Local, "read_") || t.Name.Local == "rec_paper") {
				if v, ok := attrs["total_score"]; ok {
					res.TotalScore, err = strconv.ParseFloat(v, 64)
					gotTotal = err == nil && !math.IsNaN(res.TotalScore) && !math.IsInf(res.TotalScore, 0)
					res.PhoneScore = num(attrs["phone_score"])
					res.ToneScore = num(attrs["tone_score"])
					res.FluencyScore = num(attrs["fluency_score"])
					res.IntegrityScore = num(attrs["integrity_score"])
				}
			}
			switch t.Name.Local {
			case "word":
				res.Words = append(res.Words, speecheval.Word{Content: attrs["content"], Pinyin: attrs["symbol"]})
				cur = &res.Words[len(res.Words)-1]
				seen = map[string]bool{}
			case "syll":
				if cur != nil {
					cur.Syllables = append(cur.Syllables, speecheval.Syllable{Content: attrs["content"]})
					syllable = &cur.Syllables[len(cur.Syllables)-1]
				}
				if m, ok := dpMessages[attrs["dp_message"]]; ok {
					addErr(m)
				}
			case "phone":
				// perr_msg：0 正确；1 声韵错；2 调型错；3 声韵和调型都错。
				switch attrs["perr_msg"] {
				case "1":
					addErr(phoneKind(attrs))
				case "2":
					addErr("声调")
				case "3":
					addErr(phoneKind(attrs))
					addErr("声调")
				}
			}
		case xml.EndElement:
			if t.Name.Local == "syll" {
				syllable = nil
			}
			if t.Name.Local == "word" {
				cur = nil
			}
		}
	}
	if !gotTotal && len(res.Words) == 0 {
		return nil, fmt.Errorf("iflytek: no score or words in result")
	}
	res.NoTotalScore = !gotTotal
	return res, nil
}

func phoneKind(attrs map[string]string) string {
	if attrs["is_yun"] == "1" {
		return "韵母"
	}
	return "声母"
}

func num(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
