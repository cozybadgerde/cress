package preview

import (
	"testing"
	"time"
)

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		name    string
		elapsed time.Duration
		want    string
	}{
		{"zero", 0, "0 ms"},
		{"milliseconds", 84*time.Millisecond + 400*time.Microsecond, "84 ms"},
		{"rounds up to one second", 999*time.Millisecond + 600*time.Microsecond, "1.0 s"},
		{"seconds", 2340 * time.Millisecond, "2.3 s"},
		{"minutes stay in seconds", 75 * time.Second, "75.0 s"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatDuration(tc.elapsed); got != tc.want {
				t.Fatalf("formatDuration(%v) = %q, want %q", tc.elapsed, got, tc.want)
			}
		})
	}
}
