//go:build darwin

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func ioctlTermios(fd, req uintptr, t *syscall.Termios) syscall.Errno {
	//nolint:gosec // G103: ioctl requires pointer to stack-allocated syscall.Termios for TTY echo control.
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(t)), 0, 0, 0)
	return errno
}

func isTerminalFile(f *os.File) bool {
	if f == nil {
		return false
	}
	var termios syscall.Termios
	return ioctlTermios(f.Fd(), uintptr(syscall.TIOCGETA), &termios) == 0
}

func readPasswordFromTTY(f *os.File, promptOut io.Writer, prompt string) (string, error) {
	if f == nil {
		return "", errors.New("stdin is not a terminal")
	}
	var orig syscall.Termios
	if errno := ioctlTermios(f.Fd(), uintptr(syscall.TIOCGETA), &orig); errno != 0 {
		return "", fmt.Errorf("read terminal state: %w", errno)
	}

	noEcho := orig
	noEcho.Lflag &^= syscall.ECHO
	if errno := ioctlTermios(f.Fd(), uintptr(syscall.TIOCSETA), &noEcho); errno != 0 {
		return "", fmt.Errorf("disable terminal echo: %w", errno)
	}
	defer func() {
		_ = ioctlTermios(f.Fd(), uintptr(syscall.TIOCSETA), &orig)
	}()

	if promptOut != nil {
		_, _ = io.WriteString(promptOut, prompt)
	}
	line, err := readBoundedLine(bufio.NewReader(f), maxPasswordFileBytes)
	if promptOut != nil {
		_, _ = io.WriteString(promptOut, "\n")
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
