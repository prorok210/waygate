//go:build unix

package agent

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

const (
	openNoFollow = syscall.O_NOFOLLOW
	openNonBlock = syscall.O_NONBLOCK
)

func isSymlinkOpenErr(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}

func checkNoHardLinks(fi os.FileInfo, name string) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return fmt.Errorf("%w: unable to inspect link count for %q", ErrInvalidPath, name)
	}
	if st.Nlink > 1 {
		return fmt.Errorf("%w: masquerade file %q must not have multiple hard links", ErrInvalidPath, name)
	}
	return nil
}
