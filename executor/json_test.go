package executor

import (
	"strings"
	"testing"
)

func TestDecodeJSONRejectsMultipleValues(t *testing.T) {
	t.Parallel()

	var value map[string]any
	err := decodeJSON(strings.NewReader(`{"jobId":1} {"jobId":2}`), &value)
	if err == nil {
		t.Fatal("decodeJSON unexpectedly accepted multiple JSON values")
	}
}

func TestDecodeJSONAcceptsTrailingWhitespace(t *testing.T) {
	t.Parallel()

	var value map[string]any
	if err := decodeJSON(strings.NewReader("{\"jobId\":1}\n\t "), &value); err != nil {
		t.Fatalf("decodeJSON returned error: %v", err)
	}
}
