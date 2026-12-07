package executor

import (
	"testing"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

func TestRunTableDiscardLater(t *testing.T) {
	t.Parallel()

	table := newRunTable()
	first := &Task{ID: 1}
	second := &Task{ID: 1}

	if result := table.admit(first, protocol.SerialExecution, 4); result.kind != admissionStarted {
		t.Fatalf("first admission = %v", result.kind)
	}
	if result := table.admit(second, protocol.DiscardLater, 4); result.kind != admissionRejected {
		t.Fatalf("second admission = %v, want rejected", result.kind)
	}
}

func TestRunTableSerialQueue(t *testing.T) {
	t.Parallel()

	table := newRunTable()
	first := &Task{ID: 2}
	second := &Task{ID: 2}

	if result := table.admit(first, protocol.SerialExecution, 2); result.kind != admissionStarted {
		t.Fatalf("first admission = %v", result.kind)
	}
	if result := table.admit(second, protocol.SerialExecution, 2); result.kind != admissionQueued {
		t.Fatalf("second admission = %v, want queued", result.kind)
	}
	if !table.isBusy(2) {
		t.Fatal("job should be busy while a serial task is queued")
	}

	next := table.release(first)
	if next != second {
		t.Fatalf("release(first) = %p, want second task %p", next, second)
	}
	if next := table.release(second); next != nil {
		t.Fatalf("release(second) = %p, want nil", next)
	}
	if table.isBusy(2) {
		t.Fatal("job should be idle after serial tasks finish")
	}
}

func TestRunTableCoverEarlyDoesNotLetOldCallbackRemoveNewTask(t *testing.T) {
	t.Parallel()

	table := newRunTable()
	first := &Task{ID: 3}
	second := &Task{ID: 3}

	if result := table.admit(first, protocol.SerialExecution, 4); result.kind != admissionStarted {
		t.Fatalf("first admission = %v", result.kind)
	}
	result := table.admit(second, protocol.CoverEarly, 4)
	if result.kind != admissionStarted {
		t.Fatalf("cover admission = %v", result.kind)
	}
	if len(result.cancelBefore) != 1 || result.cancelBefore[0] != first {
		t.Fatalf("cancelBefore = %#v, want first task", result.cancelBefore)
	}

	if next := table.release(first); next != nil {
		t.Fatalf("old callback released new task: %p", next)
	}
	if !table.isBusy(3) {
		t.Fatal("new covered task should still be active")
	}
	if next := table.release(second); next != nil {
		t.Fatalf("release(second) = %p, want nil", next)
	}
}

func TestRunTableCancelByJobCancelsActiveAndQueued(t *testing.T) {
	t.Parallel()

	table := newRunTable()
	first := &Task{ID: 4}
	second := &Task{ID: 4}

	table.admit(first, protocol.SerialExecution, 4)
	table.admit(second, protocol.SerialExecution, 4)

	tasks := table.cancelByJob(4)
	if len(tasks) != 2 {
		t.Fatalf("cancelByJob returned %d tasks, want 2", len(tasks))
	}
	if table.isBusy(4) {
		t.Fatal("job should be idle after cancelByJob")
	}
}
