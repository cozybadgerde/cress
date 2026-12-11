package theme

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

const (
	installStagePrefix  = ".cress-install-"
	installBackupPrefix = ".cress-backup-"
)

// Available describes a theme directory or a theme embedded in Cress.
type Available struct {
	Name    string
	Builtin bool
	Local   bool
}

// List returns built-in themes and local theme directory names without
// validating local packages.
func List(ctx context.Context, site string) (themes []Available, listErr error) {
	builtins, err := fs.ReadDir(embedded, "builtin")
	if err != nil {
		return nil, fmt.Errorf("list built-in themes: %w", err)
	}
	names := make(map[string]*Available, len(builtins))
	for _, entry := range builtins {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() {
			continue
		}
		names[entry.Name()] = &Available{Name: entry.Name(), Builtin: true}
	}

	root, err := os.OpenRoot(site)
	if err != nil {
		return nil, fmt.Errorf("open site for theme listing: %w", err)
	}
	defer func() { listErr = errors.Join(listErr, root.Close()) }()

	info, err := root.Lstat("themes")
	if errors.Is(err, fs.ErrNotExist) {
		return sortedAvailable(names), nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect themes: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("themes must be a real directory, not a symlink or file")
	}
	entries, err := fs.ReadDir(root.FS(), "themes")
	if err != nil {
		return nil, fmt.Errorf("read themes directory: %w", err)
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() || isInstallDirectory(entry.Name()) {
			continue
		}
		available, exists := names[entry.Name()]
		if !exists {
			available = &Available{Name: entry.Name()}
			names[entry.Name()] = available
		}
		available.Local = true
	}
	return sortedAvailable(names), nil
}

func sortedAvailable(names map[string]*Available) []Available {
	result := make([]Available, 0, len(names))
	for _, available := range names {
		result = append(result, *available)
	}
	slices.SortFunc(result, func(first, second Available) int {
		return strings.Compare(first.Name, second.Name)
	})
	return result
}

func isInstallDirectory(name string) bool {
	return strings.HasPrefix(name, installStagePrefix) ||
		strings.HasPrefix(name, installBackupPrefix)
}

func installStagePath(token string) string {
	return path.Join("themes", installStagePrefix+token)
}

func installBackupPath(token string) string {
	return path.Join("themes", installBackupPrefix+token)
}
