package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

const (
	defaultDetachedApplyTimeout = 30 * time.Second
	redactedConfigPlaceholder   = "[REDACTED]"
)

var (
	// ErrConfigConflict indicates a proposed node core/config change breaks an active chain.
	ErrConfigConflict = errors.New("sync: node config conflicts with active chains")

	// ErrConfigValidation indicates a proposed node config payload failed validation.
	ErrConfigValidation = errors.New("sync: node config validation failed")
)

// NodeConfigCandidate carries proposed overrides for preview, validate, or update operations.
type NodeConfigCandidate struct {
	CoreType       *string
	CoreConfig     *json.RawMessage
	ConfigMode     *string
	ConfigTemplate *string
	RevealSecrets  bool
	DryRunAgent    bool
	Apply          bool
}

// NodeConfigSnapshot holds inspected current/deployed node configuration state.
type NodeConfigSnapshot struct {
	NodeID             int64           `json:"node_id"`
	CoreType           string          `json:"core_type"`
	ConfigMode         string          `json:"config_mode"`
	CoreConfig         json.RawMessage `json:"core_config"`
	ConfigTemplate     string          `json:"config_template"`
	RenderedConfig     string          `json:"rendered_config"`
	DeployedConfig     string          `json:"deployed_config"`
	DeployedFetchError string          `json:"deployed_fetch_error,omitempty"`
	RenderedHash       string          `json:"rendered_hash"`
	DeployedHash       string          `json:"deployed_hash"`
	InSync             bool            `json:"in_sync"`
	SecretsMasked      bool            `json:"secrets_masked"`
}

// NodeConfigPreview holds candidate rendered config output without persisting changes.
type NodeConfigPreview struct {
	NodeID               int64                     `json:"node_id"`
	CoreType             string                    `json:"core_type"`
	ConfigMode           string                    `json:"config_mode"`
	CoreConfig           json.RawMessage           `json:"core_config"`
	RenderedConfig       string                    `json:"rendered_config"`
	RenderedHash         string                    `json:"rendered_hash"`
	StructuralHash       string                    `json:"structural_hash"`
	ConfigFormat         string                    `json:"config_format"`
	SecretsMasked        bool                      `json:"secrets_masked"`
	SubscriptionPreviews *NodeSubscriptionPreviews `json:"subscription_previews,omitempty"`
}

// NodeConfigValidation reports local + optional agent dry-run validation results.
type NodeConfigValidation struct {
	Valid        bool     `json:"valid"`
	CoreType     string   `json:"core_type"`
	ConfigMode   string   `json:"config_mode"`
	Errors       []string `json:"errors,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
	RenderedHash string   `json:"rendered_hash,omitempty"`
	AgentChecked bool     `json:"agent_checked"`
	AgentValid   *bool    `json:"agent_valid,omitempty"`
	AgentError   string   `json:"agent_error,omitempty"`
}

// NodeConfigApplyResult describes persisted config state and optional apply outcome.
type NodeConfigApplyResult struct {
	Node         *store.Node     `json:"-"`
	CoreType     string          `json:"core_type"`
	ConfigMode   string          `json:"config_mode"`
	CoreConfig   json.RawMessage `json:"core_config"`
	RenderedHash string          `json:"rendered_hash"`
	Applied      bool            `json:"applied"`
	AppliedHash  string          `json:"applied_hash,omitempty"`
	ApplyError   string          `json:"apply_error,omitempty"`
}

type preparedCandidate struct {
	node          store.Node
	driver        core.CoreDriver
	spec          core.CoreSpec
	coreType      string
	configMode    string
	coreConfigRaw json.RawMessage
	templatePlain string
	loaded        *loadedCluster
	rendered      core.RenderedConfig
	legacyHash    string
}

// GetNodeConfig loads the node's current config state, renders its desired wire config,
// queries the node's mTLS agent for deployed config when available, and masks secrets
// unless revealSecrets is true.
func (s *ClusterSyncer) GetNodeConfig(ctx context.Context, nodeID int64, revealSecrets bool) (*NodeConfigSnapshot, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return &NodeConfigSnapshot{
			NodeID:         node.ID,
			CoreType:       core.CoreTypeNone,
			ConfigMode:     core.ConfigModeManaged,
			CoreConfig:     json.RawMessage("{}"),
			ConfigTemplate: "",
			RenderedConfig: "",
			DeployedConfig: "",
			RenderedHash:   "",
			DeployedHash:   "",
			InSync:         true,
			SecretsMasked:  !revealSecrets,
		}, nil
	}
	prep, err := s.prepareAndRenderCandidate(ctx, *node, nil, false)
	if err != nil {
		return nil, err
	}

	deployedRaw, deployedHash, fetchErr := s.fetchDeployedNodeConfig(ctx, *node, prep.coreType)

	secretsMasked := !revealSecrets
	renderedText := string(prep.rendered.WireConfig)
	deployedText := deployedRaw
	templateText := prep.templatePlain
	if secretsMasked {
		renderedText = string(prep.rendered.RedactedWireConfig)
		if deployedText != "" {
			deployedText = redactConfigTextForCore(prep.coreType, deployedText)
		}
		if templateText != "" {
			templateText = redactTemplateTextForCore(prep.coreType, templateText)
		}
	}

	inSync := prep.rendered.FullHash != "" && deployedHash != "" &&
		(strings.EqualFold(prep.rendered.FullHash, deployedHash) ||
			(deployedRaw == "" && prep.legacyHash != "" && strings.EqualFold(prep.legacyHash, deployedHash)))

	return &NodeConfigSnapshot{
		NodeID:             node.ID,
		CoreType:           prep.coreType,
		ConfigMode:         prep.configMode,
		CoreConfig:         prep.coreConfigRaw,
		ConfigTemplate:     templateText,
		RenderedConfig:     renderedText,
		DeployedConfig:     deployedText,
		DeployedFetchError: fetchErr,
		RenderedHash:       prep.rendered.FullHash,
		DeployedHash:       deployedHash,
		InSync:             inSync,
		SecretsMasked:      secretsMasked,
	}, nil
}

// PreviewNodeConfig renders candidate config overrides for a node without persisting or applying them.
func (s *ClusterSyncer) PreviewNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigPreview, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	prep, err := s.prepareAndRenderCandidate(ctx, *node, &candidate, true)
	if err != nil {
		return nil, err
	}

	secretsMasked := !candidate.RevealSecrets
	renderedText := string(prep.rendered.WireConfig)
	if secretsMasked {
		renderedText = string(prep.rendered.RedactedWireConfig)
	}

	return &NodeConfigPreview{
		NodeID:               node.ID,
		CoreType:             prep.coreType,
		ConfigMode:           prep.configMode,
		CoreConfig:           prep.coreConfigRaw,
		RenderedConfig:       renderedText,
		RenderedHash:         prep.rendered.FullHash,
		StructuralHash:       prep.rendered.StructuralHash,
		ConfigFormat:         prep.spec.ConfigFormat,
		SecretsMasked:        secretsMasked,
		SubscriptionPreviews: buildNodeSubscriptionPreviews(prep),
	}, nil
}

// ValidateNodeConfig validates candidate config locally (schema, node context, chain graph,
// wire render/validation) and optionally performs an agent dry-run via /agent/v1/core/validate.
func (s *ClusterSyncer) ValidateNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigValidation, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	coreType := normalizeNodeCoreType(node.CoreType)
	if candidate.CoreType != nil {
		coreType = normalizeNodeCoreType(*candidate.CoreType)
	}
	configMode := normalizeNodeConfigMode(node.ConfigMode)
	if candidate.ConfigMode != nil {
		configMode = normalizeNodeConfigMode(*candidate.ConfigMode)
	}

	prep, err := s.prepareAndRenderCandidate(ctx, *node, &candidate, true)
	if err != nil {
		if errors.Is(err, ErrConfigValidation) || errors.Is(err, ErrConfigConflict) || errors.Is(err, ErrCoreNotConfigured) {
			return &NodeConfigValidation{
				Valid:      false,
				CoreType:   coreType,
				ConfigMode: configMode,
				Errors:     []string{sanitizeSyncError(err)},
			}, nil
		}
		return nil, err
	}

	res := &NodeConfigValidation{
		Valid:        true,
		CoreType:     prep.coreType,
		ConfigMode:   prep.configMode,
		RenderedHash: prep.rendered.FullHash,
	}

	if prep.configMode != core.ConfigModeManaged && strings.TrimSpace(prep.templatePlain) == "" {
		res.Valid = false
		res.Errors = append(res.Errors, fmt.Sprintf("config_template is required when config_mode is %q", prep.configMode))
		return res, nil
	}

	if !candidate.DryRunAgent {
		return res, nil
	}

	s.validateNodeConfigOnAgent(ctx, node, prep, res)
	return res, nil
}

func (s *ClusterSyncer) validateNodeConfigOnAgent(
	ctx context.Context,
	node *store.Node,
	prep *preparedCandidate,
	res *NodeConfigValidation,
) {
	res.AgentChecked = true
	setAgentFailure := func(msg string) {
		b := false
		res.Valid = false
		res.AgentValid = &b
		res.AgentError = msg
		res.Errors = append(res.Errors, msg)
	}

	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		setAgentFailure(sanitizeSyncError(err))
		return
	}

	coreClient, ok := client.(CoreAgentClient)
	if !ok {
		setAgentFailure("agent client does not support /agent/v1/core/validate")
		return
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	vresp, verr := coreClient.ValidateCoreConfig(rpcCtx, &proto.ValidateCoreConfigRequest{
		CoreType: prep.coreType,
		Config:   string(prep.rendered.WireConfig),
	})
	cancel()
	if verr != nil {
		setAgentFailure(sanitizeSyncError(verr))
		return
	}

	b := vresp.Valid
	res.AgentValid = &b
	if !vresp.Valid {
		msg := sanitizeSyncText(vresp.Error)
		if msg == "" {
			msg = "agent reported invalid core config"
		}
		setAgentFailure(msg)
	}
}

// UpdateNodeConfig validates and persists node multi-core config settings cleanly, and when
// candidate.Apply is true executes the config push using a detached context (context.WithoutCancel)
// with a bounded timeout so HTTP client disconnect cannot leave an apply half-finished.
func (s *ClusterSyncer) UpdateNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigApplyResult, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	prep, err := s.prepareAndRenderCandidate(ctx, *node, &candidate, true)
	if err != nil {
		return nil, err
	}

	updated := prep.node
	if candidate.ConfigTemplate != nil {
		if strings.TrimSpace(*candidate.ConfigTemplate) == "" {
			updated.ConfigTemplateEnc = ""
		} else {
			enc, eerr := s.box.EncryptString(*candidate.ConfigTemplate)
			if eerr != nil {
				return nil, fmt.Errorf("sync: encrypt config template: %w", eerr)
			}
			updated.ConfigTemplateEnc = enc
		}
	}

	if err := s.store.UpdateNode(ctx, &updated); err != nil {
		return nil, err
	}
	saved, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	result := &NodeConfigApplyResult{
		Node:         saved,
		CoreType:     prep.coreType,
		ConfigMode:   prep.configMode,
		CoreConfig:   prep.coreConfigRaw,
		RenderedHash: prep.rendered.FullHash,
	}

	if candidate.Apply {
		s.applyUpdatedNodeConfigDetached(ctx, saved, result)
	}
	return result, nil
}

// ResetNodeConfig resets config_mode to "managed" and clears any stored config_template_enc
// override, validating against the active cluster graph before persisting.
func (s *ClusterSyncer) ResetNodeConfig(ctx context.Context, nodeID int64, apply bool) (*NodeConfigApplyResult, error) {
	managed := core.ConfigModeManaged
	emptyTmpl := ""
	return s.UpdateNodeConfig(ctx, nodeID, NodeConfigCandidate{
		ConfigMode:     &managed,
		ConfigTemplate: &emptyTmpl,
		Apply:          apply,
	})
}

func (s *ClusterSyncer) applyUpdatedNodeConfigDetached(ctx context.Context, saved *store.Node, result *NodeConfigApplyResult) {
	if saved == nil || !saved.Enabled {
		if saved != nil && !saved.Enabled {
			result.ApplyError = ErrNodeDisabled.Error()
		}
		return
	}

	timeout := max(s.agentTimeout*2, defaultDetachedApplyTimeout)
	applyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()

	loaded, err := s.loadClusterState(applyCtx, true, saved.ID)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return
	}
	item, err := s.renderClusterNodeConfig(loaded, *saved)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return
	}
	_, appliedHash, err := s.pushItemWithOptions(applyCtx, item, false)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return
	}
	result.Applied = true
	result.AppliedHash = appliedHash
}

// ValidateNodeCandidateAgainstChains checks whether updating node fields (e.g., core_type or
// core_config via PATCH /api/v1/nodes/{id}) keeps the node valid and preserves all active chains.
func (s *ClusterSyncer) ValidateNodeCandidateAgainstChains(ctx context.Context, candidate store.Node) error {
	_, err := s.prepareAndRenderCandidate(ctx, candidate, nil, true)
	return err
}

func (s *ClusterSyncer) prepareAndRenderCandidate(
	ctx context.Context,
	base store.Node,
	cand *NodeConfigCandidate,
	validateChainGraph bool,
) (*preparedCandidate, error) {
	reg := s.registry
	if reg == nil {
		reg = core.DefaultRegistry()
	}

	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: list nodes: %w", err)
	}
	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: list subscriptions: %w", err)
	}
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list chains: %w", err)
	}

	candidateNode, drv, spec, overrideTmpl, err := applyCandidateNodeOverrides(base, cand, reg)
	if err != nil {
		return nil, err
	}

	mergedNodes := replaceOrAppendNode(allNodes, candidateNode)
	nodeConfigs, nodeContexts, err := s.buildClusterNodeConfigs(mergedNodes, true, candidateNode.ID)
	if err != nil {
		return nil, err
	}
	templatePlain := applyTemplateOverride(nodeConfigs, nodeContexts, candidateNode.ID, candidateNode.ConfigMode, overrideTmpl)

	if err := drv.ValidateNode(nodeContexts[candidateNode.ID]); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}

	state, err := s.buildCandidateClusterState(ctx, nodeConfigs, chains, subs)
	if err != nil {
		return nil, err
	}
	graph, err := resolveCandidateChainGraph(reg, state, candidateNode.ID, validateChainGraph)
	if err != nil {
		return nil, err
	}

	haproxyMirrors, err := loadHAProxyMirrorsFromStore(ctx, s.store, s.effectiveHAProxyMirrorPort())
	if err != nil {
		return nil, fmt.Errorf("sync: list mirrors for candidate render: %w", err)
	}
	rendered, legacyHash, err := renderCandidateWireConfig(drv, state, candidateNode, nodeContexts, graph, haproxyMirrors, reg)
	if err != nil {
		return nil, err
	}

	coreJSONOut := json.RawMessage(candidateNode.CoreConfigJSON)
	if len(coreJSONOut) == 0 {
		coreJSONOut = json.RawMessage("{}")
	}

	return &preparedCandidate{
		node:          candidateNode,
		driver:        drv,
		spec:          spec,
		coreType:      candidateNode.CoreType,
		configMode:    candidateNode.ConfigMode,
		coreConfigRaw: coreJSONOut,
		templatePlain: templatePlain,
		loaded: &loadedCluster{
			state:          state,
			storeNodes:     mergedNodes,
			nodeContexts:   nodeContexts,
			graph:          graph,
			haproxyMirrors: haproxyMirrors,
		},
		rendered:   rendered,
		legacyHash: legacyHash,
	}, nil
}

func applyCandidateNodeOverrides(
	base store.Node,
	cand *NodeConfigCandidate,
	reg *core.Registry,
) (store.Node, core.CoreDriver, core.CoreSpec, *string, error) {
	candidateNode := base
	var overrideTmpl *string
	if cand != nil {
		if cand.CoreType != nil {
			candidateNode.CoreType = normalizeNodeCoreType(*cand.CoreType)
		}
		if cand.ConfigMode != nil {
			candidateNode.ConfigMode = normalizeNodeConfigMode(*cand.ConfigMode)
		}
		if cand.CoreConfig != nil {
			rawStr := strings.TrimSpace(string(*cand.CoreConfig))
			if rawStr == "" || rawStr == "null" {
				rawStr = "{}"
			}
			candidateNode.CoreConfigJSON = rawStr
		}
		overrideTmpl = cand.ConfigTemplate
	}

	coreType := normalizeNodeCoreType(candidateNode.CoreType)
	configMode := normalizeNodeConfigMode(candidateNode.ConfigMode)
	if coreType == core.CoreTypeNone {
		return store.Node{}, nil, core.CoreSpec{}, nil, fmt.Errorf("%w: node %q has core_type %q", ErrCoreNotConfigured, candidateNode.Name, core.CoreTypeNone)
	}
	drv, ok := reg.Get(coreType)
	if !ok {
		return store.Node{}, nil, core.CoreSpec{}, nil, fmt.Errorf("%w: unsupported core_type %q", ErrConfigValidation, coreType)
	}
	normCoreJSON, err := drv.NormalizeCoreConfig(candidateNode.CoreConfigJSON)
	if err != nil {
		return store.Node{}, nil, core.CoreSpec{}, nil, fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}
	candidateNode.CoreType = coreType
	candidateNode.ConfigMode = configMode
	candidateNode.CoreConfigJSON = normCoreJSON

	if coreType == core.CoreTypeXray {
		if err := syncCandidateXrayNode(&candidateNode); err != nil {
			return store.Node{}, nil, core.CoreSpec{}, nil, err
		}
	}
	return candidateNode, drv, drv.Spec(), overrideTmpl, nil
}

func syncCandidateXrayNode(candidateNode *store.Node) error {
	tempNC := xray.NodeConfig{
		ID:               candidateNode.ID,
		Name:             candidateNode.Name,
		CoreType:         candidateNode.CoreType,
		CoreConfigJSON:   candidateNode.CoreConfigJSON,
		ConfigMode:       candidateNode.ConfigMode,
		PublicIPv4:       candidateNode.PublicIPv4,
		PublicIPv6:       candidateNode.PublicIPv6,
		PublicDomain:     candidateNode.PublicDomain,
		PublishIPv6:      candidateNode.PublishIPv6,
		WGIP:             candidateNode.WGIP,
		RealityMode:      candidateNode.RealityMode,
		RealitySNI:       candidateNode.RealitySNI,
		RealityDest:      candidateNode.RealityDest,
		CoverTLSPort:     candidateNode.CoverTLSPort,
		ExitSNIMux:       candidateNode.ExitSNIMux,
		DirectPort:       candidateNode.DirectPort,
		TransitPort:      candidateNode.TransitPort,
		ClientTransport:  candidateNode.ClientTransport,
		TransitTransport: candidateNode.TransitTransport,
		RealityPublicKey: candidateNode.RealityPublicKey,
		RealityShortID:   candidateNode.RealityShortID,
		HostLabelBase:    candidateNode.HostLabelBase,
		Enabled:          candidateNode.Enabled,
	}
	xCfg, xerr := core.XrayCoreConfigFromNode(tempNC)
	if xerr != nil {
		return fmt.Errorf("%w: %w", ErrConfigValidation, xerr)
	}
	if err := core.ApplyXrayCoreConfigToNode(xCfg, &tempNC); err != nil {
		return fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}
	candidateNode.CoreConfigJSON = tempNC.CoreConfigJSON
	if tempNC.ClientTransport == xray.ClientTransportXHTTP || tempNC.ClientTransport == xray.ClientTransportVision {
		candidateNode.ClientTransport = tempNC.ClientTransport
	} else if candidateNode.ClientTransport == "" {
		candidateNode.ClientTransport = xray.ClientTransportXHTTP
	}
	candidateNode.TransitTransport = tempNC.TransitTransport
	candidateNode.RealityMode = tempNC.RealityMode
	candidateNode.RealitySNI = tempNC.RealitySNI
	candidateNode.RealityDest = tempNC.RealityDest
	candidateNode.CoverTLSPort = tempNC.CoverTLSPort
	candidateNode.ExitSNIMux = tempNC.ExitSNIMux
	candidateNode.DirectPort = tempNC.DirectPort
	candidateNode.TransitPort = tempNC.TransitPort
	return nil
}

func replaceOrAppendNode(allNodes []store.Node, candidateNode store.Node) []store.Node {
	merged := make([]store.Node, 0, len(allNodes)+1)
	found := false
	for _, n := range allNodes {
		if n.ID == candidateNode.ID {
			merged = append(merged, candidateNode)
			found = true
		} else {
			merged = append(merged, n)
		}
	}
	if !found {
		merged = append(merged, candidateNode)
	}
	return merged
}

func applyTemplateOverride(
	nodeConfigs []xray.NodeConfig,
	nodeContexts map[int64]core.NodeContext,
	nodeID int64,
	configMode string,
	overrideTmpl *string,
) string {
	for i, nc := range nodeConfigs {
		if nc.ID != nodeID {
			continue
		}
		if overrideTmpl != nil {
			nc.ConfigTemplate = *overrideTmpl
			nc.ConfigMode = configMode
			nodeConfigs[i] = nc
			nodeContexts[nc.ID] = core.NodeContextFromNode(nc)
		}
		return nc.ConfigTemplate
	}
	return ""
}

func (s *ClusterSyncer) buildCandidateClusterState(
	ctx context.Context,
	nodeConfigs []xray.NodeConfig,
	chains []store.Chain,
	subs []store.Subscription,
) (xray.ClusterState, error) {
	clusterIPs := xray.CollectClusterIPs(nodeConfigs)
	now := s.now().UTC()
	var (
		chainConfigs []xray.ChainConfig
		bindings     []xray.SubscriptionBinding
		err          error
	)
	if len(chains) > 0 {
		chainConfigs, bindings, err = s.loadGraphChainState(ctx, chains, subs, clusterIPs, true, now)
		if err != nil {
			return xray.ClusterState{}, err
		}
	}

	defaults := s.effectiveCoreDefaults()
	return xray.ClusterState{
		Nodes:         nodeConfigs,
		Chains:        chainConfigs,
		Bindings:      bindings,
		APIPort:       s.apiPort,
		XHTTPPath:     defaults.XHTTPPath,
		XHTTPMode:     defaults.XHTTPMode,
		XPaddingBytes: defaults.XPaddingBytes,
		Fingerprint:   defaults.Fingerprint,
	}, nil
}

func resolveCandidateChainGraph(
	reg *core.Registry,
	state xray.ClusterState,
	candidateNodeID int64,
	validateChainGraph bool,
) (*core.ChainGraph, error) {
	if !validateChainGraph {
		graph, _ := core.ResolveChainGraph(reg, state)
		return graph, nil
	}
	// Temporarily evaluate candidate node as Enabled in graph validation if chains reference it.
	graphState := state
	graphNodes := make([]xray.NodeConfig, len(state.Nodes))
	copy(graphNodes, state.Nodes)
	for i := range graphNodes {
		if graphNodes[i].ID == candidateNodeID {
			graphNodes[i].Enabled = true
			break
		}
	}
	graphState.Nodes = graphNodes
	graph, err := core.ResolveChainGraph(reg, graphState)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfigConflict, err)
	}
	return graph, nil
}

func renderCandidateWireConfig(
	drv core.CoreDriver,
	state xray.ClusterState,
	candidateNode store.Node,
	nodeContexts map[int64]core.NodeContext,
	graph *core.ChainGraph,
	haproxyMirrors map[int64]core.HAProxyMirrorConfig,
	reg *core.Registry,
) (core.RenderedConfig, string, error) {
	rendered, err := drv.Render(core.RenderContext{
		State:                  state,
		NodeName:               candidateNode.Name,
		Nodes:                  nodeContexts,
		Graph:                  graph,
		HAProxyMirrorsByNodeID: haproxyMirrors,
		Registry:               reg,
	})
	if err != nil {
		return core.RenderedConfig{}, "", fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}

	var legacyHash string
	if candidateNode.CoreType == core.CoreTypeXray {
		if cRaw, cHash, cerr := canonicalWireConfig(rendered.WireConfig); cerr == nil {
			rendered.WireConfig = cRaw
			rendered.FullHash = cHash
			legacyHash = cHash
		}
		if rRaw, _, rerr := canonicalWireConfig(rendered.RedactedWireConfig); rerr == nil {
			rendered.RedactedWireConfig = rRaw
		}
	}
	return rendered, legacyHash, nil
}

func (s *ClusterSyncer) fetchDeployedNodeConfig(ctx context.Context, node store.Node, coreType string) (rawCfg string, hash string, fetchErr string) {
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		return "", "", sanitizeSyncError(err)
	}
	if coreClient, ok := client.(CoreAgentClient); ok {
		rpcCtx, cancel := s.withAgentTimeout(ctx)
		resp, gerr := coreClient.GetCoreConfig(rpcCtx)
		cancel()
		if gerr == nil {
			h := strings.TrimSpace(resp.ConfigHash)
			if h == "" && resp.Config != "" {
				h = sha256HexBytes([]byte(resp.Config))
			}
			return resp.Config, h, ""
		}
		if !isLegacyEndpointNotFoundError(gerr) || coreType != core.CoreTypeXray {
			return "", "", sanitizeSyncError(gerr)
		}
	}

	// Legacy agent without /agent/v1/core/config: fall back to /health hash.
	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, herr := client.Health(healthCtx)
	cancelHealth()
	if herr != nil {
		return "", "", sanitizeSyncError(herr)
	}
	return "", strings.TrimSpace(health.ConfigHash), "agent does not support config inspection (/agent/v1/core/config)"
}

func redactConfigTextForCore(coreType, raw string) string {
	if raw == "" {
		return ""
	}
	if normalizeNodeCoreType(coreType) == core.CoreTypeXray {
		redacted, err := core.RedactXrayConfig([]byte(raw))
		if err == nil {
			return string(redacted)
		}
		return redactedConfigPlaceholder
	}
	return raw
}

func redactTemplateTextForCore(coreType, tmpl string) string {
	if tmpl == "" {
		return ""
	}
	if normalizeNodeCoreType(coreType) == core.CoreTypeXray {
		redacted, err := core.RedactXrayConfig([]byte(tmpl))
		if err == nil {
			return string(redacted)
		}
	}
	return redactedConfigPlaceholder
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
