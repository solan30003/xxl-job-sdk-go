package transport

import "testing"

func TestNormalizeBaseURL(t *testing.T) {
	t.Parallel()

	got, err := NormalizeBaseURL("https://example.com/xxl-job-admin/")
	if err != nil {
		t.Fatalf("NormalizeBaseURL returned error: %v", err)
	}
	const want = "https://example.com/xxl-job-admin"
	if got != want {
		t.Fatalf("NormalizeBaseURL() = %q, want %q", got, want)
	}
}

func TestNormalizeBaseURLRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	tests := []string{
		"",
		"127.0.0.1:8080",
		"http://:8080",
		"ftp://example.com",
		"https://example.com/path?token=1",
		"https://user:password@example.com/path",
		"https://example.com/xxl-job/../admin",
	}
	for _, input := range tests {
		input := input
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			if _, err := NormalizeBaseURL(input); err == nil {
				t.Fatalf("NormalizeBaseURL(%q) unexpectedly succeeded", input)
			}
		})
	}
}

func TestJoinAction(t *testing.T) {
	t.Parallel()

	got, err := JoinAction("https://example.com/xxl-job-admin", "/api/registry")
	if err != nil {
		t.Fatalf("JoinAction returned error: %v", err)
	}
	const want = "https://example.com/xxl-job-admin/api/registry"
	if got != want {
		t.Fatalf("JoinAction() = %q, want %q", got, want)
	}
}
