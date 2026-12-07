package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadApplicationConfigUsesFileAndEnvironmentOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.local.json")
	content := []byte(`{
		"listenAddress": ":10010",
		"mountPath": "/xxl-job",
		"executor": {
			"adminURLs": ["http://127.0.0.1:8080/xxl-job-admin"],
			"executorURL": "http://127.0.0.1:10010/xxl-job",
			"registryKey": "example",
			"accessToken": "file-token"
		}
	}`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}

	t.Setenv("XXL_JOB_CONFIG_FILE", path)
	t.Setenv("XXL_JOB_ACCESS_TOKEN", "environment-token")

	cfg, err := loadApplicationConfig()
	if err != nil {
		t.Fatalf("loadApplicationConfig returned error: %v", err)
	}
	if cfg.Executor.AccessToken != "environment-token" {
		t.Fatalf("access token = %q, want environment override", cfg.Executor.AccessToken)
	}
	if cfg.MountPath != "/xxl-job" {
		t.Fatalf("mount path = %q, want /xxl-job", cfg.MountPath)
	}
}
