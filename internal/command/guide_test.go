package command

import "testing"

func TestDocURL(t *testing.T) {
	tests := []struct {
		name, version, want string
	}{
		{"release", "1.2.0", repositoryURL + "/blob/v1.2.0/docs/USER.md"},
		{"development", "dev", repositoryURL + "/blob/trunk/docs/USER.md"},
		{"prerelease", "1.2.0-rc.1", repositoryURL + "/blob/trunk/docs/USER.md"},
		{"snapshot", "1.2.1-SNAPSHOT-abc1234", repositoryURL + "/blob/trunk/docs/USER.md"},
		{"build metadata", "1.2.0+abc", repositoryURL + "/blob/trunk/docs/USER.md"},
		{"short version", "1.2", repositoryURL + "/blob/trunk/docs/USER.md"},
		{"empty", "", repositoryURL + "/blob/trunk/docs/USER.md"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := docURL(tc.version, userGuide); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSiteCommand(t *testing.T) {
	tests := []struct {
		name, directory, want string
	}{
		{"current directory", ".", "cress site build"},
		{"current directory with slash", "./", "cress site build"},
		{"plain directory", "my-site", "cress site build my-site"},
		{"nested path", "sites/shop", "cress site build sites/shop"},
		{"space", "my site", "cress site build 'my site'"},
		{"single quote", "bob's site", `cress site build 'bob'\''s site'`},
		{"shell variable", "$HOME", "cress site build '$HOME'"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := siteCommand("build", tc.directory); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
