package sync

import (
	"sort"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/topology"
)

const samplePreviewClientUUID = "00000000-0000-4000-8000-000000000001"

// NodeSubscriptionPreviews holds sample client subscription outputs rendered from
// a candidate Xray node configuration using a deterministic non-secret sample UUID.
type NodeSubscriptionPreviews struct {
	VLESS             string   `json:"vless"`
	Clash             string   `json:"clash"`
	SingBox           string   `json:"singbox"`
	Xray              string   `json:"xray"`
	EndpointsCount    int      `json:"endpoints_count"`
	Synthetic         bool     `json:"synthetic"`
	SyntheticInbounds []string `json:"synthetic_inbounds,omitempty"`
}

func buildNodeSubscriptionPreviews(reg *core.Registry, prep *preparedCandidate) *NodeSubscriptionPreviews {
	if prep == nil || prep.loaded == nil ||
		(prep.coreType != core.CoreTypeXray && prep.coreType != core.CoreTypeSingbox) ||
		prep.configMode == core.ConfigModeRaw {
		return nil
	}
	reg = effectiveCoreRegistry(reg)

	previewNodes, matchingChains, syntheticInbounds := buildPreviewNodesAndChains(reg, prep)
	synthetic := len(syntheticInbounds) > 0
	bindings := buildPreviewBindings(matchingChains)
	state := prep.loaded.state
	xrayOpts := topology.SubscriptionOptions{
		XHTTPPath:     state.XHTTPPath,
		XHTTPMode:     state.XHTTPMode,
		XPaddingBytes: state.XPaddingBytes,
		Fingerprint:   state.Fingerprint,
		SpiderX:       state.SpiderX,
	}
	compiled, ok := topology.CompileSubscriptionTopologyWithResolver(previewNodes, matchingChains, xrayOpts, reg.NodeParserResolver())
	if !ok {
		return &NodeSubscriptionPreviews{
			EndpointsCount:    0,
			Synthetic:         synthetic,
			SyntheticInbounds: syntheticInbounds,
		}
	}
	xrayEps := compiled.BuildEndpoints(bindings)
	subEps := buildSubEndpointsFromCompiled(xrayEps, compiled, xrayOpts)
	if len(subEps) == 0 {
		return &NodeSubscriptionPreviews{
			EndpointsCount:    0,
			Synthetic:         synthetic,
			SyntheticInbounds: syntheticInbounds,
		}
	}
	return renderSubscriptionPreviews(subEps, synthetic, syntheticInbounds)
}

func buildPreviewNodesAndChains(reg *core.Registry, prep *preparedCandidate) ([]topology.NodeConfig, []topology.ChainConfig, []string) {
	state := prep.loaded.state
	nodeID := prep.node.ID
	previewNodes := make([]topology.NodeConfig, len(state.Nodes))
	copy(previewNodes, state.Nodes)

	matchingChains := selectChainsTerminatingOnNode(state.Chains, previewNodes, nodeID)
	coveredTags := collectCoveredInboundTags(matchingChains)
	enabledInbounds := resolveEnabledPreviewInbounds(reg, prep, nodeID)

	var syntheticInbounds []string
	nextID := max(maxChainIDInSlice(state.Chains), 1_000_000) + 1
	for _, inb := range enabledInbounds {
		if _, covered := coveredTags[inb.Tag]; covered {
			continue
		}
		matchingChains = append(matchingChains, buildSyntheticPreviewChain(nextID, prep.node.Name, nodeID, inb))
		nextID++
		syntheticInbounds = append(syntheticInbounds, inb.Tag)
	}

	if len(syntheticInbounds) > 0 {
		enablePreviewNodeByID(previewNodes, nodeID)
	}
	return previewNodes, matchingChains, syntheticInbounds
}

func collectCoveredInboundTags(chains []topology.ChainConfig) map[string]struct{} {
	covered := make(map[string]struct{}, len(chains))
	for _, c := range chains {
		covered[strings.TrimSpace(c.ClientInboundTag)] = struct{}{}
	}
	return covered
}

func maxChainIDInSlice(chains []topology.ChainConfig) int64 {
	var maxID int64
	for _, c := range chains {
		if c.ID > maxID {
			maxID = c.ID
		}
	}
	return maxID
}

func resolveEnabledPreviewInbounds(reg *core.Registry, prep *preparedCandidate, nodeID int64) []core.ClientInboundDescriptor {
	if nc, ok := prep.loaded.nodeContexts[nodeID]; ok {
		if descs, err := core.ResolveNodeClientInbounds(effectiveCoreRegistry(reg), nc); err == nil {
			var enabled []core.ClientInboundDescriptor
			for _, d := range descs {
				if d.Enabled {
					enabled = append(enabled, d)
				}
			}
			return enabled
		}
	}
	return []core.ClientInboundDescriptor{{Tag: "", IsDefault: true, Enabled: true}}
}

func buildSyntheticPreviewChain(chainID int64, nodeName string, nodeID int64, inb core.ClientInboundDescriptor) topology.ChainConfig {
	label := nodeName
	if inb.Tag != "" {
		suffix := strings.TrimSpace(inb.Label)
		if suffix == "" {
			suffix = inb.Tag
		}
		label = nodeName + " (" + suffix + ")"
	}
	return topology.ChainConfig{
		ID:               chainID,
		Name:             label,
		Label:            label,
		ClientInboundTag: inb.Tag,
		EgressMode:       topology.ChainModeDirect,
		Enabled:          true,
		Hops: []topology.ChainHopConfig{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: nodeID},
		},
	}
}

func enablePreviewNodeByID(nodes []topology.NodeConfig, nodeID int64) {
	for i := range nodes {
		if nodes[i].ID == nodeID {
			nodes[i].Enabled = true
			return
		}
	}
}

func buildPreviewBindings(chains []topology.ChainConfig) []topology.SubscriptionBinding {
	bindings := make([]topology.SubscriptionBinding, 0, len(chains))
	for _, c := range chains {
		bindings = append(bindings, topology.SubscriptionBinding{
			XrayEmail:  "preview@waygate.local",
			SubToken:   "preview-token",
			ChainID:    c.ID,
			ClientUUID: samplePreviewClientUUID,
			Status:     topology.UserStatusActive,
			Enabled:    true,
		})
	}
	return bindings
}

func renderSubscriptionPreviews(subEps []sub.Endpoint, synthetic bool, syntheticInbounds []string) *NodeSubscriptionPreviews {
	now := time.Now().UTC()
	profile := &sub.Profile{
		Username:     "preview",
		VLESSUUID:    samplePreviewClientUUID,
		Status:       sub.StatusActive,
		ProfileTitle: "Waygate Preview",
		Endpoints:    subEps,
	}

	uris, err := sub.BuildVLESSURIsAt(profile, now)
	if err != nil {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic, SyntheticInbounds: syntheticInbounds}
	}
	clashText, err := sub.RenderClashAt(profile, now)
	if err != nil {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic, SyntheticInbounds: syntheticInbounds}
	}
	singboxRaw, err := sub.RenderSingBoxAt(profile, now)
	if err != nil {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic, SyntheticInbounds: syntheticInbounds}
	}
	xrayRaw, err := sub.RenderXrayJSONAt(profile, now)
	if err != nil {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic, SyntheticInbounds: syntheticInbounds}
	}

	return &NodeSubscriptionPreviews{
		VLESS:             strings.Join(uris, "\n"),
		Clash:             clashText,
		SingBox:           string(singboxRaw),
		Xray:              string(xrayRaw),
		EndpointsCount:    len(subEps),
		Synthetic:         synthetic,
		SyntheticInbounds: syntheticInbounds,
	}
}

func selectChainsTerminatingOnNode(chains []topology.ChainConfig, nodes []topology.NodeConfig, targetNodeID int64) []topology.ChainConfig {
	nodeByID := make(map[int64]topology.NodeConfig, len(nodes))
	for _, n := range nodes {
		nodeByID[n.ID] = n
	}

	var matched []topology.ChainConfig
	for _, c := range chains {
		if !c.Enabled || c.EgressMode == topology.ChainModeBlackhole {
			continue
		}
		if findTerminatingNodeID(c, nodeByID) == targetNodeID {
			matched = append(matched, c)
		}
	}
	return matched
}

func findTerminatingNodeID(c topology.ChainConfig, nodeByID map[int64]topology.NodeConfig) int64 {
	if len(c.Hops) == 0 {
		return 0
	}
	hops := make([]topology.ChainHopConfig, len(c.Hops))
	copy(hops, c.Hops)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	for _, h := range hops {
		if h.Kind == topology.ChainHopKindGateway || h.NodeID <= 0 {
			continue
		}
		n, ok := nodeByID[h.NodeID]
		if !ok {
			continue
		}
		if normalizeNodeCoreType(n.CoreType) != core.CoreTypeHAProxy {
			return h.NodeID
		}
	}
	return 0
}
