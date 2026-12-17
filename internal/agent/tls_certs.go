package agent

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/prorok210/waygate/internal/proto"
)

const maxTLSCertPEMBytes = 1 << 20 // 1 MiB max per PEM file

var (
	// ErrInvalidTLSCert indicates an invalid domain, malformed PEM, or mismatched cert/key pair.
	ErrInvalidTLSCert = errors.New("agent: invalid TLS certificate")
)

// TLSCertStoreConfig configures deterministic non-symlink storage for node-scoped TLS certs.
type TLSCertStoreConfig struct {
	CertsDir       string
	AllowGroupRead bool
}

// TLSCertStore persists and prunes control-plane-managed ACME TLS certificates on disk
// with strict symlink refusal and 0600/0640 permissions.
type TLSCertStore struct {
	certsDir string
	dirPerm  os.FileMode
	filePerm os.FileMode
	mu       sync.Mutex
}

// NewTLSCertStore validates cfg and returns a managed node TLS certificate store.
func NewTLSCertStore(cfg TLSCertStoreConfig) (*TLSCertStore, error) {
	certsDir := strings.TrimSpace(cfg.CertsDir)
	if certsDir == "" {
		certsDir = proto.DefaultTLSCertsDir
	}
	cleanDir, err := proto.ValidateTLSCertsDir(certsDir)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}
	dirPerm := dirMode
	filePerm := fileMode
	if cfg.AllowGroupRead {
		dirPerm = groupReadDirMode
		filePerm = groupReadFileMode
	}
	if _, statErr := os.Lstat(cleanDir); statErr == nil {
		if err := ensureDirNoSymlinkWithMaxPerm(cleanDir, dirPerm); err != nil {
			return nil, err
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, statErr
	}
	return &TLSCertStore{
		certsDir: cleanDir,
		dirPerm:  dirPerm,
		filePerm: filePerm,
	}, nil
}

// Dir returns the cleaned non-symlink directory path managed by this store.
func (s *TLSCertStore) Dir() string {
	if s == nil {
		return proto.DefaultTLSCertsDir
	}
	return s.certsDir
}

type validatedTLSSyncEntry struct {
	domain      string
	slug        string
	certPath    string
	keyPath     string
	certPEM     []byte
	keyPEM      []byte
	fingerprint string
}

// Sync validates all cert/key pairs, atomically writes changed certificates to deterministic paths,
// and prunes stale managed .crt/.key files not present in the synced set.
func (s *TLSCertStore) Sync(req proto.SyncTLSCertsRequest) (proto.SyncTLSCertsResponse, error) {
	if s == nil {
		return proto.SyncTLSCertsResponse{}, fmt.Errorf("%w: TLS cert store is not configured", ErrInvalidPath)
	}
	entries, keepFiles, err := s.validateSyncItems(req.Certs)
	if err != nil {
		return proto.SyncTLSCertsResponse{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ensureDirNoSymlinkWithMaxPerm(s.certsDir, s.dirPerm); err != nil {
		return proto.SyncTLSCertsResponse{}, err
	}

	synced := make([]proto.SyncedTLSCertInfo, 0, len(entries))
	anyChanged := false
	for _, entry := range entries {
		changed, werr := s.syncSingleCert(entry)
		if werr != nil {
			return proto.SyncTLSCertsResponse{}, werr
		}
		if changed {
			anyChanged = true
		}
		synced = append(synced, proto.SyncedTLSCertInfo{
			Domain:            entry.domain,
			CertPath:          entry.certPath,
			KeyPath:           entry.keyPath,
			FingerprintSHA256: entry.fingerprint,
			Changed:           changed,
		})
	}

	pruned, err := s.pruneStaleFiles(keepFiles)
	if err != nil {
		return proto.SyncTLSCertsResponse{}, err
	}
	if pruned > 0 {
		anyChanged = true
	}

	return proto.SyncTLSCertsResponse{
		Synced:  synced,
		Pruned:  pruned,
		Changed: anyChanged,
	}, nil
}

func (s *TLSCertStore) validateSyncItems(items []proto.TLSCertSyncItem) ([]validatedTLSSyncEntry, map[string]struct{}, error) {
	seenDomains := make(map[string]struct{}, len(items))
	seenSlugs := make(map[string]struct{}, len(items))
	keepFiles := make(map[string]struct{}, len(items)*2)
	entries := make([]validatedTLSSyncEntry, 0, len(items))

	for i, item := range items {
		domain, err := proto.ValidateManagedTLSDomain(strings.ToLower(strings.TrimSpace(item.Domain)))
		if err != nil {
			return nil, nil, fmt.Errorf("%w: certs[%d]: %w", ErrInvalidTLSCert, i, err)
		}
		if _, dup := seenDomains[domain]; dup {
			return nil, nil, fmt.Errorf("%w: duplicate domain %q", ErrInvalidTLSCert, domain)
		}
		seenDomains[domain] = struct{}{}

		slug, err := proto.TLSCertDomainSlug(domain)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: certs[%d]: %w", ErrInvalidTLSCert, i, err)
		}
		if _, dup := seenSlugs[slug]; dup {
			return nil, nil, fmt.Errorf("%w: duplicate domain slug %q", ErrInvalidTLSCert, slug)
		}
		seenSlugs[slug] = struct{}{}

		certPEM := []byte(item.CertPEM)
		keyPEM := []byte(item.KeyPEM)
		fp, err := validateX509KeyPairForDomain(certPEM, keyPEM, domain)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: certs[%d] (%s): %w", ErrInvalidTLSCert, i, domain, err)
		}

		certPath, keyPath, err := proto.TLSCertPathsForDomain(s.certsDir, domain)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %w", ErrInvalidPath, err)
		}
		keepFiles[filepath.Base(certPath)] = struct{}{}
		keepFiles[filepath.Base(keyPath)] = struct{}{}
		entries = append(entries, validatedTLSSyncEntry{
			domain:      domain,
			slug:        slug,
			certPath:    certPath,
			keyPath:     keyPath,
			certPEM:     certPEM,
			keyPEM:      keyPEM,
			fingerprint: fp,
		})
	}
	return entries, keepFiles, nil
}

func validateX509KeyPairForDomain(certPEM, keyPEM []byte, domain string) (string, error) {
	if len(certPEM) == 0 || len(keyPEM) == 0 {
		return "", errors.New("cert_pem and key_pem are required")
	}
	if len(certPEM) > maxTLSCertPEMBytes || len(keyPEM) > maxTLSCertPEMBytes {
		return "", fmt.Errorf("PEM exceeds max size %d bytes", maxTLSCertPEMBytes)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return "", fmt.Errorf("certificate/private key mismatch or invalid PEM: %w", err)
	}
	if len(pair.Certificate) == 0 {
		return "", errors.New("certificate chain is empty")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return "", fmt.Errorf("parse leaf certificate: %w", err)
	}
	if err := leaf.VerifyHostname(domain); err != nil {
		return "", fmt.Errorf("certificate does not match domain %q: %w", domain, err)
	}
	sum := sha256.Sum256(leaf.Raw)
	if block, _ := pem.Decode(certPEM); block == nil {
		return "", errors.New("cert_pem does not contain valid PEM blocks")
	}
	return hex.EncodeToString(sum[:]), nil
}

func (s *TLSCertStore) syncSingleCert(entry validatedTLSSyncEntry) (bool, error) {
	certChanged, err := s.writeIfChanged(entry.certPath, entry.certPEM)
	if err != nil {
		return false, err
	}
	keyChanged, err := s.writeIfChanged(entry.keyPath, entry.keyPEM)
	if err != nil {
		return false, err
	}
	return certChanged || keyChanged, nil
}

func (s *TLSCertStore) writeIfChanged(targetPath string, desired []byte) (bool, error) {
	if err := checkNoSymlinkPath(targetPath, true); err != nil {
		return false, err
	}
	existing, err := readFileNoSymlinkWithMaxPerm(targetPath, maxTLSCertPEMBytes, s.filePerm)
	if err == nil && bytes.Equal(existing, desired) {
		return false, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrInsecurePermissions) {
		return false, err
	}
	if err := writeFileAtomicWithMode(targetPath, desired, s.dirPerm, s.filePerm); err != nil {
		return false, err
	}
	return true, nil
}

func (s *TLSCertStore) pruneStaleFiles(keepFiles map[string]struct{}) (int, error) {
	entries, err := os.ReadDir(s.certsDir)
	if err != nil {
		return 0, err
	}
	pruned := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".crt") && !strings.HasSuffix(name, ".key") {
			continue
		}
		if _, keep := keepFiles[name]; keep {
			continue
		}
		fullPath := filepath.Join(s.certsDir, name)
		info, lerr := os.Lstat(fullPath)
		if lerr != nil {
			if errors.Is(lerr, os.ErrNotExist) {
				continue
			}
			return pruned, lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return pruned, fmt.Errorf("%w: %s", ErrSymlink, name)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if rerr := os.Remove(fullPath); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			return pruned, rerr
		}
		pruned++
	}
	return pruned, nil
}
