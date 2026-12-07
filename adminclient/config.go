package adminclient

import (
	"fmt"
	"strings"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/internal/transport"
)

const (
	defaultHTTPTimeout         = 10 * time.Second
	defaultMaxPageSize         = 100
	defaultMaxGetJobScan       = 10000
	defaultMaxResponseBodySize = 4 << 20
)

// Config 是 Admin 管理接口客户端配置。
type Config struct {
	BaseURL             string        `json:"baseURL"`
	Username            string        `json:"username"`
	Password            string        `json:"password"`
	HTTPTimeout         time.Duration `json:"-"`
	RememberLogin       bool          `json:"rememberLogin"`
	Location            *time.Location
	MaxPageSize         int   `json:"maxPageSize"`
	MaxGetJobScan       int   `json:"maxGetJobScan"`
	MaxResponseBodySize int64 `json:"maxResponseBodySize"`
}

func (c Config) normalize() (Config, error) {
	baseURL, err := transport.NormalizeBaseURL(c.BaseURL)
	if err != nil {
		return Config{}, fmt.Errorf("invalid admin baseURL: %w", err)
	}
	c.BaseURL = baseURL

	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return Config{}, fmt.Errorf("%w: username and password are required", ErrAuthNotConfigured)
	}
	if strings.ContainsAny(c.Password, "\r\n") {
		return Config{}, fmt.Errorf("password must not contain line breaks")
	}

	if c.HTTPTimeout < 0 {
		return Config{}, fmt.Errorf("HTTPTimeout must not be negative")
	}
	if c.HTTPTimeout == 0 {
		c.HTTPTimeout = defaultHTTPTimeout
	}
	if c.Location == nil {
		c.Location = time.Local
	}
	if c.MaxPageSize < 0 {
		return Config{}, fmt.Errorf("MaxPageSize must not be negative")
	}
	if c.MaxPageSize == 0 {
		c.MaxPageSize = defaultMaxPageSize
	}
	if c.MaxGetJobScan < 0 {
		return Config{}, fmt.Errorf("MaxGetJobScan must not be negative")
	}
	if c.MaxGetJobScan == 0 {
		c.MaxGetJobScan = defaultMaxGetJobScan
	}
	if c.MaxResponseBodySize < 0 {
		return Config{}, fmt.Errorf("MaxResponseBodySize must not be negative")
	}
	if c.MaxResponseBodySize == 0 {
		c.MaxResponseBodySize = defaultMaxResponseBodySize
	}

	return c, nil
}
