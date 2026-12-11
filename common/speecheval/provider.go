// Package speecheval 定义语音评测的统一接口。讯飞只是其中一个实现，
// 业务代码只依赖这里的类型，方便替换厂商或在本地使用模拟评测。
package speecheval

import (
	"context"
	"errors"
)

// Category 对应普通话水平测试的题型。
type Category string

const (
	ReadSyllable Category = "read_syllable" // 读单音节字词
	ReadWord     Category = "read_word"     // 读多音节词语
	ReadChapter  Category = "read_chapter"  // 朗读短文
	ReadSentence Category = "read_sentence" // 朗读句子
)

func (c Category) Valid() bool {
	switch c {
	case ReadSyllable, ReadWord, ReadChapter, ReadSentence:
		return true
	}
	return false
}

// Request 是一次评测请求。Audio 必须是 16kHz、16bit、单声道 PCM。
type Request struct {
	Category Category
	RefText  string
	Audio    []byte
	// AnnotatedText is optional vendor-formatted reference text. RefText remains plain for mocks and alignment.
	AnnotatedText string
	Detailed      bool // 请求逐音素错误和分项。旧调用可以保留厂商默认输出。
}

// Result 是标准化后的评测结果，各厂商的原始结果都转换成这个结构。
type Result struct {
	TotalScore     float64 `json:"total_score"`
	PhoneScore     float64 `json:"phone_score"`     // 声韵分
	ToneScore      float64 `json:"tone_score"`      // 调型分
	FluencyScore   float64 `json:"fluency_score"`   // 流畅度
	IntegrityScore float64 `json:"integrity_score"` // 完整度
	Words          []Word  `json:"words"`
	Provider       string  `json:"provider"`
	Raw            string  `json:"raw,omitempty"`            // 厂商原始结果，便于排查
	NoTotalScore   bool    `json:"no_total_score,omitempty"` // 无总分与零分含义不同。
}

// Word 是逐字（逐词）结果。
type Word struct {
	Content   string     `json:"content"`
	Pinyin    string     `json:"pinyin,omitempty"`
	Errors    []string   `json:"errors,omitempty"` // 如 "声母"、"韵母"、"声调"、"漏读"、"增读"
	Syllables []Syllable `json:"syllables,omitempty"`
}

type Syllable struct {
	Content string   `json:"content,omitempty"`
	Errors  []string `json:"errors,omitempty"`
}

var ErrInvalidRequest = errors.New("invalid evaluation request")

// Provider 是评测厂商的统一接口。
type Provider interface {
	Name() string
	Evaluate(ctx context.Context, req Request) (*Result, error)
}

// Validate 做与厂商无关的基础校验。
func (r Request) Validate() error {
	if !r.Category.Valid() || r.RefText == "" || len(r.Audio) == 0 {
		return ErrInvalidRequest
	}
	return nil
}
