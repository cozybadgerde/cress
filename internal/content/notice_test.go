package content_test

import (
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/content"
)

func TestNoticePreparation(t *testing.T) {
	tests := []struct {
		name, source, want string
	}{
		{"absent", "", ""},
		{"text", "[notice]\nmessage = 'Closed for holidays.'", "Closed for holidays."},
		{"inline and prefix", "[site]\npath = '/company/'\n[notice]\n" +
			"message = '**Closed**. [Hours](/hours/?day=1&week=2#open)'",
			`<strong>Closed</strong>. <a href="/company/hours/?day=1&amp;week=2#open">Hours</a>`},
		{"external", "[notice]\nmessage = '[Profile](https://example.org/)'",
			`<a href="https://example.org/">Profile</a>`},
		{"autolink", "[notice]\nmessage = '<https://example.org/>'",
			`<a href="https://example.org/">https://example.org/</a>`},
		{"trusted HTML", "[site]\npath = '/company/'\n[notice]\n" +
			"message = 'Read <a href=\"/raw/\">this</a> & that.'",
			`Read <a href="/raw/">this</a> &amp; that.`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config, warnings, err := content.ParseConfig([]byte(test.source))
			if err != nil || len(warnings) != 0 {
				t.Fatalf("configuration failed: %v, %v", err, warnings)
			}
			if got := string(config.Site.Notice); got != test.want {
				t.Fatalf("notice = %q, want %q", got, test.want)
			}
		})
	}
}

func TestNoticeValidation(t *testing.T) {
	for _, test := range []struct{ name, source, want string }{
		{"table type", "notice = false", "notice must be a table"},
		{"missing message", "[notice]", "notice.message is required"},
		{"blank", "[notice]\nmessage = '  '", "notice.message must be a nonempty string"},
		{"type", "[notice]\nmessage = 1", "notice.message must be a nonempty string"},
		{"heading", "[notice]\nmessage = '# Closed'", "one paragraph"},
		{"list", "[notice]\nmessage = '- Closed'", "one paragraph"},
		{"paragraphs", "[notice]\nmessage = '''One\n\nTwo'''", "one paragraph"},
		{"image", "[notice]\nmessage = 'See ![photo](/photo.jpg)'", "images are not supported"},
		{"relative link", "[notice]\nmessage = '[Hours](hours/)'", "notice.message link"},
		{"scheme", "[notice]\nmessage = '[Mail](mailto:hi@example.org)'", "notice.message link"},
		{"email autolink", "[notice]\nmessage = '<hi@example.org>'", "notice.message link"},
		{"credentials", "[notice]\nmessage = '[Link](https://user@example.org/)'", "notice.message link"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := content.ParseConfig([]byte(test.source))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}
