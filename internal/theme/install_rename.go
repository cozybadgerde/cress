package theme

import (
	"errors"
	"fmt"
	"os"
	"path"
)

func renameInstallDirectory(root *os.Root, oldName, newName string) (renameErr error) {
	if path.Dir(oldName) != "themes" || path.Dir(newName) != "themes" {
		return fmt.Errorf("theme transaction paths must be in themes")
	}
	info, err := root.Lstat("themes")
	if err != nil || !info.IsDir() {
		return fmt.Errorf("inspect theme directory for rename: %w", errors.Join(err, os.ErrInvalid))
	}
	directory, err := root.Open("themes")
	if err != nil {
		return fmt.Errorf("open theme directory for rename: %w", err)
	}
	defer func() { renameErr = errors.Join(renameErr, directory.Close()) }()
	opened, err := directory.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return fmt.Errorf("theme directory changed before rename: %w", errors.Join(err, os.ErrInvalid))
	}
	if err := renameInstallAt(int(directory.Fd()), path.Base(oldName), path.Base(newName)); err != nil {
		return fmt.Errorf("rename %s to %s without replacement: %w", oldName, newName, err)
	}
	return nil
}
