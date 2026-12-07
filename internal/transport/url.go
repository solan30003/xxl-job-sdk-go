package transport

import (
	"fmt"
	"net/url"
	pathpkg "path"
	"strings"
)

// NormalizeBaseURL 校验并规范化 Admin 或 Executor 的基础 URL。
//
// 返回值保留 path，去除末尾斜杠、查询参数和 fragment。Admin 地址允许
// 带上下文路径，例如 https://example.com/xxl-job-admin。
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("url is empty")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse url %q: %w", raw, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("url %q must use http or https", raw)
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return "", fmt.Errorf("url %q must include a host", raw)
	}
	if parsed.User != nil {
		return "", fmt.Errorf("url %q must not include user information", raw)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("url %q must not include query or fragment", raw)
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")
	if parsed.Path != "" {
		cleaned := pathpkg.Clean(parsed.Path)
		if cleaned != parsed.Path {
			return "", fmt.Errorf("url %q contains a non-clean path", raw)
		}
	}
	return parsed.String(), nil
}

// JoinAction 将 Admin API action 安全地拼接到基础 URL。
func JoinAction(baseURL, action string) (string, error) {
	if !strings.HasPrefix(action, "/") {
		action = "/" + action
	}

	base, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}
	base.Path = strings.TrimRight(base.Path, "/") + action
	base.RawPath = ""
	return base.String(), nil
}
