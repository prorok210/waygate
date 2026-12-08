package store

import (
	"errors"
	"time"
)

const (
	// MaxSubscriptionMirrors caps globally configured managed subscription mirrors.
	MaxSubscriptionMirrors = 64

	MirrorListenModeDedicatedPort = "dedicated_port"
	MirrorListenModeAgentSNIMux   = "agent_sni_mux"
	MirrorListenModeHAProxySNI    = "haproxy_sni"
	MirrorListenModeReverseProxy  = "reverse_proxy"

	MirrorTLSModeCustomPEM  = "custom_pem"
	MirrorTLSModeACMEHTTP01 = "acme_http01"
	MirrorTLSModeACMEDNS01  = "acme_dns01"
	MirrorTLSModeACMEALPN01 = "acme_alpn01"

	MirrorStatusProvisioning = "provisioning"
	MirrorStatusActive       = "active"
	MirrorStatusDegraded     = "degraded"
	MirrorStatusError        = "error"
	MirrorStatusDisabled     = "disabled"
)

// ErrMirrorLimitReached is returned when creating another mirror would exceed MaxSubscriptionMirrors.
var ErrMirrorLimitReached = errors.New("store: global subscription mirror limit reached")

// SubscriptionMirror represents a managed subscription mirror bound to a reverse-mode node.
type SubscriptionMirror struct {
	ID                  int64
	NodeID              int64
	NodeName            string
	NodeEnabled         bool
	NodeConnectionMode  string
	Domain              string
	ListenMode          string
	ListenPort          int
	TLSMode             string
	CertPEM             string
	KeyPEMEnc           []byte
	CertNotAfter        *time.Time
	CertIssuer          string
	CertFingerprint     string
	ACMEProvider        string
	ACMEEmail           string
	ACMEDNSProvider     string
	ACMEDNSCredsEnc     []byte
	ACMELastRenewAt     *time.Time
	ACMELastError       string
	DNSProviderID       *int64
	DNSZoneID           string
	DNSZoneName         string
	AutoDNS             bool
	DNSProxied          bool
	Enabled             bool
	Status              string
	LastCheckAt         *time.Time
	LastLatencyMs       int
	ConsecutiveFailures int
	LastError           string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// MirrorFilter scopes SubscriptionMirror list queries.
type MirrorFilter struct {
	NodeID  *int64
	Status  string
	Enabled *bool
}

// MirrorRuntimeUpdate updates healthcheck and status columns on a mirror.
type MirrorRuntimeUpdate struct {
	Status              string
	LastCheckAt         *time.Time
	LastLatencyMs       int
	ConsecutiveFailures int
	LastError           string
}
