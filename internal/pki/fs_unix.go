//go:build unix

package pki

import (
	"errors"
	"syscall"
)

const openNoFollow = syscall.O_NOFOLLOW

func isSymlinkOpenErr(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}
