package crypto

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

// LoadKey loads a 32-byte master key from path, refusing symlinks on any parent
// or target component and rejecting non-regular files or permissions looser than 0600.
func LoadKey(path string) ([]byte, error) {
	clean, err := validatePath(path)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlinkPath(clean, false); err != nil {
		return nil, err
	}

	//nolint:gosec // G304: path is cleaned, symlink-checked across all components, and opened with O_NOFOLLOW.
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
		return nil, fmt.Errorf("%w: key path is not a regular file", ErrInvalidKey)
	}
	if fi.Mode().Perm()&^fileMode != 0 {
		return nil, fmt.Errorf("%w: mode %04o exceeds 0600", ErrInsecurePermissions, fi.Mode().Perm())
	}
	if err := checkFileOwner(fi); err != nil {
		return nil, err
	}

	lr := &io.LimitedReader{R: f, N: KeySize + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if len(data) != KeySize {
		SecureZero(data)
		return nil, fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidKey, KeySize, len(data))
	}
	return data, nil
}

// LoadOrCreateKey loads an existing 32-byte key from path or atomically creates
// a new random 32-byte key with mode 0600 inside a 0700 directory.
// Symlinks on any parent or target component and overly permissive existing files
// are strictly rejected.
func LoadOrCreateKey(path string) ([]byte, error) {
	clean, err := validatePath(path)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlinkPath(clean, true); err != nil {
		return nil, err
	}

	dir := filepath.Dir(clean)
	if err := ensureDirNoSymlink(dir); err != nil {
		return nil, err
	}

	key, err := LoadKey(clean)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	// Re-check target path before writing so dangling symlinks are always refused.
	if info, lerr := os.Lstat(clean); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
		}
		return LoadKey(clean)
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return nil, lerr
	}

	newKey := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, newKey); err != nil {
		SecureZero(newKey)
		return nil, fmt.Errorf("crypto: failed to generate key: %w", err)
	}

	tmpPath, err := writeTempSecret(dir, filepath.Base(clean), newKey)
	if err != nil {
		SecureZero(newKey)
		return nil, err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	// os.Link atomically publishes the new file only if clean does not yet exist,
	// preventing concurrent creators from clobbering each other or overwriting a symlink.
	if err := os.Link(tmpPath, clean); err != nil {
		if errors.Is(err, os.ErrExist) {
			SecureZero(newKey)
			return LoadKey(clean)
		}
		SecureZero(newKey)
		return nil, fmt.Errorf("crypto: atomic key publish failed: %w", err)
	}
	_ = os.Remove(tmpPath)
	tmpPath = ""

	syncDirBestEffort(dir)
	return newKey, nil
}

// GenerateKey returns a freshly generated cryptographically random 32-byte AES-256 key.
func GenerateKey() ([]byte, error) {
	newKey := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, newKey); err != nil {
		SecureZero(newKey)
		return nil, fmt.Errorf("crypto: failed to generate key: %w", err)
	}
	return newKey, nil
}

// SaveKeyAtomic atomically writes a 32-byte key to path with mode 0600 inside a 0700
// symlink-free directory, refusing symlinks on every component and target path.
func SaveKeyAtomic(path string, key []byte) error {
	if len(key) != KeySize {
		return fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidKey, KeySize, len(key))
	}
	clean, err := validatePath(path)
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
			return fmt.Errorf("%w: key path is not a regular file", ErrInvalidKey)
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return lerr
	}

	tmpPath, err := writeTempSecret(dir, filepath.Base(clean), key)
	if err != nil {
		return err
	}
	if err := os.Rename(tmpPath, clean); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("crypto: atomic key replace failed: %w", err)
	}
	syncDirBestEffort(dir)
	return nil
}

func writeTempSecret(dir, base string, data []byte) (string, error) {
	var randBuf [12]byte
	if _, err := io.ReadFull(rand.Reader, randBuf[:]); err != nil {
		return "", fmt.Errorf("crypto: temp name entropy failed: %w", err)
	}
	tmpPath := filepath.Join(dir, "."+base+".tmp-"+hex.EncodeToString(randBuf[:]))

	//nolint:gosec // G304: dir is verified symlink-free with 0700 permissions and tmpPath uses random suffix with O_CREATE|O_EXCL|O_NOFOLLOW.
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|openNoFollow, fileMode)
	if err != nil {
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

func validatePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidKey)
	}
	if strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%w: invalid path", ErrInvalidKey)
	}
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return "", fmt.Errorf("%w: invalid file path", ErrInvalidKey)
	}
	return clean, nil
}

// checkNoSymlinkPath inspects every existing path component from root (or cwd) down to clean.
// When allowMissing is true, non-existent tail components are permitted (for creation flows).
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
	components, cur := splitPathComponents(dir)
	for _, part := range components {
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		if err := ensureDirComponent(cur); err != nil {
			return err
		}
	}
	target := cur
	if target == "" {
		target = dir
	}
	return verifyLeafDir(target)
}

func ensureDirComponent(cur string) error {
	info, err := os.Lstat(cur)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return createAndVerifyDir(cur)
	}
	return verifyExistingDirComponent(cur, info)
}

func createAndVerifyDir(cur string) error {
	if mkErr := os.Mkdir(cur, dirMode); mkErr != nil {
		if !errors.Is(mkErr, os.ErrExist) {
			return mkErr
		}
		info, err := os.Lstat(cur)
		if err != nil {
			return err
		}
		return verifyExistingDirComponent(cur, info)
	}
	info, err := os.Lstat(cur)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
	}
	if !info.IsDir() || info.Mode().Perm()&^dirMode != 0 {
		return fmt.Errorf("%w: created directory has unexpected mode %04o", ErrInsecurePermissions, info.Mode().Perm())
	}
	return nil
}

func verifyExistingDirComponent(cur string, info os.FileInfo) error {
	if info.Mode()&os.ModeSymlink != 0 {
		if isAllowedDarwinSystemSymlink(cur) {
			return nil
		}
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: parent component is not a directory", ErrInvalidKey)
	}
	return nil
}

func verifyLeafDir(target string) error {
	leafInfo, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if leafInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(target))
	}
	if !leafInfo.IsDir() {
		return fmt.Errorf("%w: parent component is not a directory", ErrInvalidKey)
	}
	if leafInfo.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%w: directory mode %04o exceeds 0700", ErrInsecurePermissions, leafInfo.Mode().Perm())
	}
	if err := checkDirOwner(leafInfo); err != nil {
		return err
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

func syncDirBestEffort(dir string) {
	//nolint:gosec // G304: dir was already verified symlink-free by ensureDirNoSymlink and is opened read-only with O_NOFOLLOW for fsync.
	d, err := os.OpenFile(dir, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}
