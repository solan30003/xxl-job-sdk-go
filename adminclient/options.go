package adminclient

import (
	"log/slog"
	"net/http"
)

type options struct {
	transport http.RoundTripper
	logger    *slog.Logger
}

// Option 注入传输和日志基础设施。
type Option func(*options)

// WithHTTPTransport 注入底层 RoundTripper。
//
// 不允许替换整个 http.Client，因为会话 Cookie、重定向和超时必须由 SDK
// 统一管理。
func WithHTTPTransport(roundTripper http.RoundTripper) Option {
	return func(o *options) {
		o.transport = roundTripper
	}
}

// WithLogger 设置结构化日志器。
func WithLogger(logger *slog.Logger) Option {
	return func(o *options) {
		if logger != nil {
			o.logger = logger
		}
	}
}
