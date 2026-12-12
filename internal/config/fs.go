package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/prorok210/waygate/internal/sub"
)

const (
	// MaxConfigFileBytes bounds JSON configuration file reads to 1 MiB.
	MaxConfigFileBytes int64 = 1 << 20

	// MaxBotTokenFileBytes bounds Telegram bot token file reads to 4 KiB.
	MaxBotTokenFileBytes int64 = 4096

	// MaxWebhookSecretFileBytes bounds inbound security webhook secret file reads to 4 KiB.
	MaxWebhookSecretFileBytes int64 = 4096

	// MaxDatabaseURLFileBytes bounds PostgreSQL DSN secret file reads to 4 KiB.
	MaxDatabaseURLFileBytes int64 = 4096

	// MaxSubPageTemplateBytes bounds custom subscription page HTML template reads to 256 KiB.
	MaxSubPageTemplateBytes int64 = sub.MaxCustomTemplateBytes

	secretFileMode os.FileMode = 0o600
)

var (
	// ErrSymlink indicates that a symlink was encountered on a config/secret path or ancestor directory.
	ErrSymlink = errors.New("config: refusing to follow symlink")

	// ErrInsecurePermissions indicates file permissions looser than 0600 on a secret file.
	ErrInsecurePermissions = errors.New("config: insecure file permissions")

	// ErrFileTooLarge indicates a config or secret file exceeded its maximum allowed byte size.
	ErrFileTooLarge = errors.New("config: file exceeds maximum allowed size")
)

// readFileNoSymlink safely reads a regular file bounded to maxBytes while refusing symlinks
// on any ancestor directory or target component (using Lstat + O_NOFOLLOW + f.Stat).
// When requirePrivateMode is true, permissions looser than 0600 are strictly rejected.
func readFileNoSymlink(path string, maxBytes int64, requirePrivateMode bool) ([]byte, error) {
	clean, err := validateFilePath(path)
	if err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		return nil, fmt.Errorf("%w: maxBytes must be positive", ErrInvalidConfig)
	}
	if err := checkNoSymlinkPath(clean); err != nil {
		return nil, err
	}

	//nolint:gosec // G304: path is validated, cleaned, symlink-checked across all components, and opened with O_NOFOLLOW.
	f, err := os.OpenFile(clean, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return nil, fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular file", ErrInvalidConfig, filepath.Base(clean))
	}
	if requirePrivateMode && fi.Mode().Perm()&^secretFileMode != 0 {
		return nil, fmt.Errorf("%w: %s has mode %04o (max allowed 0600)", ErrInsecurePermissions, filepath.Base(clean), fi.Mode().Perm())
	}

	lr := &io.LimitedReader{R: f, N: maxBytes + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrFileTooLarge, filepath.Base(clean), maxBytes)
	}
	return data, nil
}

func validateFilePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.TrimSpace(path) != path || containsControl(path) || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%w: invalid file path", ErrInvalidConfig)
	}
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return "", fmt.Errorf("%w: invalid file path", ErrInvalidConfig)
	}
	return clean, nil
}

func checkNoSymlinkPath(clean string) error {
	components, cur := splitPathComponents(clean)
	for _, part := range components {
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		info, err := os.Lstat(cur)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if isAllowedDarwinSystemSymlink(cur) {
				continue
			}
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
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

// isAllowedDarwinSystemSymlink allows only macOS top-level OS aliases
// (/var -> private/var, /tmp -> private/tmp, /etc -> private/etc) so standard
// paths like t.TempDir() work on macOS without weakening symlink refusal.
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
