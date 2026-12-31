package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/cozybadgerde/cress/internal/console"
	"github.com/cozybadgerde/cress/internal/generator"
	"github.com/cozybadgerde/cress/internal/output"
)

const (
	// DefaultPort is the loopback port used unless explicitly overridden.
	DefaultPort     = 8080
	debounceDelay   = 100 * time.Millisecond
	retryDelay      = 500 * time.Millisecond
	headerTimeout   = 5 * time.Second
	shutdownTimeout = 5 * time.Second
	maxPort         = 65535
	loopbackHost    = "127.0.0.1"
)

// Options fixes draft and snippet visibility and terminal destinations.
type Options struct {
	Directory                        string
	Version                          string
	DevelopmentCompatibilityOverride *string
	Drafts                           bool
	IncludeSnippets                  bool
	Port                             int
	Output                           io.Writer
	Errors                           io.Writer
}

// Run serves isolated output until cancellation or a fatal preview failure.
func Run(ctx context.Context, options Options) (runErr error) {
	return run(ctx, options, generator.BuildPreview)
}

type buildFunc func(context.Context, generator.PreviewRequest) (generator.Result, error)

func run(ctx context.Context, options Options, build buildFunc) (runErr error) {
	if options.Port < 0 || options.Port > maxPort {
		return fmt.Errorf("preview port must be between 0 and %d", maxPort)
	}
	site, err := generator.ResolveSite(options.Directory)
	if err != nil {
		return err
	}
	runtime, err := startRuntime(ctx, options, build, site)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, runtime.close()) }()
	return runtime.serve(ctx)
}

const clockFormat = "15:04:05"

// formatDuration rounds to milliseconds, or to tenths of a second from one
// second up.
func formatDuration(elapsed time.Duration) string {
	if rounded := elapsed.Round(time.Millisecond); rounded < time.Second {
		return fmt.Sprintf("%d ms", rounded.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", elapsed.Round(100*time.Millisecond).Seconds())
}

type previewRuntime struct {
	options     Options
	out         *console.Printer
	errs        *console.Printer
	session     *output.Session
	watcher     *sourceWatcher
	cancelWatch context.CancelFunc
	listener    net.Listener
	pages       *pageServer
	server      *http.Server
	served      chan error
	address     string
	rebuilder   *rebuilder
	shown       shownWarnings
}

// shownWarnings holds the warnings already printed, so rebuilds report only
// changes.
type shownWarnings map[string]struct{}

// add records warnings and returns those not shown before, in order.
func (shown shownWarnings) add(warnings []string) []string {
	var fresh []string
	for _, warning := range warnings {
		if _, ok := shown[warning]; !ok {
			shown[warning] = struct{}{}
			fresh = append(fresh, warning)
		}
	}
	return fresh
}

// keep forgets warnings missing from current and returns how many it forgot.
func (shown shownWarnings) keep(current []string) int {
	present := make(map[string]struct{}, len(current))
	for _, warning := range current {
		present[warning] = struct{}{}
	}
	resolved := 0
	for warning := range shown {
		if _, ok := present[warning]; !ok {
			delete(shown, warning)
			resolved++
		}
	}
	return resolved
}

func startRuntime(ctx context.Context, options Options, build buildFunc, site string) (_ *previewRuntime, startErr error) {
	runtime := &previewRuntime{
		options: options, out: console.New(options.Output), errs: console.New(options.Errors),
		shown: shownWarnings{},
	}
	defer func() {
		if startErr != nil {
			startErr = errors.Join(startErr, runtime.close())
		}
	}()

	session, err := output.NewSession(site)
	if err != nil {
		return nil, err
	}
	runtime.session = session

	runtime.watcher, err = newSourceWatcher(site)
	if err != nil {
		return nil, fmt.Errorf("start source watching: %w", err)
	}
	watchCtx, cancelWatch := context.WithCancel(ctx)
	runtime.cancelWatch = cancelWatch
	go runtime.watcher.run(watchCtx)

	var listenConfig net.ListenConfig
	runtime.listener, err = listenConfig.Listen(ctx, "tcp4", net.JoinHostPort(loopbackHost, strconv.Itoa(options.Port)))
	if err != nil {
		return nil, fmt.Errorf("listen for preview: %w", err)
	}
	runtime.pages = &pageServer{}
	request := generator.PreviewRequest{
		Version: options.Version, Drafts: options.Drafts,
		DevelopmentCompatibilityOverride: options.DevelopmentCompatibilityOverride,
		IncludeSnippets:                  options.IncludeSnippets, Session: session,
	}
	result, err := build(ctx, request)
	runtime.shown.add(result.Warnings)
	if reportErr := runtime.errs.Warnings(result.Warnings); reportErr != nil || err != nil {
		return nil, errors.Join(err, reportErr)
	}
	runtime.pages.root, err = os.OpenRoot(filepath.Join(session.Directory(), "public"))
	if err != nil {
		return nil, err
	}
	runtime.pages.prefix = result.Prefix
	runtime.server = &http.Server{Handler: runtime.pages, ReadHeaderTimeout: headerTimeout}
	runtime.served = make(chan error, 1)
	go func() { runtime.served <- runtime.server.Serve(runtime.listener) }()
	runtime.address = "http://" + runtime.listener.Addr().String()
	if err := runtime.reportStart(result.Pages, session.Directory()); err != nil {
		return nil, err
	}
	runtime.rebuilder = &rebuilder{
		build: build, request: request, pages: runtime.pages,
		directory: filepath.Join(session.Directory(), "public"), token: result.Token,
	}
	return runtime, nil
}

func (runtime *previewRuntime) reportStart(pages int, directory string) error {
	drafts, snippets := "excluded (--include-drafts includes them)", "excluded (--include-snippets includes them)"
	if runtime.options.Drafts {
		drafts = "included"
	}
	if runtime.options.IncludeSnippets {
		snippets = "included"
	}
	out := runtime.out
	return errors.Join(
		out.Success("Preview ready: %s", console.Count(pages, "page", "pages")),
		out.Line(""),
		out.Line("  URL       %s", out.Bold(runtime.url())),
		out.Line("  Drafts    %s", drafts),
		out.Line("  Snippets  %s", snippets),
		out.Line(""),
		out.Line("%s", out.Dim("Refresh the browser after each rebuild. Press Ctrl-C to stop.")),
		out.Line("%s", out.Dim("Temporary output: "+directory+" (removed on stop)")),
	)
}

func (runtime *previewRuntime) url() string {
	return runtime.address + runtime.pages.prefix
}

func (runtime *previewRuntime) close() error {
	var closeErr error
	if runtime.server != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		shutdownErr := runtime.server.Shutdown(shutdownCtx)
		cancel()
		if shutdownErr != nil {
			shutdownErr = errors.Join(shutdownErr, runtime.server.Close())
		}
		serveErr := <-runtime.served
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		closeErr = errors.Join(closeErr, shutdownErr, serveErr)
	} else if runtime.listener != nil {
		closeErr = errors.Join(closeErr, runtime.listener.Close())
	}
	if runtime.pages != nil {
		runtime.pages.mu.Lock()
		if runtime.pages.root != nil {
			closeErr = errors.Join(closeErr, runtime.pages.root.Close())
			runtime.pages.root = nil
		}
		runtime.pages.mu.Unlock()
	}
	if runtime.cancelWatch != nil {
		runtime.cancelWatch()
	}
	if runtime.watcher != nil {
		closeErr = errors.Join(closeErr, runtime.watcher.close())
	}
	if runtime.session != nil {
		closeErr = errors.Join(closeErr, runtime.session.Close())
	}
	return closeErr
}

func (runtime *previewRuntime) serve(ctx context.Context) error {
	timer := time.NewTimer(debounceDelay)
	timer.Stop()
	defer timer.Stop()
	var due <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case watchErr := <-runtime.watcher.errors:
			return watchErr
		case serveErr := <-runtime.served:
			runtime.served <- serveErr
			return fmt.Errorf("preview server stopped unexpectedly: %w", serveErr)
		case <-runtime.watcher.changes:
			timer.Reset(debounceDelay)
			due = timer.C
		case <-due:
			due = nil
			started := time.Now()
			outcome := runtime.rebuilder.rebuild(ctx)
			elapsed, at := time.Since(started), started.Format(clockFormat)
			if outcome.stopped {
				return outcome.err
			}
			next, buildErr := outcome.result, outcome.err
			if outcome.prefixChanged {
				out := runtime.out
				if err := out.Line("%s  URL changed: %s", out.Dim(at), out.Bold(runtime.url())); err != nil {
					return errors.Join(buildErr, err)
				}
			}
			if err := runtime.errs.Warnings(runtime.shown.add(next.Warnings)); err != nil {
				return errors.Join(buildErr, err)
			}
			if buildErr != nil {
				var report error
				if errors.Is(buildErr, output.ErrBusy) {
					report = runtime.errs.Warnings([]string{"rebuild at " + at + " is waiting for another Cress build; retrying"})
					timer.Reset(retryDelay)
					due = timer.C
				} else {
					report = runtime.errs.Error(fmt.Errorf("rebuild at %s failed; still serving the last successful build\n%w", at, buildErr))
				}
				if report != nil {
					return report
				}
			} else if err := runtime.reportRebuild(rebuildReport{
				at: at, pages: next.Pages, elapsed: elapsed, resolved: runtime.shown.keep(next.Warnings),
			}); err != nil {
				return err
			}
		}
	}
}

type rebuildReport struct {
	at       string
	pages    int
	elapsed  time.Duration
	resolved int
}

func (runtime *previewRuntime) reportRebuild(report rebuildReport) error {
	out := runtime.out
	message := out.MarkSuccess("Rebuilt " + console.Count(report.pages, "page", "pages") + " in " + formatDuration(report.elapsed))
	if report.resolved > 0 {
		message += out.Dim(", " + console.Count(report.resolved, "warning", "warnings") + " resolved")
	}
	return out.Line("%s  %s", out.Dim(report.at), message)
}

// rebuildOutcome reports one rebuild. When stopped, err is the run result;
// otherwise err is the build error and the verified output stays served.
type rebuildOutcome struct {
	result        generator.Result
	err           error
	stopped       bool
	prefixChanged bool
}

type rebuilder struct {
	build     buildFunc
	request   generator.PreviewRequest
	pages     *pageServer
	directory string
	token     string
}

// rebuild generates and adopts new output under the page write lock, because
// the served filesystem's lifetime depends on it.
func (r *rebuilder) rebuild(ctx context.Context) rebuildOutcome {
	r.pages.mu.Lock()
	defer r.pages.mu.Unlock()
	next, buildErr := r.build(ctx, r.request)
	if ctx.Err() != nil {
		return rebuildOutcome{stopped: true}
	}
	if next.Token == "" {
		closeErr := r.pages.root.Close()
		r.pages.root = nil
		return rebuildOutcome{stopped: true, err: errors.Join(fmt.Errorf("preview stopped: no verified usable output: %w", buildErr), closeErr)}
	}
	previousPrefix := r.pages.prefix
	if next.Token != r.token {
		if err := r.pages.replaceRoot(r.directory); err != nil {
			return rebuildOutcome{stopped: true, err: err}
		}
		r.pages.prefix, r.token = next.Prefix, next.Token
	}
	return rebuildOutcome{result: next, err: buildErr, prefixChanged: r.pages.prefix != previousPrefix}
}
