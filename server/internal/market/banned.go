package market

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 平台违禁词：平台后台维护一张词表，商品、店铺、打手介绍、入驻申请里出现就拦下，提示是哪个词。
// 比对前把全角换成半角、字母变小写、去掉空格和常见分隔符，免得用“外 挂”“外-挂”绕过。
// 每次检查都直接查表：发布和修改不频繁，词表也不大，这样多台服务器之间不用同步缓存。

// BannedWord 是一条违禁词。
type BannedWord struct {
	ID        uint64    `json:"id"`
	Word      string    `json:"word"`
	CreatedAt time.Time `json:"created_at"`
}

const (
	maxBannedWord    = 32  // 一个词最多 32 个字
	maxBannedPerCall = 200 // 一次最多加 200 个
)

// foldText 统一写法：全角转半角、小写，去掉空白和分隔符。
func foldText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\u3000':
			continue
		case r >= '！' && r <= '～':
			r -= '！' - '!'
		}
		if unicode.IsSpace(r) || strings.ContainsRune("-_.·•*|/\\~,，、。'\"`", r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// BannedWords 列出全部违禁词，新加的在前。
func (s *Service) BannedWords(ctx context.Context) ([]BannedWord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, word, created_at FROM banned_words ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BannedWord{}
	for rows.Next() {
		var w BannedWord
		if err := rows.Scan(&w.ID, &w.Word, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// AddBannedWords 加违禁词，已有的跳过，返回新加了几个。
func (s *Service) AddBannedWords(ctx context.Context, userID uint64, words []string) (int, error) {
	seen := map[string]bool{}
	clean := []string{}
	for _, w := range words {
		w = foldText(w)
		switch {
		case w == "" || seen[w]:
			continue
		case utf8.RuneCountInString(w) > maxBannedWord:
			return 0, invalid("每个词最多 32 个字：" + w)
		}
		seen[w] = true
		clean = append(clean, w)
	}
	switch {
	case len(clean) == 0:
		return 0, invalid("请填写要加的词")
	case len(clean) > maxBannedPerCall:
		return 0, invalid("一次最多加 200 个词")
	}
	now, added := s.m.now(), 0
	for _, w := range clean {
		res, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO banned_words (word, created_by, created_at) VALUES (?, ?, ?)`, w, userID, now)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		added += int(n)
	}
	return added, nil
}

// DeleteBannedWord 删除一个违禁词。
func (s *Service) DeleteBannedWord(ctx context.Context, word string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM banned_words WHERE word = ?`, foldText(word))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// FindBanned 返回 texts 里出现的第一个违禁词，没有返回空。
func (s *Service) FindBanned(ctx context.Context, texts ...string) (string, error) {
	folded := make([]string, len(texts))
	for i, t := range texts {
		folded[i] = foldText(t)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT word FROM banned_words`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return "", err
		}
		for _, t := range folded {
			if strings.Contains(t, w) {
				return w, nil
			}
		}
	}
	return "", rows.Err()
}

// CheckBanned 在 texts 里有违禁词时返回给用户看的参数错误。what 是“商品标题和介绍”这样的说明。
func (s *Service) CheckBanned(ctx context.Context, what string, texts ...string) error {
	w, err := s.FindBanned(ctx, texts...)
	if err != nil || w == "" {
		return err
	}
	return invalid(what + "里有平台不允许的词“" + w + "”，请修改后再提交")
}
