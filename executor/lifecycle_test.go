package executor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

func TestExecutorStartAndStopRegistrationLifecycle(t *testing.T) {
	t.Parallel()

	var (
		registerCalls atomic.Int64
		removeCalls   atomic.Int64
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := r.Header.Get(protocol.AccessTokenHeader); token != "test-token" {
			t.Errorf("access token = %q, want test-token", token)
		}

		switch r.URL.Path {
		case "/api/registry":
			registerCalls.Add(1)
		case "/api/registryRemove":
			removeCalls.Add(1)
		default:
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(protocol.Success(""))
	}))
	defer server.Close()

	exec := newTestExecutor(t, testConfig(server.URL))
	if err := exec.Start(); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	if err := exec.Start(); err != ErrAlreadyStarted {
		t.Fatalf("second Start error = %v, want ErrAlreadyStarted", err)
	}

	waitForCondition(t, 2*time.Second, func() bool {
		return registerCalls.Load() > 0
	})

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := exec.Stop(stopCtx); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
	if removeCalls.Load() != 1 {
		t.Fatalf("registry remove calls = %d, want 1", removeCalls.Load())
	}

	afterStop := registerCalls.Load()
	time.Sleep(50 * time.Millisecond)
	if got := registerCalls.Load(); got != afterStop {
		t.Fatalf("registry continued after Stop: before=%d after=%d", afterStop, got)
	}
	if err := exec.Stop(stopCtx); err != nil {
		t.Fatalf("second Stop returned error: %v", err)
	}
	if err := exec.Start(); err != ErrExecutorStopped {
		t.Fatalf("Start after Stop error = %v, want ErrExecutorStopped", err)
	}
}

func waitForCondition(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}
