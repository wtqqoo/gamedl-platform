// Package ratelimit 提供按 key（IP、用户 ID、手机号等）限流。
//
// 两种实现都是令牌桶，语义相同：每 every 恢复一次额度，最多积累 burst 次。
//   - Keyed：单实例内存实现，开发和单机部署用；
//   - Redis：多实例共享计数，多台机器部署时用。
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limiter 是限流器。Allow 返回本次是否放行，并在放行时扣掉一次额度。
type Limiter interface {
	Allow(key string) bool
}

var _ Limiter = (*Keyed)(nil)

// Keyed 是单实例内存实现。
type Keyed struct {
	mu    sync.Mutex
	r     rate.Limit
	burst int
	m     map[string]*entry
}

type entry struct {
	l    *rate.Limiter
	seen time.Time
}

// New 每 every 恢复一次额度，最多积累 burst 次。
func New(every time.Duration, burst int) *Keyed {
	return &Keyed{r: rate.Every(every), burst: burst, m: map[string]*entry{}}
}

// Allow 返回本次是否放行。nil 的 Keyed 表示不限流。
func (k *Keyed) Allow(key string) bool {
	if k == nil {
		return true
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if len(k.m) > 10000 { // 清理长时间未出现的 key，防止内存无限增长
		for key, e := range k.m {
			if now.Sub(e.seen) > 10*time.Minute {
				delete(k.m, key)
			}
		}
	}
	e, ok := k.m[key]
	if !ok {
		e = &entry{l: rate.NewLimiter(k.r, k.burst)}
		k.m[key] = e
	}
	e.seen = now
	return e.l.Allow()
}

// Allow 是 l.Allow(key) 的安全写法：l 为 nil 表示不限流。
func Allow(l Limiter, key string) bool {
	return l == nil || l.Allow(key)
}
