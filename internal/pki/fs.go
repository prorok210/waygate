package pki

import (
	"crypto/ecdsa"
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
	dirMode     os.FileMode = 0o700
	fileMode    os.FileMode = 0o600
	maxPEMBytes int64       = 1 << 20 // 1 MiB upper bound on PEM files
)

// EnsureDir creates dir (and any missing parents) with mode 0700 while refusing
// to traverse any symlink component along the path.
func EnsureDir(dir string) error {
	if strings.TrimSpace(dir) == "" || strings.ContainsRune(dir, 0) {
		return fmt.Errorf("%w: invalid directory path", ErrInvalidConfig)
	}
	return ensureDirNoSymlink(filepath.Clean(dir))
}

// CheckWritableDir verifies without creating dir that existing path components
// are non-symlink directories (except allowed Darwin system symlinks), that dir
// itself has mode 0700 if it already exists, and that the nearest existing
// directory allows creating and removing a mode-0600 file.
func CheckWritableDir(dir string) error {
	if strings.TrimSpace(dir) == "" || strings.ContainsRune(dir, 0) {
		return fmt.Errorf("%w: invalid directory path", ErrInvalidConfig)
	}
	clean := filepath.Clean(dir)
	components, cur := splitPathComponents(clean)
	nearestDir := cur
	if nearestDir == "" {
		nearestDir = "."
	}

	targetExists := true
	for _, part := range components {
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		info, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				targetExists = false
				break
			}
			return err
		}
		if err := verifyExistingDirComponent(cur, info); err != nil {
			return err
		}
		nearestDir = cur
	}
	if targetExists {
		if err := verifyLeafDir(clean); err != nil {
			return err
		}
	}
	return probeDirWritable(nearestDir)
}

// CheckWritableSecretFile verifies without creating path or its missing parent
// directories that path is valid, its parent passes CheckWritableDir, and any
// existing entry at path is a regular non-symlink file.
func CheckWritableSecretFile(path string) error {
	clean, err := validateFilePath(path)
	if err != nil {
		return err
	}
	if err := CheckWritableDir(filepath.Dir(clean)); err != nil {
		return err
	}
	return verifyTargetRegularOrMissing(clean)
}

func verifyTargetRegularOrMissing(clean string) error {
	info, err := os.Lstat(clean)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(clean))
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: target path is not a regular file", ErrInvalidConfig)
	}
	return nil
}

func probeDirWritable(dir string) error {
	var randBuf [12]byte
	if _, err := io.ReadFull(rand.Reader, randBuf[:]); err != nil {
		return fmt.Errorf("pki: preflight temp name entropy failed: %w", err)
	}
	tmpPath := filepath.Join(dir, ".waygate-preflight-"+hex.EncodeToString(randBuf[:]))

	//nolint:gosec // G304: dir was verified symlink-free and tmpPath uses random suffix with O_CREATE|O_EXCL|O_NOFOLLOW.
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|openNoFollow, fileMode)
	if err != nil {
		return stripPreflightPathErr(dir, err)
	}
	closeErr := f.Close()
	rmErr := os.Remove(tmpPath)
	if closeErr != nil {
		return stripPreflightPathErr(dir, closeErr)
	}
	if rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
		return stripPreflightPathErr(dir, rmErr)
	}
	return nil
}

func stripPreflightPathErr(dir string, err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("pki: directory not writable %s: %w", dir, pe.Err)
	}
	return err
}

// WriteSecretFile atomically writes data to path with mode 0600 inside a 0700
// directory, strictly refusing symlinks on parent directories or target path.
func WriteSecretFile(path string, data []byte) error {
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

	// Refuse overwriting an existing symlink or directory.
	if err := verifyTargetRegularOrMissing(clean); err != nil {
		return err
	}

	tmpPath, err := writeTempFile(dir, filepath.Base(clean), data)
	if err != nil {
		return err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	// Re-check target immediately before rename to narrow any TOCTOU window.
	if err := verifyTargetRegularOrMissing(clean); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, clean); err != nil {
		return fmt.Errorf("pki: atomic rename failed: %w", err)
	}
	tmpPath = ""
	syncDirBestEffort(dir)
	return nil
}

// SaveCA atomically writes the CA certificate and private key with mode 0600.
func SaveCA(certPath, keyPath string, ca *CA) error {
	if err := validateCA(ca); err != nil {
		return err
	}
	if len(ca.CertPEM) == 0 || len(ca.KeyPEM) == 0 {
		return fmt.Errorf("%w: CA PEM buffers are empty", ErrInvalidConfig)
	}
	if err := WriteSecretFile(keyPath, ca.KeyPEM); err != nil {
		return fmt.Errorf("pki: write CA key: %w", err)
	}
	if err := WriteSecretFile(certPath, ca.CertPEM); err != nil {
		return fmt.Errorf("pki: write CA cert: %w", err)
	}
	return nil
}

// SaveCertKey atomically writes a certificate and private key pair with mode 0600.
func SaveCertKey(certPath, keyPath string, ck *CertKey) error {
	if ck == nil || len(ck.CertPEM) == 0 || len(ck.KeyPEM) == 0 {
		return fmt.Errorf("%w: empty certificate/key bundle", ErrInvalidConfig)
	}
	if err := WriteSecretFile(keyPath, ck.KeyPEM); err != nil {
		return fmt.Errorf("pki: write private key: %w", err)
	}
	if err := WriteSecretFile(certPath, ck.CertPEM); err != nil {
		return fmt.Errorf("pki: write certificate: %w", err)
	}
	return nil
}

// LoadCertPEM reads a certificate PEM file from disk while refusing symlinks on
// any parent directory or target path.
func LoadCertPEM(path string) ([]byte, error) {
	return readFileNoSymlink(path, false)
}

// LoadKeyPEM reads a private key PEM file from disk while refusing symlinks on
// any parent directory or target path and rejecting permissions looser than 0600.
func LoadKeyPEM(path string) ([]byte, error) {
	return readFileNoSymlink(path, true)
}

// LoadCA safely loads and validates an ECDSA P-256 CA from certPath and keyPath.
func LoadCA(certPath, keyPath string) (*CA, error) {
	certPEM, err := LoadCertPEM(certPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load CA cert: %w", err)
	}
	keyPEM, err := LoadKeyPEM(keyPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load CA key: %w", err)
	}
	cert, err := parseSingleCertificatePEM(certPEM)
	if err != nil {
		return nil, err
	}
	key, err := parseECDSAPrivateKeyPEM(keyPEM)
	if err != nil {
		return nil, err
	}
	ca := &CA{
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
		Cert:    cert,
		Key:     key,
	}
	if err := validateCA(ca); err != nil {
		return nil, err
	}
	return ca, nil
}

// LoadCertKey safely loads and validates a leaf certificate and matching ECDSA P-256 private key.
func LoadCertKey(certPath, keyPath string) (*CertKey, error) {
	certPEM, err := LoadCertPEM(certPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load cert: %w", err)
	}
	keyPEM, err := LoadKeyPEM(keyPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load key: %w", err)
	}
	cert, err := parseSingleCertificatePEM(certPEM)
	if err != nil {
		return nil, err
	}
	key, err := parseECDSAPrivateKeyPEM(keyPEM)
	if err != nil {
		return nil, err
	}
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || !pub.Equal(&key.PublicKey) {
		return nil, fmt.Errorf("%w: certificate and private key do not match", ErrInvalidConfig)
	}
	return &CertKey{
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
		Cert:    cert,
		Key:     key,
	}, nil
}

func readFileNoSymlink(path string, requirePrivateMode bool) ([]byte, error) {
	clean, err := validateFilePath(path)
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
		return nil, fmt.Errorf("%w: path is not a regular file", ErrInvalidConfig)
	}
	if requirePrivateMode && fi.Mode().Perm()&^fileMode != 0 {
		return nil, fmt.Errorf("%w: mode %04o exceeds 0600", ErrInsecurePermissions, fi.Mode().Perm())
	}
	if requirePrivateMode {
		if err := checkFileOwner(fi); err != nil {
			return nil, err
		}
	}

	lr := &io.LimitedReader{R: f, N: maxPEMBytes + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxPEMBytes {
		return nil, fmt.Errorf("%w: PEM file exceeds %d bytes", ErrInvalidPEM, maxPEMBytes)
	}
	return data, nil
}

func writeTempFile(dir, base string, data []byte) (string, error) {
	var randBuf [12]byte
	if _, err := io.ReadFull(rand.Reader, randBuf[:]); err != nil {
		return "", fmt.Errorf("pki: temp name entropy failed: %w", err)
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

func validateFilePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%w: invalid file path", ErrInvalidConfig)
	}
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return "", fmt.Errorf("%w: invalid file path", ErrInvalidConfig)
	}
	return clean, nil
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
		return fmt.Errorf("%w: parent component is not a directory", ErrInvalidConfig)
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
		return fmt.Errorf("%w: parent component is not a directory", ErrInvalidConfig)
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
