package output

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

const (
	stateDirectory  = ".cress"
	statePath       = ".cress/output.json"
	nextStatePath   = ".cress/output.next"
	markerPath      = ".cress-output.json"
	privateMode     = 0o700
	privateFileMode = 0o600
	tokenBytes      = 16
	stateVersion    = 1

	phaseStaging   = "staging"
	phaseReady     = "ready"
	phasePublished = "published"
	outputAbsent   = "absent"
	outputEmpty    = "empty"
)

type ownership struct {
	Version int    `json:"version"`
	Token   string `json:"token"`
}

type transaction struct {
	Token     string `json:"token"`
	Previous  string `json:"previous"`
	HadPublic bool   `json:"had_public"`
	Phase     string `json:"phase"`
}

type state struct {
	Version int          `json:"version"`
	Current string       `json:"current"`
	Pending *transaction `json:"pending,omitempty"`
}

func validToken(token string) bool {
	data, err := hex.DecodeString(token)
	return err == nil && len(data) == tokenBytes && hex.EncodeToString(data) == token
}

func (writer *Writer) loadState() error {
	writer.state = state{Version: stateVersion}
	data, err := writer.readRegular(statePath)
	if err == nil {
		writer.state = state{}
		if err := json.Unmarshal(data, &writer.state); err != nil {
			return fmt.Errorf("invalid output ownership record: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	pending := writer.state.Pending
	if err := writer.state.validate(); err != nil {
		return err
	}
	entries, err := fs.ReadDir(writer.root.FS(), stateDirectory)
	if err != nil {
		return fmt.Errorf("inspect private output state: %w", err)
	}
	for _, entry := range entries {
		name := path.Join(stateDirectory, entry.Name())
		if name == statePath || name == lockPath {
			continue
		}
		if pending != nil && (name == pending.stage() || name == pending.backup()) {
			continue
		}
		return fmt.Errorf("unrecognized recovery evidence at %s", name)
	}
	return nil
}

func (record state) validate() error {
	if record.Version != stateVersion || (record.Current != "" && !validToken(record.Current)) {
		return fmt.Errorf("invalid output ownership version or token")
	}
	if pending := record.Pending; pending != nil && !pending.consistentWith(record.Current) {
		return fmt.Errorf("invalid output transaction record")
	}
	return nil
}

// consistentWith checks tokens, ownership, phase, and the current token.
func (pending transaction) consistentWith(current string) bool {
	if !validToken(pending.Token) || (pending.Previous != "" && !validToken(pending.Previous)) {
		return false
	}
	if pending.Token == pending.Previous || (!pending.HadPublic && pending.Previous != "") {
		return false
	}
	switch pending.Phase {
	case phasePublished:
		return current == pending.Token
	case phaseStaging, phaseReady:
		return pending.Previous == current
	}
	return false
}

func (writer *Writer) readRegular(name string) ([]byte, error) {
	info, err := writer.root.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file, not a symlink or special file", name)
	}
	data, err := writer.root.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return data, nil
}

func (writer *Writer) saveState() error {
	data, err := json.Marshal(writer.state)
	if err != nil {
		return fmt.Errorf("encode output state: %w", err)
	}
	file, err := writer.root.OpenFile(nextStatePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFileMode)
	if err != nil {
		return fmt.Errorf("create next output state: %w", err)
	}
	_, writeErr := file.Write(append(data, '\n'))
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return errors.Join(fmt.Errorf("write output state: %w", err), writer.root.Remove(nextStatePath))
	}
	if err := writer.rename(nextStatePath, statePath); err != nil {
		return fmt.Errorf("install output state (next state preserved): %w", err)
	}
	return nil
}

func (pending transaction) stage() string  { return stateDirectory + "/stage-" + pending.Token }
func (pending transaction) backup() string { return stateDirectory + "/backup-" + pending.Token }

func (writer *Writer) guidance(err error) error {
	paths := "public/ and .cress/"
	if pending := writer.state.Pending; pending != nil {
		paths = "public/, " + pending.stage() + "/, " + pending.backup() + "/ and " + statePath
	}
	return fmt.Errorf("%w; preserved recovery evidence: inspect %s before retrying; do not delete state or adopt unverified output", err, paths)
}

func (writer *Writer) recover() error {
	pending := writer.state.Pending
	if pending == nil {
		return nil
	}
	public, err := writer.inspectOutput("public")
	if err != nil {
		return writer.guidance(err)
	}
	backup, err := writer.inspectOutput(pending.backup())
	if err != nil {
		return writer.guidance(err)
	}
	stage, err := writer.inspectOutput(pending.stage())
	if err != nil {
		return writer.guidance(err)
	}
	if err := pending.checkOwnership(backup, stage); err != nil {
		return writer.guidance(err)
	}
	if public == pending.Token {
		err = writer.recoverPublished(pending, backup, stage)
	} else {
		err = writer.recoverPrevious(pending, public, backup, stage)
	}
	if err != nil {
		return writer.guidance(err)
	}
	writer.state.Pending = nil
	if err := writer.saveState(); err != nil {
		writer.state.Pending = pending
		return writer.guidance(err)
	}
	return nil
}

func (pending transaction) previous() string {
	if pending.Previous == "" {
		return outputEmpty
	}
	return pending.Previous
}

// checkOwnership rejects stage or backup evidence the transaction does not own.
func (pending transaction) checkOwnership(backup, stage string) error {
	if stage != outputAbsent && stage != pending.Token &&
		(pending.Phase != phaseStaging || stage != outputEmpty) {
		return fmt.Errorf("stage ownership mismatch")
	}
	if backup != outputAbsent && (!pending.HadPublic || backup != pending.previous()) {
		return fmt.Errorf("backup ownership mismatch")
	}
	return nil
}

// checkPublished rejects states where new output cannot be shown as published.
func (pending transaction) checkPublished(backup, stage string) error {
	if stage != outputAbsent || pending.Phase == phaseStaging ||
		(pending.Phase == phaseReady && pending.HadPublic && backup == outputAbsent) {
		return fmt.Errorf("ambiguous published transaction")
	}
	return nil
}

// checkPrevious reports whether the previous output must be restored from the
// backup, or is already intact or originally absent.
func (pending transaction) checkPrevious(public, backup string) (restore bool, err error) {
	if pending.Phase == phasePublished {
		return false, fmt.Errorf("confirmed public output cannot be verified")
	}
	switch {
	case public == outputAbsent && pending.HadPublic &&
		backup == pending.previous() && pending.Phase == phaseReady:
		return true, nil
	case public == pending.previous() && pending.HadPublic && backup == outputAbsent:
	case public == outputAbsent && !pending.HadPublic && backup == outputAbsent:
	default:
		return false, fmt.Errorf("ambiguous previous-output transaction")
	}
	return false, nil
}

func (writer *Writer) recoverPublished(pending *transaction, backup, stage string) error {
	if err := pending.checkPublished(backup, stage); err != nil {
		return err
	}
	if pending.Phase != phasePublished {
		writer.state.Current = pending.Token
		pending.Phase = phasePublished
		if err := writer.saveState(); err != nil {
			return fmt.Errorf("new output is published; record publication state: %w", err)
		}
	}
	if backup != outputAbsent {
		if err := writer.removeAll(pending.backup()); err != nil {
			return fmt.Errorf("new output is published; backup cleanup failed: %w", err)
		}
	}
	return nil
}

func (writer *Writer) recoverPrevious(pending *transaction, public, backup, stage string) error {
	restore, err := pending.checkPrevious(public, backup)
	if err != nil {
		return err
	}
	if restore {
		if err := writer.rename(pending.backup(), "public"); err != nil {
			return fmt.Errorf("restore previous output failed: %w", err)
		}
	}
	if stage != outputAbsent {
		if err := writer.removeAll(pending.stage()); err != nil {
			return fmt.Errorf("previous output restored or unchanged; stage cleanup failed: %w", err)
		}
	}
	return nil
}
