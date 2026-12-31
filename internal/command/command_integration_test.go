package command_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cozybadgerde/cress/internal/command"
	"github.com/cozybadgerde/cress/internal/content"
)

func TestBuildCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, explicit := range []bool{true, false} {
		name := "current directory"
		if explicit {
			name = "explicit directory"
		}
		t.Run(name, func(t *testing.T) {
			site := t.TempDir()
			if err := os.Mkdir(filepath.Join(site, "content"), 0o755); err != nil {
				t.Fatal(err)
			}
			source := "+++\ntitle = 'Home'\nunknown = true\n+++\nHello"
			if err := os.WriteFile(filepath.Join(site, "content", "index.md"), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			args := []string{"cress", "site", "build"}
			if explicit {
				args = append(args, site)
			} else {
				t.Chdir(site)
			}
			var stdout, stderr bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: "dev", Output: &stdout, Errors: &stderr})
			if err := cmd.Run(context.Background(), args); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), "Built 2 pages into") || !strings.Contains(stdout.String(), "warnings).") ||
				!strings.Contains(stderr.String(), `warning: content/index.md: unknown frontmatter field "unknown"`) {
				t.Fatalf("stdout = %q; stderr = %q", stdout.String(), stderr.String())
			}
			stdout.Reset()
			cmd = command.NewCommand(command.Deps{Version: "dev", Output: &stdout, Errors: &stderr})
			if err := cmd.Run(context.Background(), args); err != nil {
				t.Fatalf("owned output could not be rebuilt: %v", err)
			}
			stdout.Reset()
			if err := os.WriteFile(filepath.Join(site, "content/index.md"), []byte("missing title"), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd = command.NewCommand(command.Deps{Version: "dev", Output: &stdout, Errors: &stderr})
			if err := cmd.Run(context.Background(), args); err == nil {
				t.Fatal("invalid rebuild accepted")
			}
			if strings.Contains(stdout.String(), "Built") {
				t.Fatal("failed build reported success")
			}
		})
	}
}

func TestDevelopmentCompatibilityOverrideCommands(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, test := range []struct {
		name, runtime, override, action, wantWarning, wantError string
	}{
		{"build override", "dev", "1.4.0", "build", "1.4.0 (development compatibility override)", ""},
		{"preview override", "dev", "1.4.0", "preview", "1.4.0 (development compatibility override)", ""},
		{"build invalid", "dev", "", "build", "", "CRESS_DEV_COMPAT_VERSION"},
		{"preview invalid", "dev", "v1.3.0", "preview", "", "CRESS_DEV_COMPAT_VERSION"},
		{"release build", "1.3.0", "invalid", "build", "", ""},
		{"release preview", "1.3.0", "invalid", "preview", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("CRESS_DEV_COMPAT_VERSION", test.override)
			site := t.TempDir()
			if err := os.Mkdir(filepath.Join(site, "content"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(site, "content", "index.md"), []byte("+++\ntitle = 'Home'\n+++\nHello"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			stdout := &previewStartupWriter{cancel: cancel}
			var stderr bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: test.runtime, Output: stdout, Errors: &stderr})
			args := []string{"cress", "site", test.action}
			if test.action == "preview" {
				args = append(args, "--port", "0")
			}
			err := cmd.Run(ctx, append(args, site))
			if (err != nil) != (test.wantError != "") ||
				(err != nil && !strings.Contains(err.Error(), test.wantError)) {
				t.Fatalf("command error = %v, want %q", err, test.wantError)
			}
			if test.wantWarning != "" && !strings.Contains(stderr.String(), test.wantWarning) {
				t.Fatalf("missing warning %q in %q", test.wantWarning, stderr.String())
			}
			if test.runtime != "dev" && strings.Contains(stderr.String(), "development compatibility override") {
				t.Fatalf("release reported development override: %s", stderr.String())
			}
		})
	}
}

func TestSiteInitCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, mode := range []string{"current directory", "empty directory", "new directory", "flags after directory"} {
		t.Run(mode, func(t *testing.T) {
			site := t.TempDir()
			args := []string{"cress", "site", "init"}
			name := "poppy"
			switch mode {
			case "current directory":
				t.Chdir(site)
			case "empty directory":
				args = append(args, site)
			case "new directory":
				site = filepath.Join(site, "new site")
				name = "anemone"
				args = append(args, "--theme", name, site)
			case "flags after directory":
				name = "clover"
				args = append(args, site, "--theme", name)
			}
			var stdout, stderr bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: "dev", Output: &stdout, Errors: &stderr})
			if err := cmd.Run(context.Background(), args); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(site, "cress.toml"))
			if err != nil {
				t.Fatal(err)
			}
			config, _, err := content.ParseConfig(data)
			if err != nil || config.Theme != name {
				t.Fatalf("selected theme: %s, %v", config.Theme, err)
			}
			if !strings.Contains(stdout.String(), "Created site in") ||
				!strings.Contains(stdout.String(), "cress site preview") ||
				!strings.Contains(stdout.String(), "blob/trunk/docs/USER.md") {
				t.Fatalf("missing initialization message: %s", stdout.String())
			}
			for _, path := range []string{"public", ".cress", ".git"} {
				if _, err := os.Lstat(filepath.Join(site, path)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("initialization created %s or inspection failed: %v", path, err)
				}
			}
			stdout.Reset()
			cmd = command.NewCommand(command.Deps{Version: "dev", Output: &stdout, Errors: &stderr})
			if err := cmd.Run(context.Background(), args); err == nil || stdout.Len() != 0 {
				t.Fatalf("existing target accepted or reported success: %v, %s", err, stdout.String())
			}
		})
	}
}

func TestSiteInitOptions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := filepath.Join(t.TempDir(), "site")
	args := []string{"cress", "site", "init", "--title", `O'Reilly "Shop"`, "--theme", "clover",
		"--language", "de", "--host", "https://example.org", "--path", "/shop/", site}
	var output bytes.Buffer
	cmd := command.NewCommand(command.Deps{Version: "dev", Output: &output, Errors: &output})
	if err := cmd.Run(context.Background(), args); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(site, "cress.toml"))
	if err != nil {
		t.Fatal(err)
	}
	config, _, err := content.ParseConfig(data)
	if err != nil || config.Site.Title != `O'Reilly "Shop"` || config.Theme != "clover" ||
		config.Site.Language != "de" || config.Host != "https://example.org" || config.Site.URL != "/shop/" {
		t.Fatalf("config = %+v, error = %v", config, err)
	}
	output.Reset()
	cmd = command.NewCommand(command.Deps{Version: "dev", Output: &output, Errors: &output})
	if err := cmd.Run(context.Background(), []string{"cress", "site", "build", site}); err != nil {
		t.Fatalf("build initialized site: %v", err)
	}
	page, err := os.ReadFile(filepath.Join(site, "public", "index.html"))
	if err != nil || !strings.Contains(string(page), `href="/shop/offers/"`) ||
		!strings.Contains(string(page), `lang="de"`) {
		t.Fatalf("localized site: %v", err)
	}
}

func TestSiteInitUnsupportedLanguageWarns(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := filepath.Join(t.TempDir(), "site")
	var stdout, stderr bytes.Buffer
	cmd := command.NewCommand(command.Deps{Version: "1.3.0", Output: &stdout, Errors: &stderr})
	if err := cmd.Run(context.Background(), []string{"cress", "site", "init", "--language", "es", site}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), `language "es"; using English`) {
		t.Fatalf("missing warning: %s", stderr.String())
	}
	cmd = command.NewCommand(command.Deps{Version: "1.3.0", Output: &stdout, Errors: &stderr})
	if err := cmd.Run(context.Background(), []string{"cress", "site", "build", site}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(site, "public", "index.html"))
	if err != nil || !strings.Contains(string(data), `<html lang="es">`) {
		t.Fatalf("initialized site output: %v", err)
	}
}

func TestSiteInitInvalidOptionsLeaveTargetUntouched(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	tests := [][]string{
		{"--title", " "},
		{"--theme", "unknown"},
		{"--language", "bad_tag"},
		{"--host", ""},
		{"--host", "https://example.org/path"},
		{"--path", "/../"},
		{"--interactive"},
	}
	for _, flags := range tests {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			site := filepath.Join(t.TempDir(), "site")
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{
				Version: "dev", Input: strings.NewReader("\n\n\n\n\n"), Output: &output, Errors: &output,
			})
			args := append([]string{"cress", "site", "init"}, flags...)
			args = append(args, site)
			if err := cmd.Run(context.Background(), args); err == nil {
				t.Fatal("invalid options accepted")
			}
			if _, err := os.Lstat(site); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("target created or inaccessible: %v", err)
			}
		})
	}
}

func TestThemeInitCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	var stdout, stderr bytes.Buffer
	cmd := command.NewCommand(command.Deps{Version: "1.0.0", Output: &stdout, Errors: &stderr})
	args := []string{"cress", "theme", "init", "demo", site}
	if err := cmd.Run(context.Background(), args); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "Created "+filepath.Join(site, "themes", "demo")+"/.") ||
		!strings.Contains(stdout.String(), "Theme guide: https://github.com/cozybadgerde/cress/blob/v1.0.0/docs/THEME-DEVELOPMENT.md") {
		t.Fatalf("missing initialization message: %s", stdout.String())
	}
	manifest := filepath.Join(site, "themes/demo/theme.json")
	previous, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	cmd = command.NewCommand(command.Deps{Version: "1.0.0", Output: &stdout, Errors: &stderr})
	if err := cmd.Run(context.Background(), args); err == nil {
		t.Fatal("existing theme target accepted")
	}
	current, err := os.ReadFile(manifest)
	if err != nil || !bytes.Equal(previous, current) || stdout.Len() != 0 {
		t.Fatalf("failed initialization modified files or claimed success: %s, %v", stdout.String(), err)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

type previewStartupWriter struct {
	bytes.Buffer
	cancel context.CancelFunc
}

func (writer *previewStartupWriter) Write(data []byte) (int, error) {
	count, err := writer.Buffer.Write(data)
	if bytes.Contains(data, []byte("Temporary output:")) {
		writer.cancel()
	}
	return count, err
}

func TestPreviewInclusionFlags(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and listener integration test")
	}
	tests := []struct {
		name     string
		flags    []string
		drafts   bool
		snippets bool
	}{
		{name: "defaults"},
		{name: "include drafts", flags: []string{"--include-drafts"}, drafts: true},
		{name: "drafts alias", flags: []string{"--drafts"}, drafts: true},
		{name: "include snippets", flags: []string{"--include-snippets"}, snippets: true},
		{name: "snippets alias", flags: []string{"--snippets"}, snippets: true},
		{name: "both preferred", flags: []string{"--include-drafts", "--include-snippets"}, drafts: true, snippets: true},
		{name: "both aliases", flags: []string{"--drafts", "--snippets"}, drafts: true, snippets: true},
		{name: "explicit exclusion", flags: []string{"--drafts=false", "--snippets=false"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			site := t.TempDir()
			if err := os.Mkdir(filepath.Join(site, "content"), 0o755); err != nil {
				t.Fatal(err)
			}
			for name, data := range map[string]string{
				"cress.toml":         "[snippets]\nhead = ['snippet.html']\n",
				"snippet.html":       "<meta name=\"test-snippet\" content=\"included\">",
				"content/index.md":   "+++\ntitle = 'Home'\n+++\nHello",
				"content/private.md": "+++\ntitle = 'Private'\ndraft = true\n+++\nDraft",
			} {
				if err := os.WriteFile(filepath.Join(site, name), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			stdout := &previewStartupWriter{cancel: cancel}
			var stderr bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: "dev", Output: stdout, Errors: &stderr})
			args := append([]string{"cress", "site", "preview", "--port", "0"}, test.flags...)
			if err := cmd.Run(ctx, append(args, site)); err != nil {
				t.Fatal(err)
			}
			pages, drafts, snippets := "2", "excluded (--include-drafts includes them)", "excluded (--include-snippets includes them)"
			if test.drafts {
				pages, drafts = "3", "included"
			}
			if test.snippets {
				snippets = "included"
			}
			for _, want := range []string{"Preview ready: " + pages + " pages", "Drafts    " + drafts, "Snippets  " + snippets} {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("missing %q in output: %s", want, stdout.String())
				}
			}
		})
	}
}

func TestPreviewSignalProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping process integration test")
	}
	if site := os.Getenv("CRESS_TEST_PREVIEW_SITE"); site != "" {
		cmd := command.NewCommand(command.Deps{Version: "dev", Output: os.Stdout, Errors: os.Stderr})
		if err := cmd.Run(context.Background(), []string{"cress", "site", "preview", "--port", "0", site}); err != nil {
			t.Fatal(err)
		}
		return
	}
	site := t.TempDir()
	if err := os.Mkdir(filepath.Join(site, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "content/index.md"), []byte("+++\ntitle = 'Home'\n+++"), 0o644); err != nil {
		t.Fatal(err)
	}
	process := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPreviewSignalProcess$") // #nosec G204 G702 -- re-execute the test binary
	process.Env = append(os.Environ(), "CRESS_TEST_PREVIEW_SITE="+site)
	var stderr bytes.Buffer
	process.Stderr = &stderr
	stdout, err := process.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			if err := process.Process.Kill(); err != nil {
				t.Error(err)
			}
			if err := process.Wait(); err == nil {
				t.Error("expected killed process to fail")
			}
		}
	}()
	ready := make(chan bool, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "URL       http://127.0.0.1:") {
				ready <- true
				return
			}
		}
		ready <- false
	}()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("preview exited before readiness")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("preview never became ready")
	}
	if err := process.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- process.Wait() }()
	select {
	case err := <-done:
		waited = true
		if err != nil {
			t.Fatalf("SIGTERM did not shut down cleanly: %v\n%s", err, stderr.String())
		}
	case <-time.After(10 * time.Second):
		if err := process.Process.Kill(); err != nil {
			t.Error(err)
		}
		if err := <-done; err == nil {
			t.Error("expected killed preview to fail")
		}
		waited = true
		t.Fatal("SIGTERM did not stop preview")
	}
}

func TestWarningFailurePreservesBuildError(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	if err := os.Mkdir(filepath.Join(site, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := "+++\ntitle = 1\nunknown = true\n+++"
	if err := os.WriteFile(filepath.Join(site, "content", "index.md"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	cmd := command.NewCommand(command.Deps{Version: "dev", Output: &stdout, Errors: brokenWriter{}})
	err := cmd.Run(context.Background(), []string{"cress", "site", "build", site})
	if !errors.Is(err, io.ErrClosedPipe) || !strings.Contains(err.Error(), "title must be") {
		t.Fatalf("error = %v, want both validation and diagnostic-output failures", err)
	}
}
