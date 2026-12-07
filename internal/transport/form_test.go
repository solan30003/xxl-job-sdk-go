package transport

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type panicRoundTripper struct{}

func (panicRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	panic("round trip panic")
}

func TestFormClientRecoversRoundTripperPanic(t *testing.T) {
	t.Parallel()

	client := NewFormClient(
		"https://example.com/xxl-job-admin",
		NewCookieStore(),
		time.Second,
		1<<20,
		panicRoundTripper{},
	)
	_, err := client.PostForm(context.Background(), "/login", url.Values{})
	if err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("PostForm error = %v, want recovered panic", err)
	}
}

func TestCookieStoreClear(t *testing.T) {
	t.Parallel()

	store := NewCookieStore()
	target, err := url.Parse("https://example.com/xxl-job-admin")
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	store.SetCookies(target, []*http.Cookie{{
		Name:  "XXL_JOB_LOGIN_IDENTITY",
		Value: "value",
		Path:  "/",
	}})
	if len(store.Cookies(target)) != 1 {
		t.Fatal("cookie was not stored")
	}
	store.Clear()
	if len(store.Cookies(target)) != 0 {
		t.Fatal("cookie was not cleared")
	}
}
