package adminclient

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestPageJobsEncodesFilterAndNormalizesTime(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobinfo/pageList" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		expected := map[string]string{
			"start":           "0",
			"length":          "20",
			"jobGroup":        "12",
			"triggerStatus":   "-1",
			"jobDesc":         "demo",
			"executorHandler": "demo.run",
			"author":          "owner",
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
				"id":                     7,
				"jobGroup":               12,
				"jobDesc":                "demo",
				"author":                 "owner",
				"scheduleType":           "CRON",
				"scheduleConf":           "0 0 * * * ?",
				"executorHandler":        "demo.run",
				"executorRouteStrategy":  "FIRST",
				"executorBlockStrategy":  "SERIAL_EXECUTION",
				"glueType":               "BEAN",
				"triggerStatus":          1,
				"addTime":                "2026-12-07 10:00:00",
				"updateTime":             "2026-12-07 10:01:00",
				"glueUpdatetime":         "2026-12-07 10:02:00",
				"executorTimeout":        0,
				"executorFailRetryCount": 0,
			}},
		})
	})

	client := newTestAdminClient(t, server.URL)
	page, err := client.PageJobs(
		t.Context(),
		PageRequest{Start: 0, Length: 20},
		JobFilter{
			JobGroup:        12,
			TriggerStatus:   JobTriggerStatusFilterAll,
			JobDesc:         "demo",
			ExecutorHandler: "demo.run",
			Author:          "owner",
		},
	)
	if err != nil {
		t.Fatalf("PageJobs returned error: %v", err)
	}
	if len(page.Data) != 1 || page.Data[0].ID != 7 {
		t.Fatalf("unexpected page: %+v", page)
	}
	want := time.Date(2026, 12, 7, 10, 0, 0, 0, client.config.Location)
	if !page.Data[0].AddTime.Equal(want) {
		t.Fatalf("AddTime = %s, want %s", page.Data[0].AddTime.Time, want)
	}
}

func TestCreateJobDefaultsAndReturnsID(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobinfo/add" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		expected := map[string]string{
			"jobGroup":               "12",
			"jobDesc":                "demo",
			"author":                 "owner",
			"scheduleType":           "CRON",
			"scheduleConf":           "0 0 * * * ?",
			"misfireStrategy":        "DO_NOTHING",
			"executorRouteStrategy":  "FIRST",
			"executorHandler":        "demo.run",
			"executorBlockStrategy":  "SERIAL_EXECUTION",
			"executorTimeout":        "0",
			"executorFailRetryCount": "0",
			"glueType":               "BEAN",
		}
		for key, want := range expected {
			if got := r.Form.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		writeTestJSON(w, http.StatusOK, map[string]any{"code": 200, "content": "42"})
	})

	client := newTestAdminClient(t, server.URL)
	jobID, err := client.CreateJob(t.Context(), CreateJobRequest{
		JobGroup:              12,
		JobDesc:               "demo",
		Author:                "owner",
		ScheduleType:          ScheduleTypeCron,
		ScheduleConf:          "0 0 * * * ?",
		ExecutorHandler:       "demo.run",
		ExecutorParam:         `{"orderID":1}`,
		ExecutorTimeout:       0,
		ExecutorRouteStrategy: "",
	})
	if err != nil {
		t.Fatalf("CreateJob returned error: %v", err)
	}
	if jobID != 42 {
		t.Fatalf("jobID = %d, want 42", jobID)
	}
}

func TestCreateJobInvalidIDReturnsOutcomeUnknown(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{"code": 200, "content": "not-a-number"})
	})

	client := newTestAdminClient(t, server.URL)
	_, err := client.CreateJob(t.Context(), CreateJobRequest{
		JobGroup:        12,
		JobDesc:         "demo",
		Author:          "owner",
		ScheduleType:    ScheduleTypeNone,
		ExecutorHandler: "demo.run",
	})
	if !errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("CreateJob error = %v, want ErrOutcomeUnknown", err)
	}
}

func TestPageJobsRejectsLengthOverConfiguredLimit(t *testing.T) {
	t.Parallel()

	cfg := testAdminConfig("https://example.com/xxl-job-admin")
	cfg.MaxPageSize = 10
	client, err := New(cfg, WithLogger(testAdminLogger()))
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	_, err = client.PageJobs(
		t.Context(),
		PageRequest{Start: 0, Length: 11},
		JobFilter{JobGroup: 1},
	)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("PageJobs error = %v, want ErrInvalidArgument", err)
	}
}

func TestDeleteJobRequiresMatchingJobDesc(t *testing.T) {
	t.Parallel()

	var removeCalls atomic.Int64
	currentDesc := "production job"
	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobinfo/pageList":
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			writeTestJSON(w, http.StatusOK, map[string]any{
				"recordsTotal":    1,
				"recordsFiltered": 1,
				"data": []map[string]any{{
					"id":       8,
					"jobGroup": 12,
					"jobDesc":  currentDesc,
				}},
			})
		case "/jobinfo/remove":
			removeCalls.Add(1)
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
		default:
			http.NotFound(w, r)
		}
	})

	client := newTestAdminClient(t, server.URL)
	err := client.DeleteJob(t.Context(), DeleteJobRequest{
		JobGroup:       12,
		JobID:          8,
		ConfirmJobDesc: "wrong",
	})
	if !errors.Is(err, ErrConfirmationMismatch) {
		t.Fatalf("DeleteJob error = %v, want ErrConfirmationMismatch", err)
	}
	if removeCalls.Load() != 0 {
		t.Fatalf("remove calls = %d, want 0", removeCalls.Load())
	}

	if err := client.DeleteJob(t.Context(), DeleteJobRequest{
		JobGroup:       12,
		JobID:          8,
		ConfirmJobDesc: currentDesc,
	}); err != nil {
		t.Fatalf("DeleteJob returned error: %v", err)
	}
	if removeCalls.Load() != 1 {
		t.Fatalf("remove calls = %d, want 1", removeCalls.Load())
	}
}

func TestUpdateJobVerifiesGroupAndEncodesFullForm(t *testing.T) {
	t.Parallel()

	var updateCalls atomic.Int64
	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobinfo/pageList":
			writeTestJSON(w, http.StatusOK, map[string]any{
				"recordsTotal":    1,
				"recordsFiltered": 1,
				"data": []map[string]any{{
					"id":       8,
					"jobGroup": 12,
					"jobDesc":  "demo",
				}},
			})
		case "/jobinfo/update":
			updateCalls.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			if got := r.Form.Get("id"); got != "8" {
				t.Errorf("id = %q, want 8", got)
			}
			if got := r.Form.Get("jobGroup"); got != "12" {
				t.Errorf("jobGroup = %q, want 12", got)
			}
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
		default:
			http.NotFound(w, r)
		}
	})

	client := newTestAdminClient(t, server.URL)
	err := client.UpdateJob(t.Context(), UpdateJobRequest{
		ID:              8,
		JobGroup:        12,
		JobDesc:         "demo",
		Author:          "owner",
		ScheduleType:    ScheduleTypeCron,
		ScheduleConf:    "0 0 * * * ?",
		ExecutorHandler: "demo.run",
	})
	if err != nil {
		t.Fatalf("UpdateJob returned error: %v", err)
	}
	if updateCalls.Load() != 1 {
		t.Fatalf("update calls = %d, want 1", updateCalls.Load())
	}
}

func TestTriggerJobEncodesExecutorParamAndAddressList(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobinfo/trigger" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		if got := r.Form.Get("id"); got != "9" {
			t.Errorf("id = %q, want 9", got)
		}
		if got := r.Form.Get("executorParam"); got != `{"orderID":1}` {
			t.Errorf("executorParam = %q", got)
		}
		if got := r.Form.Get("addressList"); got != "http://a,http://b" {
			t.Errorf("addressList = %q", got)
		}
		writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
	})

	client := newTestAdminClient(t, server.URL)
	if err := client.TriggerJob(t.Context(), TriggerJobRequest{
		JobID:         9,
		ExecutorParam: `{"orderID":1}`,
		AddressList:   []string{"http://a", "http://b"},
	}); err != nil {
		t.Fatalf("TriggerJob returned error: %v", err)
	}
}

func TestGetJobPaginationAndScanLimit(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		start, _ := strconv.Atoi(r.Form.Get("start"))
		id := start + 1
		writeTestJSON(w, http.StatusOK, map[string]any{
			"recordsTotal":    3,
			"recordsFiltered": 3,
			"data": []map[string]any{{
				"id":       id,
				"jobGroup": 12,
				"jobDesc":  fmt.Sprintf("job-%d", id),
			}},
		})
	})

	cfg := testAdminConfig(server.URL)
	cfg.MaxPageSize = 1
	cfg.MaxGetJobScan = 2
	client := newTestAdminClientWithConfig(t, cfg)

	job, err := client.GetJob(t.Context(), 12, 2)
	if err != nil {
		t.Fatalf("GetJob returned error: %v", err)
	}
	if job.ID != 2 {
		t.Fatalf("job ID = %d, want 2", job.ID)
	}

	_, err = client.GetJob(t.Context(), 12, 3)
	if !errors.Is(err, ErrScanLimitExceeded) {
		t.Fatalf("GetJob error = %v, want ErrScanLimitExceeded", err)
	}
}

func TestNextTriggerTimesUsesConfiguredLocation(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobinfo/nextTriggerTime" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		writeTestJSON(w, http.StatusOK, map[string]any{
			"code":    200,
			"content": []string{"2026-12-07 10:00:00", "2026-12-07 11:00:00"},
		})
	})

	client := newTestAdminClient(t, server.URL)
	times, err := client.NextTriggerTimes(t.Context(), ScheduleTypeCron, "0 0 * * * ?")
	if err != nil {
		t.Fatalf("NextTriggerTimes returned error: %v", err)
	}
	if len(times) != 2 || times[0].Location() != client.config.Location {
		t.Fatalf("unexpected times: %+v", times)
	}
}

type failPathTransport struct {
	base http.RoundTripper
	path string
}

func (t failPathTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Path == t.path {
		return nil, errors.New("connection reset")
	}
	return t.base.RoundTrip(request)
}

func TestWriteTransportFailureReturnsOutcomeUnknown(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
	})
	client := newTestAdminClient(
		t,
		server.URL,
		WithHTTPTransport(failPathTransport{
			base: server.Client().Transport,
			path: "/jobinfo/start",
		}),
	)

	err := client.StartJob(t.Context(), 1)
	if !errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("StartJob error = %v, want ErrOutcomeUnknown", err)
	}
}
