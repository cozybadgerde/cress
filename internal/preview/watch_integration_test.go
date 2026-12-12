package preview

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

const watcherQuietPeriod = 50 * time.Millisecond

func TestWatchingIgnoresOutputAndKeepsSourceEvents(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native filesystem event integration test")
	}

	site := t.TempDir()
	writeSource(t, site, "content/index.md", "initial")
	watcher := startTestWatcher(t, site, nil, nil)
	writeSource(t, site, "public/index.html", "generated")
	writeSource(t, site, ".cress/output.json", "state")
	select {
	case <-watcher.changes:
		t.Fatal("generated output triggered a rebuild")
	case err := <-watcher.errors:
		t.Fatal(err)
	case <-time.After(300 * time.Millisecond):
	}
	writeSource(t, site, "content/nested/page.md", "source")
	select {
	case <-watcher.changes:
	case err := <-watcher.errors:
		t.Fatal(err)
	case <-time.After(testTimeout):
		t.Fatal("new nested source did not trigger a rebuild")
	}
}

func TestWatchingConfiguredSnippetDirectories_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native filesystem event integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "cress.toml", "[snippets]\nhead = ['outside/nested/head.html']")
	writeSource(t, site, "outside/nested/head.html", "initial")
	watcher := startTestWatcher(t, site, nil, nil)
	writeSource(t, site, "outside/nested/head.html", "updated")
	waitForChange(t, watcher)
	waitForQuiet(t, watcher)

	replaceSource(t, site, "cress.toml", "[snippets]\nhead = [1]")
	waitForChange(t, watcher)
	waitForQuiet(t, watcher)
	oldDirectory := filepath.Join(site, "outside", "nested")
	if !hasWatch(watcher, oldDirectory) {
		t.Fatal("invalid configuration discarded the last valid snippet watch")
	}

	replaceSource(t, site, "cress.toml", "[snippets]\nhead = ['new/place/head.html']")
	waitForChange(t, watcher)
	waitForQuiet(t, watcher)
	if err := os.Mkdir(filepath.Join(site, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	waitForChange(t, watcher)
	waitForQuiet(t, watcher)
	if !hasWatch(watcher, filepath.Join(site, "new")) {
		t.Fatal("corrected configuration did not watch the new parent directory")
	}
	if err := os.Mkdir(filepath.Join(site, "new", "place"), 0o755); err != nil {
		t.Fatal(err)
	}
	waitForChange(t, watcher)
	waitForQuiet(t, watcher)
	writeSource(t, site, "new/place/head.html", "new source")
	waitForChange(t, watcher)
	waitForQuiet(t, watcher)
	if hasWatch(watcher, oldDirectory) || !hasWatch(watcher, filepath.Join(site, "new", "place")) {
		t.Fatalf("corrected configuration did not replace snippet watches: %v", watcher.watcher.WatchList())
	}
}

func TestWatchingBurstDiscoversNestedDirectories_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native filesystem event integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "initial")
	watcher := startTestWatcher(t, site, nil, nil)

	for index := range 20 {
		writeSource(t, site, fmt.Sprintf("content/section-%d/nested/page.md", index), "initial")
	}
	waitForChange(t, watcher)
	waitForQuiet(t, watcher)
	directory := filepath.Join(site, "content", "section-19", "nested")
	if !hasWatch(watcher, directory) {
		t.Fatalf("new nested directory is not watched: %s", directory)
	}
	writeSource(t, site, "content/section-19/nested/page.md", "updated")
	waitForChange(t, watcher)
}

func TestWatchingNotifiesAfterDirectoryRefresh_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native filesystem event integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "initial")
	events := make(chan fsnotify.Event)
	watcher := startTestWatcher(t, site, events, nil)

	event := fsnotify.Event{Name: filepath.Join(site, "content", "new"), Op: fsnotify.Create}
	select {
	case events <- event:
	case <-time.After(testTimeout):
		t.Fatal("watcher did not receive event")
	}
	waitForChange(t, watcher)
	waitForChange(t, watcher)
}

func TestWatchingRefreshesDuringContinuousEvents_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native filesystem event integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "initial")
	events := make(chan fsnotify.Event)
	watcher := startTestWatcher(t, site, events, nil)

	writeSource(t, site, "content/new/nested/page.md", "initial")
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		event := fsnotify.Event{Name: filepath.Join(site, "content", "synthetic"), Op: fsnotify.Create}
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				select {
				case events <- event:
				case <-stop:
					return
				}
			}
		}
	}()
	defer func() { close(stop); <-done }()
	deadline := time.NewTimer(testTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	directory := filepath.Join(site, "content", "new", "nested")
	for !hasWatch(watcher, directory) {
		select {
		case <-ticker.C:
		case err := <-watcher.errors:
			t.Fatal(err)
		case <-deadline.C:
			t.Fatal("continuous events prevented directory discovery")
		}
	}
}

func TestWatchingReportsErrorsWithRefreshPending_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native filesystem event integration test")
	}
	site := t.TempDir()
	writeSource(t, site, "content/index.md", "initial")
	events := make(chan fsnotify.Event)
	watchErrors := make(chan error)
	watcher := startTestWatcher(t, site, events, watchErrors)

	event := fsnotify.Event{Name: filepath.Join(site, "content", "new"), Op: fsnotify.Create}
	select {
	case events <- event:
	case <-time.After(testTimeout):
		t.Fatal("watcher did not receive event")
	}
	failure := errors.New("test watcher failure")
	select {
	case watchErrors <- failure:
	case <-time.After(testTimeout):
		t.Fatal("watcher did not receive error")
	}
	select {
	case err := <-watcher.errors:
		if !errors.Is(err, failure) {
			t.Fatalf("unexpected watcher error: %v", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("watcher did not report error")
	}
}

// startTestWatcher runs a watcher until the test ends; nil channels use native ones.
func startTestWatcher(t *testing.T, site string, events chan fsnotify.Event, watchErrors chan error) *sourceWatcher {
	t.Helper()
	watcher, err := newSourceWatcher(site)
	if err != nil {
		t.Fatal(err)
	}
	var eventSource <-chan fsnotify.Event = watcher.watcher.Events
	var errorSource <-chan error = watcher.watcher.Errors
	if events != nil {
		eventSource = events
	}
	if watchErrors != nil {
		errorSource = watchErrors
	}
	ctx, cancel := context.WithCancel(context.Background())
	go watcher.runEvents(ctx, eventSource, errorSource)
	t.Cleanup(func() {
		cancel()
		if err := watcher.close(); err != nil {
			t.Error(err)
		}
	})
	return watcher
}

func replaceSource(t *testing.T, site, name, data string) {
	t.Helper()
	temporary := name + ".next"
	writeSource(t, site, temporary, data)
	if err := os.Rename(filepath.Join(site, temporary), filepath.Join(site, name)); err != nil {
		t.Fatal(err)
	}
}

func waitForChange(t *testing.T, watcher *sourceWatcher) {
	t.Helper()
	select {
	case <-watcher.changes:
	case err := <-watcher.errors:
		t.Fatal(err)
	case <-time.After(testTimeout):
		t.Fatal("configured snippet edit did not trigger a rebuild")
	}
}

func waitForQuiet(t *testing.T, watcher *sourceWatcher) {
	t.Helper()
	timer := time.NewTimer(watcherQuietPeriod)
	defer timer.Stop()
	for {
		select {
		case <-watcher.changes:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(watcherQuietPeriod)
		case err := <-watcher.errors:
			t.Fatal(err)
		case <-timer.C:
			return
		}
	}
}

func hasWatch(watcher *sourceWatcher, name string) bool {
	return slices.Contains(watcher.watcher.WatchList(), name)
}
