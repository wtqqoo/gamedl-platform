package ratelimit_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"common/ratelimit"
)

func TestKeyed(t *testing.T) {
	l := ratelimit.New(time.Hour, 3)
	got := []bool{}
	for range 4 {
		got = append(got, l.Allow("a"))
	}
	if fmt.Sprint(got) != "[true true true false]" {
		t.Fatalf("got %v", got)
	}
	if !l.Allow("b") {
		t.Fatal("keys must be independent")
	}
}

func TestAllowNil(t *testing.T) {
	if !ratelimit.Allow(nil, "x") {
		t.Fatal("nil limiter must allow")
	}
}

// 运行：TEST_REDIS_ADDR=127.0.0.1:6379 go test ./ratelimit/
func redisClient(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set")
	}
	c := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { c.Close() })
	return c
}

func TestRedisBurstAndRefill(t *testing.T) {
	c := redisClient(t)
	prefix := fmt.Sprintf("rltest:%d", time.Now().UnixNano())
	l := ratelimit.NewRedis(ratelimit.RedisConfig{Client: c, Prefix: prefix, Every: 300 * time.Millisecond, Burst: 3})
	got := []bool{}
	for range 4 {
		got = append(got, l.Allow("a"))
	}
	if fmt.Sprint(got) != "[true true true false]" {
		t.Fatalf("burst: %v", got)
	}
	if !l.Allow("b") {
		t.Fatal("keys must be independent")
	}
	time.Sleep(350 * time.Millisecond)
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("exactly one token should come back after one interval")
	}
	// 两个实例共享计数
	other := ratelimit.NewRedis(ratelimit.RedisConfig{Client: c, Prefix: prefix, Every: 300 * time.Millisecond, Burst: 3})
	if other.Allow("a") {
		t.Fatal("second instance must see the same bucket")
	}
	// 键会自动过期，不会在 Redis 里堆积
	ttl, err := c.PTTL(context.Background(), prefix+":a").Result()
	if err != nil || ttl <= 0 || ttl > time.Second {
		t.Fatalf("ttl = %v, %v", ttl, err)
	}
}

func TestRedisFailure(t *testing.T) {
	c := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	defer c.Close()
	closed := ratelimit.NewRedis(ratelimit.RedisConfig{Client: c, Prefix: "x", Every: time.Second, Burst: 1})
	if closed.Allow("a") {
		t.Fatal("default must fail closed")
	}
	open := ratelimit.NewRedis(ratelimit.RedisConfig{Client: c, Prefix: "x", Every: time.Second, Burst: 1, FailOpen: true})
	if !open.Allow("a") {
		t.Fatal("FailOpen must allow")
	}
}
