package executor

import (
	"log/slog"
	"net/http"
)

// HTTPClient 抽象 Executor 到 Admin 的 HTTP 调用。
//
// 宿主应用可以通过 WithHTTPClient 注入带连接池、代理或链路追踪的客户端。
// 注入客户端后，其超时、TLS、重定向和响应大小策略由调用方负责；默认客户端
// 不跟随重定向，避免 AccessToken 被转发到未配置的主机。
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

type options struct {
	logger     *slog.Logger
	httpClient HTTPClient
	logHandler LogHandler
}

// Option 用于注入测试替身和宿主应用基础设施，不承载业务配置。
type Option func(*options)

// WithLogger 设置 Executor 内部结构化日志器。
func WithLogger(logger *slog.Logger) Option {
	return func(o *options) {
		if logger != nil {
			o.logger = logger
		}
	}
}

// WithHTTPClient 设置 Executor 调 Admin 使用的 HTTP 客户端。
func WithHTTPClient(client HTTPClient) Option {
	return func(o *options) {
		o.httpClient = client
	}
}

// WithLogHandler 设置 Admin 查询任务日志时使用的处理器。
func WithLogHandler(handler LogHandler) Option {
	return func(o *options) {
		if handler != nil {
			o.logHandler = handler
		}
	}
}
