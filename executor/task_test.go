package executor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

func TestTaskBindParams(t *testing.T) {
	t.Parallel()

	task := &Task{
		Param: protocol.TriggerParam{
			ExecutorParams: `{"orderID":42}`,
		},
	}

	var params struct {
		OrderID int `json:"orderID"`
	}
	if err := task.BindParams(&params); err != nil {
		t.Fatalf("BindParams returned error: %v", err)
	}
	if params.OrderID != 42 {
		t.Fatalf("OrderID = %d, want 42", params.OrderID)
	}
}

func TestTaskRunSuccessAndMiddlewareOrder(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	order := make([]string, 0, 2)
	exec.Use(
		func(next TaskFunc) TaskFunc {
			return func(ctx context.Context, task *Task) error {
				order = append(order, "before")
				err := next(ctx, task)
				order = append(order, "after")
				return err
			}
		},
	)

	task := exec.newTask(protocol.TriggerParam{JobID: 1, LogID: 2}, func(context.Context, *Task) error {
		order = append(order, "task")
		return nil
	})

	code, _ := task.run()
	if code != protocol.SuccessCode {
		t.Fatalf("task code = %d, want success", code)
	}
	if got := strings.Join(order, ","); got != "before,task,after" {
		t.Fatalf("middleware order = %s", got)
	}
}

func TestTaskRunRecoversPanic(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	task := exec.newTask(protocol.TriggerParam{JobID: 1, LogID: 2}, func(context.Context, *Task) error {
		panic("boom")
	})

	code, message := task.run()
	if code != protocol.FailureCode {
		t.Fatalf("task code = %d, want failure", code)
	}
	if !strings.Contains(message, "panic") || !strings.Contains(message, "boom") {
		t.Fatalf("panic message = %q", message)
	}
}

func TestTaskRunPropagatesCancellationError(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	task := exec.newTask(protocol.TriggerParam{JobID: 1, LogID: 2}, func(ctx context.Context, _ *Task) error {
		<-ctx.Done()
		return ctx.Err()
	})
	task.cancel()

	code, message := task.run()
	if code != protocol.FailureCode {
		t.Fatalf("task code = %d, want failure", code)
	}
	if !strings.Contains(message, context.Canceled.Error()) {
		t.Fatalf("failure message = %q", message)
	}
}

func TestTaskRunFailsWhenContextIsCancelledEvenIfFunctionReturnsNil(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	task := exec.newTask(protocol.TriggerParam{JobID: 1, LogID: 2}, func(context.Context, *Task) error {
		return nil
	})
	if !task.tryStart() {
		t.Fatal("task could not enter started state")
	}
	task.cancel()

	code, message := task.run()
	if code != protocol.FailureCode {
		t.Fatalf("task code = %d, want failure", code)
	}
	if !strings.Contains(message, context.Canceled.Error()) {
		t.Fatalf("failure message = %q", message)
	}
}

func TestTaskRunReportsBusinessError(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	task := exec.newTask(protocol.TriggerParam{JobID: 1}, func(context.Context, *Task) error {
		return errors.New("business failed")
	})

	code, message := task.run()
	if code != protocol.FailureCode || !strings.Contains(message, "business failed") {
		t.Fatalf("result = (%d, %q)", code, message)
	}
}
