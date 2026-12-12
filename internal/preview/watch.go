package preview

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/cozybadgerde/cress/internal/generator"
)

const watchRefreshDelay = 25 * time.Millisecond

type sourceWatcher struct {
	watcher            *fsnotify.Watcher
	site               string
	changes            chan struct{}
	errors             chan error
	done               chan struct{}
	snippetSources     []string
	snippetDirectories map[string]bool
}

func watchesSource(relative string) bool {
	if relative == "cress.toml" {
		return true
	}
	for _, name := range []string{"content", "static", "themes"} {
		if relative == name || strings.HasPrefix(relative, name+"/") {
			return true
		}
	}
	return false
}

func newSourceWatcher(site string) (*sourceWatcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	source := &sourceWatcher{
		watcher: watcher, site: site, changes: make(chan struct{}, 1),
		errors: make(chan error, 1), done: make(chan struct{}),
	}
	if err := source.refreshSnippetSources(context.Background()); err != nil {
		// The initial build reports invalid configuration; no paths are valid yet.
		source.snippetSources = nil
	}
	if err := source.syncDirectories(); err != nil {
		return nil, errors.Join(err, watcher.Close())
	}
	return source, nil
}

func (source *sourceWatcher) refreshSnippetSources(ctx context.Context) error {
	snippets, err := generator.PreviewSnippetSources(ctx, source.site)
	if err != nil {
		return err
	}
	source.snippetSources = snippets
	return nil
}

func (source *sourceWatcher) syncDirectories() error {
	wanted := map[string]bool{source.site: true}
	for _, name := range []string{"content", "static", "themes"} {
		err := filepath.WalkDir(filepath.Join(source.site, name), func(name string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if entry.IsDir() {
				wanted[name] = true
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("enumerate source watches: %w", err)
		}
	}
	snippetDirectories := make(map[string]bool)
	for _, snippet := range source.snippetSources {
		for directory := filepath.ToSlash(filepath.Dir(filepath.FromSlash(snippet))); directory != "."; directory = filepath.ToSlash(filepath.Dir(directory)) {
			name := filepath.Join(source.site, filepath.FromSlash(directory))
			info, err := os.Lstat(name)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("inspect snippet watch directory %s: %w", name, err)
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				break
			}
			wanted[name] = true
			snippetDirectories[directory] = true
		}
	}
	source.snippetDirectories = snippetDirectories
	current := make(map[string]bool)
	for _, name := range source.watcher.WatchList() {
		current[name] = true
		if !wanted[name] {
			if err := source.watcher.Remove(name); err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
				return fmt.Errorf("remove source watch %s: %w", name, err)
			}
		}
	}
	for name := range wanted {
		if !current[name] {
			if err := source.watcher.Add(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("watch %s: %w", name, err)
			}
		}
	}
	return nil
}

func (source *sourceWatcher) watchesSource(relative string) bool {
	if watchesSource(relative) {
		return true
	}
	for _, snippet := range source.snippetSources {
		if relative == snippet || strings.HasPrefix(snippet, relative+"/") {
			return true
		}
	}
	return false
}

func (source *sourceWatcher) run(ctx context.Context) {
	source.runEvents(ctx, source.watcher.Events, source.watcher.Errors)
}

func (source *sourceWatcher) runEvents(ctx context.Context, events <-chan fsnotify.Event, watchErrors <-chan error) {
	defer close(source.done)
	var refreshTimer *time.Timer
	var refreshDue <-chan time.Time
	defer func() {
		if refreshTimer != nil {
			refreshTimer.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-refreshDue:
			refreshDue = nil
			if err := source.syncDirectories(); err != nil {
				source.errors <- err
				return
			}
			// A rebuild may have started before newly discovered directories were watched.
			select {
			case source.changes <- struct{}{}:
			default:
			}
		case event, ok := <-events:
			if !ok {
				source.errors <- fmt.Errorf("source watcher closed unexpectedly")
				return
			}
			relative, err := filepath.Rel(source.site, event.Name)
			if err != nil {
				source.errors <- err
				return
			}
			if relative == "." && event.Has(fsnotify.Remove|fsnotify.Rename) {
				source.errors <- fmt.Errorf("site directory moved or removed")
				return
			}
			relative = filepath.ToSlash(relative)
			if !source.watchesSource(relative) {
				continue
			}
			refresh := event.Has(fsnotify.Create | fsnotify.Remove | fsnotify.Rename)
			if relative == "cress.toml" {
				// The rebuild reports parse errors; a failed refresh preserves prior paths.
				if err := source.refreshSnippetSources(ctx); err == nil {
					refresh = true
				}
			}
			if refresh && refreshDue == nil {
				if refreshTimer == nil {
					refreshTimer = time.NewTimer(watchRefreshDelay)
				} else {
					refreshTimer.Reset(watchRefreshDelay)
				}
				refreshDue = refreshTimer.C
			}
			select {
			case source.changes <- struct{}{}:
			default:
			}
		case err, ok := <-watchErrors:
			if !ok {
				err = fmt.Errorf("source watcher error channel closed unexpectedly")
			}
			source.errors <- fmt.Errorf("source watching failed: %w", err)
			return
		}
	}
}

func (source *sourceWatcher) close() error {
	err := source.watcher.Close()
	<-source.done
	return err
}
