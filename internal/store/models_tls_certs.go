package store

import (
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
)

const (
	// NodeTLSChallengeDNS01 validates domain control via DNS-01 TXT records.
	NodeTLSChallengeDNS01 = "dns01"
	// NodeTLSChallengeTLSALPN01 validates domain control via TLS-ALPN-01 on port 443.
	NodeTLSChallengeTLSALPN01 = "tls_alpn01"

	// NodeTLSCertStatusPending indicates initial issuance has not yet completed.
	NodeTLSCertStatusPending = "pending"
	// NodeTLSCertStatusValid indicates an active certificate within normal validity window.
	NodeTLSCertStatusValid = "valid"
	// NodeTLSCertStatusExpiring indicates an active certificate within its renewal window.
	NodeTLSCertStatusExpiring = "expiring"
	// NodeTLSCertStatusError indicates the latest issuance or renewal attempt failed.
	NodeTLSCertStatusError = "error"

	nodeTLSKeyAAD = "node_tls_certs.key_pem"
)

// NodeTLSCert represents a managed ACME TLS certificate owned by a cluster node.
type NodeTLSCert struct {
	ID                int64
	NodeID            int64
	Domain            string
	ChallengeType     string
	DNSProviderID     *int64
	Status            string
	CertPEM           string
	KeyPEMEnc         []byte
	NotBefore         *time.Time
	NotAfter          *time.Time
	Issuer            string
	FingerprintSHA256 string
	LastError         string
	LastRenewedAt     *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// EncryptNodeTLSKey encrypts a PEM-encoded private key with AES-256-GCM bound to legacy node_tls_certs AAD.
// Prefer EncryptNodeTLSKeyForRow whenever the row ID is known.
func EncryptNodeTLSKey(box *crypto.Box, keyPEM []byte) ([]byte, error) {
	if box == nil {
		return nil, fmt.Errorf("%w: encryption box is required", ErrInvalidInput)
	}
	if len(keyPEM) == 0 {
		return nil, fmt.Errorf("%w: private key PEM must not be empty", ErrInvalidInput)
	}
	sealed, err := box.EncryptWithAAD(keyPEM, []byte(nodeTLSKeyAAD))
	if err != nil {
		return nil, fmt.Errorf("encrypt node tls key: %w", err)
	}
	return sealed, nil
}

// EncryptNodeTLSKeyForRow encrypts a PEM-encoded private key into a WGV2:<kid> envelope bound to certID.
func EncryptNodeTLSKeyForRow(box *crypto.Box, certID int64, keyPEM []byte) ([]byte, error) {
	if box == nil {
		return nil, fmt.Errorf("%w: encryption box is required", ErrInvalidInput)
	}
	if certID <= 0 {
		return nil, fmt.Errorf("%w: positive cert id is required", ErrInvalidInput)
	}
	if len(keyPEM) == 0 {
		return nil, fmt.Errorf("%w: private key PEM must not be empty", ErrInvalidInput)
	}
	sealed, err := box.EncryptBytesV2(keyPEM, AADNodeTLSCertKeyPEM(certID))
	if err != nil {
		return nil, fmt.Errorf("encrypt node tls key: %w", err)
	}
	return sealed, nil
}

// DecryptNodeTLSKey decrypts a legacy AES-256-GCM sealed PEM private key stored in node_tls_certs.
func DecryptNodeTLSKey(box *crypto.Box, keyPEMEnc []byte) ([]byte, error) {
	if box == nil {
		return nil, fmt.Errorf("%w: encryption box is required", ErrInvalidInput)
	}
	if len(keyPEMEnc) == 0 {
		return nil, fmt.Errorf("%w: encrypted private key is empty", ErrInvalidInput)
	}
	plain, err := box.DecryptWithAAD(keyPEMEnc, []byte(nodeTLSKeyAAD))
	if err != nil {
		return nil, fmt.Errorf("decrypt node tls key: %w", err)
	}
	return plain, nil
}

// DecryptNodeTLSKeyForRow decrypts a WGV2 (row-bound) or legacy raw sealed PEM private key in node_tls_certs.
func DecryptNodeTLSKeyForRow(box *crypto.Box, certID int64, keyPEMEnc []byte) ([]byte, error) {
	if box == nil {
		return nil, fmt.Errorf("%w: encryption box is required", ErrInvalidInput)
	}
	if len(keyPEMEnc) == 0 {
		return nil, fmt.Errorf("%w: encrypted private key is empty", ErrInvalidInput)
	}
	if certID <= 0 {
		return DecryptNodeTLSKey(box, keyPEMEnc)
	}
	plain, err := box.DecryptBytesV2(keyPEMEnc, AADNodeTLSCertKeyPEM(certID), LegacyNodeTLSKeyAAD)
	if err != nil {
		return nil, fmt.Errorf("decrypt node tls key: %w", err)
	}
	return plain, nil
}

func normalizeNodeTLSCertInput(in *NodeTLSCert) (NodeTLSCert, error) {
	if in == nil || in.NodeID <= 0 {
		return NodeTLSCert{}, fmt.Errorf("%w: positive node_id is required", ErrInvalidInput)
	}
	out := *in
	out.Domain = strings.ToLower(strings.TrimSpace(out.Domain))
	if out.Domain == "" {
		return NodeTLSCert{}, fmt.Errorf("%w: domain is required", ErrInvalidInput)
	}
	out.ChallengeType = strings.ToLower(strings.TrimSpace(out.ChallengeType))
	if out.ChallengeType == "" {
		out.ChallengeType = NodeTLSChallengeDNS01
	}
	if out.ChallengeType != NodeTLSChallengeDNS01 && out.ChallengeType != NodeTLSChallengeTLSALPN01 {
		return NodeTLSCert{}, fmt.Errorf("%w: unsupported challenge_type %q", ErrInvalidInput, in.ChallengeType)
	}
	out.Status = strings.ToLower(strings.TrimSpace(out.Status))
	if out.Status == "" {
		out.Status = NodeTLSCertStatusPending
	}
	switch out.Status {
	case NodeTLSCertStatusPending, NodeTLSCertStatusValid, NodeTLSCertStatusExpiring, NodeTLSCertStatusError:
	default:
		return NodeTLSCert{}, fmt.Errorf("%w: unsupported status %q", ErrInvalidInput, in.Status)
	}
	out.Issuer = strings.TrimSpace(out.Issuer)
	out.FingerprintSHA256 = strings.ToLower(strings.TrimSpace(out.FingerprintSHA256))
	out.LastError = strings.TrimSpace(out.LastError)
	return out, nil
}
