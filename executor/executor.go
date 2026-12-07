package executor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/solan30003/xxl-job-sdk-go/internal/transport"
	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

var (
	// ErrAlreadyStarted 表示 Executor 已经启动，不能重复启动。
	ErrAlreadyStarted = errors.New("executor already started")
	// ErrExecutorStopped 表示 Executor 已经停止，不能再次启动。
	ErrExecutorStopped = errors.New("executor has been stopped")
)

type lifecycleState int

const (
	stateNew lifecycleState = iota
	stateRunning
	stateStopping
	stateStopped
)

// Executor 负责接收 Admin 协议、管理任务生命周期并向 Admin 注册。
type Executor struct {
	config     Config
	logger     *slog.Logger
	client     *transport.Client
	logHandler LogHandler

	handlersMu sync.RWMutex
	handlers   map[string]TaskFunc

	middlewareMu sync.RWMutex
	middlewares  []Middleware

	runs        *runTable
	executionID atomic.Uint64

	stateMu  sync.Mutex
	state    lifecycleState
	stopDone chan struct{}
	stopErr  error

	registryCtx    context.Context
	registryCancel context.CancelFunc
	registryOnline atomic.Bool
	registryFailed atomic.Bool
	taskCtx        context.Context
	taskCancel     context.CancelFunc

	registryWG sync.WaitGroup
	taskWG     sync.WaitGroup
}

// New 创建 Executor。
//
// cfg 应由宿主应用从本地配置、环境变量或配置中心读取后传入。core SDK 不
// 执行文件发现，避免容器、测试和多实例部署时出现隐式配置来源。
func New(cfg Config, opts ...Option) (*Executor, error) {
	normalized, err := cfg.normalize()
	if err != nil {
		return nil, err
	}

	resolved := options{
		logger:     slog.Default(),
		logHandler: defaultLogHandler,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&resolved)
		}
	}

	client, err := transport.NewClient(
		normalized.AdminURLs,
		normalized.AccessToken,
		normalized.HTTPTimeout,
		resolved.httpClient,
	)
	if err != nil {
		return nil, fmt.Errorf("create admin client: %w", err)
	}

	registryCtx, registryCancel := context.WithCancel(context.Background())
	taskCtx, taskCancel := context.WithCancel(context.Background())

	return &Executor{
		config:         normalized,
		logger:         resolved.logger,
		client:         client,
		logHandler:     resolved.logHandler,
		handlers:       make(map[string]TaskFunc),
		runs:           newRunTable(),
		stopDone:       make(chan struct{}),
		registryCtx:    registryCtx,
		registryCancel: registryCancel,
		taskCtx:        taskCtx,
		taskCancel:     taskCancel,
	}, nil
}

// Start 启动 Admin 注册心跳。每个 Executor 实例只允许启动一次。
func (e *Executor) Start() error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	switch e.state {
	case stateRunning:
		return ErrAlreadyStarted
	case stateStopping, stateStopped:
		return ErrExecutorStopped
	}

	e.state = stateRunning
	e.registryWG.Add(1)
	go e.registryLoop()
	return nil
}

// RegisterTask 注册一个可被 Admin 调用的 Handler。
func (e *Executor) RegisterTask(name string, fn TaskFunc) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("task name is required")
	}
	if fn == nil {
		return fmt.Errorf("task function is required")
	}

	e.handlersMu.Lock()
	defer e.handlersMu.Unlock()

	if _, exists := e.handlers[name]; exists {
		return fmt.Errorf("task %q is already registered", name)
	}
	e.handlers[name] = fn
	return nil
}

// Use 设置任务中间件。中间件会在任务真正开始执行时取快照，
// 因此已经排队但尚未开始的任务也会使用最新配置。
func (e *Executor) Use(middlewares ...Middleware) {
	sanitized := make([]Middleware, 0, len(middlewares))
	for _, middleware := range middlewares {
		if middleware != nil {
			sanitized = append(sanitized, middleware)
		}
	}

	e.middlewareMu.Lock()
	e.middlewares = sanitized
	e.middlewareMu.Unlock()
}

// Stop 停止注册、注销 Executor、取消排队和运行中的任务。
//
// ctx 用于限制本次停止流程的等待时间；没有 Deadline 时会使用
// Config.ShutdownTimeout 兜底。注销请求会使用独立的短超时，即使调用方
// Context 已取消，也会尽量把 Executor 从 Admin 摘除。
func (e *Executor) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.config.ShutdownTimeout)
		defer cancel()
	}

	e.stateMu.Lock()
	switch e.state {
	case stateStopped:
		err := e.stopErr
		e.stateMu.Unlock()
		return err
	case stateStopping:
		done := e.stopDone
		e.stateMu.Unlock()
		select {
		case <-done:
			e.stateMu.Lock()
			err := e.stopErr
			e.stateMu.Unlock()
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	case stateNew:
		e.state = stateStopped
		close(e.stopDone)
		e.stateMu.Unlock()
		return nil
	}

	e.state = stateStopping
	e.stateMu.Unlock()
	return e.stop(ctx)
}

func (e *Executor) stop(ctx context.Context) error {
	var stopErrors []error

	e.registryCancel()
	if err := waitForGroup(ctx, &e.registryWG); err != nil {
		stopErrors = append(stopErrors, fmt.Errorf("wait for registry loop: %w", err))
	}

	cleanupBase := context.WithoutCancel(ctx)
	cleanupCtx, cleanupCancel := context.WithTimeout(cleanupBase, e.config.HTTPTimeout)
	if err := e.registryRemove(cleanupCtx); err != nil {
		stopErrors = append(stopErrors, fmt.Errorf("remove registry: %w", err))
	}
	cleanupCancel()

	e.taskCancel()
	for _, task := range e.runs.cancelAll() {
		if !task.claimCanceledCompletion() {
			continue
		}

		// 排队任务从未进入执行 goroutine，Stop 需要主动为它发布失败回调。
		// 这里的 Add 发生在 taskWG.Wait 之前，且 stateStopping 已阻止其他
		// 路径继续新增任务，因此不会与 WaitGroup.Wait 争用。
		e.taskWG.Add(1)
		go func(task *Task) {
			defer e.taskWG.Done()
			e.publishTaskResult(task, protocol.FailureCode, "executor is stopping")
		}(task)
	}
	if err := waitForGroup(ctx, &e.taskWG); err != nil {
		stopErrors = append(stopErrors, fmt.Errorf("wait for running tasks: %w", err))
	}

	err := errors.Join(stopErrors...)
	e.stateMu.Lock()
	e.stopErr = err
	e.state = stateStopped
	close(e.stopDone)
	e.stateMu.Unlock()
	return err
}

func (e *Executor) isRunning() bool {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	return e.state == stateRunning
}

func (e *Executor) findTask(name string) (TaskFunc, bool) {
	e.handlersMu.RLock()
	defer e.handlersMu.RUnlock()
	fn, ok := e.handlers[name]
	return fn, ok
}

func (e *Executor) newTask(param protocol.TriggerParam, fn TaskFunc) *Task {
	taskCtx, cancel := context.WithCancel(e.taskCtx)
	return &Task{
		ID:          param.JobID,
		ExecutionID: e.executionID.Add(1),
		Name:        param.ExecutorHandler,
		Param:       param,
		ctx:         taskCtx,
		cancel:      cancel,
		fn:          fn,
		executor:    e,
	}
}

// launchTask 只允许在 running 状态登记 goroutine，避免 WaitGroup 与 Stop
// 并发 Add 导致未定义行为。
func (e *Executor) launchTask(task *Task) {
	e.stateMu.Lock()
	if e.state != stateRunning {
		e.stateMu.Unlock()
		e.cancelTask(task, "executor is not running")
		return
	}
	e.taskWG.Add(1)
	e.stateMu.Unlock()

	go func() {
		defer e.taskWG.Done()
		if !task.tryStart() {
			return
		}
		code, message := task.run()
		if task.claimCompletion() {
			e.publishTaskResult(task, code, message)
		}
	}()
}

// cancelTask 取消任务，并为尚未开始的排队任务发布一次失败回调。
//
// 已开始的任务仍由执行 goroutine 负责回调，避免同一个 LogID 被回调两次。
func (e *Executor) cancelTask(task *Task, reason string) {
	if !task.claimCanceledCompletion() {
		return
	}

	e.stateMu.Lock()
	if e.state != stateRunning {
		e.stateMu.Unlock()
		// Stop 已经开始后不能再向 WaitGroup Add，但已经获得本次结果发布权的
		// 任务仍应尽量回调，避免 Admin 侧日志永久停留在运行中。
		go e.publishTaskResult(task, protocol.FailureCode, reason)
		return
	}
	e.taskWG.Add(1)
	e.stateMu.Unlock()

	go func() {
		defer e.taskWG.Done()
		e.publishTaskResult(task, protocol.FailureCode, reason)
	}()
}

func waitForGroup(ctx context.Context, group *sync.WaitGroup) error {
	done := make(chan struct{})
	go func() {
		group.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
