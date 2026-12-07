package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/executor"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if err := run(logger); err != nil {
		logger.Error("executor stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := loadApplicationConfig()
	if err != nil {
		return err
	}

	signalCtx, stopSignals := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stopSignals()

	exec, err := executor.New(cfg.Executor, executor.WithLogger(logger))
	if err != nil {
		return fmt.Errorf("create executor: %w", err)
	}

	if err := registerExampleTasks(exec); err != nil {
		return err
	}

	handler, err := exec.Handle(cfg.MountPath)
	if err != nil {
		return fmt.Errorf("create executor handler: %w", err)
	}

	mux := http.NewServeMux()
	mountPrefix := cfg.MountPath
	if !strings.HasSuffix(mountPrefix, "/") {
		mountPrefix += "/"
	}
	mux.Handle(mountPrefix, handler)

	server := &http.Server{
		Addr:              cfg.ListenAddress,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	// 先同步完成端口监听，确保 Admin 收到注册后能够立即访问 Executor。
	listener, err := net.Listen("tcp", cfg.ListenAddress)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.ListenAddress, err)
	}

	serverErrors := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
			return
		}
		serverErrors <- nil
	}()

	if err := exec.Start(); err != nil {
		_ = server.Close()
		return fmt.Errorf("start executor: %w", err)
	}

	var runErr error
	select {
	case <-signalCtx.Done():
		logger.Info("shutdown signal received")
	case runErr = <-serverErrors:
		if runErr != nil {
			logger.Error("http server failed", slog.Any("error", runErr))
		}
	}

	serverCtx, cancelServer := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelServer()
	serverErr := server.Shutdown(serverCtx)

	executorCtx, cancelExecutor := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelExecutor()
	executorErr := exec.Stop(executorCtx)
	return errors.Join(runErr, serverErr, executorErr)
}

func registerExampleTasks(exec *executor.Executor) error {
	tasks := []struct {
		name string
		fn   executor.TaskFunc
	}{
		{
			name: "demo",
			fn: func(ctx context.Context, task *executor.Task) error {
				if strings.TrimSpace(task.Param.ExecutorParams) == "" {
					fmt.Printf("demo task: jobID=%d params=empty\n", task.ID)
					return nil
				}
				var param map[string]any
				if err := task.BindParams(&param); err != nil {
					return err
				}
				fmt.Printf("demo task: jobID=%d params=%v\n", task.ID, param)
				return nil
			},
		},
		{
			name: "wait-context",
			fn: func(ctx context.Context, task *executor.Task) error {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(30 * time.Second):
					return nil
				}
			},
		},
		{
			name: "panic",
			fn: func(context.Context, *executor.Task) error {
				panic("example panic")
			},
		},
	}

	for _, task := range tasks {
		if err := exec.RegisterTask(task.name, task.fn); err != nil {
			return fmt.Errorf("register task %s: %w", task.name, err)
		}
	}
	return nil
}
