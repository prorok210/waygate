package certs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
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
	defaultPublicHTTPSPort         = 443
)

// ErrNodeTLSCertInvalid indicates invalid arguments or missing prerequisites for ACME issuance/renewal.
var ErrNodeTLSCertInvalid = errors.New("certs: invalid managed TLS certificate request")

// DesiredNodeTLSSpec is the core-agnostic specification for one managed ACME certificate on a node.
type DesiredNodeTLSSpec struct {
	Domain        string
	ChallengeType string
	CDNPort       int
}

// NodeTLSSpecResolver extracts desired managed ACME specs from a node's core configuration.
type NodeTLSSpecResolver func(node store.Node) ([]DesiredNodeTLSSpec, error)

// Port443ConflictChecker reports whether an active proxy core/listener on node occupies TCP :443.
type Port443ConflictChecker func(ctx context.Context, node store.Node) (owner string, owned bool)

// DNSProviderResolver resolves configured DNS providers by database ID.
type DNSProviderResolver interface {
	ResolveDNSProvider(ctx context.Context, providerID int64) (ipmgmt.DNSProvider, error)
}

// ALPNChallengeAgent pushes/clears ephemeral TLS-ALPN-01 challenge certificates on a node agent.
type ALPNChallengeAgent interface {
	SetMirrorACMEChallenge(ctx context.Context, req *proto.MirrorACMEChallengeRequest) (*proto.MirrorACMEChallengeResponse, error)
}

// TLSCertSyncAgent pushes persisted managed TLS bundles to a node agent.
type TLSCertSyncAgent interface {
	SyncTLSCerts(ctx context.Context, req *proto.SyncTLSCertsRequest) (*proto.SyncTLSCertsResponse, error)
}

// NodeAgentResolver resolves agent RPC capabilities for a given node.
type NodeAgentResolver interface {
	ResolveALPNChallengeAgent(node store.Node) (ALPNChallengeAgent, error)
	ResolveTLSCertSyncAgent(node store.Node) (TLSCertSyncAgent, error)
}

// NodeTLSManagerConfig configures the unified control-plane managed ACME TLS certificate manager.
type NodeTLSManagerConfig struct {
	Store             *store.Store
	Box               *crypto.Box
	Agents            NodeAgentResolver
	Providers         DNSProviderResolver
	ACME              Issuer
	ResolveSpecs      NodeTLSSpecResolver
	CheckPort443Owner Port443ConflictChecker
	RenewBefore       time.Duration
	CheckInterval     time.Duration
	ACMEIssueTimeout  time.Duration
	RenewBackoffMin   time.Duration
	RenewBackoffMax   time.Duration
	OnCertsUpdated    func(nodeID int64)
	Clock             func() time.Time
	Logger            *slog.Logger
}

// NodeTLSManager reconciles node-scoped managed ACME TLS certificates across any proxy core,
// issues/renews via certs.Issuer, seals private keys in PostgreSQL, syncs bundles to agents,
// emits accurate SSE update callbacks, and evicts all per-cert/per-node lock and backoff maps.
type NodeTLSManager struct {
	store             *store.Store
	box               *crypto.Box
	agents            NodeAgentResolver
	providers         DNSProviderResolver
	acme              Issuer
	resolveSpecs      NodeTLSSpecResolver
	checkPort443Owner Port443ConflictChecker
	renewBefore       time.Duration
	checkInterval     time.Duration
	acmeIssueTimeout  time.Duration
	onCertsUpdated    func(nodeID int64)
	clock             func() time.Time
	logger            *slog.Logger

	certLocks     *KeyedLocker
	nodeSyncLocks *KeyedLocker
	backoff       *BackoffTracker
}

// NewNodeTLSManager validates cfg and constructs a unified core-agnostic NodeTLSManager.
func NewNodeTLSManager(cfg NodeTLSManagerConfig) (*NodeTLSManager, error) {
	if cfg.Store == nil || cfg.Box == nil {
		return nil, fmt.Errorf("%w: store and crypto box are required", ErrInvalidConfig)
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

	return &NodeTLSManager{
		store:             cfg.Store,
		box:               cfg.Box,
		agents:            cfg.Agents,
		providers:         cfg.Providers,
		acme:              cfg.ACME,
		resolveSpecs:      cfg.ResolveSpecs,
		checkPort443Owner: cfg.CheckPort443Owner,
		renewBefore:       renewBefore,
		checkInterval:     checkInterval,
		acmeIssueTimeout:  issueTimeout,
		onCertsUpdated:    cfg.OnCertsUpdated,
		clock:             clock,
		logger:            logger,
		certLocks:         NewKeyedLocker(),
		nodeSyncLocks:     NewKeyedLocker(),
		backoff:           NewBackoffTracker(backoffMin, backoffMax),
	}, nil
}

func positiveDurationOr(v, fallback time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return fallback
}

// ACMEIssueTimeout returns the configured per-certificate ACME issuance timeout.
func (m *NodeTLSManager) ACMEIssueTimeout() time.Duration {
	if m == nil || m.acmeIssueTimeout <= 0 {
		return defaultNodeTLSIssueTimeout
	}
	return m.acmeIssueTimeout
}

// EvictNode prunes in-memory backoff entries for certificates that no longer exist in PostgreSQL
// (for example after a node is deleted with ON DELETE CASCADE). Per-cert and per-node mutexes
// are ref-counted via KeyedLocker and auto-evict immediately when unlocked.
func (m *NodeTLSManager) EvictNode(ctx context.Context, _ int64) {
	if m == nil || m.store == nil {
		return
	}
	m.pruneStaleBackoff(ctx)
}

// BackoffEntriesCount returns the number of currently tracked per-certificate backoff entries.
func (m *NodeTLSManager) BackoffEntriesCount() int {
	if m == nil {
		return 0
	}
	return m.backoff.Len()
}

// ActiveLockCount returns the sum of currently held/contended cert and node sync lock entries.
func (m *NodeTLSManager) ActiveLockCount() int {
	if m == nil {
		return 0
	}
	return m.certLocks.Len() + m.nodeSyncLocks.Len()
}

func (m *NodeTLSManager) resolveDesiredSpecs(node store.Node) ([]DesiredNodeTLSSpec, error) {
	if m.resolveSpecs == nil {
		return nil, nil
	}
	return m.resolveSpecs(node)
}

// ValidateNodeManagedTLSCerts validates managed ACME TLS prerequisites for a candidate node
// configuration, enforcing DNS provider & zone ownership (DNS-01) and port 443 constraints (TLS-ALPN-01).
func (m *NodeTLSManager) ValidateNodeManagedTLSCerts(ctx context.Context, node store.Node) error {
	specs, err := m.resolveDesiredSpecs(node)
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
// and prunes obsolete domain rows for that node, cleaning stale backoff state and emitting SSE on change.
func (m *NodeTLSManager) ReconcileNodeDesiredCerts(ctx context.Context, node store.Node) ([]store.NodeTLSCert, int64, error) {
	if node.ID <= 0 {
		return nil, 0, fmt.Errorf("%w: positive node id is required", ErrNodeTLSCertInvalid)
	}
	specs, err := m.resolveDesiredSpecs(node)
	if err != nil {
		return nil, 0, err
	}

	existingByDomain := m.loadExistingCertMap(ctx, node.ID)
	keepDomains, keepSet, changed, err := m.upsertDesiredCertSpecs(ctx, node, specs, existingByDomain)
	if err != nil {
		return nil, 0, err
	}

	pruned, err := m.store.PruneNodeTLSCertsExceptDomains(ctx, node.ID, keepDomains)
	if err != nil {
		return nil, 0, err
	}
	if pruned > 0 {
		m.resetPrunedBackoff(existingByDomain, keepSet)
		changed = true
	}
	if changed {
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

func (m *NodeTLSManager) loadExistingCertMap(ctx context.Context, nodeID int64) map[string]store.NodeTLSCert {
	existingCerts, _ := m.store.ListNodeTLSCerts(ctx, nodeID)
	byDomain := make(map[string]store.NodeTLSCert, len(existingCerts))
	for _, c := range existingCerts {
		byDomain[c.Domain] = c
	}
	return byDomain
}

func (m *NodeTLSManager) upsertDesiredCertSpecs(
	ctx context.Context,
	node store.Node,
	specs []DesiredNodeTLSSpec,
	existingByDomain map[string]store.NodeTLSCert,
) ([]string, map[string]struct{}, bool, error) {
	keepDomains := make([]string, 0, len(specs))
	keepSet := make(map[string]struct{}, len(specs))
	changed := false
	for _, spec := range specs {
		keepDomains = append(keepDomains, spec.Domain)
		keepSet[spec.Domain] = struct{}{}
		var dnsProvID *int64
		if spec.ChallengeType == store.NodeTLSChallengeDNS01 && node.DNSProviderID != nil {
			id := *node.DNSProviderID
			dnsProvID = &id
		}
		if prev, exists := existingByDomain[spec.Domain]; !exists || prev.ChallengeType != spec.ChallengeType {
			changed = true
		}
		if _, uerr := m.store.UpsertNodeTLSCert(ctx, &store.NodeTLSCert{
			NodeID:        node.ID,
			Domain:        spec.Domain,
			ChallengeType: spec.ChallengeType,
			DNSProviderID: dnsProvID,
			Status:        store.NodeTLSCertStatusPending,
		}); uerr != nil {
			return nil, nil, false, uerr
		}
	}
	return keepDomains, keepSet, changed, nil
}

func (m *NodeTLSManager) resetPrunedBackoff(existingByDomain map[string]store.NodeTLSCert, keepSet map[string]struct{}) {
	for domain, prev := range existingByDomain {
		if _, kept := keepSet[domain]; !kept {
			m.backoff.Reset(prev.ID)
		}
	}
}

// EnsureNodeCertsIssued reconciles desired node_tls_certs rows and issues any missing
// or expired certificates via ACME without holding cluster sync locks.
func (m *NodeTLSManager) EnsureNodeCertsIssued(ctx context.Context, node store.Node) (int64, error) {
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
func (m *NodeTLSManager) SyncNodeCertsFromStore(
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
func (m *NodeTLSManager) EnsureAndSyncNodeCerts(ctx context.Context, node store.Node, skipCoreReload bool) error {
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
	return c.NotAfter != nil && c.NotAfter.After(now)
}

// ListNodeCerts returns the node's managed TLS certificates with effective expiry status computed.
func (m *NodeTLSManager) ListNodeCerts(ctx context.Context, nodeID int64) ([]store.NodeTLSCert, error) {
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

// EffectiveStatus returns normalized status taking renewal threshold and expiry into account.
func (m *NodeTLSManager) EffectiveStatus(c store.NodeTLSCert, now time.Time) string {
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
func (m *NodeTLSManager) RenewNodeCert(ctx context.Context, nodeID, certID int64) (*store.NodeTLSCert, error) {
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
		reason := SanitizeText(serr.Error(), 240)
		_ = m.store.UpdateNodeTLSCertStatus(ctx, cert.ID, store.NodeTLSCertStatusError, reason)
		m.notifyUpdated(node.ID)
		return nil, serr
	}
	m.notifyUpdated(node.ID)
	return updated, nil
}

func (m *NodeTLSManager) issueAndPersistCert(ctx context.Context, node store.Node, certID int64) (*store.NodeTLSCert, error) {
	unlock := m.certLocks.Lock(certID)
	defer unlock()

	cert, err := m.store.GetNodeTLSCert(ctx, certID)
	if err != nil {
		return nil, err
	}
	if m.acme == nil {
		err = fmt.Errorf("%w: ACME manager is not configured", ErrNodeTLSCertInvalid)
		m.persistCertError(ctx, node.ID, certID, SanitizeText(err.Error(), 240))
		return nil, err
	}

	req, err := m.buildIssueRequest(ctx, node, *cert)
	if err != nil {
		m.persistCertError(ctx, node.ID, certID, SanitizeText(err.Error(), 240))
		return nil, err
	}

	issueCtx, cancel := context.WithTimeout(ctx, m.acmeIssueTimeout)
	defer cancel()
	issued, err := m.acme.Issue(issueCtx, req)
	if err != nil {
		m.persistCertError(ctx, node.ID, certID, SanitizeText(err.Error(), 240))
		return nil, err
	}

	return m.persistIssuedCert(ctx, cert, issued)
}

func (m *NodeTLSManager) persistIssuedCert(ctx context.Context, existing *store.NodeTLSCert, issued *IssuedCert) (*store.NodeTLSCert, error) {
	if issued == nil {
		return nil, fmt.Errorf("%w: ACME returned an empty certificate bundle", ErrNodeTLSCertInvalid)
	}
	defer issued.ZeroKey()
	if strings.TrimSpace(issued.CertPEM) == "" || len(strings.TrimSpace(string(issued.KeyPEM))) == 0 {
		return nil, fmt.Errorf("%w: ACME returned an empty certificate bundle", ErrNodeTLSCertInvalid)
	}

	encKey, err := store.EncryptNodeTLSKeyForRow(m.box, existing.ID, issued.KeyPEM)
	issued.ZeroKey()
	if err != nil {
		return nil, err
	}

	notBefore := ExtractLeafNotBefore(issued.CertPEM)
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
	m.backoff.Reset(existing.ID)
	m.notifyUpdated(existing.NodeID)
	return updated, nil
}

func (m *NodeTLSManager) persistCertError(ctx context.Context, nodeID, certID int64, reason string) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultNodeTLSFailureWriteWait)
	defer cancel()
	_ = m.store.UpdateNodeTLSCertStatus(writeCtx, certID, store.NodeTLSCertStatusError, reason)
	if nodeID > 0 {
		m.notifyUpdated(nodeID)
	}
}

func (m *NodeTLSManager) buildIssueRequest(ctx context.Context, node store.Node, cert store.NodeTLSCert) (IssueRequest, error) {
	req := IssueRequest{
		Domain:   cert.Domain,
		Provider: ProviderLetsEncrypt,
	}
	switch cert.ChallengeType {
	case store.NodeTLSChallengeDNS01:
		return m.buildDNS01IssueRequest(ctx, node, cert, req)
	case store.NodeTLSChallengeTLSALPN01:
		return m.buildALPN01IssueRequest(ctx, node, cert, req)
	default:
		return IssueRequest{}, fmt.Errorf("%w: unsupported challenge_type %q", ErrNodeTLSCertInvalid, cert.ChallengeType)
	}
}

func (m *NodeTLSManager) buildDNS01IssueRequest(
	ctx context.Context,
	node store.Node,
	cert store.NodeTLSCert,
	req IssueRequest,
) (IssueRequest, error) {
	provID := effectiveCertDNSProviderID(node, cert)
	if provID == nil || *provID <= 0 {
		return IssueRequest{}, fmt.Errorf("%w: dns01 challenge requires a dns_provider_id on node %q", ErrNodeTLSCertInvalid, node.Name)
	}
	if m.providers == nil {
		return IssueRequest{}, fmt.Errorf("%w: DNS provider resolver is not configured", ErrNodeTLSCertInvalid)
	}
	dnsProv, err := m.providers.ResolveDNSProvider(ctx, *provID)
	if err != nil {
		return IssueRequest{}, err
	}
	txtProv, ok := dnsProv.(ipmgmt.TXTRecordProvider)
	if !ok {
		return IssueRequest{}, fmt.Errorf("%w: provider %d (%s) does not support DNS-01 TXT records", ipmgmt.ErrInvalidConfig, *provID, dnsProv.Kind())
	}
	zoneID, err := m.resolveAndVerifyDNSZoneForProvider(ctx, node, *provID, dnsProv, cert.Domain, true)
	if err != nil {
		return IssueRequest{}, err
	}
	req.Mode = ModeDNS01
	req.DNSProvider = txtProv
	req.DNSZoneID = zoneID
	return req, nil
}

func (m *NodeTLSManager) buildALPN01IssueRequest(
	ctx context.Context,
	node store.Node,
	cert store.NodeTLSCert,
	req IssueRequest,
) (IssueRequest, error) {
	if err := m.validateALPNChallengePortForNode(ctx, node, cert.Domain); err != nil {
		return IssueRequest{}, err
	}
	if m.agents == nil {
		return IssueRequest{}, fmt.Errorf("%w: agent client factory is not configured", ErrNodeTLSCertInvalid)
	}
	alpnAgent, err := m.agents.ResolveALPNChallengeAgent(node)
	if err != nil {
		return IssueRequest{}, err
	}
	req.Mode = ModeTLSALPN01
	req.InstallALPNChallenge = func(callCtx context.Context, domain, certPEM, keyPEM string, ttlSec int) error {
		_, cerr := alpnAgent.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
			Domain:     domain,
			Action:     proto.ACMEChallengeActionSet,
			ListenMode: proto.MirrorListenModeDedicatedPort,
			ListenPort: defaultPublicHTTPSPort,
			CertPEM:    certPEM,
			KeyPEM:     keyPEM,
			TTLSec:     ttlSec,
		})
		return cerr
	}
	req.ClearALPNChallenge = func(callCtx context.Context, domain string) error {
		_, cerr := alpnAgent.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
			Domain:     domain,
			Action:     proto.ACMEChallengeActionClear,
			ListenMode: proto.MirrorListenModeDedicatedPort,
			ListenPort: defaultPublicHTTPSPort,
		})
		return cerr
	}
	return req, nil
}

func effectiveCertDNSProviderID(node store.Node, cert store.NodeTLSCert) *int64 {
	if cert.DNSProviderID != nil && *cert.DNSProviderID > 0 {
		return cert.DNSProviderID
	}
	return node.DNSProviderID
}

func (m *NodeTLSManager) validateALPNChallengePortForNode(ctx context.Context, node store.Node, domain string) error {
	specs, err := m.resolveDesiredSpecs(node)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		if spec.Domain == domain {
			return m.validateALPNChallengeForNode(ctx, node, spec)
		}
	}
	return m.validateALPNChallengeForNode(ctx, node, DesiredNodeTLSSpec{Domain: domain})
}

func (m *NodeTLSManager) validateALPNChallengeForNode(ctx context.Context, node store.Node, spec DesiredNodeTLSSpec) error {
	if spec.CDNPort > 0 && spec.CDNPort != defaultPublicHTTPSPort {
		return fmt.Errorf("%w: tls_alpn01 challenge for domain %q requires external port 443 (got cdn_port %d)", ErrNodeTLSCertInvalid, spec.Domain, spec.CDNPort)
	}
	if m.checkPort443Owner != nil {
		if owner, owned := m.checkPort443Owner(ctx, node); owned {
			return fmt.Errorf(
				"%w: tls_alpn01 challenge for domain %q cannot bind dedicated port 443 because %s already owns TCP port 443; use dns01 or disable/move the port 443 listener",
				ErrNodeTLSCertInvalid,
				spec.Domain,
				owner,
			)
		}
	}
	return nil
}

func (m *NodeTLSManager) resolveAndVerifyDNSZone(ctx context.Context, node store.Node, domain string, strictListErr bool) (string, error) {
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

func (m *NodeTLSManager) resolveAndVerifyDNSZoneForProvider(
	ctx context.Context,
	node store.Node,
	provID int64,
	dnsProv ipmgmt.DNSProvider,
	domain string,
	strictListErr bool,
) (string, error) {
	provLabel := m.lookupProviderLabel(ctx, provID, dnsProv)
	metaZoneID, metaZoneName := ParseNodeDNSZoneMeta(node.DNSProviderMetaJSON)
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
		return "", fmt.Errorf("%w: list DNS zones for provider %q: %s", ErrNodeTLSCertInvalid, provLabel, SanitizeText(zerr.Error(), 240))
	}
	matched, ok := MatchLongestDNSZone(domain, zones)
	if !ok {
		return "", fmt.Errorf("%w: domain %q does not belong to any DNS zone managed by provider %q", ErrNodeTLSCertInvalid, domain, provLabel)
	}
	return strings.TrimSpace(matched.ID), nil
}

func (m *NodeTLSManager) lookupProviderLabel(ctx context.Context, provID int64, dnsProv ipmgmt.DNSProvider) string {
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
	_, normZone, err := ValidateZoneBinding(domain, metaZoneID, metaZoneName)
	if err == nil {
		return nil
	}
	canonDomain := NormalizeDomain(domain)
	if metaZoneName != "" && canonDomain != normZone && !strings.HasSuffix(canonDomain, "."+normZone) {
		return fmt.Errorf("%w: domain %q does not belong to any DNS zone managed by provider %q", ErrNodeTLSCertInvalid, domain, provLabel)
	}
	return fmt.Errorf("%w: %s", ErrNodeTLSCertInvalid, SanitizeText(err.Error(), 240))
}

func (m *NodeTLSManager) syncNodeCerts(ctx context.Context, node store.Node, certs []store.NodeTLSCert, skipCoreReload bool) error {
	if m.agents == nil {
		return fmt.Errorf("%w: agent client factory is not configured", ErrNodeTLSCertInvalid)
	}
	tlsCli, err := m.agents.ResolveTLSCertSyncAgent(node)
	if err != nil {
		return err
	}

	unlock := m.nodeSyncLocks.Lock(node.ID)
	defer unlock()

	items := make([]proto.TLSCertSyncItem, 0, len(certs))
	for _, c := range certs {
		if strings.TrimSpace(c.CertPEM) == "" || len(c.KeyPEMEnc) == 0 {
			continue
		}
		keyBytes, derr := store.DecryptNodeTLSKeyForRow(m.box, c.ID, c.KeyPEMEnc)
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
func (m *NodeTLSManager) RunRenewalLoop(ctx context.Context) {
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

// RunRenewalPass executes one deterministic renewal scan across all stored node_tls_certs rows
// and prunes backoff entries belonging to deleted certificates.
func (m *NodeTLSManager) RunRenewalPass(ctx context.Context) {
	certs, err := m.store.ListAllNodeTLSCerts(ctx)
	if err != nil {
		return
	}
	liveIDs := make(map[int64]struct{}, len(certs))
	for _, c := range certs {
		liveIDs[c.ID] = struct{}{}
	}
	m.backoff.PruneExcept(liveIDs)
	if len(certs) == 0 {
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
			m.backoff.RecordFailure(cert.ID, now)
			m.logger.Warn("managed node TLS cert renewal failed",
				"node_id", node.ID,
				"cert_id", cert.ID,
				"domain", cert.Domain,
				"err", SanitizeText(rerr.Error(), 240),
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
				"err", SanitizeText(serr.Error(), 240),
			)
		}
	}
}

func (m *NodeTLSManager) pruneStaleBackoff(ctx context.Context) {
	certs, err := m.store.ListAllNodeTLSCerts(ctx)
	if err != nil {
		return
	}
	liveIDs := make(map[int64]struct{}, len(certs))
	for _, c := range certs {
		liveIDs[c.ID] = struct{}{}
	}
	m.backoff.PruneExcept(liveIDs)
}

func (m *NodeTLSManager) refreshExpiringStatus(ctx context.Context, cert store.NodeTLSCert, now time.Time) {
	if cert.Status != store.NodeTLSCertStatusValid || cert.NotAfter == nil {
		return
	}
	if cert.NotAfter.Sub(now) <= m.renewBefore {
		if err := m.store.UpdateNodeTLSCertStatus(ctx, cert.ID, store.NodeTLSCertStatusExpiring, cert.LastError); err == nil {
			m.notifyUpdated(cert.NodeID)
		}
	}
}

func (m *NodeTLSManager) shouldAttemptScheduledRenew(cert store.NodeTLSCert, now time.Time) bool {
	due := strings.TrimSpace(cert.CertPEM) == "" ||
		len(cert.KeyPEMEnc) == 0 ||
		cert.NotAfter == nil ||
		cert.NotAfter.Sub(now) <= m.renewBefore
	if !due {
		return false
	}
	return m.backoff.Allow(cert.ID, now)
}

func (m *NodeTLSManager) notifyUpdated(nodeID int64) {
	if m.onCertsUpdated != nil {
		m.onCertsUpdated(nodeID)
	}
}
