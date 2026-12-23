package sync

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const defaultNodeTLSIssueTimeout = 150 * time.Second

// ErrNodeTLSCertInvalid indicates invalid arguments or missing prerequisites for ACME issuance/renewal.
var ErrNodeTLSCertInvalid = certs.ErrNodeTLSCertInvalid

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

// NodeTLSCertManager is the thin sync-layer adapter over certs.NodeTLSManager that wires
// CoreDriver managed-TLS spec resolution, TCP :443 ownership inspection, and AgentClientFactory.
type NodeTLSCertManager struct {
	inner *certs.NodeTLSManager
}

type syncNodeAgentResolver struct {
	clients AgentClientFactory
}

func (r syncNodeAgentResolver) ResolveALPNChallengeAgent(node store.Node) (certs.ALPNChallengeAgent, error) {
	if r.clients == nil {
		return nil, fmt.Errorf("%w: agent client factory is not configured", ErrNodeTLSCertInvalid)
	}
	cli, err := r.clients.ClientForNode(node)
	if err != nil {
		return nil, err
	}
	mirrorCli, ok := cli.(MirrorAgentClient)
	if !ok {
		return nil, fmt.Errorf("%w: agent client for node %q does not support ACME TLS-ALPN-01 challenges", ErrNodeTLSCertInvalid, node.Name)
	}
	return mirrorCli, nil
}

func (r syncNodeAgentResolver) ResolveTLSCertSyncAgent(node store.Node) (certs.TLSCertSyncAgent, error) {
	if r.clients == nil {
		return nil, fmt.Errorf("%w: agent client factory is not configured", ErrNodeTLSCertInvalid)
	}
	cli, err := r.clients.ClientForNode(node)
	if err != nil {
		return nil, err
	}
	tlsCli, ok := cli.(TLSCertAgentClient)
	if !ok {
		return nil, fmt.Errorf("%w: agent client for node %q does not support /agent/v1/tls-certs/sync", ErrNodeTLSCertInvalid, node.Name)
	}
	return tlsCli, nil
}

// NewNodeTLSCertManager validates cfg and constructs a core-agnostic NodeTLSCertManager
// backed by internal/certs.NodeTLSManager.
func NewNodeTLSCertManager(cfg NodeTLSCertManagerConfig) (*NodeTLSCertManager, error) {
	if cfg.Store == nil || cfg.Box == nil {
		return nil, fmt.Errorf("%w: store and crypto box are required", ErrInvalidConfig)
	}
	reg := cfg.Registry
	if reg == nil {
		reg = driver.DefaultRegistry()
	}

	var agentResolver certs.NodeAgentResolver
	if cfg.Clients != nil {
		agentResolver = syncNodeAgentResolver{clients: cfg.Clients}
	}

	inner, err := certs.NewNodeTLSManager(certs.NodeTLSManagerConfig{
		Store:     cfg.Store,
		Box:       cfg.Box,
		Agents:    agentResolver,
		Providers: cfg.Providers,
		ACME:      cfg.ACME,
		ResolveSpecs: func(node store.Node) ([]certs.DesiredNodeTLSSpec, error) {
			nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
			rawSpecs, serr := core.ResolveNodeManagedTLSSpecs(reg, nc)
			if serr != nil {
				return nil, serr
			}
			out := make([]certs.DesiredNodeTLSSpec, len(rawSpecs))
			for i, s := range rawSpecs {
				out[i] = certs.DesiredNodeTLSSpec{
					Domain:        s.Domain,
					ChallengeType: s.ChallengeType,
					CDNPort:       s.CDNPort,
				}
			}
			return out, nil
		},
		CheckPort443Owner: func(ctx context.Context, node store.Node) (string, bool) {
			return proxyCoreOwnsTCPPort443(ctx, reg, cfg.Store, node)
		},
		RenewBefore:      cfg.RenewBefore,
		CheckInterval:    cfg.CheckInterval,
		ACMEIssueTimeout: cfg.ACMEIssueTimeout,
		RenewBackoffMin:  cfg.RenewBackoffMin,
		RenewBackoffMax:  cfg.RenewBackoffMax,
		OnCertsUpdated:   cfg.OnCertsUpdated,
		Clock:            cfg.Clock,
		Logger:           cfg.Logger,
	})
	if err != nil {
		return nil, err
	}
	return &NodeTLSCertManager{inner: inner}, nil
}

func storeNodeToXrayNodeConfig(n store.Node) topology.NodeConfig {
	return topology.NodeConfig{
		ID:               n.ID,
		Name:             n.Name,
		CoreType:         normalizeNodeCoreType(n.CoreType),
		CoreConfigJSON:   n.CoreConfigJSON,
		ConfigMode:       normalizeNodeConfigMode(n.ConfigMode),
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

func minimalXrayNodeConfig(n store.Node) topology.NodeConfig {
	return storeNodeToXrayNodeConfig(n)
}

// ACMEIssueTimeout returns the configured per-certificate ACME issuance timeout.
func (m *NodeTLSCertManager) ACMEIssueTimeout() time.Duration {
	if m == nil || m.inner == nil {
		return defaultNodeTLSIssueTimeout
	}
	return m.inner.ACMEIssueTimeout()
}

// ValidateNodeManagedTLSCerts validates managed ACME TLS prerequisites for a candidate node configuration.
func (m *NodeTLSCertManager) ValidateNodeManagedTLSCerts(ctx context.Context, node store.Node) error {
	return m.inner.ValidateNodeManagedTLSCerts(ctx, node)
}

// ReconcileNodeDesiredCerts ensures node_tls_certs rows match node's configured managed_acme domains.
func (m *NodeTLSCertManager) ReconcileNodeDesiredCerts(ctx context.Context, node store.Node) ([]store.NodeTLSCert, int64, error) {
	return m.inner.ReconcileNodeDesiredCerts(ctx, node)
}

// EnsureNodeCertsIssued reconciles desired rows and issues missing/expired certs without holding syncMu.
func (m *NodeTLSCertManager) EnsureNodeCertsIssued(ctx context.Context, node store.Node) (int64, error) {
	return m.inner.EnsureNodeCertsIssued(ctx, node)
}

// SyncNodeCertsFromStore pushes already-issued active certificates from PostgreSQL to the agent.
func (m *NodeTLSCertManager) SyncNodeCertsFromStore(
	ctx context.Context,
	node store.Node,
	skipCoreReload bool,
	syncIfEmpty bool,
) error {
	return m.inner.SyncNodeCertsFromStore(ctx, node, skipCoreReload, syncIfEmpty)
}

// EnsureAndSyncNodeCerts reconciles desired rows, issues missing/expired certs, and syncs active bundles.
func (m *NodeTLSCertManager) EnsureAndSyncNodeCerts(ctx context.Context, node store.Node, skipCoreReload bool) error {
	return m.inner.EnsureAndSyncNodeCerts(ctx, node, skipCoreReload)
}

// ListNodeCerts returns the node's managed TLS certificates with effective expiry status computed.
func (m *NodeTLSCertManager) ListNodeCerts(ctx context.Context, nodeID int64) ([]store.NodeTLSCert, error) {
	return m.inner.ListNodeCerts(ctx, nodeID)
}

// EffectiveStatus returns normalized status taking 30-day renewal threshold and expiry into account.
func (m *NodeTLSCertManager) EffectiveStatus(c store.NodeTLSCert, now time.Time) string {
	return m.inner.EffectiveStatus(c, now)
}

// RenewNodeCert manually triggers ACME issuance/renewal for one node certificate and syncs to agent.
func (m *NodeTLSCertManager) RenewNodeCert(ctx context.Context, nodeID, certID int64) (*store.NodeTLSCert, error) {
	return m.inner.RenewNodeCert(ctx, nodeID, certID)
}

// RunRenewalLoop periodically scans node_tls_certs for expiring or pending certificates.
func (m *NodeTLSCertManager) RunRenewalLoop(ctx context.Context) {
	m.inner.RunRenewalLoop(ctx)
}

// RunRenewalPass executes one deterministic renewal scan across all stored node_tls_certs rows.
func (m *NodeTLSCertManager) RunRenewalPass(ctx context.Context) {
	m.inner.RunRenewalPass(ctx)
}

// EvictNode cleans in-memory certificate backoff state after a node is deleted.
func (m *NodeTLSCertManager) EvictNode(ctx context.Context, nodeID int64) {
	if m == nil || m.inner == nil {
		return
	}
	m.inner.EvictNode(ctx, nodeID)
}

// BackoffEntriesCount returns the number of currently tracked per-certificate backoff entries.
func (m *NodeTLSCertManager) BackoffEntriesCount() int {
	if m == nil || m.inner == nil {
		return 0
	}
	return m.inner.BackoffEntriesCount()
}

// ActiveLockCount returns the sum of active cert and node sync locks.
func (m *NodeTLSCertManager) ActiveLockCount() int {
	if m == nil || m.inner == nil {
		return 0
	}
	return m.inner.ActiveLockCount()
}
