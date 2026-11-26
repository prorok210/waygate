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

func isTerminalFile(f *os.File) bool {
	if f == nil {
		return false
	}
	var termios syscall.Termios
	_, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		f.Fd(),
		uintptr(syscall.TIOCGETA),
		uintptr(unsafe.Pointer(&termios)),
		0, 0, 0,
	)
	return errno == 0
}

func readPasswordFromTTY(f *os.File, promptOut io.Writer, prompt string) (string, error) {
	if f == nil {
		return "", errors.New("stdin is not a terminal")
	}
	var orig syscall.Termios
	if _, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		f.Fd(),
		uintptr(syscall.TIOCGETA),
		uintptr(unsafe.Pointer(&orig)),
		0, 0, 0,
	); errno != 0 {
		return "", fmt.Errorf("read terminal state: %w", errno)
	}

	noEcho := orig
	noEcho.Lflag &^= syscall.ECHO
	if _, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		f.Fd(),
		uintptr(syscall.TIOCSETA),
		uintptr(unsafe.Pointer(&noEcho)),
		0, 0, 0,
	); errno != 0 {
		return "", fmt.Errorf("disable terminal echo: %w", errno)
	}
	defer func() {
		_, _, _ = syscall.Syscall6(
			syscall.SYS_IOCTL,
			f.Fd(),
			uintptr(syscall.TIOCSETA),
			uintptr(unsafe.Pointer(&orig)),
			0, 0, 0,
		)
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
