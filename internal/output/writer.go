package output

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

// Writer manages transactions against one fixed output target.
type Writer struct {
	root      *os.Root
	lock      *siteLock
	site      LockedSite
	state     state
	rename    func(string, string) error
	removeAll func(string) error
}

func newWriter(root *os.Root) *Writer {
	return &Writer{root: root, rename: root.Rename, removeAll: root.RemoveAll}
}

// Acquire fails fast on contention and recovers only verified transactions.
func Acquire(ctx context.Context, site string) (_ *Writer, acquireErr error) {
	lock, err := acquireSiteLock(ctx, site)
	if err != nil {
		return nil, err
	}
	root, err := lock.root.OpenRoot(".")
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open output target: %w", err), lock.Close())
	}
	writer := newWriter(root)
	writer.lock = lock
	writer.site = LockedSite{path: lock.site}
	defer func() {
		if acquireErr != nil {
			acquireErr = errors.Join(acquireErr, writer.Close())
		}
	}()
	if err := writer.prepare(); err != nil {
		return nil, err
	}
	return writer, nil
}

// Site returns the locked site while a build or preview attempt holds its lock.
func (writer *Writer) Site() LockedSite { return writer.site }

func ensurePrivate(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		if err := root.Mkdir(name, privateMode); err != nil && !errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("create private writer state: %w", err)
		}
		info, err = root.Lstat(name)
	}
	if err != nil {
		return fmt.Errorf("inspect private writer state: %w", err)
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s must be a real private directory (mode 0700), not a symlink or file", name)
	}
	return nil
}

func (writer *Writer) prepare() error {
	if err := writer.loadState(); err != nil {
		return writer.guidance(err)
	}
	if err := writer.recover(); err != nil {
		return err
	}
	return nil
}

// Close closes the target and releases any site lock owned by this writer.
func (writer *Writer) Close() error {
	var err error
	if writer.root != nil {
		err = writer.root.Close()
		writer.root = nil
	}
	if writer.lock != nil {
		err = errors.Join(err, writer.lock.Close())
		writer.lock = nil
	}
	if err != nil {
		return fmt.Errorf("close site writer: %w", err)
	}
	return nil
}

// inspectOutput returns absent, empty, or an ownership token, refusing other states.
func (writer *Writer) inspectOutput(name string) (string, error) {
	info, err := writer.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return outputAbsent, nil
	}
	if err != nil {
		return "", fmt.Errorf("inspect %s: %w", name, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("refuse %s: output must be a real directory, not a symlink or file", name)
	}
	entries, err := fs.ReadDir(writer.root.FS(), name)
	if err != nil {
		return "", fmt.Errorf("inspect %s contents: %w", name, err)
	}
	if len(entries) == 0 {
		return outputEmpty, nil
	}
	data, err := writer.readRegular(path.Join(name, markerPath))
	if err != nil {
		return "", fmt.Errorf("refuse nonempty %s without verifiable Cress ownership: %w", name, err)
	}
	var marker ownership
	if err := json.Unmarshal(data, &marker); err != nil || marker.Version != stateVersion || !validToken(marker.Token) {
		return "", fmt.Errorf("refuse %s: invalid ownership marker", name)
	}
	return marker.Token, nil
}

// Write stages all files before touching public, then replaces verified output.
func (writer *Writer) Write(ctx context.Context, files []File) error {
	if err := Validate(files); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := writer.loadState(); err != nil {
		return writer.guidance(err)
	}
	if err := writer.recover(); err != nil {
		return err
	}
	current, err := writer.inspectOutput("public")
	if err != nil {
		return err
	}
	if current != outputAbsent && current != outputEmpty && current != writer.state.Current {
		return fmt.Errorf("refuse public: ownership marker does not match private site record")
	}
	if current == outputAbsent || current == outputEmpty {
		writer.state.Current = ""
	}
	token := make([]byte, tokenBytes)
	if _, err := rand.Read(token); err != nil {
		return fmt.Errorf("generate ownership token: %w", err)
	}
	pending := &transaction{
		Token: hex.EncodeToString(token), Previous: writer.state.Current,
		HadPublic: current != outputAbsent, Phase: phaseStaging,
	}
	writer.state.Pending = pending
	if err := writer.saveState(); err != nil {
		return writer.guidance(err)
	}
	if err := writer.stage(ctx, files); err != nil {
		return errors.Join(fmt.Errorf("stage output; previous public unchanged: %w", err), writer.recover())
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, writer.recover())
	}
	pending.Phase = phaseReady
	if err := writer.saveState(); err != nil {
		return writer.guidance(err)
	}
	if pending.HadPublic {
		if err := writer.rename("public", pending.backup()); err != nil {
			return errors.Join(fmt.Errorf("preserve previous output: %w", err), writer.recover())
		}
	}
	if err := writer.rename(pending.stage(), "public"); err != nil {
		return errors.Join(fmt.Errorf("publish staged output: %w", err), writer.recover())
	}
	return writer.recover()
}

func (writer *Writer) stage(ctx context.Context, files []File) (stageErr error) {
	pending := writer.state.Pending
	if err := writer.root.Mkdir(pending.stage(), privateMode); err != nil {
		return fmt.Errorf("create stage: %w", err)
	}
	target, err := writer.root.OpenRoot(pending.stage())
	if err != nil {
		return fmt.Errorf("open stage: %w", err)
	}
	defer func() { stageErr = errors.Join(stageErr, target.Close()) }()
	data, err := json.Marshal(ownership{Version: stateVersion, Token: pending.Token})
	if err != nil {
		return err
	}
	if err := writeFile(target, File{Path: markerPath, Source: "Cress ownership marker", Data: data}); err != nil {
		return err
	}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := writeFile(target, file); err != nil {
			return err
		}
	}
	// The stage is private; the published directory must remain readable by hosting tools.
	if err := target.Chmod(".", directoryMode); err != nil {
		return fmt.Errorf("set output permissions: %w", err)
	}
	return nil
}
