//go:build !linux && !darwin

package main

import (
	"errors"
	"io"
	"os"
)

func isTerminalFile(_ *os.File) bool {
	return false
}

func readPasswordFromTTY(_ *os.File, _ io.Writer, _ string) (string, error) {
	return "", errors.New("interactive TTY password prompt is not supported on this platform; use --password-stdin or --password-file")
}
