package command

import (
	"strings"
	"testing"
)

func TestReadThemeInstallConfirmation(t *testing.T) {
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
			got, err := readThemeInstallConfirmation(strings.NewReader(test.in), &output, "/site/themes/demo", true)
			if err != nil || got != test.want {
				t.Fatalf("confirmation=%v error=%v; want %v", got, err, test.want)
			}
			if !strings.Contains(output.String(), "Replace existing theme at /site/themes/demo? [y/N]: ") {
				t.Fatalf("prompt = %q", output.String())
			}
		})
	}
}

func TestReadThemeInstallConfirmationReportsIOFailures(t *testing.T) {
	if _, err := readThemeInstallConfirmation(strings.NewReader(""), errorWriter{}, "/site/themes/demo", false); err == nil {
		t.Fatal("prompt write failure was ignored")
	}
	var output strings.Builder
	if _, err := readThemeInstallConfirmation(strings.NewReader(""), &output, "/site/themes/demo", false); err == nil {
		t.Fatal("confirmation read failure was ignored")
	}
}
