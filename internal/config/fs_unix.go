//go:build unix

package config

import (
	"errors"
	"syscall"
)

const openNoFollow = syscall.O_NOFOLLOW

func isSymlinkOpenErr(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}
