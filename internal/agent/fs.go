package agent

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	dirMode  os.FileMode = 0o700
	fileMode os.FileMode = 0o600
)

var (
	// ErrSymlink indicates that a symlink was encountered on a managed path or parent directory.
	ErrSymlink = errors.New("agent: refusing to follow symlink")

	// ErrInvalidPath indicates an empty, null-containing, or non-regular path.
	ErrInvalidPath = errors.New("agent: invalid path")

	// ErrInsecurePermissions indicates a created directory or secret file has overly broad permissions.
	ErrInsecurePermissions = errors.New("agent: insecure file permissions")
)

// ReadRegularFileNoSymlink safely reads up to maxBytes from a regular file while
// strictly refusing to traverse or open any symlink along the path.
func ReadRegularFileNoSymlink(path string, maxBytes int64) ([]byte, error) {
	return readRegularFileNoSymlink(path, maxBytes, false)
}

// readPrivateFileNoSymlink safely reads a sensitive regular file (such as Xray config.json
// containing REALITY private keys and upstream credentials) while refusing symlinks and
// rejecting file permissions looser than 0600.
func readPrivateFileNoSymlink(path string, maxBytes int64) ([]byte, error) {
	return readRegularFileNoSymlink(path, maxBytes, true)
}

func readRegularFileNoSymlink(path string, maxBytes int64, requirePrivateMode bool) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("%w: maxBytes must be positive", ErrInvalidPath)
	}
	clean, err := validateFilePath(path)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlinkPath(clean, false); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(clean, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return nil, fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
		}
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: target is not a regular file", ErrInvalidPath)
	}
	if requirePrivateMode && fi.Mode().Perm()&^fileMode != 0 {
		return nil, fmt.Errorf("%w: mode %04o exceeds 0600", ErrInsecurePermissions, fi.Mode().Perm())
	}

	lr := &io.LimitedReader{R: f, N: maxBytes + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: file exceeds %d bytes", ErrInvalidPath, maxBytes)
	}
	return data, nil
}

func validateFilePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%w: empty or null path", ErrInvalidPath)
	}
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return "", fmt.Errorf("%w: invalid file name", ErrInvalidPath)
	}
	return clean, nil
}

func validateDirPath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%w: empty or null directory path", ErrInvalidPath)
	}
	return filepath.Clean(path), nil
}

func writeTempFile0600(dir, base string, data []byte) (string, error) {
	cleanDir, err := validateDirPath(dir)
	if err != nil {
		return "", err
	}
	if err := ensureDirNoSymlink(cleanDir); err != nil {
		return "", err
	}

	var randBuf [12]byte
	if _, err := io.ReadFull(rand.Reader, randBuf[:]); err != nil {
		return "", fmt.Errorf("agent: temp name entropy failed: %w", err)
	}
	safeBase := filepath.Base(base)
	if safeBase == "" || safeBase == "." || safeBase == ".." || safeBase == string(filepath.Separator) {
		safeBase = "file"
	}
	tmpPath := filepath.Join(cleanDir, "."+safeBase+".tmp-"+hex.EncodeToString(randBuf[:]))

	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|openNoFollow, fileMode)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return "", fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(tmpPath))
		}
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if err := f.Chmod(fileMode); err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	ok = true
	return tmpPath, nil
}

func atomicSwapFile(tmpPath, targetPath string) error {
	cleanTarget, err := validateFilePath(targetPath)
	if err != nil {
		return err
	}
	if err := checkNoSymlinkPath(cleanTarget, true); err != nil {
		return err
	}

	if info, lerr := os.Lstat(cleanTarget); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cleanTarget))
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: target path is not a regular file", ErrInvalidPath)
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return lerr
	}

	if err := os.Rename(tmpPath, cleanTarget); err != nil {
		return fmt.Errorf("agent: atomic rename failed: %w", err)
	}
	syncDirBestEffort(filepath.Dir(cleanTarget))
	return nil
}

func writeFileAtomic0600(path string, data []byte) error {
	clean, err := validateFilePath(path)
	if err != nil {
		return err
	}
	if err := checkNoSymlinkPath(clean, true); err != nil {
		return err
	}
	dir := filepath.Dir(clean)
	if err := ensureDirNoSymlink(dir); err != nil {
		return err
	}

	if info, lerr := os.Lstat(clean); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: target path is not a regular file", ErrInvalidPath)
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return lerr
	}

	tmpPath, err := writeTempFile0600(dir, filepath.Base(clean), data)
	if err != nil {
		return err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := atomicSwapFile(tmpPath, clean); err != nil {
		return err
	}
	tmpPath = ""
	return nil
}

func mkdirTemp0700(baseDir, prefix string) (string, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = os.TempDir()
	}
	cleanBase, err := validateDirPath(baseDir)
	if err != nil {
		return "", err
	}
	if err := ensureDirNoSymlinkMode(cleanBase, false); err != nil {
		return "", err
	}

	var randBuf [12]byte
	for range 8 {
		if _, err := io.ReadFull(rand.Reader, randBuf[:]); err != nil {
			return "", fmt.Errorf("agent: temp dir entropy failed: %w", err)
		}
		candidate := filepath.Join(cleanBase, prefix+hex.EncodeToString(randBuf[:]))
		err := os.Mkdir(candidate, dirMode)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		info, lerr := os.Lstat(candidate)
		if lerr != nil {
			_ = os.RemoveAll(candidate)
			return "", lerr
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() || info.Mode().Perm()&^dirMode != 0 {
			_ = os.RemoveAll(candidate)
			return "", fmt.Errorf("%w: unexpected temp dir mode %04o", ErrInsecurePermissions, info.Mode().Perm())
		}
		return candidate, nil
	}
	return "", errors.New("agent: failed to create unique temp directory")
}

func checkNoSymlinkPath(clean string, allowMissing bool) error {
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
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
		}
	}
	return nil
}

func ensureDirNoSymlink(dir string) error {
	return ensureDirNoSymlinkMode(dir, true)
}

func ensureDirNoSymlinkMode(dir string, requirePrivateLeaf bool) error {
	components, cur := splitPathComponents(dir)
	for _, part := range components {
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		info, err := os.Lstat(cur)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if mkErr := os.Mkdir(cur, dirMode); mkErr != nil {
				if !errors.Is(mkErr, os.ErrExist) {
					return mkErr
				}
				info, err = os.Lstat(cur)
				if err != nil {
					return err
				}
			} else {
				info, err = os.Lstat(cur)
				if err != nil {
					return err
				}
				if info.Mode()&os.ModeSymlink != 0 {
					return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
				}
				if !info.IsDir() || info.Mode().Perm()&^dirMode != 0 {
					return fmt.Errorf("%w: created directory has unexpected mode %04o", ErrInsecurePermissions, info.Mode().Perm())
				}
				continue
			}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if isAllowedDarwinSystemSymlink(cur) {
				continue
			}
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: parent component is not a directory", ErrInvalidPath)
		}
	}
	if requirePrivateLeaf {
		target := cur
		if target == "" {
			target = dir
		}
		info, err := os.Lstat(target)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(target))
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: target path is not a directory", ErrInvalidPath)
		}
		if info.Mode().Perm()&0o077 != 0 {
			return fmt.Errorf("%w: directory mode %04o exceeds 0700", ErrInsecurePermissions, info.Mode().Perm())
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

func syncDirBestEffort(dir string) {
	d, err := os.OpenFile(dir, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}
