package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// AgentProbeResult holds pre-add agent health, installed cores, host metadata,
// and auto-detected network addresses queried directly over mTLS without creating a DB row.
type AgentProbeResult struct {
	AgentAddr      string                    `json:"agent_addr"`
	Reachable      bool                      `json:"reachable"`
	AgentVersion   string                    `json:"agent_version"`
	CoreType       string                    `json:"core_type"`
	CoreVersion    string                    `json:"core_version,omitempty"`
	CoreRunning    bool                      `json:"core_running"`
	CoreConfigured bool                      `json:"core_configured"`
	InstalledCores []proto.InstalledCoreInfo `json:"installed_cores"`
	Capabilities   *proto.CoreCapabilities   `json:"capabilities,omitempty"`
	Hostname       string                    `json:"hostname"`
	OS             string                    `json:"os"`
	Distro         string                    `json:"distro"`
	Arch           string                    `json:"arch"`
	DetectedIPv4   string                    `json:"detected_ipv4"`
	DetectedIPv6   string                    `json:"detected_ipv6"`
	DetectedWGIP   string                    `json:"detected_wg_ip"`
}

// CoreSwitchResult holds the outcome of a dynamic core switch operation on a node.
type CoreSwitchResult struct {
	Node             *store.Node               `json:"-"`
	NodeID           int64                     `json:"node_id"`
	PreviousCoreType string                    `json:"previous_core_type"`
	CoreType         string                    `json:"core_type"`
	StoppedPrevious  bool                      `json:"stopped_previous"`
	Active           bool                      `json:"active"`
	CoreVersion      string                    `json:"core_version,omitempty"`
	InstalledCores   []proto.InstalledCoreInfo `json:"installed_cores"`
}

// ProbeAgent queries GET /agent/v1/health and GET /agent/v1/hostinfo on agentAddr over mTLS
// without creating or mutating any database rows.
func (s *ClusterSyncer) ProbeAgent(ctx context.Context, agentAddr string) (*AgentProbeResult, error) {
	if s == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, r := range agentAddr {
		if r < 0x20 || r == 0x7f {
			return nil, fmt.Errorf("%w: agent_addr contains control characters", ErrInvalidConfig)
		}
	}
	baseURL, _, err := normalizeAgentAddr(strings.TrimSpace(agentAddr))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	canonAddr := strings.TrimPrefix(baseURL, "https://")

	client, err := s.clientFactory.ClientForNode(store.Node{
		Name:      "probe",
		AgentAddr: canonAddr,
	})
	if err != nil {
		return nil, fmt.Errorf("sync: create agent client for %s: %w", canonAddr, err)
	}
	if client == nil {
		return nil, fmt.Errorf("sync: client factory returned nil client for %s", canonAddr)
	}
	defer s.evictProbeClientIfUnregistered(ctx, canonAddr)

	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancelHealth()
	if err != nil {
		return nil, fmt.Errorf("sync: probe agent health %s: %w", canonAddr, err)
	}
	if health == nil {
		return nil, fmt.Errorf("sync: probe agent health %s: empty response", canonAddr)
	}

	hostCtx, cancelHost := s.withAgentTimeout(ctx)
	hostInfo, herr := client.GetHostInfo(hostCtx)
	cancelHost()
	if herr != nil && !isLegacyEndpointNotFoundError(herr) {
		return nil, fmt.Errorf("sync: probe agent hostinfo %s: %w", canonAddr, herr)
	}

	return buildAgentProbeResult(canonAddr, health, hostInfo), nil
}

func buildAgentProbeResult(canonAddr string, health *proto.HealthResponse, hostInfo *proto.HostInfoResponse) *AgentProbeResult {
	coreType := normalizeNodeCoreType(health.CoreType)
	coreConfigured := coreType != core.CoreTypeNone
	coreRunning := false
	coreVersion := ""
	if coreConfigured {
		coreRunning = healthCoreRunning(health, coreType)
		coreVersion = healthCoreVersion(health)
	}

	installed := []proto.InstalledCoreInfo{}
	if len(health.InstalledCores) > 0 {
		installed = slices.Clone(health.InstalledCores)
	}
	var capsCopy *proto.CoreCapabilities
	if health.Capabilities != nil {
		c := *health.Capabilities
		capsCopy = &c
	}

	res := &AgentProbeResult{
		AgentAddr:      canonAddr,
		Reachable:      true,
		AgentVersion:   strings.TrimSpace(health.AgentVersion),
		CoreType:       coreType,
		CoreVersion:    coreVersion,
		CoreRunning:    coreRunning,
		CoreConfigured: coreConfigured,
		InstalledCores: installed,
		Capabilities:   capsCopy,
	}
	if hostInfo != nil {
		res.Hostname = strings.TrimSpace(hostInfo.Hostname)
		res.OS = strings.TrimSpace(hostInfo.OS)
		res.Distro = strings.TrimSpace(hostInfo.Distro)
		res.Arch = strings.TrimSpace(hostInfo.Arch)
		res.DetectedIPv4, res.DetectedIPv6, res.DetectedWGIP = detectHostInterfacesIPs(hostInfo.Interfaces)
	}
	return res
}

func (s *ClusterSyncer) evictProbeClientIfUnregistered(ctx context.Context, canonAddr string) {
	if s == nil || s.clientFactory == nil {
		return
	}
	if s.store != nil {
		lookupCtx := context.WithoutCancel(ctx)
		if nodes, err := s.store.ListNodes(lookupCtx, store.NodeFilter{}); err == nil {
			for _, n := range nodes {
				if base, _, nerr := normalizeAgentAddr(strings.TrimSpace(n.AgentAddr)); nerr == nil {
					if strings.TrimPrefix(base, "https://") == canonAddr {
						return
					}
				}
			}
		}
	}
	if evictor, ok := s.clientFactory.(interface{ Evict(string) }); ok {
		evictor.Evict(canonAddr)
	}
}

// SwitchNodeCore validates chain compatibility fail-closed, instructs the node's mTLS agent
// to activate targetCoreType via POST /agent/v1/core/activate, and only upon agent success
// atomically persists the updated core_type, resets core_config_json/config_mode/config_template_enc,
// clears applied config baselines, and emits a node status update. If PostgreSQL persistence
// fails after activation, the live agent is rolled back to its previous core.
func (s *ClusterSyncer) SwitchNodeCore(ctx context.Context, nodeID int64, targetCoreType string) (*CoreSwitchResult, error) {
	return s.switchNodeCore(ctx, nodeID, targetCoreType, nil)
}

// SwitchNodeCoreWithPatch coordinates a PATCH /api/v1/nodes/{id} that changes core_type
// together with other node specification fields: it validates preconditions and chain/mirror
// compatibility before touching the live agent, activates the target core, persists all
// patched node fields and core-switch runtime resets in a single PostgreSQL transaction,
// and rolls back the live agent to the previous core if DB persistence fails.
func (s *ClusterSyncer) SwitchNodeCoreWithPatch(ctx context.Context, candidate store.Node) (*CoreSwitchResult, error) {
	return s.switchNodeCore(ctx, candidate.ID, candidate.CoreType, &candidate)
}

func (s *ClusterSyncer) switchNodeCore(
	ctx context.Context,
	nodeID int64,
	targetCoreType string,
	patchNode *store.Node,
) (*CoreSwitchResult, error) {
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	reg := s.effectiveRegistry()
	targetCore, err := validateSwitchTargetCore(reg, targetCoreType)
	if err != nil {
		return nil, err
	}

	unlock := s.lockNode(nodeID)
	defer unlock()

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}
	prevCore := normalizeNodeCoreType(node.CoreType)

	targetModel := buildCoreSwitchTargetNode(*node, patchNode, targetCore)
	if err := s.checkCoreSwitchPatchPreconditions(ctx, *node, targetModel); err != nil {
		return nil, err
	}
	if err := s.checkCoreSwitchChainCompatibility(ctx, *node, targetModel, targetCore, reg); err != nil {
		return nil, err
	}

	actResp, err := s.activateCoreOnAgent(ctx, *node, targetCore)
	if err != nil {
		return nil, err
	}

	res, err := s.persistCoreSwitchLocked(ctx, targetModel, prevCore, targetCore, actResp)
	if err != nil {
		s.rollbackAgentCoreActivation(ctx, *node, prevCore, targetCore, actResp.StoppedPrevious)
		return nil, err
	}
	return res, nil
}

func buildCoreSwitchTargetNode(existing store.Node, patchNode *store.Node, targetCore string) store.Node {
	if patchNode != nil {
		updated := *patchNode
		updated.ID = existing.ID
		updated.CoreType = targetCore
		return updated
	}
	updated := existing
	updated.CoreType = targetCore
	updated.CoreConfigJSON = "{}"
	updated.ConfigMode = core.ConfigModeManaged
	updated.ConfigTemplateEnc = ""
	return updated
}

func (s *ClusterSyncer) checkCoreSwitchPatchPreconditions(ctx context.Context, existing, target store.Node) error {
	if target.Name != existing.Name {
		if conflict, err := s.store.GetNodeByName(ctx, target.Name); err == nil && conflict != nil && conflict.ID != existing.ID {
			return fmt.Errorf("%w: node with this name already exists", store.ErrConflict)
		}
	}
	if normalizeNodeCoreType(existing.CoreType) != normalizeNodeCoreType(target.CoreType) {
		bindings, err := s.store.ListNodeRoutingProfiles(ctx, existing.ID)
		if err != nil {
			return fmt.Errorf("sync: check node routing profile bindings: %w", err)
		}
		if len(bindings) > 0 {
			return fmt.Errorf("%w: %w: cannot change core_type from %q to %q while %d routing profile(s) are bound to this node", store.ErrConflict, store.ErrRoutingProfileCoreTypeConflict, existing.CoreType, target.CoreType, len(bindings))
		}
	}
	if target.DNSProviderID != nil {
		if *target.DNSProviderID <= 0 {
			return fmt.Errorf("%w: dns_provider_id must be a positive provider id", store.ErrInvalidInput)
		}
		prov, err := s.store.GetProviderByID(ctx, *target.DNSProviderID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("%w: dns_provider_id references unknown provider %d", store.ErrInvalidInput, *target.DNSProviderID)
			}
			return fmt.Errorf("sync: validate node dns_provider_id: %w", err)
		}
		if prov.Category != "dns" {
			return fmt.Errorf("%w: dns_provider_id provider %d has category %q, expected \"dns\"", store.ErrInvalidInput, *target.DNSProviderID, prov.Category)
		}
	}
	return nil
}

func (s *ClusterSyncer) rollbackAgentCoreActivation(
	ctx context.Context,
	node store.Node,
	prevCore, targetCore string,
	stoppedPrevious bool,
) {
	if prevCore == "" || prevCore == targetCore {
		return
	}
	rbCtx, cancel := s.withAgentTimeout(context.WithoutCancel(ctx))
	defer cancel()
	if _, rbErr := s.activateCoreOnAgent(rbCtx, node, prevCore); rbErr != nil {
		s.effectiveLogger().Warn("core switch rollback on agent failed after persistence error",
			"node_id", node.ID,
			"previous_core", prevCore,
			"target_core", targetCore,
			"error", sanitizeSyncText(rbErr.Error()),
		)
		return
	}
	if !stoppedPrevious || prevCore == core.CoreTypeNone {
		return
	}
	s.restartRolledBackCore(rbCtx, node, prevCore, targetCore)
}

func (s *ClusterSyncer) restartRolledBackCore(ctx context.Context, node store.Node, prevCore, targetCore string) {
	node.CoreType = prevCore
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil || client == nil {
		errText := "nil agent client"
		if err != nil {
			errText = sanitizeSyncText(err.Error())
		}
		s.effectiveLogger().Warn("core switch rollback core restart failed after persistence error",
			"node_id", node.ID,
			"previous_core", prevCore,
			"target_core", targetCore,
			"error", errText,
		)
		return
	}
	_, spec, err := s.resolveNodeDriver(node)
	if err != nil {
		s.effectiveLogger().Warn("core switch rollback core restart failed after persistence error",
			"node_id", node.ID,
			"previous_core", prevCore,
			"target_core", targetCore,
			"error", sanitizeSyncText(err.Error()),
		)
		return
	}
	_, restarted, errMsg, err := s.restartCoreWithFallback(ctx, client, node, spec)
	if err != nil || !restarted {
		detail := sanitizeSyncText(errMsg)
		if err != nil {
			detail = sanitizeSyncText(err.Error())
		}
		if detail == "" {
			detail = "core restart reported restarted=false"
		}
		s.effectiveLogger().Warn("core switch rollback core restart failed after persistence error",
			"node_id", node.ID,
			"previous_core", prevCore,
			"target_core", targetCore,
			"error", detail,
		)
	}
}

func validateSwitchTargetCore(reg *core.Registry, raw string) (string, error) {
	targetCore := strings.ToLower(strings.TrimSpace(raw))
	if targetCore == "" {
		return "", fmt.Errorf("%w: core_type is required", ErrConfigValidation)
	}
	if targetCore == core.CoreTypeNone {
		return core.CoreTypeNone, nil
	}
	if _, ok := reg.Get(targetCore); !ok {
		return "", fmt.Errorf("%w: unsupported core_type %q", ErrConfigValidation, targetCore)
	}
	return targetCore, nil
}

func (s *ClusterSyncer) checkCoreSwitchChainCompatibility(
	ctx context.Context,
	node store.Node,
	candidate store.Node,
	targetCore string,
	reg *core.Registry,
) error {
	if err := s.checkCoreSwitchMirrorCompatibility(ctx, node, targetCore); err != nil {
		return err
	}
	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return fmt.Errorf("sync: list nodes for core switch check: %w", err)
	}
	chainsUsing, err := s.checkCoreSwitchNamedInboundRefs(ctx, node, targetCore, allNodes)
	if err != nil {
		return err
	}
	if len(chainsUsing) == 0 {
		return nil
	}
	if targetCore == core.CoreTypeNone {
		return fmt.Errorf("%w: cannot switch node %q to %q while enabled chain %q uses it", ErrConfigConflict, node.Name, core.CoreTypeNone, chainsUsing[0].Name)
	}

	allChains, err := s.store.ListChains(ctx)
	if err != nil {
		return fmt.Errorf("sync: list chains for core switch check: %w", err)
	}
	mergedNodes := replaceOrAppendNode(allNodes, candidate)
	nodeConfigs, _, err := s.buildClusterNodeConfigs(mergedNodes, false, 0)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrConfigConflict, err)
	}
	chainConfigs, err := s.buildClusterChainConfigs(ctx, allChains, nil, nil, false, dnsValidationBlocking)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrConfigConflict, err)
	}
	if _, err := core.CompileClusterWithOptions(reg, topology.ClusterState{
		Nodes:  nodeConfigs,
		Chains: chainConfigs,
	}, core.CompileOptions{}); err != nil {
		return fmt.Errorf("%w: switching node %q to %q breaks active chains: %w", ErrConfigConflict, node.Name, targetCore, err)
	}
	return nil
}

func (s *ClusterSyncer) checkCoreSwitchNamedInboundRefs(
	ctx context.Context,
	node store.Node,
	targetCore string,
	allNodes []store.Node,
) ([]store.Chain, error) {
	nodeByID := make(map[int64]store.Node, len(allNodes)+1)
	for _, n := range allNodes {
		nodeByID[n.ID] = n
	}
	nodeByID[node.ID] = node

	allUsing, err := s.store.ListChainsUsingNode(ctx, node.ID, false)
	if err != nil {
		return nil, fmt.Errorf("sync: list chains using node %q: %w", node.Name, err)
	}
	enabled := make([]store.Chain, 0, len(allUsing))
	for _, ch := range allUsing {
		if strings.TrimSpace(ch.ClientInboundTag) != "" {
			hops := sortedStoreChainHops(ch.Hops)
			termIdx := resolveStoreChainTerminatingIdx(hops, nodeByID)
			if termIdx >= 0 && termIdx < len(hops) && hops[termIdx].IsNode() && hops[termIdx].NodeIDValue() == node.ID {
				return nil, fmt.Errorf("%w: cannot switch node %q to %q while chain %q references client_inbound_tag %q", ErrConfigConflict, node.Name, targetCore, ch.Name, ch.ClientInboundTag)
			}
		}
		for _, h := range ch.Hops {
			if h.IsNode() && h.NodeIDValue() == node.ID {
				if strings.TrimSpace(h.TransitInboundTag) != "" {
					return nil, fmt.Errorf("%w: cannot switch node %q to %q while chain %q hop %d references transit_inbound_tag %q", ErrConfigConflict, node.Name, targetCore, ch.Name, h.HopOrder, h.TransitInboundTag)
				}
				if strings.TrimSpace(h.FallbackTransitInboundTag) != "" {
					return nil, fmt.Errorf("%w: cannot switch node %q to %q while chain %q hop %d references fallback_transit_inbound_tag %q", ErrConfigConflict, node.Name, targetCore, ch.Name, h.HopOrder, h.FallbackTransitInboundTag)
				}
			}
		}
		if ch.Enabled {
			enabled = append(enabled, ch)
		}
	}
	return enabled, nil
}

func (s *ClusterSyncer) checkCoreSwitchMirrorCompatibility(ctx context.Context, node store.Node, targetCore string) error {
	mirrors, err := s.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &node.ID})
	if err != nil {
		return fmt.Errorf("sync: list mirrors for core switch check: %w", err)
	}
	for _, mir := range mirrors {
		if !mir.Enabled {
			continue
		}
		if mir.ListenMode == store.MirrorListenModeHAProxySNI && targetCore != core.CoreTypeHAProxy {
			return fmt.Errorf("%w: cannot switch node %q from haproxy to %q while enabled haproxy_sni mirror %q uses it", ErrConfigConflict, node.Name, targetCore, mir.Domain)
		}
		if mir.ListenMode == store.MirrorListenModeDedicatedPort && mir.ListenPort == 443 &&
			(targetCore == core.CoreTypeXray || targetCore == core.CoreTypeHAProxy || targetCore == core.CoreTypeSingbox) {
			return fmt.Errorf("%w: cannot switch node %q to %q while enabled dedicated_port mirror %q occupies port 443", ErrConfigConflict, node.Name, targetCore, mir.Domain)
		}
	}
	return nil
}

func (s *ClusterSyncer) activateCoreOnAgent(
	ctx context.Context,
	node store.Node,
	targetCore string,
) (*proto.ActivateCoreResponse, error) {
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		return nil, fmt.Errorf("sync: create agent client for node %q: %w", node.Name, err)
	}
	if client == nil {
		return nil, fmt.Errorf("sync: client factory returned nil client for node %q", node.Name)
	}
	lifecycleClient, ok := client.(CoreLifecycleClient)
	if !ok {
		return nil, fmt.Errorf("%w: agent client for node %q does not support /agent/v1/core/activate", ErrCoreUnavailable, node.Name)
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := lifecycleClient.ActivateCore(rpcCtx, &proto.ActivateCoreRequest{
		CoreType: targetCore,
	})
	cancel()
	if err != nil {
		return nil, mapActivateCoreAgentError(node.Name, targetCore, err)
	}
	if resp == nil {
		return nil, fmt.Errorf("sync: activate core %q on node %q: empty response", targetCore, node.Name)
	}
	return resp, nil
}

func mapActivateCoreAgentError(nodeName, targetCore string, err error) error {
	var apiErr *proto.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusConflict:
			return fmt.Errorf("%w: node %q (%s): %s", ErrCoreUnavailable, nodeName, targetCore, sanitizeSyncText(apiErr.Message))
		case http.StatusBadRequest:
			return fmt.Errorf("%w: node %q (%s): %s", ErrConfigValidation, nodeName, targetCore, sanitizeSyncText(apiErr.Message))
		case http.StatusNotFound:
			return fmt.Errorf("%w: agent on node %q does not support dynamic core switching", ErrCoreUnavailable, nodeName)
		}
	}
	return fmt.Errorf("sync: activate core %q on node %q: %w", targetCore, nodeName, err)
}

func (s *ClusterSyncer) persistCoreSwitchLocked(
	ctx context.Context,
	updated store.Node,
	prevCore string,
	targetCore string,
	actResp *proto.ActivateCoreResponse,
) (*CoreSwitchResult, error) {
	now := s.now().UTC()
	coreVer := strings.TrimSpace(actResp.CoreVersion)
	coreRunning := serviceActiveForCore(actResp.InstalledCores, targetCore)
	if targetCore == core.CoreTypeNone {
		coreVer = ""
		coreRunning = false
	}
	installedJSON, hasInstalled := encodeInstalledCoresJSON(actResp.InstalledCores)

	saved, err := s.store.PersistNodeCoreSwitch(ctx, &updated, store.NodeRuntimeStatus{
		LastSeenAt:         now,
		LastXrayVersion:    coreVer,
		LastCoreVersion:    coreVer,
		ObservedConfigHash: "",
		InstalledCoresJSON: installedJSON,
		HasInstalledCores:  hasInstalled,
		CoreRunning:        coreRunning,
	})
	if err != nil {
		return nil, fmt.Errorf("sync: persist switched core for node %q: %w", updated.Name, err)
	}
	s.clearAppliedConfig(updated.ID)

	s.emitNodeStatusFromModel(ctx, *saved, saved.CoreRunning, saved.LastSeenAt, saved.LastCoreVersion, "")

	installed := []proto.InstalledCoreInfo{}
	if len(actResp.InstalledCores) > 0 {
		installed = slices.Clone(actResp.InstalledCores)
	}
	return &CoreSwitchResult{
		Node:             saved,
		NodeID:           saved.ID,
		PreviousCoreType: prevCore,
		CoreType:         saved.CoreType,
		StoppedPrevious:  actResp.StoppedPrevious,
		Active:           actResp.Active,
		CoreVersion:      saved.LastCoreVersion,
		InstalledCores:   installed,
	}, nil
}

func serviceActiveForCore(installed []proto.InstalledCoreInfo, targetCore string) bool {
	if targetCore == "" || targetCore == core.CoreTypeNone {
		return false
	}
	for _, info := range installed {
		if strings.EqualFold(strings.TrimSpace(info.Type), targetCore) {
			return info.ServiceActive
		}
	}
	return false
}

func encodeInstalledCoresJSON(cores []proto.InstalledCoreInfo) (string, bool) {
	if cores == nil {
		return "", false
	}
	encoded, err := json.Marshal(cores)
	if err != nil {
		return "", false
	}
	return string(encoded), true
}

func nodeSupportsUpstreamProbe(node store.Node) bool {
	if normalizeNodeCoreType(node.CoreType) == core.CoreTypeXray {
		return true
	}
	return nodeHasInstalledCore(node, proto.CoreTypeXray)
}

func nodeHasInstalledCore(node store.Node, targetType string) bool {
	raw := strings.TrimSpace(node.InstalledCoresJSON)
	if raw == "" || raw == "[]" {
		return false
	}
	var cores []proto.InstalledCoreInfo
	if err := json.Unmarshal([]byte(raw), &cores); err != nil {
		return false
	}
	for _, c := range cores {
		if strings.EqualFold(strings.TrimSpace(c.Type), targetType) && c.Available {
			return true
		}
	}
	return false
}

// detectHostInterfacesIPs deterministically extracts public IPv4, public IPv6, and private
// overlay IP from hostinfo interfaces (preferring up overlay interfaces such as wg0/wg*, awg*,
// tailscale*, and zt* for wg_ip, and up public interfaces for IPv4/IPv6 while ignoring
// loopback, link-local, and private addresses for public IPs).
func detectHostInterfacesIPs(ifaces []proto.HostInterfaceInfo) (ipv4, ipv6, wgIP string) {
	if len(ifaces) == 0 {
		return "", "", ""
	}
	overlayIfaces := make([]proto.HostInterfaceInfo, 0)
	pubIfaces := make([]proto.HostInterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		lowerName := strings.ToLower(strings.TrimSpace(iface.Name))
		if lowerName == "" || lowerName == "lo" {
			continue
		}
		if isOverlayInterface(lowerName) {
			overlayIfaces = append(overlayIfaces, iface)
			continue
		}
		pubIfaces = append(pubIfaces, iface)
	}

	sortOverlayInterfaces(overlayIfaces)
	wgIP = firstValidWGIP(overlayIfaces)

	sortPublicInterfaces(pubIfaces)
	ipv4 = firstPublicInterfaceIP(pubIfaces, ipmgmt.FamilyIPv4)
	ipv6 = firstPublicInterfaceIP(pubIfaces, ipmgmt.FamilyIPv6)
	return ipv4, ipv6, wgIP
}

func isOverlayInterface(lowerName string) bool {
	return overlayInterfaceRank(lowerName) >= 0
}

func overlayInterfaceRank(lowerName string) int {
	switch {
	case lowerName == "wg0":
		return 0
	case strings.HasPrefix(lowerName, "wg"):
		return 1
	case strings.HasPrefix(lowerName, "awg"):
		return 2
	case strings.HasPrefix(lowerName, "tailscale"):
		return 3
	case strings.HasPrefix(lowerName, "zt"):
		return 4
	default:
		return -1
	}
}

func sortOverlayInterfaces(ifaces []proto.HostInterfaceInfo) {
	sort.Slice(ifaces, func(i, j int) bool {
		upI := strings.EqualFold(strings.TrimSpace(ifaces[i].State), "up")
		upJ := strings.EqualFold(strings.TrimSpace(ifaces[j].State), "up")
		if upI != upJ {
			return upI
		}
		ni := strings.ToLower(strings.TrimSpace(ifaces[i].Name))
		nj := strings.ToLower(strings.TrimSpace(ifaces[j].Name))
		ri := overlayInterfaceRank(ni)
		rj := overlayInterfaceRank(nj)
		if ri != rj {
			return ri < rj
		}
		return ni < nj
	})
}

func sortPublicInterfaces(ifaces []proto.HostInterfaceInfo) {
	sort.Slice(ifaces, func(i, j int) bool {
		upI := strings.EqualFold(strings.TrimSpace(ifaces[i].State), "up")
		upJ := strings.EqualFold(strings.TrimSpace(ifaces[j].State), "up")
		if upI != upJ {
			return upI
		}
		return strings.ToLower(strings.TrimSpace(ifaces[i].Name)) < strings.ToLower(strings.TrimSpace(ifaces[j].Name))
	})
}

func firstValidWGIP(ifaces []proto.HostInterfaceInfo) string {
	for _, iface := range ifaces {
		for _, raw := range iface.IPv4 {
			if addr, ok := parseInterfaceAddr(raw); ok && addr.Is4() && topology.ValidateWGIP(addr.String()) == nil {
				return addr.String()
			}
		}
		for _, raw := range iface.IPv6 {
			if addr, ok := parseInterfaceAddr(raw); ok && addr.Is6() && topology.ValidateWGIP(addr.String()) == nil {
				return addr.String()
			}
		}
	}
	return ""
}

func firstPublicInterfaceIP(ifaces []proto.HostInterfaceInfo, family string) string {
	for _, iface := range ifaces {
		var list []string
		if family == ipmgmt.FamilyIPv4 {
			list = iface.IPv4
		} else {
			list = iface.IPv6
		}
		for _, raw := range list {
			addr, ok := parseInterfaceAddr(raw)
			if !ok {
				continue
			}
			if validated, err := ipmgmt.ValidatePublicIPFamily(addr.String(), family); err == nil {
				return validated.String()
			}
		}
	}
	return ""
}

func parseInterfaceAddr(raw string) (netip.Addr, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return netip.Addr{}, false
	}
	var addr netip.Addr
	if strings.Contains(trimmed, "/") {
		pfx, err := netip.ParsePrefix(trimmed)
		if err != nil {
			return netip.Addr{}, false
		}
		addr = pfx.Addr()
	} else {
		var err error
		addr, err = netip.ParseAddr(trimmed)
		if err != nil {
			return netip.Addr{}, false
		}
	}
	if !addr.IsValid() || addr.Zone() != "" {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}
