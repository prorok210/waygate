package server

import (
	"time"

	"github.com/prorok210/waygate/internal/store"
)

// NodeTLSCertDTO is the public API representation of a node-scoped managed ACME TLS certificate
// (never exposing encrypted or plaintext private keys).
type NodeTLSCertDTO struct {
	ID                int64      `json:"id"`
	NodeID            int64      `json:"node_id"`
	Domain            string     `json:"domain"`
	ChallengeType     string     `json:"challenge_type"`
	DNSProviderID     *int64     `json:"dns_provider_id,omitempty"`
	Status            string     `json:"status"`
	NotBefore         *time.Time `json:"not_before,omitempty"`
	NotAfter          *time.Time `json:"not_after,omitempty"`
	Issuer            string     `json:"issuer,omitempty"`
	FingerprintSHA256 string     `json:"fingerprint_sha256,omitempty"`
	LastError         string     `json:"last_error,omitempty"`
	LastRenewedAt     *time.Time `json:"last_renewed_at,omitempty"`
	HasCert           bool       `json:"has_cert"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// ListNodeTLSCertsResponse is returned by GET /api/v1/nodes/{id}/tls-certs.
type ListNodeTLSCertsResponse struct {
	Items []NodeTLSCertDTO `json:"items"`
}

func nodeTLSCertToDTO(c store.NodeTLSCert) NodeTLSCertDTO {
	return NodeTLSCertDTO{
		ID:                c.ID,
		NodeID:            c.NodeID,
		Domain:            c.Domain,
		ChallengeType:     c.ChallengeType,
		DNSProviderID:     c.DNSProviderID,
		Status:            c.Status,
		NotBefore:         c.NotBefore,
		NotAfter:          c.NotAfter,
		Issuer:            c.Issuer,
		FingerprintSHA256: c.FingerprintSHA256,
		LastError:         c.LastError,
		LastRenewedAt:     c.LastRenewedAt,
		HasCert:           c.CertPEM != "" && len(c.KeyPEMEnc) > 0,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
	}
}
