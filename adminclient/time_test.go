package adminclient

import (
	"encoding/json"
	"testing"
	"time"
)

func TestFlexibleTimeFormats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want time.Time
	}{
		{
			name: "rfc3339",
			raw:  `"2026-12-07T10:20:30+08:00"`,
			want: time.Date(2026, 12, 7, 10, 20, 30, 0, time.FixedZone("CST", 8*60*60)),
		},
		{
			name: "unix millis",
			raw:  `1765064430000`,
			want: time.UnixMilli(1765064430000),
		},
		{
			name: "no zone",
			raw:  `"2026-12-07 10:20:30"`,
			want: time.Date(2026, 12, 7, 10, 20, 30, 0, time.FixedZone("CST", 8*60*60)),
		},
	}

	location := time.FixedZone("CST", 8*60*60)
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var value FlexibleTime
			if err := json.Unmarshal([]byte(test.raw), &value); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if err := value.normalize(location); err != nil {
				t.Fatalf("normalize: %v", err)
			}
			if !value.Equal(test.want) {
				t.Fatalf("time = %s, want %s", value.Time, test.want)
			}
		})
	}
}
