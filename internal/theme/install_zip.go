package theme

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

func readThemeZip(ctx context.Context, data []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open theme ZIP archive: %w", err)
	}
	entries, err := validateThemeZipEntries(ctx, reader.File)
	if err != nil {
		return nil, err
	}
	prefix, err := themeArchivePrefix(entries)
	if err != nil {
		return nil, err
	}
	return extractThemeZipEntries(ctx, entries, prefix)
}

type zipEntry struct {
	file      *zip.File
	name      string
	directory bool
}

func validateThemeZipEntries(ctx context.Context, files []*zip.File) ([]zipEntry, error) {
	if len(files) > maxThemeArchiveFiles {
		return nil, fmt.Errorf("theme archive contains more than %d entries", maxThemeArchiveFiles)
	}
	entries := make([]zipEntry, 0, len(files))
	seen := make(map[string]bool, len(files))
	var expandedSize uint64
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, directory, err := safeZipName(file)
		if err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, fmt.Errorf("theme archive contains duplicate path %q", name)
		}
		seen[name] = true
		if file.UncompressedSize64 > maxThemePackageSize ||
			expandedSize > maxThemePackageSize-file.UncompressedSize64 {
			return nil, fmt.Errorf("theme package exceeds the %d MiB expanded size limit", maxThemePackageSize>>20)
		}
		expandedSize += file.UncompressedSize64
		entries = append(entries, zipEntry{file: file, name: name, directory: directory})
	}
	return entries, nil
}

func extractThemeZipEntries(ctx context.Context, entries []zipEntry, prefix string) (map[string][]byte, error) {
	files := make(map[string][]byte)
	directories := make(map[string]bool)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entry.name
		if prefix != "" {
			if name == prefix {
				continue
			}
			name = strings.TrimPrefix(name, prefix+"/")
		}
		if name == "" {
			continue
		}
		if entry.directory {
			directories[name] = true
			continue
		}
		if _, exists := files[name]; exists {
			return nil, fmt.Errorf("theme archive contains duplicate path %q", name)
		}
		content, err := readThemeZipEntry(entry.file, name)
		if err != nil {
			return nil, err
		}
		files[name] = content
	}
	if err := validateThemeZipPaths(files, directories); err != nil {
		return nil, err
	}
	return files, nil
}

func readThemeZipEntry(file *zip.File, name string) ([]byte, error) {
	opened, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("open theme archive entry %q: %w", name, err)
	}
	content, readErr := io.ReadAll(io.LimitReader(opened, maxThemePackageSize+1))
	closeErr := opened.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, fmt.Errorf("read theme archive entry %q: %w", name, err)
	}
	if uint64(len(content)) != file.UncompressedSize64 {
		return nil, fmt.Errorf("theme archive entry %q has an invalid size", name)
	}
	return content, nil
}

func validateThemeZipPaths(files map[string][]byte, directories map[string]bool) error {
	if _, exists := files[manifestFile]; !exists {
		return fmt.Errorf("theme archive must contain theme.json at its package root")
	}
	for name := range files {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if _, exists := files[parent]; exists {
				return fmt.Errorf("theme archive path %q conflicts with file %q", name, parent)
			}
		}
		if directories[name] {
			return fmt.Errorf("theme archive path %q is both a file and directory", name)
		}
	}
	return nil
}

func safeZipName(file *zip.File) (string, bool, error) {
	directory := strings.HasSuffix(file.Name, "/")
	name := strings.TrimSuffix(file.Name, "/")
	if name == "" || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") ||
		!fs.ValidPath(name) || path.Clean(name) != name || strings.Contains(name, ":") {
		return "", false, fmt.Errorf("theme archive contains unsafe path %q", file.Name)
	}
	modeDirectory := file.Mode().IsDir()
	if modeDirectory != directory || (!directory && !file.Mode().IsRegular()) {
		return "", false, fmt.Errorf("theme archive entry %q is not a regular file or directory", file.Name)
	}
	return name, directory, nil
}

func themeArchivePrefix(entries []zipEntry) (string, error) {
	rootPackage := false
	for _, entry := range entries {
		if entry.name == manifestFile && !entry.directory {
			rootPackage = true
			break
		}
	}
	if rootPackage {
		return "", nil
	}
	prefix := ""
	for _, entry := range entries {
		first, _, _ := strings.Cut(entry.name, "/")
		if prefix == "" {
			prefix = first
		} else if prefix != first {
			return "", fmt.Errorf("theme archive must contain one package, optionally under one top-level directory")
		}
	}
	for _, entry := range entries {
		if entry.name == prefix && !entry.directory {
			return "", fmt.Errorf("theme archive top-level package path %q must be a directory", prefix)
		}
		if entry.name != prefix && !strings.HasPrefix(entry.name, prefix+"/") {
			return "", fmt.Errorf("theme archive must contain one package, optionally under one top-level directory")
		}
	}
	if prefix == "" {
		return "", fmt.Errorf("theme archive is empty")
	}
	return prefix, nil
}
