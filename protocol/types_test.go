package protocol

import (
	"encoding/json"
	"testing"
)

func TestProtocolJSONFieldNames(t *testing.T) {
	t.Parallel()

	payload, err := json.Marshal(HandleCallbackParam{
		LogID:       11,
		LogDateTime: 22,
		HandleCode:  SuccessCode,
	})
	if err != nil {
		t.Fatalf("marshal callback: %v", err)
	}

	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatalf("unmarshal callback: %v", err)
	}
	if _, exists := fields["logDateTim"]; !exists {
		t.Fatalf("callback payload does not contain XXL-JOB logDateTim field: %s", payload)
	}
}
