package executor

import (
	"fmt"
	"strings"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/internal/transport"
)

const (
	defaultRegistryInterval    = 20 * time.Second
	defaultHTTPTimeout         = 10 * time.Second
	defaultCallbackAttempts    = 3
	defaultRetryBackoff        = 500 * time.Millisecond
	defaultSerialQueueCapacity = 64
	defaultMaxRequestBodySize  = 1 << 20
	defaultShutdownTimeout     = 30 * time.Second
)

// Config 是 Executor 启动所需的完整业务配置。
//
// SDK 不负责发现配置文件。宿主应用可以从 JSON、YAML、环境变量或配置中心
// 读取这些字段，再通过该结构显式传入。AccessToken 会同时用于入站校验和
// Executor 调 Admin 的鉴权头。
type Config struct {
	// AdminURLs 是 XXL-JOB Admin 集群地址，允许包含上下文路径。
	AdminURLs []string `json:"adminURLs"`
	// ExecutorURL 是 Admin 可以访问到的当前 Executor 完整基础地址。
	ExecutorURL string `json:"executorURL"`
	// RegistryKey 是执行器分组名称，通常对应一组相同业务能力实例。
	RegistryKey string `json:"registryKey"`
	// AccessToken 必须与 Admin 的 xxl.job.accessToken 完全一致。
	AccessToken string `json:"accessToken"`

	// AllowUnauthenticated 仅用于明确允许空 Token 的内部环境。
	//
	// 当 AccessToken 非空时，即使该字段为 true，Executor 仍会校验 Token。
	AllowUnauthenticated bool `json:"allowUnauthenticated"`

	// 以下字段为零时使用 SDK 的安全默认值，负值会被拒绝。
	RegistryInterval    time.Duration `json:"registryInterval"`
	HTTPTimeout         time.Duration `json:"httpTimeout"`
	CallbackAttempts    int           `json:"callbackAttempts"`
	CallbackRetryDelay  time.Duration `json:"callbackRetryDelay"`
	SerialQueueCapacity int           `json:"serialQueueCapacity"`
	MaxRequestBodySize  int64         `json:"maxRequestBodySize"`
	ShutdownTimeout     time.Duration `json:"shutdownTimeout"`
}

// normalize 校验配置并填充安全的生产默认值。
func (c Config) normalize() (Config, error) {
	if len(c.AdminURLs) == 0 {
		return Config{}, fmt.Errorf("adminURLs must contain at least one address")
	}

	normalizedAdmins := make([]string, 0, len(c.AdminURLs))
	for _, rawURL := range c.AdminURLs {
		normalized, err := transport.NormalizeBaseURL(rawURL)
		if err != nil {
			return Config{}, fmt.Errorf("invalid admin url: %w", err)
		}
		normalizedAdmins = append(normalizedAdmins, normalized)
	}
	c.AdminURLs = normalizedAdmins

	executorURL, err := transport.NormalizeBaseURL(c.ExecutorURL)
	if err != nil {
		return Config{}, fmt.Errorf("invalid executor url: %w", err)
	}
	c.ExecutorURL = executorURL

	c.RegistryKey = strings.TrimSpace(c.RegistryKey)
	if c.RegistryKey == "" {
		return Config{}, fmt.Errorf("registryKey is required")
	}

	c.AccessToken = strings.TrimSpace(c.AccessToken)
	if c.AccessToken == "" && !c.AllowUnauthenticated {
		return Config{}, fmt.Errorf("accessToken is required unless allowUnauthenticated is true")
	}
	if strings.ContainsAny(c.AccessToken, "\r\n") {
		return Config{}, fmt.Errorf("accessToken must not contain line breaks")
	}

	if c.RegistryInterval < 0 {
		return Config{}, fmt.Errorf("registryInterval must not be negative")
	}
	if c.RegistryInterval == 0 {
		c.RegistryInterval = defaultRegistryInterval
	}
	if c.HTTPTimeout < 0 {
		return Config{}, fmt.Errorf("httpTimeout must not be negative")
	}
	if c.HTTPTimeout == 0 {
		c.HTTPTimeout = defaultHTTPTimeout
	}
	if c.CallbackAttempts < 0 {
		return Config{}, fmt.Errorf("callbackAttempts must not be negative")
	}
	if c.CallbackAttempts == 0 {
		c.CallbackAttempts = defaultCallbackAttempts
	}
	if c.CallbackRetryDelay < 0 {
		return Config{}, fmt.Errorf("callbackRetryDelay must not be negative")
	}
	if c.CallbackRetryDelay == 0 {
		c.CallbackRetryDelay = defaultRetryBackoff
	}
	if c.SerialQueueCapacity < 0 {
		return Config{}, fmt.Errorf("serialQueueCapacity must not be negative")
	}
	if c.SerialQueueCapacity == 0 {
		c.SerialQueueCapacity = defaultSerialQueueCapacity
	}
	if c.MaxRequestBodySize < 0 {
		return Config{}, fmt.Errorf("maxRequestBodySize must not be negative")
	}
	if c.MaxRequestBodySize == 0 {
		c.MaxRequestBodySize = defaultMaxRequestBodySize
	}
	if c.ShutdownTimeout < 0 {
		return Config{}, fmt.Errorf("shutdownTimeout must not be negative")
	}
	if c.ShutdownTimeout == 0 {
		c.ShutdownTimeout = defaultShutdownTimeout
	}

	return c, nil
}
