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
	"sync"
)

//go:embed skeleton builtin builtin/*/theme.json
var embedded embed.FS

// DefaultName selects the freelancer theme when no name is configured.
const DefaultName = "poppy"

const (
	themesDirectory = "themes"
	manifestFile    = "theme.json"
)

// themePath joins elements below the site's themes directory.
func themePath(elements ...string) string {
	return path.Join(append([]string{themesDirectory}, elements...)...)
}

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

// CheckBuiltinLanguage reports fallbacks for a bundled theme's English label keys.
func CheckBuiltinLanguage(ctx context.Context, name, language string) ([]string, error) {
	if !IsBuiltin(name) {
		return nil, fmt.Errorf("unknown built-in theme %q", name)
	}
	source, err := fs.Sub(embedded, "builtin/"+name)
	if err != nil {
		return nil, err
	}
	selected, _, err := loadPackage(ctx, source, Request{Name: name, Language: language, Prefix: "/"})
	if err != nil {
		return nil, err
	}
	selected.CheckTranslations()
	return selected.Warnings(), nil
}

var requiredTemplateNames = [...]string{"page.gohtml", "landing.gohtml", "list.gohtml", "404.gohtml"}

// RequiredTemplateNames returns a copy of the required page template names.
func RequiredTemplateNames() []string {
	return append([]string(nil), requiredTemplateNames[:]...)
}

// Request selects a package and prepares its language and deployment URLs.
type Request struct {
	Site                             string
	Name                             string
	Language                         string
	Prefix                           string
	Version                          string
	DevelopmentCompatibilityOverride *string
}

// Asset is a designated public theme file.
type Asset struct {
	Source string
	Path   string
	Data   []byte
}

// Package contains snapshot template sources and prepared presentation helpers.
type Package struct {
	Manifest    Manifest
	Templates   map[string]string
	Assets      []Asset
	labels      map[string]string
	english     map[string]string
	language    string
	assetURLs   map[string]string
	diagnostics *labelDiagnostics
}

type labelDiagnostics struct {
	mu       sync.Mutex
	warnings map[string]struct{}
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
	for _, name := range []string{themesDirectory, themePath(request.Name)} {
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
		source, err = fs.Sub(root.FS(), themePath(request.Name))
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
	diagnostics, err := CheckCompatibility(pkg.Manifest, request.Version, request.DevelopmentCompatibilityOverride)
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

// Label returns a requested plain-text label, recording any fallback.
func (pkg Package) Label(key string) (string, error) {
	return pkg.resolveLabel(key), nil
}

func (pkg Package) resolveLabel(key string) string {
	value, exists := pkg.labels[key]
	required := key == "not_found_title" || key == "not_found_message"
	if exists && (!required || strings.TrimSpace(value) != "") {
		return value
	}
	fallback, exists := pkg.english[key]
	if exists && (!required || strings.TrimSpace(fallback) != "") {
		pkg.recordLabelWarning(key, "using English")
		return fallback
	}
	pkg.recordLabelWarning(key, "using a placeholder")
	return "[missing label: " + key + "]"
}

func (pkg Package) recordLabelWarning(key, fallback string) {
	if pkg.diagnostics == nil {
		return
	}
	warning := fmt.Sprintf("theme %s: label %q is missing or blank for language %q; %s",
		pkg.Manifest.Name, key, pkg.language, fallback)
	pkg.diagnostics.mu.Lock()
	defer pkg.diagnostics.mu.Unlock()
	pkg.diagnostics.warnings[warning] = struct{}{}
}

// CheckTranslations records missing translations for known English labels.
func (pkg Package) CheckTranslations() {
	for key := range pkg.english {
		pkg.resolveLabel(key)
	}
}

// Warnings returns distinct label fallback diagnostics in a stable order.
func (pkg Package) Warnings() []string {
	if pkg.diagnostics == nil {
		return nil
	}
	pkg.diagnostics.mu.Lock()
	defer pkg.diagnostics.mu.Unlock()
	warnings := make([]string, 0, len(pkg.diagnostics.warnings))
	for warning := range pkg.diagnostics.warnings {
		warnings = append(warnings, warning)
	}
	slices.Sort(warnings)
	return warnings
}
