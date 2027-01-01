package release_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestContext7Refresh(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping Context7 refresh integration test")
	}
	script, err := filepath.Abs("../../.github/scripts/context7-refresh.sh")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name        string
		tag         string
		key         string
		curlExit    string
		wantSuccess bool
		wantRequest bool
	}{
		{name: "stable release", tag: "v1.2.3", key: "test-key", curlExit: "0", wantSuccess: true, wantRequest: true},
		{name: "stable with build metadata", tag: "v1.2.3+build-1", key: "test-key", curlExit: "0", wantSuccess: true, wantRequest: true},
		{name: "prerelease", tag: "v1.2.3-rc.1", curlExit: "0", wantSuccess: true},
		{name: "missing key", tag: "v1.2.3", curlExit: "0"},
		{name: "rejected request", tag: "v1.2.3", key: "test-key", curlExit: "22", wantRequest: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			calls := filepath.Join(dir, "calls")
			curl := `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$MOCK_CALLS"
exit "$MOCK_EXIT"
`
			if err := os.WriteFile(filepath.Join(dir, "curl"), []byte(curl), 0o700); err != nil { // #nosec G306 -- private test fixture must be executable
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "bash", script) // #nosec G204 -- script is a fixed test input
			cmd.Env = append(os.Environ(),
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"RELEASE_TAG="+tc.tag, "CONTEXT7_API_KEY="+tc.key,
				"MOCK_CALLS="+calls, "MOCK_EXIT="+tc.curlExit,
			)
			output, err := cmd.CombinedOutput()
			if (err == nil) != tc.wantSuccess {
				t.Fatalf("unexpected result: %v\n%s", err, output)
			}
			if !tc.wantSuccess && !strings.Contains(string(output), tc.tag+" is published") {
				t.Fatalf("failure does not say the release is published: %s", output)
			}
			_, err = os.Stat(calls)
			if requested := err == nil; requested != tc.wantRequest {
				t.Fatalf("unexpected request state %t: %s", requested, output)
			}
		})
	}
}
