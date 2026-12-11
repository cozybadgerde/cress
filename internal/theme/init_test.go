package theme

import (
	"strings"
	"testing"
)

func TestPrepareScaffoldManifestPreservesCompatibility(t *testing.T) {
	for _, minimum := range []string{"1.0.0", "1.1.0"} {
		t.Run(minimum, func(t *testing.T) {
			source := `{"name":"skeleton","version":"2.3.4","cress":{"minimum":"` + minimum + `","major":1}}`
			data, err := prepareScaffoldManifest([]byte(source), "custom")
			if err != nil {
				t.Fatal(err)
			}
			manifest, _, err := ParseManifest(data)
			if err != nil || manifest.Name != "custom" || manifest.Version != "2.3.4" ||
				manifest.Cress.Minimum != minimum || manifest.Cress.Major != 1 {
				t.Fatalf("manifest=%+v error=%v", manifest, err)
			}
		})
	}
	for _, source := range []string{`{`, `{"name":"skeleton","version":"1.0.0","cress":{"minimum":"1.0.0","major":1},"unknown":true}`} {
		if _, err := prepareScaffoldManifest([]byte(source), "custom"); err == nil {
			t.Fatalf("accepted invalid skeleton manifest %s", source)
		}
	}
}

func TestInsertStylesheet(t *testing.T) {
	const anchor = `{{block "theme-styles" .}}{{end}}`
	for _, test := range []struct {
		name   string
		source string
		want   string
		err    string
	}{
		{"single anchor", "<head>\n" + anchor + "\n</head>",
			"<head>\n" + `<link rel="stylesheet" href="{{asset "site.css"}}">` + "\n</head>", ""},
		{"missing anchor", "<head></head>", "", "found 0"},
		{"duplicate anchor", anchor + "\n" + anchor, "", "found 2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := insertStylesheet([]byte(test.source))
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), "embedded templates/shared.gohtml") ||
					!strings.Contains(err.Error(), test.err) {
					t.Fatalf("expected contextual anchor error, got %v", err)
				}
				return
			}
			if err != nil || string(got) != test.want {
				t.Fatalf("source = %q, error = %v; want %q", got, err, test.want)
			}
		})
	}
}
