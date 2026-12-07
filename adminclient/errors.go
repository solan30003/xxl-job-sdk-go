package adminclient

import (
	"errors"
	"fmt"
)

var (
	// ErrUnauthorized 表示登录失败或 HTTP 403。
	ErrUnauthorized = errors.New("xxl-job admin unauthorized")
	// ErrLoggedOut 表示调用方已经显式退出。
	ErrLoggedOut = errors.New("xxl-job admin client is logged out")
	// ErrAuthNotConfigured 表示缺少登录凭据。
	ErrAuthNotConfigured = errors.New("xxl-job admin credentials are not configured")
	// ErrJobNotFound 表示按 JobGroup 和 JobID 未找到 Job。
	ErrJobNotFound = errors.New("xxl-job job not found")
	// ErrNoRunningExecution 表示没有可终止的运行日志。
	ErrNoRunningExecution = errors.New("xxl-job has no running execution")
	// ErrInvalidResponse 表示 Admin 响应不符合预期契约。
	ErrInvalidResponse = errors.New("invalid xxl-job admin response")
	// ErrScanLimitExceeded 表示 GetJob 扫描超过配置上限。
	ErrScanLimitExceeded = errors.New("xxl-job job scan limit exceeded")
	// ErrOutcomeUnknown 表示写请求可能已经被 Admin 执行。
	ErrOutcomeUnknown = errors.New("xxl-job admin write outcome is unknown")
	// ErrUnsupportedGlueType 表示首期不支持非 BEAN 写入。
	ErrUnsupportedGlueType = errors.New("only BEAN jobs are supported")
	// ErrConfirmationMismatch 表示删除确认的 JobDesc 不匹配。
	ErrConfirmationMismatch = errors.New("xxl-job delete confirmation mismatch")
	// ErrInvalidArgument 表示本地参数校验失败。
	ErrInvalidArgument = errors.New("invalid xxl-job admin client argument")
	// ErrSessionExpired 表示重新登录后仍然被重定向到登录页。
	ErrSessionExpired = errors.New("xxl-job admin session expired")
)

// APIError 是 Admin 返回的可解析业务错误。
type APIError struct {
	Operation  string
	HTTPStatus int
	Code       int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf(
		"xxl-job admin %s failed: httpStatus=%d code=%d msg=%s",
		e.Operation,
		e.HTTPStatus,
		e.Code,
		e.Message,
	)
}
