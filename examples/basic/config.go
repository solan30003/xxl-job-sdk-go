package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/solan30003/xxl-job-sdk-go/executor"
)

// applicationConfig 是示例宿主应用自己的配置，不属于 SDK 的配置发现逻辑。
type applicationConfig struct {
	ListenAddress string          `json:"listenAddress"`
	MountPath     string          `json:"mountPath"`
	Executor      executor.Config `json:"executor"`
}

// loadApplicationConfig 从显式文件路径读取配置，并允许环境变量覆盖 Token。
//
// 实际项目也可以使用 YAML、配置中心或 Secret Manager。这个示例刻意只使用
// 标准库 JSON，避免把某一种配置格式强加给 SDK 使用者。
func loadApplicationConfig() (applicationConfig, error) {
	path := os.Getenv("XXL_JOB_CONFIG_FILE")
	if path == "" {
		path = "config.local.json"
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return applicationConfig{}, fmt.Errorf("read config %s: %w", path, err)
	}

	var cfg applicationConfig
	if err := json.Unmarshal(content, &cfg); err != nil {
		return applicationConfig{}, fmt.Errorf("decode config %s: %w", path, err)
	}

	if token := os.Getenv("XXL_JOB_ACCESS_TOKEN"); token != "" {
		cfg.Executor.AccessToken = token
	}
	return cfg, nil
}
