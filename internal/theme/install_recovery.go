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
)

const (
	installRecordPath     = "themes/.cress-install-transaction.json"
	nextInstallRecordPath = "themes/.cress-install-transaction.next"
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

// RecoverInstall recovers a verified replacement while the caller holds the
// site's writer lock.
func RecoverInstall(site string) (recoverErr error) {
	root, err := os.OpenRoot(site)
	if err != nil {
		return fmt.Errorf("open site for theme recovery: %w", err)
	}
	defer func() { recoverErr = errors.Join(recoverErr, root.Close()) }()
	info, err := root.Lstat("themes")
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

func recoverInstall(root *os.Root) error {
	record, err := readInstallRecord(root, installRecordPath)
	next, nextErr := readInstallRecord(root, nextInstallRecordPath)
	if errors.Is(err, fs.ErrNotExist) && errors.Is(nextErr, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return installGuidance(err)
	}
	if nextErr != nil && !errors.Is(nextErr, fs.ErrNotExist) {
		return installGuidance(nextErr)
	}
	destination := path.Join("themes", record.Name)
	current, err := inspectInstallIdentity(root, destination)
	if err != nil {
		return installGuidance(err)
	}
	stage, err := inspectInstallIdentity(root, record.Stage)
	if err != nil {
		return installGuidance(err)
	}
	backup, err := inspectInstallIdentity(root, record.Backup)
	if err != nil {
		return installGuidance(err)
	}
	empty := installIdentity{}
	if stage != empty && stage != record.Replacement || backup != empty && backup != record.Previous {
		return installGuidance(fmt.Errorf("theme transaction directory identity changed"))
	}
	if nextErr == nil {
		prepared := next
		prepared.Version = installRecordVersion
		prepared.Phase = ""
		if record.Version != installRecordVersion || next.Phase != installPhaseCommitted || prepared != record ||
			current != record.Replacement || stage != empty || backup != record.Previous {
			return installGuidance(fmt.Errorf("ambiguous next theme transaction record"))
		}
		if err := root.Remove(nextInstallRecordPath); err != nil {
			return installGuidance(fmt.Errorf("remove verified next theme transaction record: %w", err))
		}
	}
	if record.Phase == installPhaseCommitted {
		if current != record.Replacement || stage != empty {
			return installGuidance(fmt.Errorf("ambiguous committed theme transaction"))
		}
		if backup != empty {
			if err := root.RemoveAll(record.Backup); err != nil {
				return installGuidance(fmt.Errorf("remove verified previous theme backup: %w", err))
			}
		}
		if err := root.Remove(installRecordPath); err != nil {
			return installGuidance(fmt.Errorf("remove committed theme transaction record: %w", err))
		}
		return nil
	}
	switch {
	case current == record.Previous && backup == empty:
	case current == empty && backup == record.Previous:
		if err := renameInstallDirectory(root, record.Backup, destination); err != nil {
			return installGuidance(fmt.Errorf("restore previous theme: %w", err))
		}
	case current == record.Replacement && backup == record.Previous && stage == empty:
		if err := renameInstallDirectory(root, destination, record.Stage); err != nil {
			return installGuidance(fmt.Errorf("move interrupted replacement aside: %w", err))
		}
		if err := renameInstallDirectory(root, record.Backup, destination); err != nil {
			return installGuidance(fmt.Errorf("restore previous theme: %w", err))
		}
		stage = record.Replacement
	default:
		return installGuidance(fmt.Errorf("ambiguous theme transaction"))
	}
	if stage != empty {
		if err := root.RemoveAll(record.Stage); err != nil {
			return installGuidance(fmt.Errorf("remove verified theme stage: %w", err))
		}
	}
	if err := root.Remove(installRecordPath); err != nil {
		return installGuidance(fmt.Errorf("remove theme transaction record: %w", err))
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
	if path.Dir(name) != "themes" || !strings.HasPrefix(path.Base(name), prefix) {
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
