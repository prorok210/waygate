package sync

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// NodeConfigService manages node config inspection, preview, validation, rendering, structural diffing, and updates.
type NodeConfigService struct {
	syncer *ClusterSyncer
}

func (nc *NodeConfigService) isUserOnlyDrift(node store.Node, reportedHash, desiredStructuralHash string) bool {
	s := nc.syncer
	if node.ID <= 0 || reportedHash == "" || desiredStructuralHash == "" {
		return false
	}
	if prev, ok := s.getAppliedConfig(node.ID); ok {
		return prev.agentAddr == nodeEndpointKey(node) &&
			strings.EqualFold(prev.fullHash, reportedHash) &&
			strings.EqualFold(prev.structuralHash, desiredStructuralHash)
	}
	return node.LastConfigHash != "" &&
		node.LastStructuralHash != "" &&
		strings.EqualFold(node.LastConfigHash, reportedHash) &&
		strings.EqualFold(node.LastStructuralHash, desiredStructuralHash)
}

type renderedNodeConfig struct {
	node            store.Node
	coreType        string
	caps            core.CoreCapabilities
	raw             []byte
	hash            string
	structuralHash  string
	legacyRaw       []byte
	legacyHash      string
	chainRoutingSig string
	nodeStructSig   string
	usersHash       string
}

func (nc *NodeConfigService) effectiveCoreDefaults() CoreDefaults {
	s := nc.syncer
	d := CoreDefaults{
		Fingerprint:   s.fingerprint,
		XHTTPPath:     s.xhttpPath,
		XHTTPMode:     s.xhttpMode,
		XPaddingBytes: s.xPaddingBytes,
	}
	if s.coreDefaultsFunc != nil {
		dyn := s.coreDefaultsFunc()
		if dyn.Fingerprint != "" {
			d.Fingerprint = dyn.Fingerprint
		}
		if dyn.XHTTPPath != "" {
			d.XHTTPPath = dyn.XHTTPPath
		}
		if dyn.XHTTPMode != "" {
			d.XHTTPMode = dyn.XHTTPMode
		}
		if dyn.XPaddingBytes != "" {
			d.XPaddingBytes = dyn.XPaddingBytes
		}
	}
	return d
}

func (nc *NodeConfigService) resolveNodeDriver(node store.Node) (core.CoreDriver, core.CoreSpec, error) {
	s := nc.syncer
	reg := s.effectiveRegistry()
	coreType := normalizeNodeCoreType(node.CoreType)
	drv, ok := reg.Get(coreType)
	if !ok {
		return nil, core.CoreSpec{}, fmt.Errorf("%w: unsupported core_type %q for node %q", ErrInvalidConfig, coreType, node.Name)
	}
	return drv, drv.Spec(), nil
}

func (nc *NodeConfigService) renderClusterNodeConfig(loaded *loadedCluster, node store.Node) (renderedNodeConfig, error) {
	s := nc.syncer
	s.renderCount.Add(1)
	drv, spec, err := nc.resolveNodeDriver(node)
	if err != nil {
		return renderedNodeConfig{}, err
	}
	reg := s.effectiveRegistry()
	rctx := core.RenderContext{
		State:                  loaded.state,
		NodeName:               node.Name,
		Nodes:                  loaded.nodeContexts,
		Compiled:               loaded.compiled,
		HAProxyMirrorsByNodeID: loaded.haproxyMirrors,
		Registry:               reg,
	}
	res, err := drv.Render(rctx)
	if err != nil {
		return renderedNodeConfig{}, err
	}
	wireRaw := res.WireConfig
	wireHash := res.FullHash
	var legacyRaw []byte
	var legacyHash string
	if spec.Type == core.CoreTypeXray {
		if lRaw, lHash, cerr := canonicalWireConfig(res.WireConfig); cerr == nil {
			wireRaw = lRaw
			wireHash = lHash
			legacyRaw = lRaw
			legacyHash = lHash
		}
	}
	chainSig := loaded.nodeChainRoutingSig(node.Name)
	var usersHash string
	if spec.Type == core.CoreTypeSingbox {
		if uHash, ok := nodeScopedActiveUsersHash(loaded, node.ID); ok {
			usersHash = uHash
		}
	}
	return renderedNodeConfig{
		node:            node,
		coreType:        spec.Type,
		caps:            spec.Capabilities,
		raw:             wireRaw,
		hash:            wireHash,
		structuralHash:  res.StructuralHash,
		legacyRaw:       legacyRaw,
		legacyHash:      legacyHash,
		chainRoutingSig: chainSig,
		nodeStructSig:   computeNodeStructuralSigWithMirrorsAndRegistry(nc.syncer.effectiveRegistry(), node, loaded.state, chainSig, loaded.haproxyMirrors[node.ID]),
		usersHash:       usersHash,
	}, nil
}

func (nc *NodeConfigService) effectiveHAProxyMirrorPort() int {
	s := nc.syncer
	if s != nil && s.haproxyMirrorPort > 0 {
		return s.haproxyMirrorPort
	}
	return proto.DefaultHAProxyMirrorLoopbackPort
}

func hashMatchesItem(reportedHash string, item renderedNodeConfig) bool {
	h := strings.TrimSpace(reportedHash)
	if h == "" {
		return false
	}
	if strings.EqualFold(h, item.hash) {
		return true
	}
	return item.legacyHash != "" && strings.EqualFold(h, item.legacyHash)
}

func healthCoreRunning(health *proto.HealthResponse, coreType string) bool {
	if health == nil {
		return false
	}
	if normalizeNodeCoreType(coreType) == core.CoreTypeXray {
		return health.CoreRunning || health.XrayRunning
	}
	return health.CoreRunning
}

func healthCoreVersion(health *proto.HealthResponse) string {
	if health == nil {
		return ""
	}
	return firstNonEmpty(health.CoreVersion, health.XrayVersion)
}

func isLegacyEndpointNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *proto.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// renderNodeConfig builds both the full canonical Xray config and its structural hash.
// The structural hash strips ONLY live-synced client lists from non-transit client
// inbounds (client, client-*) while preserving routing.rules (including multi-chain
// user routing rules) and static transit-* clients, so changes that cannot be applied
// via live gRPC HandlerService trigger a real Xray restart.
//
//nolint:unparam // 4-tuple return preserved for existing test assertions
func renderNodeConfig(state topology.ClusterState, nodeName string) (wireRaw []byte, wireHash string, structuralHash string, err error) {
	return renderNodeConfigWithRegistry(nil, state, nodeName)
}

func renderNodeConfigWithRegistry(reg *core.Registry, state topology.ClusterState, nodeName string) (wireRaw []byte, wireHash string, structuralHash string, err error) {
	cfg, err := xray.BuildNodeConfigWithOptions(state, nodeName, topology.CompileOptions{
		RequireGatewayConfig: true,
		ResolveNodeParser:    effectiveCoreRegistry(reg).NodeParserResolver(),
	})
	if err != nil {
		return nil, "", "", err
	}
	raw, err := xray.MarshalDeterministic(cfg)
	if err != nil {
		return nil, "", "", err
	}
	wireRaw, wireHash, err = canonicalWireConfig(raw)
	if err != nil {
		return nil, "", "", err
	}

	structCfg := *cfg
	structCfg.Inbounds = make([]xray.InboundConfig, len(cfg.Inbounds))
	for i, inb := range cfg.Inbounds {
		if isLiveClientInboundTag(inb.Tag) {
			switch st := inb.Settings.(type) {
			case xray.VLESSInboundSettings:
				st.Clients = []topology.VLESSClient{}
				inb.Settings = st
			case *xray.VLESSInboundSettings:
				if st != nil {
					copied := *st
					copied.Clients = []topology.VLESSClient{}
					inb.Settings = &copied
				}
			}
		}
		structCfg.Inbounds[i] = inb
	}

	structRaw, err := xray.MarshalDeterministic(&structCfg)
	if err != nil {
		return nil, "", "", err
	}
	_, structuralHash, err = canonicalWireConfig(structRaw)
	if err != nil {
		return nil, "", "", err
	}
	return wireRaw, wireHash, structuralHash, nil
}

func isLiveClientInboundTag(tag string) bool {
	if isProtectedInboundTag(tag) {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(tag))
	return lower == "client" || strings.HasPrefix(lower, "client-")
}

func collectEnabledTopoNodes(storeNodes []store.Node, stateNodes []topology.NodeConfig, chains []topology.ChainConfig) []store.Node {
	byID := make(map[int64]store.Node, len(storeNodes))
	for _, n := range storeNodes {
		byID[n.ID] = n
	}
	ordered := topology.TopologicalNodeOrder(stateNodes, chains)
	out := make([]store.Node, 0, len(ordered))
	for _, nc := range ordered {
		sn, ok := byID[nc.ID]
		if !ok || !sn.Enabled || normalizeNodeCoreType(sn.CoreType) == core.CoreTypeNone {
			continue
		}
		out = append(out, sn)
	}
	return out
}

func (nc *NodeConfigService) renderGraphNodes(loaded *loadedCluster, nodes []store.Node) ([]renderedNodeConfig, error) {
	rendered := make([]renderedNodeConfig, 0, len(nodes))
	for _, n := range nodes {
		item, err := nc.renderClusterNodeConfig(loaded, n)
		if err != nil {
			wrapped := fmt.Errorf("sync: build graph config for %q: %w", n.Name, err)
			return nil, &ReconcileError{
				NodeID:   n.ID,
				NodeName: n.Name,
				Stage:    ReconcileStageValidate,
				Reason:   SanitizeReconcileText(err.Error()),
				Err:      wrapped,
			}
		}
		rendered = append(rendered, item)
	}
	return rendered, nil
}

func sortedChainHops(raw []topology.ChainHopConfig) []topology.ChainHopConfig {
	hops := make([]topology.ChainHopConfig, len(raw))
	copy(hops, raw)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	return hops
}

type topoMatchKind uint8

func (nc *NodeConfigService) classifyTopoNodeMatch(item renderedNodeConfig) (topoMatchKind, string) {
	s := nc.syncer
	prev, hasApplied := s.getAppliedConfig(item.node.ID)
	hasBaseline := hasApplied && prev.agentAddr == nodeEndpointKey(item.node)

	if hasBaseline {
		if observedDiskHashDrifted(item, prev.fullHash, item.node.ObservedConfigHash) {
			return topoMatchChanged, ""
		}
		if hashMatchesItem(prev.fullHash, item) {
			return topoMatchWireBaseline, prev.fullHash
		}
		if strings.EqualFold(prev.structuralHash, item.structuralHash) {
			return topoMatchUserOnlyDrift, prev.fullHash
		}
		return topoMatchChanged, ""
	}
	persistedHash := strings.TrimSpace(item.node.LastConfigHash)
	if observedDiskHashDrifted(item, persistedHash, item.node.ObservedConfigHash) {
		return topoMatchChanged, ""
	}
	if persistedHash != "" && hashMatchesItem(persistedHash, item) {
		return topoMatchWirePersisted, persistedHash
	}
	persistedStruct := strings.TrimSpace(item.node.LastStructuralHash)
	if persistedHash != "" && persistedStruct != "" && item.caps.SupportsLiveUserSync &&
		item.structuralHash != "" && strings.EqualFold(persistedStruct, item.structuralHash) {
		return topoMatchUserOnlyDrift, persistedHash
	}
	return topoMatchChanged, ""
}

// canonicalWireConfig normalizes raw Xray JSON to the exact compact wire encoding
// emitted by encoding/json for json.RawMessage so the SHA-256 ExpectedHash computed
// by waygated always matches the bytes decoded and hashed by waygate-agent.
func canonicalWireConfig(raw []byte) ([]byte, string, error) {
	wire, err := json.Marshal(json.RawMessage(raw))
	if err != nil {
		return nil, "", fmt.Errorf("encode wire config JSON: %w", err)
	}
	return wire, xray.ConfigHash(wire), nil
}

func sortNodesDeterministic(nodes []store.Node) {
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Name != nodes[j].Name {
			return nodes[i].Name < nodes[j].Name
		}
		return nodes[i].ID < nodes[j].ID
	})
}
