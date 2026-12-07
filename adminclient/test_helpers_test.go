package adminclient

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func testAdminConfig(serverURL string) Config {
	return Config{
		BaseURL:             serverURL,
		Username:            "service-account",
		Password:            "secret",
		HTTPTimeout:         2 * time.Second,
		Location:            time.FixedZone("CST", 8*60*60),
		MaxPageSize:         100,
		MaxGetJobScan:       1000,
		MaxResponseBodySize: 4 << 20,
	}
}

func testAdminLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestAdminClient(t *testing.T, serverURL string, opts ...Option) *Client {
	t.Helper()

	return newTestAdminClientWithConfig(t, testAdminConfig(serverURL), opts...)
}

func newTestAdminClientWithConfig(t *testing.T, cfg Config, opts ...Option) *Client {
	t.Helper()

	options := append([]Option{WithLogger(testAdminLogger())}, opts...)
	client, err := New(cfg, options...)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return client
}

func newMockAdminServer(
	t *testing.T,
	route http.HandlerFunc,
) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse login form: %v", err)
			}
			if r.Form.Get("userName") != "service-account" || r.Form.Get("password") != "secret" {
				writeTestJSON(w, http.StatusOK, map[string]any{"code": 500, "msg": "bad login"})
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:  "XXL_JOB_LOGIN_IDENTITY",
				Value: "authenticated",
				Path:  "/",
			})
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
			return
		case "/logout":
			http.SetCookie(w, &http.Cookie{
				Name:   "XXL_JOB_LOGIN_IDENTITY",
				Value:  "",
				Path:   "/",
				MaxAge: -1,
			})
			writeTestJSON(w, http.StatusOK, map[string]any{"code": 200})
			return
		}

		cookie, err := r.Cookie("XXL_JOB_LOGIN_IDENTITY")
		if err != nil || cookie.Value != "authenticated" {
			w.Header().Set("Location", "/toLogin")
			w.WriteHeader(http.StatusFound)
			return
		}
		route(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

func writeTestJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
