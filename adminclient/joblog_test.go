package adminclient

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestPageJobLogsEncodesFilterTimeAndZeroValueStatus(t *testing.T) {
	t.Parallel()

	from := time.Date(2026, 12, 7, 0, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	to := from.Add(24 * time.Hour)

	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/joblog/pageList" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		expected := map[string]string{
			"start":      "0",
			"length":     "10",
			"jobGroup":   "12",
			"jobId":      "7",
			"logStatus":  "-1",
			"filterTime": "2026-12-07 00:00:00 - 2026-12-08 00:00:00",
		}
		for key, want := range expected {
			if got := r.Form.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		writeTestJSON(w, http.StatusOK, map[string]any{
			"recordsTotal":    1,
			"recordsFiltered": 1,
			"data": []map[string]any{{
				"id":            99,
				"jobGroup":      12,
				"jobId":         7,
				"triggerTime":   "2026-12-07 10:00:00",
				"triggerCode":   200,
				"handleCode":    200,
				"handleTime":    "2026-12-07 10:00:01",
				"alarmStatus":   0,
				"executorParam": "{}",
			}},
		})
	})

	client := newTestAdminClient(t, server.URL)
	page, err := client.PageJobLogs(
		t.Context(),
		PageRequest{Start: 0, Length: 10},
		JobLogFilter{
			JobGroup:        12,
			JobID:           7,
			Status:          JobLogStatusFilterAll,
			TriggerTimeFrom: &from,
			TriggerTimeTo:   &to,
		},
	)
	if err != nil {
		t.Fatalf("PageJobLogs returned error: %v", err)
	}
	if len(page.Data) != 1 || page.Data[0].ID != 99 {
		t.Fatalf("unexpected page: %+v", page)
	}
}

func TestPageJobLogsDetectsReturnTErrorEnvelope(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{
			"code": 500,
			"msg":  "permission denied",
		})
	})

	client := newTestAdminClient(t, server.URL)
	_, err := client.PageJobLogs(
		t.Context(),
		PageRequest{Start: 0, Length: 10},
		JobLogFilter{JobGroup: 12, JobID: 7},
	)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 500 {
		t.Fatalf("PageJobLogs error = %v, want APIError code 500", err)
	}
}

func TestCancelRunningJobUsesLatestRunningLog(t *testing.T) {
	t.Parallel()

	var killCalls atomic.Int64
	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/joblog/pageList":
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			if got := r.Form.Get("logStatus"); got != "3" {
				t.Errorf("logStatus = %q, want 3", got)
			}
			if got := r.Form.Get("jobGroup"); got != "12" {
				t.Errorf("jobGroup = %q, want 12", got)
			}
			writeTestJSON(w, http.StatusOK, map[string]any{
				"recordsTotal":    1,
				"recordsFiltered": 1,
				"data": []map[string]any{{
					"id":       123,
					"jobGroup": 12,
					"jobId":    7,
				}},
			})
		case "/joblog/logKill":
			killCalls.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			if got := r.Form.Get("id"); got != "123" {
				t.Errorf("kill id = %q, want 123", got)
			}
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
		default:
			http.NotFound(w, r)
		}
	})

	client := newTestAdminClient(t, server.URL)
	if err := client.CancelRunningJob(t.Context(), CancelRunningJobRequest{
		JobGroup: 12,
		JobID:    7,
	}); err != nil {
		t.Fatalf("CancelRunningJob returned error: %v", err)
	}
	if killCalls.Load() != 1 {
		t.Fatalf("kill calls = %d, want 1", killCalls.Load())
	}
}

func TestCancelRunningJobReturnsNoRunningExecution(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{
			"recordsTotal":    0,
			"recordsFiltered": 0,
			"data":            []any{},
		})
	})

	client := newTestAdminClient(t, server.URL)
	err := client.CancelRunningJob(t.Context(), CancelRunningJobRequest{
		JobGroup: 12,
		JobID:    7,
	})
	if !errors.Is(err, ErrNoRunningExecution) {
		t.Fatalf("CancelRunningJob error = %v, want ErrNoRunningExecution", err)
	}
}

func TestGetJobLogContentSupportsJacksonEndField(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/joblog/logDetailCat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		writeTestJSON(w, http.StatusOK, map[string]any{
			"code": 200,
			"content": map[string]any{
				"fromLineNum": 1,
				"toLineNum":   2,
				"logContent":  "line",
				"end":         true,
			},
		})
	})

	client := newTestAdminClient(t, server.URL)
	content, err := client.GetJobLogContent(t.Context(), 99, 0)
	if err != nil {
		t.Fatalf("GetJobLogContent returned error: %v", err)
	}
	if !content.IsEnd || content.LogContent != "line" {
		t.Fatalf("unexpected content: %+v", content)
	}
}

func TestJobLogContentSupportsIsEndFallback(t *testing.T) {
	t.Parallel()

	var content JobLogContent
	if err := json.Unmarshal(
		[]byte(`{"fromLineNum":1,"toLineNum":2,"logContent":"line","isEnd":true}`),
		&content,
	); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !content.IsEnd {
		t.Fatalf("IsEnd = false, want true")
	}
}
