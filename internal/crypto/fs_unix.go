//go:build unix

package crypto

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

const openNoFollow = syscall.O_NOFOLLOW

func isSymlinkOpenErr(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}

func checkFileOwner(fi os.FileInfo) error {
	return checkOwner(fi, "key file")
}

func checkDirOwner(fi os.FileInfo) error {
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
