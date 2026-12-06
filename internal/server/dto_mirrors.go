package server

import (
	"time"

	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

// MirrorDTO is the API representation of a managed subscription mirror (never exposing private keys).
type MirrorDTO struct {
	ID                  int64      `json:"id"`
	NodeID              int64      `json:"node_id"`
	NodeName            string     `json:"node_name"`
	NodeConnectionMode  string     `json:"node_connection_mode"`
	Domain              string     `json:"domain"`
	URL                 string     `json:"url"`
	ListenMode          string     `json:"listen_mode"`
	ListenPort          int        `json:"listen_port"`
	TLSMode             string     `json:"tls_mode"`
	CertNotAfter        *time.Time `json:"cert_not_after,omitempty"`
	CertIssuer          string     `json:"cert_issuer,omitempty"`
	CertFingerprint     string     `json:"cert_fingerprint,omitempty"`
	HasCert             bool       `json:"has_cert"`
	Enabled             bool       `json:"enabled"`
	Status              string     `json:"status"`
	LastCheckAt         *time.Time `json:"last_check_at,omitempty"`
	LastLatencyMs       int        `json:"last_latency_ms"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastError           string     `json:"last_error,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// MirrorPreflightRequest validates node, domain, port, and optional TLS certificate before saving.
type MirrorPreflightRequest struct {
	NodeID     int64  `json:"node_id"`
	Domain     string `json:"domain"`
	ListenMode string `json:"listen_mode,omitempty"`
	ListenPort int    `json:"listen_port,omitempty"`
	TLSMode    string `json:"tls_mode,omitempty"`
	CertPEM    string `json:"cert_pem,omitempty"`
	KeyPEM     string `json:"key_pem,omitempty"`
}

// CreateMirrorRequest creates a managed subscription mirror on a reverse-mode node.
type CreateMirrorRequest struct {
	NodeID     int64  `json:"node_id"`
	Domain     string `json:"domain"`
	ListenMode string `json:"listen_mode,omitempty"`
	ListenPort int    `json:"listen_port,omitempty"`
	TLSMode    string `json:"tls_mode,omitempty"`
	CertPEM    string `json:"cert_pem"`
	KeyPEM     string `json:"key_pem"`
	Enabled    *bool  `json:"enabled,omitempty"`
}

// UpdateMirrorRequest partially updates a managed subscription mirror.
type UpdateMirrorRequest struct {
	NodeID     *int64  `json:"node_id,omitempty"`
	Domain     *string `json:"domain,omitempty"`
	ListenMode *string `json:"listen_mode,omitempty"`
	ListenPort *int    `json:"listen_port,omitempty"`
	TLSMode    *string `json:"tls_mode,omitempty"`
	CertPEM    *string `json:"cert_pem,omitempty"`
	KeyPEM     *string `json:"key_pem,omitempty"`
	Enabled    *bool   `json:"enabled,omitempty"`
}

func mirrorToDTO(m store.SubscriptionMirror) MirrorDTO {
	return MirrorDTO{
		ID:                  m.ID,
		NodeID:              m.NodeID,
		NodeName:            m.NodeName,
		NodeConnectionMode:  m.NodeConnectionMode,
		Domain:              m.Domain,
		URL:                 clustersync.MirrorOriginURL(m.Domain, m.ListenPort),
		ListenMode:          m.ListenMode,
		ListenPort:          m.ListenPort,
		TLSMode:             m.TLSMode,
		CertNotAfter:        m.CertNotAfter,
		CertIssuer:          m.CertIssuer,
		CertFingerprint:     m.CertFingerprint,
		HasCert:             m.CertPEM != "",
		Enabled:             m.Enabled,
		Status:              m.Status,
		LastCheckAt:         m.LastCheckAt,
		LastLatencyMs:       m.LastLatencyMs,
		ConsecutiveFailures: m.ConsecutiveFailures,
		LastError:           clustersync.SanitizeReconcileText(m.LastError),
		CreatedAt:           m.CreatedAt,
		UpdatedAt:           m.UpdatedAt,
	}
}
