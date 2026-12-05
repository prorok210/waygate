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
	dirMode           os.FileMode = 0o700
	fileMode          os.FileMode = 0o600
	groupReadDirMode  os.FileMode = 0o750
	groupReadFileMode os.FileMode = 0o640
	worldPermMask     os.FileMode = 0o007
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
	return readFileNoSymlinkWithMaxPerm(path, maxBytes, 0)
}

// ReadSecretFileNoSymlink safely reads up to maxBytes from a secret regular file
// while refusing any symlink component and rejecting permissions looser than 0600.
func ReadSecretFileNoSymlink(path string, maxBytes int64) ([]byte, error) {
	return readFileNoSymlinkWithMaxPerm(path, maxBytes, fileMode)
}

func readFileNoSymlinkWithMaxPerm(path string, maxBytes int64, maxPerm os.FileMode) ([]byte, error) {
	clean, err := validateReadFileArgs(path, maxBytes, maxPerm)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlinkPath(clean, false); err != nil {
		return nil, err
	}

	//nolint:gosec // G304: path is cleaned, symlink-checked across all components, and opened with O_NOFOLLOW
	f, err := os.OpenFile(clean, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return nil, fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	if err := validateOpenedRegularFile(f, clean, maxPerm); err != nil {
		return nil, err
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

func validateReadFileArgs(path string, maxBytes int64, maxPerm os.FileMode) (string, error) {
	if maxBytes <= 0 {
		return "", fmt.Errorf("%w: maxBytes must be positive", ErrInvalidPath)
	}
	if maxPerm != 0 && (maxPerm&worldPermMask != 0 || maxPerm&^groupReadFileMode != 0) {
		return "", fmt.Errorf("%w: disallowed maximum file mode %04o", ErrInsecurePermissions, maxPerm)
	}
	return validateFilePath(path)
}

func validateOpenedRegularFile(f *os.File, clean string, maxPerm os.FileMode) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: target is not a regular file", ErrInvalidPath)
	}
	if maxPerm != 0 {
		perm := fi.Mode().Perm()
		if perm&worldPermMask != 0 || perm&^maxPerm != 0 {
			return fmt.Errorf("%w: mode %04o exceeds %04o", ErrInsecurePermissions, perm, maxPerm)
		}
	}
	return nil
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

func validateModePair(maxDirPerm, perm os.FileMode) error {
	if maxDirPerm == 0 || maxDirPerm&worldPermMask != 0 || maxDirPerm&^groupReadDirMode != 0 {
		return fmt.Errorf("%w: disallowed directory mode %04o", ErrInsecurePermissions, maxDirPerm)
	}
	if perm == 0 || perm&worldPermMask != 0 || perm&^groupReadFileMode != 0 {
		return fmt.Errorf("%w: disallowed file mode %04o", ErrInsecurePermissions, perm)
	}
	return nil
}

func buildRandomTempPath(cleanDir, base string) (string, error) {
	var randBuf [12]byte
	if _, err := io.ReadFull(rand.Reader, randBuf[:]); err != nil {
		return "", fmt.Errorf("agent: temp name entropy failed: %w", err)
	}
	safeBase := filepath.Base(base)
	if safeBase == "" || safeBase == "." || safeBase == ".." || safeBase == string(filepath.Separator) {
		safeBase = "file"
	}
	ext := filepath.Ext(safeBase)
	stem := strings.TrimSuffix(safeBase, ext)
	if stem == "" {
		stem = "file"
	}
	return filepath.Join(cleanDir, "."+stem+".tmp-"+hex.EncodeToString(randBuf[:])+ext), nil
}

func writeTempFileWithMode(dir, base string, data []byte, maxDirPerm, perm os.FileMode) (string, error) {
	if err := validateModePair(maxDirPerm, perm); err != nil {
		return "", err
	}
	cleanDir, err := validateDirPath(dir)
	if err != nil {
		return "", err
	}
	if err := ensureDirNoSymlinkWithMaxPerm(cleanDir, maxDirPerm); err != nil {
		return "", err
	}
	tmpPath, err := buildRandomTempPath(cleanDir, base)
	if err != nil {
		return "", err
	}

	//nolint:gosec // G304: random temp path inside validated no-symlink dir opened with O_EXCL|O_NOFOLLOW
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|openNoFollow, perm)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return "", fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(tmpPath))
		}
		return "", err
	}
	if err := writeChmodSyncClose(f, perm, data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

func writeChmodSyncClose(f *os.File, perm os.FileMode, data []byte) error {
	if err := f.Chmod(perm); err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func checkTargetRegularOrMissing(cleanTarget string) error {
	info, lerr := os.Lstat(cleanTarget)
	if lerr != nil {
		if errors.Is(lerr, os.ErrNotExist) {
			return nil
		}
		return lerr
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cleanTarget))
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: target path is not a regular file", ErrInvalidPath)
	}
	return nil
}

func atomicSwapFile(tmpPath, targetPath string) error {
	cleanTarget, err := validateFilePath(targetPath)
	if err != nil {
		return err
	}
	if err := checkNoSymlinkPath(cleanTarget, true); err != nil {
		return err
	}
	if err := checkTargetRegularOrMissing(cleanTarget); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, cleanTarget); err != nil {
		return fmt.Errorf("agent: atomic rename failed: %w", err)
	}
	syncDirBestEffort(filepath.Dir(cleanTarget))
	return nil
}

func writeFileAtomic0600(path string, data []byte) error {
	return writeFileAtomicWithMode(path, data, dirMode, fileMode)
}

func writeFileAtomicWithMode(path string, data []byte, maxDirPerm, perm os.FileMode) error {
	if err := validateModePair(maxDirPerm, perm); err != nil {
		return err
	}
	clean, err := validateFilePath(path)
	if err != nil {
		return err
	}
	if err := checkNoSymlinkPath(clean, true); err != nil {
		return err
	}
	dir := filepath.Dir(clean)
	if err := ensureDirNoSymlinkWithMaxPerm(dir, maxDirPerm); err != nil {
		return err
	}
	if err := checkTargetRegularOrMissing(clean); err != nil {
		return err
	}

	tmpPath, err := writeTempFileWithMode(dir, filepath.Base(clean), data, maxDirPerm, perm)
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
	if err := ensureDirNoSymlinkWithMaxPerm(cleanBase, 0); err != nil {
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
	return ensureDirNoSymlinkWithMaxPerm(dir, dirMode)
}

func ensureDirNoSymlinkWithMaxPerm(dir string, maxDirPerm os.FileMode) error {
	requirePrivateLeaf := maxDirPerm != 0
	if requirePrivateLeaf && (maxDirPerm&worldPermMask != 0 || maxDirPerm&^groupReadDirMode != 0) {
		return fmt.Errorf("%w: disallowed maximum directory mode %04o", ErrInsecurePermissions, maxDirPerm)
	}
	createMode := dirMode
	if requirePrivateLeaf {
		createMode = maxDirPerm
	}

	components, cur := splitPathComponents(dir)
	for _, part := range components {
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		if err := ensureDirComponent(cur, createMode); err != nil {
			return err
		}
	}
	if requirePrivateLeaf {
		target := cur
		if target == "" {
			target = dir
		}
		return verifyPrivateLeafDir(target, maxDirPerm)
	}
	return nil
}

func ensureDirComponent(cur string, createMode os.FileMode) error {
	info, err := os.Lstat(cur)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		created, existingInfo, mkErr := createDirComponent(cur, createMode)
		if mkErr != nil {
			return mkErr
		}
		if created {
			return nil
		}
		info = existingInfo
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if isAllowedDarwinSystemSymlink(cur) {
			return nil
		}
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: parent component is not a directory", ErrInvalidPath)
	}
	return nil
}

func createDirComponent(cur string, createMode os.FileMode) (bool, os.FileInfo, error) {
	if mkErr := os.Mkdir(cur, createMode); mkErr != nil {
		if !errors.Is(mkErr, os.ErrExist) {
			return false, nil, mkErr
		}
		info, err := os.Lstat(cur)
		return false, info, err
	}
	if createMode != dirMode {
		chmodDirNoFollow(cur, createMode)
	}
	info, err := os.Lstat(cur)
	if err != nil {
		return false, nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, nil, fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
	}
	perm := info.Mode().Perm()
	if !info.IsDir() || perm&worldPermMask != 0 || perm&^createMode != 0 {
		return false, nil, fmt.Errorf("%w: created directory has unexpected mode %04o", ErrInsecurePermissions, perm)
	}
	return true, info, nil
}

func chmodDirNoFollow(cur string, mode os.FileMode) {
	//nolint:gosec // G304: newly created directory component opened with O_NOFOLLOW to enforce mode safely
	d, oerr := os.OpenFile(cur, os.O_RDONLY|openNoFollow, 0)
	if oerr != nil {
		return
	}
	defer func() { _ = d.Close() }()
	if dfi, serr := d.Stat(); serr == nil && dfi.Mode()&os.ModeSymlink == 0 && dfi.IsDir() {
		_ = d.Chmod(mode)
	}
}

func verifyPrivateLeafDir(target string, maxDirPerm os.FileMode) error {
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
	perm := info.Mode().Perm()
	if perm&worldPermMask != 0 || perm&^maxDirPerm != 0 {
		return fmt.Errorf("%w: directory mode %04o exceeds %04o", ErrInsecurePermissions, perm, maxDirPerm)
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
	//nolint:gosec // G304: validated parent directory opened read-only with O_NOFOLLOW for fsync
	d, err := os.OpenFile(dir, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}
