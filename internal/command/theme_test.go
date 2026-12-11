package command

import (
	"strings"
	"testing"
)

func TestReadThemeOverwriteConfirmation(t *testing.T) {
	for _, test := range []struct {
		name string
		in   string
		want bool
	}{
		{name: "yes", in: "y\n", want: true},
		{name: "case insensitive yes", in: " YES \n", want: true},
		{name: "no", in: "n\n"},
		{name: "empty answer", in: "\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output strings.Builder
			got, err := readThemeOverwriteConfirmation(strings.NewReader(test.in), &output, "demo")
			if err != nil || got != test.want {
				t.Fatalf("confirmation=%v error=%v; want %v", got, err, test.want)
			}
			if !strings.Contains(output.String(), "Replace existing theme demo? [y/N]: ") {
				t.Fatalf("prompt = %q", output.String())
			}
		})
	}
}

func TestReadThemeOverwriteConfirmationReportsIOFailures(t *testing.T) {
	if _, err := readThemeOverwriteConfirmation(strings.NewReader(""), errorWriter{}, "demo"); err == nil {
		t.Fatal("prompt write failure was ignored")
	}
	var output strings.Builder
	if _, err := readThemeOverwriteConfirmation(strings.NewReader(""), &output, "demo"); err == nil {
		t.Fatal("confirmation read failure was ignored")
	}
}
