//go:build unix

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const (
	dirMode  fs.FileMode = 0o700
	fileMode fs.FileMode = 0o600
)

// ErrSymlinkRejected is returned when a target path or parent directory traverses a symlink.
var ErrSymlinkRejected = errors.New("store: symlink path is not permitted")

// isDarwinSystemRootSymlink allows only macOS built-in top-level OS symlinks
// (/var -> private/var, /tmp -> private/tmp, /etc -> private/etc) so standard
// temp directories like t.TempDir() work on macOS while all other symlinks fail closed.
func isDarwinSystemRootSymlink(path string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	var expected string
	switch path {
	case "/var":
		expected = "private/var"
	case "/tmp":
		expected = "private/tmp"
	case "/etc":
		expected = "private/etc"
	default:
		return false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	return target == expected || target == "/"+expected
}

// checkNoSymlinkAncestors walks every path component from root to path and rejects
// any existing component that is a symbolic link (except macOS OS root symlinks).
// Missing tail components are allowed so callers can create missing directories.
func checkNoSymlinkAncestors(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("store: resolve path: %w", err)
	}
	cleaned := filepath.Clean(absPath)
	parts := strings.Split(strings.TrimPrefix(cleaned, string(filepath.Separator)), string(filepath.Separator))

	cur := string(filepath.Separator)
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				// Remaining components do not exist yet.
				return nil
			}
			return fmt.Errorf("store: stat path component: %w", err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if isDarwinSystemRootSymlink(cur) {
				continue
			}
			return ErrSymlinkRejected
		}
	}
	return nil
}

// ensureSecureParentDir validates that no existing ancestor of dir is a symlink,
// creates any missing directories with mode 0700, and verifies the final directory
// is a real directory (not a symlink or file).
func ensureSecureParentDir(dir string) error {
	if dir == "" || dir == "." {
		return nil
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("store: resolve parent directory: %w", err)
	}
	cleaned := filepath.Clean(absDir)
	if err := checkNoSymlinkAncestors(cleaned); err != nil {
		return err
	}

	parts := strings.Split(strings.TrimPrefix(cleaned, string(filepath.Separator)), string(filepath.Separator))
	cur := string(filepath.Separator)
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if mkErr := os.Mkdir(cur, dirMode); mkErr != nil {
					if !errors.Is(mkErr, os.ErrExist) {
						return fmt.Errorf("store: create directory: %w", mkErr)
					}
				} else {
					if chErr := chmodDirNoFollow(cur, dirMode); chErr != nil {
						return chErr
					}
				}
				fi, err = os.Lstat(cur)
				if err != nil {
					return fmt.Errorf("store: verify directory: %w", err)
				}
				if fi.Mode().Perm()&^dirMode != 0 {
					return fmt.Errorf("store: created directory permissions %04o exceed %04o", fi.Mode().Perm(), dirMode)
				}
			} else {
				return fmt.Errorf("store: stat directory: %w", err)
			}
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if isDarwinSystemRootSymlink(cur) {
				continue
			}
			return ErrSymlinkRejected
		}
		if !fi.IsDir() {
			return errors.New("store: parent path is not a directory")
		}
	}
	return nil
}

// ensureSecureFile opens or creates path without following symlinks, verifies it is
// a regular file, and sets its permissions to 0600.
func ensureSecureFile(path string) error {
	if err := checkNoSymlinkAncestors(path); err != nil {
		return err
	}
	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, uint32(fileMode))
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return ErrSymlinkRejected
		}
		return fmt.Errorf("store: open file: %w", err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("store: stat file: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return errors.New("store: target path is not a regular file")
	}
	if err := f.Chmod(fileMode); err != nil {
		return fmt.Errorf("store: chmod file: %w", err)
	}
	return nil
}

// rejectIfSymlinkOrNonRegular verifies that if path exists, it is neither a symlink
// nor a non-regular file (such as a directory or FIFO).
func rejectIfSymlinkOrNonRegular(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("store: lstat path: %w", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return ErrSymlinkRejected
	}
	if !fi.Mode().IsRegular() {
		return errors.New("store: target path is not a regular file")
	}
	return nil
}

// hardenExistingRegularFile enforces 0600 permissions on an existing file using O_NOFOLLOW
// and optionally fsyncs it. If the file does not exist, it returns nil.
func hardenExistingRegularFile(path string, syncFile bool) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("store: lstat file: %w", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return ErrSymlinkRejected
	}
	if !fi.Mode().IsRegular() {
		return errors.New("store: target path is not a regular file")
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return ErrSymlinkRejected
		}
		return fmt.Errorf("store: open file for chmod: %w", err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()

	if err := f.Chmod(fileMode); err != nil {
		return fmt.Errorf("store: chmod file: %w", err)
	}
	if syncFile {
		if err := f.Sync(); err != nil {
			return fmt.Errorf("store: sync file: %w", err)
		}
	}
	return nil
}

// chmodDirNoFollow sets directory permissions via an O_NOFOLLOW file descriptor
// so chmod can never follow a symlink race.
func chmodDirNoFollow(path string, mode fs.FileMode) error {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return ErrSymlinkRejected
		}
		return fmt.Errorf("store: open directory for chmod: %w", err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("store: stat directory fd: %w", err)
	}
	if !fi.IsDir() {
		return errors.New("store: target path is not a directory")
	}
	if err := f.Chmod(mode); err != nil {
		return fmt.Errorf("store: chmod directory fd: %w", err)
	}
	return nil
}

// syncDir best-effort fsyncs a directory after an atomic rename.
func syncDir(dir string) error {
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), dir)
	defer f.Close()
	return f.Sync()
}
