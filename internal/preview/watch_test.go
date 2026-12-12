package preview

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/fsnotify/fsnotify"
)

func TestSourceSelection(t *testing.T) {
	source := &sourceWatcher{snippetSources: []string{"snippets/head.html"}}
	for _, name := range []string{"cress.toml", "content", "content/a.md", "content/a.assets/a", "static/file",
		"themes/demo/templates/page.gohtml", "snippets", "snippets/head.html"} {
		if !source.watchesSource(name) {
			t.Errorf("source excluded: %s", name)
		}
	}
	for _, name := range []string{".", ".cress/stage-a", "public/index.html", "content-other/file", "cress.toml.bak",
		"../content/a", "snippets/other.html"} {
		if source.watchesSource(name) {
			t.Errorf("nonsource included: %s", name)
		}
	}
}

func TestInspectEvent(t *testing.T) {
	site := filepath.FromSlash("/site")
	source := &sourceWatcher{site: site}
	for _, test := range []struct {
		name string
		path string
		op   fsnotify.Op
		want eventAction
	}{
		{"write", "content/a.md", fsnotify.Write, rebuildSite},
		{"create", "content/new", fsnotify.Create, refreshWatches},
		{"remove", "content/old", fsnotify.Remove, refreshWatches},
		{"chmod only", "content/a.md", fsnotify.Chmod, ignoreEvent},
		{"chmod with write", "content/a.md", fsnotify.Chmod | fsnotify.Write, rebuildSite},
		{"output", "public/index.html", fsnotify.Write, ignoreEvent},
	} {
		t.Run(test.name, func(t *testing.T) {
			event := fsnotify.Event{Name: filepath.Join(site, filepath.FromSlash(test.path)), Op: test.op}
			got, err := source.inspectEvent(context.Background(), event)
			if err != nil || got != test.want {
				t.Fatalf("inspectEvent = %v, %v; want %v", got, err, test.want)
			}
		})
	}
	if _, err := source.inspectEvent(context.Background(), fsnotify.Event{Name: site, Op: fsnotify.Remove}); err == nil {
		t.Fatal("removed site directory was not reported")
	}
}
