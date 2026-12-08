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
	ACMEProvider        string     `json:"acme_provider,omitempty"`
	ACMEEmail           string     `json:"acme_email,omitempty"`
	ACMEDNSProvider     string     `json:"acme_dns_provider,omitempty"`
	ACMELastRenewAt     *time.Time `json:"acme_last_renew_at,omitempty"`
	ACMELastError       string     `json:"acme_last_error,omitempty"`
	DNSProviderID       *int64     `json:"dns_provider_id,omitempty"`
	DNSZoneID           string     `json:"dns_zone_id,omitempty"`
	DNSZoneName         string     `json:"dns_zone_name,omitempty"`
	AutoDNS             bool       `json:"auto_dns"`
	DNSProxied          bool       `json:"dns_proxied"`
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
	NodeID          int64  `json:"node_id"`
	Domain          string `json:"domain"`
	ListenMode      string `json:"listen_mode,omitempty"`
	ListenPort      int    `json:"listen_port,omitempty"`
	TLSMode         string `json:"tls_mode,omitempty"`
	ExcludeMirrorID int64  `json:"exclude_mirror_id,omitempty"`
	CertPEM         string `json:"cert_pem,omitempty"`
	KeyPEM          string `json:"key_pem,omitempty"`
	DNSProviderID   *int64 `json:"dns_provider_id,omitempty"`
	DNSZoneID       string `json:"dns_zone_id,omitempty"`
	DNSZoneName     string `json:"dns_zone_name,omitempty"`
	AutoDNS         bool   `json:"auto_dns,omitempty"`
}

// CreateMirrorRequest creates a managed subscription mirror on a reverse-mode node.
type CreateMirrorRequest struct {
	NodeID        int64  `json:"node_id"`
	Domain        string `json:"domain"`
	ListenMode    string `json:"listen_mode,omitempty"`
	ListenPort    int    `json:"listen_port,omitempty"`
	TLSMode       string `json:"tls_mode,omitempty"`
	CertPEM       string `json:"cert_pem,omitempty"`
	KeyPEM        string `json:"key_pem,omitempty"`
	ACMEProvider  string `json:"acme_provider,omitempty"`
	ACMEEmail     string `json:"acme_email,omitempty"`
	DNSProviderID *int64 `json:"dns_provider_id,omitempty"`
	DNSZoneID     string `json:"dns_zone_id,omitempty"`
	DNSZoneName   string `json:"dns_zone_name,omitempty"`
	AutoDNS       bool   `json:"auto_dns,omitempty"`
	DNSProxied    bool   `json:"dns_proxied,omitempty"`
	Enabled       *bool  `json:"enabled,omitempty"`
}

// UpdateMirrorRequest partially updates a managed subscription mirror.
type UpdateMirrorRequest struct {
	NodeID           *int64  `json:"node_id,omitempty"`
	Domain           *string `json:"domain,omitempty"`
	ListenMode       *string `json:"listen_mode,omitempty"`
	ListenPort       *int    `json:"listen_port,omitempty"`
	TLSMode          *string `json:"tls_mode,omitempty"`
	CertPEM          *string `json:"cert_pem,omitempty"`
	KeyPEM           *string `json:"key_pem,omitempty"`
	ACMEProvider     *string `json:"acme_provider,omitempty"`
	ACMEEmail        *string `json:"acme_email,omitempty"`
	DNSProviderID    *int64  `json:"dns_provider_id,omitempty"`
	DNSZoneID        *string `json:"dns_zone_id,omitempty"`
	DNSZoneName      *string `json:"dns_zone_name,omitempty"`
	ClearDNSProvider bool    `json:"clear_dns_provider,omitempty"`
	AutoDNS          *bool   `json:"auto_dns,omitempty"`
	DNSProxied       *bool   `json:"dns_proxied,omitempty"`
	Enabled          *bool   `json:"enabled,omitempty"`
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
		ACMEProvider:        m.ACMEProvider,
		ACMEEmail:           m.ACMEEmail,
		ACMEDNSProvider:     m.ACMEDNSProvider,
		ACMELastRenewAt:     m.ACMELastRenewAt,
		ACMELastError:       clustersync.SanitizeReconcileText(m.ACMELastError),
		DNSProviderID:       m.DNSProviderID,
		DNSZoneID:           m.DNSZoneID,
		DNSZoneName:         m.DNSZoneName,
		AutoDNS:             m.AutoDNS,
		DNSProxied:          m.DNSProxied,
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
