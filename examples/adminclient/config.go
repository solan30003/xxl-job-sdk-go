package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/adminclient"
)

type applicationConfig struct {
	Admin      adminclient.Config
	JobGroupID int
}

type fileConfig struct {
	BaseURL             string `json:"baseURL"`
	Username            string `json:"username"`
	Password            string `json:"password"`
	HTTPTimeout         string `json:"httpTimeout"`
	RememberLogin       bool   `json:"rememberLogin"`
	Location            string `json:"location"`
	MaxPageSize         int    `json:"maxPageSize"`
	MaxGetJobScan       int    `json:"maxGetJobScan"`
	MaxResponseBodySize int64  `json:"maxResponseBodySize"`
	JobGroupID          int    `json:"jobGroupID"`
}

func loadApplicationConfig() (applicationConfig, error) {
	path := os.Getenv("XXL_JOB_ADMIN_CONFIG_FILE")
	if path == "" {
		path = "config.local.json"
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return applicationConfig{}, fmt.Errorf("read admin config: %w", err)
	}

	var fileCfg fileConfig
	if err := json.Unmarshal(content, &fileCfg); err != nil {
		return applicationConfig{}, fmt.Errorf("decode admin config: %w", err)
	}
	if username := os.Getenv("XXL_JOB_ADMIN_USERNAME"); username != "" {
		fileCfg.Username = username
	}
	if password := os.Getenv("XXL_JOB_ADMIN_PASSWORD"); password != "" {
		fileCfg.Password = password
	}

	var timeout time.Duration
	if fileCfg.HTTPTimeout != "" {
		timeout, err = time.ParseDuration(fileCfg.HTTPTimeout)
		if err != nil {
			return applicationConfig{}, fmt.Errorf("parse httpTimeout: %w", err)
		}
	}

	location := time.Local
	if fileCfg.Location != "" {
		location, err = time.LoadLocation(fileCfg.Location)
		if err != nil {
			return applicationConfig{}, fmt.Errorf("load location: %w", err)
		}
	}

	return applicationConfig{
		Admin: adminclient.Config{
			BaseURL:             fileCfg.BaseURL,
			Username:            fileCfg.Username,
			Password:            fileCfg.Password,
			HTTPTimeout:         timeout,
			RememberLogin:       fileCfg.RememberLogin,
			Location:            location,
			MaxPageSize:         fileCfg.MaxPageSize,
			MaxGetJobScan:       fileCfg.MaxGetJobScan,
			MaxResponseBodySize: fileCfg.MaxResponseBodySize,
		},
		JobGroupID: fileCfg.JobGroupID,
	}, nil
}
