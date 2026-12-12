package console

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestPrinterPlain(t *testing.T) {
	tests := []struct {
		name  string
		print func(*Printer) error
		want  string
	}{
		{"error", func(p *Printer) error { return p.Error(errors.New("site build failed")) }, "error: site build failed\n"},
		{"joined error", func(p *Printer) error {
			return p.Error(errors.Join(errors.New("first"), errors.New("second")))
		}, "error: first\n  second\n"},
		{"warnings", func(p *Printer) error { return p.Warnings([]string{"one", "two"}) }, "warning: one\nwarning: two\n\n"},
		{"no warnings", func(p *Printer) error { return p.Warnings(nil) }, ""},
		{"success", func(p *Printer) error { return p.Success("Built %s.", Count(2, "page", "pages")) }, "Built 2 pages.\n"},
		{"emphasis", func(p *Printer) error { return p.Line("%s %s", p.Bold("name"), p.Dim("hint")) }, "name hint\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buffer bytes.Buffer
			if err := tc.print(New(&buffer)); err != nil {
				t.Fatal(err)
			}
			if buffer.String() != tc.want {
				t.Fatalf("got %q, want %q", buffer.String(), tc.want)
			}
		})
	}
}

func TestPrinterStyled(t *testing.T) {
	var buffer bytes.Buffer
	printer := &Printer{writer: &buffer, styled: true}
	if err := printer.Error(errors.New("failed")); err != nil {
		t.Fatal(err)
	}
	if err := printer.Warnings([]string{"careful"}); err != nil {
		t.Fatal(err)
	}
	if err := printer.Success("done %s", printer.Bold("x")); err != nil {
		t.Fatal(err)
	}
	want := "\x1b[1m\x1b[31merror:\x1b[0m failed\n" +
		"\x1b[1m\x1b[33mwarning:\x1b[0m careful\n\n" +
		"\x1b[1m\x1b[32m✓\x1b[0m done \x1b[1mx\x1b[0m\n"
	if buffer.String() != want {
		t.Fatalf("got %q, want %q", buffer.String(), want)
	}
}

func TestPrinterReportsWriteErrors(t *testing.T) {
	printer := New(failedWriter{})
	if err := printer.Warnings([]string{"warning"}); err == nil {
		t.Fatal("warning write error hidden")
	}
	if err := printer.Error(errors.New("failed")); err == nil {
		t.Fatal("error write error hidden")
	}
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestStylingEnabled(t *testing.T) {
	tests := []struct {
		name     string
		terminal bool
		env      map[string]string
		want     bool
	}{
		{"terminal", true, nil, true},
		{"not a terminal", false, nil, false},
		{"NO_COLOR set", true, map[string]string{"NO_COLOR": "1"}, false},
		{"NO_COLOR empty", true, map[string]string{"NO_COLOR": ""}, true},
		{"dumb terminal", true, map[string]string{"TERM": "dumb"}, false},
		{"other terminal", true, map[string]string{"TERM": "xterm-256color"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(key string) string { return tc.env[key] }
			if got := stylingEnabled(tc.terminal, getenv); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCount(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{{0, "0 pages"}, {1, "1 page"}, {2, "2 pages"}}
	for _, tc := range tests {
		if got := Count(tc.n, "page", "pages"); got != tc.want {
			t.Errorf("Count(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}
