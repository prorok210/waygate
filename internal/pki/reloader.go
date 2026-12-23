package pki

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
)

type serverTLSSnapshot struct {
	caPool          *x509.CertPool
	caCerts         []*x509.Certificate
	cert            tls.Certificate
	allowedClientCN string
}

// ServerTLSReloader holds a validated, atomically swappable TLS 1.3 mTLS server
// credential snapshot loaded safely from disk without interrupting active listeners.
type ServerTLSReloader struct {
	caPath          string
	certPath        string
	keyPath         string
	allowedClientCN string

	reloadMu sync.Mutex
	snap     atomic.Pointer[serverTLSSnapshot]
}

// NewServerTLSReloader loads and validates initial CA and server ECDSA P-256 credentials
// from disk (refusing symlinks and private key modes looser than 0600), immediately zeroes
// raw key PEM bytes, and stores the validated immutable snapshot behind an atomic pointer.
func NewServerTLSReloader(caPath, certPath, keyPath, allowedClientCN string) (*ServerTLSReloader, error) {
	if allowedClientCN == "" {
		allowedClientCN = DefaultClientCN
	} else if err := validateName(allowedClientCN); err != nil {
		return nil, fmt.Errorf("%w: invalid allowedClientCN: %w", ErrInvalidConfig, err)
	}

	snap, err := loadServerSnapshot(caPath, certPath, keyPath, allowedClientCN)
	if err != nil {
		return nil, err
	}

	r := &ServerTLSReloader{
		caPath:          caPath,
		certPath:        certPath,
		keyPath:         keyPath,
		allowedClientCN: allowedClientCN,
	}
	r.snap.Store(snap)
	return r, nil
}

// Reload reloads the CA bundle, server certificate, and private key from disk, zeroes
// raw key PEM bytes, validates the new material, and atomically swaps the active snapshot.
// On any error, the previously active snapshot remains intact and unchanged.
func (r *ServerTLSReloader) Reload() error {
	if r == nil {
		return fmt.Errorf("%w: server TLS reloader is nil", ErrInvalidConfig)
	}
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()

	next, err := loadServerSnapshot(r.caPath, r.certPath, r.keyPath, r.allowedClientCN)
	if err != nil {
		return err
	}
	r.snap.Store(next)
	return nil
}

// TLSConfig returns a strict TLS 1.3 mTLS *tls.Config whose GetConfigForClient hook
// reads the latest atomic snapshot on every incoming handshake.
func (r *ServerTLSReloader) TLSConfig() *tls.Config {
	if r == nil {
		return nil
	}
	initial := r.snap.Load()
	var baseCAPool *x509.CertPool
	if initial != nil {
		baseCAPool = initial.caPool
	}
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		ClientAuth:             tls.RequireAndVerifyClientCert,
		ClientCAs:              baseCAPool,
		SessionTicketsDisabled: true,
		VerifyConnection:       makeServerVerifyConnection(r.allowedClientCN),
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			cur := r.snap.Load()
			if cur == nil {
				return nil, fmt.Errorf("%w: server TLS credentials not loaded", ErrInvalidConfig)
			}
			cert := cur.cert
			return &cert, nil
		},
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			cur := r.snap.Load()
			if cur == nil {
				return nil, fmt.Errorf("%w: server TLS credentials not loaded", ErrInvalidConfig)
			}
			return &tls.Config{
				MinVersion:             tls.VersionTLS13,
				Certificates:           []tls.Certificate{cur.cert},
				ClientCAs:              cur.caPool,
				ClientAuth:             tls.RequireAndVerifyClientCert,
				SessionTicketsDisabled: true,
				VerifyConnection:       makeServerVerifyConnection(cur.allowedClientCN),
			}, nil
		},
	}
}

// MinExpiryDays returns the minimum remaining validity in days across the loaded
// server leaf certificate and all loaded CA certificate(s).
func (r *ServerTLSReloader) MinExpiryDays(now time.Time) float64 {
	if r == nil {
		return 0
	}
	cur := r.snap.Load()
	if cur == nil {
		return 0
	}
	return minCertExpiryDays(cur.cert.Leaf, cur.caCerts, now)
}

func loadServerSnapshot(caPath, certPath, keyPath, allowedClientCN string) (*serverTLSSnapshot, error) {
	caPEM, err := LoadCertPEM(caPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load CA cert: %w", err)
	}
	certPEM, err := LoadCertPEM(certPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load server cert: %w", err)
	}
	keyPEM, err := LoadKeyPEM(keyPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load server key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)

	caPool, caCerts, err := parseCAPoolWithCerts(caPEM)
	if err != nil {
		return nil, err
	}
	cert, err := parseTLSKeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &serverTLSSnapshot{
		caPool:          caPool,
		caCerts:         caCerts,
		cert:            cert,
		allowedClientCN: allowedClientCN,
	}, nil
}

type clientTLSSnapshot struct {
	caPool     *x509.CertPool
	caCerts    []*x509.Certificate
	cert       tls.Certificate
	generation uint64
}

// ClientTLSReloader holds a validated, atomically swappable TLS 1.3 mTLS client
// credential snapshot with a monotonic reload generation counter.
type ClientTLSReloader struct {
	caPath   string
	certPath string
	keyPath  string

	reloadMu sync.Mutex
	snap     atomic.Pointer[clientTLSSnapshot]
}

// NewClientTLSReloader loads and validates initial CA and client ECDSA P-256 credentials
// from disk (refusing symlinks and private key modes looser than 0600), zeroes raw key
// PEM bytes, and stores the initial snapshot with generation 1.
func NewClientTLSReloader(caPath, certPath, keyPath string) (*ClientTLSReloader, error) {
	snap, err := loadClientSnapshot(caPath, certPath, keyPath, 1)
	if err != nil {
		return nil, err
	}

	r := &ClientTLSReloader{
		caPath:   caPath,
		certPath: certPath,
		keyPath:  keyPath,
	}
	r.snap.Store(snap)
	return r, nil
}

// Reload reloads CA and client credentials from disk, zeroes raw key PEM bytes, validates
// them, and atomically swaps the snapshot while incrementing the generation counter.
// On any error, the previously active snapshot and generation remain unchanged.
func (r *ClientTLSReloader) Reload() error {
	if r == nil {
		return fmt.Errorf("%w: client TLS reloader is nil", ErrInvalidConfig)
	}
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()

	prev := r.snap.Load()
	nextGen := uint64(1)
	if prev != nil {
		nextGen = prev.generation + 1
	}

	next, err := loadClientSnapshot(r.caPath, r.certPath, r.keyPath, nextGen)
	if err != nil {
		return err
	}
	r.snap.Store(next)
	return nil
}

// ClientTLSConfig builds a fresh strict TLS 1.3 mTLS client *tls.Config from the
// current atomic snapshot and returns it together with the snapshot's generation.
func (r *ClientTLSReloader) ClientTLSConfig(serverName string) (*tls.Config, uint64, error) {
	if r == nil {
		return nil, 0, fmt.Errorf("%w: client TLS reloader is nil", ErrInvalidConfig)
	}
	if serverName != "" {
		if err := validateName(serverName); err != nil {
			return nil, 0, fmt.Errorf("%w: invalid serverName: %w", ErrInvalidConfig, err)
		}
	}
	cur := r.snap.Load()
	if cur == nil {
		return nil, 0, fmt.Errorf("%w: client TLS credentials not loaded", ErrInvalidConfig)
	}
	return ClientTLSConfigFromParsed(cur.caPool, cur.cert, serverName), cur.generation, nil
}

// Generation returns the current monotonically increasing reload generation counter.
func (r *ClientTLSReloader) Generation() uint64 {
	if r == nil {
		return 0
	}
	cur := r.snap.Load()
	if cur == nil {
		return 0
	}
	return cur.generation
}

// MinExpiryDays returns the minimum remaining validity in days across the loaded
// client leaf certificate and all loaded CA certificate(s).
func (r *ClientTLSReloader) MinExpiryDays(now time.Time) float64 {
	if r == nil {
		return 0
	}
	cur := r.snap.Load()
	if cur == nil {
		return 0
	}
	return minCertExpiryDays(cur.cert.Leaf, cur.caCerts, now)
}

// LeafCertInfo returns metadata and remaining validity for the loaded client leaf certificate only.
func (r *ClientTLSReloader) LeafCertInfo(now time.Time) (subjectCN string, daysRemaining float64, ok bool) {
	if r == nil {
		return "", 0, false
	}
	cur := r.snap.Load()
	if cur == nil || cur.cert.Leaf == nil {
		return "", 0, false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return cur.cert.Leaf.Subject.CommonName, certExpiryDays(cur.cert.Leaf, now), true
}

func loadClientSnapshot(caPath, certPath, keyPath string, generation uint64) (*clientTLSSnapshot, error) {
	caPEM, err := LoadCertPEM(caPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load CA cert: %w", err)
	}
	certPEM, err := LoadCertPEM(certPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load client cert: %w", err)
	}
	keyPEM, err := LoadKeyPEM(keyPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load client key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)

	caPool, caCerts, err := parseCAPoolWithCerts(caPEM)
	if err != nil {
		return nil, err
	}
	cert, err := parseTLSKeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &clientTLSSnapshot{
		caPool:     caPool,
		caCerts:    caCerts,
		cert:       cert,
		generation: generation,
	}, nil
}
