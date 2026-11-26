//go:build unix

package main

import (
	"errors"
	"syscall"
)

const openNoFollow = syscall.O_NOFOLLOW

func isSymlinkOpenErr(err error) bool {
	return errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EMLINK)
}
