// Package acme implements centralized ACME certificate issuance and renewal
// over golang.org/x/crypto/acme using DNS-01 and TLS-ALPN-01 challenges.
package acme

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	xacme "golang.org/x/crypto/acme"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
)

const (
	// ProviderLetsEncrypt is the production Let's Encrypt ACME v2 provider identifier.
	ProviderLetsEncrypt = "letsencrypt"
	// ProviderLetsEncryptStaging is the staging Let's Encrypt ACME v2 provider identifier.
	ProviderLetsEncryptStaging = "letsencrypt_staging"

	// DefaultDirectoryURL is the production Let's Encrypt ACME v2 directory URL.
	DefaultDirectoryURL = xacme.LetsEncryptURL
	// StagingDirectoryURL is the staging Let's Encrypt ACME v2 directory URL.
	StagingDirectoryURL = "https://acme-staging-v02.api.letsencrypt.org/directory"

	// ALPNProto is the TLS ALPN protocol identifier used by RFC 8737 TLS-ALPN-01.
	ALPNProto = xacme.ALPNProto

	// ModeDNS01 selects DNS-01 challenge validation.
	ModeDNS01 = "dns-01"
	// ModeTLSALPN01 selects TLS-ALPN-01 challenge validation.
	ModeTLSALPN01 = "tls-alpn-01"

	// DefaultChallengeTTLSec caps how long an ephemeral TLS-ALPN-01 cert remains active on an agent.
	DefaultChallengeTTLSec = 300

	acmeAccountKeyAAD          = "acme_accounts.account_key"
	defaultACMEUserAgent       = "waygated-acme/1.0"
	defaultDNSPropSettle       = 5 * time.Second
	defaultDNSPropTimeout      = 90 * time.Second
	defaultDNSPropInterval     = 3 * time.Second
	defaultDNSPropFallbackWait = 15 * time.Second
	defaultDNSLookupTimeout    = 5 * time.Second
	defaultCleanupTimeout      = 15 * time.Second
	defaultACMEHTTPTimeout     = 30 * time.Second
)

var (
	// ErrInvalidConfig indicates invalid ACME issuance inputs or manager configuration.
	ErrInvalidConfig = errors.New("acme: invalid configuration")
	// ErrDNSPropagationTimeout indicates a DNS-01 TXT challenge record did not appear in DNS before timeout.
	ErrDNSPropagationTimeout = errors.New("acme: dns-01 TXT propagation timed out")
)

// AccountStore persists ACME account URLs and encrypted account private keys.
type AccountStore interface {
	GetACMEAccount(ctx context.Context, provider, email string) (*store.ACMEAccount, error)
	UpsertACMEAccount(ctx context.Context, acct *store.ACMEAccount) (*store.ACMEAccount, error)
}

// ALPNChallengeInstaller pushes an ephemeral TLS-ALPN-01 cert/key pair to a node agent.
type ALPNChallengeInstaller func(ctx context.Context, domain, certPEM, keyPEM string, ttlSec int) error

// ALPNChallengeRemover clears any active ephemeral TLS-ALPN-01 challenge cert for domain.
type ALPNChallengeRemover func(ctx context.Context, domain string) error

// DNSWaitFunc waits or polls for DNS TXT propagation prior to challenging ACME validation.
type DNSWaitFunc func(ctx context.Context, fqdn, digest string) error

// DNSLookupTXTFunc resolves DNS TXT records for fqdn during DNS-01 propagation checks.
type DNSLookupTXTFunc func(ctx context.Context, fqdn string) ([]string, error)

// Config configures the centralized ACME Manager.
type Config struct {
	Store                  AccountStore
	Box                    *crypto.Box
	DirectoryURL           string // optional explicit directory override (e.g. local test ACME server)
	HTTPClient             *http.Client
	DNSPropagationWait     time.Duration    // post-appearance settle pause (or fixed wait when TXT polling is disabled in local tests)
	DNSPropagationTimeout  time.Duration    // max time to poll DNS for TXT record propagation before failing
	DNSPropagationInterval time.Duration    // polling interval between DNS TXT lookups
	DNSLookupTXT           DNSLookupTXTFunc // optional injectable TXT lookup function for propagation checks
	DNSWaitHook            DNSWaitFunc
	ChallengeTTLSec        int
	UserAgent              string
	Clock                  func() time.Time
}

// IssueRequest describes a single certificate issuance or renewal operation.
type IssueRequest struct {
	Domain               string
	Provider             string
	Email                string
	Mode                 string // "dns-01" | "tls-alpn-01"
	DNSProvider          ipmgmt.TXTRecordProvider
	DNSZoneID            string
	InstallALPNChallenge ALPNChallengeInstaller
	ClearALPNChallenge   ALPNChallengeRemover
}

// IssuedCert contains the issued TLS certificate chain, private key PEM, and metadata.
type IssuedCert struct {
	CertPEM     string
	KeyPEM      string
	NotAfter    time.Time
	Issuer      string
	Fingerprint string
	AccountURL  string
}

// Manager coordinates ACME account persistence and DNS-01 / TLS-ALPN-01 issuance.
type Manager struct {
	store               AccountStore
	box                 *crypto.Box
	directoryURL        string
	httpClient          *http.Client
	dnsPropWait         time.Duration
	dnsPropTimeout      time.Duration
	dnsPropInterval     time.Duration
	dnsPropFallbackWait time.Duration
	dnsLookupTXT        DNSLookupTXTFunc
	dnsWaitHook         DNSWaitFunc
	challengeTTLSec     int
	userAgent           string
	clock               func() time.Time

	acctMu sync.Mutex
}

type dnsPropConfig struct {
	settleWait   time.Duration
	timeout      time.Duration
	interval     time.Duration
	fallbackWait time.Duration
	lookupTXT    DNSLookupTXTFunc
}

func normalizeDNSPropagationConfig(cfg Config) dnsPropConfig {
	dirURL := strings.TrimSpace(cfg.DirectoryURL)
	lookup := cfg.DNSLookupTXT
	if lookup == nil && cfg.DNSWaitHook == nil && dirURL == "" {
		lookup = defaultLookupTXT
	}

	settle := cfg.DNSPropagationWait
	if settle < 0 {
		settle = 0
	} else if settle == 0 && cfg.DNSWaitHook == nil && dirURL == "" {
		settle = defaultDNSPropSettle
	}

	timeout := cfg.DNSPropagationTimeout
	if timeout <= 0 {
		timeout = defaultDNSPropTimeout
	}

	interval := cfg.DNSPropagationInterval
	if interval <= 0 {
		interval = defaultDNSPropInterval
	}

	return dnsPropConfig{
		settleWait:   settle,
		timeout:      timeout,
		interval:     interval,
		fallbackWait: min(defaultDNSPropFallbackWait, timeout),
		lookupTXT:    lookup,
	}
}

// NewManager validates cfg and constructs a centralized ACME Manager.
func NewManager(cfg Config) (*Manager, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: account store is required", ErrInvalidConfig)
	}
	if cfg.Box == nil {
		return nil, fmt.Errorf("%w: crypto box is required", ErrInvalidConfig)
	}
	ttl := cfg.ChallengeTTLSec
	if ttl <= 0 {
		ttl = DefaultChallengeTTLSec
	}
	if ttl > DefaultChallengeTTLSec {
		ttl = DefaultChallengeTTLSec
	}
	dnsCfg := normalizeDNSPropagationConfig(cfg)
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultACMEHTTPTimeout}
	}
	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = defaultACMEUserAgent
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &Manager{
		store:               cfg.Store,
		box:                 cfg.Box,
		directoryURL:        strings.TrimSpace(cfg.DirectoryURL),
		httpClient:          httpClient,
		dnsPropWait:         dnsCfg.settleWait,
		dnsPropTimeout:      dnsCfg.timeout,
		dnsPropInterval:     dnsCfg.interval,
		dnsPropFallbackWait: dnsCfg.fallbackWait,
		dnsLookupTXT:        dnsCfg.lookupTXT,
		dnsWaitHook:         cfg.DNSWaitHook,
		challengeTTLSec:     ttl,
		userAgent:           ua,
		clock:               clock,
	}, nil
}

// DirectoryURLForProvider maps a canonical ACME provider name to its directory URL.
func DirectoryURLForProvider(provider string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(provider))
	if norm == "" || norm == ProviderLetsEncrypt {
		return DefaultDirectoryURL, nil
	}
	if norm == ProviderLetsEncryptStaging {
		return StagingDirectoryURL, nil
	}
	return "", fmt.Errorf("%w: unsupported acme provider %q", ErrInvalidConfig, provider)
}

// Issue obtains a TLS certificate for req.Domain using DNS-01 or TLS-ALPN-01.
func (m *Manager) Issue(ctx context.Context, req IssueRequest) (*IssuedCert, error) {
	if m == nil {
		return nil, fmt.Errorf("%w: acme manager is nil", ErrInvalidConfig)
	}
	normReq, dirURL, err := m.normalizeIssueRequest(req)
	if err != nil {
		return nil, err
	}

	client, acctURL, err := m.ensureAccountClient(ctx, normReq.Provider, normReq.Email, dirURL)
	if err != nil {
		return nil, err
	}

	order, err := client.AuthorizeOrder(ctx, xacme.DomainIDs(normReq.Domain))
	if err != nil {
		return nil, formatACMEError("authorize order", err)
	}

	for _, authzURL := range order.AuthzURLs {
		if err := m.satisfyAuthorization(ctx, client, authzURL, normReq); err != nil {
			return nil, err
		}
	}

	readyOrder, err := client.WaitOrder(ctx, order.URI)
	if err != nil {
		return nil, formatACMEError("wait order", err)
	}

	return m.finalizeOrder(ctx, client, readyOrder, normReq.Domain, acctURL)
}

func (m *Manager) normalizeIssueRequest(req IssueRequest) (IssueRequest, string, error) {
	domain, err := ipmgmt.ValidateFQDN(req.Domain)
	if err != nil {
		return IssueRequest{}, "", fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider == "" {
		provider = ProviderLetsEncrypt
	}
	dirURL := m.directoryURL
	if dirURL == "" {
		dirURL, err = DirectoryURLForProvider(provider)
		if err != nil {
			return IssueRequest{}, "", err
		}
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if len(email) > 254 || strings.ContainsAny(email, "\r\n") {
		return IssueRequest{}, "", fmt.Errorf("%w: invalid acme_email", ErrInvalidConfig)
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case ModeDNS01:
		if req.DNSProvider == nil {
			return IssueRequest{}, "", fmt.Errorf("%w: TXT DNS provider is required for dns-01", ErrInvalidConfig)
		}
	case ModeTLSALPN01:
		if req.InstallALPNChallenge == nil || req.ClearALPNChallenge == nil {
			return IssueRequest{}, "", fmt.Errorf("%w: ALPN challenge hooks are required for tls-alpn-01", ErrInvalidConfig)
		}
	default:
		return IssueRequest{}, "", fmt.Errorf("%w: unsupported challenge mode %q", ErrInvalidConfig, req.Mode)
	}

	req.Domain = domain
	req.Provider = provider
	req.Email = email
	req.Mode = mode
	return req, dirURL, nil
}

func (m *Manager) ensureAccountClient(
	ctx context.Context,
	provider, email, dirURL string,
) (*xacme.Client, string, error) {
	m.acctMu.Lock()
	defer m.acctMu.Unlock()

	acct, err := m.store.GetACMEAccount(ctx, provider, email)
	if err == nil {
		key, parseErr := m.decryptAccountKey(acct.AccountKeyEnc)
		if parseErr != nil {
			return nil, "", parseErr
		}
		client := &xacme.Client{
			Key:          key,
			DirectoryURL: dirURL,
			HTTPClient:   m.httpClient,
			UserAgent:    m.userAgent,
			KID:          xacme.KeyID(strings.TrimSpace(acct.AccountURL)),
		}
		if strings.TrimSpace(acct.AccountURL) != "" {
			return client, acct.AccountURL, nil
		}
		regURL, regErr := m.registerAccount(ctx, client, email)
		if regErr != nil {
			return nil, "", regErr
		}
		saved, saveErr := m.store.UpsertACMEAccount(ctx, &store.ACMEAccount{
			Provider:      provider,
			Email:         email,
			AccountURL:    regURL,
			AccountKeyEnc: acct.AccountKeyEnc,
		})
		if saveErr != nil {
			return nil, "", fmt.Errorf("acme: persist registered account: %w", saveErr)
		}
		client.KID = xacme.KeyID(saved.AccountURL)
		return client, saved.AccountURL, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, "", fmt.Errorf("acme: load account: %w", err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", fmt.Errorf("acme: generate account key: %w", err)
	}
	encKey, err := m.encryptAccountKey(key)
	if err != nil {
		return nil, "", err
	}

	client := &xacme.Client{
		Key:          key,
		DirectoryURL: dirURL,
		HTTPClient:   m.httpClient,
		UserAgent:    m.userAgent,
	}
	regURL, err := m.registerAccount(ctx, client, email)
	if err != nil {
		return nil, "", err
	}
	saved, err := m.store.UpsertACMEAccount(ctx, &store.ACMEAccount{
		Provider:      provider,
		Email:         email,
		AccountURL:    regURL,
		AccountKeyEnc: encKey,
	})
	if err != nil {
		return nil, "", fmt.Errorf("acme: save account: %w", err)
	}
	client.KID = xacme.KeyID(saved.AccountURL)
	return client, saved.AccountURL, nil
}

func (m *Manager) registerAccount(ctx context.Context, client *xacme.Client, email string) (string, error) {
	acctReq := &xacme.Account{}
	if email != "" {
		acctReq.Contact = []string{"mailto:" + email}
	}
	registered, err := client.Register(ctx, acctReq, xacme.AcceptTOS)
	if err != nil {
		if errors.Is(err, xacme.ErrAccountAlreadyExists) {
			existing, getErr := client.GetReg(ctx, "")
			if getErr == nil && existing != nil && strings.TrimSpace(existing.URI) != "" {
				return existing.URI, nil
			}
		}
		return "", formatACMEError("register account", err)
	}
	if registered == nil || strings.TrimSpace(registered.URI) == "" {
		return "", errors.New("acme: registration succeeded without account URI")
	}
	return registered.URI, nil
}

func (m *Manager) encryptAccountKey(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("acme: marshal account key: %w", err)
	}
	defer crypto.SecureZero(der)

	enc, err := m.box.EncryptWithAAD(der, []byte(acmeAccountKeyAAD))
	if err != nil {
		return nil, fmt.Errorf("acme: encrypt account key: %w", err)
	}
	return enc, nil
}

func (m *Manager) decryptAccountKey(enc []byte) (*ecdsa.PrivateKey, error) {
	der, err := m.box.DecryptWithAAD(enc, []byte(acmeAccountKeyAAD))
	if err != nil {
		return nil, fmt.Errorf("acme: decrypt account key: %w", err)
	}
	defer crypto.SecureZero(der)

	key, err := x509.ParseECPrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("acme: parse account key: %w", err)
	}
	return key, nil
}

func (m *Manager) finalizeOrder(
	ctx context.Context,
	client *xacme.Client,
	order *xacme.Order,
	domain, acctURL string,
) (*IssuedCert, error) {
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("acme: generate leaf key: %w", err)
	}
	csrTmpl := &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: domain},
		DNSNames: []string{domain},
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, csrTmpl, leafKey)
	if err != nil {
		return nil, fmt.Errorf("acme: create CSR: %w", err)
	}

	derChain, _, err := client.CreateCertFromOrder(ctx, order, csrDER, true)
	if err != nil {
		return nil, formatACMEError("finalize certificate", err)
	}
	if len(derChain) == 0 {
		return nil, errors.New("acme: CA returned empty certificate chain")
	}

	leaf, err := x509.ParseCertificate(derChain[0])
	if err != nil {
		return nil, fmt.Errorf("acme: parse issued leaf certificate: %w", err)
	}

	var certBuf bytes.Buffer
	for _, der := range derChain {
		if err := pem.Encode(&certBuf, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
			return nil, fmt.Errorf("acme: encode cert PEM: %w", err)
		}
	}

	keyPEM, err := marshalECKeyPEM(leafKey)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(leaf.Raw)
	issuer := strings.TrimSpace(leaf.Issuer.CommonName)
	if issuer == "" {
		issuer = strings.TrimSpace(leaf.Issuer.String())
	}

	return &IssuedCert{
		CertPEM:     certBuf.String(),
		KeyPEM:      keyPEM,
		NotAfter:    leaf.NotAfter.UTC(),
		Issuer:      issuer,
		Fingerprint: hex.EncodeToString(sum[:]),
		AccountURL:  acctURL,
	}, nil
}

func marshalECKeyPEM(key *ecdsa.PrivateKey) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", fmt.Errorf("acme: marshal private key: %w", err)
	}
	defer crypto.SecureZero(der)

	var buf bytes.Buffer
	if err := pem.Encode(&buf, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		return "", fmt.Errorf("acme: encode private key PEM: %w", err)
	}
	return buf.String(), nil
}

func formatACMEError(step string, err error) error {
	if err == nil {
		return nil
	}
	var acmeErr *xacme.Error
	if errors.As(err, &acmeErr) {
		detail := sanitizeACMEText(acmeErr.Detail)
		if detail == "" {
			detail = sanitizeACMEText(acmeErr.Error())
		}
		return fmt.Errorf("acme %s: status %d: %s", step, acmeErr.StatusCode, detail)
	}
	return fmt.Errorf("acme %s: %s", step, sanitizeACMEText(err.Error()))
}

func sanitizeACMEText(raw string) string {
	trimmed := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r < 0x20 {
			return ' '
		}
		return r
	}, raw)
	trimmed = strings.TrimSpace(trimmed)
	if len(trimmed) > 300 {
		return trimmed[:300]
	}
	return trimmed
}
