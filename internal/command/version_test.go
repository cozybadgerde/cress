package command_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/command"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func releaseResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func TestVersionCheckSelectsHighestStableAcrossPages(t *testing.T) {
	firstPage := make([]map[string]any, 100)
	for i := range firstPage {
		firstPage[i] = map[string]any{"tag_name": "v1.0.0", "draft": false, "prerelease": false}
	}
	firstPage[0]["tag_name"] = "v1.2.1"
	data, err := json.Marshal(firstPage)
	if err != nil {
		t.Fatal(err)
	}
	pages := []string{
		string(data),
		`[{"tag_name":"v1.1.9","draft":false,"prerelease":false},
		  {"tag_name":"v1.3.0-rc.1","draft":false,"prerelease":true},
		  {"tag_name":"v9.0.0","draft":true,"prerelease":false},
		  {"tag_name":"v99.0.0-rc.1","draft":false,"prerelease":false},
		  {"tag_name":"v2.0","draft":false,"prerelease":false},
		  {"tag_name":"v1.3.0+build.1","draft":false,"prerelease":false}]`,
	}
	requests := 0
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Method != http.MethodGet || req.URL.Host != "api.github.com" ||
			req.URL.Path != "/repos/cozybadgerde/cress/releases" ||
			req.URL.Query().Get("per_page") != "100" ||
			req.URL.Query().Get("page") != fmt.Sprint(requests) || requests > len(pages) {
			t.Fatalf("unexpected request %d: %s %s", requests, req.Method, req.URL)
		}
		return releaseResponse(http.StatusOK, pages[requests-1]), nil
	})
	var output bytes.Buffer
	cmd := command.NewCommand(command.Deps{
		Version: "1.2.0", Output: &output, Errors: &output, VersionCheckTransport: transport,
	})
	if err := cmd.Run(context.Background(), []string{"cress", "version", "--check"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Installed: 1.2.0", "Latest stable: v1.3.0+build.1",
		"https://github.com/cozybadgerde/cress/releases/tag/v1.3.0+build.1",
		"A newer stable release is available.",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("missing %q in %q", want, output.String())
		}
	}
	if requests != 2 {
		t.Fatalf("got %d requests, want 2", requests)
	}
}

func TestVersionCheckComparison(t *testing.T) {
	const body = `[{"tag_name":"v1.2.0","draft":false,"prerelease":false}]`
	tests := []struct {
		version, want string
	}{
		{"1.1.0", "A newer stable release is available."},
		{"v1.2.0-rc.1", "A newer stable release is available."},
		{"1.2.0+local", "No newer stable release is available."},
		{"1.3.0-rc.1", "No newer stable release is available."},
		{"dev", "Cannot compare the installed version."},
		{"1.2", "Cannot compare the installed version."},
	}
	for _, test := range tests {
		t.Run(test.version, func(t *testing.T) {
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{
				Version: test.version, Output: &output, Errors: &output,
				VersionCheckTransport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return releaseResponse(http.StatusOK, body), nil
				}),
			})
			if err := cmd.Run(context.Background(), []string{"cress", "version", "--check"}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), test.want) {
				t.Fatalf("output = %q, want %q", output.String(), test.want)
			}
		})
	}
}

func TestVersionCheckErrors(t *testing.T) {
	tests := []struct {
		name, body, want string
		status           int
		transportErr     error
	}{
		{"network", "", "offline", 0, errors.New("offline")},
		{"rate limit", "", "403 Forbidden", http.StatusForbidden, nil},
		{"malformed JSON", `{`, "invalid release response", http.StatusOK, nil},
		{"null", `null`, "invalid release response", http.StatusOK, nil},
		{"missing status", `[{"tag_name":"v1.0.0"}]`, "missing publication status", http.StatusOK, nil},
		{"no stable release", `[{"tag_name":"v1.0.0-rc.1","draft":false,"prerelease":true}]`, "no published stable", http.StatusOK, nil},
		{"oversized response", strings.Repeat("x", 2<<20+1), "response size limit", http.StatusOK, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{
				Version: "1.0.0", Output: &output, Errors: &output,
				VersionCheckTransport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					if test.transportErr != nil {
						return nil, test.transportErr
					}
					return releaseResponse(test.status, test.body), nil
				}),
			})
			err := cmd.Run(context.Background(), []string{"cress", "version", "--check"})
			if err == nil || !strings.Contains(err.Error(), test.want) || output.Len() != 0 {
				t.Fatalf("error = %v; output = %q, want %q", err, output.String(), test.want)
			}
		})
	}
}

func TestVersionCheckFailsWhenLaterPageFails(t *testing.T) {
	firstPage := "[" + strings.Repeat(`{"tag_name":"v1.0.0","draft":false,"prerelease":false},`, 99) +
		`{"tag_name":"v1.0.0","draft":false,"prerelease":false}]`
	var output bytes.Buffer
	cmd := command.NewCommand(command.Deps{
		Version: "1.0.0", Output: &output, Errors: &output,
		VersionCheckTransport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Query().Get("page") == "1" {
				return releaseResponse(http.StatusOK, firstPage), nil
			}
			return releaseResponse(http.StatusServiceUnavailable, ""), nil
		}),
	})
	err := cmd.Run(context.Background(), []string{"cress", "version", "--check"})
	if err == nil || !strings.Contains(err.Error(), "503 Service Unavailable") || output.Len() != 0 {
		t.Fatalf("error = %v; output = %q", err, output.String())
	}
}

func TestVersionCheckHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var output bytes.Buffer
	cmd := command.NewCommand(command.Deps{
		Version: "1.0.0", Output: &output, Errors: &output,
		VersionCheckTransport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, req.Context().Err()
		}),
	})
	err := cmd.Run(ctx, []string{"cress", "version", "--check"})
	if !errors.Is(err, context.Canceled) || output.Len() != 0 {
		t.Fatalf("error = %v; output = %q", err, output.String())
	}
}

func TestVersionOfflineAndDisabled(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		disabled bool
		want     string
		wantErr  bool
	}{
		{"root version", []string{"--version"}, false, "cress version dev", false},
		{"version", []string{"version"}, false, "cress version dev", false},
		{"version disabled", []string{"version"}, true, "cress version dev", false},
		{"check disabled", []string{"version", "--check"}, true, "update the container image", true},
		{"extra argument", []string{"version", "--check", "extra"}, false, "accepts no arguments", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{
				Version: "dev", Output: &output, Errors: &output, DisableVersionCheck: test.disabled,
				VersionCheckTransport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					t.Fatal("unexpected network request")
					return nil, nil
				}),
			})
			err := cmd.Run(context.Background(), append([]string{"cress"}, test.args...))
			if test.wantErr {
				if err == nil || !strings.Contains(err.Error(), test.want) || output.Len() != 0 {
					t.Fatalf("error = %v; output = %q", err, output.String())
				}
			} else if err != nil || !strings.Contains(output.String(), test.want) {
				t.Fatalf("error = %v; output = %q", err, output.String())
			}
		})
	}
}
