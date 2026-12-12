package theme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cozybadgerde/cress/internal/output"
)

const directoryMode = 0o755
const fileMode = 0o644

func sortedFiles(files map[string][]byte) []string { return slices.Sorted(maps.Keys(files)) }

// Init copies the embedded skeleton into a new, non-overwriting local package.
func Init(ctx context.Context, site, name string) (initErr error) {
	if !ValidName(name) {
		return fmt.Errorf("invalid theme name %q; use lowercase ASCII letters, digits, and hyphens, starting with a letter", name)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	site, err := filepath.Abs(site)
	if err != nil {
		return fmt.Errorf("resolve theme initialization site: %w", err)
	}
	site, err = filepath.EvalSymlinks(site)
	if err != nil {
		return fmt.Errorf("resolve theme initialization site: %w", err)
	}
	lock, err := output.AcquireSiteLock(ctx, site)
	if err != nil {
		return err
	}
	defer func() { initErr = errors.Join(initErr, lock.Close()) }()
	root, err := os.OpenRoot(site)
	if err != nil {
		return fmt.Errorf("open theme initialization site: %w", err)
	}
	defer func() { initErr = errors.Join(initErr, root.Close()) }()
	if err := ensureThemeDirectory(root); err != nil {
		return err
	}
	destination := themePath(name)
	if err := root.Mkdir(destination, directoryMode); err != nil {
		return fmt.Errorf("create new theme %s (existing targets are never overwritten): %w", name, err)
	}
	err = fs.WalkDir(embedded, "skeleton", func(source string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		relative := strings.TrimPrefix(source, "skeleton/")
		if source == "skeleton" {
			relative = "."
		}
		target := path.Join(destination, relative)
		if entry.IsDir() {
			if relative == "." {
				return nil
			}
			return root.Mkdir(target, directoryMode)
		}
		data, err := embedded.ReadFile(source)
		if err != nil {
			return err
		}
		if relative == manifestFile {
			data, err = prepareScaffoldManifest(data, name)
			if err != nil {
				return err
			}
		}
		if relative == "templates/shared.gohtml" {
			data, err = insertStylesheet(data)
			if err != nil {
				return err
			}
		}
		file, err := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(data)
		return errors.Join(writeErr, file.Close())
	})
	if err != nil {
		return fmt.Errorf("theme initialization incomplete at %s; inspect before retrying: %w", destination, err)
	}
	return nil
}

func ensureThemeDirectory(root *os.Root) error {
	info, err := root.Lstat(themesDirectory)
	if errors.Is(err, fs.ErrNotExist) {
		if err := root.Mkdir(themesDirectory, directoryMode); err != nil {
			return fmt.Errorf("create themes directory: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect themes: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("themes must be a real directory, not a symlink or file")
	}
	return nil
}

func prepareScaffoldManifest(source []byte, name string) ([]byte, error) {
	manifest, warnings, err := ParseManifest(source)
	if err != nil {
		return nil, fmt.Errorf("embedded skeleton manifest: %w", err)
	}
	if len(warnings) != 0 {
		return nil, fmt.Errorf("embedded skeleton manifest: %s", strings.Join(warnings, "; "))
	}
	manifest.Name = name
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode scaffold manifest: %w", err)
	}
	return append(data, '\n'), nil
}

func insertStylesheet(source []byte) ([]byte, error) {
	const anchor = `{{block "theme-styles" .}}{{end}}`
	if count := strings.Count(string(source), anchor); count != 1 {
		return nil, fmt.Errorf("embedded templates/shared.gohtml: expected exactly one theme-styles anchor, found %d", count)
	}
	return []byte(strings.Replace(string(source), anchor,
		`<link rel="stylesheet" href="{{asset "site.css"}}">`, 1)), nil
}
