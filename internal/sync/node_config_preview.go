package sync

import (
	"sort"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/xray"
)

const samplePreviewClientUUID = "00000000-0000-4000-8000-000000000001"

// NodeSubscriptionPreviews holds sample client subscription outputs rendered from
// a candidate Xray node configuration using a deterministic non-secret sample UUID.
type NodeSubscriptionPreviews struct {
	VLESS          string `json:"vless"`
	Clash          string `json:"clash"`
	SingBox        string `json:"singbox"`
	Xray           string `json:"xray"`
	EndpointsCount int    `json:"endpoints_count"`
	Synthetic      bool   `json:"synthetic"`
}

func buildNodeSubscriptionPreviews(prep *preparedCandidate) *NodeSubscriptionPreviews {
	if prep == nil || prep.loaded == nil || prep.coreType != core.CoreTypeXray || prep.configMode == core.ConfigModeRaw {
		return nil
	}

	previewNodes, matchingChains, synthetic := buildPreviewNodesAndChains(prep)
	bindings := buildPreviewBindings(matchingChains)
	state := prep.loaded.state
	xrayOpts := xray.SubscriptionOptions{
		XHTTPPath:     state.XHTTPPath,
		XHTTPMode:     state.XHTTPMode,
		XPaddingBytes: state.XPaddingBytes,
		Fingerprint:   state.Fingerprint,
		SpiderX:       state.SpiderX,
	}
	xrayEps := xray.BuildSubscriptionEndpointsFromChains(previewNodes, matchingChains, bindings, xrayOpts)
	subEps := buildSubEndpointsFromXray(xrayEps, matchingChains, previewNodes, xrayOpts)
	if len(subEps) == 0 {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic}
	}
	return renderSubscriptionPreviews(subEps, synthetic)
}

func buildPreviewNodesAndChains(prep *preparedCandidate) ([]xray.NodeConfig, []xray.ChainConfig, bool) {
	state := prep.loaded.state
	nodeID := prep.node.ID
	previewNodes := make([]xray.NodeConfig, len(state.Nodes))
	copy(previewNodes, state.Nodes)

	matchingChains := selectChainsTerminatingOnNode(state.Chains, previewNodes, nodeID)
	if len(matchingChains) > 0 {
		return previewNodes, matchingChains, false
	}

	for i := range previewNodes {
		if previewNodes[i].ID == nodeID {
			previewNodes[i].Enabled = true
			break
		}
	}
	syntheticChains := []xray.ChainConfig{
		{
			ID:         1,
			Name:       prep.node.Name,
			Label:      prep.node.Name,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops: []xray.ChainHopConfig{
				{HopOrder: 0, Kind: xray.ChainHopKindNode, NodeID: nodeID},
			},
		},
	}
	return previewNodes, syntheticChains, true
}

func buildPreviewBindings(chains []xray.ChainConfig) []xray.SubscriptionBinding {
	bindings := make([]xray.SubscriptionBinding, 0, len(chains))
	for _, c := range chains {
		bindings = append(bindings, xray.SubscriptionBinding{
			XrayEmail:  "preview@waygate.local",
			SubToken:   "preview-token",
			ChainID:    c.ID,
			ClientUUID: samplePreviewClientUUID,
			Status:     xray.UserStatusActive,
			Enabled:    true,
		})
	}
	return bindings
}

func renderSubscriptionPreviews(subEps []sub.Endpoint, synthetic bool) *NodeSubscriptionPreviews {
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
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic}
	}
	clashText, err := sub.RenderClashAt(profile, now)
	if err != nil {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic}
	}
	singboxRaw, err := sub.RenderSingBoxAt(profile, now)
	if err != nil {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic}
	}
	xrayRaw, err := sub.RenderXrayJSONAt(profile, now)
	if err != nil {
		return &NodeSubscriptionPreviews{EndpointsCount: 0, Synthetic: synthetic}
	}

	return &NodeSubscriptionPreviews{
		VLESS:          strings.Join(uris, "\n"),
		Clash:          clashText,
		SingBox:        string(singboxRaw),
		Xray:           string(xrayRaw),
		EndpointsCount: len(subEps),
		Synthetic:      synthetic,
	}
}

func selectChainsTerminatingOnNode(chains []xray.ChainConfig, nodes []xray.NodeConfig, targetNodeID int64) []xray.ChainConfig {
	nodeByID := make(map[int64]xray.NodeConfig, len(nodes))
	for _, n := range nodes {
		nodeByID[n.ID] = n
	}

	var matched []xray.ChainConfig
	for _, c := range chains {
		if !c.Enabled || c.EgressMode == xray.ChainModeBlackhole {
			continue
		}
		if findTerminatingNodeID(c, nodeByID) == targetNodeID {
			matched = append(matched, c)
		}
	}
	return matched
}

func findTerminatingNodeID(c xray.ChainConfig, nodeByID map[int64]xray.NodeConfig) int64 {
	if len(c.Hops) == 0 {
		return 0
	}
	hops := make([]xray.ChainHopConfig, len(c.Hops))
	copy(hops, c.Hops)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	for _, h := range hops {
		if h.Kind == xray.ChainHopKindGateway || h.NodeID <= 0 {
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
