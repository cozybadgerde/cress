package generator

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cozybadgerde/cress/internal/content"
	"github.com/cozybadgerde/cress/internal/output"
	"github.com/cozybadgerde/cress/internal/render"
	"github.com/cozybadgerde/cress/internal/theme"
)

// Result reports generated pages and nonfatal input diagnostics.
type Result struct {
	Pages    int
	Warnings []string
	Prefix   string
	Token    string
}

// Build prepares and safely replaces a site's complete generated output.
func Build(ctx context.Context, directory string) (Result, error) {
	return BuildVersion(ctx, directory, "dev")
}

// BuildVersion validates named themes against the executable's runtime version.
func BuildVersion(ctx context.Context, directory, version string) (result Result, buildErr error) {
	return BuildWithOptions(ctx, directory, BuildOptions{Version: version})
}

// BuildOptions selects the runtime and optional development compatibility baseline.
type BuildOptions struct {
	Version                          string
	DevelopmentCompatibilityOverride *string
}

// BuildWithOptions builds using the supplied runtime compatibility settings.
func BuildWithOptions(ctx context.Context, directory string, options BuildOptions) (result Result, buildErr error) {
	site, err := ResolveSite(directory)
	if err != nil {
		return result, err
	}
	writer, err := output.Acquire(ctx, site)
	if err != nil {
		return result, err
	}
	defer func() { buildErr = errors.Join(buildErr, writer.Close()) }()
	return generate(ctx, buildRequest{
		site: site, version: options.Version, developmentCompatibilityOverride: options.DevelopmentCompatibilityOverride, writer: writer,
	})
}

// ResolveSite returns the absolute, symlink-free path of a site directory.
// It fails before any output is touched if directory is not a Cress site.
func ResolveSite(directory string) (string, error) {
	site, err := filepath.Abs(directory)
	if err != nil {
		return "", fmt.Errorf("resolve site directory: %w", err)
	}
	site, err = filepath.EvalSymlinks(site)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("site directory %q does not exist", directory)
	}
	if err != nil {
		return "", fmt.Errorf("resolve site directory: %w", err)
	}
	info, err := os.Stat(site)
	if err != nil {
		return "", fmt.Errorf("inspect site directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%q is not a directory", directory)
	}
	if _, err := os.Lstat(filepath.Join(site, "content")); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%q is not a Cress site (no content/ folder). "+
			"Run cress site init in a new or empty directory to create one", directory)
	} else if err != nil {
		return "", fmt.Errorf("inspect content directory: %w", err)
	}
	return site, nil
}

// PreviewRequest fixes the target and preview content visibility for one session.
type PreviewRequest struct {
	Version                          string
	DevelopmentCompatibilityOverride *string
	Drafts                           bool
	IncludeSnippets                  bool
	Session                          *output.Session
}

// PreviewSnippetSources returns configured snippet paths for preview watching.
func PreviewSnippetSources(ctx context.Context, site string) ([]string, error) {
	config, _, err := content.LoadConfig(ctx, site)
	if err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(config.SnippetSources.Head)+len(config.SnippetSources.BodyEnd))
	sources = append(sources, config.SnippetSources.Head...)
	sources = append(sources, config.SnippetSources.BodyEnd...)
	return sources, nil
}

// BuildPreview uses the normal pipeline without touching deployable output.
func BuildPreview(ctx context.Context, request PreviewRequest) (result Result, buildErr error) {
	token, err := request.Session.Attempt(ctx, func(writer *output.Writer) error {
		var err error
		result, err = generate(ctx, buildRequest{
			site: request.Session.Site(), version: request.Version, drafts: request.Drafts,
			developmentCompatibilityOverride: request.DevelopmentCompatibilityOverride,
			includeSnippets:                  request.IncludeSnippets, preview: true, writer: writer,
		})
		return err
	})
	result.Token = token
	return result, err
}

type buildRequest struct {
	site                             string
	version                          string
	developmentCompatibilityOverride *string
	drafts                           bool
	includeSnippets                  bool
	preview                          bool
	writer                           *output.Writer
}

func generate(ctx context.Context, request buildRequest) (result Result, buildErr error) {
	site := request.site
	config, warnings, err := content.LoadConfig(ctx, site)
	result.Warnings = warnings
	if err != nil {
		return result, err
	}
	config.IncludeDrafts = request.drafts
	if request.preview {
		config.IncludeSnippets = request.includeSnippets
	}
	result.Prefix = config.Site.URL
	prepared, warnings, err := content.Load(ctx, site, config)
	result.Warnings = append(result.Warnings, warnings...)
	if err != nil {
		return result, err
	}

	pkg, diagnostics, err := theme.Load(ctx, theme.Request{
		Site: site, Name: config.Theme, Language: config.Site.Language, Prefix: config.Site.URL, Version: request.version,
		DevelopmentCompatibilityOverride: request.developmentCompatibilityOverride,
	})
	result.Warnings = append(result.Warnings, diagnostics...)
	if err != nil {
		return result, err
	}
	defer func() { result.Warnings = append(result.Warnings, pkg.Warnings()...) }()
	renderer, err := render.NewPackageRenderer(pkg)
	if err != nil {
		return result, err
	}
	var files []output.File
	for _, item := range prepared.Pages {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		rendered, err := renderer.Render(item.Data)
		if err != nil {
			return result, fmt.Errorf("%s: %w", item.Source, err)
		}
		files = append(files, output.File{
			Path: item.Destination, Source: item.Source, Data: rendered,
		})
	}
	notFound, err := renderer.RenderNotFound(prepared.Site)
	if err != nil {
		return result, fmt.Errorf("render not-found page: %w", err)
	}
	files = append(files, output.File{
		Path: "404.html", Source: "generated 404.html", Data: notFound,
	})
	for _, asset := range prepared.Assets {
		files = append(files, output.File{Path: asset.Destination, Source: asset.Source, Data: asset.Data})
	}
	for _, asset := range pkg.Assets {
		files = append(files, output.File{Path: asset.Path, Source: asset.Source, Data: asset.Data})
	}
	if err := request.writer.Write(ctx, files); err != nil {
		return result, err
	}
	result.Pages = len(prepared.Pages) + 1
	return result, nil
}
