package preview

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func BenchmarkSourceWatchRefresh(b *testing.B) {
	for _, directories := range []int{100, 1000} {
		for _, burst := range []int{1, 20} {
			b.Run(fmt.Sprintf("directories-%d/refreshes-%d", directories, burst), func(b *testing.B) {
				site := b.TempDir()
				for index := range directories {
					name := filepath.Join(site, "content", fmt.Sprintf("section-%04d", index))
					if err := os.MkdirAll(name, 0o700); err != nil {
						b.Fatal(err)
					}
				}
				watcher, err := newSourceWatcher(site)
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() {
					if err := watcher.watcher.Close(); err != nil {
						b.Error(err)
					}
				})
				b.ResetTimer()
				for range b.N {
					for range burst {
						if err := watcher.syncDirectories(); err != nil {
							b.Fatal(err)
						}
					}
				}
				b.ReportMetric(float64(burst), "refreshes/op")
			})
		}
	}
}

func BenchmarkSourceWatchEventBurst(b *testing.B) {
	for _, directories := range []int{100, 1000} {
		b.Run(fmt.Sprintf("directories-%d", directories), func(b *testing.B) {
			site := b.TempDir()
			for index := range directories {
				if err := os.MkdirAll(filepath.Join(site, "content", fmt.Sprintf("section-%04d", index)), 0o700); err != nil {
					b.Fatal(err)
				}
			}
			watcher, err := newSourceWatcher(site)
			if err != nil {
				b.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			events := make(chan fsnotify.Event)
			go watcher.runEvents(ctx, events, nil)
			b.Cleanup(func() {
				cancel()
				if err := watcher.close(); err != nil {
					b.Error(err)
				}
			})
			event := fsnotify.Event{Name: filepath.Join(site, "content", "synthetic"), Op: fsnotify.Create}
			b.ResetTimer()
			for range b.N {
				for range 20 {
					select {
					case events <- event:
					case err := <-watcher.errors:
						b.Fatal(err)
					}
				}
				waitBenchmarkQuiet(b, watcher)
			}
			b.ReportMetric(20, "events/op")
		})
	}
}

func waitBenchmarkQuiet(b *testing.B, watcher *sourceWatcher) {
	b.Helper()
	timer := time.NewTimer(75 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-watcher.changes:
			timer.Reset(75 * time.Millisecond)
		case err := <-watcher.errors:
			b.Fatal(err)
		case <-timer.C:
			return
		}
	}
}
