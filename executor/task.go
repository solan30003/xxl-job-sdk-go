package executor

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

// TaskFunc 是宿主应用注册的业务任务函数。
type TaskFunc func(context.Context, *Task) error

// Task 表示一次具体调度，而不是一个长期存在的 Job 定义。
//
// Task 包含执行状态同步字段，调用方只能使用 SDK 传入的指针，不得复制。
type Task struct {
	// ID 是 XXL-JOB JobID，用于阻塞策略和 kill 协议。
	ID int64
	// ExecutionID 是 Executor 内部生成的唯一执行标识。
	ExecutionID uint64
	Name        string
	Param       protocol.TriggerParam

	ctx       context.Context
	cancel    context.CancelFunc
	fn        TaskFunc
	executor  *Executor
	startedAt time.Time
	endedAt   time.Time
	started   atomic.Bool
	finished  atomic.Bool
}

// BindParams 将 ExecutorParams 中的 JSON 解码到业务结构体。
func (t *Task) BindParams(out any) error {
	if err := decodeJSON(strings.NewReader(t.Param.ExecutorParams), out); err != nil {
		return fmt.Errorf("decode executor params: %w", err)
	}
	return nil
}

// run 执行一次任务，并返回可以直接提交给 Admin 的回调结果。
//
// 所有 Panic 都在任务 goroutine 内恢复，避免单个业务任务拖垮进程。
func (t *Task) run() (code int, message string) {
	t.startedAt = time.Now()
	defer func() {
		t.endedAt = time.Now()
		t.cancel()

		if recovered := recover(); recovered != nil {
			t.executor.logger.Error(
				"task panic",
				slog.Int64("jobID", t.ID),
				slog.Uint64("executionID", t.ExecutionID),
				slog.Any("panic", recovered),
				slog.String("stack", string(debug.Stack())),
			)
			code = protocol.FailureCode
			message = fmt.Sprintf(
				"panic @ jobID=%d executionID=%d logID=%d cost=%dms panic=%v",
				t.ID,
				t.ExecutionID,
				t.Param.LogID,
				t.costMilliseconds(),
				recovered,
			)
		}
	}()

	executionContext := t.ctx
	if t.Param.ExecutorTimeout > 0 {
		timeout := time.Duration(t.Param.ExecutorTimeout) * time.Second
		var cancel context.CancelFunc
		executionContext, cancel = context.WithTimeout(t.ctx, timeout)
		defer cancel()
	}

	t.fn = t.executor.chain(t.fn)
	if err := t.fn(executionContext, t); err != nil {
		return protocol.FailureCode, fmt.Sprintf(
			"failure @ jobID=%d executionID=%d logID=%d cost=%dms error=%v",
			t.ID,
			t.ExecutionID,
			t.Param.LogID,
			t.costMilliseconds(),
			err,
		)
	}
	if err := executionContext.Err(); err != nil {
		return protocol.FailureCode, fmt.Sprintf(
			"failure @ jobID=%d executionID=%d logID=%d cost=%dms context=%v",
			t.ID,
			t.ExecutionID,
			t.Param.LogID,
			t.costMilliseconds(),
			err,
		)
	}

	return protocol.SuccessCode, fmt.Sprintf(
		"success @ jobID=%d executionID=%d logID=%d cost=%dms",
		t.ID,
		t.ExecutionID,
		t.Param.LogID,
		t.costMilliseconds(),
	)
}

// tryStart 以原子方式占用任务的执行权，避免取消流程已经提交失败回调后，
// 排队任务又被调度 goroutine 启动。
func (t *Task) tryStart() bool {
	if t.finished.Load() {
		return false
	}
	if !t.started.CompareAndSwap(false, true) {
		return false
	}
	return !t.finished.Load()
}

// claimCompletion 用于正常执行结束的任务，保证结果只发布一次。
func (t *Task) claimCompletion() bool {
	return t.finished.CompareAndSwap(false, true)
}

// claimCanceledCompletion 用于尚未开始执行就被取消的任务。
//
// started 为 true 时说明任务已经进入执行函数，其结果必须由执行 goroutine
// 发布，取消方不能抢先回调。
func (t *Task) claimCanceledCompletion() bool {
	t.cancel()
	if t.started.Load() {
		return false
	}
	return t.finished.CompareAndSwap(false, true)
}

func (t *Task) costMilliseconds() int64 {
	if t.startedAt.IsZero() {
		return 0
	}
	end := t.endedAt
	if end.IsZero() {
		end = time.Now()
	}
	return end.Sub(t.startedAt).Milliseconds()
}
