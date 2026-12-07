package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

func TestExecutorRunAndCallback(t *testing.T) {
	t.Parallel()

	callbackCh := make(chan protocol.HandleCallbackParam, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := r.Header.Get(protocol.AccessTokenHeader); token != "test-token" {
			t.Errorf("access token = %q, want test-token", token)
		}

		switch r.URL.Path {
		case "/api/registry", "/api/registryRemove":
			_ = json.NewEncoder(w).Encode(protocol.Success(""))
		case "/api/callback":
			var callbacks protocol.CallbackParamList
			if err := json.NewDecoder(r.Body).Decode(&callbacks); err != nil {
				t.Errorf("decode callback: %v", err)
				http.Error(w, "bad callback", http.StatusBadRequest)
				return
			}
			if len(callbacks) == 1 {
				callbackCh <- callbacks[0]
			}
			_ = json.NewEncoder(w).Encode(protocol.Success(""))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	exec := newTestExecutor(t, testConfig(server.URL))
	if err := exec.RegisterTask("demo", func(_ context.Context, _ *Task) error {
		return nil
	}); err != nil {
		t.Fatalf("RegisterTask returned error: %v", err)
	}
	if err := exec.Start(); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := exec.Stop(ctx); err != nil {
			t.Errorf("Stop returned error: %v", err)
		}
	}()

	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	body := `{
		"jobId": 100,
		"executorHandler": "demo",
		"executorBlockStrategy": "DISCARD_LATER",
		"logId": 200,
		"logDateTime": 123456
	}`
	request := httptest.NewRequest(http.MethodPost, "/xxl-job/run", strings.NewReader(body))
	request.Header.Set(protocol.AccessTokenHeader, "test-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	var runResult protocol.Return[string]
	if err := json.NewDecoder(response.Body).Decode(&runResult); err != nil {
		t.Fatalf("decode run response: %v", err)
	}
	if runResult.Code != protocol.SuccessCode {
		t.Fatalf("run result = %+v", runResult)
	}

	select {
	case callback := <-callbackCh:
		if callback.LogID != 200 {
			t.Fatalf("callback logID = %d, want 200", callback.LogID)
		}
		if callback.HandleCode != protocol.SuccessCode {
			t.Fatalf("callback code = %d, want success", callback.HandleCode)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("callback was not received")
	}
}

func TestExecutorKillCancelsActiveAndQueuedTasksWithCallbacks(t *testing.T) {
	t.Parallel()

	callbackCh := make(chan protocol.HandleCallbackParam, 2)
	server := testAdminServer(callbackCh)
	defer server.Close()

	exec := newTestExecutor(t, testConfig(server.URL))
	startedCh := make(chan struct{}, 1)
	if err := exec.RegisterTask("blocking", func(ctx context.Context, _ *Task) error {
		startedCh <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatalf("RegisterTask returned error: %v", err)
	}
	if err := exec.Start(); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	defer stopExecutorForTest(t, exec)

	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	postRunForTest(t, handler, 300, 301)
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("first task did not start")
	}

	postRunForTest(t, handler, 300, 302)
	postJSONForTest(t, handler, "/xxl-job/kill", `{"jobId":300}`)

	callbacks := collectCallbacks(t, callbackCh, 2)
	for logID, callback := range callbacks {
		if callback.HandleCode != protocol.FailureCode {
			t.Fatalf("callback logID=%d code=%d, want failure", logID, callback.HandleCode)
		}
	}
	if _, exists := callbacks[301]; !exists {
		t.Fatal("active task did not callback")
	}
	if _, exists := callbacks[302]; !exists {
		t.Fatal("queued task did not callback")
	}
}

func TestExecutorStopPublishesCallbacksForQueuedTasks(t *testing.T) {
	t.Parallel()

	callbackCh := make(chan protocol.HandleCallbackParam, 2)
	server := testAdminServer(callbackCh)
	defer server.Close()

	exec := newTestExecutor(t, testConfig(server.URL))
	startedCh := make(chan struct{}, 1)
	if err := exec.RegisterTask("blocking", func(ctx context.Context, _ *Task) error {
		startedCh <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatalf("RegisterTask returned error: %v", err)
	}
	if err := exec.Start(); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	postRunForTest(t, handler, 400, 401)
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("first task did not start")
	}
	postRunForTest(t, handler, 400, 402)

	stopExecutorForTest(t, exec)
	callbacks := collectCallbacks(t, callbackCh, 2)
	if len(callbacks) != 2 {
		t.Fatalf("received %d callbacks, want 2", len(callbacks))
	}
	for logID, callback := range callbacks {
		if callback.HandleCode != protocol.FailureCode {
			t.Fatalf("callback logID=%d code=%d, want failure", logID, callback.HandleCode)
		}
	}
}

func TestExecutorCoverEarlyCancelsQueuedTasksAndRunsReplacement(t *testing.T) {
	t.Parallel()

	callbackCh := make(chan protocol.HandleCallbackParam, 3)
	server := testAdminServer(callbackCh)
	defer server.Close()

	exec := newTestExecutor(t, testConfig(server.URL))
	startedCh := make(chan struct{}, 1)
	if err := exec.RegisterTask("strategy", func(ctx context.Context, task *Task) error {
		if task.Param.LogID == 503 {
			return nil
		}
		startedCh <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatalf("RegisterTask returned error: %v", err)
	}
	if err := exec.Start(); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	defer stopExecutorForTest(t, exec)

	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	postRunWithStrategyForTest(t, handler, "strategy", 500, 501, "SERIAL_EXECUTION")
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("first task did not start")
	}
	postRunWithStrategyForTest(t, handler, "strategy", 500, 502, "SERIAL_EXECUTION")
	postRunWithStrategyForTest(t, handler, "strategy", 500, 503, "COVER_EARLY")

	callbacks := collectCallbacks(t, callbackCh, 3)
	if callbacks[501].HandleCode != protocol.FailureCode {
		t.Fatalf("old active callback = %+v", callbacks[501])
	}
	if callbacks[502].HandleCode != protocol.FailureCode {
		t.Fatalf("queued callback = %+v", callbacks[502])
	}
	if callbacks[503].HandleCode != protocol.SuccessCode {
		t.Fatalf("replacement callback = %+v", callbacks[503])
	}
}

func testAdminServer(callbackCh chan<- protocol.HandleCallbackParam) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := r.Header.Get(protocol.AccessTokenHeader); token != "test-token" {
			http.Error(w, "invalid access token", http.StatusUnauthorized)
			return
		}

		switch r.URL.Path {
		case "/api/registry", "/api/registryRemove":
			_ = json.NewEncoder(w).Encode(protocol.Success(""))
		case "/api/callback":
			var callbacks protocol.CallbackParamList
			if err := json.NewDecoder(r.Body).Decode(&callbacks); err != nil {
				http.Error(w, "bad callback", http.StatusBadRequest)
				return
			}
			for _, callback := range callbacks {
				callbackCh <- callback
			}
			_ = json.NewEncoder(w).Encode(protocol.Success(""))
		default:
			http.NotFound(w, r)
		}
	}))
}

func postRunForTest(t *testing.T, handler http.Handler, jobID, logID int64) {
	t.Helper()
	postRunWithStrategyForTest(t, handler, "blocking", jobID, logID, "SERIAL_EXECUTION")
}

func postRunWithStrategyForTest(
	t *testing.T,
	handler http.Handler,
	executorHandler string,
	jobID int64,
	logID int64,
	strategy string,
) {
	t.Helper()

	body := fmt.Sprintf(`{
		"jobId": %d,
		"executorHandler": %q,
		"executorBlockStrategy": %q,
		"logId": %d,
		"logDateTime": 123456
	}`, jobID, executorHandler, strategy, logID)
	result := postJSONForTest(t, handler, "/xxl-job/run", body)
	if result.Code != protocol.SuccessCode {
		t.Fatalf("run logID=%d result = %+v", logID, result)
	}
}

func postJSONForTest(t *testing.T, handler http.Handler, path, body string) protocol.Return[string] {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set(protocol.AccessTokenHeader, "test-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	var result protocol.Return[string]
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode response for %s: %v", path, err)
	}
	return result
}

func collectCallbacks(
	t *testing.T,
	callbackCh <-chan protocol.HandleCallbackParam,
	count int,
) map[int64]protocol.HandleCallbackParam {
	t.Helper()

	result := make(map[int64]protocol.HandleCallbackParam, count)
	deadline := time.After(2 * time.Second)
	for len(result) < count {
		select {
		case callback := <-callbackCh:
			result[callback.LogID] = callback
		case <-deadline:
			t.Fatalf("received %d callbacks, want %d", len(result), count)
		}
	}
	return result
}

func stopExecutorForTest(t *testing.T, exec *Executor) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := exec.Stop(ctx); err != nil {
		t.Errorf("Stop returned error: %v", err)
	}
}
