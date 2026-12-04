//go:build unix

package sync

import "syscall"

const openNoFollow = syscall.O_NOFOLLOW
