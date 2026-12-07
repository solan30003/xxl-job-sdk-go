package executor

import (
	"io"
	"log/slog"
	"testing"
	"time"
)

func testConfig(adminURL string) Config {
	return Config{
		AdminURLs:           []string{adminURL},
		ExecutorURL:         "http://127.0.0.1:10010/xxl-job",
		RegistryKey:         "test-executor",
		AccessToken:         "test-token",
		RegistryInterval:    10 * time.Millisecond,
		HTTPTimeout:         250 * time.Millisecond,
		CallbackAttempts:    1,
		CallbackRetryDelay:  time.Millisecond,
		SerialQueueCapacity: 8,
		MaxRequestBodySize:  1 << 20,
		ShutdownTimeout:     2 * time.Second,
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestExecutor(t *testing.T, cfg Config, opts ...Option) *Executor {
	t.Helper()

	options := append([]Option{WithLogger(testLogger())}, opts...)
	exec, err := New(cfg, options...)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	t.Cleanup(func() {
		exec.registryCancel()
		exec.taskCancel()
	})
	return exec
}
