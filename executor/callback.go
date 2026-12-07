package executor

import (
	"context"
	"log/slog"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

// publishTaskResult 释放运行记录、启动下一项串行任务并回调 Admin。
//
// 调用方必须先通过 Task.claimCompletion 或 Task.claimCanceledCompletion
// 取得唯一的结果发布权。
func (e *Executor) publishTaskResult(task *Task, code int, message string) {
	next := e.runs.release(task)
	if next != nil {
		e.launchTask(next)
	}

	e.logger.Info(
		"task finished",
		slog.Int64("jobID", task.ID),
		slog.Uint64("executionID", task.ExecutionID),
		slog.Int64("logID", task.Param.LogID),
		slog.Int("handleCode", code),
		slog.Int64("costMS", task.costMilliseconds()),
	)

	if err := e.callback(task, code, message); err != nil {
		e.logger.Error(
			"callback task result failed",
			slog.Int64("jobID", task.ID),
			slog.Uint64("executionID", task.ExecutionID),
			slog.Int64("logID", task.Param.LogID),
			slog.Any("error", err),
		)
	}
}

func (e *Executor) callback(task *Task, code int, message string) error {
	payload := protocol.CallbackParamList{
		protocol.NewCallback(task.Param, code, message),
	}

	var lastErr error
	for attempt := 1; attempt <= e.config.CallbackAttempts; attempt++ {
		var result protocol.Return[string]
		requestCtx, cancel := context.WithTimeout(context.Background(), e.config.HTTPTimeout)
		err := e.client.PostJSON(requestCtx, "/api/callback", payload, &result)
		cancel()

		if err == nil {
			err = checkReturn("callback", result)
		}
		if err == nil {
			return nil
		}
		lastErr = err

		if attempt == e.config.CallbackAttempts {
			break
		}
		timer := time.NewTimer(e.config.CallbackRetryDelay)
		select {
		case <-timer.C:
		case <-e.taskCtx.Done():
			// 任务 Context 已取消时仍允许当前进程完成有限重试，
			// 但不继续引入新的长时间等待。
			timer.Stop()
			return lastErr
		}
	}
	return lastErr
}
