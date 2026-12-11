package queue

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hibiken/asynq"
)

func TestRecoverArchivedTask(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set")
	}
	client := NewClient(addr)
	defer client.Close()
	conn := asynq.RedisClientOpt{Addr: addr}
	inspector := asynq.NewInspector(conn)
	defer inspector.Close()
	id := fmt.Sprintf("test-recover-%d", time.Now().UnixNano())
	defer inspector.DeleteTask("default", id)

	var executions atomic.Int32
	done := make(chan struct{})
	mux := asynq.NewServeMux()
	mux.HandleFunc(id, func(_ context.Context, _ *asynq.Task) error {
		switch executions.Add(1) {
		case 1:
			return asynq.SkipRetry
		case 2:
			close(done)
		}
		return nil
	})
	server := asynq.NewServer(conn, asynq.Config{Concurrency: 1, TaskCheckInterval: 20 * time.Millisecond, ShutdownTimeout: time.Second})
	if err := server.Start(mux); err != nil {
		t.Fatal(err)
	}
	defer server.Shutdown()
	ctx := context.Background()
	opts := Options{UniqueID: id, RecoverArchived: true}
	if err := client.Enqueue(ctx, id, nil, opts); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		info, err := inspector.GetTaskInfo("default", id)
		if err != nil {
			t.Fatal(err)
		}
		if info.State == asynq.TaskStateArchived {
			break
		}
		select {
		case <-deadline:
			t.Fatal("task was not archived")
		case <-time.After(25 * time.Millisecond):
		}
	}
	if err := client.Enqueue(ctx, id, nil, opts); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("archived task was not executed again")
	}
}
