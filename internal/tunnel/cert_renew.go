package tunnel

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
)

const (
	// PathTunnelCertRenew is the internal tunnel-only endpoint used by reverse-tunnel
	// agents to renew expiring mTLS client certificates via CSR (private key never leaves node).
	PathTunnelCertRenew = "/agent/v1/cert/renew"

	// DefaultCertRenewThreshold triggers automatic renewal when leaf validity drops below 30 days.
	DefaultCertRenewThreshold = 30 * 24 * time.Hour

	// DefaultCertRenewMaxRemainingValidity is the server-enforced ceiling allowing renewal only
	// when the node's current client certificate has strictly less than 45 days remaining.
	DefaultCertRenewMaxRemainingValidity = 45 * 24 * time.Hour

	// DefaultRenewedCertValidity is the lifetime of newly renewed node client certificates (90 days).
	DefaultRenewedCertValidity = 90 * 24 * time.Hour

	maxCertRenewBodyBytes     = 16 << 10 // 16 KiB
	maxCertRenewResponseBytes = 32 << 10 // 32 KiB
	defaultCertRenewTimeout   = 15 * time.Second
)

// CertRenewRequest carries a locally generated PKCS#10 ECDSA P-256 CSR over the reverse tunnel.
type CertRenewRequest struct {
	CSRPEM string `json:"csr_pem"`
}

// CertRenewResponse returns the freshly signed client certificate metadata.
type CertRenewResponse struct {
	NodeCertPEM string    `json:"node_cert_pem"`
	SerialHex   string    `json:"serial_hex"`
	NotAfter    time.Time `json:"not_after"`
}

// CertRenewHandler validates and signs a node client CSR on behalf of an already-authenticated
// reverse-tunnel node (nodeID, agentIdentity, peerSerial). Returning an error fails closed.
type CertRenewHandler func(ctx context.Context, nodeID int64, agentIdentity, peerSerial string, req CertRenewRequest) (*CertRenewResponse, int, string, error)

// ParseAndVerifyCSRSubject verifies the PKCS#10 CSR signature, ECDSA P-256 curve, and returns its Subject CN.
func ParseAndVerifyCSRSubject(csrPEM []byte) (string, error) {
	if err := pki.ValidateECDSACSR(csrPEM); err != nil {
		return "", err
	}
	block, _ := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return "", fmt.Errorf("%w: expected CERTIFICATE REQUEST PEM block", pki.ErrInvalidPEM)
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("%w: parse CSR: %w", pki.ErrInvalidPEM, err)
	}
	return csr.Subject.CommonName, nil
}

// RenewClientCert sends a CSR over the currently connected reverse tunnel session and returns
// the newly signed certificate bundle from waygated.
func (c *Client) RenewClientCert(ctx context.Context, csrPEM []byte) (*CertRenewResponse, error) {
	if c == nil {
		return nil, ErrNodeTunnelOffline
	}
	if len(csrPEM) == 0 {
		return nil, fmt.Errorf("%w: csr_pem is required", ErrInvalidConfig)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, defaultCertRenewTimeout)
	defer cancel()

	bodyBytes, err := json.Marshal(CertRenewRequest{CSRPEM: string(csrPEM)})
	if err != nil {
		return nil, fmt.Errorf("tunnel: encode cert renew request: %w", err)
	}

	conn, err := c.DialSubProxy(reqCtx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	dialed := false
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			if dialed {
				return nil, errors.New("tunnel: cert renew connection already used")
			}
			dialed = true
			return conn, nil
		},
	}
	client := &http.Client{Transport: transport, Timeout: defaultCertRenewTimeout}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://"+pki.DefaultTunnelServerCN+PathTunnelCertRenew, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("tunnel: build cert renew request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tunnel: cert renew rpc failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxCertRenewResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("tunnel: read cert renew response: %w", err)
	}
	if len(raw) > maxCertRenewResponseBytes {
		return nil, errors.New("tunnel: cert renew response exceeded size limit")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tunnel: cert renew rejected (status %d)", resp.StatusCode)
	}
	var out CertRenewResponse
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("tunnel: decode cert renew response: %w", err)
	}
	if strings.TrimSpace(out.NodeCertPEM) == "" {
		return nil, errors.New("tunnel: cert renew returned empty certificate")
	}
	return &out, nil
}

// AgentCertRenewConfig configures automatic local-CSR client mTLS renewal on waygate-agent.
type AgentCertRenewConfig struct {
	CertPath  string
	KeyPath   string
	Reloader  *pki.ClientTLSReloader
	Renew     func(ctx context.Context, csrPEM []byte) (*CertRenewResponse, error)
	Verify    func(ctx context.Context) error
	Threshold time.Duration
	Now       func() time.Time
	Logger    *slog.Logger
}

// MaybeRenewAgentCert checks whether the node's leaf client certificate is within Threshold
// (default 30d) of expiry. If so, it generates a fresh ECDSA P-256 key + CSR locally (private
// key never leaves the node), submits the CSR over the reverse tunnel, validates the signed
// certificate matches the new key, writes both atomically (0600 files, 0700 dir, no symlinks),
// reloads the TLS reloader, and runs Verify — rolling back cleanly to the previous cert/key
// on any failure.
func validateCertRenewConfig(cfg AgentCertRenewConfig) (time.Duration, time.Time, error) {
	if cfg.Reloader == nil || cfg.Renew == nil {
		return 0, time.Time{}, fmt.Errorf("%w: reloader and renew callback are required", ErrInvalidConfig)
	}
	if strings.TrimSpace(cfg.CertPath) == "" || strings.TrimSpace(cfg.KeyPath) == "" {
		return 0, time.Time{}, fmt.Errorf("%w: cert_path and key_path are required", ErrInvalidConfig)
	}
	threshold := cfg.Threshold
	if threshold <= 0 {
		threshold = DefaultCertRenewThreshold
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return threshold, nowFn().UTC(), nil
}

func applyRenewedCertWithRollback(
	ctx context.Context,
	cfg AgentCertRenewConfig,
	newCertPEM, newKeyPEM, prevCertPEM, prevKeyPEM []byte,
) error {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	rollback := func() {
		if err := pki.WriteSecretFile(cfg.KeyPath, prevKeyPEM); err != nil {
			logger.Error("tunnel: failed to roll back client key", "path", cfg.KeyPath, "error", err.Error())
		}
		if err := pki.WriteSecretFile(cfg.CertPath, prevCertPEM); err != nil {
			logger.Error("tunnel: failed to roll back client certificate", "path", cfg.CertPath, "error", err.Error())
		}
		if err := cfg.Reloader.Reload(); err != nil {
			logger.Error("tunnel: failed to reload rolled-back client credentials", "error", err.Error())
		}
	}
	if err := pki.WriteSecretFile(cfg.KeyPath, newKeyPEM); err != nil {
		return fmt.Errorf("tunnel: write renewed key: %w", err)
	}
	if err := pki.WriteSecretFile(cfg.CertPath, newCertPEM); err != nil {
		rollback()
		return fmt.Errorf("tunnel: write renewed cert: %w", err)
	}
	if err := cfg.Reloader.Reload(); err != nil {
		rollback()
		return fmt.Errorf("tunnel: reload renewed credentials: %w", err)
	}
	if cfg.Verify != nil {
		if err := cfg.Verify(ctx); err != nil {
			rollback()
			return fmt.Errorf("tunnel: verify renewed credentials: %w", err)
		}
	}
	return nil
}

func MaybeRenewAgentCert(ctx context.Context, cfg AgentCertRenewConfig) (bool, error) {
	threshold, now, err := validateCertRenewConfig(cfg)
	if err != nil {
		return false, err
	}

	leafCN, daysLeft, ok := cfg.Reloader.LeafCertInfo(now)
	if !ok || leafCN == "" {
		return false, errors.New("tunnel: unable to inspect active leaf certificate")
	}
	if time.Duration(daysLeft*24*float64(time.Hour)) >= threshold {
		return false, nil
	}

	prevCertPEM, err := pki.LoadCertPEM(cfg.CertPath)
	if err != nil {
		return false, fmt.Errorf("tunnel: read previous cert for rollback: %w", err)
	}
	prevKeyPEM, err := pki.LoadKeyPEM(cfg.KeyPath)
	if err != nil {
		return false, fmt.Errorf("tunnel: read previous key for rollback: %w", err)
	}
	defer crypto.SecureZero(prevKeyPEM)

	csrPEM, newKeyPEM, err := pki.GenerateCSR(leafCN)
	if err != nil {
		return false, fmt.Errorf("tunnel: generate renewal CSR: %w", err)
	}
	defer crypto.SecureZero(newKeyPEM)

	resp, err := cfg.Renew(ctx, csrPEM)
	if err != nil {
		return false, fmt.Errorf("tunnel: renew cert over tunnel: %w", err)
	}
	newCertPEM := []byte(strings.TrimSpace(resp.NodeCertPEM) + "\n")
	if _, err := tls.X509KeyPair(newCertPEM, newKeyPEM); err != nil {
		return false, fmt.Errorf("tunnel: renewed certificate does not match generated key: %w", err)
	}
	if _, err := pki.InspectCertPEM(newCertPEM, now); err != nil {
		return false, fmt.Errorf("tunnel: inspect renewed certificate: %w", err)
	}
	if err := applyRenewedCertWithRollback(ctx, cfg, newCertPEM, newKeyPEM, prevCertPEM, prevKeyPEM); err != nil {
		return false, err
	}
	return true, nil
}
