package scaffold

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/cozybadgerde/cress/internal/content"
	"github.com/cozybadgerde/cress/internal/theme"
)

//go:embed site
var sources embed.FS

// Options contains the initial site's configuration.
type Options struct {
	Title    string
	Theme    string
	Language string
	Host     *string
	Path     string
}

// DefaultOptions returns the standard site scaffold settings.
func DefaultOptions() Options {
	return Options{Title: "Your name", Theme: theme.DefaultName, Language: "en", Path: "/"}
}

// Validate reports the first invalid option, using the cress.toml rules.
func Validate(options Options) error {
	_, err := siteConfig(options)
	return err
}

// Init creates a ready-to-build site without adopting or overwriting files.
func Init(ctx context.Context, directory string, options Options) (warnings []string, initErr error) {
	config, err := siteConfig(options)
	if err != nil {
		return nil, err
	}
	warnings, err = theme.CheckBuiltinLanguage(ctx, options.Theme, options.Language)
	if err != nil {
		return warnings, err
	}
	if err := ctx.Err(); err != nil {
		return warnings, err
	}
	target, err := filepath.Abs(directory)
	if err != nil {
		return warnings, err
	}
	info, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		parent, err := filepath.EvalSymlinks(filepath.Dir(target))
		if err != nil {
			return warnings, fmt.Errorf("resolve existing site parent: %w", err)
		}
		target = filepath.Join(parent, filepath.Base(target))
		if err := os.Mkdir(target, 0o755); err != nil { // #nosec G301 -- site sources use normal directory permissions, subject to umask
			return warnings, fmt.Errorf("create site directory: %w", err)
		}
	} else if err != nil {
		return warnings, err
	} else if !info.IsDir() {
		return warnings, fmt.Errorf("site init target must be a real directory, not a symlink or file")
	}
	root, err := os.OpenRoot(target)
	if err != nil {
		return warnings, err
	}
	defer func() { initErr = errors.Join(initErr, root.Close()) }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return warnings, err
	}
	if len(entries) != 0 {
		return warnings, fmt.Errorf("site init refuses nonempty directory %s; choose a new or empty target", target)
	}
	err = fs.WalkDir(sources, "site", func(source string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if source == "site" {
			return nil
		}
		relative := strings.TrimPrefix(source, "site/")
		if relative == "gitignore" || relative == "dockerignore" {
			relative = "." + relative
		}
		if entry.IsDir() {
			return root.Mkdir(relative, 0o755)
		}
		var data []byte
		if relative == "cress.toml" {
			data = config
		} else {
			data, err = sources.ReadFile(source)
			if err != nil {
				return err
			}
		}
		file, err := root.OpenFile(relative, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(data)
		return errors.Join(writeErr, file.Close())
	})
	if err != nil {
		return warnings, fmt.Errorf("site initialization incomplete at %s; inspect before retrying: %w", target, err)
	}
	return warnings, nil
}

func siteConfig(options Options) ([]byte, error) {
	if !theme.IsBuiltin(options.Theme) {
		return nil, fmt.Errorf("site init theme must be one of %s, got %q", strings.Join(theme.BuiltinNames(), ", "), options.Theme)
	}
	source, err := sources.ReadFile("site/cress.toml")
	if err != nil {
		return nil, err
	}
	values := []struct{ anchor, key, value string }{
		{`title = "Your name"`, "title", options.Title},
		{`name = "poppy"`, "name", options.Theme},
		{`language = "en"`, "language", options.Language},
		{`path = "/"`, "path", options.Path},
	}
	if options.Host != nil {
		values = append(values, struct{ anchor, key, value string }{
			`# host = "https://example.org"`, "host", *options.Host,
		})
	}
	result := string(source)
	for _, value := range values {
		if !utf8.ValidString(value.value) {
			return nil, fmt.Errorf("%s must be UTF-8", value.key)
		}
		if strings.Count(result, value.anchor) != 1 {
			return nil, fmt.Errorf("embedded cress.toml: expected exactly one %s anchor", value.key)
		}
		encoded, err := json.Marshal(value.value)
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", value.key, err)
		}
		result = strings.Replace(result, value.anchor, value.key+" = "+string(encoded), 1)
	}
	if _, _, err := content.ParseConfig([]byte(result)); err != nil {
		return nil, err
	}
	return []byte(result), nil
}
