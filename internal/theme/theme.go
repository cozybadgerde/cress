package theme

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

//go:embed skeleton builtin builtin/*/theme.json
var embedded embed.FS

// DefaultName selects the freelancer theme when no name is configured.
const DefaultName = "poppy"

// BuiltinNames returns the embedded theme directory names in alphabetical order.
func BuiltinNames() []string {
	entries, err := embedded.ReadDir("builtin")
	if err != nil {
		// The embed pattern requires a theme manifest below this directory.
		panic(fmt.Errorf("read embedded themes: %w", err))
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// IsBuiltin reports which complete themes ship with the executable.
func IsBuiltin(name string) bool { return slices.Contains(BuiltinNames(), name) }

// CheckBuiltinLanguage verifies that a bundled theme has all its English label keys.
func CheckBuiltinLanguage(ctx context.Context, name, language string) error {
	if !IsBuiltin(name) {
		return fmt.Errorf("unknown built-in theme %q", name)
	}
	source, err := fs.Sub(embedded, "builtin/"+name)
	if err != nil {
		return err
	}
	base, _, err := loadPackage(ctx, source, Request{Name: name, Language: "en", Prefix: "/"})
	if err != nil {
		return err
	}
	selected, _, err := loadPackage(ctx, source, Request{Name: name, Language: language, Prefix: "/"})
	if err != nil {
		return err
	}
	for key := range base.labels {
		label, err := selected.Label(key)
		if err != nil {
			return err
		}
		if strings.TrimSpace(label) == "" {
			return fmt.Errorf("theme %s: label %q is empty for exact language %q", name, key, language)
		}
	}
	return nil
}

var requiredTemplateNames = [...]string{"page.gohtml", "landing.gohtml", "list.gohtml", "404.gohtml"}

// RequiredTemplateNames returns a copy of the required page template names.
func RequiredTemplateNames() []string {
	return append([]string(nil), requiredTemplateNames[:]...)
}

// Request selects a package and prepares its language and deployment URLs.
type Request struct {
	Site     string
	Name     string
	Language string
	Prefix   string
	Version  string
}

// Asset is a designated public theme file.
type Asset struct {
	Source string
	Path   string
	Data   []byte
}

// Package contains snapshot template sources and prepared presentation helpers.
type Package struct {
	Manifest  Manifest
	Templates map[string]string
	Assets    []Asset
	labels    map[string]string
	language  string
	assetURLs map[string]string
}

// Skeleton loads development scaffolding, not a selectable built-in.
func Skeleton() (Package, error) {
	source, err := fs.Sub(embedded, "skeleton")
	if err != nil {
		return Package{}, fmt.Errorf("open embedded skeleton: %w", err)
	}
	pkg, _, err := loadPackage(context.Background(), source, Request{Language: "en", Prefix: "/"})
	pkg.Assets = nil
	return pkg, err
}

// Load resolves a complete theme package without merging or invalid-source fallback.
func Load(ctx context.Context, request Request) (pkg Package, warnings []string, loadErr error) {
	if request.Name == "" {
		request.Name = DefaultName
	}
	if !ValidName(request.Name) {
		return pkg, nil, fmt.Errorf("invalid theme name %q", request.Name)
	}
	root, err := os.OpenRoot(request.Site)
	if err != nil {
		return pkg, nil, fmt.Errorf("open site for theme: %w", err)
	}
	defer func() { loadErr = errors.Join(loadErr, root.Close()) }()
	var source fs.FS
	embeddedTheme := false
	for _, name := range []string{"themes", path.Join("themes", request.Name)} {
		info, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			if !IsBuiltin(request.Name) {
				return pkg, nil, fmt.Errorf("theme %q is absent locally and no built-in theme has that name", request.Name)
			}
			source, err = fs.Sub(embedded, "builtin/"+request.Name)
			if err != nil {
				return pkg, nil, err
			}
			embeddedTheme = true
			break
		}
		if err != nil {
			return pkg, nil, fmt.Errorf("inspect %s: %w", name, err)
		}
		if !info.IsDir() {
			return pkg, nil, fmt.Errorf("%s must be a real directory, not a symlink or file", name)
		}
	}
	if source == nil {
		source, err = fs.Sub(root.FS(), path.Join("themes", request.Name))
		if err != nil {
			return pkg, nil, fmt.Errorf("open theme %s: %w", request.Name, err)
		}
	}
	pkg, warnings, err = loadPackage(ctx, source, request)
	if err != nil {
		if embeddedTheme {
			return pkg, warnings, err
		}
		return pkg, warnings, fmt.Errorf("theme %s: %w", request.Name, err)
	}
	diagnostics, err := CheckCompatibility(pkg.Manifest, request.Version)
	warnings = append(warnings, diagnostics...)
	return pkg, warnings, err
}

// AssetURL returns an existing public asset URL without exposing private sources.
func (pkg Package) AssetURL(name string) (string, error) {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, `\`) {
		return "", fmt.Errorf("theme asset path %q is invalid", name)
	}
	value, exists := pkg.assetURLs[name]
	if !exists {
		return "", fmt.Errorf("theme %s: public asset %q does not exist", pkg.Manifest.Name, name)
	}
	return value, nil
}

// Label returns a requested plain-text label with exact-language matching.
func (pkg Package) Label(key string) (string, error) {
	value, exists := pkg.labels[key]
	if !exists {
		return "", fmt.Errorf("theme %s: label %q is missing for exact language %q", pkg.Manifest.Name, key, pkg.language)
	}
	return value, nil
}
