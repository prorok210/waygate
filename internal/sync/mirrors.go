package sync

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

const (
	mirrorKeyAAD              = certs.MirrorKeyAAD
	defaultMirrorCheckEvery   = 30 * time.Second
	defaultMirrorProbeTimeout = 8 * time.Second
	defaultSubPrefix          = "sub"
)

// ErrMirrorPostDeleteCleanup indicates the mirror row was permanently deleted from
// PostgreSQL, while one or more post-delete cleanup steps (node core resync, agent
// reconcile, or Auto-DNS deletion) failed.
var ErrMirrorPostDeleteCleanup = errors.New("sync: mirror deleted with post-delete cleanup warnings")

// MirrorPostDeleteError wraps post-delete cleanup failures that occurred after the
// mirror row was already removed from PostgreSQL.
type MirrorPostDeleteError struct {
	Err error
}

// Error returns the joined post-delete cleanup error text.
func (e *MirrorPostDeleteError) Error() string {
	if e == nil || e.Err == nil {
		return ErrMirrorPostDeleteCleanup.Error()
	}
	return e.Err.Error()
}

// Unwrap exposes both ErrMirrorPostDeleteCleanup and the underlying joined errors.
func (e *MirrorPostDeleteError) Unwrap() []error {
	if e == nil || e.Err == nil {
		return []error{ErrMirrorPostDeleteCleanup}
	}
	return []error{ErrMirrorPostDeleteCleanup, e.Err}
}

// MirrorManagerConfig configures MirrorManager.
type MirrorManagerConfig struct {
	Store                     *store.Store
	Box                       *crypto.Box
	Clients                   AgentClientFactory
	Registry                  *core.Registry
	Providers                 MirrorProviderResolver
	ACME                      ACMEIssuer
	HasTunnelSession          func(nodeID int64) bool
	SubPrefixFunc             func() string
	OnEffectiveMirrorsChanged func(urls []string)
	OnMirrorsUpdated          func()
	SyncNodeCore              func(ctx context.Context, nodeID int64) error
	HAProxyMirrorPort         int
	CheckInterval             time.Duration
	RenewCheckInterval        time.Duration
	ProbeTimeout              time.Duration
	RenewBefore               time.Duration
	RenewBackoffMin           time.Duration
	RenewBackoffMax           time.Duration
	ACMEIssueTimeout          time.Duration
	AllowPrivateHealthcheck   bool
	ResolveIPs                func(ctx context.Context, host string) ([]netip.Addr, error)
	ProbeDialFn               func(ctx context.Context, network, addr string) (net.Conn, error)
	SystemRoots               *x509.CertPool
	Clock                     func() time.Time
	Logger                    *slog.Logger
}

// MirrorPreflightInput requests pre-flight readiness checks for a mirror configuration.
type MirrorPreflightInput struct {
	NodeID          int64
	Domain          string
	ListenMode      string
	ListenPort      int
	TLSMode         string
	ExcludeMirrorID int64
	CertPEM         string
	KeyPEM          string
	DNSProviderID   *int64
	DNSZoneID       string
	DNSZoneName     string
	AutoDNS         bool
}

// MirrorPreflightResult reports readiness details returned by POST /api/v1/mirrors/preflight.
type MirrorPreflightResult struct {
	OK                    bool                  `json:"ok"`
	NodeOnline            bool                  `json:"node_online"`
	NodeCoreType          string                `json:"node_core_type,omitempty"`
	ExitSNIMux            *bool                 `json:"exit_sni_mux,omitempty"`
	MirrorSupported       bool                  `json:"mirror_supported"`
	CanBindPrivilegedPort bool                  `json:"can_bind_privileged_port"`
	ResolvedIPs           []string              `json:"resolved_ips"`
	PortConflict          bool                  `json:"port_conflict"`
	Errors                []string              `json:"errors"`
	Warnings              []string              `json:"warnings"`
	Hints                 []MirrorPreflightHint `json:"hints,omitempty"`
}

// CreateMirrorInput defines fields for creating a managed subscription mirror.
type CreateMirrorInput struct {
	NodeID        int64
	Domain        string
	ListenMode    string
	ListenPort    int
	TLSMode       string
	CertPEM       string
	KeyPEM        string
	ACMEProvider  string
	ACMEEmail     string
	DNSProviderID *int64
	DNSZoneID     string
	DNSZoneName   string
	AutoDNS       bool
	DNSProxied    bool
	Enabled       *bool
}

// UpdateMirrorInput defines partial update fields for an existing managed mirror.
type UpdateMirrorInput struct {
	NodeID           *int64
	Domain           *string
	ListenMode       *string
	ListenPort       *int
	TLSMode          *string
	CertPEM          *string
	KeyPEM           *string
	ACMEProvider     *string
	ACMEEmail        *string
	DNSProviderID    *int64
	DNSZoneID        *string
	DNSZoneName      *string
	ClearDNSProvider bool
	AutoDNS          *bool
	DNSProxied       *bool
	Enabled          *bool
}

// MirrorManager orchestrates database CRUD, agent config synchronization over reverse tunnels,
// automated ACME DNS-01/TLS-ALPN-01 issuance and renewal, auto-DNS provisioning,
// periodic HTTPS healthchecks with hysteresis failover, and dynamic subscription mirror feeds.
type MirrorManager struct {
	store                   *store.Store
	box                     *crypto.Box
	clients                 AgentClientFactory
	registry                *core.Registry
	providers               MirrorProviderResolver
	acme                    ACMEIssuer
	hasTunnelSession        func(nodeID int64) bool
	subPrefixFn             func() string
	onEffectiveChanged      func(urls []string)
	onUpdated               func()
	syncNodeCore            func(ctx context.Context, nodeID int64) error
	haproxyMirrorPort       int
	checkInterval           time.Duration
	renewCheckInterval      time.Duration
	probeTimeout            time.Duration
	renewBefore             time.Duration
	acmeIssueTimeout        time.Duration
	allowPrivateHealthcheck bool
	resolveIPs              func(ctx context.Context, host string) ([]netip.Addr, error)
	probeDialFn             func(ctx context.Context, network, addr string) (net.Conn, error)
	systemRoots             *x509.CertPool
	clock                   func() time.Time
	logger                  *slog.Logger

	nodeLocks    *certs.KeyedLocker
	renewBackoff *certs.BackoffTracker

	provMu    sync.Mutex
	provSlots map[int64]*mirrorProvisionSlot
	provJobs  map[int64]*mirrorJobState

	cacheEpoch      atomic.Uint64
	cacheFlushSeq   atomic.Uint64
	cacheFlushMu    sync.Mutex
	cacheFlushNodes map[int64]uint64

	bgMu   sync.Mutex
	bgCtx  context.Context
	cancel context.CancelFunc
	closed bool
	wg     sync.WaitGroup
}

// NewMirrorManager validates cfg and constructs a MirrorManager.
func NewMirrorManager(cfg MirrorManagerConfig) (*MirrorManager, error) {
	if cfg.Store == nil || cfg.Box == nil || cfg.Clients == nil {
		return nil, fmt.Errorf("%w: store, key box, and agent clients are required", ErrInvalidConfig)
	}
	applyMirrorManagerDefaults(&cfg)
	bgCtx, cancel := context.WithCancel(context.Background())

	mgr := &MirrorManager{
		store:                   cfg.Store,
		box:                     cfg.Box,
		clients:                 cfg.Clients,
		registry:                cfg.Registry,
		providers:               cfg.Providers,
		acme:                    cfg.ACME,
		hasTunnelSession:        cfg.HasTunnelSession,
		subPrefixFn:             cfg.SubPrefixFunc,
		onEffectiveChanged:      cfg.OnEffectiveMirrorsChanged,
		onUpdated:               cfg.OnMirrorsUpdated,
		syncNodeCore:            cfg.SyncNodeCore,
		haproxyMirrorPort:       cfg.HAProxyMirrorPort,
		checkInterval:           cfg.CheckInterval,
		renewCheckInterval:      cfg.RenewCheckInterval,
		probeTimeout:            cfg.ProbeTimeout,
		renewBefore:             cfg.RenewBefore,
		acmeIssueTimeout:        cfg.ACMEIssueTimeout,
		allowPrivateHealthcheck: cfg.AllowPrivateHealthcheck,
		resolveIPs:              cfg.ResolveIPs,
		probeDialFn:             cfg.ProbeDialFn,
		systemRoots:             cfg.SystemRoots,
		clock:                   cfg.Clock,
		logger:                  cfg.Logger,
		nodeLocks:               certs.NewKeyedLocker(),
		renewBackoff:            certs.NewBackoffTracker(cfg.RenewBackoffMin, cfg.RenewBackoffMax),
		provSlots:               make(map[int64]*mirrorProvisionSlot),
		provJobs:                make(map[int64]*mirrorJobState),
		cacheFlushNodes:         make(map[int64]uint64),
		bgCtx:                   bgCtx,
		cancel:                  cancel,
	}
	mgr.cacheEpoch.Store(nextInitialMirrorCacheEpoch())
	return mgr, nil
}

var globalMirrorCacheEpochSeq atomic.Uint64

func nextInitialMirrorCacheEpoch() uint64 {
	now := uint64(max(int64(1), time.Now().UnixNano()))
	for {
		prev := globalMirrorCacheEpochSeq.Load()
		next := max(now, prev+1)
		if globalMirrorCacheEpochSeq.CompareAndSwap(prev, next) {
			return next
		}
	}
}

func applyMirrorManagerDefaults(cfg *MirrorManagerConfig) {
	cfg.CheckInterval = durationOrDefault(cfg.CheckInterval, defaultMirrorCheckEvery)
	cfg.RenewCheckInterval = durationOrDefault(cfg.RenewCheckInterval, defaultMirrorRenewCheckEvery)
	cfg.ProbeTimeout = durationOrDefault(cfg.ProbeTimeout, defaultMirrorProbeTimeout)
	cfg.RenewBefore = durationOrDefault(cfg.RenewBefore, defaultMirrorRenewBefore)
	cfg.RenewBackoffMin = durationOrDefault(cfg.RenewBackoffMin, defaultMirrorRenewMinBackoff)
	cfg.RenewBackoffMax = max(durationOrDefault(cfg.RenewBackoffMax, defaultMirrorRenewMaxBackoff), cfg.RenewBackoffMin)
	cfg.ACMEIssueTimeout = durationOrDefault(cfg.ACMEIssueTimeout, defaultMirrorACMEIssueTimeout)
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.SystemRoots == nil {
		if sysPool, err := x509.SystemCertPool(); err == nil {
			cfg.SystemRoots = sysPool
		}
	}
}

func durationOrDefault(v, fallback time.Duration) time.Duration {
	if v <= 0 {
		return fallback
	}
	return v
}

// Close cancels background provisioning and tunnel-sync tasks and waits for completion.
func (m *MirrorManager) Close() {
	if m == nil {
		return
	}
	m.bgMu.Lock()
	m.closed = true
	cancel := m.cancel
	m.bgMu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wg.Wait()
}

// RunHealthLoop periodically checks all enabled mirrors and reconciles status/failover until ctx is canceled.
// ACME certificate renewal runs in the separate RunRenewalLoop worker so slow ACME calls never block health checks.
func (m *MirrorManager) RunHealthLoop(ctx context.Context) {
	ticker := time.NewTicker(m.checkInterval)
	defer ticker.Stop()

	m.notifyEffectiveMirrors(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.runHealthPass(ctx)
		}
	}
}

// RefreshEffectiveMirrors recomputes the active mirror URL list and publishes it via OnEffectiveMirrorsChanged.
func (m *MirrorManager) RefreshEffectiveMirrors(ctx context.Context) {
	if m == nil {
		return
	}
	m.notifyEffectiveMirrors(ctx)
}

// EffectiveMirrorURLs returns canonical HTTPS origins for enabled mirrors on enabled reverse nodes
// that are active or within the transient degraded hysteresis window (active mirrors listed first).
func (m *MirrorManager) EffectiveMirrorURLs(ctx context.Context) ([]string, error) {
	enabled := true
	mirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{
		Enabled: &enabled,
	})
	if err != nil {
		return nil, err
	}
	activeOrigins := make([]string, 0, len(mirrors))
	degradedOrigins := make([]string, 0)
	seen := make(map[string]struct{}, len(mirrors))
	for _, mir := range mirrors {
		if !mir.NodeEnabled || mir.NodeConnectionMode != store.NodeConnectionModeReverse {
			continue
		}
		if mir.Status != store.MirrorStatusActive && mir.Status != store.MirrorStatusDegraded {
			continue
		}
		origin := MirrorOriginURL(mir.Domain, mir.ListenPort)
		if _, dup := seen[origin]; dup {
			continue
		}
		seen[origin] = struct{}{}
		if mir.Status == store.MirrorStatusActive {
			activeOrigins = append(activeOrigins, origin)
		} else {
			degradedOrigins = append(degradedOrigins, origin)
		}
	}
	urls := make([]string, 0, len(activeOrigins)+len(degradedOrigins))
	urls = append(urls, activeOrigins...)
	urls = append(urls, degradedOrigins...)
	if len(urls) > store.MaxSubscriptionMirrors {
		urls = urls[:store.MaxSubscriptionMirrors]
	}
	return urls, nil
}

// ListMirrors lists managed mirrors filtered optionally by node_id and status.
func (m *MirrorManager) ListMirrors(ctx context.Context, filter store.MirrorFilter) ([]store.SubscriptionMirror, error) {
	return m.store.ListMirrors(ctx, filter)
}

// GetMirror retrieves a single managed mirror by ID.
func (m *MirrorManager) GetMirror(ctx context.Context, id int64) (*store.SubscriptionMirror, error) {
	return m.store.GetMirror(ctx, id)
}

// PreflightMirror checks domain/cert validity, DB port collisions, DNS resolution, and agent capabilities.
func (m *MirrorManager) PreflightMirror(ctx context.Context, in MirrorPreflightInput) (*MirrorPreflightResult, error) {
	res := &MirrorPreflightResult{
		ResolvedIPs: []string{},
		Errors:      []string{},
		Warnings:    []string{},
	}
	domain, listenMode, port, err := m.validatePreflightBasics(in, res)
	if err == nil {
		m.checkPreflightDNS(ctx, domain, in.AutoDNS, res)
	}

	node, nerr := m.store.GetNodeByID(ctx, in.NodeID)
	if nerr != nil {
		if errors.Is(nerr, store.ErrNotFound) {
			res.Errors = append(res.Errors, "target node does not exist")
		} else {
			return nil, nerr
		}
	} else {
		m.checkPreflightNodeAndPort(ctx, *node, in.ExcludeMirrorID, domain, listenMode, port, res)
		if _, tm, _, merr := validateMirrorListenAndTLSMode(in.ListenMode, in.TLSMode, in.ListenPort); merr == nil {
			if _, derr := m.validateMirrorDNSOptions(ctx, node, tm, in.DNSProviderID, in.AutoDNS); derr != nil {
				res.Errors = append(res.Errors, derr.Error())
			}
			if IsACMETLSMode(tm) && m.acme == nil {
				res.Errors = append(res.Errors, "ACME certificate automation is not configured on control plane")
			}
		}
	}

	needsPriv := needsAgentPrivilegedBind(listenMode, port)
	res.OK = len(res.Errors) == 0 && res.NodeOnline && res.MirrorSupported && (!needsPriv || res.CanBindPrivilegedPort)
	return res, nil
}

func (m *MirrorManager) validatePreflightBasics(in MirrorPreflightInput, res *MirrorPreflightResult) (string, string, int, error) {
	domain, derr := validateMirrorDomain(in.Domain)
	if derr != nil {
		res.Errors = append(res.Errors, derr.Error())
	}
	if _, _, zerr := validateMirrorZoneBinding(domain, in.DNSZoneID, in.DNSZoneName); zerr != nil {
		res.Errors = append(res.Errors, zerr.Error())
	}
	listenMode, _, port, merr := validateMirrorListenAndTLSMode(in.ListenMode, in.TLSMode, in.ListenPort)
	if merr != nil {
		res.Errors = append(res.Errors, merr.Error())
	}
	if strings.TrimSpace(in.CertPEM) != "" || strings.TrimSpace(in.KeyPEM) != "" {
		checkDomain := domain
		if checkDomain == "" {
			checkDomain = normalizeMirrorDomainInput(in.Domain)
		}
		if _, cerr := validateMirrorCertAndKey(checkDomain, in.CertPEM, in.KeyPEM, m.clock()); cerr != nil {
			res.Errors = append(res.Errors, cerr.Error())
		}
	}
	if derr != nil || merr != nil {
		return "", listenMode, port, ErrMirrorInvalid
	}
	return domain, listenMode, port, nil
}

func (m *MirrorManager) checkPreflightDNS(ctx context.Context, domain string, autoDNS bool, res *MirrorPreflightResult) {
	lookup := m.resolveIPs
	if lookup == nil {
		lookup = defaultLookupNetIPs
	}
	dnsCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	ips, err := lookup(dnsCtx, domain)
	if err != nil {
		if !autoDNS {
			res.Warnings = append(res.Warnings, "DNS lookup did not resolve yet: "+SanitizeReconcileText(err.Error()))
		}
		return
	}
	hasNonPublic := false
	for _, ip := range ips {
		unmapped := ip.Unmap()
		res.ResolvedIPs = append(res.ResolvedIPs, unmapped.String())
		if !isAllowedPublicCPDownloadIP(unmapped) {
			hasNonPublic = true
		}
	}
	if len(res.ResolvedIPs) == 0 {
		if !autoDNS {
			res.Warnings = append(res.Warnings, "DNS lookup returned no A/AAAA records")
		}
	} else if hasNonPublic && !m.allowPrivateHealthcheck {
		res.Warnings = append(res.Warnings, "domain resolves to non-public IP; public healthcheck requires a public IP or Cloudflare proxy")
	}
}

func (m *MirrorManager) checkPreflightNodeAndPort(
	ctx context.Context,
	node store.Node,
	excludeMirrorID int64,
	domain, listenMode string,
	port int,
	res *MirrorPreflightResult,
) {
	if node.ConnectionMode != store.NodeConnectionModeReverse {
		res.Errors = append(res.Errors, ErrMirrorNodeNotReverse.Error())
	}
	if !node.Enabled {
		res.Errors = append(res.Errors, "target node is disabled")
	}

	m.checkPreflightPortAndModeConflicts(ctx, node.ID, excludeMirrorID, domain, listenMode, port, res)

	client, err := m.clients.ClientForNode(node)
	if err != nil {
		res.Warnings = append(res.Warnings, "agent client unavailable: "+SanitizeReconcileText(err.Error()))
		m.applyPreflightNodeModeAndHints(ctx, node, domain, listenMode, port, res)
		return
	}
	hCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	health, err := client.Health(hCtx)
	if err != nil {
		res.Errors = append(res.Errors, "node reverse tunnel or agent health check failed: "+SanitizeReconcileText(err.Error()))
		m.applyPreflightNodeModeAndHints(ctx, node, domain, listenMode, port, res)
		return
	}
	res.NodeOnline = true
	res.MirrorSupported = health.MirrorSupported
	res.CanBindPrivilegedPort = health.CanBindPrivilegedPort
	if !health.MirrorSupported {
		res.Errors = append(res.Errors, "node agent does not report mirror listener support; upgrade waygate-agent")
	}
	m.applyPreflightNodeModeAndHints(ctx, node, domain, listenMode, port, res)
}

func (m *MirrorManager) CreateMirror(ctx context.Context, in CreateMirrorInput) (*store.SubscriptionMirror, error) {
	node, err := m.requireReverseNode(ctx, in.NodeID)
	if err != nil {
		return nil, err
	}
	domain, err := validateMirrorDomain(in.Domain)
	if err != nil {
		return nil, err
	}
	listenMode, tlsMode, listenPort, err := validateMirrorListenAndTLSMode(in.ListenMode, in.TLSMode, in.ListenPort)
	if err != nil {
		return nil, err
	}
	if err := m.validateMirrorNodeAndSiblings(ctx, *node, 0, domain, listenMode, listenPort); err != nil {
		return nil, err
	}
	dnsProviderKind, err := m.validateMirrorDNSOptions(ctx, node, tlsMode, in.DNSProviderID, in.AutoDNS)
	if err != nil {
		return nil, err
	}

	model, sealKey, err := m.prepareNewMirrorModel(node.ID, domain, listenMode, listenPort, tlsMode, dnsProviderKind, in)
	if err != nil {
		return nil, err
	}
	created, err := m.store.CreateMirrorWithSeal(ctx, model, sealKey)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil, fmt.Errorf("%w: %w", ErrMirrorConflict, err)
		}
		return nil, err
	}

	if spec, ok := m.planMirrorCreateProvision(*created); ok {
		slot, releaseSlot := m.acquireMirrorSlot(created.ID)
		slot.writeMu.Lock()
		if m.currentGeneration(created.ID) == 0 {
			m.scheduleMirrorProvision(created.ID, spec)
		}
		slot.writeMu.Unlock()
		releaseSlot()
	}
	m.notifyAll(ctx)
	return created, nil
}

func effectiveMirrorDNSProxied(proxied, autoDNS bool, tlsMode, dnsProviderKind string) bool {
	if !proxied || !autoDNS || tlsMode == store.MirrorTLSModeACMEALPN01 {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(dnsProviderKind), "cloudflare")
}

func (m *MirrorManager) prepareNewMirrorModel(
	nodeID int64,
	domain, listenMode string,
	listenPort int,
	tlsMode, dnsProviderKind string,
	in CreateMirrorInput,
) (*store.SubscriptionMirror, func(int64) ([]byte, error), error) {
	zoneID, zoneName, err := validateMirrorZoneBinding(domain, in.DNSZoneID, in.DNSZoneName)
	if err != nil {
		return nil, nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	status := store.MirrorStatusProvisioning
	if !enabled {
		status = store.MirrorStatusDisabled
	}

	model := &store.SubscriptionMirror{
		NodeID:          nodeID,
		Domain:          domain,
		ListenMode:      listenMode,
		ListenPort:      listenPort,
		TLSMode:         tlsMode,
		ACMEDNSProvider: dnsProviderKind,
		DNSProviderID:   in.DNSProviderID,
		DNSZoneID:       zoneID,
		DNSZoneName:     zoneName,
		AutoDNS:         in.AutoDNS,
		DNSProxied:      effectiveMirrorDNSProxied(in.DNSProxied, in.AutoDNS, tlsMode, dnsProviderKind),
		Enabled:         enabled,
		Status:          status,
	}

	if tlsMode == store.MirrorTLSModeCustomPEM {
		certInfo, err := validateMirrorCertAndKey(domain, in.CertPEM, in.KeyPEM, m.clock())
		if err != nil {
			return nil, nil, err
		}
		if m.box == nil {
			return nil, nil, fmt.Errorf("encrypt mirror key: %w", certs.ErrInvalidConfig)
		}
		keyBytes := []byte(in.KeyPEM)
		sealKey := func(mirrorID int64) ([]byte, error) {
			enc, sealErr := certs.SealPrivateKeyV2(m.box, keyBytes, store.AADMirrorKeyPEM(mirrorID))
			if sealErr != nil {
				return nil, fmt.Errorf("encrypt mirror key: %w", sealErr)
			}
			return enc, nil
		}
		model.CertPEM = certInfo.CertPEM
		model.CertNotAfter = &certInfo.NotAfter
		model.CertIssuer = certInfo.Issuer
		model.CertFingerprint = certInfo.Fingerprint
		return model, sealKey, nil
	}

	if m.acme == nil {
		return nil, nil, fmt.Errorf("%w: ACME manager is not configured", ErrMirrorInvalid)
	}
	acmeProvider := strings.ToLower(strings.TrimSpace(in.ACMEProvider))
	if acmeProvider == "" {
		acmeProvider = certs.ProviderLetsEncrypt
	}
	if _, err := certs.DirectoryURLForProvider(acmeProvider); err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrMirrorInvalid, err)
	}
	model.ACMEProvider = acmeProvider
	model.ACMEEmail = strings.ToLower(strings.TrimSpace(in.ACMEEmail))
	return model, nil, nil
}

// UpdateMirror updates mirror attributes/credentials, schedules asynchronous provisioning/reconciliation
// when required, cancels any superseded in-flight provisioning, and refreshes mirror feeds.
func (m *MirrorManager) UpdateMirror(ctx context.Context, id int64, in UpdateMirrorInput) (*store.SubscriptionMirror, error) {
	slot, releaseSlot := m.acquireMirrorSlot(id)
	defer releaseSlot()
	slot.writeMu.Lock()

	existing, err := m.store.GetMirror(ctx, id)
	if err != nil {
		slot.writeMu.Unlock()
		return nil, err
	}
	prev := *existing

	if err := m.applyMirrorPatch(ctx, existing, in); err != nil {
		slot.writeMu.Unlock()
		return nil, err
	}

	wasInFlight, inheritedAutoDNS, inheritedOldNodes := m.peekActiveMirrorJob(id)
	plan := m.planMirrorUpdate(prev, *existing, in, wasInFlight, inheritedAutoDNS, inheritedOldNodes)
	if plan.setProvision {
		existing.Status = store.MirrorStatusProvisioning
		existing.ConsecutiveFailures = 0
		existing.LastError = ""
		if plan.clearACMEErr {
			existing.ACMELastError = ""
		}
	}

	updated, err := m.store.UpdateMirror(ctx, existing)
	if err != nil {
		slot.writeMu.Unlock()
		if errors.Is(err, store.ErrConflict) {
			return nil, fmt.Errorf("%w: %w", ErrMirrorConflict, err)
		}
		return nil, err
	}

	if plan.needsAsync {
		m.scheduleMirrorProvision(updated.ID, plan.spec)
	} else {
		_, _ = m.supersedeMirrorJob(updated.ID)
	}
	slot.writeMu.Unlock()

	m.notifyAll(ctx)
	return updated, nil
}

func mirrorNeedsAutoDNSSync(prev, updated store.SubscriptionMirror, in UpdateMirrorInput) bool {
	if !updated.AutoDNS {
		return false
	}
	return !prev.AutoDNS ||
		prev.Domain != updated.Domain ||
		prev.DNSZoneID != updated.DNSZoneID ||
		prev.DNSProxied != updated.DNSProxied ||
		in.DNSProviderID != nil ||
		prev.NodeID != updated.NodeID
}

func mirrorNeedsACMEReissue(prev, updated store.SubscriptionMirror) bool {
	if !updated.Enabled || !IsACMETLSMode(updated.TLSMode) {
		return false
	}
	return strings.TrimSpace(updated.CertPEM) == "" ||
		len(updated.KeyPEMEnc) == 0 ||
		prev.Domain != updated.Domain ||
		prev.TLSMode != updated.TLSMode
}

func (m *MirrorManager) applyMirrorTargetAndMode(
	ctx context.Context,
	target *store.SubscriptionMirror,
	in UpdateMirrorInput,
) (*store.Node, error) {
	nodeID := target.NodeID
	if in.NodeID != nil {
		nodeID = *in.NodeID
	}
	node, err := m.requireReverseNode(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	target.NodeID = node.ID
	if in.Domain != nil {
		d, derr := validateMirrorDomain(*in.Domain)
		if derr != nil {
			return nil, derr
		}
		target.Domain = d
	}
	lm, tm, port := target.ListenMode, target.TLSMode, target.ListenPort
	if in.ListenMode != nil {
		lm = *in.ListenMode
	}
	if in.TLSMode != nil {
		tm = *in.TLSMode
	}
	if in.ListenPort != nil {
		port = *in.ListenPort
	}
	var verr error
	target.ListenMode, target.TLSMode, target.ListenPort, verr = validateMirrorListenAndTLSMode(lm, tm, port)
	if verr != nil {
		return nil, verr
	}
	if cerr := m.validateMirrorNodeAndSiblings(ctx, *node, target.ID, target.Domain, target.ListenMode, target.ListenPort); cerr != nil {
		return nil, cerr
	}
	return node, nil
}

func (m *MirrorManager) applyMirrorPatch(ctx context.Context, target *store.SubscriptionMirror, in UpdateMirrorInput) error {
	oldNodeID := target.NodeID
	oldDomain := target.Domain
	oldListenMode := target.ListenMode
	oldListenPort := target.ListenPort
	oldTLSMode := target.TLSMode

	node, err := m.applyMirrorTargetAndMode(ctx, target, in)
	if err != nil {
		return err
	}
	if err := applyMirrorDNSAndACMEPatch(target, in); err != nil {
		return err
	}

	dnsKind, err := m.validateMirrorDNSOptions(ctx, node, target.TLSMode, target.DNSProviderID, target.AutoDNS)
	if err != nil {
		return err
	}
	target.ACMEDNSProvider = dnsKind
	target.DNSZoneID, target.DNSZoneName, err = validateMirrorZoneBinding(target.Domain, target.DNSZoneID, target.DNSZoneName)
	if err != nil {
		return err
	}
	target.DNSProxied = effectiveMirrorDNSProxied(target.DNSProxied, target.AutoDNS, target.TLSMode, dnsKind)

	if err := m.patchMirrorCertAndKey(target, in, oldDomain, oldTLSMode); err != nil {
		return err
	}
	if in.Enabled != nil {
		applyMirrorEnabledPatch(target, *in.Enabled)
	}
	if target.Enabled &&
		(oldNodeID != target.NodeID || oldDomain != target.Domain || oldListenMode != target.ListenMode || oldListenPort != target.ListenPort) {
		target.Status = store.MirrorStatusProvisioning
		target.ConsecutiveFailures = 0
		target.LastError = ""
	}
	return nil
}

func applyMirrorEnabledPatch(target *store.SubscriptionMirror, enabled bool) {
	target.Enabled = enabled
	if !enabled {
		target.Status = store.MirrorStatusDisabled
		target.ConsecutiveFailures = 0
		target.LastError = ""
		return
	}
	if target.Status == store.MirrorStatusDisabled {
		target.Status = store.MirrorStatusProvisioning
		target.ConsecutiveFailures = 0
		target.LastError = ""
	}
}

func applyMirrorDNSAndACMEPatch(target *store.SubscriptionMirror, in UpdateMirrorInput) error {
	if in.ClearDNSProvider {
		target.DNSProviderID = nil
		target.DNSZoneID = ""
		target.DNSZoneName = ""
	} else if in.DNSProviderID != nil {
		idCopy := *in.DNSProviderID
		target.DNSProviderID = &idCopy
	}
	if in.DNSZoneID != nil {
		target.DNSZoneID = strings.TrimSpace(*in.DNSZoneID)
	}
	if in.DNSZoneName != nil {
		target.DNSZoneName = strings.TrimSpace(*in.DNSZoneName)
	}
	if in.AutoDNS != nil {
		target.AutoDNS = *in.AutoDNS
	}
	if in.DNSProxied != nil {
		target.DNSProxied = *in.DNSProxied
	}
	if in.ACMEProvider != nil {
		ap := strings.ToLower(strings.TrimSpace(*in.ACMEProvider))
		if ap == "" {
			ap = certs.ProviderLetsEncrypt
		}
		if _, err := certs.DirectoryURLForProvider(ap); err != nil {
			return fmt.Errorf("%w: %w", ErrMirrorInvalid, err)
		}
		target.ACMEProvider = ap
	}
	if in.ACMEEmail != nil {
		target.ACMEEmail = strings.ToLower(strings.TrimSpace(*in.ACMEEmail))
	}
	return nil
}

func (m *MirrorManager) patchMirrorCertAndKey(
	target *store.SubscriptionMirror,
	in UpdateMirrorInput,
	oldDomain, oldTLSMode string,
) error {
	hasCert := in.CertPEM != nil && strings.TrimSpace(*in.CertPEM) != ""
	hasKey := in.KeyPEM != nil && strings.TrimSpace(*in.KeyPEM) != ""
	if hasCert != hasKey {
		return fmt.Errorf("%w: cert_pem and key_pem must both be provided when replacing TLS certificate", ErrMirrorInvalid)
	}
	if !hasCert {
		return m.preserveExistingMirrorCert(target, oldDomain, oldTLSMode)
	}

	certInfo, err := validateMirrorCertAndKey(target.Domain, *in.CertPEM, *in.KeyPEM, m.clock())
	if err != nil {
		return err
	}
	encKey, err := certs.SealPrivateKeyV2(m.box, []byte(*in.KeyPEM), store.AADMirrorKeyPEM(target.ID))
	if err != nil {
		return fmt.Errorf("encrypt mirror key: %w", err)
	}
	target.CertPEM = certInfo.CertPEM
	target.KeyPEMEnc = encKey
	target.CertNotAfter = &certInfo.NotAfter
	target.CertIssuer = certInfo.Issuer
	target.CertFingerprint = certInfo.Fingerprint
	return nil
}

func (m *MirrorManager) preserveExistingMirrorCert(
	target *store.SubscriptionMirror,
	oldDomain, oldTLSMode string,
) error {
	if IsACMETLSMode(target.TLSMode) {
		if m.acme == nil {
			return fmt.Errorf("%w: ACME manager is not configured", ErrMirrorInvalid)
		}
		if target.ACMEProvider == "" {
			target.ACMEProvider = certs.ProviderLetsEncrypt
		}
		if oldDomain != target.Domain || oldTLSMode != target.TLSMode {
			target.CertPEM = ""
			target.KeyPEMEnc = nil
			target.CertNotAfter = nil
			target.CertIssuer = ""
			target.CertFingerprint = ""
			target.ACMELastError = ""
		}
		return nil
	}
	if target.CertPEM == "" {
		return fmt.Errorf("%w: cert_pem and key_pem are required for custom_pem mode", ErrMirrorInvalid)
	}
	plainKey, derr := m.box.DecryptBytesV2(target.KeyPEMEnc, store.AADMirrorKeyPEM(target.ID), mirrorKeyAAD)
	if derr != nil {
		return fmt.Errorf("decrypt existing mirror key: %w", derr)
	}
	defer crypto.SecureZero(plainKey)
	if _, verr := validateMirrorCertAndKey(target.Domain, target.CertPEM, string(plainKey), m.clock()); verr != nil {
		return verr
	}
	return nil
}

// DeleteMirror cancels any in-flight provisioning for id, deletes the mirror row from PostgreSQL
// first, cleans up in-memory provisioning/backoff state, notifies mirror feeds, resyncs/reconciles
// the node, optionally cleans up Auto-DNS A/AAAA records last, and returns any joined post-delete errors.
func (m *MirrorManager) DeleteMirror(ctx context.Context, id int64, cleanupDNS bool) error {
	slot, releaseSlot := m.acquireMirrorSlot(id)
	defer releaseSlot()

	slot.writeMu.Lock()
	if _, err := m.store.GetMirror(ctx, id); err != nil {
		slot.writeMu.Unlock()
		return err
	}
	_, prevDone := m.supersedeMirrorJob(id)
	slot.writeMu.Unlock()

	if prevDone != nil {
		select {
		case <-prevDone:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	slot.execMu.Lock()
	defer slot.execMu.Unlock()

	existing, err := m.store.GetMirror(ctx, id)
	if err != nil {
		return err
	}

	slot.writeMu.Lock()
	_, _ = m.supersedeMirrorJob(id)
	err = m.store.DeleteMirror(ctx, id)
	slot.writeMu.Unlock()
	if err != nil {
		return err
	}
	m.cleanupDeletedMirrorState(id, slot)
	m.notifyAll(ctx)

	var postErrs []error
	if existing.ListenMode == store.MirrorListenModeHAProxySNI && m.syncNodeCore != nil {
		if syncErr := m.syncNodeCore(ctx, existing.NodeID); syncErr != nil {
			m.logger.Warn("sync node core after mirror delete failed",
				"mirror_id", id,
				"node_id", existing.NodeID,
				"err", SanitizeReconcileText(syncErr.Error()),
			)
			postErrs = append(postErrs, fmt.Errorf("sync node core after mirror delete: %w", syncErr))
		}
	}
	if recErr := m.ReconcileNode(ctx, existing.NodeID); recErr != nil {
		m.logger.Warn("reconcile node after mirror delete failed",
			"mirror_id", id,
			"node_id", existing.NodeID,
			"err", SanitizeReconcileText(recErr.Error()),
		)
		postErrs = append(postErrs, fmt.Errorf("reconcile node after mirror delete: %w", recErr))
	}
	if cleanupDNS {
		if dnsErr := m.cleanupMirrorAutoDNS(ctx, *existing); dnsErr != nil {
			m.logger.Warn("cleanup mirror auto_dns after delete failed",
				"mirror_id", id,
				"node_id", existing.NodeID,
				"err", SanitizeReconcileText(dnsErr.Error()),
			)
			postErrs = append(postErrs, fmt.Errorf("cleanup mirror auto_dns records: %w", dnsErr))
		}
	}
	if len(postErrs) > 0 {
		return &MirrorPostDeleteError{Err: errors.Join(postErrs...)}
	}
	return nil
}

// CheckMirror runs an immediate reconcile and HTTPS health probe for mirror id.
func (m *MirrorManager) CheckMirror(ctx context.Context, id int64) (*store.SubscriptionMirror, error) {
	mir, err := m.store.GetMirror(ctx, id)
	if err != nil {
		return nil, err
	}
	if !mir.Enabled {
		return mir, fmt.Errorf("%w: mirror is disabled", ErrMirrorInvalid)
	}
	if m.isProvisioningInFlight(id) {
		return mir, nil
	}
	now := m.clock()
	if failures, reason, failed := m.mirrorProbePreconditionError(*mir, now); failed {
		m.recordMirrorPreconditionFailure(ctx, *mir, now, failures, reason)
		updated, gerr := m.store.GetMirror(ctx, id)
		if gerr != nil {
			return nil, gerr
		}
		m.notifyAll(ctx)
		return updated, nil
	}

	healthStatuses, _ := m.queryNodeMirrorStatuses(ctx, mir.NodeID)
	syncedStatuses, syncErr := m.reconcileNodeWithStatuses(ctx, mir.NodeID, healthStatuses)

	mir, err = m.store.GetMirror(ctx, id)
	if err != nil {
		return nil, err
	}
	if !mir.Enabled || m.isProvisioningInFlight(id) {
		return mir, nil
	}
	m.verifyMirrorAfterSync(ctx, *mir, now, healthStatuses, syncedStatuses, syncErr)

	updated, err := m.store.GetMirror(ctx, id)
	if err != nil {
		return nil, err
	}
	m.notifyAll(ctx)
	return updated, nil
}

func (m *MirrorManager) verifyMirrorAfterSync(
	ctx context.Context,
	mir store.SubscriptionMirror,
	now time.Time,
	healthStatuses map[int64]proto.MirrorRuntimeStatus,
	syncedStatuses map[int64]proto.MirrorRuntimeStatus,
	syncErr error,
) {
	if syncErr != nil && healthStatuses == nil {
		// Both Health and SyncMirrors failed while tunnel is up: preserve hysteresis for
		// active/degraded mirrors and keep the real error; error mirrors were already updated.
		if mir.Status != store.MirrorStatusError {
			m.recordAgentVerifyFailure(ctx, mir, now, syncErr)
		}
		return
	}
	agentStatuses := syncedStatuses
	if syncErr != nil {
		agentStatuses = healthStatuses
	}
	if st, ok := agentStatuses[mir.ID]; ok && agentMirrorMatchesRunning(st, mir) {
		m.probeAndUpdateMirror(ctx, mir, true)
		return
	}
	m.ensureMirrorNotRunningError(ctx, mir, now, agentStatuses[mir.ID])
}

// OnNodeChanged reconciles mirrors after a node update/toggle or notifies subscribers after node deletion.
func (m *MirrorManager) OnNodeChanged(ctx context.Context, nodeID int64) {
	if m == nil || nodeID <= 0 {
		return
	}
	node, err := m.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			m.pruneDeletedMirrorsFromStore(ctx)
			m.notifyAll(ctx)
		}
		return
	}
	if node.ConnectionMode == store.NodeConnectionModeReverse {
		if node.Enabled {
			m.reconcileAndRunHealthPassForNode(ctx, nodeID)
			return
		}
		_ = m.ReconcileNode(ctx, nodeID)
		mirrors, lerr := m.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &nodeID})
		if lerr == nil {
			m.markNodeMirrorsError(ctx, mirrors, "node is disabled")
		}
	}
	m.notifyAll(ctx)
}

// ReconcileNode serializes per node_id and pushes all enabled mirrors on nodeID to its waygate-agent.
func (m *MirrorManager) ReconcileNode(ctx context.Context, nodeID int64) error {
	_, err := m.reconcileNodeWithStatuses(ctx, nodeID, nil)
	return err
}

func (m *MirrorManager) reconcileNodeWithStatuses(
	ctx context.Context,
	nodeID int64,
	runningHint map[int64]proto.MirrorRuntimeStatus,
) (map[int64]proto.MirrorRuntimeStatus, error) {
	unlockNode := m.lockNode(nodeID)
	defer unlockNode()

	node, err := m.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if node.ConnectionMode != store.NodeConnectionModeReverse {
		return nil, nil
	}

	mirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &nodeID})
	if err != nil {
		return nil, err
	}
	if len(mirrors) == 0 && (!node.Enabled || m.hasTunnelSession != nil && !m.hasTunnelSession(nodeID)) {
		return nil, nil
	}

	req, flushSeq, needsFlush, err := m.prepareNodeSyncRequest(node, mirrors)
	if err != nil {
		return nil, err
	}
	mirrorCli, err := m.resolveMirrorAgentClient(ctx, *node, mirrors)
	if err != nil {
		return nil, err
	}

	syncCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, syncErr := mirrorCli.SyncMirrors(syncCtx, req)
	if syncErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		m.markNodeMirrorsOnSyncFailure(ctx, mirrors, SanitizeReconcileText(syncErr.Error()), runningHint)
		return nil, syncErr
	}
	if needsFlush {
		m.clearNodeCacheFlushIfSatisfied(nodeID, flushSeq)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	statuses := indexMirrorRuntimeStatuses(resp)
	m.applySyncResponseStatuses(ctx, mirrors, statuses)
	return statuses, nil
}

func (m *MirrorManager) prepareNodeSyncRequest(
	node *store.Node,
	mirrors []store.SubscriptionMirror,
) (*proto.SyncMirrorsRequest, uint64, bool, error) {
	req, err := m.buildNodeSyncRequest(node, mirrors)
	if err != nil {
		return nil, 0, false, err
	}
	flushSeq, needsFlush := m.pendingNodeCacheFlush(node.ID)
	req.CacheEpoch = m.cacheEpoch.Load()
	req.FlushCache = needsFlush
	return req, flushSeq, needsFlush, nil
}

func (m *MirrorManager) resolveMirrorAgentClient(
	ctx context.Context,
	node store.Node,
	mirrors []store.SubscriptionMirror,
) (MirrorAgentClient, error) {
	client, err := m.clients.ClientForNode(node)
	if err != nil {
		m.markNodeMirrorsError(ctx, mirrors, "agent client unavailable: "+SanitizeReconcileText(err.Error()))
		return nil, err
	}
	mirrorCli, ok := client.(MirrorAgentClient)
	if !ok {
		return nil, errors.New("agent client does not implement MirrorAgentClient")
	}
	return mirrorCli, nil
}

// OnNodeTunnelChange reacts asynchronously when a reverse node connects or disconnects.
// On reconnect, reconciling the node pushes the current monotonic cache epoch and any
// pending flush queued while the node was offline (so missed token revocations/rotations
// or control-plane restarts evict stale cache entries without racing clean reconnects).
func (m *MirrorManager) OnNodeTunnelChange(nodeID int64, connected bool) {
	if m == nil || nodeID <= 0 {
		return
	}
	m.spawnBackground(func(ctx context.Context) {
		runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()

		mirrors, err := m.store.ListMirrors(runCtx, store.MirrorFilter{NodeID: &nodeID})
		if err != nil || len(mirrors) == 0 {
			return
		}
		if !connected {
			m.markNodeMirrorsError(runCtx, mirrors, "node reverse tunnel is offline")
			m.notifyAll(runCtx)
			return
		}
		m.reconcileAndRunHealthPassForNode(runCtx, nodeID)
	})
}

// OnSubPrefixChanged reconciles all reverse nodes that host mirrors after sub_path_prefix changes.
func (m *MirrorManager) OnSubPrefixChanged(ctx context.Context) {
	mirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return
	}
	nodesSeen := make(map[int64]struct{})
	for _, mir := range mirrors {
		if _, ok := nodesSeen[mir.NodeID]; ok {
			continue
		}
		nodesSeen[mir.NodeID] = struct{}{}
		_ = m.ReconcileNode(ctx, mir.NodeID)
	}
}
func (m *MirrorManager) buildNodeSyncRequest(node *store.Node, mirrors []store.SubscriptionMirror) (*proto.SyncMirrorsRequest, error) {
	subPrefix := defaultSubPrefix
	if m.subPrefixFn != nil {
		if p := strings.Trim(strings.TrimSpace(m.subPrefixFn()), "/"); p != "" {
			subPrefix = p
		}
	}
	items := make([]proto.MirrorSyncItem, 0, len(mirrors))
	req := &proto.SyncMirrorsRequest{
		Mirrors:           items,
		HAProxyMirrorPort: m.effectiveHAProxyMirrorPort(),
	}
	if !node.Enabled {
		return req, nil
	}
	for _, mir := range mirrors {
		if !mir.Enabled || strings.TrimSpace(mir.CertPEM) == "" || len(mir.KeyPEMEnc) == 0 {
			continue
		}
		keyBytes, err := m.box.DecryptBytesV2(mir.KeyPEMEnc, store.AADMirrorKeyPEM(mir.ID), mirrorKeyAAD)
		if err != nil {
			return nil, fmt.Errorf("decrypt mirror %d key: %w", mir.ID, err)
		}
		keyStr := string(keyBytes)
		crypto.SecureZero(keyBytes)
		req.Mirrors = append(req.Mirrors, proto.MirrorSyncItem{
			ID:         mir.ID,
			Domain:     mir.Domain,
			ListenMode: mir.ListenMode,
			ListenPort: mir.ListenPort,
			CertPEM:    mir.CertPEM,
			KeyPEM:     keyStr,
			SubPrefix:  subPrefix,
		})
	}
	return req, nil
}

func (m *MirrorManager) markNodeMirrorsError(ctx context.Context, mirrors []store.SubscriptionMirror, reason string) {
	now := m.clock()
	for _, mir := range mirrors {
		if !mir.Enabled {
			continue
		}
		slot, releaseSlot := m.acquireMirrorSlot(mir.ID)
		slot.writeMu.Lock()
		fresh, err := m.store.GetMirror(ctx, mir.ID)
		if err != nil || !fresh.Enabled {
			slot.writeMu.Unlock()
			releaseSlot()
			continue
		}
		_ = m.store.UpdateMirrorRuntime(ctx, mir.ID, store.MirrorRuntimeUpdate{
			Status:              store.MirrorStatusError,
			LastCheckAt:         &now,
			LastLatencyMs:       fresh.LastLatencyMs,
			ConsecutiveFailures: max(fresh.ConsecutiveFailures, mirrorFailureHysteresis),
			LastError:           reason,
		})
		slot.writeMu.Unlock()
		releaseSlot()
	}
}

func (m *MirrorManager) markNodeMirrorsOnSyncFailure(
	ctx context.Context,
	mirrors []store.SubscriptionMirror,
	reason string,
	runningHint map[int64]proto.MirrorRuntimeStatus,
) {
	now := m.clock()
	offline := m.hasTunnelSession != nil && len(mirrors) > 0 && !m.hasTunnelSession(mirrors[0].NodeID)
	for _, mir := range mirrors {
		if !mir.Enabled {
			continue
		}
		slot, releaseSlot := m.acquireMirrorSlot(mir.ID)
		slot.writeMu.Lock()
		fresh, err := m.store.GetMirror(ctx, mir.ID)
		if err != nil || !fresh.Enabled || (!offline && isMirrorPreservedOnPartialSyncFailure(*fresh, runningHint)) {
			// Preserve currently running mirrors on partial rollback; non-running mirrors surface the error.
			slot.writeMu.Unlock()
			releaseSlot()
			continue
		}
		_ = m.store.UpdateMirrorRuntime(ctx, mir.ID, store.MirrorRuntimeUpdate{
			Status:              store.MirrorStatusError,
			LastCheckAt:         &now,
			LastLatencyMs:       fresh.LastLatencyMs,
			ConsecutiveFailures: max(fresh.ConsecutiveFailures+1, 1),
			LastError:           reason,
		})
		slot.writeMu.Unlock()
		releaseSlot()
	}
}

func isMirrorPreservedOnPartialSyncFailure(mir store.SubscriptionMirror, runningHint map[int64]proto.MirrorRuntimeStatus) bool {
	if runningHint != nil {
		st, ok := runningHint[mir.ID]
		return ok && agentMirrorMatchesRunning(st, mir)
	}
	return mir.Status == store.MirrorStatusActive || mir.Status == store.MirrorStatusDegraded
}

func indexMirrorRuntimeStatuses(resp *proto.SyncMirrorsResponse) map[int64]proto.MirrorRuntimeStatus {
	if resp == nil {
		return nil
	}
	byID := make(map[int64]proto.MirrorRuntimeStatus, len(resp.Mirrors))
	for _, st := range resp.Mirrors {
		byID[st.ID] = st
	}
	return byID
}

func agentMirrorMatchesRunning(st proto.MirrorRuntimeStatus, mir store.SubscriptionMirror) bool {
	if !st.Running {
		return false
	}
	if st.ListenPort > 0 && st.ListenPort != mir.ListenPort {
		return false
	}
	if st.Domain != "" && normalizeMirrorDomainInput(st.Domain) != normalizeMirrorDomainInput(mir.Domain) {
		return false
	}
	if st.ListenMode != "" && st.ListenMode != mir.ListenMode {
		return false
	}
	return true
}

func (m *MirrorManager) applySyncResponseStatuses(
	ctx context.Context,
	mirrors []store.SubscriptionMirror,
	byID map[int64]proto.MirrorRuntimeStatus,
) {
	if len(byID) == 0 {
		return
	}
	now := m.clock()
	for _, mir := range mirrors {
		if !mir.Enabled {
			continue
		}
		st, ok := byID[mir.ID]
		if !ok || st.Running {
			continue
		}
		reason := SanitizeReconcileText(st.LastError)
		if reason == "" {
			reason = "agent mirror listener is not running"
		}
		slot, releaseSlot := m.acquireMirrorSlot(mir.ID)
		slot.writeMu.Lock()
		fresh, err := m.store.GetMirror(ctx, mir.ID)
		if err != nil || !fresh.Enabled {
			slot.writeMu.Unlock()
			releaseSlot()
			continue
		}
		_ = m.store.UpdateMirrorRuntime(ctx, mir.ID, store.MirrorRuntimeUpdate{
			Status:              store.MirrorStatusError,
			LastCheckAt:         &now,
			LastLatencyMs:       fresh.LastLatencyMs,
			ConsecutiveFailures: max(fresh.ConsecutiveFailures+1, 1),
			LastError:           reason,
		})
		slot.writeMu.Unlock()
		releaseSlot()
	}
}

type precheckedNodeAgentState struct {
	statuses map[int64]proto.MirrorRuntimeStatus
	err      error
}

func (m *MirrorManager) runHealthPass(ctx context.Context) {
	allMirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return
	}
	m.pruneStaleStateForLiveMirrors(allMirrors)

	enabledMirrors := make([]store.SubscriptionMirror, 0, len(allMirrors))
	for _, mir := range allMirrors {
		if mir.Enabled {
			enabledMirrors = append(enabledMirrors, mir)
		}
	}
	m.runHealthPassForMirrors(ctx, enabledMirrors, nil)
	m.notifyAll(ctx)
}

func (m *MirrorManager) reconcileAndRunHealthPassForNode(ctx context.Context, nodeID int64) {
	healthStatuses, _ := m.queryNodeMirrorStatuses(ctx, nodeID)
	syncedStatuses, syncErr := m.reconcileNodeWithStatuses(ctx, nodeID, healthStatuses)
	enabled := true
	mirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &nodeID, Enabled: &enabled})
	if err != nil {
		return
	}
	state := precheckedNodeAgentState{statuses: syncedStatuses}
	if syncErr != nil {
		if healthStatuses != nil {
			state = precheckedNodeAgentState{statuses: healthStatuses}
		} else {
			state = precheckedNodeAgentState{err: syncErr}
		}
	}
	m.runHealthPassForMirrors(ctx, mirrors, map[int64]precheckedNodeAgentState{nodeID: state})
	m.notifyAll(ctx)
}

func (m *MirrorManager) runHealthPassForMirrors(
	ctx context.Context,
	mirrors []store.SubscriptionMirror,
	precheckedByNode map[int64]precheckedNodeAgentState,
) {
	nodeOrder := make([]int64, 0)
	byNode := make(map[int64][]store.SubscriptionMirror)
	for _, mir := range mirrors {
		if !mir.Enabled || m.isProvisioningInFlight(mir.ID) {
			continue
		}
		if _, exists := byNode[mir.NodeID]; !exists {
			nodeOrder = append(nodeOrder, mir.NodeID)
		}
		byNode[mir.NodeID] = append(byNode[mir.NodeID], mir)
	}
	for _, nodeID := range nodeOrder {
		if ctx.Err() != nil {
			return
		}
		var prechecked *precheckedNodeAgentState
		if precheckedByNode != nil {
			if st, ok := precheckedByNode[nodeID]; ok {
				prechecked = &st
			}
		}
		m.runHealthPassForNodeGroup(ctx, nodeID, byNode[nodeID], prechecked)
	}
}

func (m *MirrorManager) runHealthPassForNodeGroup(
	ctx context.Context,
	nodeID int64,
	nodeMirrors []store.SubscriptionMirror,
	prechecked *precheckedNodeAgentState,
) {
	now := m.clock()
	eligible := make([]store.SubscriptionMirror, 0, len(nodeMirrors))
	for _, mir := range nodeMirrors {
		if m.isProvisioningInFlight(mir.ID) {
			continue
		}
		if failures, reason, failed := m.mirrorProbePreconditionError(mir, now); failed {
			m.recordMirrorPreconditionFailure(ctx, mir, now, failures, reason)
			continue
		}
		eligible = append(eligible, mir)
	}
	if len(eligible) == 0 {
		return
	}

	agentStatuses, err := m.ensureAgentMirrorsRunning(ctx, nodeID, eligible, prechecked)
	if err != nil {
		m.recordNodeGroupVerifyFailures(ctx, eligible, now, prechecked != nil, err)
		return
	}

	for _, mir := range eligible {
		if ctx.Err() != nil {
			return
		}
		if m.isProvisioningInFlight(mir.ID) {
			continue
		}
		st, ok := agentStatuses[mir.ID]
		if !ok || !agentMirrorMatchesRunning(st, mir) {
			m.ensureMirrorNotRunningError(ctx, mir, now, st)
			continue
		}
		m.probeAndUpdateMirror(ctx, mir, true)
	}
}

func (m *MirrorManager) recordNodeGroupVerifyFailures(
	ctx context.Context,
	eligible []store.SubscriptionMirror,
	now time.Time,
	prechecked bool,
	err error,
) {
	for _, mir := range eligible {
		if ctx.Err() != nil {
			return
		}
		if m.isProvisioningInFlight(mir.ID) {
			continue
		}
		// When prechecked.err came from reconcileNodeWithStatuses, non-running/error mirrors
		// were already updated by markNodeMirrorsOnSyncFailure; avoid double-incrementing them.
		if prechecked && mir.Status == store.MirrorStatusError {
			continue
		}
		m.recordAgentVerifyFailure(ctx, mir, now, err)
	}
}

func (m *MirrorManager) queryNodeMirrorStatuses(ctx context.Context, nodeID int64) (map[int64]proto.MirrorRuntimeStatus, error) {
	node, err := m.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	client, err := m.clients.ClientForNode(*node)
	if err != nil {
		return nil, err
	}
	hCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	health, err := client.Health(hCtx)
	if err != nil {
		return nil, err
	}
	if !health.MirrorSupported {
		return nil, errors.New("node agent does not report mirror listener support")
	}
	byID := make(map[int64]proto.MirrorRuntimeStatus, len(health.Mirrors))
	for _, st := range health.Mirrors {
		byID[st.ID] = st
	}
	return byID, nil
}

func allMirrorsRunningOnAgent(mirrors []store.SubscriptionMirror, statuses map[int64]proto.MirrorRuntimeStatus) bool {
	for _, mir := range mirrors {
		st, ok := statuses[mir.ID]
		if !ok || !agentMirrorMatchesRunning(st, mir) {
			return false
		}
	}
	return true
}

func (m *MirrorManager) ensureAgentMirrorsRunning(
	ctx context.Context,
	nodeID int64,
	eligible []store.SubscriptionMirror,
	prechecked *precheckedNodeAgentState,
) (map[int64]proto.MirrorRuntimeStatus, error) {
	if prechecked != nil {
		if prechecked.err != nil {
			return nil, prechecked.err
		}
		if prechecked.statuses != nil {
			return prechecked.statuses, nil
		}
	}
	healthStatuses, err := m.queryNodeMirrorStatuses(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if allMirrorsRunningOnAgent(eligible, healthStatuses) && !m.nodeNeedsCacheFlush(nodeID) {
		return healthStatuses, nil
	}
	if syncedStatuses, syncErr := m.reconcileNodeWithStatuses(ctx, nodeID, healthStatuses); syncErr == nil {
		return syncedStatuses, nil
	}
	// Sync failed (e.g. bind: address already in use for one mirror); keep healthStatuses
	// so already-running mirrors on other ports can still be probed while failed ones are skipped.
	return healthStatuses, nil
}

func (m *MirrorManager) recordMirrorPreconditionFailure(
	ctx context.Context,
	mir store.SubscriptionMirror,
	now time.Time,
	failures int,
	reason string,
) {
	slot, releaseSlot := m.acquireMirrorSlot(mir.ID)
	defer releaseSlot()
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if m.isProvisioningInFlight(mir.ID) {
		return
	}
	fresh, err := m.store.GetMirror(ctx, mir.ID)
	if err != nil || !fresh.Enabled {
		return
	}
	_ = m.store.UpdateMirrorRuntime(ctx, mir.ID, store.MirrorRuntimeUpdate{
		Status:              store.MirrorStatusError,
		LastCheckAt:         &now,
		LastLatencyMs:       fresh.LastLatencyMs,
		ConsecutiveFailures: failures,
		LastError:           reason,
	})
}

func (m *MirrorManager) recordMirrorPreconditionFailureForGen(
	ctx context.Context,
	mirrorID int64,
	gen uint64,
	now time.Time,
	failures int,
	reason string,
) {
	slot, releaseSlot := m.acquireMirrorSlot(mirrorID)
	defer releaseSlot()
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if !m.isCurrentGeneration(mirrorID, gen) {
		return
	}
	fresh, err := m.store.GetMirror(ctx, mirrorID)
	if err != nil || !fresh.Enabled {
		return
	}
	_ = m.store.UpdateMirrorRuntime(ctx, mirrorID, store.MirrorRuntimeUpdate{
		Status:              store.MirrorStatusError,
		LastCheckAt:         &now,
		LastLatencyMs:       fresh.LastLatencyMs,
		ConsecutiveFailures: failures,
		LastError:           reason,
	})
}

func (m *MirrorManager) ensureMirrorNotRunningError(
	ctx context.Context,
	mir store.SubscriptionMirror,
	now time.Time,
	st proto.MirrorRuntimeStatus,
) {
	slot, releaseSlot := m.acquireMirrorSlot(mir.ID)
	defer releaseSlot()
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if m.isProvisioningInFlight(mir.ID) {
		return
	}
	m.ensureMirrorNotRunningErrorLocked(ctx, mir.ID, now, st)
}

func (m *MirrorManager) ensureMirrorNotRunningErrorForGen(
	ctx context.Context,
	mirrorID int64,
	gen uint64,
	now time.Time,
	st proto.MirrorRuntimeStatus,
) {
	slot, releaseSlot := m.acquireMirrorSlot(mirrorID)
	defer releaseSlot()
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if !m.isCurrentGeneration(mirrorID, gen) {
		return
	}
	m.ensureMirrorNotRunningErrorLocked(ctx, mirrorID, now, st)
}

func (m *MirrorManager) ensureMirrorNotRunningErrorLocked(
	ctx context.Context,
	mirrorID int64,
	now time.Time,
	st proto.MirrorRuntimeStatus,
) {
	fresh, err := m.store.GetMirror(ctx, mirrorID)
	if err != nil || !fresh.Enabled {
		return
	}
	if fresh.Status == store.MirrorStatusError && strings.TrimSpace(fresh.LastError) != "" {
		return
	}
	reason := SanitizeReconcileText(st.LastError)
	if reason == "" {
		reason = "agent mirror listener is not running"
	}
	_ = m.store.UpdateMirrorRuntime(ctx, mirrorID, store.MirrorRuntimeUpdate{
		Status:              store.MirrorStatusError,
		LastCheckAt:         &now,
		LastLatencyMs:       fresh.LastLatencyMs,
		ConsecutiveFailures: max(fresh.ConsecutiveFailures+1, 1),
		LastError:           reason,
	})
}

func (m *MirrorManager) recordAgentVerifyFailure(
	ctx context.Context,
	mir store.SubscriptionMirror,
	now time.Time,
	err error,
) {
	slot, releaseSlot := m.acquireMirrorSlot(mir.ID)
	defer releaseSlot()
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if m.isProvisioningInFlight(mir.ID) {
		return
	}
	fresh, gerr := m.store.GetMirror(ctx, mir.ID)
	if gerr != nil || !fresh.Enabled {
		return
	}
	failures := fresh.ConsecutiveFailures + 1
	nextStatus := nextMirrorFailureStatus(fresh.Status, failures)
	reason := "agent health check failed: " + SanitizeReconcileText(err.Error())
	if fresh.Status == store.MirrorStatusError && strings.TrimSpace(fresh.LastError) != "" {
		reason = fresh.LastError
	}
	_ = m.store.UpdateMirrorRuntime(ctx, mir.ID, store.MirrorRuntimeUpdate{
		Status:              nextStatus,
		LastCheckAt:         &now,
		LastLatencyMs:       fresh.LastLatencyMs,
		ConsecutiveFailures: failures,
		LastError:           reason,
	})
}

func (m *MirrorManager) mirrorProbePreconditionError(mir store.SubscriptionMirror, now time.Time) (int, string, bool) {
	if !mir.NodeEnabled || mir.NodeConnectionMode != store.NodeConnectionModeReverse {
		return max(mir.ConsecutiveFailures, mirrorFailureHysteresis), "node is disabled or not in reverse mode", true
	}
	if m.hasTunnelSession != nil && !m.hasTunnelSession(mir.NodeID) {
		return max(mir.ConsecutiveFailures+1, mirrorFailureHysteresis), "node reverse tunnel is offline", true
	}
	if mir.CertNotAfter != nil && now.After(*mir.CertNotAfter) {
		return max(mir.ConsecutiveFailures+1, mirrorFailureHysteresis), "mirror TLS certificate has expired", true
	}
	if strings.TrimSpace(mir.CertPEM) == "" || len(mir.KeyPEMEnc) == 0 {
		reason := mir.ACMELastError
		if reason == "" {
			reason = "mirror TLS certificate has not been issued yet"
		}
		return max(mir.ConsecutiveFailures+1, mirrorFailureHysteresis), reason, true
	}
	return 0, "", false
}

func nextMirrorFailureStatus(currentStatus string, consecutiveFailures int) string {
	if consecutiveFailures >= mirrorFailureHysteresis {
		return store.MirrorStatusError
	}
	switch currentStatus {
	case store.MirrorStatusActive, store.MirrorStatusDegraded:
		return store.MirrorStatusDegraded
	default:
		// provisioning, error, or unknown: never downgrade error->degraded,
		// and a mirror that has never passed healthcheck goes straight to error.
		return store.MirrorStatusError
	}
}

func isMirrorProbeTimeout(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func formatMirrorProbeError(mir store.SubscriptionMirror, err error, agentRunning bool) string {
	if err == nil {
		return ""
	}
	if !agentRunning || !isMirrorProbeTimeout(err) {
		return SanitizeReconcileText(err.Error())
	}
	port := mir.ListenPort
	if port <= 0 {
		port = 443
	}
	hint := fmt.Sprintf("agent listener is running; incoming TCP port %d is likely closed in the host firewall or cloud security group", port)
	const sep = " — "
	maxRaw := maxReconcileReasonRunes - len([]rune(sep)) - len([]rune(hint))
	if maxRaw < 32 {
		return SanitizeReconcileText(hint)
	}
	raw := SanitizeReconcileTextMax(err.Error(), maxRaw)
	if raw == "" {
		return hint
	}
	return raw + sep + hint
}

func (m *MirrorManager) probeAndUpdateMirror(ctx context.Context, mir store.SubscriptionMirror, agentRunning bool) {
	if !mir.Enabled || m.isProvisioningInFlight(mir.ID) {
		return
	}
	gen := m.currentGeneration(mir.ID)
	m.probeAndUpdateMirrorForGen(ctx, mir, agentRunning, gen)
}

func (m *MirrorManager) probeHTTPS(ctx context.Context, mir store.SubscriptionMirror) (int, error) {
	probeCtx, cancel := context.WithTimeout(ctx, m.probeTimeout)
	defer cancel()

	dialFn, err := m.buildProbeDialer(probeCtx, mir.Domain)
	if err != nil {
		return 0, err
	}

	tr := &http.Transport{
		DialContext:       dialFn,
		DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: mir.Domain,
			//nolint:gosec // G402: VerifyConnection enforces strict X.509 validation against system roots or pinned mirror cert.
			InsecureSkipVerify: true,
			VerifyConnection: func(cs tls.ConnectionState) error {
				return verifyMirrorTLSConnection(cs, mir.Domain, mir.CertPEM, m.systemRoots, m.clock())
			},
		},
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Transport: tr,
		Timeout:   m.probeTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	probeURL := MirrorOriginURL(mir.Domain, mir.ListenPort) + "/healthz"
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return 0, err
	}

	started := m.clock()
	resp, err := client.Do(req)
	elapsedMs := int(m.clock().Sub(started).Milliseconds())
	if elapsedMs < 0 {
		elapsedMs = 0
	}
	if err != nil {
		return elapsedMs, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode != http.StatusOK {
		return elapsedMs, fmt.Errorf("healthcheck returned HTTP %d", resp.StatusCode)
	}
	return elapsedMs, nil
}

func (m *MirrorManager) buildProbeDialer(
	ctx context.Context,
	domain string,
) (func(ctx context.Context, network, addr string) (net.Conn, error), error) {
	if m.probeDialFn != nil {
		return m.probeDialFn, nil
	}
	ips, err := resolveMirrorHostIPs(ctx, domain, m.resolveIPs, m.allowPrivateHealthcheck)
	if err != nil {
		return nil, err
	}
	return func(dCtx context.Context, network, addr string) (net.Conn, error) {
		_, port, serr := net.SplitHostPort(addr)
		if serr != nil {
			port = "443"
		}
		var dialer net.Dialer
		var lastErr error
		for _, ip := range ips {
			conn, derr := dialer.DialContext(dCtx, network, net.JoinHostPort(ip.String(), port))
			if derr == nil {
				return conn, nil
			}
			lastErr = derr
		}
		return nil, lastErr
	}, nil
}

func (m *MirrorManager) requireReverseNode(ctx context.Context, nodeID int64) (*store.Node, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be positive", ErrMirrorInvalid)
	}
	node, err := m.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if node.ConnectionMode != store.NodeConnectionModeReverse {
		return nil, ErrMirrorNodeNotReverse
	}
	return node, nil
}

func (m *MirrorManager) lockNode(nodeID int64) func() {
	return m.nodeLocks.Lock(nodeID)
}

func (m *MirrorManager) notifyEffectiveMirrors(ctx context.Context) {
	if m.onEffectiveChanged == nil {
		return
	}
	urls, err := m.EffectiveMirrorURLs(ctx)
	if err != nil {
		return
	}
	m.onEffectiveChanged(urls)
}

func (m *MirrorManager) notifyAll(ctx context.Context) {
	m.notifyEffectiveMirrors(ctx)
	if m.onUpdated != nil {
		m.onUpdated()
	}
}

const (
	mirrorCacheInvalidateTimeout     = 5 * time.Second
	mirrorCacheInvalidateConcurrency = 8
)

func (m *MirrorManager) markNodeCacheFlush(nodeID int64, seq uint64) {
	if m == nil || nodeID <= 0 {
		return
	}
	m.cacheFlushMu.Lock()
	if m.cacheFlushNodes == nil {
		m.cacheFlushNodes = make(map[int64]uint64)
	}
	if prev, ok := m.cacheFlushNodes[nodeID]; !ok || seq > prev {
		m.cacheFlushNodes[nodeID] = seq
	}
	m.cacheFlushMu.Unlock()
}

func (m *MirrorManager) pendingNodeCacheFlush(nodeID int64) (uint64, bool) {
	if m == nil || nodeID <= 0 {
		return 0, false
	}
	m.cacheFlushMu.Lock()
	seq, ok := m.cacheFlushNodes[nodeID]
	m.cacheFlushMu.Unlock()
	return seq, ok
}

func (m *MirrorManager) nodeNeedsCacheFlush(nodeID int64) bool {
	_, ok := m.pendingNodeCacheFlush(nodeID)
	return ok
}

func (m *MirrorManager) clearNodeCacheFlushIfSatisfied(nodeID int64, flushedSeq uint64) {
	if m == nil || nodeID <= 0 {
		return
	}
	m.cacheFlushMu.Lock()
	if pendingSeq, ok := m.cacheFlushNodes[nodeID]; ok && pendingSeq <= flushedSeq {
		delete(m.cacheFlushNodes, nodeID)
	}
	m.cacheFlushMu.Unlock()
}

// InvalidateTokenCache hashes the raw subscription token with SHA-256 and asynchronously
// pushes POST /agent/v1/mirrors/cache/invalidate to every active reverse-tunnel mirror node
// (queuing offline/failed nodes for full cache flush upon reconnect without bumping the
// global boot cacheEpoch for healthy online nodes).
func (m *MirrorManager) InvalidateTokenCache(token string) {
	if m == nil || token == "" {
		return
	}
	sum := sha256.Sum256([]byte(token))
	tokenHashHex := hex.EncodeToString(sum[:])
	flushSeq := m.cacheFlushSeq.Add(1)

	m.bgMu.Lock()
	if m.closed {
		m.bgMu.Unlock()
		return
	}
	baseCtx := m.bgCtx
	m.wg.Add(1)
	m.bgMu.Unlock()

	go func() {
		defer m.wg.Done()
		ctx, cancel := context.WithTimeout(baseCtx, mirrorCacheInvalidateTimeout)
		defer cancel()
		m.invalidateTokenHashAtSeq(ctx, tokenHashHex, flushSeq)
	}()
}

// InvalidateTokenHashNow synchronously fans out cache invalidation for a 64-char hex
// SHA-256 subscription token hash to all enabled reverse-tunnel nodes hosting enabled mirrors.
func (m *MirrorManager) InvalidateTokenHashNow(ctx context.Context, tokenHashHex string) {
	if m == nil || len(tokenHashHex) != sha256.Size*2 {
		return
	}
	flushSeq := m.cacheFlushSeq.Add(1)
	m.invalidateTokenHashAtSeq(ctx, tokenHashHex, flushSeq)
}

func (m *MirrorManager) invalidateTokenHashAtSeq(ctx context.Context, tokenHashHex string, flushSeq uint64) {
	onlineNodeIDs, offlineNodeIDs, err := m.partitionActiveMirrorNodeIDs(ctx)
	if err != nil {
		// Fail closed: unable to determine which mirror nodes host active caches, so advance
		// the global cacheEpoch to force all mirror nodes to flush on their next SyncMirrors.
		m.cacheEpoch.Add(1)
		if m.logger != nil {
			m.logger.Warn("mirror cache invalidate list failed; bumped global cache epoch", "error", SanitizeReconcileText(err.Error()))
		}
		return
	}
	for _, nid := range offlineNodeIDs {
		m.markNodeCacheFlush(nid, flushSeq)
	}
	if len(onlineNodeIDs) == 0 {
		return
	}

	sem := make(chan struct{}, mirrorCacheInvalidateConcurrency)
	var wg sync.WaitGroup
	req := &proto.InvalidateMirrorCacheRequest{TokenHash: tokenHashHex}
	for _, nodeID := range onlineNodeIDs {
		wg.Add(1)
		go func(nid int64) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				m.markNodeCacheFlush(nid, flushSeq)
				return
			}
			if !m.invalidateMirrorCacheOnNode(ctx, nid, req) {
				m.markNodeCacheFlush(nid, flushSeq)
			}
		}(nodeID)
	}
	wg.Wait()
}

func (m *MirrorManager) partitionActiveMirrorNodeIDs(ctx context.Context) (online []int64, offline []int64, err error) {
	enabled := true
	mirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{Enabled: &enabled})
	if err != nil {
		return nil, nil, err
	}
	if len(mirrors) == 0 {
		return nil, nil, nil
	}
	seen := make(map[int64]struct{}, len(mirrors))
	for _, mir := range mirrors {
		if !mir.NodeEnabled || mir.NodeConnectionMode != store.NodeConnectionModeReverse {
			continue
		}
		if _, dup := seen[mir.NodeID]; dup {
			continue
		}
		seen[mir.NodeID] = struct{}{}
		if m.hasTunnelSession != nil && !m.hasTunnelSession(mir.NodeID) {
			offline = append(offline, mir.NodeID)
			continue
		}
		online = append(online, mir.NodeID)
	}
	return online, offline, nil
}

func (m *MirrorManager) invalidateMirrorCacheOnNode(
	ctx context.Context,
	nodeID int64,
	req *proto.InvalidateMirrorCacheRequest,
) bool {
	node, err := m.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return errors.Is(err, store.ErrNotFound)
	}
	if node == nil || !node.Enabled || node.ConnectionMode != store.NodeConnectionModeReverse {
		return true
	}
	cli, err := m.clients.ClientForNode(*node)
	if err != nil {
		return false
	}
	inv, ok := cli.(MirrorCacheInvalidatorClient)
	if !ok {
		return false
	}
	if _, ierr := inv.InvalidateMirrorCache(ctx, req); ierr != nil {
		if m.logger != nil {
			m.logger.Debug("mirror cache invalidate RPC failed", "node_id", nodeID, "error", ierr)
		}
		return false
	}
	return true
}
