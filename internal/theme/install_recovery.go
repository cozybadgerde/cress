package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"

	"github.com/cozybadgerde/cress/internal/output"
)

const (
	installRecordPath     = themesDirectory + "/.cress-install-transaction.json"
	nextInstallRecordPath = themesDirectory + "/.cress-install-transaction.next"
	installPhaseCommitted = "committed"
	installRecordVersion  = 1
	// Older executables must refuse committed records instead of rolling them back.
	committedInstallRecordVersion = 2
)

type installIdentity struct {
	Device string `json:"device"`
	Inode  uint64 `json:"inode"`
	Digest string `json:"digest"`
}

type installRecord struct {
	Version     int             `json:"version"`
	Phase       string          `json:"phase,omitempty"`
	Name        string          `json:"name"`
	Stage       string          `json:"stage"`
	Backup      string          `json:"backup"`
	Previous    installIdentity `json:"previous"`
	Replacement installIdentity `json:"replacement"`
}

// RecoverInstall recovers a verified replacement under the caller's site
// writer lock.
func RecoverInstall(site output.LockedSite) (recoverErr error) {
	if site.Path() == "" {
		return errors.New("theme recovery requires the site writer lock")
	}
	root, err := os.OpenRoot(site.Path())
	if err != nil {
		return fmt.Errorf("open site for theme recovery: %w", err)
	}
	defer func() { recoverErr = errors.Join(recoverErr, root.Close()) }()
	info, err := root.Lstat(themesDirectory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect themes for recovery: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("themes must be a real directory, not a symlink or file")
	}
	return recoverInstall(root)
}

// recoveryState is the transaction evidence found in themes/.
type recoveryState struct {
	record  installRecord
	next    installRecord
	hasNext bool
	current installIdentity
	stage   installIdentity
	backup  installIdentity
}

type recoveryRestore int

const (
	keepCurrentTheme recoveryRestore = iota
	restoreBackupTheme
	replaceWithBackupTheme
)

// recoveryPlan lists verified actions; recoverInstall applies them in field order.
type recoveryPlan struct {
	removeNext   bool
	committed    bool
	removeBackup bool
	restore      recoveryRestore
	removeStage  bool
}

func recoverInstall(root *os.Root) error {
	state, found, err := readRecoveryState(root)
	if err != nil {
		return installGuidance(err)
	}
	if !found {
		return nil
	}
	plan, err := classifyRecovery(state)
	if err != nil {
		return installGuidance(err)
	}
	if err := applyRecovery(root, state.record, plan); err != nil {
		return installGuidance(err)
	}
	return nil
}

func readRecoveryState(root *os.Root) (recoveryState, bool, error) {
	record, err := readInstallRecord(root, installRecordPath)
	next, nextErr := readInstallRecord(root, nextInstallRecordPath)
	if errors.Is(err, fs.ErrNotExist) && errors.Is(nextErr, fs.ErrNotExist) {
		return recoveryState{}, false, nil
	}
	if err != nil {
		return recoveryState{}, false, err
	}
	if nextErr != nil && !errors.Is(nextErr, fs.ErrNotExist) {
		return recoveryState{}, false, nextErr
	}
	state := recoveryState{record: record, next: next, hasNext: nextErr == nil}
	for _, target := range []struct {
		name     string
		identity *installIdentity
	}{
		{themePath(record.Name), &state.current},
		{record.Stage, &state.stage},
		{record.Backup, &state.backup},
	} {
		if *target.identity, err = inspectInstallIdentity(root, target.name); err != nil {
			return recoveryState{}, false, err
		}
	}
	return state, true, nil
}

// classifyRecovery accepts only states left by a known interruption point.
func classifyRecovery(state recoveryState) (recoveryPlan, error) {
	record, current, stage, backup := state.record, state.current, state.stage, state.backup
	empty := installIdentity{}
	if stage != empty && stage != record.Replacement || backup != empty && backup != record.Previous {
		return recoveryPlan{}, errors.New("theme transaction directory identity changed")
	}
	if state.hasNext && !pendingCommitVerified(state) {
		return recoveryPlan{}, errors.New("ambiguous next theme transaction record")
	}
	plan := recoveryPlan{removeNext: state.hasNext}
	if record.Phase == installPhaseCommitted {
		if current != record.Replacement || stage != empty {
			return recoveryPlan{}, errors.New("ambiguous committed theme transaction")
		}
		plan.committed = true
		plan.removeBackup = backup != empty
		return plan, nil
	}
	switch {
	case current == record.Previous && backup == empty:
		plan.restore = keepCurrentTheme
	case current == empty && backup == record.Previous:
		plan.restore = restoreBackupTheme
	case current == record.Replacement && backup == record.Previous && stage == empty:
		plan.restore = replaceWithBackupTheme
	default:
		return recoveryPlan{}, errors.New("ambiguous theme transaction")
	}
	plan.removeStage = stage != empty || plan.restore == replaceWithBackupTheme
	return plan, nil
}

// pendingCommitVerified reports whether the next record only commits the
// current record and the replacement is in place.
func pendingCommitVerified(state recoveryState) bool {
	prepared := state.next
	prepared.Version = installRecordVersion
	prepared.Phase = ""
	return state.record.Version == installRecordVersion && state.next.Phase == installPhaseCommitted &&
		prepared == state.record && state.current == state.record.Replacement &&
		state.stage == installIdentity{} && state.backup == state.record.Previous
}

func applyRecovery(root *os.Root, record installRecord, plan recoveryPlan) error {
	if plan.removeNext {
		if err := root.Remove(nextInstallRecordPath); err != nil {
			return fmt.Errorf("remove verified next theme transaction record: %w", err)
		}
	}
	if plan.committed {
		if plan.removeBackup {
			if err := root.RemoveAll(record.Backup); err != nil {
				return fmt.Errorf("remove verified previous theme backup: %w", err)
			}
		}
		if err := root.Remove(installRecordPath); err != nil {
			return fmt.Errorf("remove committed theme transaction record: %w", err)
		}
		return nil
	}
	if err := restoreRecoveredTheme(root, record, plan.restore); err != nil {
		return err
	}
	if plan.removeStage {
		if err := root.RemoveAll(record.Stage); err != nil {
			return fmt.Errorf("remove verified theme stage: %w", err)
		}
	}
	if err := root.Remove(installRecordPath); err != nil {
		return fmt.Errorf("remove theme transaction record: %w", err)
	}
	return nil
}

func restoreRecoveredTheme(root *os.Root, record installRecord, restore recoveryRestore) error {
	destination := themePath(record.Name)
	if restore == replaceWithBackupTheme {
		if err := renameInstallDirectory(root, destination, record.Stage); err != nil {
			return fmt.Errorf("move interrupted replacement aside: %w", err)
		}
	}
	if restore == restoreBackupTheme || restore == replaceWithBackupTheme {
		if err := renameInstallDirectory(root, record.Backup, destination); err != nil {
			return fmt.Errorf("restore previous theme: %w", err)
		}
	}
	return nil
}

func readInstallRecord(root *os.Root, name string) (installRecord, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return installRecord{}, err
	}
	if !info.Mode().IsRegular() {
		return installRecord{}, fmt.Errorf("theme transaction record %s is not a regular file", name)
	}
	data, err := root.ReadFile(name)
	if err != nil {
		return installRecord{}, err
	}
	var record installRecord
	if err := json.Unmarshal(data, &record); err != nil || !record.valid() {
		return installRecord{}, fmt.Errorf("invalid theme transaction record %s", name)
	}
	expected, err := json.Marshal(record)
	if err != nil || !bytes.Equal(data, expected) {
		return installRecord{}, errors.Join(fmt.Errorf("unrecognized theme transaction record %s", name), err)
	}
	return record, nil
}

func commitInstall(root *os.Root, record installRecord, previous []byte) error {
	record.Version = committedInstallRecordVersion
	record.Phase = installPhaseCommitted
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode committed theme transaction: %w", err)
	}
	file, err := root.OpenFile(nextInstallRecordPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create next theme transaction: %w", err)
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return fmt.Errorf("write next theme transaction: %w", err)
	}
	info, err := root.Lstat(installRecordPath)
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(fmt.Errorf("theme transaction record changed before commit"), err)
	}
	current, err := root.ReadFile(installRecordPath)
	if err != nil || !bytes.Equal(current, previous) {
		return errors.Join(fmt.Errorf("theme transaction record changed before commit"), err)
	}
	if err := root.Rename(nextInstallRecordPath, installRecordPath); err != nil {
		return fmt.Errorf("commit theme transaction: %w", err)
	}
	return nil
}

func (record installRecord) valid() bool {
	return (record.Version == installRecordVersion && record.Phase == "" ||
		record.Version == committedInstallRecordVersion && record.Phase == installPhaseCommitted) && ValidName(record.Name) &&
		validInstallPath(record.Stage, installStagePrefix) &&
		validInstallPath(record.Backup, installBackupPrefix) &&
		record.Previous != (installIdentity{}) && record.Replacement != (installIdentity{})
}

func validInstallPath(name, prefix string) bool {
	if path.Dir(name) != themesDirectory || !strings.HasPrefix(path.Base(name), prefix) {
		return false
	}
	token := strings.TrimPrefix(path.Base(name), prefix)
	decoded, err := hex.DecodeString(token)
	return err == nil && len(decoded) == 12 && hex.EncodeToString(decoded) == token
}

func installGuidance(err error) error {
	return fmt.Errorf("%w; theme recovery evidence preserved in themes/: inspect %s, %s if present, and the named directories before retrying",
		err, installRecordPath, nextInstallRecordPath)
}

func inspectInstallIdentity(root *os.Root, name string) (installIdentity, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return installIdentity{}, nil
	}
	if err != nil {
		return installIdentity{}, fmt.Errorf("inspect %s: %w", name, err)
	}
	if !info.IsDir() {
		return installIdentity{}, fmt.Errorf("%s must be a real directory", name)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return installIdentity{}, fmt.Errorf("cannot verify directory identity for %s", name)
	}
	hash := sha256.New()
	err = fs.WalkDir(root.FS(), name, func(entryPath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		entryInfo, err := root.Lstat(entryPath)
		if err != nil {
			return err
		}
		relative := strings.TrimPrefix(entryPath, name)
		_, _ = fmt.Fprintf(hash, "%q:%d:%d:", relative, entryInfo.Mode(), entryInfo.Size())
		switch {
		case entryInfo.IsDir():
		case entryInfo.Mode().IsRegular():
			file, err := root.Open(entryPath)
			if err != nil {
				return err
			}
			fileHash := sha256.New()
			_, copyErr := io.Copy(fileHash, file)
			if err := errors.Join(copyErr, file.Close()); err != nil {
				return err
			}
			_, _ = hash.Write(fileHash.Sum(nil))
		case entryInfo.Mode()&os.ModeSymlink != 0:
			target, err := root.Readlink(entryPath)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(hash, "%q", target)
		default:
			return fmt.Errorf("%s is not a regular file, directory, or symlink", entryPath)
		}
		return nil
	})
	if err != nil {
		return installIdentity{}, fmt.Errorf("verify theme directory %s: %w", name, err)
	}
	return installIdentity{Device: fmt.Sprint(stat.Dev), Inode: stat.Ino, Digest: hex.EncodeToString(hash.Sum(nil))}, nil
}
