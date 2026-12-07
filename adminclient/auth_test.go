package adminclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientAutomaticallyLogsInAndExplicitLogoutSticks(t *testing.T) {
	t.Parallel()

	var startCalls atomic.Int64
	server := newMockAdminServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobinfo/start" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		startCalls.Add(1)
		writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
	})

	client := newTestAdminClient(t, server.URL)
	if err := client.StartJob(t.Context(), 10); err != nil {
		t.Fatalf("StartJob returned error: %v", err)
	}
	if err := client.Logout(t.Context()); err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}

	err := client.StartJob(t.Context(), 10)
	if !errors.Is(err, ErrLoggedOut) {
		t.Fatalf("StartJob after Logout error = %v, want ErrLoggedOut", err)
	}
	if startCalls.Load() != 1 {
		t.Fatalf("start calls = %d, want 1", startCalls.Load())
	}

	if err := client.Login(t.Context()); err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	if err := client.StartJob(t.Context(), 10); err != nil {
		t.Fatalf("StartJob after Login returned error: %v", err)
	}
	if startCalls.Load() != 2 {
		t.Fatalf("start calls = %d, want 2", startCalls.Load())
	}
}

func TestClientReloginOnLoginRedirect(t *testing.T) {
	t.Parallel()

	var loginCalls atomic.Int64
	var startCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			loginCalls.Add(1)
			http.SetCookie(w, &http.Cookie{
				Name:  "XXL_JOB_LOGIN_IDENTITY",
				Value: "authenticated",
				Path:  "/",
			})
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
		case "/jobinfo/start":
			startCalls.Add(1)
			if startCalls.Load() == 1 {
				w.Header().Set("Location", "/toLogin")
				w.WriteHeader(http.StatusFound)
				return
			}
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := newTestAdminClient(t, server.URL)
	if err := client.StartJob(t.Context(), 11); err != nil {
		t.Fatalf("StartJob returned error: %v", err)
	}
	if loginCalls.Load() != 2 {
		t.Fatalf("login calls = %d, want 2", loginCalls.Load())
	}
	if startCalls.Load() != 2 {
		t.Fatalf("start calls = %d, want 2", startCalls.Load())
	}
}

func TestConcurrentRequestsOnlyLoginOnce(t *testing.T) {
	t.Parallel()

	var loginCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			loginCalls.Add(1)
			time.Sleep(20 * time.Millisecond)
			http.SetCookie(w, &http.Cookie{
				Name:  "XXL_JOB_LOGIN_IDENTITY",
				Value: "authenticated",
				Path:  "/",
			})
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
		case "/jobinfo/start":
			cookie, err := r.Cookie("XXL_JOB_LOGIN_IDENTITY")
			if err != nil || cookie.Value != "authenticated" {
				t.Errorf("start request did not include login cookie")
			}
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := newTestAdminClient(t, server.URL)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(jobID int) {
			defer wg.Done()
			errs <- client.StartJob(t.Context(), jobID)
		}(i + 1)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("StartJob returned error: %v", err)
		}
	}
	if loginCalls.Load() != 1 {
		t.Fatalf("login calls = %d, want 1", loginCalls.Load())
	}
}

func TestLogoutFailureStillClearsLocalSession(t *testing.T) {
	t.Parallel()

	server := newMockAdminServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
	})
	client := newTestAdminClient(
		t,
		server.URL,
		WithHTTPTransport(failPathTransport{
			base: server.Client().Transport,
			path: "/logout",
		}),
	)

	if err := client.StartJob(t.Context(), 1); err != nil {
		t.Fatalf("StartJob returned error: %v", err)
	}
	if err := client.Logout(t.Context()); err == nil {
		t.Fatal("Logout unexpectedly succeeded")
	}

	err := client.StartJob(t.Context(), 1)
	if !errors.Is(err, ErrLoggedOut) {
		t.Fatalf("StartJob after failed Logout error = %v, want ErrLoggedOut", err)
	}
}
