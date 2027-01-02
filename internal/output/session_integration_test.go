package output

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestSession(t *testing.T, site string) *Session {
	t.Helper()
	session, err := NewSession(site)
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	return session
}

// assertPreservedSession checks that unverifiable output survives Close, then removes it.
func assertPreservedSession(t *testing.T, session *Session) {
	t.Helper()
	if err := session.Close(); err == nil || !strings.Contains(err.Error(), session.directory) {
		t.Fatalf("unverifiable session was not preserved: %v", err)
	}
	if _, err := os.Lstat(session.directory); err != nil {
		t.Fatalf("preserved session disappeared: %v", err)
	}
	if err := os.RemoveAll(session.directory); err != nil {
		t.Fatal(err)
	}
}

func TestSessionIsolationAndCleanup(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	if err := os.Mkdir(filepath.Join(site, "public"), directoryMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "public/keep"), []byte("deployable"), fileMode); err != nil {
		t.Fatal(err)
	}
	first, second := newTestSession(t, site), newTestSession(t, site)
	if first.directory == second.directory {
		t.Fatal("sessions share a target")
	}
	for _, session := range []*Session{first, second} {
		info, err := os.Stat(session.directory)
		if err != nil || info.Mode().Perm() != privateMode {
			t.Fatalf("nonprivate session: %v, %v", info, err)
		}
		token, err := session.Attempt(context.Background(), func(writer *Writer) error {
			return writer.Write(context.Background(), []File{preparedFile("index.html", session.directory)})
		})
		if err != nil || !validToken(token) {
			t.Fatalf("generate: %s, %v", token, err)
		}
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(first.directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orderly shutdown retained session: %v", err)
	}
	assertFile(t, second.directory, "public/index.html", second.directory)
	assertFile(t, site, "public/keep", "deployable")
}

func TestSessionPublicationFailureUsability(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, failure := range []string{"publish", "restore", "cleanup"} {
		t.Run(failure, func(t *testing.T) {
			site := t.TempDir()
			session := newTestSession(t, site)
			first, err := session.Attempt(context.Background(), func(writer *Writer) error {
				return writer.Write(context.Background(), []File{preparedFile("index.html", "old")})
			})
			if err != nil {
				t.Fatal(err)
			}
			token, err := session.Attempt(context.Background(), func(writer *Writer) error {
				writer.rename = func(old, new string) error {
					if ((failure == "publish" || failure == "restore") && strings.Contains(old, "/stage-")) ||
						(failure == "restore" && strings.Contains(old, "/backup-")) {
						return errInjected
					}
					return writer.root.Rename(old, new)
				}
				if failure == "cleanup" {
					writer.removeAll = func(string) error { return errInjected }
				}
				return writer.Write(context.Background(), []File{preparedFile("index.html", "new")})
			})
			if !errors.Is(err, errInjected) {
				t.Fatalf("failure hidden: %v", err)
			}
			switch failure {
			case "publish":
				if token != first {
					t.Fatal("restored output was not usable")
				}
				assertFile(t, session.directory, "public/index.html", "old")
			case "cleanup":
				if !validToken(token) || token == first {
					t.Fatal("confirmed new output was not usable")
				}
				assertFile(t, session.directory, "public/index.html", "new")
			case "restore":
				if token != "" {
					t.Fatal("failed restoration reported usable output")
				}
				assertPreservedSession(t, session)
			}
		})
	}
}

func TestSessionBusyAttemptRetainsVerifiedOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	session := newTestSession(t, site)
	token, err := session.Attempt(context.Background(), func(writer *Writer) error {
		return writer.Write(context.Background(), []File{preparedFile("index.html", "old")})
	})
	if err != nil {
		t.Fatal(err)
	}
	writer := acquireWriter(t, site)
	got, err := session.Attempt(context.Background(), func(*Writer) error {
		t.Fatal("busy attempt generated anyway")
		return nil
	})
	if !errors.Is(err, ErrBusy) || got != token {
		t.Fatalf("contention lost usable output: %s, %v", got, err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSessionAttemptReleasesSiteLockOnFailure(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, failure := range []string{"generation", "target"} {
		t.Run(failure, func(t *testing.T) {
			site := t.TempDir()
			session := newTestSession(t, site)
			if failure == "target" {
				if err := os.Chmod(session.directory, directoryMode); err != nil { // #nosec G302 -- deliberately invalid session mode
					t.Fatal(err)
				}
			}
			token, err := session.Attempt(context.Background(), func(writer *Writer) error {
				if failure == "target" {
					t.Fatal("generation ran against an invalid session target")
				}
				other, err := Acquire(context.Background(), site)
				if err == nil {
					t.Error("session generation did not hold the site lock")
					if err := other.Close(); err != nil {
						t.Error(err)
					}
				} else if !errors.Is(err, ErrBusy) {
					t.Fatalf("unexpected contention error: %v", err)
				}
				if err := writer.Write(context.Background(), []File{preparedFile("index.html", "preview")}); err != nil {
					t.Fatal(err)
				}
				return errInjected
			})
			if err == nil {
				t.Fatal("attempt failure was hidden")
			}
			if failure == "generation" {
				if !errors.Is(err, errInjected) || !validToken(token) {
					t.Fatalf("generation error lost verified output: %s, %v", token, err)
				}
				assertFile(t, session.directory, "public/index.html", "preview")
			} else if token != "" {
				t.Fatal("invalid target reported usable output")
			} else {
				assertPreservedSession(t, session)
			}
			writer := acquireWriter(t, site)
			if err := writer.Write(context.Background(), []File{preparedFile("index.html", "deployable")}); err != nil {
				t.Fatal(err)
			}
			assertFile(t, site, "public/index.html", "deployable")
		})
	}
}
