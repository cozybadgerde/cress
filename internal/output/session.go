package output

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const sessionPattern = "cress-preview-*"

// Session owns one private temporary target created for a single preview.
type Session struct {
	directory string
	site      string
}

// NewSession creates a fresh private target without inspecting deployable output.
func NewSession(site string) (*Session, error) {
	site, err := filepath.Abs(site)
	if err != nil {
		return nil, err
	}
	site, err = filepath.EvalSymlinks(site)
	if err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp("", sessionPattern)
	if err != nil {
		return nil, fmt.Errorf("create preview session: %w", err)
	}
	return &Session{directory: directory, site: site}, nil
}

// Site reports the canonical source whose writer lock protects this session.
func (session *Session) Site() string { return session.site }

// Directory reports the private target, not the deployable site directory.
func (session *Session) Directory() string { return session.directory }

// Attempt holds the shared site writer lock while generating into this session only.
func (session *Session) Attempt(ctx context.Context, generate func(*Writer) error) (token string, attemptErr error) {
	lock, err := acquireSiteLock(ctx, session.site)
	if err != nil {
		token, verifyErr := session.Verify()
		return token, errors.Join(err, verifyErr)
	}
	defer func() { attemptErr = errors.Join(attemptErr, lock.Close()) }()
	root, err := session.openRoot()
	if err != nil {
		return "", err
	}
	writer := newWriter(root)
	defer func() { attemptErr = errors.Join(attemptErr, writer.Close()) }()
	if err := ensurePrivate(root, stateDirectory); err != nil {
		return "", err
	}
	if err := writer.loadState(); err != nil {
		return "", fmt.Errorf("preview target %s: %w", session.directory, writer.guidance(err))
	}
	// Generation errors concern the site, so only output state errors name the
	// preview target.
	recoverErr := writer.recover()
	var generateErr error
	if recoverErr == nil {
		generateErr = generate(writer)
	}
	token, verifyErr := writer.verifiedToken()
	if err := errors.Join(recoverErr, verifyErr); err != nil {
		return token, errors.Join(generateErr, fmt.Errorf("preview target %s: %w", session.directory, err))
	}
	return token, generateErr
}

func (writer *Writer) verifiedToken() (string, error) {
	if err := writer.state.validate(); err != nil {
		return "", err
	}

	token, err := writer.inspectOutput("public")
	if err != nil {
		return "", err
	}
	if validToken(token) && token == writer.state.Current {
		return token, nil
	}
	return "", fmt.Errorf("no verified usable preview output; inspect %s", writer.root.Name())
}

// Verify checks usable session output without mutation or deployable-output access.
func (session *Session) Verify() (token string, verifyErr error) {
	root, err := session.openRoot()
	if err != nil {
		return "", err
	}
	defer func() { verifyErr = errors.Join(verifyErr, root.Close()) }()
	info, err := root.Lstat(stateDirectory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("preview state is not a private real directory: %w", errors.Join(err, fs.ErrInvalid))
	}
	writer := newWriter(root)
	if err := writer.loadState(); err != nil {
		return "", err
	}
	return writer.verifiedToken()
}

// Close removes the session target unless it holds output that no longer verifies.
func (session *Session) Close() error {
	if _, err := os.Lstat(session.directory); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, verifyErr := session.Verify(); verifyErr != nil {
		published, err := session.published()
		if err != nil || published {
			return fmt.Errorf("preserved preview output %s for inspection: %w", session.directory, errors.Join(verifyErr, err))
		}
	}
	if err := os.RemoveAll(session.directory); err != nil {
		return fmt.Errorf("cleanup preview %s: %w", session.directory, err)
	}
	return nil
}

// published reports whether any output or recovery state was ever recorded.
func (session *Session) published() (published bool, publishedErr error) {
	root, err := session.openRoot()
	if err != nil {
		return false, err
	}
	defer func() { publishedErr = errors.Join(publishedErr, root.Close()) }()
	if _, err := root.Lstat("public"); !errors.Is(err, fs.ErrNotExist) {
		return true, err
	}
	if _, err := root.Lstat(stateDirectory); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	writer := newWriter(root)
	if err := writer.loadState(); err != nil {
		return true, err
	}
	return writer.state.Current != "" || writer.state.Pending != nil, nil
}

func (session *Session) openRoot() (*os.Root, error) {
	info, err := os.Lstat(session.directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("preview target %s must remain a private real directory: %w",
			session.directory, errors.Join(err, fs.ErrInvalid))
	}
	return os.OpenRoot(session.directory)
}
