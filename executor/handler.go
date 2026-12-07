package executor

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	pathpkg "path"
	"runtime/debug"
	"strings"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

const maxExecutorTimeoutSeconds = int64((1<<63 - 1) / int64(time.Second))

// Handle 返回可以挂载到宿主 HTTP Server 上的 Executor 路由。
//
// 返回的 handler 会使用完整请求路径匹配。例如 path 为 /xxl-job 时，
// 宿主应把 /xxl-job/ 前缀交给该 handler，而不是在转发前剥掉前缀。
func (e *Executor) Handle(path string) (handler http.Handler, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			handler = nil
			err = fmt.Errorf("invalid mount path %q: %v", path, recovered)
		}
	}()

	normalized, err := normalizeMountPath(path)
	if err != nil {
		return nil, err
	}

	base := normalized
	if base == "/" {
		base = ""
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+base+"/run", e.handleRun)
	mux.HandleFunc("POST "+base+"/kill", e.handleKill)
	mux.HandleFunc("POST "+base+"/log", e.handleLog)
	mux.HandleFunc("POST "+base+"/beat", e.handleBeat)
	mux.HandleFunc("POST "+base+"/idleBeat", e.handleIdleBeat)

	return e.recoverPanic(e.authenticate(mux)), nil
}

func normalizeMountPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || !strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("mount path must start with /")
	}
	if strings.ContainsAny(path, "?#") {
		return "", fmt.Errorf("mount path must not contain query or fragment")
	}
	if strings.ContainsAny(path, "{} \t\r\n") {
		return "", fmt.Errorf("mount path contains unsupported characters")
	}

	path = strings.TrimRight(path, "/")
	if path == "" {
		return "/", nil
	}
	if path != pathpkg.Clean(path) {
		return "", fmt.Errorf("mount path must be clean")
	}
	return path, nil
}

func (e *Executor) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e.config.AccessToken == "" && e.config.AllowUnauthenticated {
			next.ServeHTTP(w, r)
			return
		}

		actual := r.Header.Get(protocol.AccessTokenHeader)
		if subtle.ConstantTimeCompare([]byte(actual), []byte(e.config.AccessToken)) != 1 {
			e.logger.Warn(
				"reject request with invalid access token",
				slog.String("remoteAddress", r.RemoteAddr),
				slog.String("path", r.URL.Path),
			)
			writeJSON(w, http.StatusUnauthorized, protocol.Failure("invalid access token"))
			return
		}

		next.ServeHTTP(w, r)
	})
}

// recoverPanic 保护 SDK 注入点和协议处理逻辑。
//
// 任务函数本身由 Task.run 恢复；这里主要覆盖 LogHandler 等用户扩展，
// 确保一次异常请求不会穿透到宿主框架并导致连接异常。
func (e *Executor) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				e.logger.Error(
					"recovered panic while handling executor request",
					slog.String("path", r.URL.Path),
					slog.Any("panic", recovered),
					slog.String("stack", string(debug.Stack())),
				)
				writeJSON(w, http.StatusInternalServerError, protocol.Failure("internal server error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (e *Executor) handleRun(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	if !e.isRunning() {
		writeJSON(w, http.StatusOK, protocol.Failure("executor is not running"))
		return
	}

	body := http.MaxBytesReader(w, r.Body, e.config.MaxRequestBodySize)

	var param protocol.TriggerParam
	if err := decodeJSON(body, &param); err != nil {
		e.logger.Error("decode run request failed", slog.Any("error", err))
		writeJSON(w, http.StatusOK, protocol.Failure("invalid run request"))
		return
	}
	if param.JobID <= 0 {
		writeJSON(w, http.StatusOK, protocol.Failure("jobId is required"))
		return
	}
	if strings.TrimSpace(param.ExecutorHandler) == "" {
		writeJSON(w, http.StatusOK, protocol.Failure("executorHandler is required"))
		return
	}
	if param.ExecutorTimeout < 0 || param.ExecutorTimeout > maxExecutorTimeoutSeconds {
		writeJSON(w, http.StatusOK, protocol.Failure("executorTimeout is out of range"))
		return
	}

	strategy := protocol.BlockStrategy(param.ExecutorBlockStrategy)
	if strategy == "" {
		strategy = protocol.SerialExecution
	}
	if !strategy.Valid() {
		writeJSON(w, http.StatusOK, protocol.Failure("unsupported executor block strategy"))
		return
	}

	fn, exists := e.findTask(param.ExecutorHandler)
	if !exists {
		e.logger.Error(
			"executor handler is not registered",
			slog.Int64("jobID", param.JobID),
			slog.String("executorHandler", param.ExecutorHandler),
		)
		writeJSON(w, http.StatusOK, protocol.Failure("executor handler is not registered"))
		return
	}

	task := e.newTask(param, fn)
	admission := e.runs.admit(task, strategy, e.config.SerialQueueCapacity)
	for _, previous := range admission.cancelBefore {
		e.cancelTask(previous, "task was cancelled by COVER_EARLY")
	}

	switch admission.kind {
	case admissionStarted:
		e.launchTask(task)
	case admissionQueued:
		// 串行任务已经进入队列，/run 仍然立即返回成功。
	case admissionRejected:
		task.claimCanceledCompletion()
		writeJSON(w, http.StatusOK, protocol.Failure(admission.reason))
		return
	}

	e.logger.Info(
		"task accepted",
		slog.Int64("jobID", task.ID),
		slog.Uint64("executionID", task.ExecutionID),
		slog.Int64("logID", task.Param.LogID),
		slog.String("executorHandler", task.Name),
		slog.String("blockStrategy", string(strategy)),
	)
	writeJSON(w, http.StatusOK, protocol.Success(""))
}

func (e *Executor) handleKill(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	if !e.isRunning() {
		writeJSON(w, http.StatusOK, protocol.Failure("executor is not running"))
		return
	}

	body := http.MaxBytesReader(w, r.Body, e.config.MaxRequestBodySize)

	var param protocol.KillParam
	if err := decodeJSON(body, &param); err != nil {
		e.logger.Error("decode kill request failed", slog.Any("error", err))
		writeJSON(w, http.StatusOK, protocol.Failure("invalid kill request"))
		return
	}
	if param.JobID <= 0 {
		writeJSON(w, http.StatusOK, protocol.Failure("jobId is required"))
		return
	}

	tasks := e.runs.cancelByJob(param.JobID)
	for _, task := range tasks {
		e.cancelTask(task, "task was cancelled by xxl-job admin")
	}

	e.logger.Info(
		"kill request handled",
		slog.Int64("jobID", param.JobID),
		slog.Int("cancelledExecutions", len(tasks)),
	)
	writeJSON(w, http.StatusOK, protocol.Success(""))
}

func (e *Executor) handleLog(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	body := http.MaxBytesReader(w, r.Body, e.config.MaxRequestBodySize)

	var param protocol.LogParam
	if err := decodeJSON(body, &param); err != nil {
		e.logger.Error("decode log request failed", slog.Any("error", err))
		writeJSON(w, http.StatusOK, requestErrorLogHandler(err))
		return
	}

	writeJSON(w, http.StatusOK, e.logHandler(param))
}

func (e *Executor) handleBeat(w http.ResponseWriter, _ *http.Request) {
	if !e.isRunning() {
		writeJSON(w, http.StatusOK, protocol.Failure("executor is not running"))
		return
	}
	writeJSON(w, http.StatusOK, protocol.Success(""))
}

func (e *Executor) handleIdleBeat(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	if !e.isRunning() {
		writeJSON(w, http.StatusOK, protocol.Failure("executor is not running"))
		return
	}

	body := http.MaxBytesReader(w, r.Body, e.config.MaxRequestBodySize)

	var param protocol.IdleBeatParam
	if err := decodeJSON(body, &param); err != nil {
		e.logger.Error("decode idle beat request failed", slog.Any("error", err))
		writeJSON(w, http.StatusOK, protocol.Failure("invalid idle beat request"))
		return
	}
	if param.JobID <= 0 {
		writeJSON(w, http.StatusOK, protocol.Failure("jobId is required"))
		return
	}

	if e.runs.isBusy(param.JobID) {
		writeJSON(w, http.StatusOK, protocol.Failure("task is running"))
		return
	}
	writeJSON(w, http.StatusOK, protocol.Success(""))
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
