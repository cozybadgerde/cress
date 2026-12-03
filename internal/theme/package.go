package theme

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

func loadPackage(ctx context.Context, source fs.FS, request Request) (Package, []string, error) {
	files, err := discoverThemeFiles(ctx, source, request.Language)
	if err != nil {
		return newPackage(request), nil, err
	}
	return preparePackage(files, request)
}

func newPackage(request Request) Package {
	return Package{
		Templates: make(map[string]string), assetURLs: make(map[string]string),
		language: request.Language, labels: make(map[string]string),
	}
}

func preparePackage(files themeFiles, request Request) (Package, []string, error) {
	pkg := newPackage(request)
	manifest, warnings, err := ParseManifest(files["theme.json"])
	if err != nil {
		return pkg, warnings, err
	}
	if request.Name != "" && manifest.Name != request.Name {
		return pkg, warnings, fmt.Errorf("theme.json: name %q does not match selected name %q", manifest.Name, request.Name)
	}
	pkg.Manifest = manifest
	for _, name := range sortedFiles(files) {
		data := files[name]
		if strings.HasPrefix(name, "templates/") && strings.HasSuffix(name, ".gohtml") {
			if !utf8.Valid(data) {
				return pkg, warnings, fmt.Errorf("%s must be UTF-8", name)
			}
			pkg.Templates[strings.TrimPrefix(name, "templates/")] = string(data)
		}
		if strings.HasPrefix(name, "public/") {
			relative := strings.TrimPrefix(name, "public/")
			destination := path.Join("themes", manifest.Name, relative)
			pkg.assetURLs[relative] = strings.TrimSuffix(request.Prefix, "/") + (&url.URL{Path: "/" + destination}).EscapedPath()
			pkg.Assets = append(pkg.Assets, Asset{
				Source: "theme " + manifest.Name + "/" + name, Path: destination, Data: data,
			})
		}
	}
	for _, name := range RequiredTemplateNames() {
		if _, exists := pkg.Templates[name]; !exists {
			return pkg, warnings, fmt.Errorf("missing required templates/%s", name)
		}
	}
	if data, exists := files["locales/"+request.Language+".toml"]; exists {
		if !utf8.Valid(data) {
			return pkg, warnings, fmt.Errorf("locale %s must be UTF-8", request.Language)
		}
		if err := toml.Unmarshal(data, &pkg.labels); err != nil {
			return pkg, warnings, fmt.Errorf("parse locale %s as plain-text label map: %w", request.Language, err)
		}
	}
	return pkg, warnings, nil
}
