package sync

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/acme"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

const (
	defaultNodeTLSRenewBefore      = 30 * 24 * time.Hour
	defaultNodeTLSCheckInterval    = 15 * time.Minute
	defaultNodeTLSIssueTimeout     = 150 * time.Second
	defaultNodeTLSMinBackoff       = 5 * time.Minute
	defaultNodeTLSMaxBackoff       = 6 * time.Hour
	defaultNodeTLSSyncTimeout      = 20 * time.Second
	defaultNodeTLSFailureWriteWait = 5 * time.Second
	defaultNodeTLSZoneCheckTimeout = 5 * time.Second
)

var (
	// ErrNodeTLSCertInvalid indicates invalid arguments or missing prerequisites for ACME issuance/renewal.
	ErrNodeTLSCertInvalid = errors.New("sync: invalid managed TLS certificate request")
)

// NodeTLSCertManagerConfig configures the control-plane managed ACME TLS certificate lifecycle.
type NodeTLSCertManagerConfig struct {
	Store            *store.Store
	Box              *crypto.Box
	Clients          AgentClientFactory
	Providers        MirrorProviderResolver
	ACME             ACMEIssuer
	Registry         *core.Registry
	RenewBefore      time.Duration
	CheckInterval    time.Duration
	ACMEIssueTimeout time.Duration
	RenewBackoffMin  time.Duration
	RenewBackoffMax  time.Duration
	OnCertsUpdated   func(nodeID int64)
	Clock            func() time.Time
	Logger           *slog.Logger
}

type tlsCertSlot struct {
	mu sync.Mutex
}

// NodeTLSCertManager reconciles node-scoped managed ACME TLS certificates across any CoreDriver,
// issues/renews via internal/acme, persists encrypted keys in PostgreSQL, and syncs bundles to agents.
type NodeTLSCertManager struct {
	store            *store.Store
	box              *crypto.Box
	clients          AgentClientFactory
	providers        MirrorProviderResolver
	acme             ACMEIssuer
	registry         *core.Registry
	renewBefore      time.Duration
	checkInterval    time.Duration
	acmeIssueTimeout time.Duration
	renewBackoffMin  time.Duration
	renewBackoffMax  time.Duration
	onCertsUpdated   func(nodeID int64)
	clock            func() time.Time
	logger           *slog.Logger

	slotsMu     sync.Mutex
	certSlots   map[int64]*tlsCertSlot
	nodeSyncMu  map[int64]*sync.Mutex
	backoffMu   sync.Mutex
	backoffByID map[int64]renewBackoffState
}

// NewNodeTLSCertManager validates cfg and constructs a core-agnostic NodeTLSCertManager.
func NewNodeTLSCertManager(cfg NodeTLSCertManagerConfig) (*NodeTLSCertManager, error) {
	if cfg.Store == nil || cfg.Box == nil {
		return nil, fmt.Errorf("%w: store and crypto box are required", ErrInvalidConfig)
	}
	reg := cfg.Registry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	renewBefore := positiveDurationOr(cfg.RenewBefore, defaultNodeTLSRenewBefore)
	checkInterval := positiveDurationOr(cfg.CheckInterval, defaultNodeTLSCheckInterval)
	issueTimeout := positiveDurationOr(cfg.ACMEIssueTimeout, defaultNodeTLSIssueTimeout)
	backoffMin := positiveDurationOr(cfg.RenewBackoffMin, defaultNodeTLSMinBackoff)
	backoffMax := positiveDurationOr(cfg.RenewBackoffMax, defaultNodeTLSMaxBackoff)
	if backoffMax < backoffMin {
		backoffMax = backoffMin
	}

	return &NodeTLSCertManager{
		store:            cfg.Store,
		box:              cfg.Box,
		clients:          cfg.Clients,
		providers:        cfg.Providers,
		acme:             cfg.ACME,
		registry:         reg,
		renewBefore:      renewBefore,
		checkInterval:    checkInterval,
		acmeIssueTimeout: issueTimeout,
		renewBackoffMin:  backoffMin,
		renewBackoffMax:  backoffMax,
		onCertsUpdated:   cfg.OnCertsUpdated,
		clock:            clock,
		logger:           logger,
		certSlots:        make(map[int64]*tlsCertSlot),
		nodeSyncMu:       make(map[int64]*sync.Mutex),
		backoffByID:      make(map[int64]renewBackoffState),
	}, nil
}

func storeNodeToXrayNodeConfig(n store.Node) xray.NodeConfig {
	return xray.NodeConfig{
		ID:               n.ID,
		Name:             n.Name,
		CoreType:         n.CoreType,
		CoreConfigJSON:   n.CoreConfigJSON,
		ConfigMode:       n.ConfigMode,
		PublicIPv4:       n.PublicIPv4,
		PublicIPv6:       n.PublicIPv6,
		PublicDomain:     n.PublicDomain,
		PublishIPv6:      n.PublishIPv6,
		WGIP:             n.WGIP,
		RealityMode:      n.RealityMode,
		RealitySNI:       n.RealitySNI,
		RealityDest:      n.RealityDest,
		CoverTLSPort:     n.CoverTLSPort,
		ExitSNIMux:       n.ExitSNIMux,
		DirectPort:       n.DirectPort,
		TransitPort:      n.TransitPort,
		ClientTransport:  n.ClientTransport,
		TransitTransport: n.TransitTransport,
		RealityPublicKey: n.RealityPublicKey,
		RealityShortID:   n.RealityShortID,
		HostLabelBase:    n.HostLabelBase,
		Enabled:          n.Enabled,
	}
}

func positiveDurationOr(v, fallback time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return fallback
}

func (m *NodeTLSCertManager) certSlot(certID int64) *tlsCertSlot {
	m.slotsMu.Lock()
	defer m.slotsMu.Unlock()
	slot, ok := m.certSlots[certID]
	if !ok {
		slot = &tlsCertSlot{}
		m.certSlots[certID] = slot
	}
	return slot
}

func (m *NodeTLSCertManager) nodeSyncLock(nodeID int64) *sync.Mutex {
	m.slotsMu.Lock()
	defer m.slotsMu.Unlock()
	mu, ok := m.nodeSyncMu[nodeID]
	if !ok {
		mu = &sync.Mutex{}
		m.nodeSyncMu[nodeID] = mu
	}
	return mu
}

// ACMEIssueTimeout returns the configured per-certificate ACME issuance timeout.
func (m *NodeTLSCertManager) ACMEIssueTimeout() time.Duration {
	if m == nil || m.acmeIssueTimeout <= 0 {
		return defaultNodeTLSIssueTimeout
	}
	return m.acmeIssueTimeout
}

// ValidateNodeManagedTLSCerts validates managed ACME TLS prerequisites for a candidate node
// configuration, enforcing DNS provider & zone ownership (DNS-01) and port 443 constraints (TLS-ALPN-01).
func (m *NodeTLSCertManager) ValidateNodeManagedTLSCerts(ctx context.Context, node store.Node) error {
	nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
	specs, err := core.ResolveNodeManagedTLSSpecs(m.registry, nc)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		switch spec.ChallengeType {
		case store.NodeTLSChallengeDNS01:
			if _, zerr := m.resolveAndVerifyDNSZone(ctx, node, spec.Domain, false); zerr != nil {
				return zerr
			}
		case store.NodeTLSChallengeTLSALPN01:
			if aerr := m.validateALPNChallengeForNode(ctx, node, spec); aerr != nil {
				return aerr
			}
		}
	}
	return nil
}

// ReconcileNodeDesiredCerts ensures node_tls_certs rows match node's configured managed_acme domains
// and prunes obsolete domain rows for that node.
func (m *NodeTLSCertManager) ReconcileNodeDesiredCerts(ctx context.Context, node store.Node) ([]store.NodeTLSCert, int64, error) {
	if node.ID <= 0 {
		return nil, 0, fmt.Errorf("%w: positive node id is required", ErrNodeTLSCertInvalid)
	}
	nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
	specs, err := core.ResolveNodeManagedTLSSpecs(m.registry, nc)
	if err != nil {
		return nil, 0, err
	}

	keepDomains := make([]string, 0, len(specs))
	for _, spec := range specs {
		keepDomains = append(keepDomains, spec.Domain)
		var dnsProvID *int64
		if spec.ChallengeType == store.NodeTLSChallengeDNS01 && node.DNSProviderID != nil {
			id := *node.DNSProviderID
			dnsProvID = &id
		}
		if _, uerr := m.store.UpsertNodeTLSCert(ctx, &store.NodeTLSCert{
			NodeID:        node.ID,
			Domain:        spec.Domain,
			ChallengeType: spec.ChallengeType,
			DNSProviderID: dnsProvID,
			Status:        store.NodeTLSCertStatusPending,
		}); uerr != nil {
			return nil, 0, uerr
		}
	}

	pruned, err := m.store.PruneNodeTLSCertsExceptDomains(ctx, node.ID, keepDomains)
	if err != nil {
		return nil, 0, err
	}
	if pruned > 0 {
		m.notifyUpdated(node.ID)
	}
	if len(specs) == 0 {
		return nil, pruned, nil
	}
	certs, err := m.store.ListNodeTLSCerts(ctx, node.ID)
	if err != nil {
		return nil, pruned, err
	}
	return certs, pruned, nil
}

// EnsureNodeCertsIssued reconciles desired node_tls_certs rows and issues any missing
// or expired certificates via ACME without holding ClusterSyncer.syncMu or reconcileMu.
func (m *NodeTLSCertManager) EnsureNodeCertsIssued(ctx context.Context, node store.Node) (int64, error) {
	certs, pruned, err := m.ReconcileNodeDesiredCerts(ctx, node)
	if err != nil {
		return pruned, err
	}
	if len(certs) == 0 {
		return pruned, nil
	}

	now := m.clock()
	for i := range certs {
		c := certs[i]
		if hasActiveUnexpiredCert(c, now) {
			continue
		}
		if _, ierr := m.issueAndPersistCert(ctx, node, c.ID); ierr != nil {
			return pruned, ierr
		}
	}
	return pruned, nil
}

// SyncNodeCertsFromStore pushes already-issued active certificates from PostgreSQL to
// the node agent without performing slow external ACME issuance.
func (m *NodeTLSCertManager) SyncNodeCertsFromStore(
	ctx context.Context,
	node store.Node,
	skipCoreReload bool,
	syncIfEmpty bool,
) error {
	certs, pruned, err := m.ReconcileNodeDesiredCerts(ctx, node)
	if err != nil {
		return err
	}
	if len(certs) == 0 {
		if pruned > 0 || syncIfEmpty {
			return m.syncNodeCerts(ctx, node, nil, skipCoreReload)
		}
		return nil
	}

	now := m.clock()
	for _, c := range certs {
		if !hasActiveUnexpiredCert(c, now) {
			return fmt.Errorf("%w: managed TLS certificate for domain %q is not yet issued or expired", ErrNodeTLSCertInvalid, c.Domain)
		}
	}
	return m.syncNodeCerts(ctx, node, certs, skipCoreReload)
}

// EnsureAndSyncNodeCerts reconciles desired node_tls_certs rows, issues any missing/expired
// certificates, and syncs all active bundles to the node agent.
func (m *NodeTLSCertManager) EnsureAndSyncNodeCerts(ctx context.Context, node store.Node, skipCoreReload bool) error {
	pruned, err := m.EnsureNodeCertsIssued(ctx, node)
	if err != nil {
		return err
	}
	return m.SyncNodeCertsFromStore(ctx, node, skipCoreReload, pruned > 0)
}

func hasActiveUnexpiredCert(c store.NodeTLSCert, now time.Time) bool {
	if strings.TrimSpace(c.CertPEM) == "" || len(c.KeyPEMEnc) == 0 {
		return false
	}
	if c.NotAfter == nil || !c.NotAfter.After(now) {
		return false
	}
	return true
}

// ListNodeCerts returns the node's managed TLS certificates with effective expiry status computed.
func (m *NodeTLSCertManager) ListNodeCerts(ctx context.Context, nodeID int64) ([]store.NodeTLSCert, error) {
	if _, err := m.store.GetNodeByID(ctx, nodeID); err != nil {
		return nil, err
	}
	certs, err := m.store.ListNodeTLSCerts(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	now := m.clock()
	for i := range certs {
		certs[i].Status = m.EffectiveStatus(certs[i], now)
	}
	return certs, nil
}

// EffectiveStatus returns normalized status taking 30-day renewal threshold and expiry into account.
func (m *NodeTLSCertManager) EffectiveStatus(c store.NodeTLSCert, now time.Time) string {
	if strings.TrimSpace(c.LastError) != "" || c.Status == store.NodeTLSCertStatusError {
		return store.NodeTLSCertStatusError
	}
	if strings.TrimSpace(c.CertPEM) == "" || len(c.KeyPEMEnc) == 0 {
		return store.NodeTLSCertStatusPending
	}
	if c.NotAfter == nil || !c.NotAfter.After(now) {
		return store.NodeTLSCertStatusError
	}
	if c.NotAfter.Sub(now) <= m.renewBefore {
		return store.NodeTLSCertStatusExpiring
	}
	return store.NodeTLSCertStatusValid
}

// RenewNodeCert manually triggers ACME issuance/renewal for one node certificate,
// persists the updated PEM material, syncs to the agent, and reloads the active core.
func (m *NodeTLSCertManager) RenewNodeCert(ctx context.Context, nodeID, certID int64) (*store.NodeTLSCert, error) {
	if nodeID <= 0 || certID <= 0 {
		return nil, fmt.Errorf("%w: positive node_id and cert_id are required", ErrNodeTLSCertInvalid)
	}
	node, err := m.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if !node.Enabled {
		return nil, fmt.Errorf("%w: node %q is disabled", ErrNodeTLSCertInvalid, node.Name)
	}
	cert, err := m.store.GetNodeTLSCert(ctx, certID)
	if err != nil {
		return nil, err
	}
	if cert.NodeID != nodeID {
		return nil, store.ErrNotFound
	}

	updated, err := m.issueAndPersistCert(ctx, *node, cert.ID)
	if err != nil {
		return nil, err
	}
	allCerts, err := m.store.ListNodeTLSCerts(ctx, node.ID)
	if err != nil {
		return nil, err
	}
	if serr := m.syncNodeCerts(ctx, *node, allCerts, false); serr != nil {
		reason := SanitizeReconcileText(serr.Error())
		_ = m.store.UpdateNodeTLSCertStatus(ctx, cert.ID, store.NodeTLSCertStatusError, reason)
		return nil, serr
	}
	m.notifyUpdated(node.ID)
	return updated, nil
}

func (m *NodeTLSCertManager) issueAndPersistCert(ctx context.Context, node store.Node, certID int64) (*store.NodeTLSCert, error) {
	slot := m.certSlot(certID)
	slot.mu.Lock()
	defer slot.mu.Unlock()

	cert, err := m.store.GetNodeTLSCert(ctx, certID)
	if err != nil {
		return nil, err
	}
	if m.acme == nil {
		err = fmt.Errorf("%w: ACME manager is not configured", ErrNodeTLSCertInvalid)
		m.persistCertError(ctx, node.ID, certID, SanitizeReconcileText(err.Error()))
		return nil, err
	}

	req, err := m.buildIssueRequest(ctx, node, *cert)
	if err != nil {
		m.persistCertError(ctx, node.ID, certID, SanitizeReconcileText(err.Error()))
		return nil, err
	}

	issueCtx, cancel := context.WithTimeout(ctx, m.acmeIssueTimeout)
	defer cancel()
	issued, err := m.acme.Issue(issueCtx, req)
	if err != nil {
		m.persistCertError(ctx, node.ID, certID, SanitizeReconcileText(err.Error()))
		return nil, err
	}

	return m.persistIssuedCert(ctx, cert, issued)
}

func (m *NodeTLSCertManager) persistIssuedCert(ctx context.Context, existing *store.NodeTLSCert, issued *acme.IssuedCert) (*store.NodeTLSCert, error) {
	if issued == nil || strings.TrimSpace(issued.CertPEM) == "" || strings.TrimSpace(issued.KeyPEM) == "" {
		return nil, fmt.Errorf("%w: ACME returned an empty certificate bundle", ErrNodeTLSCertInvalid)
	}
	keyBytes := []byte(issued.KeyPEM)
	encKey, err := store.EncryptNodeTLSKey(m.box, keyBytes)
	crypto.SecureZero(keyBytes)
	if err != nil {
		return nil, err
	}

	notBefore := extractLeafNotBefore(issued.CertPEM)
	now := m.clock()
	notAfter := issued.NotAfter.UTC()
	status := store.NodeTLSCertStatusValid
	if notAfter.Sub(now) <= m.renewBefore {
		status = store.NodeTLSCertStatusExpiring
	}

	updated, err := m.store.UpdateNodeTLSCert(ctx, &store.NodeTLSCert{
		ID:                existing.ID,
		NodeID:            existing.NodeID,
		Domain:            existing.Domain,
		ChallengeType:     existing.ChallengeType,
		DNSProviderID:     existing.DNSProviderID,
		Status:            status,
		CertPEM:           issued.CertPEM,
		KeyPEMEnc:         encKey,
		NotBefore:         notBefore,
		NotAfter:          &notAfter,
		Issuer:            issued.Issuer,
		FingerprintSHA256: issued.Fingerprint,
		LastError:         "",
		LastRenewedAt:     &now,
	})
	if err != nil {
		return nil, err
	}
	m.resetBackoff(existing.ID)
	m.notifyUpdated(existing.NodeID)
	return updated, nil
}

func extractLeafNotBefore(certPEM string) *time.Time {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil || len(block.Bytes) == 0 {
		return nil
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	v := leaf.NotBefore.UTC().Truncate(time.Microsecond)
	return &v
}

func (m *NodeTLSCertManager) persistCertError(ctx context.Context, nodeID, certID int64, reason string) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultNodeTLSFailureWriteWait)
	defer cancel()
	_ = m.store.UpdateNodeTLSCertStatus(writeCtx, certID, store.NodeTLSCertStatusError, reason)
	if nodeID > 0 {
		m.notifyUpdated(nodeID)
	}
}

func (m *NodeTLSCertManager) buildIssueRequest(ctx context.Context, node store.Node, cert store.NodeTLSCert) (acme.IssueRequest, error) {
	req := acme.IssueRequest{
		Domain:   cert.Domain,
		Provider: acme.ProviderLetsEncrypt,
	}
	switch cert.ChallengeType {
	case store.NodeTLSChallengeDNS01:
		provID := m.effectiveCertDNSProviderID(node, cert)
		if provID == nil || *provID <= 0 {
			return acme.IssueRequest{}, fmt.Errorf("%w: dns01 challenge requires a dns_provider_id on node %q", ErrNodeTLSCertInvalid, node.Name)
		}
		if m.providers == nil {
			return acme.IssueRequest{}, fmt.Errorf("%w: DNS provider resolver is not configured", ErrNodeTLSCertInvalid)
		}
		dnsProv, err := m.providers.ResolveDNSProvider(ctx, *provID)
		if err != nil {
			return acme.IssueRequest{}, err
		}
		txtProv, ok := dnsProv.(ipmgmt.TXTRecordProvider)
		if !ok {
			return acme.IssueRequest{}, fmt.Errorf("%w: provider %d (%s) does not support DNS-01 TXT records", ipmgmt.ErrInvalidConfig, *provID, dnsProv.Kind())
		}
		zoneID, err := m.resolveAndVerifyDNSZoneForProvider(ctx, node, *provID, dnsProv, cert.Domain, true)
		if err != nil {
			return acme.IssueRequest{}, err
		}
		req.Mode = acme.ModeDNS01
		req.DNSProvider = txtProv
		req.DNSZoneID = zoneID
		return req, nil

	case store.NodeTLSChallengeTLSALPN01:
		if err := m.validateALPNChallengePortForNode(ctx, node, cert.Domain); err != nil {
			return acme.IssueRequest{}, err
		}
		mirrorCli, err := m.resolveALPNChallengeClient(node)
		if err != nil {
			return acme.IssueRequest{}, err
		}
		req.Mode = acme.ModeTLSALPN01
		req.InstallALPNChallenge = func(callCtx context.Context, domain, certPEM, keyPEM string, ttlSec int) error {
			_, cerr := mirrorCli.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
				Domain:     domain,
				Action:     proto.ACMEChallengeActionSet,
				ListenMode: proto.MirrorListenModeDedicatedPort,
				ListenPort: 443,
				CertPEM:    certPEM,
				KeyPEM:     keyPEM,
				TTLSec:     ttlSec,
			})
			return cerr
		}
		req.ClearALPNChallenge = func(callCtx context.Context, domain string) error {
			_, cerr := mirrorCli.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
				Domain:     domain,
				Action:     proto.ACMEChallengeActionClear,
				ListenMode: proto.MirrorListenModeDedicatedPort,
				ListenPort: 443,
			})
			return cerr
		}
		return req, nil

	default:
		return acme.IssueRequest{}, fmt.Errorf("%w: unsupported challenge_type %q", ErrNodeTLSCertInvalid, cert.ChallengeType)
	}
}

func (m *NodeTLSCertManager) effectiveCertDNSProviderID(node store.Node, cert store.NodeTLSCert) *int64 {
	if cert.DNSProviderID != nil && *cert.DNSProviderID > 0 {
		return cert.DNSProviderID
	}
	return node.DNSProviderID
}

func (m *NodeTLSCertManager) validateALPNChallengePortForNode(ctx context.Context, node store.Node, domain string) error {
	specs, err := core.ResolveNodeManagedTLSSpecs(m.registry, core.NodeContextFromNode(storeNodeToXrayNodeConfig(node)))
	if err != nil {
		return err
	}
	for _, spec := range specs {
		if spec.Domain == domain {
			return m.validateALPNChallengeForNode(ctx, node, spec)
		}
	}
	return m.validateALPNChallengeForNode(ctx, node, core.ManagedTLSCertSpec{Domain: domain})
}

func (m *NodeTLSCertManager) validateALPNChallengeForNode(ctx context.Context, node store.Node, spec core.ManagedTLSCertSpec) error {
	if spec.CDNPort > 0 && spec.CDNPort != xray.DefaultPublicPort {
		return fmt.Errorf("%w: tls_alpn01 challenge for domain %q requires external port 443 (got cdn_port %d)", ErrNodeTLSCertInvalid, spec.Domain, spec.CDNPort)
	}
	if owner, owned := proxyCoreOwnsTCPPort443(ctx, m.registry, m.store, node); owned {
		return fmt.Errorf(
			"%w: tls_alpn01 challenge for domain %q cannot bind dedicated port 443 because %s already owns TCP port 443; use dns01 or disable/move the port 443 listener",
			ErrNodeTLSCertInvalid,
			spec.Domain,
			owner,
		)
	}
	return nil
}

func proxyCoreOwnsTCPPort443(ctx context.Context, reg *core.Registry, st *store.Store, node store.Node) (string, bool) {
	ct := normalizeNodeCoreType(node.CoreType)
	switch ct {
	case core.CoreTypeNone:
		return "", false
	case core.CoreTypeHAProxy:
		return haproxyOwnsTCPPort443(ctx, st, node)
	default:
		if node.ExitSNIMux {
			return "external SNI proxy (exit_sni_mux=true)", true
		}
		nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
		if owner, owned := checkDriverInboundsOwnTCP443(reg, nc, ct); owned {
			return owner, true
		}
		return coverTLSOwnsTCPPort443(node, ct)
	}
}

func haproxyOwnsTCPPort443(ctx context.Context, st *store.Store, node store.Node) (string, bool) {
	if effectiveNodeMirrorPorts(node).haproxyDefaultPort == xray.DefaultPublicPort {
		return "haproxy", true
	}
	if st == nil || node.ID <= 0 {
		return "", false
	}
	chains, err := st.ListChainsUsingNode(ctx, node.ID, true)
	if err != nil {
		return "", false
	}
	for _, ch := range chains {
		if ch.EntryPort == 0 || ch.EntryPort == xray.DefaultPublicPort {
			return "haproxy chain frontend", true
		}
	}
	return "", false
}

func coverTLSOwnsTCPPort443(node store.Node, coreType string) (string, bool) {
	ports := effectiveNodeMirrorPorts(node)
	if ports.coverTLSPort == xray.DefaultPublicPort ||
		ports.namedCoverTLSPorts[xray.DefaultPublicPort] != "" ||
		ports.namedTransitCoverTLSPorts[xray.DefaultPublicPort] != "" {
		return coreType + " cover_tls_port", true
	}
	return "", false
}

func checkDriverInboundsOwnTCP443(reg *core.Registry, nc core.NodeContext, coreType string) (string, bool) {
	if clientInbs, err := core.ResolveNodeClientInbounds(reg, nc); err == nil {
		for _, inb := range clientInbs {
			if !inb.Enabled || inb.Network == core.InboundNetworkUDP {
				continue
			}
			if inb.BehindSNIMux {
				return "external SNI proxy (exit_sni_mux=true)", true
			}
			if inb.ListenPort == xray.DefaultPublicPort {
				return coreType + " client inbound", true
			}
		}
	}
	if transitInbs, err := core.ResolveNodeTransitInbounds(reg, nc); err == nil {
		for _, tin := range transitInbs {
			if !tin.Enabled || tin.Network == core.InboundNetworkUDP {
				continue
			}
			if tin.ListenPort == xray.DefaultPublicPort {
				return coreType + " transit inbound", true
			}
		}
	}
	return "", false
}

func (m *NodeTLSCertManager) resolveAndVerifyDNSZone(ctx context.Context, node store.Node, domain string, strictListErr bool) (string, error) {
	if node.DNSProviderID == nil || *node.DNSProviderID <= 0 {
		return "", fmt.Errorf("%w: dns01 challenge requires a dns_provider_id on node %q", ErrNodeTLSCertInvalid, node.Name)
	}
	provID := *node.DNSProviderID
	var dnsProv ipmgmt.DNSProvider
	if m.providers != nil {
		resolved, err := m.providers.ResolveDNSProvider(ctx, provID)
		if err != nil {
			return "", err
		}
		if _, ok := resolved.(ipmgmt.TXTRecordProvider); !ok {
			return "", fmt.Errorf("%w: provider %d (%s) does not support DNS-01 TXT records", ipmgmt.ErrInvalidConfig, provID, resolved.Kind())
		}
		dnsProv = resolved
	}
	return m.resolveAndVerifyDNSZoneForProvider(ctx, node, provID, dnsProv, domain, strictListErr)
}

func (m *NodeTLSCertManager) resolveAndVerifyDNSZoneForProvider(
	ctx context.Context,
	node store.Node,
	provID int64,
	dnsProv ipmgmt.DNSProvider,
	domain string,
	strictListErr bool,
) (string, error) {
	provLabel := m.lookupProviderLabel(ctx, provID, dnsProv)
	metaZoneID, metaZoneName := parseNodeDNSZoneMeta(node.DNSProviderMetaJSON)
	zl, hasLister := dnsProv.(ipmgmt.ZoneLister)
	if !hasLister {
		if err := validateNodeMetaZoneOwnership(domain, metaZoneID, metaZoneName, provLabel); err != nil {
			return "", err
		}
		return metaZoneID, nil
	}
	zoneCtx, cancel := context.WithTimeout(ctx, defaultNodeTLSZoneCheckTimeout)
	defer cancel()
	zones, zerr := zl.ListZones(zoneCtx)
	if zerr != nil {
		if !strictListErr && (metaZoneID != "" || metaZoneName != "") {
			if err := validateNodeMetaZoneOwnership(domain, metaZoneID, metaZoneName, provLabel); err != nil {
				return "", err
			}
			return metaZoneID, nil
		}
		return "", fmt.Errorf("%w: list DNS zones for provider %q: %s", ErrNodeTLSCertInvalid, provLabel, SanitizeReconcileText(zerr.Error()))
	}
	matched, ok := matchLongestDNSZone(domain, zones)
	if !ok {
		return "", fmt.Errorf("%w: domain %q does not belong to any DNS zone managed by provider %q", ErrNodeTLSCertInvalid, domain, provLabel)
	}
	return strings.TrimSpace(matched.ID), nil
}

func (m *NodeTLSCertManager) lookupProviderLabel(ctx context.Context, provID int64, dnsProv ipmgmt.DNSProvider) string {
	if m.store != nil {
		if prov, err := m.store.GetProviderByID(ctx, provID); err == nil && prov != nil && strings.TrimSpace(prov.Name) != "" {
			return prov.Name
		}
	}
	if dnsProv != nil && strings.TrimSpace(dnsProv.Kind()) != "" {
		return dnsProv.Kind()
	}
	return fmt.Sprintf("provider-%d", provID)
}

func validateNodeMetaZoneOwnership(domain, metaZoneID, metaZoneName, provLabel string) error {
	_, normZone, err := validateMirrorZoneBinding(domain, metaZoneID, metaZoneName)
	if err == nil {
		return nil
	}
	if metaZoneName != "" && domain != normZone && !strings.HasSuffix(domain, "."+normZone) {
		return fmt.Errorf("%w: domain %q does not belong to any DNS zone managed by provider %q", ErrNodeTLSCertInvalid, domain, provLabel)
	}
	return fmt.Errorf("%w: %s", ErrNodeTLSCertInvalid, SanitizeReconcileText(err.Error()))
}

func matchLongestDNSZone(domain string, zones []ipmgmt.DNSZone) (ipmgmt.DNSZone, bool) {
	canonDomain := strings.Trim(strings.ToLower(strings.TrimSpace(domain)), ".")
	var (
		best    ipmgmt.DNSZone
		bestLen int
		found   bool
	)
	for _, z := range zones {
		zName := strings.Trim(strings.ToLower(strings.TrimSpace(z.Name)), ".")
		if zName == "" {
			continue
		}
		if canonDomain == zName || strings.HasSuffix(canonDomain, "."+zName) {
			if len(zName) > bestLen {
				best = z
				bestLen = len(zName)
				found = true
			}
		}
	}
	return best, found
}

func parseNodeDNSZoneMeta(metaJSON string) (zoneID, zoneName string) {
	trimmed := strings.TrimSpace(metaJSON)
	if trimmed == "" || trimmed == "{}" {
		return "", ""
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(trimmed), &meta); err != nil {
		return "", ""
	}
	return strings.TrimSpace(meta["zone_id"]), strings.TrimSpace(meta["zone_name"])
}

func (m *NodeTLSCertManager) resolveALPNChallengeClient(node store.Node) (MirrorAgentClient, error) {
	if m.clients == nil {
		return nil, fmt.Errorf("%w: agent client factory is not configured", ErrNodeTLSCertInvalid)
	}
	cli, err := m.clients.ClientForNode(node)
	if err != nil {
		return nil, err
	}
	mirrorCli, ok := cli.(MirrorAgentClient)
	if !ok {
		return nil, fmt.Errorf("%w: agent client for node %q does not support ACME TLS-ALPN-01 challenges", ErrNodeTLSCertInvalid, node.Name)
	}
	return mirrorCli, nil
}

func (m *NodeTLSCertManager) syncNodeCerts(ctx context.Context, node store.Node, certs []store.NodeTLSCert, skipCoreReload bool) error {
	if m.clients == nil {
		return fmt.Errorf("%w: agent client factory is not configured", ErrNodeTLSCertInvalid)
	}
	cli, err := m.clients.ClientForNode(node)
	if err != nil {
		return err
	}
	tlsCli, ok := cli.(TLSCertAgentClient)
	if !ok {
		return fmt.Errorf("%w: agent client for node %q does not support /agent/v1/tls-certs/sync", ErrNodeTLSCertInvalid, node.Name)
	}

	syncMu := m.nodeSyncLock(node.ID)
	syncMu.Lock()
	defer syncMu.Unlock()

	items := make([]proto.TLSCertSyncItem, 0, len(certs))
	for _, c := range certs {
		if strings.TrimSpace(c.CertPEM) == "" || len(c.KeyPEMEnc) == 0 {
			continue
		}
		keyBytes, derr := store.DecryptNodeTLSKey(m.box, c.KeyPEMEnc)
		if derr != nil {
			return fmt.Errorf("decrypt tls key for %s: %w", c.Domain, derr)
		}
		keyStr := string(keyBytes)
		crypto.SecureZero(keyBytes)
		items = append(items, proto.TLSCertSyncItem{
			Domain:  c.Domain,
			CertPEM: c.CertPEM,
			KeyPEM:  keyStr,
		})
	}

	rpcCtx, cancel := context.WithTimeout(ctx, defaultNodeTLSSyncTimeout)
	defer cancel()
	resp, err := tlsCli.SyncTLSCerts(rpcCtx, &proto.SyncTLSCertsRequest{
		Certs:          items,
		SkipCoreReload: skipCoreReload,
	})
	if err != nil {
		return err
	}
	if resp != nil && !skipCoreReload && resp.CoreReloadError != "" {
		return fmt.Errorf("agent reloaded tls certs with core reload error: %s", resp.CoreReloadError)
	}
	return nil
}

// RunRenewalLoop periodically scans node_tls_certs for expiring or pending certificates
// and renews them with per-cert serialization and exponential backoff.
func (m *NodeTLSCertManager) RunRenewalLoop(ctx context.Context) {
	ticker := time.NewTicker(m.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.RunRenewalPass(ctx)
		}
	}
}

// RunRenewalPass executes one deterministic renewal scan across all stored node_tls_certs rows.
func (m *NodeTLSCertManager) RunRenewalPass(ctx context.Context) {
	certs, err := m.store.ListAllNodeTLSCerts(ctx)
	if err != nil || len(certs) == 0 {
		return
	}
	nodes, err := m.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		return
	}
	enabledNodes := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		enabledNodes[n.ID] = n
	}

	now := m.clock()
	renewedNodes := make(map[int64]store.Node)
	for _, cert := range certs {
		if ctx.Err() != nil {
			return
		}
		node, ok := enabledNodes[cert.NodeID]
		if !ok {
			continue
		}
		m.refreshExpiringStatus(ctx, cert, now)
		if !m.shouldAttemptScheduledRenew(cert, now) {
			continue
		}
		if _, rerr := m.issueAndPersistCert(ctx, node, cert.ID); rerr != nil {
			m.recordBackoff(cert.ID, now)
			m.logger.Warn("managed node TLS cert renewal failed",
				"node_id", node.ID,
				"cert_id", cert.ID,
				"domain", cert.Domain,
				"err", SanitizeReconcileText(rerr.Error()),
			)
			continue
		}
		renewedNodes[node.ID] = node
	}

	for _, node := range renewedNodes {
		nodeCerts, lerr := m.store.ListNodeTLSCerts(ctx, node.ID)
		if lerr != nil {
			continue
		}
		if serr := m.syncNodeCerts(ctx, node, nodeCerts, false); serr != nil {
			m.logger.Warn("sync renewed node TLS certs to agent failed",
				"node_id", node.ID,
				"err", SanitizeReconcileText(serr.Error()),
			)
		}
	}
}

func (m *NodeTLSCertManager) refreshExpiringStatus(ctx context.Context, cert store.NodeTLSCert, now time.Time) {
	if cert.Status != store.NodeTLSCertStatusValid || cert.NotAfter == nil {
		return
	}
	if cert.NotAfter.Sub(now) <= m.renewBefore {
		_ = m.store.UpdateNodeTLSCertStatus(ctx, cert.ID, store.NodeTLSCertStatusExpiring, cert.LastError)
	}
}

func (m *NodeTLSCertManager) shouldAttemptScheduledRenew(cert store.NodeTLSCert, now time.Time) bool {
	due := strings.TrimSpace(cert.CertPEM) == "" ||
		len(cert.KeyPEMEnc) == 0 ||
		cert.NotAfter == nil ||
		cert.NotAfter.Sub(now) <= m.renewBefore
	if !due {
		return false
	}
	m.backoffMu.Lock()
	defer m.backoffMu.Unlock()
	if st, ok := m.backoffByID[cert.ID]; ok && now.Before(st.nextAttempt) {
		return false
	}
	return true
}

func (m *NodeTLSCertManager) recordBackoff(certID int64, now time.Time) {
	m.backoffMu.Lock()
	defer m.backoffMu.Unlock()

	st := m.backoffByID[certID]
	st.failures++
	delay := m.renewBackoffMin
	for i := 1; i < st.failures; i++ {
		if delay >= m.renewBackoffMax/2 {
			delay = m.renewBackoffMax
			break
		}
		delay *= 2
	}
	if delay > m.renewBackoffMax {
		delay = m.renewBackoffMax
	}
	st.nextAttempt = now.Add(delay)
	m.backoffByID[certID] = st
}

func (m *NodeTLSCertManager) resetBackoff(certID int64) {
	m.backoffMu.Lock()
	delete(m.backoffByID, certID)
	m.backoffMu.Unlock()
}

func (m *NodeTLSCertManager) notifyUpdated(nodeID int64) {
	if m.onCertsUpdated != nil {
		m.onCertsUpdated(nodeID)
	}
}
