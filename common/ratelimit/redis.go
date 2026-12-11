package ratelimit

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisConfig 配置 Redis 限流器。
type RedisConfig struct {
	Client redis.UniversalClient
	// Prefix 区分不同用途的限流器，例如 "rl:login"、"rl:sms:phone"；同一个 Redis 里不同限流器必须不同。
	Prefix string
	Every  time.Duration // 每 Every 恢复一次额度
	Burst  int           // 最多积累 Burst 次
	// FailOpen 决定 Redis 出错时是否放行。默认 false（拒绝）：短信发送这类会花钱的场景宁可误拒；
	// 只有限流失效也无大碍的场景才设为 true。
	FailOpen bool
	// Timeout 是单次 Redis 调用的超时，默认 200 毫秒。
	Timeout time.Duration
}

// Redis 是基于 Redis 的令牌桶限流器，多实例部署时共享计数。
type Redis struct {
	cfg RedisConfig
}

var _ Limiter = (*Redis)(nil)

func NewRedis(cfg RedisConfig) *Redis {
	if cfg.Timeout == 0 {
		cfg.Timeout = 200 * time.Millisecond
	}
	return &Redis{cfg: cfg}
}

// tokenBucket 在 Redis 里原子地执行一次令牌桶判断。
// KEYS[1] = 桶；ARGV = 恢复间隔（微秒）、容量。时间取 Redis 服务器时间，避免各实例时钟不一致。
// 桶里存 t = “额度恰好回满的时刻”（微秒），这种写法只需要一个值。
var tokenBucket = redis.NewScript(`
local every = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local now_t = redis.call('TIME')
local now = tonumber(now_t[1]) * 1000000 + tonumber(now_t[2])
local full = tonumber(redis.call('GET', KEYS[1]) or '0')
if full < now then full = now end
local next_full = full + every
if next_full - now > every * burst then
  return 0
end
redis.call('SET', KEYS[1], next_full, 'PX', math.ceil((next_full - now) / 1000) + 1)
return 1
`)

func (r *Redis) Allow(key string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), r.cfg.Timeout)
	defer cancel()
	n, err := tokenBucket.Run(ctx, r.cfg.Client, []string{r.cfg.Prefix + ":" + key},
		r.cfg.Every.Microseconds(), r.cfg.Burst).Int()
	if err != nil {
		slog.Error("ratelimit: redis error", "prefix", r.cfg.Prefix, "err", err)
		return r.cfg.FailOpen
	}
	return n == 1
}
