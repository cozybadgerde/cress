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
	wanted, err := discoverSourceDirectories(source.site)
	if err != nil {
		return err
	}
	snippetDirectories, err := source.addSnippetDirectories(wanted)
	if err != nil {
		return err
	}
	source.snippetDirectories = snippetDirectories
	return source.reconcileWatches(wanted)
}

func discoverSourceDirectories(site string) (map[string]bool, error) {
	wanted := map[string]bool{site: true}
	for _, name := range []string{"content", "static", "themes"} {
		err := filepath.WalkDir(filepath.Join(site, name), func(name string, entry fs.DirEntry, err error) error {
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
			return nil, fmt.Errorf("enumerate source watches: %w", err)
		}
	}
	return wanted, nil
}

// addSnippetDirectories adds existing real parent directories of snippet
// sources to wanted and returns them as site-relative slash paths.
func (source *sourceWatcher) addSnippetDirectories(wanted map[string]bool) (map[string]bool, error) {
	snippetDirectories := make(map[string]bool)
	for _, snippet := range source.snippetSources {
		for directory := filepath.ToSlash(filepath.Dir(filepath.FromSlash(snippet))); directory != "."; directory = filepath.ToSlash(filepath.Dir(directory)) {
			name := filepath.Join(source.site, filepath.FromSlash(directory))
			info, err := os.Lstat(name)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("inspect snippet watch directory %s: %w", name, err)
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				break
			}
			wanted[name] = true
			snippetDirectories[directory] = true
		}
	}
	return snippetDirectories, nil
}

func (source *sourceWatcher) reconcileWatches(wanted map[string]bool) error {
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
	var refresh refreshSchedule
	defer refresh.stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-refresh.due:
			refresh.due = nil
			if err := source.syncDirectories(); err != nil {
				source.errors <- err
				return
			}
			// A rebuild may have started before newly discovered directories were watched.
			source.notifyChange()
		case event, ok := <-events:
			if !ok {
				source.errors <- fmt.Errorf("source watcher closed unexpectedly")
				return
			}
			action, err := source.inspectEvent(ctx, event)
			if err != nil {
				source.errors <- err
				return
			}
			if action == ignoreEvent {
				continue
			}
			if action == refreshWatches {
				refresh.schedule()
			}
			source.notifyChange()
		case err, ok := <-watchErrors:
			if !ok {
				err = fmt.Errorf("source watcher error channel closed unexpectedly")
			}
			source.errors <- fmt.Errorf("source watching failed: %w", err)
			return
		}
	}
}

type eventAction int

const (
	ignoreEvent eventAction = iota
	rebuildSite
	refreshWatches
)

// inspectEvent classifies an event and reloads snippet sources after
// configuration changes.
func (source *sourceWatcher) inspectEvent(ctx context.Context, event fsnotify.Event) (eventAction, error) {
	relative, err := filepath.Rel(source.site, event.Name)
	if err != nil {
		return ignoreEvent, err
	}
	if relative == "." && event.Has(fsnotify.Remove|fsnotify.Rename) {
		return ignoreEvent, fmt.Errorf("site directory moved or removed")
	}
	relative = filepath.ToSlash(relative)
	if !source.watchesSource(relative) {
		return ignoreEvent, nil
	}
	action := rebuildSite
	if event.Has(fsnotify.Create | fsnotify.Remove | fsnotify.Rename) {
		action = refreshWatches
	}
	if relative == "cress.toml" {
		// The rebuild reports parse errors; a failed refresh preserves prior paths.
		if err := source.refreshSnippetSources(ctx); err == nil {
			action = refreshWatches
		}
	}
	return action, nil
}

func (source *sourceWatcher) notifyChange() {
	select {
	case source.changes <- struct{}{}:
	default:
	}
}

// refreshSchedule delays one watch refresh so event bursts share a directory scan.
type refreshSchedule struct {
	timer *time.Timer
	due   <-chan time.Time
}

func (schedule *refreshSchedule) schedule() {
	if schedule.due != nil {
		return
	}
	if schedule.timer == nil {
		schedule.timer = time.NewTimer(watchRefreshDelay)
	} else {
		schedule.timer.Reset(watchRefreshDelay)
	}
	schedule.due = schedule.timer.C
}

func (schedule *refreshSchedule) stop() {
	if schedule.timer != nil {
		schedule.timer.Stop()
	}
}

func (source *sourceWatcher) close() error {
	err := source.watcher.Close()
	<-source.done
	return err
}
