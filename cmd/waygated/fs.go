package main

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

const (
	maxPasswordFileBytes int64       = 4096
	secretFileMode       os.FileMode = 0o600
)

var (
	errSymlinkPath         = errors.New("refusing to follow symlink")
	errInsecurePermissions = errors.New("insecure file permissions")
)

// readSecretFileNoSymlink reads a regular secret file bounded to maxBytes, refusing
// symlinks on any ancestor or target component and enforcing file mode <= 0600.
func readSecretFileNoSymlink(path string, maxBytes int64) ([]byte, error) {
	clean, err := validateRegularFilePath(path)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlinkComponents(clean, false); err != nil {
		return nil, err
	}

	//nolint:gosec // G304: path is validated by validateRegularFilePath and checkNoSymlinkComponents and opened with O_NOFOLLOW.
	f, err := os.OpenFile(clean, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return nil, fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(clean))
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(clean))
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", filepath.Base(clean))
	}
	if fi.Mode().Perm()&^secretFileMode != 0 {
		return nil, fmt.Errorf("%w: %s has mode %04o (max allowed 0600)", errInsecurePermissions, filepath.Base(clean), fi.Mode().Perm())
	}

	lr := &io.LimitedReader{R: f, N: maxBytes + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", filepath.Base(clean), maxBytes)
	}
	return data, nil
}

func validateRegularFilePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.TrimSpace(path) != path || hasControlChars(path) || strings.ContainsRune(path, 0) {
		return "", errors.New("invalid file path")
	}
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return "", errors.New("invalid file path")
	}
	return clean, nil
}

func checkNoSymlinkComponents(clean string, allowMissing bool) error {
	components, cur := splitPathComponents(clean)
	for _, part := range components {
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		info, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if allowMissing {
					return nil
				}
				return err
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if isAllowedDarwinSystemSymlink(cur) {
				continue
			}
			return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(cur))
		}
	}
	return nil
}

func splitPathComponents(clean string) ([]string, string) {
	vol := filepath.VolumeName(clean)
	rest := clean[len(vol):]
	prefix := vol
	if strings.HasPrefix(rest, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
		rest = strings.TrimPrefix(rest, string(filepath.Separator))
	}
	if rest == "" || rest == "." {
		return nil, prefix
	}
	parts := strings.Split(rest, string(filepath.Separator))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" && p != "." {
			out = append(out, p)
		}
	}
	return out, prefix
}

// isAllowedDarwinSystemSymlink permits only standard macOS top-level OS aliases
// (/var -> private/var, /tmp -> private/tmp, /etc -> private/etc) so t.TempDir()
// works on macOS without weakening symlink checks.
func isAllowedDarwinSystemSymlink(p string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	var expected string
	switch p {
	case "/var":
		expected = "private/var"
	case "/tmp":
		expected = "private/tmp"
	case "/etc":
		expected = "private/etc"
	default:
		return false
	}
	target, err := os.Readlink(p)
	if err != nil {
		return false
	}
	return target == expected
}

func validateNodeFileName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || name != raw || len(name) > 128 {
		return "", errors.New("node name must be 1..128 characters without surrounding whitespace")
	}
	if name == "." || name == ".." {
		return "", errors.New("invalid node name")
	}
	for _, r := range name {
		if !isValidNodeFileNameRune(r) {
			return "", errors.New("node name may only contain letters, digits, '.', '-', and '_'")
		}
	}
	return name, nil
}

func isValidNodeFileNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func readBoundedLine(r *bufio.Reader, maxBytes int64) (string, error) {
	lr := &io.LimitedReader{R: r, N: maxBytes + 1}
	br := bufio.NewReader(lr)
	line, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if int64(len(line)) > maxBytes {
		return "", fmt.Errorf("input exceeds %d bytes", maxBytes)
	}
	return line, nil
}

func generateUUIDv4() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
