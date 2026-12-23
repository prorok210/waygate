package safeio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultDownloadDialTimeout bounds outbound TCP dials and TLS handshakes for artifact downloads.
	DefaultDownloadDialTimeout = 10 * time.Second

	maxDownloadRedirects = 5
)

// ErrArtifactTooLarge indicates an uploaded or downloaded artifact exceeded the hard byte cap.
var ErrArtifactTooLarge = errors.New("agent: artifact exceeds size limit")

// DefaultProbeLookupIP resolves host using the standard library DNS resolver.
func DefaultProbeLookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// ValidateExecutableToken rejects empty, padded, or control-character executable tokens.
func ValidateExecutableToken(s string) error {
	if strings.TrimSpace(s) == "" || strings.TrimSpace(s) != s || ContainsControl(s) || strings.ContainsRune(s, 0) {
		return errors.New("must be non-empty without control characters")
	}
	return nil
}

// ValidateDownloadRedirect enforces HTTPS, non-private hosts, and GitHub release asset allowlists on redirects.
func ValidateDownloadRedirect(next *url.URL, via []*http.Request, allowPrivate, hasCustomValidator bool) error {
	if len(via) > maxDownloadRedirects {
		return fmt.Errorf("too many redirects (max %d)", maxDownloadRedirects)
	}
	if next == nil || !strings.EqualFold(next.Scheme, "https") {
		return errors.New("redirect target must use https")
	}
	if next.User != nil {
		return errors.New("credentials in redirect URL are forbidden")
	}
	host := strings.ToLower(next.Hostname())
	if host == "" {
		return errors.New("redirect target host is empty")
	}
	if !allowPrivate {
		if err := ValidatePublicProbeHost(host); err != nil {
			return fmt.Errorf("ssrf redirect blocked: %w", err)
		}
	}
	if !hasCustomValidator {
		if !isAllowedGitHubAssetHost(host) {
			return fmt.Errorf("redirect host %q is outside GitHub release asset allowlist", host)
		}
		if port := next.Port(); port != "" && port != "443" {
			return fmt.Errorf("redirect port %q is forbidden", port)
		}
	}
	return nil
}

func isAllowedGitHubAssetHost(lowerHost string) bool {
	return lowerHost == "github.com" || strings.HasSuffix(lowerHost, ".githubusercontent.com")
}

// WriteStreamToFile0600 streams r into a freshly created 0600 file at dstPath (refusing symlinks),
// enforcing maxBytes and returning the lowercase hex SHA-256 digest and byte count.
func WriteStreamToFile0600(
	dstPath string,
	r io.Reader,
	maxBytes int64,
	onProgress func(written int64),
) (string, int64, error) {
	//nolint:gosec // G304: dstPath is inside a freshly created 0700 staging directory opened with O_EXCL|O_NOFOLLOW
	f, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|OpenNoFollow, FileMode)
	if err != nil {
		return "", 0, err
	}
	if err := f.Chmod(FileMode); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, err
	}

	hasher := sha256.New()
	written, copyErr := CopyBoundedWithProgress(f, hasher, r, maxBytes, onProgress)
	if copyErr != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, copyErr
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(dstPath)
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), written, nil
}

// CopyBoundedWithProgress copies src to dst and hasher while enforcing maxBytes.
func CopyBoundedWithProgress(
	dst io.Writer,
	hasher io.Writer,
	src io.Reader,
	maxBytes int64,
	onProgress func(written int64),
) (int64, error) {
	buf := make([]byte, 32*1024)
	var total int64
	var lastReported int64
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > maxBytes {
				return 0, ErrArtifactTooLarge
			}
			chunk := buf[:n]
			if _, werr := dst.Write(chunk); werr != nil {
				return 0, werr
			}
			_, _ = hasher.Write(chunk)
			if onProgress != nil && total-lastReported >= 256*1024 {
				lastReported = total
				onProgress(total)
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return total, nil
			}
			var maxBytesErr *http.MaxBytesError
			if errors.As(rerr, &maxBytesErr) {
				return 0, ErrArtifactTooLarge
			}
			return 0, rerr
		}
	}
}

// ChmodRegularFileNoFollow changes permissions on a regular file without following symlinks.
func ChmodRegularFileNoFollow(filePath string, perm os.FileMode) error {
	//nolint:gosec // G304: validated managed binary opened with O_NOFOLLOW before fchmod
	f, err := os.OpenFile(filePath, os.O_RDONLY|OpenNoFollow, 0)
	if err != nil {
		if IsSymlinkOpenErr(err) {
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(filePath))
		}
		return err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: target is not a regular file", ErrInvalidPath)
	}
	return f.Chmod(perm)
}
