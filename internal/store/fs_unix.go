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
	"sync"
	"syscall"
)

const (
	dirMode  fs.FileMode = 0o700
	fileMode fs.FileMode = 0o600
)

var (
	// ErrSymlinkRejected is returned when a target path or parent directory traverses a symlink.
	ErrSymlinkRejected = errors.New("store: symlink path is not permitted")

	// ErrInsecurePermissions is returned when a secret directory or database file has permissions looser than 0700/0600.
	ErrInsecurePermissions = errors.New("store: insecure file or directory permissions")

	umaskMu sync.Mutex
)

// withStrictUmask temporarily sets the process umask to 0077 while fn runs so
// sidecar files created indirectly by SQLite (-wal, -shm, VACUUM INTO snapshots)
// are born with owner-only permissions instead of inheriting a looser process umask.
func withStrictUmask(fn func() error) error {
	umaskMu.Lock()
	old := syscall.Umask(0o077)
	defer func() {
		syscall.Umask(old)
		umaskMu.Unlock()
	}()
	return fn()
}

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
// creates any missing directories with mode 0700, and verifies the target leaf directory
// is a real directory with permissions <= 0700 (no group/other access).
func ensureSecureParentDir(dir string) error {
	if dir == "" {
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
		if err := ensureDirComponent(cur); err != nil {
			return err
		}
	}
	return verifyLeafDir(cleaned)
}

func ensureDirComponent(cur string) error {
	fi, err := os.Lstat(cur)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("store: stat directory: %w", err)
		}
		fi, err = createAndVerifyDir(cur)
		if err != nil {
			return err
		}
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		if isDarwinSystemRootSymlink(cur) {
			return nil
		}
		return ErrSymlinkRejected
	}
	if !fi.IsDir() {
		return errors.New("store: parent path is not a directory")
	}
	return nil
}

func createAndVerifyDir(cur string) (fs.FileInfo, error) {
	if mkErr := os.Mkdir(cur, dirMode); mkErr != nil {
		if !errors.Is(mkErr, os.ErrExist) {
			return nil, fmt.Errorf("store: create directory: %w", mkErr)
		}
	} else if chErr := chmodDirNoFollow(cur, dirMode); chErr != nil {
		return nil, chErr
	}
	fi, err := os.Lstat(cur)
	if err != nil {
		return nil, fmt.Errorf("store: verify directory: %w", err)
	}
	if fi.Mode().Perm()&^dirMode != 0 {
		return nil, fmt.Errorf("%w: created directory permissions %04o exceed %04o", ErrInsecurePermissions, fi.Mode().Perm(), dirMode)
	}
	return fi, nil
}

func verifyLeafDir(cleaned string) error {
	leafInfo, err := os.Lstat(cleaned)
	if err != nil {
		return fmt.Errorf("store: stat target directory: %w", err)
	}
	if leafInfo.Mode()&os.ModeSymlink != 0 {
		return ErrSymlinkRejected
	}
	if !leafInfo.IsDir() {
		return errors.New("store: parent path is not a directory")
	}
	if leafInfo.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%w: directory permissions %04o exceed %04o", ErrInsecurePermissions, leafInfo.Mode().Perm(), dirMode)
	}
	return nil
}

// lstatExistingRegularFile checks via lstat only (never open/close) that path traverses
// no symlink ancestors and, if it exists, is a regular file (not a symlink/dir/FIFO).
func lstatExistingRegularFile(path string) (fs.FileInfo, bool, error) {
	if err := checkNoSymlinkAncestors(path); err != nil {
		return nil, false, err
	}
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("store: lstat file: %w", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, false, ErrSymlinkRejected
	}
	if !fi.Mode().IsRegular() {
		return nil, false, errors.New("store: target path is not a regular file")
	}
	return fi, true, nil
}

// ensureSecureFile opens or creates path without following symlinks, verifies it is
// a regular file, and sets its permissions to 0600. If path already exists as a regular
// file with exact 0600 permissions, it returns without opening/closing the file so
// existing POSIX record locks in the same process are never disturbed.
func ensureSecureFile(path string) (retErr error) {
	fi, exists, err := lstatExistingRegularFile(path)
	if err != nil {
		return err
	}
	if exists && fi.Mode().Perm() == fileMode {
		return nil
	}

	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, uint32(fileMode))
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return ErrSymlinkRejected
		}
		return fmt.Errorf("store: open file: %w", err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer func() {
		if cerr := f.Close(); cerr != nil && retErr == nil {
			retErr = fmt.Errorf("store: close file: %w", cerr)
		}
	}()

	fdInfo, err := f.Stat()
	if err != nil {
		return fmt.Errorf("store: stat file: %w", err)
	}
	if !fdInfo.Mode().IsRegular() {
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

// hardenExistingRegularFile verifies no ancestor is a symlink, enforces 0600 permissions
// on an existing regular file using O_NOFOLLOW, and optionally fsyncs it.
// If the file does not exist, it returns nil. When syncFile is false and the file
// already has exact 0600 permissions, it avoids opening/closing the file so POSIX
// record locks in the same process are not cleared.
func hardenExistingRegularFile(path string, syncFile bool) error {
	fi, exists, err := lstatExistingRegularFile(path)
	if err != nil || !exists {
		return err
	}
	if !syncFile && fi.Mode().Perm() == fileMode {
		return nil
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return ErrSymlinkRejected
		}
		if errors.Is(err, syscall.ENOENT) {
			return nil
		}
		return fmt.Errorf("store: open file for chmod: %w", err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer func() { _ = f.Close() }()

	fdInfo, err := f.Stat()
	if err != nil {
		return fmt.Errorf("store: stat file fd: %w", err)
	}
	if !fdInfo.Mode().IsRegular() {
		return errors.New("store: target path is not a regular file")
	}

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

// verifyExistingRegularFileMode checks via lstat only (never open/close) that if path
// exists it traverses no symlink ancestors, is a regular file, and has permissions <= 0600.
// Avoiding open/close is essential after SQLite opens a WAL database because closing any
// descriptor for the database or its -shm sidecar strips all POSIX fcntl record locks
// held by this process on that inode.
func verifyExistingRegularFileMode(path string) error {
	fi, exists, err := lstatExistingRegularFile(path)
	if err != nil || !exists {
		return err
	}
	if fi.Mode().Perm()&^fileMode != 0 {
		return fmt.Errorf("%w: file permissions %04o exceed %04o", ErrInsecurePermissions, fi.Mode().Perm(), fileMode)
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
	defer func() { _ = f.Close() }()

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
	defer func() { _ = f.Close() }()
	return f.Sync()
}
