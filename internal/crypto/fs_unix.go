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
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return nil
	}
	euid := os.Geteuid()
	if euid < 0 {
		return nil
	}
	if int64(st.Uid) != int64(euid) && st.Uid != 0 {
		return fmt.Errorf("%w: key file owned by uid %d (expected %d or root)", ErrInsecurePermissions, st.Uid, euid)
	}
	return nil
}
