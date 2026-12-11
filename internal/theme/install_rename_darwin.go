package theme

import "golang.org/x/sys/unix"

func renameInstallAt(directory int, oldName, newName string) error {
	return unix.RenameatxNp(directory, oldName, directory, newName, unix.RENAME_EXCL)
}
