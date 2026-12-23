package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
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
func (nc *NodeConfigService) GetNodeConfig(ctx context.Context, nodeID int64, revealSecrets bool) (*NodeConfigSnapshot, error) {
	s := nc.syncer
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
	prep, err := nc.prepareAndRenderCandidate(ctx, *node, nil, false)
	if err != nil {
		return nil, err
	}

	deployedRaw, deployedHash, fetchErr := nc.fetchDeployedNodeConfig(ctx, *node, prep.coreType)

	secretsMasked := !revealSecrets
	renderedText := string(prep.rendered.WireConfig)
	deployedText := deployedRaw
	templateText := prep.templatePlain
	if secretsMasked {
		renderedText = string(prep.rendered.RedactedWireConfig)
		if deployedText != "" {
			deployedText = redactConfigTextForCore(s.effectiveRegistry(), prep.coreType, deployedText)
		}
		if templateText != "" {
			templateText = redactTemplateTextForCore(s.effectiveRegistry(), prep.coreType, templateText)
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
func (nc *NodeConfigService) PreviewNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigPreview, error) {
	s := nc.syncer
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
	prep, err := nc.prepareAndRenderCandidate(ctx, *node, &candidate, true)
	if err != nil {
		return nil, err
	}
	if err := nc.validateCandidateManagedTLS(ctx, prep.node); err != nil {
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
		SubscriptionPreviews: buildNodeSubscriptionPreviews(s.effectiveRegistry(), prep),
	}, nil
}

// ValidateNodeConfig validates candidate config locally (schema, node context, chain graph,
// wire render/validation) and optionally performs an agent dry-run via /agent/v1/core/validate.
func (nc *NodeConfigService) ValidateNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigValidation, error) {
	s := nc.syncer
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

	prep, err := nc.prepareAndRenderCandidate(ctx, *node, &candidate, true)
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
	if tlsErr := nc.validateCandidateManagedTLS(ctx, prep.node); tlsErr != nil {
		return &NodeConfigValidation{
			Valid:      false,
			CoreType:   coreType,
			ConfigMode: configMode,
			Errors:     []string{sanitizeSyncError(tlsErr)},
		}, nil
	}

	res := &NodeConfigValidation{
		Valid:        true,
		CoreType:     prep.coreType,
		ConfigMode:   prep.configMode,
		RenderedHash: prep.rendered.FullHash,
	}
	appendSingboxBuildTagWarnings(prep, res)

	if prep.configMode != core.ConfigModeManaged && strings.TrimSpace(prep.templatePlain) == "" {
		res.Valid = false
		res.Errors = append(res.Errors, fmt.Sprintf("config_template is required when config_mode is %q", prep.configMode))
		return res, nil
	}

	if !candidate.DryRunAgent {
		return res, nil
	}

	nc.validateNodeConfigOnAgent(ctx, node, prep, res)
	return res, nil
}

func (nc *NodeConfigService) validateNodeConfigOnAgent(
	ctx context.Context,
	node *store.Node,
	prep *preparedCandidate,
	res *NodeConfigValidation,
) {
	s := nc.syncer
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
	dryRunWire, dryRunErr := nc.buildDryRunWireConfig(prep)
	if dryRunErr != nil {
		cancel()
		setAgentFailure(sanitizeSyncError(dryRunErr))
		return
	}
	vresp, verr := coreClient.ValidateCoreConfig(rpcCtx, &proto.ValidateCoreConfigRequest{
		CoreType: prep.coreType,
		Config:   dryRunWire,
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
// candidate.Apply is true pre-issues any missing ACME certificates OUTSIDE syncMu (with a full
// ACME timeout budget rather than the 30s config-push timeout) before applying the core config.
func (nc *NodeConfigService) UpdateNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigApplyResult, error) {
	s := nc.syncer
	result, saved, syncEmptyCerts, err := nc.PersistNodeConfig(ctx, nodeID, candidate)
	if err != nil {
		return nil, err
	}
	if !candidate.Apply {
		return result, nil
	}
	if saved != nil && saved.Enabled {
		if err := s.getReconciler().EnsureNodeTLSCertsDetached(ctx, *saved); err != nil {
			result.ApplyError = sanitizeSyncError(err)
			return result, nil
		}
	}
	nc.ApplyPersistedNodeConfig(ctx, saved, result, syncEmptyCerts)
	return result, nil
}

// PersistNodeConfig validates and persists a node config candidate under syncMu without
// performing external ACME issuance or pushing to the agent.
func (nc *NodeConfigService) PersistNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigApplyResult, *store.Node, bool, error) {
	s := nc.syncer
	if nodeID <= 0 {
		return nil, nil, false, fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, false, err
	}

	unlock := s.lockNode(nodeID)
	defer unlock()

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, nil, false, err
	}
	prep, err := nc.prepareAndRenderCandidate(ctx, *node, &candidate, true)
	if err != nil {
		return nil, nil, false, err
	}
	if err := nc.validateCandidateManagedTLS(ctx, prep.node); err != nil {
		return nil, nil, false, err
	}

	updated := prep.node
	if candidate.ConfigTemplate != nil {
		if strings.TrimSpace(*candidate.ConfigTemplate) == "" {
			updated.ConfigTemplateEnc = ""
		} else {
			enc, eerr := s.box.EncryptStringV2(*candidate.ConfigTemplate, store.AADNodeConfigTemplate(updated.ID))
			if eerr != nil {
				return nil, nil, false, fmt.Errorf("sync: encrypt config template: %w", eerr)
			}
			updated.ConfigTemplateEnc = enc
		}
	}

	if err := s.store.UpdateNode(ctx, &updated); err != nil {
		return nil, nil, false, err
	}
	saved, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, nil, false, err
	}
	syncEmptyCerts := false
	if mgr := s.getTLSCertManager(); mgr != nil {
		_, pruned, _ := mgr.ReconcileNodeDesiredCerts(ctx, *saved)
		syncEmptyCerts = pruned > 0
	}

	result := &NodeConfigApplyResult{
		Node:         saved,
		CoreType:     prep.coreType,
		ConfigMode:   prep.configMode,
		CoreConfig:   prep.coreConfigRaw,
		RenderedHash: prep.rendered.FullHash,
	}
	return result, saved, syncEmptyCerts, nil
}

// ApplyPersistedNodeConfig acquires the per-node lock to push a previously persisted node
// config (plus any already-issued TLS certificates), then releases it and reconciles
// affected upstream peers in reverse topological DAG waves.
func (nc *NodeConfigService) ApplyPersistedNodeConfig(ctx context.Context, saved *store.Node, result *NodeConfigApplyResult, syncEmptyCerts bool) {
	s := nc.syncer
	if saved == nil || saved.ID <= 0 {
		return
	}
	timeout := max(s.agentTimeout*2, defaultDetachedApplyTimeout)
	applyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()

	unlock := s.lockNode(saved.ID)
	ok := nc.applyUpdatedNodeConfigDetachedLocked(applyCtx, saved, result, syncEmptyCerts)
	unlock()
	if !ok {
		return
	}
	if upstreamWarnings, upstreamErr := s.reconcileUpstreamPeersWavesWithWarnings(applyCtx, saved.ID); upstreamErr != nil {
		result.ApplyError = sanitizeSyncError(upstreamErr)
	} else if len(upstreamWarnings) > 0 {
		s.effectiveLogger().WarnContext(applyCtx, "upstream peer reconciliation completed with warnings",
			slog.Int64("target_node_id", saved.ID),
			slog.Any("warnings", upstreamWarnings),
		)
	}
}

// ResetNodeConfig resets config_mode to "managed" and clears any stored config_template_enc
// override, validating against the active cluster graph before persisting.
func (nc *NodeConfigService) ResetNodeConfig(ctx context.Context, nodeID int64, apply bool) (*NodeConfigApplyResult, error) {
	managed := core.ConfigModeManaged
	emptyTmpl := ""
	return nc.UpdateNodeConfig(ctx, nodeID, NodeConfigCandidate{
		ConfigMode:     &managed,
		ConfigTemplate: &emptyTmpl,
		Apply:          apply,
	})
}

func (nc *NodeConfigService) applyUpdatedNodeConfigDetachedLocked(applyCtx context.Context, saved *store.Node, result *NodeConfigApplyResult, syncEmptyCerts bool) bool {
	s := nc.syncer
	if saved == nil || saved.ID <= 0 {
		return false
	}

	// Re-read the node under its per-node lock so concurrent disable/delete/edit during ACME
	// issuance cannot push config to a disabled/deleted node or render mismatched state.
	fresh, err := s.store.GetNodeByID(applyCtx, saved.ID)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return false
	}
	result.Node = fresh
	result.CoreType = normalizeNodeCoreType(fresh.CoreType)
	result.ConfigMode = normalizeNodeConfigMode(fresh.ConfigMode)
	if !fresh.Enabled {
		result.ApplyError = ErrNodeDisabled.Error()
		return false
	}

	primedNode, _, err := s.getTelemetry().primeNodeRuntimeInfo(applyCtx, *fresh)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return false
	}

	loaded, err := s.loadClusterState(applyCtx, true, primedNode.ID)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return false
	}
	item, err := nc.renderClusterNodeConfig(loaded, primedNode)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return false
	}
	if syncEmptyCerts {
		if err := s.getReconciler().syncPersistedNodeTLSCertsBeforeApply(applyCtx, item.node, true); err != nil {
			result.ApplyError = sanitizeSyncError(err)
			return false
		}
	}
	_, appliedHash, err := s.getReconciler().pushItemWithOptions(applyCtx, item, false)
	if err != nil {
		result.ApplyError = sanitizeSyncError(err)
		return false
	}
	result.Applied = true
	result.AppliedHash = appliedHash
	return true
}

func collectUpstreamPeerNodeIDs(targetNodeID int64, storeNodes []store.Node, chains []topology.ChainConfig) map[int64]struct{} {
	coreByID := make(map[int64]string, len(storeNodes))
	enabledByID := make(map[int64]bool, len(storeNodes))
	for _, n := range storeNodes {
		coreByID[n.ID] = normalizeNodeCoreType(n.CoreType)
		enabledByID[n.ID] = n.Enabled
	}
	out := make(map[int64]struct{})
	for _, c := range chains {
		if !c.Enabled || c.EgressMode == topology.ChainModeBlackhole {
			continue
		}
		hops := sortedChainHops(c.Hops)
		targetIdx := -1
		for i, h := range hops {
			if h.Kind != topology.ChainHopKindGateway && h.NodeID == targetNodeID {
				targetIdx = i
				break
			}
		}
		if targetIdx <= 0 {
			continue
		}
		for i := 0; i < targetIdx; i++ {
			h := hops[i]
			if h.Kind == topology.ChainHopKindGateway || h.NodeID <= 0 || h.NodeID == targetNodeID {
				continue
			}
			if enabledByID[h.NodeID] && coreByID[h.NodeID] != core.CoreTypeNone {
				out[h.NodeID] = struct{}{}
			}
		}
	}
	return out
}

func (nc *NodeConfigService) buildDryRunWireConfig(prep *preparedCandidate) (string, error) {
	s := nc.syncer
	if prep == nil {
		return "", nil
	}
	if prep.coreType != core.CoreTypeXray || prep.configMode == core.ConfigModeRaw || prep.loaded == nil {
		return string(prep.rendered.WireConfig), nil
	}
	reg := s.effectiveRegistry()
	previewNodes, matchingChains, syntheticInbounds := buildPreviewNodesAndChains(reg, prep)
	if len(syntheticInbounds) == 0 {
		return string(prep.rendered.WireConfig), nil
	}
	synthState := prep.loaded.state
	synthState.Nodes = previewNodes
	// Merge real chains + synthetic direct chains for unbound inbounds.
	existingIDs := make(map[int64]struct{}, len(synthState.Chains))
	for _, c := range synthState.Chains {
		existingIDs[c.ID] = struct{}{}
	}
	mergedChains := append([]topology.ChainConfig(nil), synthState.Chains...)
	mergedBindings := append([]topology.SubscriptionBinding(nil), synthState.Bindings...)
	for _, mc := range matchingChains {
		if _, exists := existingIDs[mc.ID]; exists {
			continue
		}
		mergedChains = append(mergedChains, mc)
		mergedBindings = append(mergedBindings, topology.SubscriptionBinding{
			XrayEmail:  "dryrun@waygate.local",
			SubToken:   "dryrun-token",
			ChainID:    mc.ID,
			ClientUUID: samplePreviewClientUUID,
			Status:     topology.UserStatusActive,
			Enabled:    true,
		})
	}
	synthState.Chains = mergedChains
	synthState.Bindings = mergedBindings

	synthContexts := make(map[int64]core.NodeContext, len(prep.loaded.nodeContexts))
	for k, v := range prep.loaded.nodeContexts {
		synthContexts[k] = v
	}
	for _, n := range previewNodes {
		if n.ID == prep.node.ID {
			synthContexts[n.ID] = core.NodeContextFromNode(n)
			break
		}
	}
	synthCompiled, err := core.CompileClusterWithOptions(reg, synthState, core.CompileOptions{})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}
	rendered, _, err := renderCandidateWireConfig(prep.driver, synthState, prep.node, synthContexts, synthCompiled, prep.loaded.haproxyMirrors, reg)
	if err != nil {
		return "", err
	}
	return string(rendered.WireConfig), nil
}

// ValidateNodeCandidateAgainstChains checks whether updating node fields (e.g., core_type or
// core_config via PATCH /api/v1/nodes/{id}) keeps the node valid and preserves all active chains.
func (nc *NodeConfigService) ValidateNodeCandidateAgainstChains(ctx context.Context, candidate store.Node) error {
	prep, err := nc.prepareAndRenderCandidate(ctx, candidate, nil, true)
	if err != nil {
		return err
	}
	return nc.validateCandidateManagedTLS(ctx, prep.node)
}

func (nc *NodeConfigService) validateCandidateManagedTLS(ctx context.Context, node store.Node) error {
	s := nc.syncer
	mgr := s.getTLSCertManager()
	if mgr == nil {
		return nil
	}
	if err := mgr.ValidateNodeManagedTLSCerts(ctx, node); err != nil {
		return fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}
	return nil
}

func (nc *NodeConfigService) prepareAndRenderCandidate(
	ctx context.Context,
	base store.Node,
	cand *NodeConfigCandidate,
	validateChainGraph bool,
) (*preparedCandidate, error) {
	s := nc.syncer
	reg := s.effectiveRegistry()

	allNodes, subs, chains, err := nc.loadCandidateStoreInputs(ctx)
	if err != nil {
		return nil, err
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
	if err := nc.validateCandidatePostDriverChecks(ctx, reg, candidateNode, nodeContexts[candidateNode.ID], nodeConfigs, allNodes, mergedNodes, chains, validateChainGraph); err != nil {
		return nil, err
	}

	state, err := nc.buildCandidateClusterState(ctx, nodeConfigs, chains, subs)
	if err != nil {
		return nil, err
	}
	compiled, err := compileCandidateCluster(reg, state, candidateNode.ID, validateChainGraph)
	if err != nil {
		return nil, err
	}

	haproxyMirrors, err := loadHAProxyMirrorsFromStore(ctx, s.store, nc.effectiveHAProxyMirrorPort())
	if err != nil {
		return nil, fmt.Errorf("sync: list mirrors for candidate render: %w", err)
	}
	rendered, legacyHash, err := renderCandidateWireConfig(drv, state, candidateNode, nodeContexts, compiled, haproxyMirrors, reg)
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
			compiled:       compiled,
			haproxyMirrors: haproxyMirrors,
			registry:       reg,
		},
		rendered:   rendered,
		legacyHash: legacyHash,
	}, nil
}

func (nc *NodeConfigService) loadCandidateStoreInputs(ctx context.Context) ([]store.Node, []store.Subscription, []store.Chain, error) {
	s := nc.syncer
	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("sync: list nodes: %w", err)
	}
	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("sync: list subscriptions: %w", err)
	}
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("sync: list chains: %w", err)
	}
	return allNodes, subs, chains, nil
}

func applyCandidateNodeOverrides(
	base store.Node,
	cand *NodeConfigCandidate,
	reg *core.Registry,
) (store.Node, core.CoreDriver, core.CoreSpec, *string, error) {
	candidateNode := base
	var overrideTmpl *string
	var rawSubmittedCoreJSON string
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
			rawSubmittedCoreJSON = rawStr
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

	if err := syncCandidateNodeConfig(reg, &candidateNode, rawSubmittedCoreJSON); err != nil {
		return store.Node{}, nil, core.CoreSpec{}, nil, err
	}
	return candidateNode, drv, drv.Spec(), overrideTmpl, nil
}

func syncCandidateNodeConfig(reg *core.Registry, candidateNode *store.Node, rawSubmittedJSON string) error {
	tempNC := storeNodeToXrayNodeConfig(*candidateNode)
	if err := core.SyncNodeConfigWithSubmitted(reg, &tempNC, rawSubmittedJSON); err != nil {
		return fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}
	candidateNode.CoreConfigJSON = tempNC.CoreConfigJSON
	switch candidateNode.CoreType {
	case core.CoreTypeSingbox:
		candidateNode.RealityMode = tempNC.RealityMode
		candidateNode.RealitySNI = tempNC.RealitySNI
		candidateNode.RealityDest = tempNC.RealityDest
		candidateNode.CoverTLSPort = tempNC.CoverTLSPort
	case core.CoreTypeXray:
		if tempNC.ClientTransport == topology.ClientTransportXHTTP || tempNC.ClientTransport == topology.ClientTransportVision {
			candidateNode.ClientTransport = tempNC.ClientTransport
		} else if candidateNode.ClientTransport == "" {
			candidateNode.ClientTransport = topology.ClientTransportXHTTP
		}
		candidateNode.TransitTransport = tempNC.TransitTransport
		candidateNode.RealityMode = tempNC.RealityMode
		candidateNode.RealitySNI = tempNC.RealitySNI
		candidateNode.RealityDest = tempNC.RealityDest
		candidateNode.CoverTLSPort = tempNC.CoverTLSPort
		candidateNode.ExitSNIMux = tempNC.ExitSNIMux
		candidateNode.DirectPort = tempNC.DirectPort
		candidateNode.TransitPort = tempNC.TransitPort
	}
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
	nodeConfigs []topology.NodeConfig,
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

func (nc *NodeConfigService) buildCandidateClusterState(
	ctx context.Context,
	nodeConfigs []topology.NodeConfig,
	chains []store.Chain,
	subs []store.Subscription,
) (topology.ClusterState, error) {
	s := nc.syncer
	clusterIPs := topology.CollectClusterIPs(nodeConfigs)
	now := s.now().UTC()
	var (
		chainConfigs []topology.ChainConfig
		bindings     []topology.SubscriptionBinding
		err          error
	)
	if len(chains) > 0 {
		chainConfigs, bindings, err = s.loadGraphChainState(ctx, chains, subs, clusterIPs, true, now)
		if err != nil {
			return topology.ClusterState{}, err
		}
	}

	defaults := nc.effectiveCoreDefaults()
	return topology.ClusterState{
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

func compileCandidateCluster(
	reg *core.Registry,
	state topology.ClusterState,
	candidateNodeID int64,
	validateChainGraph bool,
) (*topology.CompiledCluster, error) {
	compileOpts := core.CompileOptions{}
	if !validateChainGraph {
		compiled, _ := core.CompileClusterWithOptions(reg, state, compileOpts)
		return compiled, nil
	}
	// Temporarily evaluate candidate node as Enabled in topology validation if chains reference it.
	graphState := state
	graphNodes := make([]topology.NodeConfig, len(state.Nodes))
	copy(graphNodes, state.Nodes)
	for i := range graphNodes {
		if graphNodes[i].ID == candidateNodeID {
			graphNodes[i].Enabled = true
			break
		}
	}
	graphState.Nodes = graphNodes
	compiled, err := core.CompileClusterWithOptions(reg, graphState, compileOpts)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfigConflict, err)
	}
	return compiled, nil
}

func renderCandidateWireConfig(
	drv core.CoreDriver,
	state topology.ClusterState,
	candidateNode store.Node,
	nodeContexts map[int64]core.NodeContext,
	compiled *topology.CompiledCluster,
	haproxyMirrors map[int64]core.HAProxyMirrorConfig,
	reg *core.Registry,
) (core.RenderedConfig, string, error) {
	rendered, err := drv.Render(core.RenderContext{
		State:                  state,
		NodeName:               candidateNode.Name,
		Nodes:                  nodeContexts,
		Compiled:               compiled,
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

func (nc *NodeConfigService) fetchDeployedNodeConfig(ctx context.Context, node store.Node, coreType string) (rawCfg string, hash string, fetchErr string) {
	s := nc.syncer
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		return "", "", sanitizeSyncError(err)
	}
	if coreClient, ok := client.(CoreAgentClient); ok {
		rpcCtx, cancel := s.withAgentTimeout(ctx)
		resp, gerr := coreClient.GetCoreConfig(rpcCtx)
		cancel()
		if gerr == nil && resp != nil {
			h := strings.TrimSpace(resp.ConfigHash)
			if h == "" && resp.Config != "" {
				h = sha256HexBytes([]byte(resp.Config))
			}
			if resp.Config == "" && h == "" {
				s.effectiveLogger().WarnContext(ctx, "GetCoreConfig returned empty config and hash while inspecting node config",
					slog.Int64("node_id", node.ID),
					slog.String("node_name", SanitizeReconcileTextMax(node.Name, maxReconcileNodeNameRunes)),
					slog.String("core_type", coreType),
				)
				return "", "", "agent returned empty config and hash for /agent/v1/core/config"
			}
			return resp.Config, h, ""
		}
		if gerr == nil {
			s.effectiveLogger().WarnContext(ctx, "GetCoreConfig returned nil response while inspecting node config",
				slog.Int64("node_id", node.ID),
				slog.String("node_name", SanitizeReconcileTextMax(node.Name, maxReconcileNodeNameRunes)),
				slog.String("core_type", coreType),
			)
			return "", "", "agent returned empty response for /agent/v1/core/config"
		}
		if !isLegacyEndpointNotFoundError(gerr) || coreType != core.CoreTypeXray {
			sanitized := sanitizeSyncError(gerr)
			s.effectiveLogger().WarnContext(ctx, "GetCoreConfig failed while inspecting node config",
				slog.Int64("node_id", node.ID),
				slog.String("node_name", SanitizeReconcileTextMax(node.Name, maxReconcileNodeNameRunes)),
				slog.String("core_type", coreType),
				slog.String("err", sanitized),
			)
			return "", "", sanitized
		}
		s.effectiveLogger().WarnContext(ctx, "GetCoreConfig unsupported by legacy agent; falling back to /health hash",
			slog.Int64("node_id", node.ID),
			slog.String("node_name", SanitizeReconcileTextMax(node.Name, maxReconcileNodeNameRunes)),
			slog.String("core_type", coreType),
			slog.String("err", sanitizeSyncError(gerr)),
		)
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

func redactConfigTextForCore(reg *core.Registry, coreType, raw string) string {
	if raw == "" {
		return ""
	}
	ct := normalizeNodeCoreType(coreType)
	if ct == core.CoreTypeNone || ct == core.CoreTypeHAProxy {
		return raw
	}
	redacted, err := core.RedactCoreConfig(effectiveCoreRegistry(reg), ct, []byte(raw))
	if err == nil {
		return string(redacted)
	}
	return redactedConfigPlaceholder
}

func redactTemplateTextForCore(reg *core.Registry, coreType, tmpl string) string {
	if tmpl == "" {
		return ""
	}
	ct := normalizeNodeCoreType(coreType)
	if ct == core.CoreTypeXray || ct == core.CoreTypeSingbox {
		redacted, err := core.RedactCoreConfig(effectiveCoreRegistry(reg), ct, []byte(tmpl))
		if err == nil {
			return string(redacted)
		}
	}
	return redactedConfigPlaceholder
}

func (nc *NodeConfigService) validateCandidatePostDriverChecks(
	ctx context.Context,
	reg *core.Registry,
	candidateNode store.Node,
	candidateCtx core.NodeContext,
	nodeConfigs []topology.NodeConfig,
	prevNodes []store.Node,
	mergedNodes []store.Node,
	chains []store.Chain,
	validateChainGraph bool,
) error {
	s := nc.syncer
	if s.resolveIPs != nil && (candidateNode.CoreType == core.CoreTypeXray || candidateNode.CoreType == core.CoreTypeSingbox) {
		clusterIPs := topology.CollectClusterIPs(nodeConfigs)
		candXrayNode := candidateCtx.NormalizedNode()
		for _, dest := range topology.CollectNodeExternalRealityDestsWithResolver(candXrayNode, s.effectiveRegistry().NodeParserResolver()) {
			if err := topology.ValidateExternalDestWithResolver(ctx, dest, clusterIPs, s.resolveIPs); err != nil {
				return fmt.Errorf("%w: external reality_dest %q: %w", ErrConfigValidation, dest, err)
			}
		}
	}
	if !validateChainGraph {
		return nil
	}
	if err := validateCandidateClientInboundRefs(reg, candidateNode, candidateCtx, prevNodes, mergedNodes, chains); err != nil {
		return err
	}
	if err := validateCandidateTransitInboundRefs(reg, candidateNode, candidateCtx, chains); err != nil {
		return err
	}
	return nc.validateCandidateDedicatedMirrorPorts(ctx, candidateNode)
}

func validateCandidateTransitInboundRefs(
	reg *core.Registry,
	candidateNode store.Node,
	candidateCtx core.NodeContext,
	chains []store.Chain,
) error {
	if len(chains) == 0 {
		return nil
	}
	inbounds, err := core.ResolveNodeTransitInbounds(reg, candidateCtx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}
	for _, ch := range chains {
		for _, hop := range ch.Hops {
			if !hop.IsNode() || hop.NodeIDValue() != candidateNode.ID {
				continue
			}
			for _, rawTag := range []string{hop.TransitInboundTag, hop.FallbackTransitInboundTag} {
				tag := strings.TrimSpace(rawTag)
				if tag == "" {
					continue
				}
				desc, found := core.FindTransitInbound(inbounds, tag)
				if !found {
					return fmt.Errorf("%w: cannot remove or rename transit_inbound %q on node %q while chain %q references it", ErrConfigConflict, tag, candidateNode.Name, ch.Name)
				}
				if !desc.Enabled {
					return fmt.Errorf("%w: cannot disable transit_inbound %q on node %q while chain %q references it", ErrConfigConflict, tag, candidateNode.Name, ch.Name)
				}
			}
		}
	}
	return nil
}

func validateCandidateClientInboundRefs(
	reg *core.Registry,
	candidateNode store.Node,
	candidateCtx core.NodeContext,
	prevNodes []store.Node,
	mergedNodes []store.Node,
	chains []store.Chain,
) error {
	if len(chains) == 0 {
		return nil
	}
	prevByID := indexStoreNodesByID(prevNodes)
	mergedByID := indexStoreNodesByID(mergedNodes)
	inbounds, err := core.ResolveNodeClientInbounds(reg, candidateCtx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrConfigValidation, err)
	}
	isXray := candidateCtx.EffectiveCoreType() == core.CoreTypeXray
	for _, ch := range chains {
		tag := strings.TrimSpace(ch.ClientInboundTag)
		if !chainTerminatesOnNode(ch.Hops, prevByID, mergedByID, candidateNode.ID) {
			continue
		}
		if tag == "" {
			if isXray {
				if _, found := core.FindClientInbound(inbounds, ""); !found {
					return fmt.Errorf("%w: cannot disable primary client inbound on node %q while chain %q references it", ErrConfigConflict, candidateNode.Name, ch.Name)
				}
			}
			continue
		}
		desc, found := core.FindClientInbound(inbounds, tag)
		if !found {
			return fmt.Errorf("%w: cannot remove or rename client_inbound %q on node %q while chain %q references it", ErrConfigConflict, tag, candidateNode.Name, ch.Name)
		}
		if !desc.Enabled && ch.Enabled && ch.EgressMode != topology.ChainModeBlackhole {
			return fmt.Errorf("%w: cannot disable client_inbound %q on node %q while enabled chain %q references it", ErrConfigConflict, tag, candidateNode.Name, ch.Name)
		}
	}
	return nil
}

func indexStoreNodesByID(nodes []store.Node) map[int64]store.Node {
	out := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out
}

func chainTerminatesOnNode(hops []store.ChainHop, prevByID, mergedByID map[int64]store.Node, nodeID int64) bool {
	sorted := sortedStoreChainHops(hops)
	return hopIndexTargetsNode(sorted, resolveStoreChainTerminatingIdx(sorted, prevByID), nodeID) ||
		hopIndexTargetsNode(sorted, resolveStoreChainTerminatingIdx(sorted, mergedByID), nodeID)
}

func hopIndexTargetsNode(hops []store.ChainHop, idx int, nodeID int64) bool {
	return idx >= 0 && idx < len(hops) && hops[idx].IsNode() && hops[idx].NodeIDValue() == nodeID
}

func (nc *NodeConfigService) validateCandidateDedicatedMirrorPorts(ctx context.Context, candidateNode store.Node) error {
	s := nc.syncer
	if normalizeNodeCoreType(candidateNode.CoreType) != core.CoreTypeXray {
		return nil
	}
	mirrors, err := s.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &candidateNode.ID})
	if err != nil {
		return fmt.Errorf("sync: list mirrors for node %q: %w", candidateNode.Name, err)
	}
	if len(mirrors) == 0 {
		return nil
	}
	portCfg := effectiveNodeMirrorPorts(candidateNode)
	for _, mir := range mirrors {
		if !mir.Enabled || mir.ListenMode != store.MirrorListenModeDedicatedPort {
			continue
		}
		if col := checkStaticNodePortCollision(nc.syncer.effectiveRegistry(), candidateNode, portCfg, mir.ListenPort); col != nil {
			return fmt.Errorf("%w: %s (mirror %q)", ErrConfigConflict, col.message, mir.Domain)
		}
	}
	return nil
}

func appendSingboxBuildTagWarnings(prep *preparedCandidate, res *NodeConfigValidation) {
	if prep == nil || res == nil || prep.coreType != core.CoreTypeSingbox || prep.configMode == core.ConfigModeManaged {
		return
	}
	tags := singboxBuildTagsFromNode(prep.node)
	if tags == nil || !tags.Known {
		return
	}
	var parsed struct {
		Experimental *struct {
			V2RayAPI any `json:"v2ray_api"`
			ClashAPI any `json:"clash_api"`
		} `json:"experimental"`
	}
	if err := json.Unmarshal(prep.rendered.WireConfig, &parsed); err != nil || parsed.Experimental == nil {
		return
	}
	if parsed.Experimental.V2RayAPI != nil && !tags.HasV2RayAPI {
		res.Warnings = append(res.Warnings, "experimental.v2ray_api is configured, but the node's sing-box binary lacks the with_v2ray_api build tag")
	}
	if parsed.Experimental.ClashAPI != nil && !tags.HasClashAPI {
		res.Warnings = append(res.Warnings, "experimental.clash_api is configured, but the node's sing-box binary lacks the with_clash_api build tag")
	}
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
