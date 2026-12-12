package theme

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
)

type themeFiles map[string][]byte

func discoverThemeFiles(ctx context.Context, source fs.FS, language string) (themeFiles, error) {
	files := make(themeFiles)
	err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("read %s: %w", name, walkErr)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("%s must be a regular file, not a symlink or special file", name)
		}
		if entry.IsDir() {
			return nil
		}
		if name != manifestFile &&
			(!strings.HasPrefix(name, "templates/") || !strings.HasSuffix(name, ".gohtml")) &&
			!strings.HasPrefix(name, "public/") && name != "locales/"+language+".toml" &&
			name != "locales/en.toml" {
			file, err := source.Open(name)
			if err != nil {
				return fmt.Errorf("open %s: %w", name, err)
			}
			if err := file.Close(); err != nil {
				return fmt.Errorf("close %s: %w", name, err)
			}
			return nil
		}
		data, err := fs.ReadFile(source, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		files[name] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}
