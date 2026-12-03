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
	Directory       string
	Version         string
	Drafts          bool
	IncludeSnippets bool
	Port            int
	Output          io.Writer
	Errors          io.Writer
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
	site, err := filepath.Abs(options.Directory)
	if err != nil {
		return err
	}
	site, err = filepath.EvalSymlinks(site)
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

type previewRuntime struct {
	options     Options
	session     *output.Session
	watcher     *sourceWatcher
	cancelWatch context.CancelFunc
	listener    net.Listener
	pages       *pageServer
	server      *http.Server
	served      chan error
	address     string
	mode        string
	rebuilder   *rebuilder
}

func startRuntime(ctx context.Context, options Options, build buildFunc, site string) (_ *previewRuntime, startErr error) {
	runtime := &previewRuntime{options: options}
	defer func() {
		if startErr != nil {
			startErr = errors.Join(startErr, runtime.close())
		}
	}()

	session, warnings, err := output.NewSession(ctx, site)
	runtime.session = session
	if reportErr := reportWarnings(options.Errors, warnings); reportErr != nil {
		return nil, errors.Join(err, reportErr)
	}
	if err != nil {
		return nil, err
	}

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
		IncludeSnippets: options.IncludeSnippets, Session: session,
	}
	result, err := build(ctx, request)
	if reportErr := reportWarnings(options.Errors, result.Warnings); reportErr != nil || err != nil {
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
	runtime.mode = "drafts excluded"
	if options.Drafts {
		runtime.mode = "drafts included"
	}
	if options.IncludeSnippets {
		runtime.mode += ", snippets included"
	} else {
		runtime.mode += ", snippets excluded"
	}
	if _, err := fmt.Fprintf(options.Output, "Preview %s%s (%s). Refresh manually; Ctrl-C to stop.\n", runtime.address, runtime.pages.prefix, runtime.mode); err != nil {
		return nil, err
	}
	runtime.rebuilder = &rebuilder{
		build: build, request: request, pages: runtime.pages,
		directory: filepath.Join(session.Directory(), "public"), token: result.Token,
	}
	return runtime, nil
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
			outcome := runtime.rebuilder.rebuild(ctx)
			if outcome.stopped {
				return outcome.err
			}
			next, buildErr := outcome.result, outcome.err
			if outcome.prefixChanged {
				if _, err := fmt.Fprintf(runtime.options.Output, "Preview URL changed: %s%s (%s).\n", runtime.address, runtime.pages.prefix, runtime.mode); err != nil {
					return errors.Join(buildErr, err)
				}
			}
			if err := reportWarnings(runtime.options.Errors, next.Warnings); err != nil {
				return errors.Join(buildErr, err)
			}
			if buildErr != nil {
				message := "rebuild failed; serving verified output: "
				if errors.Is(buildErr, output.ErrBusy) {
					message = "rebuild blocked; retry pending: "
					timer.Reset(retryDelay)
					due = timer.C
				}
				if _, err := fmt.Fprintln(runtime.options.Errors, message+buildErr.Error()); err != nil {
					return err
				}
			} else if _, err := fmt.Fprintf(runtime.options.Output, "Rebuilt %d page(s): %s%s (%s).\n", next.Pages, runtime.address, runtime.pages.prefix, runtime.mode); err != nil {
				return err
			}
		}
	}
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

func reportWarnings(writer io.Writer, warnings []string) error {
	for _, warning := range warnings {
		if _, err := fmt.Fprintln(writer, "warning: "+warning); err != nil {
			return err
		}
	}
	return nil
}
