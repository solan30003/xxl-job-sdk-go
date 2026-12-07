package adminclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var flexibleTimeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04:05.000",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04:05.000",
	"2006-01-02T15:04:05-0700",
	"2006-01-02T15:04:05.000-0700",
}

// FlexibleTime 兼容 Java Date 的数字、ISO8601 和无时区字符串。
type FlexibleTime struct {
	time.Time
	raw string
}

// UnmarshalJSON 实现多格式时间解码。
func (t *FlexibleTime) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) || bytes.Equal(data, []byte(`""`)) {
		t.Time = time.Time{}
		t.raw = ""
		return nil
	}

	var millis int64
	if err := json.Unmarshal(data, &millis); err == nil {
		t.Time = time.UnixMilli(millis)
		t.raw = ""
		return nil
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("%w: invalid time value %s", ErrInvalidResponse, data)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		t.Time = time.Time{}
		t.raw = ""
		return nil
	}

	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		t.Time = parsed
		t.raw = ""
		return nil
	}
	if len(value) <= 20 {
		if millis, err := strconv.ParseInt(value, 10, 64); err == nil {
			t.Time = time.UnixMilli(millis)
			t.raw = ""
			return nil
		}
	}

	t.Time = time.Time{}
	t.raw = value
	return nil
}

// MarshalJSON 输出 RFC3339Nano 或 null。
func (t FlexibleTime) MarshalJSON() ([]byte, error) {
	if t.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(t.Time)
}

func (t *FlexibleTime) normalize(location *time.Location) error {
	if t.raw == "" {
		return nil
	}
	for _, layout := range flexibleTimeLayouts {
		if parsed, err := time.ParseInLocation(layout, t.raw, location); err == nil {
			t.Time = parsed
			t.raw = ""
			return nil
		}
	}
	return fmt.Errorf("%w: unsupported time %q", ErrInvalidResponse, t.raw)
}
