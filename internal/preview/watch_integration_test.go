package preview

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const watcherQuietPeriod = 50 * time.Millisecond

func TestWatchingIgnoresOutputAndKeepsSourceEvents(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native filesystem event integration test")
	}

	site := t.TempDir()
	writeSource(t, site, "content/index.md", "initial")
	watcher, err := newSourceWatcher(site)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go watcher.run(ctx)
	defer func() {
		cancel()
		if err := watcher.close(); err != nil {
			t.Error(err)
		}
	}()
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
	watcher, err := newSourceWatcher(site)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go watcher.run(ctx)
	defer func() {
		cancel()
		if err := watcher.close(); err != nil {
			t.Error(err)
		}
	}()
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
