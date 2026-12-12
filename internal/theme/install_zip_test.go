package theme

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestReadThemeZipPackagePaths(t *testing.T) {
	for _, test := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{name: "package at root", files: map[string]string{"theme.json": "manifest", "templates/page.gohtml": "page"}},
		{name: "package in directory", files: map[string]string{"demo/theme.json": "manifest", "demo/templates/page.gohtml": "page"}},
		{name: "package with explicit directories", files: map[string]string{"demo/": "", "demo/theme.json": "manifest", "demo/templates/": "", "demo/templates/page.gohtml": "page"}},
		{name: "empty archive", files: map[string]string{}, want: "archive is empty"},
		{name: "multiple roots", files: map[string]string{"one/theme.json": "manifest", "two/file": "file"}, want: "one package"},
		{name: "missing manifest", files: map[string]string{"demo/file": "file"}, want: "theme.json at its package root"},
		{name: "file as parent", files: map[string]string{"demo/theme.json": "manifest", "demo/templates": "file", "demo/templates/page.gohtml": "page"}, want: "conflicts with file"},
		{name: "file and directory", files: map[string]string{"demo/theme.json": "manifest", "demo/templates": "file", "demo/templates/": ""}, want: "duplicate path"},
		{name: "unsafe path", files: map[string]string{"../theme.json": "manifest"}, want: "unsafe path"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files, err := readThemeZip(context.Background(), makeThemeZip(t, test.files))
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("archive returned %v; want %q", err, test.want)
				}
				return
			}
			if err != nil || string(files["theme.json"]) != "manifest" ||
				string(files["templates/page.gohtml"]) != "page" || len(files) != 2 {
				t.Fatalf("extracted files = %v, error = %v", files, err)
			}
		})
	}
}

func TestReadThemeZipEnforcesLimits(t *testing.T) {
	t.Run("entry count", func(t *testing.T) {
		files := make(map[string]string, maxThemeArchiveFiles+1)
		for index := range maxThemeArchiveFiles + 1 {
			files[fmt.Sprintf("demo/%d", index)] = ""
		}
		_, err := readThemeZip(context.Background(), makeThemeZip(t, files))
		if err == nil || !strings.Contains(err.Error(), "more than 4096 entries") {
			t.Fatalf("oversized entry count returned %v", err)
		}
	})
	t.Run("expanded size", func(t *testing.T) {
		data := makeThemeZip(t, map[string]string{"theme.json": "manifest"})
		central := bytes.Index(data, []byte{'P', 'K', 1, 2})
		if central < 0 || central+28 > len(data) {
			t.Fatal("central directory not found")
		}
		binary.LittleEndian.PutUint32(data[central+24:central+28], maxThemePackageSize+1)
		_, err := readThemeZip(context.Background(), data)
		if err == nil || !strings.Contains(err.Error(), "expanded size limit") {
			t.Fatalf("oversized expansion returned %v", err)
		}
	})
	t.Run("combined expanded size", func(t *testing.T) {
		data := makeThemeZip(t, map[string]string{"theme.json": "manifest", "file": "content"})
		cursor := 0
		for range 2 {
			relative := bytes.Index(data[cursor:], []byte{'P', 'K', 1, 2})
			if relative < 0 || cursor+relative+46 > len(data) {
				t.Fatal("central directory not found")
			}
			central := cursor + relative
			binary.LittleEndian.PutUint32(data[central+24:central+28], maxThemePackageSize/2+1)
			cursor = central + 46
		}
		_, err := readThemeZip(context.Background(), data)
		if err == nil || !strings.Contains(err.Error(), "expanded size limit") {
			t.Fatalf("oversized combined expansion returned %v", err)
		}
	})
}

func TestReadThemeZipRejectsCorruptEntry(t *testing.T) {
	data := makeThemeZip(t, map[string]string{"theme.json": "manifest"})
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	offset, err := reader.File[0].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	data[offset] ^= 0xff
	if _, err := readThemeZip(context.Background(), data); err == nil ||
		!strings.Contains(err.Error(), "read theme archive entry") {
		t.Fatalf("corrupted entry returned %v", err)
	}
}

type cancelZIPContext struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

func (ctx *cancelZIPContext) Err() error {
	if ctx.remaining == 0 {
		ctx.cancel()
	}
	ctx.remaining--
	return ctx.Context.Err()
}

func TestReadThemeZipHonorsCancellation(t *testing.T) {
	data := makeThemeZip(t, map[string]string{"theme.json": "manifest"})
	for _, test := range []struct {
		name      string
		remaining int
	}{
		{name: "entry validation", remaining: 0},
		{name: "entry extraction", remaining: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx := &cancelZIPContext{Context: parent, cancel: cancel, remaining: test.remaining}
			if _, err := readThemeZip(ctx, data); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation returned %v", err)
			}
		})
	}
}

func makeThemeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for name, content := range files {
		file, err := writer.Create(name)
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
