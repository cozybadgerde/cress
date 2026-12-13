package preview

import (
	"slices"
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

func TestShownWarnings(t *testing.T) {
	shown := shownWarnings{}
	if fresh := shown.add([]string{"a", "b", "a"}); !slices.Equal(fresh, []string{"a", "b"}) {
		t.Fatalf("first add = %q, want [a b]", fresh)
	}
	if fresh := shown.add([]string{"b", "c"}); !slices.Equal(fresh, []string{"c"}) {
		t.Fatalf("second add = %q, want [c]", fresh)
	}
	if resolved := shown.keep([]string{"c", "d"}); resolved != 2 {
		t.Fatalf("keep resolved %d warnings, want 2", resolved)
	}
	if fresh := shown.add([]string{"a", "c"}); !slices.Equal(fresh, []string{"a"}) {
		t.Fatalf("add after keep = %q, want [a]", fresh)
	}
	if resolved := shown.keep(nil); resolved != 2 {
		t.Fatalf("keep(nil) resolved %d warnings, want 2", resolved)
	}
}
