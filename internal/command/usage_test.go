package command

import "testing"

func TestClosestName(t *testing.T) {
	names := []string{"init", "build", "preview"}
	tests := []struct {
		name, provided, want string
	}{
		{"missing middle letter", "bild", "build"},
		{"missing last letter", "previe", "preview"},
		{"extra letter", "initt", "init"},
		{"exact name", "build", "build"},
		{"unrelated", "deploy", ""},
		{"too short to guess", "b", ""},
		{"empty", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := closestName(names, tc.provided); got != tc.want {
				t.Fatalf("closestName(%q) = %q, want %q", tc.provided, got, tc.want)
			}
		})
	}
}
