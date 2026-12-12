package theme

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cozybadgerde/cress/internal/output"
	"github.com/cozybadgerde/cress/internal/render/templatecheck"
)

const (
	maxThemeArchiveSize  = 64 << 20
	maxThemePackageSize  = 64 << 20
	maxThemeArchiveFiles = 4096
	themeDownloadTimeout = 2 * time.Minute
	themeDirectoryMode   = 0o755
	themePackageFileMode = 0o644
)

// InstallRequest identifies a local or remote theme archive to validate.
type InstallRequest struct {
	Source    string
	Version   string
	Language  string
	Transport http.RoundTripper
}

// PreparedInstall holds a validated theme package ready to install.
type PreparedInstall struct {
	name  string
	files map[string][]byte
}

// InstallOptions supplies the site directory and installation confirmation.
type InstallOptions struct {
	Site    string
	Confirm func(destination string, existing bool) (bool, error)
}

// Name returns the validated theme name.
func (prepared PreparedInstall) Name() string { return prepared.name }

// PrepareInstall reads and validates a local ZIP archive or HTTPS URL.
func PrepareInstall(ctx context.Context, request InstallRequest) (prepared PreparedInstall, warnings []string, prepareErr error) {
	if strings.TrimSpace(request.Source) == "" {
		return prepared, nil, fmt.Errorf("theme archive source is required")
	}
	if request.Language == "" {
		request.Language = "en"
	}
	if err := ctx.Err(); err != nil {
		return prepared, nil, err
	}
	archive, err := readThemeArchive(ctx, request.Source, request.Transport)
	if err != nil {
		return prepared, nil, err
	}
	files, err := readThemeZip(ctx, archive)
	if err != nil {
		return prepared, nil, err
	}
	pkg, warnings, err := preparePackage(themeFiles(files), Request{Language: request.Language})
	if err != nil {
		return prepared, warnings, fmt.Errorf("validate theme package: %w", err)
	}
	compatibilityWarnings, err := CheckCompatibility(pkg.Manifest, request.Version)
	warnings = append(warnings, compatibilityWarnings...)
	if err != nil {
		return prepared, warnings, fmt.Errorf("validate theme compatibility: %w", err)
	}
	pkg.CheckTranslations()
	_, _, err = templatecheck.Parse(templatecheck.Source{
		Name: pkg.Manifest.Name, Templates: pkg.Templates, Required: RequiredTemplateNames(),
		Asset: pkg.AssetURL, Label: pkg.Label,
	})
	warnings = append(warnings, pkg.Warnings()...)
	if err != nil {
		return prepared, warnings, fmt.Errorf("validate theme %s templates and labels: %w", pkg.Manifest.Name, err)
	}
	return PreparedInstall{
		name: pkg.Manifest.Name, files: files,
	}, warnings, nil
}

// Install writes a prepared package into the site's themes directory.
// Confirm is called for every installation while the site lock is held.
func Install(ctx context.Context, prepared PreparedInstall, options InstallOptions) (installErr error) {
	if !ValidName(prepared.name) || len(prepared.files) == 0 {
		return fmt.Errorf("theme installation requires a validated package")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	site, err := filepath.Abs(options.Site)
	if err != nil {
		return fmt.Errorf("resolve site for theme installation: %w", err)
	}
	site, err = filepath.EvalSymlinks(site)
	if err != nil {
		return fmt.Errorf("resolve site for theme installation: %w", err)
	}
	lock, err := output.AcquireSiteLock(ctx, site)
	if err != nil {
		return err
	}
	defer func() { installErr = errors.Join(installErr, lock.Close()) }()
	root, err := os.OpenRoot(site)
	if err != nil {
		return fmt.Errorf("open site for theme installation: %w", err)
	}
	defer func() { installErr = errors.Join(installErr, root.Close()) }()

	if err := ensureThemeDirectory(root, "themes directory"); err != nil {
		return err
	}
	if err := recoverInstall(root); err != nil {
		return err
	}
	installation := themeInstallation{root: root, name: prepared.name}
	defer func() { installErr = errors.Join(installErr, installation.cleanupStage()) }()
	if err := installation.stageFiles(ctx, prepared.files); err != nil {
		return err
	}
	existing, err := installation.confirm(site, options.Confirm)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if existing == (installIdentity{}) {
		return installation.publishNew()
	}
	return installation.replace(existing)
}

type themeInstallation struct {
	root  *os.Root
	name  string
	stage string
}

func (installation *themeInstallation) stageFiles(ctx context.Context, files map[string][]byte) error {
	stage, err := uniqueInstallPath(installation.root, installStagePath)
	if err != nil {
		return fmt.Errorf("reserve theme installation directory: %w", err)
	}
	if err := installation.root.Mkdir(stage, themeDirectoryMode); err != nil {
		return fmt.Errorf("create theme staging directory: %w", err)
	}
	installation.stage = stage
	return (themeStage{root: installation.root, path: stage, files: files}).write(ctx)
}

func (installation *themeInstallation) cleanupStage() error {
	if installation.stage == "" {
		return nil
	}
	if err := installation.root.RemoveAll(installation.stage); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove theme installation staging directory: %w", err)
	}
	return nil
}

func (installation *themeInstallation) confirm(site string, confirm func(string, bool) (bool, error)) (installIdentity, error) {
	destination := path.Join("themes", installation.name)
	existing, err := inspectInstallIdentity(installation.root, destination)
	if err != nil {
		return installIdentity{}, err
	}
	hasExisting := existing != (installIdentity{})
	if confirm == nil {
		return installIdentity{}, fmt.Errorf("theme installation requires interactive confirmation")
	}
	confirmed, err := confirm(filepath.Join(site, filepath.FromSlash(destination)), hasExisting)
	if err != nil {
		return installIdentity{}, err
	}
	if !confirmed {
		return installIdentity{}, fmt.Errorf("theme installation cancelled")
	}
	current, err := inspectInstallIdentity(installation.root, destination)
	if err != nil {
		return installIdentity{}, err
	}
	if current != existing {
		return installIdentity{}, fmt.Errorf("theme destination changed during confirmation; refusing installation")
	}
	return existing, nil
}

func (installation *themeInstallation) publishNew() error {
	destination := path.Join("themes", installation.name)
	if _, err := installation.root.Lstat(destination); err == nil {
		return fmt.Errorf("theme %s appeared during installation; refusing to overwrite it", installation.name)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("inspect theme destination %s: %w", installation.name, err)
	}
	if err := renameInstallDirectory(installation.root, installation.stage, destination); err != nil {
		return fmt.Errorf("install theme %s: %w", installation.name, err)
	}
	installation.stage = ""
	return nil
}

func (installation *themeInstallation) replace(previous installIdentity) error {
	record, data, err := installation.beginReplacement(previous)
	if err != nil {
		return err
	}
	return installation.publishReplacement(record, data)
}

func (installation *themeInstallation) beginReplacement(previous installIdentity) (installRecord, []byte, error) {
	backup, err := uniqueInstallPath(installation.root, installBackupPath)
	if err != nil {
		return installRecord{}, nil, fmt.Errorf("reserve previous theme backup: %w", err)
	}
	replacement, err := inspectInstallIdentity(installation.root, installation.stage)
	if err != nil {
		return installRecord{}, nil, err
	}
	record := installRecord{
		Version: installRecordVersion, Name: installation.name, Stage: installation.stage, Backup: backup,
		Previous: previous, Replacement: replacement,
	}
	data, err := json.Marshal(record)
	if err != nil {
		return installRecord{}, nil, fmt.Errorf("encode theme transaction: %w", err)
	}
	file, err := installation.root.OpenFile(installRecordPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return installRecord{}, nil, installGuidance(fmt.Errorf("create theme transaction: %w", err))
	}
	// Once the record exists, recovery owns the stage even if writing fails.
	installation.stage = ""
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return installRecord{}, nil, installGuidance(fmt.Errorf("write theme transaction: %w", err))
	}
	return record, data, nil
}

func (installation *themeInstallation) publishReplacement(record installRecord, data []byte) error {
	destination := path.Join("themes", record.Name)
	current, err := inspectInstallIdentity(installation.root, destination)
	if err != nil || current != record.Previous {
		return installGuidance(errors.Join(fmt.Errorf("theme destination changed before replacement"), err))
	}
	if err := renameInstallDirectory(installation.root, destination, record.Backup); err != nil {
		return errors.Join(fmt.Errorf("move previous theme %s aside: %w", installation.name, err), recoverInstall(installation.root))
	}
	if err := renameInstallDirectory(installation.root, record.Stage, destination); err != nil {
		return errors.Join(fmt.Errorf("install replacement theme %s: %w", installation.name, err), recoverInstall(installation.root))
	}
	if err := installation.verifyReplacement(record); err != nil {
		return err
	}
	if err := commitInstall(installation.root, record, data); err != nil {
		return installGuidance(err)
	}
	if err := recoverInstall(installation.root); err != nil {
		return fmt.Errorf("theme %s installed, but previous theme cleanup failed: %w", installation.name, err)
	}
	return nil
}

func (installation *themeInstallation) verifyReplacement(record installRecord) error {
	verifiedBackup, err := inspectInstallIdentity(installation.root, record.Backup)
	if err != nil || verifiedBackup != record.Previous {
		return installGuidance(errors.Join(fmt.Errorf("previous theme backup changed"), err))
	}
	current, err := inspectInstallIdentity(installation.root, path.Join("themes", record.Name))
	if err != nil || current != record.Replacement {
		return installGuidance(errors.Join(fmt.Errorf("replacement theme changed before commit"), err))
	}
	remainingStage, err := inspectInstallIdentity(installation.root, record.Stage)
	if err != nil || remainingStage != (installIdentity{}) {
		return installGuidance(errors.Join(fmt.Errorf("theme stage changed before commit"), err))
	}
	return nil
}

func ensureThemeDirectory(root *os.Root, inspectName string) error {
	info, err := root.Lstat("themes")
	if errors.Is(err, fs.ErrNotExist) {
		if err := root.Mkdir("themes", themeDirectoryMode); err != nil {
			return fmt.Errorf("create themes directory: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect %s: %w", inspectName, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("themes must be a real directory, not a symlink or file")
	}
	return nil
}

func uniqueInstallPath(root *os.Root, pathForToken func(string) string) (string, error) {
	for range 10 {
		token := make([]byte, 12)
		if _, err := rand.Read(token); err != nil {
			return "", err
		}
		name := pathForToken(hex.EncodeToString(token))
		if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("could not choose a unique theme installation path")
}

type themeStage struct {
	root  *os.Root
	path  string
	files map[string][]byte
}

func (stage themeStage) write(ctx context.Context) error {
	names := mapsKeys(stage.files)
	slices.Sort(names)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := stage.makeParents(path.Dir(name)); err != nil {
			return fmt.Errorf("create directory for %s: %w", name, err)
		}
		destination := path.Join(stage.path, name)
		file, err := stage.root.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, themePackageFileMode)
		if err != nil {
			return fmt.Errorf("create theme file %s: %w", name, err)
		}
		_, writeErr := file.Write(stage.files[name])
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return fmt.Errorf("write theme file %s: %w", name, err)
		}
	}
	return nil
}

func (stage themeStage) makeParents(directory string) error {
	if directory == "." {
		return nil
	}
	current := stage.path
	for _, segment := range strings.Split(directory, "/") {
		current = path.Join(current, segment)
		if err := stage.root.Mkdir(current, themeDirectoryMode); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				return err
			}
			info, inspectErr := stage.root.Lstat(current)
			if inspectErr != nil {
				return inspectErr
			}
			if !info.IsDir() {
				return fmt.Errorf("%s is not a real directory", current)
			}
		}
	}
	return nil
}

func mapsKeys(files map[string][]byte) []string {
	keys := make([]string, 0, len(files))
	for name := range files {
		keys = append(keys, name)
	}
	return keys
}

func readThemeArchive(ctx context.Context, source string, transport http.RoundTripper) ([]byte, error) {
	parsed, isURL, err := parseThemeURL(source)
	if err != nil {
		return nil, err
	}
	if !isURL {
		return readLocalThemeArchive(source)
	}
	return downloadThemeArchive(ctx, parsed, transport)
}

func readLocalThemeArchive(source string) (archive []byte, readErr error) {
	root, err := os.OpenRoot(filepath.Dir(source))
	if err != nil {
		return nil, fmt.Errorf("open theme archive directory: %w", err)
	}
	defer func() { readErr = errors.Join(readErr, root.Close()) }()
	name := filepath.Base(source)
	info, err := root.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("inspect theme archive %q: %w", source, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("theme archive %q must be a regular file", source)
	}
	if info.Size() > maxThemeArchiveSize {
		return nil, fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20)
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open theme archive %q: %w", source, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxThemeArchiveSize+1))
	closeErr := file.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, fmt.Errorf("read theme archive %q: %w", source, err)
	}
	if len(data) > maxThemeArchiveSize {
		return nil, fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20)
	}
	return data, nil
}

func parseThemeURL(source string) (*url.URL, bool, error) {
	parsed, err := url.Parse(source)
	if err != nil {
		return nil, false, fmt.Errorf("invalid theme archive source: %w", err)
	}
	if parsed.Scheme == "" || filepath.VolumeName(source) != "" {
		return nil, false, nil
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return nil, false, fmt.Errorf("theme archive URL must use HTTPS")
	}
	if parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return nil, false, fmt.Errorf("theme archive URL must have a host and must not contain credentials or a fragment")
	}
	return parsed, true, nil
}

func downloadThemeArchive(ctx context.Context, archiveURL *url.URL, transport http.RoundTripper) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create theme archive request: %w", err)
	}
	client := &http.Client{Transport: transport, Timeout: themeDownloadTimeout}
	client.CheckRedirect = func(request *http.Request, previous []*http.Request) error {
		if len(previous) >= 10 {
			return fmt.Errorf("too many redirects")
		}
		if !strings.EqualFold(request.URL.Scheme, "https") || request.URL.User != nil {
			return fmt.Errorf("theme archive redirects must remain on HTTPS without credentials")
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download theme archive: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		closeErr := response.Body.Close()
		return nil, errors.Join(fmt.Errorf("download theme archive: unexpected HTTP status %s", response.Status), closeErr)
	}
	if response.ContentLength > maxThemeArchiveSize {
		closeErr := response.Body.Close()
		return nil, errors.Join(fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20), closeErr)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxThemeArchiveSize+1))
	closeErr := response.Body.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return nil, fmt.Errorf("read downloaded theme archive: %w", err)
	}
	if len(data) > maxThemeArchiveSize {
		return nil, fmt.Errorf("theme archive exceeds the %d MiB size limit", maxThemeArchiveSize>>20)
	}
	return data, nil
}

func readThemeZip(ctx context.Context, data []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open theme ZIP archive: %w", err)
	}
	if len(reader.File) > maxThemeArchiveFiles {
		return nil, fmt.Errorf("theme archive contains more than %d entries", maxThemeArchiveFiles)
	}
	entries := make([]zipEntry, 0, len(reader.File))
	seen := make(map[string]bool, len(reader.File))
	var expandedSize uint64
	for _, file := range reader.File {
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
	prefix, err := themeArchivePrefix(entries)
	if err != nil {
		return nil, err
	}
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
		opened, err := entry.file.Open()
		if err != nil {
			return nil, fmt.Errorf("open theme archive entry %q: %w", name, err)
		}
		content, readErr := io.ReadAll(io.LimitReader(opened, maxThemePackageSize+1))
		closeErr := opened.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return nil, fmt.Errorf("read theme archive entry %q: %w", name, err)
		}
		if uint64(len(content)) != entry.file.UncompressedSize64 {
			return nil, fmt.Errorf("theme archive entry %q has an invalid size", name)
		}
		files[name] = content
	}
	if _, exists := files["theme.json"]; !exists {
		return nil, fmt.Errorf("theme archive must contain theme.json at its package root")
	}
	for name := range files {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if _, exists := files[parent]; exists {
				return nil, fmt.Errorf("theme archive path %q conflicts with file %q", name, parent)
			}
		}
		if directories[name] {
			return nil, fmt.Errorf("theme archive path %q is both a file and directory", name)
		}
	}
	return files, nil
}

type zipEntry struct {
	file      *zip.File
	name      string
	directory bool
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
		if entry.name == "theme.json" && !entry.directory {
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
