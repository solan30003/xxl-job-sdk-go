package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

func TestRegistryLogsOnlyOnStateTransitions(t *testing.T) {
	var failRegistry atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/registry":
			if failRegistry.Load() {
				_ = json.NewEncoder(w).Encode(protocol.Failure("registry unavailable"))
				return
			}
			_ = json.NewEncoder(w).Encode(protocol.Success(""))
		case "/api/registryRemove":
			_ = json.NewEncoder(w).Encode(protocol.Success(""))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	exec := newTestExecutor(t, testConfig(server.URL), WithLogger(logger))

	failRegistry.Store(true)
	exec.register(context.Background())
	if !strings.Contains(logs.String(), "register executor failed") {
		t.Fatalf("initial registration failure was not logged: %s", logs.String())
	}

	logs.Reset()
	exec.register(context.Background())
	if logs.Len() != 0 {
		t.Fatalf("repeated initial failure should not log repeatedly: %s", logs.String())
	}

	failRegistry.Store(false)
	logs.Reset()
	exec.register(context.Background())
	if !strings.Contains(logs.String(), "executor registered") {
		t.Fatalf("registration recovery was not logged: %s", logs.String())
	}

	logs.Reset()
	exec.register(context.Background())
	if logs.Len() != 0 {
		t.Fatalf("successful heartbeat should not log repeatedly: %s", logs.String())
	}

	failRegistry.Store(true)
	logs.Reset()
	exec.register(context.Background())
	if !strings.Contains(logs.String(), "register executor failed") {
		t.Fatalf("online registration failure was not logged: %s", logs.String())
	}

	logs.Reset()
	exec.register(context.Background())
	if logs.Len() != 0 {
		t.Fatalf("repeated online failure should not log repeatedly: %s", logs.String())
	}

	failRegistry.Store(false)
	logs.Reset()
	exec.register(context.Background())
	if !strings.Contains(logs.String(), "executor registered") {
		t.Fatalf("second registration recovery was not logged: %s", logs.String())
	}

	logs.Reset()
	if err := exec.registryRemove(context.Background()); err != nil {
		t.Fatalf("registryRemove returned error: %v", err)
	}
	if !strings.Contains(logs.String(), "executor registry removed") {
		t.Fatalf("registry removal was not logged: %s", logs.String())
	}
}
