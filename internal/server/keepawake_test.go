package server

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloudtrace/internal/model"
	"cloudtrace/internal/task"
)

// fakeAwake 只记录释放次数，避免测试真的去申请系统电源请求。
type fakeAwake struct {
	released *atomic.Int32
}

func (f fakeAwake) Release() { f.released.Add(1) }

// waitUntil 等条件成立；任务结束在另一个 goroutine 里，不能立刻断言。
func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("等待超时：%s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStartTaskHoldsAwakeWhileRunning(t *testing.T) {
	stack := newTestStack(t, nil)

	var acquired, released atomic.Int32
	original := acquireAwake
	acquireAwake = func() (awakeReleaser, error) {
		acquired.Add(1)
		return fakeAwake{released: &released}, nil
	}
	t.Cleanup(func() { acquireAwake = original })

	block := make(chan struct{})
	started := make(chan struct{})
	var stopOnce sync.Once
	stop := func() { stopOnce.Do(func() { close(block) }) }
	defer stop()

	run := func(task.Reporter) (task.Outcome, error) {
		close(started)
		<-block
		return task.Outcome{Count: 1}, nil
	}

	if err := stack.srv.startTask(model.PhaseScan, run); err != nil {
		t.Fatalf("启动任务失败：%v", err)
	}
	<-started

	if got := acquired.Load(); got != 1 {
		t.Fatalf("任务运行期间应持有 1 次电源请求，实际 %d", got)
	}
	if got := released.Load(); got != 0 {
		t.Fatalf("任务尚未结束就释放了电源请求：%d 次", got)
	}

	stop()
	waitUntil(t, "任务结束后释放电源请求", func() bool { return released.Load() == 1 })

	if got := acquired.Load(); got != 1 {
		t.Fatalf("释放之后不应再申请，实际 %d 次", got)
	}
}

func TestStartTaskDoesNotAcquireAwakeWhenBusy(t *testing.T) {
	stack := newTestStack(t, nil)

	var acquired, released atomic.Int32
	original := acquireAwake
	acquireAwake = func() (awakeReleaser, error) {
		acquired.Add(1)
		return fakeAwake{released: &released}, nil
	}
	t.Cleanup(func() { acquireAwake = original })

	block := make(chan struct{})
	started := make(chan struct{})
	var stopOnce sync.Once
	stop := func() { stopOnce.Do(func() { close(block) }) }
	defer stop()

	first := func(task.Reporter) (task.Outcome, error) {
		close(started)
		<-block
		return task.Outcome{}, nil
	}
	if err := stack.srv.startTask(model.PhaseScan, first); err != nil {
		t.Fatalf("启动第一个任务失败：%v", err)
	}
	<-started

	err := stack.srv.startTask(model.PhaseSpeed, func(task.Reporter) (task.Outcome, error) {
		return task.Outcome{}, nil
	})
	var cmdErr *cmdError
	if !errors.As(err, &cmdErr) || cmdErr.Code != CodeBusy {
		t.Fatalf("忙碌时应返回 %s，实际 %v", CodeBusy, err)
	}
	if got := acquired.Load(); got != 1 {
		t.Fatalf("忙碌时不应申请电源请求，实际累计 %d 次", got)
	}

	stop()
	waitUntil(t, "第一个任务结束", func() bool { return released.Load() == 1 })
}
