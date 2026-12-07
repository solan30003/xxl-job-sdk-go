package executor

import (
	"sync"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

type admissionKind int

const (
	admissionStarted admissionKind = iota
	admissionQueued
	admissionRejected
)

type admissionResult struct {
	kind         admissionKind
	cancelBefore []*Task
	reason       string
}

type jobSlot struct {
	active *Task
	queue  []*Task
}

// runTable 负责 JobID 维度的原子占位、串行排队和取消。
//
// Callback 必须通过 release(task) 按指针身份释放，不能按 JobID 无条件删除，
// 否则 COVER_EARLY 场景下旧任务回调会误删新任务。
type runTable struct {
	mu   sync.Mutex
	jobs map[int64]*jobSlot
}

func newRunTable() *runTable {
	return &runTable{
		jobs: make(map[int64]*jobSlot),
	}
}

func (t *runTable) admit(task *Task, strategy protocol.BlockStrategy, capacity int) admissionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	slot, exists := t.jobs[task.ID]
	if !exists {
		t.jobs[task.ID] = &jobSlot{active: task}
		return admissionResult{kind: admissionStarted}
	}

	switch strategy {
	case protocol.DiscardLater:
		return admissionResult{
			kind:   admissionRejected,
			reason: "task is already running",
		}
	case protocol.CoverEarly:
		cancelBefore := make([]*Task, 0, 1+len(slot.queue))
		if slot.active != nil {
			cancelBefore = append(cancelBefore, slot.active)
		}
		cancelBefore = append(cancelBefore, slot.queue...)
		slot.active = task
		slot.queue = nil
		return admissionResult{
			kind:         admissionStarted,
			cancelBefore: cancelBefore,
		}
	case protocol.SerialExecution:
		if len(slot.queue) >= capacity {
			return admissionResult{
				kind:   admissionRejected,
				reason: "serial execution queue is full",
			}
		}
		slot.queue = append(slot.queue, task)
		return admissionResult{kind: admissionQueued}
	default:
		return admissionResult{
			kind:   admissionRejected,
			reason: "unsupported executor block strategy",
		}
	}
}

// release 通知运行表某个活动任务已经结束，并返回下一个需要启动的串行任务。
func (t *runTable) release(task *Task) *Task {
	t.mu.Lock()
	defer t.mu.Unlock()

	slot, ok := t.jobs[task.ID]
	if !ok || slot.active != task {
		return nil
	}

	if len(slot.queue) == 0 {
		delete(t.jobs, task.ID)
		return nil
	}

	next := slot.queue[0]
	slot.queue = slot.queue[1:]
	slot.active = next
	return next
}

func (t *runTable) cancelByJob(jobID int64) []*Task {
	t.mu.Lock()
	defer t.mu.Unlock()

	slot, ok := t.jobs[jobID]
	if !ok {
		return nil
	}
	delete(t.jobs, jobID)

	result := make([]*Task, 0, 1+len(slot.queue))
	if slot.active != nil {
		result = append(result, slot.active)
	}
	result = append(result, slot.queue...)
	return result
}

func (t *runTable) cancelAll() []*Task {
	t.mu.Lock()
	defer t.mu.Unlock()

	result := make([]*Task, 0, len(t.jobs))
	for jobID, slot := range t.jobs {
		if slot.active != nil {
			result = append(result, slot.active)
		}
		result = append(result, slot.queue...)
		delete(t.jobs, jobID)
	}
	return result
}

func (t *runTable) isBusy(jobID int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	_, ok := t.jobs[jobID]
	return ok
}
