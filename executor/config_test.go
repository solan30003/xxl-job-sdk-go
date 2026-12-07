package executor

import (
	"strings"
	"testing"
)

func TestNewRequiresAccessTokenByDefault(t *testing.T) {
	t.Parallel()

	cfg := testConfig("https://example.com/xxl-job-admin")
	cfg.AccessToken = ""

	if _, err := New(cfg, WithLogger(testLogger())); err == nil {
		t.Fatal("New unexpectedly accepted an empty access token")
	}
}

func TestNewAllowsExplicitUnauthenticatedMode(t *testing.T) {
	t.Parallel()

	cfg := testConfig("https://example.com/xxl-job-admin")
	cfg.AccessToken = ""
	cfg.AllowUnauthenticated = true

	if _, err := New(cfg, WithLogger(testLogger())); err != nil {
		t.Fatalf("New returned error: %v", err)
	}
}

func TestNewNormalizesURLsAndDefaults(t *testing.T) {
	t.Parallel()

	cfg := testConfig("https://example.com/xxl-job-admin/")
	cfg.ExecutorURL = "https://agent.example.com/xxl-job/"
	cfg.RegistryInterval = 0
	cfg.HTTPTimeout = 0
	cfg.CallbackAttempts = 0
	cfg.CallbackRetryDelay = 0
	cfg.SerialQueueCapacity = 0
	cfg.MaxRequestBodySize = 0
	cfg.ShutdownTimeout = 0

	exec := newTestExecutor(t, cfg)
	if got := exec.config.AdminURLs[0]; got != "https://example.com/xxl-job-admin" {
		t.Fatalf("admin URL = %q", got)
	}
	if got := exec.config.ExecutorURL; got != "https://agent.example.com/xxl-job" {
		t.Fatalf("executor URL = %q", got)
	}
	if exec.config.RegistryInterval <= 0 ||
		exec.config.HTTPTimeout <= 0 ||
		exec.config.CallbackAttempts <= 0 ||
		exec.config.CallbackRetryDelay <= 0 ||
		exec.config.SerialQueueCapacity <= 0 ||
		exec.config.MaxRequestBodySize <= 0 ||
		exec.config.ShutdownTimeout <= 0 {
		t.Fatalf("defaults were not populated: %+v", exec.config)
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{
			name: "no admin urls",
			mutate: func(cfg *Config) {
				cfg.AdminURLs = nil
			},
			want: "adminURLs",
		},
		{
			name: "invalid executor url",
			mutate: func(cfg *Config) {
				cfg.ExecutorURL = "not-a-url"
			},
			want: "executor url",
		},
		{
			name: "empty registry key",
			mutate: func(cfg *Config) {
				cfg.RegistryKey = " "
			},
			want: "registryKey",
		},
		{
			name: "negative registry interval",
			mutate: func(cfg *Config) {
				cfg.RegistryInterval = -1
			},
			want: "registryInterval",
		},
		{
			name: "negative shutdown timeout",
			mutate: func(cfg *Config) {
				cfg.ShutdownTimeout = -1
			},
			want: "shutdownTimeout",
		},
		{
			name: "access token with line break",
			mutate: func(cfg *Config) {
				cfg.AccessToken = "token\nvalue"
			},
			want: "line breaks",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := testConfig("https://example.com/xxl-job-admin")
			test.mutate(&cfg)
			_, err := New(cfg, WithLogger(testLogger()))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("New error = %v, want substring %q", err, test.want)
			}
		})
	}
}
