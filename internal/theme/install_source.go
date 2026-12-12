package theme

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxThemeArchiveSize  = 64 << 20
	themeDownloadTimeout = 2 * time.Minute
)

func readThemeArchive(ctx context.Context, source string, transport http.RoundTripper) ([]byte, error) {
	parsed, isURL, err := parseThemeURL(source)
	if err != nil {
		return nil, err
	}
	if !isURL {
		return readLocalThemeArchive(source)
	}
	return downloadThemeArchive(ctx, parsed, transport)
}

func readLocalThemeArchive(source string) (archive []byte, readErr error) {
	root, err := os.OpenRoot(filepath.Dir(source))
	if err != nil {
		return nil, fmt.Errorf("open theme archive directory: %w", err)
	}
	defer func() { readErr = errors.Join(readErr, root.Close()) }()
	name := filepath.Base(source)
	info, err := root.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("inspect theme archive %q: %w", source, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("theme archive %q must be a regular file", source)
	}
	if info.Size() > maxThemeArchiveSize {
		return nil, fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20)
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open theme archive %q: %w", source, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxThemeArchiveSize+1))
	closeErr := file.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, fmt.Errorf("read theme archive %q: %w", source, err)
	}
	if len(data) > maxThemeArchiveSize {
		return nil, fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20)
	}
	return data, nil
}

func parseThemeURL(source string) (*url.URL, bool, error) {
	parsed, err := url.Parse(source)
	if err != nil {
		return nil, false, fmt.Errorf("invalid theme archive source: %w", err)
	}
	if parsed.Scheme == "" || filepath.VolumeName(source) != "" {
		return nil, false, nil
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return nil, false, fmt.Errorf("theme archive URL must use HTTPS")
	}
	if parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return nil, false, fmt.Errorf("theme archive URL must have a host and must not contain credentials or a fragment")
	}
	return parsed, true, nil
}

func downloadThemeArchive(ctx context.Context, archiveURL *url.URL, transport http.RoundTripper) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create theme archive request: %w", err)
	}
	client := &http.Client{Transport: transport, Timeout: themeDownloadTimeout}
	client.CheckRedirect = func(request *http.Request, previous []*http.Request) error {
		if len(previous) >= 10 {
			return fmt.Errorf("too many redirects")
		}
		if !strings.EqualFold(request.URL.Scheme, "https") || request.URL.User != nil {
			return fmt.Errorf("theme archive redirects must remain on HTTPS without credentials")
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download theme archive: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		closeErr := response.Body.Close()
		return nil, errors.Join(fmt.Errorf("download theme archive: unexpected HTTP status %s", response.Status), closeErr)
	}
	if response.ContentLength > maxThemeArchiveSize {
		closeErr := response.Body.Close()
		return nil, errors.Join(fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20), closeErr)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxThemeArchiveSize+1))
	closeErr := response.Body.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return nil, fmt.Errorf("read downloaded theme archive: %w", err)
	}
	if len(data) > maxThemeArchiveSize {
		return nil, fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20)
	}
	return data, nil
}
