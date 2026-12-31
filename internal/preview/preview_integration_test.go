package preview

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cozybadgerde/cress/internal/generator"
	"github.com/cozybadgerde/cress/internal/output"
	"github.com/cozybadgerde/cress/internal/theme"
)

const testTimeout = 10 * time.Second

type terminal struct {
	mu      sync.Mutex
	text    strings.Builder
	changed chan struct{}
}

func newTerminal() *terminal { return &terminal{changed: make(chan struct{}, 1)} }

func (terminal *terminal) Write(data []byte) (int, error) {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	count, err := terminal.text.Write(data)
	select {
	case terminal.changed <- struct{}{}:
	default:
	}
	return count, err
}

func (terminal *terminal) snapshot() string {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	return terminal.text.String()
}

func waitFor(t *testing.T, terminal *terminal, contains string) string {
	t.Helper()
	timeout := time.NewTimer(testTimeout)
	defer timeout.Stop()
	for {
		if text := terminal.snapshot(); strings.Contains(text, contains) {
			return text
		}
		select {
		case <-terminal.changed:
		case <-timeout.C:
			t.Fatalf("timeout waiting for %q:\n%s", contains, terminal.snapshot())
		}
	}
}

func writeSource(t *testing.T, site, name, data string) {
	t.Helper()
	filename := filepath.Join(site, name)
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func startTestPreview(t *testing.T, options Options, build buildFunc) (string, *terminal, *terminal, func()) {
	t.Helper()
	stdout, stderr := newTerminal(), newTerminal()
	options.Output, options.Errors = stdout, stderr
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, options, build) }()
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(testTimeout):
			t.Error("preview did not shut down")
		}
	}
	t.Cleanup(stop)
	text := waitFor(t, stdout, "URL       http://")
	url := regexp.MustCompile(`http://127\.0\.0\.1:\d+`).FindString(text)
	if url == "" {
		t.Fatal("missing loopback URL: " + text)
	}
	return url, stdout, stderr, stop
}

func getPage(t *testing.T, address string) (int, string) {
	t.Helper()
	client := &http.Client{Timeout: testTimeout}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	if readErr != nil || closeErr != nil {
		t.Fatalf("read response: %v, %v", readErr, closeErr)
	}
	return response.StatusCode, string(data)
}

func TestPreviewReportsMissingTranslations(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "cress.toml", "[site]\nhost = 'https://example.org'\nlanguage = 'es'\n")
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nHello")
	address, _, stderr, _ := startTestPreview(t, Options{Directory: site, Version: "1.3.0", Port: 0}, generator.BuildPreview)
	waitFor(t, stderr, `language "es"; using English`)
	status, body := getPage(t, address+"/")
	if status != http.StatusOK || !strings.Contains(body, "Skip to content") {
		t.Fatalf("preview status %d, body %s", status, body)
	}
}

func TestPreviewNoticeRebuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "cress.toml", "[site]\ntitle = 'Site'\n[notice]\nmessage = 'Original notice'\n")
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nHello")
	address, _, stderr, _ := startTestPreview(t, Options{Directory: site, Version: "1.3.0", Port: 0}, generator.BuildPreview)
	awaitBody(t, address+"/", "Original notice")

	writeSource(t, site, "cress.toml", "[site]\ntitle = 'Site'\n[notice]\nmessage = ' '\n")
	waitFor(t, stderr, "notice.message must be a nonempty string")
	_, body := getPage(t, address+"/")
	if !strings.Contains(body, "Original notice") {
		t.Fatalf("invalid notice replaced the last successful output: %s", body)
	}

	writeSource(t, site, "cress.toml", "[site]\ntitle = 'Site'\n[notice]\nmessage = 'Updated notice'\n")
	awaitBody(t, address+"/", "Updated notice")
	writeSource(t, site, "cress.toml", "[site]\ntitle = 'No notice site'\n")
	awaitBody(t, address+"/", "No notice site")
	_, body = getPage(t, address+"/")
	if strings.Contains(body, `class="site-notice"`) {
		t.Fatalf("removed notice remains in preview: %s", body)
	}
}

func TestPreviewDevelopmentCompatibilityOverride(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	override := "1.3.0"
	site := t.TempDir()
	writeSource(t, site, "cress.toml", "[site]\nhost = 'https://example.org'\n[theme]\nname = 'demo'\n")
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nOriginal")
	if err := theme.Init(context.Background(), site, "demo"); err != nil {
		t.Fatal(err)
	}
	address, _, stderr, _ := startTestPreview(t, Options{
		Directory: site, Version: "dev", DevelopmentCompatibilityOverride: &override, Port: 0,
	}, generator.BuildPreview)
	waitFor(t, stderr, "1.3.0 (development compatibility override)")
	awaitBody(t, address+"/", "Original")
	t.Setenv("CRESS_DEV_COMPAT_VERSION", "invalid")

	writeSource(t, site, "themes/demo/theme.json",
		`{"name":"demo","version":"1.0.0","cress":{"minimum":"1.4.0","major":1}}`)
	waitFor(t, stderr, "requires Cress major 1, minimum 1.4.0")
	_, body := getPage(t, address+"/")
	if !strings.Contains(body, "Original") {
		t.Fatalf("incompatible theme replaced the last successful preview: %s", body)
	}

	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nUpdated")
	writeSource(t, site, "themes/demo/theme.json",
		`{"name":"demo","version":"1.0.0","cress":{"minimum":"1.3.0","major":1}}`)
	awaitBody(t, address+"/", "Updated")
}

func TestPreviewCompatibilityOverrideValidation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	for _, override := range []string{"", "1.2.0", "invalid"} {
		t.Run("release/"+override, func(t *testing.T) {
			site := t.TempDir()
			writeSource(t, site, "cress.toml", "[site]\nhost = 'https://example.org'\n")
			writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nRelease preview")
			address, _, stderr, _ := startTestPreview(t, Options{
				Directory: site, Version: "1.3.0", DevelopmentCompatibilityOverride: &override, Port: 0,
			}, generator.BuildPreview)
			awaitBody(t, address+"/", "Release preview")
			if strings.Contains(stderr.snapshot(), "development compatibility override") {
				t.Fatal("release preview reported the development override")
			}
		})
	}
	for _, override := range []string{"", "invalid"} {
		t.Run("development/"+override, func(t *testing.T) {
			site := t.TempDir()
			writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++")
			err := run(context.Background(), Options{
				Directory: site, Version: "dev", DevelopmentCompatibilityOverride: &override,
				Port: 0, Output: io.Discard, Errors: io.Discard,
			}, generator.BuildPreview)
			if err == nil || !strings.Contains(err.Error(), "development compatibility override") {
				t.Fatalf("preview error = %v", err)
			}
		})
	}
}

func TestPreviewSessionsWatchRetryAndIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}

	site := t.TempDir()
	writeSource(t, site, "cress.toml", "[site]\nhost = 'https://example.org'\npath = '/company/'")
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nOriginal")
	writeSource(t, site, "content/private.md", "+++\ntitle = 'Private'\ndraft = true\n+++\nPrivate preview body")
	options := Options{Directory: site, Version: "dev", Port: 0}
	first, stdout, stderr, stopFirst := startTestPreview(t, options, generator.BuildPreview)
	options.Drafts = true
	second, secondOut, secondErr, stopSecond := startTestPreview(t, options, generator.BuildPreview)
	if !strings.Contains(stdout.snapshot(), "Drafts    excluded") || !strings.Contains(secondOut.snapshot(), "Drafts    included") {
		t.Fatal("draft mode not communicated")
	}
	for _, test := range []struct {
		address string
		status  int
		text    string
	}{
		{first + "/", http.StatusOK, "Original"},
		{first + "/company/private/", http.StatusNotFound, ""},
		{second + "/company/private/", http.StatusOK, "Private preview body"},
		{first + "/company/.cress-output.json", http.StatusNotFound, ""},
		{first + "/.cress/output.json", http.StatusNotFound, ""},
	} {
		status, body := getPage(t, test.address)
		if status != test.status || !strings.Contains(body, test.text) {
			t.Fatalf("%s = %d, %s", test.address, status, body)
		}
	}
	// Read-only serving must not hold the normal build's writer lock.
	if _, err := generator.Build(context.Background(), site); err != nil {
		t.Fatal(err)
	}
	writer, err := output.Acquire(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nAfter contention")
	waitFor(t, stderr, "is waiting for another Cress build; retrying")
	waitFor(t, secondErr, "is waiting for another Cress build; retrying")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, stdout, "Rebuilt")
	waitFor(t, secondOut, "Rebuilt")
	for _, address := range []string{first, second} {
		_, body := getPage(t, address+"/company/")
		if !strings.Contains(body, "After contention") {
			t.Fatal("blocked edit was lost: " + body)
		}
	}
	writeSource(t, site, "content/index.md", "missing title")
	failure := waitFor(t, stderr, "content/index.md: published pages require a title")
	if !strings.Contains(failure, "failed; still serving the last successful build\n  content/index.md:") {
		t.Fatalf("content error is not reported directly below the rebuild failure:\n%s", failure)
	}
	_, body := getPage(t, first+"/company/")
	if !strings.Contains(body, "After contention") {
		t.Fatal("invalid edit replaced last good output")
	}
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nCorrected")
	writeSource(t, site, "content/new/index.md", "+++\ntitle = 'New'\n+++\nNested new page")
	awaitBody(t, first+"/company/new/", "Nested new page")
	writeSource(t, site, "content/new/index.md", "+++\ntitle = 'New'\n+++\nNested edited page")
	awaitBody(t, first+"/company/new/", "Nested edited page")
	writeSource(t, site, "cress.next", "[site]\nhost = 'https://example.org'\npath = '/changed/'")
	if err := os.Rename(filepath.Join(site, "cress.next"), filepath.Join(site, "cress.toml")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, stdout, "URL changed: "+first+"/changed/")
	awaitBody(t, first+"/changed/", "Corrected")
	deployed, err := os.ReadFile(filepath.Join(site, "public/index.html"))
	if err != nil || !strings.Contains(string(deployed), "Original") || strings.Contains(string(deployed), "Private preview body") {
		t.Fatalf("automatic rebuild modified deployable output: %s, %v", deployed, err)
	}
	stopSecond()
	stopFirst()
}

func TestPreviewSnippetsRequireOptIn(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "cress.toml", `[snippets]
head = ["snippets/head.html"]
body_end = ["snippets/end.html"]
`)
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nWelcome")
	writeSource(t, site, "snippets/head.html", `<meta name="preview-snippet">`)
	writeSource(t, site, "snippets/end.html", `<script>finish()</script>`)

	options := Options{Directory: site, Version: "dev", Port: 0}
	without, output, _, stopWithout := startTestPreview(t, options, generator.BuildPreview)
	if !strings.Contains(output.snapshot(), "Snippets  excluded") {
		t.Fatal("default preview did not report snippets as excluded")
	}
	_, body := getPage(t, without+"/")
	if strings.Contains(body, "preview-snippet") || strings.Contains(body, "finish()") {
		t.Fatalf("default preview included snippets: %s", body)
	}

	options.IncludeSnippets = true
	with, outputWith, errorsWith, stopWith := startTestPreview(t, options, generator.BuildPreview)
	if !strings.Contains(outputWith.snapshot(), "Snippets  included") {
		t.Fatal("opt-in preview did not report snippets as included")
	}
	_, body = getPage(t, with+"/")
	if !strings.Contains(body, `<meta name="preview-snippet">`) ||
		!strings.Contains(body, "<script>finish()</script>") {
		t.Fatalf("opt-in preview omitted snippets: %s", body)
	}

	writeSource(t, site, "snippets/replacement.html", `<meta name="replacement-snippet">`)
	writeSource(t, site, "cress.toml", "[snippets]\nhead = [1]")
	waitFor(t, errorsWith, "failed; still serving the last successful build")
	if !strings.Contains(errorsWith.snapshot(), "snippets.head[0]") {
		t.Fatalf("rebuild did not report invalid configuration: %s", errorsWith.snapshot())
	}
	_, body = getPage(t, with+"/")
	if !strings.Contains(body, `name="preview-snippet"`) {
		t.Fatalf("invalid configuration replaced verified output: %s", body)
	}

	writeSource(t, site, "cress.toml", `[snippets]
head = ["snippets/replacement.html"]
body_end = ["snippets/end.html"]
`)
	awaitBody(t, with+"/", "replacement-snippet")
	_, body = getPage(t, with+"/")
	if strings.Contains(body, "preview-snippet") {
		t.Fatalf("corrected configuration retained the old snippet: %s", body)
	}
	stopWith()
	stopWithout()
}

func awaitBody(t *testing.T, address, want string) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		_, body := getPage(t, address)
		if strings.Contains(body, want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s did not serve %q", address, want)
}

func TestEditsDuringBuildAreNotLost(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nInitial")
	built, release := make(chan struct{}), make(chan struct{})
	count := 0
	build := func(ctx context.Context, request generator.PreviewRequest) (generator.Result, error) {
		count++
		result, err := generator.BuildPreview(ctx, request)
		if count == 2 {
			close(built)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		return result, err
	}
	address, _, _, stop := startTestPreview(t, Options{Directory: site, Version: "dev"}, build)
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nFirst edit")
	select {
	case <-built:
	case <-time.After(testTimeout):
		t.Fatal("rebuild did not start")
	}
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nLatest edit")
	close(release)
	awaitBody(t, address+"/", "Latest edit")
	stop()
}

func TestStartupContentionAndOccupiedPort(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and listener integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++")
	options := Options{Directory: site, Version: "dev", Output: io.Discard, Errors: io.Discard}
	writer, err := output.Acquire(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	err = Run(context.Background(), options)
	if closeErr := writer.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, output.ErrBusy) {
		t.Fatalf("initial preview did not fail fast: %v", err)
	}
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	options.Port = listener.Addr().(*net.TCPAddr).Port
	err = Run(context.Background(), options)
	if closeErr := listener.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err == nil || !strings.Contains(err.Error(), "listen for preview") {
		t.Fatalf("occupied port did not fail: %v", err)
	}
}

func TestInitialBuildFailureCleansPreviewSession_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\n")
	options := Options{Directory: site, Version: "dev", Port: 0, Output: io.Discard, Errors: io.Discard}
	var directory string
	build := func(_ context.Context, request generator.PreviewRequest) (generator.Result, error) {
		directory = request.Session.Directory()
		return generator.Result{}, errors.New("initial build failed")
	}
	err := run(context.Background(), options, build)
	if err == nil || !strings.Contains(err.Error(), "initial build failed") {
		t.Fatalf("initial build error not returned: %v", err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed startup left its preview session: %s, %v", directory, err)
	}
}

func TestUnverifiedOutputStopsPreviewAndPreservesEvidence(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nVerified")
	stdout, stderr := newTerminal(), newTerminal()
	var directory string
	count := 0
	build := func(ctx context.Context, request generator.PreviewRequest) (generator.Result, error) {
		count++
		if count == 2 {
			// Break ownership, not the site inputs, to exercise the fatal serving boundary.
			if err := os.WriteFile(filepath.Join(directory, "public/.cress-output.json"), []byte("altered"), 0o644); err != nil {
				return generator.Result{}, err
			}
		}
		result, err := generator.BuildPreview(ctx, request)
		if count == 1 {
			directory = request.Session.Directory()
		}
		return result, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, Options{Directory: site, Version: "dev", Output: stdout, Errors: stderr}, build)
	}()
	waitFor(t, stdout, "URL       http://")
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nChange")
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "no verified usable output") ||
			!strings.Contains(err.Error(), directory) ||
			!strings.Contains(err.Error(), "invalid ownership marker") {
			t.Fatalf("fatal preview failure missing: %v", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("unverified preview kept running")
	}
	if _, err := os.Stat(filepath.Join(directory, "public/index.html")); err != nil {
		t.Fatalf("recovery evidence deleted: %v", err)
	}
	if err := os.RemoveAll(directory); err != nil {
		t.Fatal(err)
	}
}

func TestRebuildsReportOnlyWarningChanges(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem and HTTP integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nStart")
	scripted := [][]string{{"old warning"}, {"old warning", "new warning"}, nil}
	count := 0
	build := func(ctx context.Context, request generator.PreviewRequest) (generator.Result, error) {
		result, err := generator.BuildPreview(ctx, request)
		result.Warnings = scripted[min(count, len(scripted)-1)]
		count++
		return result, err
	}
	_, stdout, stderr, stop := startTestPreview(t, Options{Directory: site, Version: "dev"}, build)
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nFirst edit")
	waitFor(t, stdout, "Rebuilt")
	writeSource(t, site, "content/index.md", "+++\ntitle = 'Home'\n+++\nSecond edit")
	waitFor(t, stdout, "2 warnings resolved")
	stop()
	warnings := stderr.snapshot()
	if strings.Count(warnings, "old warning") != 1 || strings.Count(warnings, "new warning") != 1 {
		t.Fatalf("each warning should print once:\n%s", warnings)
	}
	if first := strings.Split(stdout.snapshot(), "Rebuilt")[1]; strings.Contains(strings.SplitN(first, "\n", 2)[0], "resolved") {
		t.Fatalf("first rebuild resolved nothing:\n%s", stdout.snapshot())
	}
}
