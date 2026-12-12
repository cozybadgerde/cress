package content_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/content"
)

func fileErrors(count int) content.FileErrors {
	var errs content.FileErrors
	for index := range count {
		source := fmt.Sprintf("content/%02d.md", index)
		errs = append(errs, content.FileError{Source: source, Err: errors.New(source + ": invalid")})
	}
	return errs
}

func TestFileErrorsMessage(t *testing.T) {
	tests := []struct {
		name         string
		count, lines int
		first, last  string
	}{
		{"one error keeps its message", 1, 1, "content/00.md: invalid", "content/00.md: invalid"},
		{"several errors get a count", 3, 4, "3 content files have errors", "content/02.md: invalid"},
		{"limit lists every error", 20, 21, "20 content files have errors", "content/19.md: invalid"},
		{"over the limit reports the rest", 22, 22, "22 content files have errors", "… and 2 more"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines := strings.Split(fileErrors(tc.count).Error(), "\n")
			if len(lines) != tc.lines || lines[0] != tc.first || lines[len(lines)-1] != tc.last {
				t.Fatalf("message lines = %q", lines)
			}
		})
	}
}
