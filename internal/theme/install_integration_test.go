package theme

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/output"
)

func TestPrepareAndInstallThemeArchive_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	archivePath := writeThemeArchive(t, site, validThemeArchive())
	prepared, warnings, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "1.2.0", Language: "en",
	})
	if err != nil || len(warnings) != 0 {
		t.Fatalf("warnings=%v error=%v", warnings, err)
	}
	if prepared.Name() != "demo" {
		t.Fatalf("prepared name = %q", prepared.Name())
	}
	if err := Install(context.Background(), prepared, InstallOptions{
		Site: site, Confirm: func(string, bool) (bool, error) { return true, nil },
	}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"theme.json":            validManifest,
		"templates/page.gohtml": "Page",
		"public/site.css":       "body {}",
		"locales/en.toml":       "not_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
	} {
		data, err := os.ReadFile(filepath.Join(site, "themes", "demo", filepath.FromSlash(name)))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, error=%v; want %q", name, data, err, want)
		}
	}
}

func TestPrepareInstallRejectsInvalidPresentation_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, test := range []struct {
		name   string
		mutate func(map[string]string)
		want   string
	}{
		{
			name: "invalid template",
			mutate: func(files map[string]string) {
				files["demo/templates/page.gohtml"] = "{{"
			},
			want: "parse theme demo template page.gohtml",
		},
		{
			name: "empty required template",
			mutate: func(files map[string]string) {
				files["demo/templates/404.gohtml"] = " \n"
			},
			want: "required template 404.gohtml",
		},
		{
			name: "missing required template",
			mutate: func(files map[string]string) {
				delete(files, "demo/templates/list.gohtml")
			},
			want: "missing required templates/list.gohtml",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			site := t.TempDir()
			existing := filepath.Join(site, "themes", "demo", "keep.txt")
			if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(existing, []byte("previous"), 0o644); err != nil {
				t.Fatal(err)
			}
			files := validThemeArchive()
			test.mutate(files)
			archive := writeThemeArchive(t, t.TempDir(), files)
			prepared, _, err := PrepareInstall(context.Background(), InstallRequest{
				Source: archive, Version: "1.2.0", Language: "en",
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("invalid theme preparation returned %v; want %q", err, test.want)
			}
			prompted := false
			err = Install(context.Background(), prepared, InstallOptions{
				Site: site, Confirm: func(string, bool) (bool, error) {
					prompted = true
					return true, nil
				},
			})
			if err == nil || prompted {
				t.Fatalf("invalid theme installation returned %v; prompted=%v", err, prompted)
			}
			if data, err := os.ReadFile(existing); err != nil || string(data) != "previous" {
				t.Fatalf("invalid theme changed previous installation: %q, %v", data, err)
			}
		})
	}
}

func TestPrepareInstallWarnsForMissingLabels_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	files := validThemeArchive()
	files["demo/locales/en.toml"] = "more = 'More'\nnot_found_title = 'Not found'\nnot_found_message = ''\n"
	archive := writeThemeArchive(t, t.TempDir(), files)
	prepared, warnings, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archive, Version: "1.2.0", Language: "es",
	})
	if err != nil || prepared.Name() != "demo" || len(warnings) != 3 {
		t.Fatalf("prepared=%q warnings=%v error=%v", prepared.Name(), warnings, err)
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "using English") || !strings.Contains(joined, "using a placeholder") {
		t.Fatalf("missing fallback diagnostics: %s", joined)
	}
	for _, language := range []string{"en", "es"} {
		t.Run("invalid "+language, func(t *testing.T) {
			invalid := validThemeArchive()
			invalid["demo/locales/"+language+".toml"] = "broken = ["
			archive := writeThemeArchive(t, t.TempDir(), invalid)
			if _, _, err := PrepareInstall(context.Background(), InstallRequest{
				Source: archive, Version: "1.2.0", Language: "es",
			}); err == nil {
				t.Fatal("invalid locale accepted")
			}
		})
	}
}

func TestInitAndInstallThemeDirectorySafety_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	prepared := prepareValidTheme(t, t.TempDir())
	for _, operation := range []struct {
		name string
		run  func(string) error
	}{
		{name: "init", run: func(site string) error {
			return Init(context.Background(), site, "demo")
		}},
		{name: "install", run: func(site string) error {
			return Install(context.Background(), prepared, InstallOptions{
				Site: site, Confirm: func(string, bool) (bool, error) { return true, nil },
			})
		}},
	} {
		for _, kind := range []string{"absent", "directory", "file", "symlink"} {
			t.Run(operation.name+"/"+kind, func(t *testing.T) {
				site := t.TempDir()
				themes := filepath.Join(site, "themes")
				switch kind {
				case "directory":
					if err := os.Mkdir(themes, 0o755); err != nil {
						t.Fatal(err)
					}
				case "file":
					if err := os.WriteFile(themes, []byte("keep"), 0o644); err != nil {
						t.Fatal(err)
					}
				case "symlink":
					if err := os.Symlink(t.TempDir(), themes); err != nil {
						t.Fatal(err)
					}
				}
				err := operation.run(site)
				if kind == "file" || kind == "symlink" {
					if err == nil || !strings.Contains(err.Error(), "themes must be a real directory") {
						t.Fatalf("%s accepted %s: %v", operation.name, kind, err)
					}
					if kind == "file" {
						if data, err := os.ReadFile(themes); err != nil || string(data) != "keep" {
							t.Fatalf("%s changed themes file: %q, %v", operation.name, data, err)
						}
					} else if _, err := os.Stat(filepath.Join(themes, "demo")); !os.IsNotExist(err) {
						t.Fatalf("%s changed symlink target: %v", operation.name, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(themes, "demo", "theme.json")); err != nil {
					t.Fatalf("%s did not create theme: %v", operation.name, err)
				}
			})
		}
	}
}

func TestInstallRequiresApprovalForNewThemeAndRechecksDestination_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	prepared := prepareValidTheme(t, site)
	if err := Install(context.Background(), prepared, InstallOptions{Site: site}); err == nil ||
		!strings.Contains(err.Error(), "requires interactive confirmation") {
		t.Fatalf("new installation without confirmation returned %v", err)
	}
	err := Install(context.Background(), prepared, InstallOptions{
		Site: site,
		Confirm: func(destination string, existing bool) (bool, error) {
			if existing || !filepath.IsAbs(destination) || filepath.Base(destination) != "demo" {
				t.Fatalf("confirmation requested for %q, existing=%v", destination, existing)
			}
			if err := os.Mkdir(destination, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(destination, "keep"), []byte("user"), 0o644); err != nil {
				t.Fatal(err)
			}
			return true, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "changed during confirmation") {
		t.Fatalf("changed destination returned %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(site, "themes", "demo", "keep")); err != nil || string(data) != "user" {
		t.Fatalf("changed destination was not preserved: %q, %v", data, err)
	}
}

func TestInstallRefusesSiteLockContention_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	prepared := prepareValidTheme(t, site)
	lock, err := output.AcquireSiteLock(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Close(); err != nil {
			t.Error(err)
		}
	}()
	err = Install(context.Background(), prepared, InstallOptions{
		Site: site, Confirm: func(string, bool) (bool, error) { return true, nil },
	})
	if !errors.Is(err, output.ErrBusy) {
		t.Fatalf("install with held lock returned %v", err)
	}
}

func TestInstallCleansStageAndReleasesLockOnConfirmationFailure_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	promptErr := errors.New("confirmation failed")
	for _, failure := range []string{"declined", "prompt error", "cancelled context"} {
		t.Run(failure, func(t *testing.T) {
			site := t.TempDir()
			prepared := prepareValidTheme(t, site)
			old := filepath.Join(site, "themes", "demo", "keep")
			if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(old, []byte("previous"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			err := Install(ctx, prepared, InstallOptions{
				Site: site,
				Confirm: func(_ string, existing bool) (bool, error) {
					if !existing {
						t.Error("existing theme not reported")
					}
					lock, lockErr := output.AcquireSiteLock(context.Background(), site)
					if lock != nil {
						lockErr = errors.Join(lockErr, lock.Close())
					}
					if !errors.Is(lockErr, output.ErrBusy) {
						t.Errorf("confirmation did not hold site lock: %v", lockErr)
					}
					switch failure {
					case "declined":
						return false, nil
					case "prompt error":
						return false, promptErr
					default:
						cancel()
						return true, nil
					}
				},
			})
			if err == nil || failure == "prompt error" && !errors.Is(err, promptErr) ||
				failure == "cancelled context" && !errors.Is(err, context.Canceled) {
				t.Fatalf("confirmation failure returned %v", err)
			}
			if data, err := os.ReadFile(old); err != nil || string(data) != "previous" {
				t.Fatalf("previous theme changed: %q, %v", data, err)
			}
			entries, err := os.ReadDir(filepath.Join(site, "themes"))
			if err != nil || len(entries) != 1 || entries[0].Name() != "demo" {
				t.Fatalf("staging or transaction evidence left after confirmation failure: %v, %v", entries, err)
			}
			lock, err := output.AcquireSiteLock(context.Background(), site)
			if err != nil {
				t.Fatalf("site lock was not released: %v", err)
			}
			if err := lock.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInstallPreservesUnexpectedRecordBeforeReplacement_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	prepared := prepareValidTheme(t, site)
	old := filepath.Join(site, "themes", "demo", "keep")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(site, installRecordPath)
	err := Install(context.Background(), prepared, InstallOptions{
		Site: site,
		Confirm: func(string, bool) (bool, error) {
			return true, os.WriteFile(record, []byte("unexpected"), 0o600)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "evidence preserved") {
		t.Fatalf("unexpected record accepted: %v", err)
	}
	if data, err := os.ReadFile(old); err != nil || string(data) != "previous" {
		t.Fatalf("previous theme changed: %q, %v", data, err)
	}
	if data, err := os.ReadFile(record); err != nil || string(data) != "unexpected" {
		t.Fatalf("unexpected record changed: %q, %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Join(site, "themes"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("unowned stage or backup left behind: %v, %v", entries, err)
	}
}

func TestInitRefusesSiteLockContention_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site, record := interruptedThemeInstall(t, "backup")
	lock, err := output.AcquireSiteLock(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Close(); err != nil {
			t.Error(err)
		}
	}()
	alias := filepath.Join(t.TempDir(), "site-alias")
	if err := os.Symlink(site, alias); err != nil {
		t.Fatal(err)
	}
	for _, requestedSite := range []string{site, alias} {
		if err := Init(context.Background(), requestedSite, "demo"); !errors.Is(err, output.ErrBusy) {
			t.Errorf("init at %s with held lock returned %v", requestedSite, err)
		}
	}
	for _, name := range []string{record.Backup, record.Stage, installRecordPath} {
		if _, err := os.Lstat(filepath.Join(site, name)); err != nil {
			t.Errorf("init changed recovery evidence %s: %v", name, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(site, "themes", "demo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("init created or restored destination while locked: %v", err)
	}
}

func TestInitRecoversInterruptedInstall_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, test := range []struct {
		phase string
		name  string
	}{
		{phase: "backup", name: "demo"},
		{phase: "published", name: "demo"},
		{phase: "backup", name: "other"},
	} {
		t.Run(test.phase+"/"+test.name, func(t *testing.T) {
			site, record := interruptedThemeInstall(t, test.phase)
			err := Init(context.Background(), site, test.name)
			if test.name == "demo" {
				if err == nil || !strings.Contains(err.Error(), "existing targets are never overwritten") {
					t.Fatalf("init over recovered theme returned %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(filepath.Join(site, "themes", "demo", "user.txt")); err != nil || string(data) != "previous" {
				t.Fatalf("previous theme = %q, %v", data, err)
			}
			if test.name == "other" {
				if _, err := os.Stat(filepath.Join(site, "themes", "other", "theme.json")); err != nil {
					t.Fatalf("new theme was not initialized: %v", err)
				}
			}
			for _, name := range []string{record.Stage, record.Backup, installRecordPath} {
				if _, err := os.Lstat(filepath.Join(site, name)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("recovery left %s: %v", name, err)
				}
			}
			lock, err := output.AcquireSiteLock(context.Background(), site)
			if err != nil {
				t.Fatalf("init did not release site lock: %v", err)
			}
			if err := lock.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInitPreservesAmbiguousInstallRecovery_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site, record := interruptedThemeInstall(t, "backup")
	backupFile := filepath.Join(site, record.Backup, "user.txt")
	if err := os.WriteFile(backupFile, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Init(context.Background(), site, "other"); err == nil || !strings.Contains(err.Error(), "evidence preserved") {
		t.Fatalf("init with changed backup returned %v", err)
	}
	if data, err := os.ReadFile(backupFile); err != nil || string(data) != "changed" {
		t.Fatalf("changed backup = %q, %v", data, err)
	}
	for _, name := range []string{record.Stage, installRecordPath} {
		if _, err := os.Lstat(filepath.Join(site, name)); err != nil {
			t.Errorf("init changed recovery evidence %s: %v", name, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(site, "themes", "other")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("init created a theme despite ambiguous recovery: %v", err)
	}
}

type cancelDuringThemeInit struct {
	context.Context
	cancel  context.CancelFunc
	site    string
	lockErr error
}

func (ctx *cancelDuringThemeInit) Err() error {
	if _, err := os.Lstat(filepath.Join(ctx.site, "themes", "demo")); err == nil && ctx.Context.Err() == nil {
		lock, lockErr := output.AcquireSiteLock(context.Background(), ctx.site)
		ctx.lockErr = lockErr
		if lock != nil {
			ctx.lockErr = errors.Join(ctx.lockErr, lock.Close())
		}
		ctx.cancel()
	}
	return ctx.Context.Err()
}

func TestInitHoldsAndReleasesLockOnFailure_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelDuringThemeInit{Context: parent, cancel: cancel, site: site}
	err := Init(ctx, site, "demo")
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "initialization incomplete") {
		t.Fatalf("cancelled initialization returned %v", err)
	}
	if !errors.Is(ctx.lockErr, output.ErrBusy) {
		t.Fatalf("site lock during initialization = %v", ctx.lockErr)
	}
	if _, err := os.Stat(filepath.Join(site, "themes", "demo")); err != nil {
		t.Fatalf("incomplete theme was not preserved: %v", err)
	}
	lock, err := output.AcquireSiteLock(context.Background(), site)
	if err != nil {
		t.Fatalf("failed initialization did not release site lock: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRenameDoesNotReplaceEmptyDirectory_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	for _, name := range []string{"stage", "existing"} {
		if err := os.MkdirAll(filepath.Join(site, "themes", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := renameInstallDirectory(root, "themes/stage", "themes/existing"); err == nil {
		t.Fatal("rename replaced an existing empty directory")
	}
	for _, name := range []string{"stage", "existing"} {
		if _, err := os.Stat(filepath.Join(site, "themes", name)); err != nil {
			t.Fatalf("directory %s not preserved: %v", name, err)
		}
	}
}

func TestInstallRefusesChangedExistingTheme_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	prepared := prepareValidTheme(t, site)
	destination := filepath.Join(site, "themes", "demo")
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(destination, "user.txt")
	if err := os.WriteFile(file, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Install(context.Background(), prepared, InstallOptions{
		Site: site,
		Confirm: func(_ string, existing bool) (bool, error) {
			if !existing {
				t.Fatal("existing theme not reported")
			}
			return true, os.WriteFile(file, []byte("after"), 0o644)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "changed during confirmation") {
		t.Fatalf("changed existing theme returned %v", err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "after" {
		t.Fatalf("changed existing theme was not preserved: %q, %v", data, err)
	}
}

func TestRecoverInstallRestoresInterruptedReplacement_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, phase := range []string{"before-rename", "backup", "published", "restore-started", "restored"} {
		t.Run(phase, func(t *testing.T) {
			site, record := interruptedThemeInstall(t, phase)
			if err := recoverLockedInstall(t, site); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(site, "themes", "demo", "user.txt"))
			if err != nil || string(data) != "previous" {
				t.Fatalf("previous theme = %q, %v", data, err)
			}
			for _, name := range []string{record.Stage, record.Backup, installRecordPath} {
				if _, err := os.Lstat(filepath.Join(site, name)); !os.IsNotExist(err) {
					t.Errorf("recovery left %s: %v", name, err)
				}
			}
		})
	}
}

func TestRecoverInstallPreservesChangedBackup_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site, record := interruptedThemeInstall(t, "backup")
	backupFile := filepath.Join(site, record.Backup, "user.txt")
	if err := os.WriteFile(backupFile, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := recoverLockedInstall(t, site); err == nil || !strings.Contains(err.Error(), "evidence preserved") {
		t.Fatalf("changed backup returned %v", err)
	}
	if data, err := os.ReadFile(backupFile); err != nil || string(data) != "changed" {
		t.Fatalf("changed backup not preserved: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(site, installRecordPath)); err != nil {
		t.Fatalf("transaction record not preserved: %v", err)
	}
}

func TestRecoverCommittedInstall_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, backupRemoved := range []bool{false, true} {
		t.Run(fmt.Sprintf("backup-removed-%t", backupRemoved), func(t *testing.T) {
			site, record := interruptedThemeInstall(t, "published")
			writeCommittedInstallRecord(t, site, installRecordPath)
			if backupRemoved {
				if err := os.RemoveAll(filepath.Join(site, record.Backup)); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				if err := recoverLockedInstall(t, site); err != nil {
					t.Fatal(err)
				}
			}
			if data, err := os.ReadFile(filepath.Join(site, "themes", "demo", "new.txt")); err != nil || string(data) != "replacement" {
				t.Fatalf("committed theme = %q, %v", data, err)
			}
			for _, name := range []string{record.Backup, record.Stage, installRecordPath} {
				if _, err := os.Lstat(filepath.Join(site, name)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("committed recovery left %s: %v", name, err)
				}
			}
		})
	}
}

func TestRecoverCommittedInstallPreservesAmbiguousEvidence_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, change := range []string{"changed backup", "partial backup", "changed replacement", "unknown record field"} {
		t.Run(change, func(t *testing.T) {
			site, record := interruptedThemeInstall(t, "published")
			writeCommittedInstallRecord(t, site, installRecordPath)
			backupFile := filepath.Join(site, record.Backup, "user.txt")
			replacementFile := filepath.Join(site, "themes", "demo", "new.txt")
			switch change {
			case "changed backup":
				if err := os.WriteFile(backupFile, []byte("changed"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "partial backup":
				if err := os.Remove(backupFile); err != nil {
					t.Fatal(err)
				}
			case "changed replacement":
				if err := os.WriteFile(replacementFile, []byte("edited"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "unknown record field":
				name := filepath.Join(site, installRecordPath)
				data, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				data = append(data[:len(data)-1], []byte(`,"unknown":"keep"}`)...)
				if err := os.WriteFile(name, data, 0o600); err != nil { // #nosec G703 -- update the test site's record
					t.Fatal(err)
				}
			}
			for range 2 {
				if err := recoverLockedInstall(t, site); err == nil || !strings.Contains(err.Error(), "evidence preserved") {
					t.Fatalf("ambiguous committed recovery returned %v", err)
				}
			}
			for _, name := range []string{record.Backup, installRecordPath, "themes/demo"} {
				if _, err := os.Lstat(filepath.Join(site, name)); err != nil {
					t.Errorf("recovery changed %s: %v", name, err)
				}
			}
		})
	}
}

func TestRecoverPendingInstallCommit_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site, record := interruptedThemeInstall(t, "published")
	writeCommittedInstallRecord(t, site, "themes/.cress-install-transaction.next")
	if err := recoverLockedInstall(t, site); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(site, "themes", "demo", "user.txt")); err != nil || string(data) != "previous" {
		t.Fatalf("previous theme = %q, %v", data, err)
	}
	for _, name := range []string{record.Backup, record.Stage, installRecordPath, "themes/.cress-install-transaction.next"} {
		if _, err := os.Lstat(filepath.Join(site, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("recovery left %s: %v", name, err)
		}
	}
}

func TestRecoverInstallPreservesUnverifiedNextRecord_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, scenario := range []string{"partial", "mismatched", "unknown field", "orphan", "symlink", "changed backup", "changed replacement"} {
		t.Run(scenario, func(t *testing.T) {
			site, record := interruptedThemeInstall(t, "published")
			next := filepath.Join(site, "themes", ".cress-install-transaction.next")
			switch scenario {
			case "partial":
				if err := os.WriteFile(next, []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "mismatched":
				writeCommittedInstallRecord(t, site, "themes/.cress-install-transaction.next")
				data, err := os.ReadFile(next)
				if err != nil {
					t.Fatal(err)
				}
				data = bytes.Replace(data, []byte(`"name":"demo"`), []byte(`"name":"other"`), 1)
				if err := os.WriteFile(next, data, 0o600); err != nil { // #nosec G703 -- update the test site's record
					t.Fatal(err)
				}
			case "unknown field":
				writeCommittedInstallRecord(t, site, "themes/.cress-install-transaction.next")
				data, err := os.ReadFile(next)
				if err != nil {
					t.Fatal(err)
				}
				data = append(data[:len(data)-1], []byte(`,"unknown":"keep"}`)...)
				if err := os.WriteFile(next, data, 0o600); err != nil { // #nosec G703 -- update the test site's record
					t.Fatal(err)
				}
			case "orphan":
				writeCommittedInstallRecord(t, site, "themes/.cress-install-transaction.next")
				if err := os.Remove(filepath.Join(site, installRecordPath)); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink(filepath.Join(site, installRecordPath), next); err != nil {
					t.Fatal(err)
				}
			case "changed backup":
				writeCommittedInstallRecord(t, site, "themes/.cress-install-transaction.next")
				if err := os.WriteFile(filepath.Join(site, record.Backup, "user.txt"), []byte("changed"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "changed replacement":
				writeCommittedInstallRecord(t, site, "themes/.cress-install-transaction.next")
				if err := os.WriteFile(filepath.Join(site, "themes", "demo", "new.txt"), []byte("edited"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				if err := recoverLockedInstall(t, site); err == nil || !strings.Contains(err.Error(), "evidence preserved") {
					t.Fatalf("unverified next record recovery returned %v", err)
				}
			}
			for _, name := range []string{record.Backup, "themes/demo", "themes/.cress-install-transaction.next"} {
				if _, err := os.Lstat(filepath.Join(site, name)); err != nil {
					t.Errorf("recovery changed %s: %v", name, err)
				}
			}
		})
	}
}

func TestCommitInstallPreservesChangedRecord_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site, record := interruptedThemeInstall(t, "published")
	recordPath := filepath.Join(site, installRecordPath)
	previous, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := commitInstall(root, record, previous); err == nil {
		t.Fatal("commit replaced a changed transaction record")
	}
	if data, err := os.ReadFile(recordPath); err != nil || string(data) != "changed" {
		t.Fatalf("changed record = %q, %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(site, nextInstallRecordPath)); err != nil {
		t.Fatalf("next record was not preserved: %v", err)
	}
}

func writeCommittedInstallRecord(t *testing.T, site, target string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(site, installRecordPath))
	if err != nil {
		t.Fatal(err)
	}
	var record installRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	record.Version = 2
	record.Phase = "committed"
	data, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, target), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func interruptedThemeInstall(t *testing.T, phase string) (string, installRecord) {
	t.Helper()
	site := t.TempDir()
	destination := filepath.Join(site, "themes", "demo")
	stage := installStagePath("0123456789abcdef01234567")
	backup := installBackupPath("0123456789abcdef01234567")
	for _, directory := range []string{destination, filepath.Join(site, stage)} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(destination, "user.txt"), []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, stage, "new.txt"), []byte("replacement"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	previous, err := inspectInstallIdentity(root, "themes/demo")
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := inspectInstallIdentity(root, stage)
	if err != nil {
		t.Fatal(err)
	}
	record := installRecord{Version: 1, Name: "demo", Stage: stage, Backup: backup,
		Previous: previous, Replacement: replacement}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(installRecordPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if phase != "before-rename" {
		if err := root.Rename("themes/demo", backup); err != nil {
			t.Fatal(err)
		}
	}
	if phase == "published" || phase == "restore-started" || phase == "restored" {
		if err := root.Rename(stage, "themes/demo"); err != nil {
			t.Fatal(err)
		}
	}
	if phase == "restore-started" || phase == "restored" {
		if err := root.Rename("themes/demo", stage); err != nil {
			t.Fatal(err)
		}
	}
	if phase == "restored" {
		if err := root.Rename(backup, "themes/demo"); err != nil {
			t.Fatal(err)
		}
	}
	return site, record
}

func TestInstallRequiresConfirmationAndReplacesWholeTheme_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	old := filepath.Join(site, "themes", "demo")
	if err := os.MkdirAll(filepath.Join(old, "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(old, "old", "keep.txt")
	if err := os.WriteFile(oldFile, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	prepared := prepareValidTheme(t, site)
	if err := Install(context.Background(), prepared, InstallOptions{Site: site}); err == nil ||
		!strings.Contains(err.Error(), "requires interactive confirmation") {
		t.Fatalf("replacement without confirmation returned %v", err)
	}
	if data, err := os.ReadFile(oldFile); err != nil || string(data) != "old" {
		t.Fatalf("unconfirmed replacement changed existing theme: %q, %v", data, err)
	}

	if err := Install(context.Background(), prepared, InstallOptions{
		Site: site,
		Confirm: func(destination string, existing bool) (bool, error) {
			resolved, err := filepath.EvalSymlinks(site)
			if err != nil {
				t.Fatal(err)
			}
			if destination != filepath.Join(resolved, "themes", "demo") || !existing {
				t.Fatalf("confirmation requested for %q, existing=%v", destination, existing)
			}
			return false, nil
		},
	}); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("declined replacement returned %v", err)
	}
	if data, err := os.ReadFile(oldFile); err != nil || string(data) != "old" {
		t.Fatalf("declined replacement changed existing theme: %q, %v", data, err)
	}

	if err := Install(context.Background(), prepared, InstallOptions{
		Site: site, Confirm: func(string, bool) (bool, error) { return true, nil },
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("replacement merged old files: %v", err)
	}
	if _, err := os.Stat(filepath.Join(site, "themes", "demo", "theme.json")); err != nil {
		t.Fatalf("replacement package missing: %v", err)
	}
	for _, name := range []string{installRecordPath, nextInstallRecordPath} {
		if _, err := os.Lstat(filepath.Join(site, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("successful installation left %s: %v", name, err)
		}
	}
}

func TestInstallRetainsCommittedRecordWhenCleanupFails_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can remove files in a read-only directory")
	}
	site := t.TempDir()
	prepared := prepareValidTheme(t, site)
	themes := filepath.Join(site, "themes")
	old := filepath.Join(themes, "demo")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "user.txt"), []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(old, 0o700); err != nil && !errors.Is(err, os.ErrNotExist) { // #nosec G302 -- restore access to a test directory
			t.Error(err)
		}
		entries, err := os.ReadDir(themes)
		if err != nil {
			t.Error(err)
			return
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".cress-backup-") {
				if err := os.Chmod(filepath.Join(themes, entry.Name()), 0o700); err != nil { // #nosec G302 -- restore access to a test directory
					t.Error(err)
				}
			}
		}
	})
	if err := os.Chmod(old, 0o500); err != nil { // #nosec G302 -- make the test directory read-only
		t.Fatal(err)
	}
	err := Install(context.Background(), prepared, InstallOptions{
		Site: site, Confirm: func(string, bool) (bool, error) { return true, nil },
	})
	if err == nil || !strings.Contains(err.Error(), "installed") || !strings.Contains(err.Error(), "evidence preserved") {
		t.Fatalf("backup cleanup failure returned %v", err)
	}
	data, err := os.ReadFile(filepath.Join(site, installRecordPath))
	if err != nil {
		t.Fatalf("committed transaction was not retained: %v", err)
	}
	var record installRecord
	if err := json.Unmarshal(data, &record); err != nil || record.Version != 2 || record.Phase != installPhaseCommitted {
		t.Fatalf("committed transaction = %+v, %v", record, err)
	}
	if data, err := os.ReadFile(filepath.Join(site, record.Backup, "user.txt")); err != nil || string(data) != "previous" {
		t.Fatalf("backup = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(old, "theme.json")); err != nil {
		t.Fatalf("committed replacement missing: %v", err)
	}
	if err := recoverLockedInstall(t, site); err == nil || !strings.Contains(err.Error(), "evidence preserved") {
		t.Fatalf("retry of failed cleanup returned %v", err)
	}
}

func TestPrepareInstallRejectsUnsafeZipEntry_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	entries := validThemeArchive()
	entries["../outside"] = "unsafe"
	archivePath := writeThemeArchive(t, t.TempDir(), entries)
	if _, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "1.2.0", Language: "en",
	}); err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("unsafe ZIP entry returned %v", err)
	}
}

func TestPrepareInstallRejectsIncompatibleThemeVersion(t *testing.T) {
	archivePath := writeThemeArchive(t, t.TempDir(), validThemeArchive())
	if _, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "0.9.0", Language: "en",
	}); err == nil || !strings.Contains(err.Error(), "requires Cress major") {
		t.Fatalf("incompatible theme returned %v", err)
	}
}

func TestPrepareInstallDownloadsHTTPSArchive_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping HTTPS integration test")
	}
	data := zipThemeArchive(t, validThemeArchive())
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(data)
	}))
	defer server.Close()
	prepared, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: server.URL, Version: "1.2.0", Language: "en",
		Transport: server.Client().Transport,
	})
	if err != nil || prepared.Name() != "demo" {
		t.Fatalf("prepared=%q error=%v", prepared.Name(), err)
	}
}

func TestPrepareInstallRejectsNonHTTPSURL(t *testing.T) {
	if _, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: "http://example.test/theme.zip", Version: "1.2.0",
	}); err == nil || !strings.Contains(err.Error(), "must use HTTPS") {
		t.Fatalf("HTTP URL returned %v", err)
	}
}

func TestParseThemeURL(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		isURL  bool
		err    string
	}{
		{name: "relative path", source: "themes/demo.zip"},
		{name: "absolute path", source: "/tmp/demo.zip"},
		{name: "HTTPS", source: "https://example.test/demo.zip", isURL: true},
		{name: "HTTP", source: "http://example.test/demo.zip", err: "must use HTTPS"},
		{name: "other scheme", source: "ftp://example.test/demo.zip", err: "must use HTTPS"},
		{name: "credentials", source: (&url.URL{
			Scheme: "https", User: url.User("user"), Host: "example.test", Path: "/demo.zip",
		}).String(), err: "credentials"},
		{name: "fragment", source: "https://example.test/demo.zip#part", err: "fragment"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, isURL, err := parseThemeURL(test.source)
			if (err != nil) != (test.err != "") || (err != nil && !strings.Contains(err.Error(), test.err)) ||
				isURL != test.isURL {
				t.Fatalf("isURL=%v error=%v", isURL, err)
			}
		})
	}
}

func TestPrepareInstallRejectsRedirectAwayFromHTTPS_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping HTTPS integration test")
	}
	httpServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer httpServer.Close()
	httpsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, httpServer.URL, http.StatusFound)
	}))
	defer httpsServer.Close()
	_, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: httpsServer.URL, Version: "1.2.0", Language: "en",
		Transport: httpsServer.Client().Transport,
	})
	if err == nil || !strings.Contains(err.Error(), "redirects must remain on HTTPS") {
		t.Fatalf("HTTP redirect returned %v", err)
	}
}

func TestReadThemeZipRejectsDuplicateAndSymlinkEntries(t *testing.T) {
	for _, test := range []struct {
		name string
		make func(*testing.T, *zip.Writer)
		want string
	}{
		{
			name: "duplicate path",
			make: func(t *testing.T, writer *zip.Writer) {
				for range 2 {
					file, err := writer.Create("demo/theme.json")
					if err != nil {
						t.Fatal(err)
					}
					if _, err := file.Write([]byte(validManifest)); err != nil {
						t.Fatal(err)
					}
				}
			},
			want: "duplicate path",
		},
		{
			name: "symlink",
			make: func(t *testing.T, writer *zip.Writer) {
				header := &zip.FileHeader{Name: "demo/link"}
				header.SetMode(os.ModeSymlink | 0o777)
				file, err := writer.CreateHeader(header)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.Write([]byte("target")); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file or directory",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var data bytes.Buffer
			writer := zip.NewWriter(&data)
			test.make(t, writer)
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := readThemeZip(context.Background(), data.Bytes()); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("archive returned %v", err)
			}
		})
	}
}

func TestListThemesShowsNamesWithoutValidatingPackages_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	for _, name := range []string{"poppy", "custom", "invalid name"} {
		if err := os.MkdirAll(filepath.Join(site, "themes", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	themes, err := List(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) != 5 {
		t.Fatalf("themes = %+v", themes)
	}
	if themes[0] != (Available{Name: "anemone", Builtin: true}) ||
		themes[1] != (Available{Name: "clover", Builtin: true}) ||
		themes[2] != (Available{Name: "custom", Local: true}) ||
		themes[3] != (Available{Name: "invalid name", Local: true}) ||
		themes[4] != (Available{Name: "poppy", Builtin: true, Local: true}) {
		t.Fatalf("themes = %+v", themes)
	}
}

func TestListThemesRejectsThemeDirectorySymlink_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(site, "themes")); err != nil {
		t.Fatal(err)
	}
	if _, err := List(context.Background(), site); err == nil {
		t.Fatal("themes symlink accepted")
	}
}

func prepareValidTheme(t *testing.T, directory string) PreparedInstall {
	t.Helper()
	archivePath := writeThemeArchive(t, directory, validThemeArchive())
	prepared, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "1.2.0", Language: "en",
	})
	if err != nil {
		t.Fatal(err)
	}
	return prepared
}

func writeThemeArchive(t *testing.T, directory string, entries map[string]string) string {
	t.Helper()
	name := filepath.Join(directory, "theme.zip")
	if err := os.WriteFile(name, zipThemeArchive(t, entries), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func zipThemeArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for name, content := range entries {
		header := &zip.FileHeader{Name: name}
		header.SetMode(0o644)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func validThemeArchive() map[string]string {
	return map[string]string{
		"demo/theme.json":               validManifest,
		"demo/templates/page.gohtml":    "Page",
		"demo/templates/landing.gohtml": "Landing",
		"demo/templates/list.gohtml":    "List",
		"demo/templates/404.gohtml":     "Not found",
		"demo/locales/en.toml":          "not_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
		"demo/public/site.css":          "body {}",
	}
}

func recoverLockedInstall(t *testing.T, site string) (recoverErr error) {
	t.Helper()
	lock, err := output.AcquireSiteLock(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { recoverErr = errors.Join(recoverErr, lock.Close()) }()
	return RecoverInstall(lock.Site())
}
