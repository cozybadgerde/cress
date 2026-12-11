package command_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildWithVersionCheckDisabled(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping executable integration test")
	}
	executable := filepath.Join(t.TempDir(), "cress")
	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags=-X main.versionCheck=disabled", "-o", executable, "../../cmd/cress") // #nosec G204 -- build the checked-in command with a fixed linker flag
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cress: %v\n%s", err, output)
	}
	check := exec.CommandContext(t.Context(), executable, "version", "--check") // #nosec G204 -- run the executable built in this test
	output, err := check.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "update the container image") {
		t.Fatalf("check = %v, output = %q", err, output)
	}
	version := exec.CommandContext(t.Context(), executable, "version") // #nosec G204 -- run the executable built in this test
	output, err = version.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "cress version dev") {
		t.Fatalf("version = %v, output = %q", err, output)
	}
}
