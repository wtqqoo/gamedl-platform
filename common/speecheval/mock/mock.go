// Package mock 提供不调用任何外部服务的模拟评测，用于本地开发和测试。
package mock

import (
	"context"
	"hash/fnv"
	"strings"
	"unicode"

	"common/speecheval"
)

type Provider struct {
	// OmitLexemeTotal exercises providers that return word details without a total.
	OmitLexemeTotal bool
}

func New() *Provider { return &Provider{} }

func (*Provider) Name() string { return "mock" }

// Evaluate 根据参考文本生成确定性的假分数：同样的输入总是得到同样的结果。
func (p *Provider) Evaluate(ctx context.Context, req speecheval.Request) (*speecheval.Result, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	h := fnv.New32a()
	h.Write([]byte(req.RefText))
	seed := h.Sum32()

	var words []speecheval.Word
	i := 0
	for _, r := range req.RefText {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			continue
		}
		w := speecheval.Word{Content: string(r)}
		// 大约每 7 个字标一个错，便于前端调试错误展示。
		if (seed+uint32(i))%7 == 0 {
			w.Errors = []string{[]string{"声母", "韵母", "声调"}[(seed+uint32(i))%3]}
		}
		words = append(words, w)
		i++
	}
	errCount := 0
	for _, w := range words {
		errCount += len(w.Errors)
	}
	score := 100.0
	if len(words) > 0 {
		score = 100 - float64(errCount)*100/float64(len(words))
	}
	return &speecheval.Result{
		TotalScore:     score,
		PhoneScore:     score,
		ToneScore:      score,
		FluencyScore:   90,
		IntegrityScore: 100,
		Words:          words,
		Provider:       "mock",
		Raw:            strings.TrimSpace(req.RefText),
		NoTotalScore:   p.OmitLexemeTotal && (req.Category == speecheval.ReadSyllable || req.Category == speecheval.ReadWord),
	}, nil
}
