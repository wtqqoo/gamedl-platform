// Package queue 封装基于 Redis 的异步任务队列（Asynq），与具体业务无关。
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hibiken/asynq"
)

type Client struct {
	c     *asynq.Client
	redis asynq.RedisClientOpt
}

func NewClient(redisAddr string) *Client {
	redis := asynq.RedisClientOpt{Addr: redisAddr}
	return &Client{c: asynq.NewClient(redis), redis: redis}
}

func (c *Client) Close() error { return c.c.Close() }

type Options struct {
	// UniqueID 不为空时，同一个 ID 的任务只会入队一次（重复投递直接忽略）。
	UniqueID string
	// RecoverArchived revives a retained task when its durable application state is still pending.
	RecoverArchived bool
	MaxRetry        int           // 默认 5
	Timeout         time.Duration // 默认 2 分钟
}

// Enqueue 把 payload 序列化成 JSON 投递到 taskType 队列。
func (c *Client) Enqueue(ctx context.Context, taskType string, payload any, o Options) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if o.MaxRetry == 0 {
		o.MaxRetry = 5
	}
	if o.Timeout == 0 {
		o.Timeout = 2 * time.Minute
	}
	opts := []asynq.Option{asynq.MaxRetry(o.MaxRetry), asynq.Timeout(o.Timeout)}
	if o.UniqueID != "" {
		opts = append(opts, asynq.TaskID(o.UniqueID))
	}
	_, err = c.c.EnqueueContext(ctx, asynq.NewTask(taskType, b), opts...)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		if o.RecoverArchived {
			inspector := asynq.NewInspector(c.redis)
			defer inspector.Close()
			info, inspectErr := inspector.GetTaskInfo("default", o.UniqueID)
			if inspectErr != nil {
				return inspectErr
			}
			if info.State == asynq.TaskStateArchived {
				return inspector.RunTask("default", o.UniqueID)
			}
		}
		return nil
	}
	return err
}

// Worker 消费队列。Concurrency 是同时处理的任务数上限。
type Worker struct {
	srv *asynq.Server
	mux *asynq.ServeMux
}

func NewWorker(redisAddr string, concurrency int) *Worker {
	return &Worker{
		srv: asynq.NewServer(asynq.RedisClientOpt{Addr: redisAddr}, asynq.Config{Concurrency: concurrency}),
		mux: asynq.NewServeMux(),
	}
}

// Handle 注册任务处理函数。返回 Permanent(err) 表示不再重试。
func (w *Worker) Handle(taskType string, fn func(ctx context.Context, payload []byte) error) {
	w.mux.HandleFunc(taskType, func(ctx context.Context, t *asynq.Task) error {
		err := fn(ctx, t.Payload())
		var p permanent
		if errors.As(err, &p) {
			return errors.Join(p.err, asynq.SkipRetry)
		}
		return err
	})
}

// Run 阻塞运行，收到 SIGTERM/SIGINT 时优雅退出。
func (w *Worker) Run() error { return w.srv.Run(w.mux) }

type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent 包装一个不需要重试的错误。
func Permanent(err error) error { return permanent{err} }

// IsLastAttempt 判断当前是否是最后一次尝试（之后不会再重试）。
func IsLastAttempt(ctx context.Context) bool {
	retried, ok1 := asynq.GetRetryCount(ctx)
	maxRetry, ok2 := asynq.GetMaxRetry(ctx)
	return ok1 && ok2 && retried >= maxRetry
}
