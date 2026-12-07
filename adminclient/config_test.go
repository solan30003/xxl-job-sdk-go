package adminclient

import (
	"errors"
	"testing"
	"time"
)

func TestConfigRequiresCredentials(t *testing.T) {
	t.Parallel()

	cfg := testAdminConfig("https://example.com/xxl-job-admin")
	cfg.Username = ""

	_, err := New(cfg)
	if !errors.Is(err, ErrAuthNotConfigured) {
		t.Fatalf("New error = %v, want ErrAuthNotConfigured", err)
	}
}

func TestConfigAllowsHTTPForInternalSystems(t *testing.T) {
	t.Parallel()

	cfg := testAdminConfig("http://example.com/xxl-job-admin")

	if _, err := New(cfg, WithLogger(testAdminLogger())); err != nil {
		t.Fatalf("New returned error for internal HTTP URL: %v", err)
	}
}

func TestConfigDefaults(t *testing.T) {
	t.Parallel()

	cfg := Config{
		BaseURL:  "https://example.com/xxl-job-admin",
		Username: "service-account",
		Password: "secret",
	}
	client, err := New(cfg, WithLogger(testAdminLogger()))
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if client.config.HTTPTimeout != 10*time.Second {
		t.Fatalf("HTTPTimeout = %s", client.config.HTTPTimeout)
	}
	if client.config.Location != time.Local {
		t.Fatalf("Location = %v, want time.Local", client.config.Location)
	}
	if client.config.MaxPageSize != 100 ||
		client.config.MaxGetJobScan != 10000 ||
		client.config.MaxResponseBodySize != 4<<20 {
		t.Fatalf("unexpected defaults: %+v", client.config)
	}
}
