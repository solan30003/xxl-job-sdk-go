package executor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

func TestHandlerRejectsMissingTokenOnEveryEndpoint(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	paths := []string{
		"/xxl-job/run",
		"/xxl-job/kill",
		"/xxl-job/log",
		"/xxl-job/beat",
		"/xxl-job/idleBeat",
	}
	for _, path := range paths {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestHandlerAcceptsCorrectToken(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/xxl-job/log", strings.NewReader("{}"))
	request.Header.Set(protocol.AccessTokenHeader, "test-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var result protocol.Return[protocol.LogResult]
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Code != protocol.SuccessCode {
		t.Fatalf("result code = %d, want %d", result.Code, protocol.SuccessCode)
	}
}

func TestHandlerRejectsWrongToken(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/xxl-job/log", strings.NewReader("{}"))
	request.Header.Set(protocol.AccessTokenHeader, "wrong-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestHandlerAllowsExplicitUnauthenticatedMode(t *testing.T) {
	t.Parallel()

	cfg := testConfig("https://example.com/xxl-job-admin")
	cfg.AccessToken = ""
	cfg.AllowUnauthenticated = true
	exec := newTestExecutor(t, cfg)

	handler, err := exec.Handle("/")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/log", strings.NewReader("{}"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
}

func TestHandlerRejectsInvalidMountPath(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	if _, err := exec.Handle("xxl-job"); err == nil {
		t.Fatal("Handle unexpectedly accepted a path without a leading slash")
	}
	if _, err := exec.Handle("/xxl{job"); err == nil {
		t.Fatal("Handle unexpectedly accepted an invalid ServeMux pattern")
	}
	if _, err := exec.Handle("/xxl-job/../admin"); err == nil {
		t.Fatal("Handle unexpectedly accepted a non-clean mount path")
	}
}

func TestHandlerRejectsRunBeforeStart(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(t, testConfig("https://example.com/xxl-job-admin"))
	if err := exec.RegisterTask("demo", func(_ context.Context, _ *Task) error {
		return nil
	}); err != nil {
		t.Fatalf("RegisterTask returned error: %v", err)
	}
	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	body := `{"jobId":1,"executorHandler":"demo"}`
	request := httptest.NewRequest(http.MethodPost, "/xxl-job/run", strings.NewReader(body))
	request.Header.Set(protocol.AccessTokenHeader, "test-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	var result protocol.Return[string]
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Code != protocol.FailureCode || !strings.Contains(result.Msg, "not running") {
		t.Fatalf("result = %+v", result)
	}
}

func TestHandlerRejectsInvalidExecutorTimeout(t *testing.T) {
	t.Parallel()

	callbackCh := make(chan protocol.HandleCallbackParam, 1)
	server := testAdminServer(callbackCh)
	defer server.Close()

	exec := newTestExecutor(t, testConfig(server.URL))
	if err := exec.RegisterTask("demo", func(context.Context, *Task) error {
		return nil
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

	body := `{
		"jobId": 1,
		"executorHandler": "demo",
		"executorBlockStrategy": "DISCARD_LATER",
		"executorTimeout": 9223372036854775807
	}`
	result := postJSONForTest(t, handler, "/xxl-job/run", body)
	if result.Code != protocol.FailureCode || !strings.Contains(result.Msg, "out of range") {
		t.Fatalf("result = %+v", result)
	}
}

func TestHandlerRecoversLogHandlerPanic(t *testing.T) {
	t.Parallel()

	exec := newTestExecutor(
		t,
		testConfig("https://example.com/xxl-job-admin"),
		WithLogHandler(func(protocol.LogParam) protocol.Return[protocol.LogResult] {
			panic("log handler panic")
		}),
	)
	handler, err := exec.Handle("/xxl-job")
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/xxl-job/log", strings.NewReader("{}"))
	request.Header.Set(protocol.AccessTokenHeader, "test-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	var result protocol.Return[string]
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Code != protocol.FailureCode {
		t.Fatalf("result code = %d, want failure", result.Code)
	}
}
