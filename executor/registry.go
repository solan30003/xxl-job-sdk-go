package executor

import (
	"context"
	"log/slog"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

func (e *Executor) registryParam() protocol.RegistryParam {
	return protocol.RegistryParam{
		RegistryGroup: protocol.RegistryGroup,
		RegistryKey:   e.config.RegistryKey,
		RegistryValue: e.config.ExecutorURL,
	}
}

func (e *Executor) registryLoop() {
	defer e.registryWG.Done()

	e.register(e.registryCtx)

	ticker := time.NewTicker(e.config.RegistryInterval)
	defer ticker.Stop()

	for {
		select {
		case <-e.registryCtx.Done():
			return
		case <-ticker.C:
			e.register(e.registryCtx)
		}
	}
}

func (e *Executor) register(ctx context.Context) {
	var result protocol.Return[string]
	err := e.postAdmin(ctx, "/api/registry", e.registryParam(), &result)
	if err == nil {
		err = checkReturn("registry", result)
	}
	if err != nil {
		wasOnline := e.registryOnline.Swap(false)
		firstFailure := !e.registryFailed.Swap(true)
		if ctx.Err() == nil && (wasOnline || firstFailure) {
			e.logger.Error(
				"register executor failed",
				slog.String("registryKey", e.config.RegistryKey),
				slog.String("executorURL", e.config.ExecutorURL),
				slog.Bool("wasOnline", wasOnline),
				slog.Any("error", err),
			)
		}
		return
	}
	e.registryFailed.Store(false)
	if !e.registryOnline.Swap(true) {
		// 注册心跳每 20 秒执行一次，只在状态由离线变为在线时记录成功日志。
		e.logger.Info(
			"executor registered",
			slog.String("registryKey", e.config.RegistryKey),
			slog.String("executorURL", e.config.ExecutorURL),
		)
	}
}

func (e *Executor) registryRemove(ctx context.Context) error {
	var result protocol.Return[string]
	if err := e.postAdmin(ctx, "/api/registryRemove", e.registryParam(), &result); err != nil {
		return err
	}
	if err := checkReturn("registry remove", result); err != nil {
		return err
	}
	e.registryOnline.Store(false)
	e.logger.Info(
		"executor registry removed",
		slog.String("registryKey", e.config.RegistryKey),
		slog.String("executorURL", e.config.ExecutorURL),
	)
	return nil
}
