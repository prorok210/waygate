package certs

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
	ErrInvalidConfig = errors.New("certs: invalid configuration")
	// ErrDNSPropagationTimeout indicates a DNS-01 TXT challenge record did not appear in DNS before timeout.
	ErrDNSPropagationTimeout = errors.New("certs: dns-01 TXT propagation timed out")
)

// AccountStore persists ACME account URLs and encrypted account private keys.
type AccountStore interface {
	GetACMEAccount(ctx context.Context, provider, email string) (*store.ACMEAccount, error)
	UpsertACMEAccount(ctx context.Context, acct *store.ACMEAccount) (*store.ACMEAccount, error)
}

// Issuer issues and renews X.509 certificates over ACME.
type Issuer interface {
	Issue(ctx context.Context, req IssueRequest) (*IssuedCert, error)
}

// ALPNChallengeInstaller pushes an ephemeral TLS-ALPN-01 cert/key pair to a node agent.
type ALPNChallengeInstaller func(ctx context.Context, domain, certPEM, keyPEM string, ttlSec int) error

// ALPNChallengeRemover clears any active ephemeral TLS-ALPN-01 challenge cert for domain.
type ALPNChallengeRemover func(ctx context.Context, domain string) error

// DNSWaitFunc waits or polls for DNS TXT propagation prior to challenging ACME validation.
type DNSWaitFunc func(ctx context.Context, fqdn, digest string) error

// DNSLookupTXTFunc resolves DNS TXT records for fqdn during DNS-01 propagation checks.
type DNSLookupTXTFunc func(ctx context.Context, fqdn string) ([]string, error)

// DNSPropagationChecker checks directly whether fqdn serves expectedDigest on authoritative DNS.
type DNSPropagationChecker interface {
	CheckTXTPropagation(ctx context.Context, fqdn, expectedDigest string) (propagated bool, reachable bool, err error)
}

// Config configures the centralized ACME Manager.
type Config struct {
	Store                  AccountStore
	Box                    *crypto.Box
	DirectoryURL           string // optional explicit directory override (e.g. local test ACME server)
	HTTPClient             *http.Client
	DNSPropagationWait     time.Duration         // post-appearance settle pause (or fixed wait when TXT polling is disabled in local tests)
	DNSPropagationTimeout  time.Duration         // max time to poll DNS for TXT record propagation before failing
	DNSPropagationInterval time.Duration         // polling interval between DNS TXT lookups
	DNSChecker             DNSPropagationChecker // optional authoritative NS propagation checker (defaults to AuthoritativeDNS01Resolver in production)
	DNSLookupTXT           DNSLookupTXTFunc      // optional injectable TXT lookup function for tests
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

// IssuedCert contains the issued TLS certificate chain, private key PEM bytes, and metadata.
// Callers should invoke ZeroKey() once KeyPEM has been encrypted or copied.
type IssuedCert struct {
	CertPEM     string
	KeyPEM      []byte
	NotAfter    time.Time
	Issuer      string
	Fingerprint string
	AccountURL  string
}

// ZeroKey overwrites the in-memory plaintext private key PEM bytes with zeros.
func (c *IssuedCert) ZeroKey() {
	if c == nil || len(c.KeyPEM) == 0 {
		return
	}
	crypto.SecureZero(c.KeyPEM)
	c.KeyPEM = nil
}

type accountLockEntry struct {
	mu   sync.Mutex
	refs int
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
	dnsLookupTimeout    time.Duration
	dnsChecker          DNSPropagationChecker
	dnsLookupTXT        DNSLookupTXTFunc
	dnsWaitHook         DNSWaitFunc
	challengeTTLSec     int
	userAgent           string
	clock               func() time.Time

	acctLocksMu sync.Mutex
	acctLocks   map[string]*accountLockEntry
}

type dnsPropConfig struct {
	settleWait   time.Duration
	timeout      time.Duration
	interval     time.Duration
	fallbackWait time.Duration
	checker      DNSPropagationChecker
	lookupTXT    DNSLookupTXTFunc
}

func normalizeDNSPropagationConfig(cfg Config) dnsPropConfig {
	dirURL := strings.TrimSpace(cfg.DirectoryURL)
	checker := cfg.DNSChecker
	lookup := cfg.DNSLookupTXT
	if checker == nil && lookup == nil && cfg.DNSWaitHook == nil && dirURL == "" {
		checker = NewAuthoritativeDNS01Resolver()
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
		checker:      checker,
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
	if ttl <= 0 || ttl > DefaultChallengeTTLSec {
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
		dnsLookupTimeout:    defaultDNSLookupTimeout,
		dnsChecker:          dnsCfg.checker,
		dnsLookupTXT:        dnsCfg.lookupTXT,
		dnsWaitHook:         cfg.DNSWaitHook,
		challengeTTLSec:     ttl,
		userAgent:           ua,
		clock:               clock,
		acctLocks:           make(map[string]*accountLockEntry),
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

func (m *Manager) lockAccount(key string) func() {
	m.acctLocksMu.Lock()
	entry, ok := m.acctLocks[key]
	if !ok {
		entry = &accountLockEntry{}
		m.acctLocks[key] = entry
	}
	entry.refs++
	m.acctLocksMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		m.acctLocksMu.Lock()
		entry.refs--
		if entry.refs <= 0 && m.acctLocks[key] == entry {
			delete(m.acctLocks, key)
		}
		m.acctLocksMu.Unlock()
	}
}

type sealedACMEAccountStore interface {
	UpsertACMEAccountWithSeal(ctx context.Context, acct *store.ACMEAccount, sealKey func(accountID int64) ([]byte, error)) (*store.ACMEAccount, error)
}

func (m *Manager) buildClientForAccount(acct *store.ACMEAccount, dirURL string) (*xacme.Client, string, error) {
	key, err := m.decryptAccountKey(acct.ID, acct.AccountKeyEnc)
	if err != nil {
		return nil, "", err
	}
	acctURL := strings.TrimSpace(acct.AccountURL)
	client := &xacme.Client{
		Key:          key,
		DirectoryURL: dirURL,
		HTTPClient:   m.httpClient,
		UserAgent:    m.userAgent,
		KID:          xacme.KeyID(acctURL),
	}
	return client, acctURL, nil
}

func (m *Manager) ensureAccountClient(
	ctx context.Context,
	provider, email, dirURL string,
) (*xacme.Client, string, error) {
	// Fast path: already-registered account requires no registration lock.
	if acct, err := m.store.GetACMEAccount(ctx, provider, email); err == nil && strings.TrimSpace(acct.AccountURL) != "" {
		return m.buildClientForAccount(acct, dirURL)
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, "", fmt.Errorf("acme: load account: %w", err)
	}

	// Slow path: serialize registration per (provider, email) so distinct accounts never block each other.
	unlock := m.lockAccount(provider + "|" + email)
	defer unlock()

	acct, err := m.store.GetACMEAccount(ctx, provider, email)
	if err == nil {
		client, acctURL, buildErr := m.buildClientForAccount(acct, dirURL)
		if buildErr != nil {
			return nil, "", buildErr
		}
		if acctURL != "" {
			return client, acctURL, nil
		}
		ecKey, _ := client.Key.(*ecdsa.PrivateKey)
		return m.registerAndPersistAccount(ctx, client, provider, email, ecKey, acct.AccountKeyEnc)
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, "", fmt.Errorf("acme: load account: %w", err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", fmt.Errorf("acme: generate account key: %w", err)
	}
	client := &xacme.Client{
		Key:          key,
		DirectoryURL: dirURL,
		HTTPClient:   m.httpClient,
		UserAgent:    m.userAgent,
	}
	return m.registerAndPersistAccount(ctx, client, provider, email, key, nil)
}

func (m *Manager) registerAndPersistAccount(
	ctx context.Context,
	client *xacme.Client,
	provider, email string,
	key *ecdsa.PrivateKey,
	legacyEncKey []byte,
) (*xacme.Client, string, error) {
	regURL, err := m.registerAccount(ctx, client, email)
	if err != nil {
		return nil, "", err
	}
	acct := &store.ACMEAccount{
		Provider:   provider,
		Email:      email,
		AccountURL: regURL,
	}
	var saved *store.ACMEAccount
	if sealedStore, ok := m.store.(sealedACMEAccountStore); ok && key != nil {
		saved, err = sealedStore.UpsertACMEAccountWithSeal(ctx, acct, func(accountID int64) ([]byte, error) {
			return m.encryptAccountKeyForRow(accountID, key)
		})
	} else {
		encKey := legacyEncKey
		if len(encKey) == 0 && key != nil {
			encKey, err = m.encryptAccountKey(key)
			if err != nil {
				return nil, "", err
			}
		}
		acct.AccountKeyEnc = encKey
		saved, err = m.store.UpsertACMEAccount(ctx, acct)
	}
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

func (m *Manager) encryptAccountKeyForRow(accountID int64, key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("acme: marshal account key: %w", err)
	}
	defer crypto.SecureZero(der)

	enc, err := m.box.EncryptBytesV2(der, store.AADACMEAccountKey(accountID))
	if err != nil {
		return nil, fmt.Errorf("acme: encrypt account key: %w", err)
	}
	return enc, nil
}

func (m *Manager) decryptAccountKey(accountID int64, enc []byte) (*ecdsa.PrivateKey, error) {
	var (
		der []byte
		err error
	)
	if accountID > 0 {
		der, err = m.box.DecryptBytesV2(enc, store.AADACMEAccountKey(accountID), acmeAccountKeyAAD)
	} else {
		der, err = m.box.DecryptWithAAD(enc, []byte(acmeAccountKeyAAD))
	}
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

func marshalECKeyPEM(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("acme: marshal private key: %w", err)
	}
	defer crypto.SecureZero(der)

	var buf bytes.Buffer
	if err := pem.Encode(&buf, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		return nil, fmt.Errorf("acme: encode private key PEM: %w", err)
	}
	return buf.Bytes(), nil
}

func formatACMEError(step string, err error) error {
	if err == nil {
		return nil
	}
	var acmeErr *xacme.Error
	if errors.As(err, &acmeErr) {
		detail := SanitizeText(acmeErr.Detail, 300)
		if detail == "" {
			detail = SanitizeText(acmeErr.Error(), 300)
		}
		return fmt.Errorf("acme %s: status %d: %s", step, acmeErr.StatusCode, detail)
	}
	return fmt.Errorf("acme %s: %s", step, SanitizeText(err.Error(), 300))
}
