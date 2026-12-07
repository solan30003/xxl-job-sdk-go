package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadApplicationConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.local.json")
	content := []byte(`{
		"baseURL": "https://example.com/xxl-job-admin",
		"username": "file-user",
		"password": "file-password",
		"httpTimeout": "5s",
		"location": "Asia/Shanghai",
		"jobGroupID": 12
	}`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("XXL_JOB_ADMIN_CONFIG_FILE", path)
	t.Setenv("XXL_JOB_ADMIN_USERNAME", "environment-user")
	t.Setenv("XXL_JOB_ADMIN_PASSWORD", "environment-password")

	cfg, err := loadApplicationConfig()
	if err != nil {
		t.Fatalf("loadApplicationConfig returned error: %v", err)
	}
	if cfg.Admin.Username != "environment-user" ||
		cfg.Admin.Password != "environment-password" {
		t.Fatalf("credentials were not overridden: %+v", cfg.Admin)
	}
	if cfg.Admin.HTTPTimeout != 5*time.Second {
		t.Fatalf("HTTPTimeout = %s", cfg.Admin.HTTPTimeout)
	}
	if cfg.JobGroupID != 12 {
		t.Fatalf("JobGroupID = %d", cfg.JobGroupID)
	}
}
