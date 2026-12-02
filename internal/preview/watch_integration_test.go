package preview

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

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

	writeSource(t, site, "cress.toml", "[snippets]\nhead = [1]")
	waitForChange(t, watcher)
	if !watcher.snippetDirectories["outside/nested"] {
		t.Fatal("invalid configuration discarded the last valid snippet watch")
	}

	writeSource(t, site, "cress.toml", "[snippets]\nhead = ['new/place/head.html']")
	waitForChange(t, watcher)
	if err := os.Mkdir(filepath.Join(site, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	waitForChange(t, watcher)
	if err := os.Mkdir(filepath.Join(site, "new", "place"), 0o755); err != nil {
		t.Fatal(err)
	}
	waitForChange(t, watcher)
	writeSource(t, site, "new/place/head.html", "new source")
	waitForChange(t, watcher)
	if watcher.snippetDirectories["outside/nested"] || !watcher.snippetDirectories["new/place"] {
		t.Fatalf("corrected configuration did not replace snippet watches: %v", watcher.snippetDirectories)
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
