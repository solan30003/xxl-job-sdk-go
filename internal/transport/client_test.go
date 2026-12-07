package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

type panicDoer struct{}

func (panicDoer) Do(*http.Request) (*http.Response, error) {
	panic("client panic")
}

func TestClientPostJSONSendsAccessTokenAndDecodesResponse(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/xxl-job-admin/api/registry" {
			t.Errorf("unexpected request path: %s", r.URL.Path)
		}
		if token := r.Header.Get(protocol.AccessTokenHeader); token != "secret-token" {
			t.Errorf("access token = %q, want secret-token", token)
		}

		var body protocol.RegistryParam
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if body.RegistryKey != "orders" {
			t.Errorf("registryKey = %q, want orders", body.RegistryKey)
		}

		_ = json.NewEncoder(w).Encode(protocol.Success(""))
	}))
	defer server.Close()

	client, err := NewClient(
		[]string{server.URL + "/xxl-job-admin/"},
		"secret-token",
		server.Client().Timeout,
		server.Client(),
	)
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	var response protocol.Return[string]
	err = client.PostJSON(context.Background(), "/api/registry", protocol.RegistryParam{
		RegistryGroup: protocol.RegistryGroup,
		RegistryKey:   "orders",
		RegistryValue: "http://127.0.0.1:10010/xxl-job",
	}, &response)
	if err != nil {
		t.Fatalf("PostJSON returned error: %v", err)
	}
	if response.Code != protocol.SuccessCode {
		t.Fatalf("response code = %d, want %d", response.Code, protocol.SuccessCode)
	}
}

func TestClientPostJSONRejectsNonSuccessHTTPStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "denied", http.StatusUnauthorized)
	}))
	defer server.Close()

	client, err := NewClient([]string{server.URL}, "", 0, server.Client())
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	err = client.PostJSON(context.Background(), "/api/callback", struct{}{}, nil)
	if err == nil {
		t.Fatal("PostJSON unexpectedly succeeded for HTTP 401")
	}
}

func TestClientDoesNotFollowRedirectWithAccessToken(t *testing.T) {
	t.Parallel()

	var redirectedCalls atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirectedCalls.Add(1)
		_ = json.NewEncoder(w).Encode(protocol.Success(""))
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/api/callback", http.StatusFound)
	}))
	defer redirector.Close()

	client, err := NewClient([]string{redirector.URL}, "secret-token", time.Second, nil)
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	err = client.PostJSON(context.Background(), "/api/callback", struct{}{}, nil)
	if err == nil {
		t.Fatal("PostJSON unexpectedly followed redirect")
	}
	if redirectedCalls.Load() != 0 {
		t.Fatalf("redirect target was called %d times, want 0", redirectedCalls.Load())
	}
}

func TestClientRecoversInjectedHTTPClientPanic(t *testing.T) {
	t.Parallel()

	client, err := NewClient([]string{"https://example.com"}, "", time.Second, panicDoer{})
	if err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}

	err = client.PostJSON(context.Background(), "/api/registry", struct{}{}, nil)
	if err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("PostJSON error = %v, want recovered panic", err)
	}
}
