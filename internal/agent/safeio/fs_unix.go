//go:build unix

package safeio

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

const (
	OpenNoFollow = syscall.O_NOFOLLOW
	OpenNonBlock = syscall.O_NONBLOCK
)

func IsSymlinkOpenErr(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}

// IsTextFileBusyErr reports whether err wraps Unix ETXTBSY (transient Linux fork/exec race
// when another goroutine momentarily inherits a writable fd across fork before execve).
func IsTextFileBusyErr(err error) bool {
	return errors.Is(err, syscall.ETXTBSY)
}

func CheckNoHardLinks(fi os.FileInfo, name string) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return fmt.Errorf("%w: unable to inspect link count for %q", ErrInvalidPath, name)
	}
	if st.Nlink > 1 {
		return fmt.Errorf("%w: masquerade file %q must not have multiple hard links", ErrInvalidPath, name)
	}
	return nil
}

func CheckFileOwner(fi os.FileInfo) error {
	return checkOwner(fi, "file")
}

func CheckDirOwner(fi os.FileInfo) error {
	return checkOwner(fi, "directory")
}

func checkOwner(fi os.FileInfo, kind string) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return nil
	}
	return verifyOwnerUID(st.Uid, os.Geteuid(), kind)
}

func verifyOwnerUID(uid uint32, euid int, kind string) error {
	if euid < 0 {
		return nil
	}
	if int64(uid) != int64(euid) && uid != 0 {
		return fmt.Errorf("%w: %s owned by uid %d (expected %d or root)", ErrInsecurePermissions, kind, uid, euid)
	}
	return nil
}
