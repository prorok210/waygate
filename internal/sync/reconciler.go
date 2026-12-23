package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// Reconciler coordinates topology applies, drift reconciliation, restarts, live user sync, and non-live revocation handling.
type Reconciler struct {
	syncer *ClusterSyncer
}

func (r *Reconciler) scheduleSingboxQuotaReload(nodeID int64) {
	s := r.syncer
	if s == nil || nodeID <= 0 {
		return
	}
	s.singboxReloadMu.Lock()
	if s.singboxReloadClosed || !s.singboxAutoReload || s.singboxReloadCtx == nil || s.singboxReloadCtx.Err() != nil {
		s.singboxReloadMu.Unlock()
		return
	}
	if prev, exists := s.singboxReloadTimers[nodeID]; exists {
		prev.Stop()
		delete(s.singboxReloadTimers, nodeID)
	}
	debounce := s.singboxReloadDebounce
	if debounce <= 0 {
		debounce = 5 * time.Second
	}
	ctx := s.singboxReloadCtx
	var self *time.Timer
	self = time.AfterFunc(debounce, func() {
		s.singboxReloadMu.Lock()
		if s.singboxReloadTimers[nodeID] != self {
			s.singboxReloadMu.Unlock()
			return
		}
		delete(s.singboxReloadTimers, nodeID)
		if s.singboxReloadClosed || !s.singboxAutoReload || ctx.Err() != nil {
			s.singboxReloadMu.Unlock()
			return
		}
		// Register active work while holding singboxReloadMu so Close() cannot invoke Wait()
		// concurrently with Add(1) from a counter of zero.
		s.singboxReloadWG.Add(1)
		s.singboxReloadMu.Unlock()
		defer s.singboxReloadWG.Done()

		if _, err := r.SyncNode(ctx, nodeID); err != nil && ctx.Err() == nil {
			s.effectiveLogger().WarnContext(ctx, "sing-box debounced quota reload failed",
				slog.Int64("node_id", nodeID),
				slog.String("err", sanitizeSyncError(err)),
			)
		}
	})
	s.singboxReloadTimers[nodeID] = self
	s.singboxReloadMu.Unlock()
}

func (r *Reconciler) reconcileTopoNodeWithSnapshotLocked(ctx context.Context, loaded *loadedCluster, item renderedNodeConfig) (*nodeDeploySnapshot, bool, error) {
	s := r.syncer
	matchKind, prevFullHash := s.getNodeConfig().classifyTopoNodeMatch(item)
	if matchKind == topoMatchChanged {
		updatedNode, primed, err := s.getTelemetry().primeNodeRuntimeInfo(ctx, item.node)
		if err != nil {
			return nil, false, err
		}
		if primed {
			localLoaded := r.cloneLoadedClusterWithUpdatedNode(loaded, updatedNode)
			updatedItem, rerr := s.getNodeConfig().renderClusterNodeConfig(localLoaded, updatedNode)
			if rerr != nil {
				return nil, false, rerr
			}
			item = updatedItem
		}
		client, err := s.clientFactory.ClientForNode(item.node)
		if err != nil {
			_ = s.recordNodeTransportError(ctx, item.node, err)
			return nil, false, newNodeApplyError(item.node, ConciseTransportReason(err), err)
		}
		if client == nil {
			nerr := fmt.Errorf("sync: client factory returned nil client for node %q", item.node.Name)
			_ = s.recordNodeTransportError(ctx, item.node, nerr)
			return nil, false, newNodeApplyError(item.node, SanitizeReconcileText(nerr.Error()), nerr)
		}
		snap := s.snapshotNodeDeployConfig(ctx, client, item)
		_, _, mutated, err := r.pushItemWithClient(ctx, client, item, false)
		return snap, mutated, err
	}

	client, health, err := s.getTelemetry().fetchNodeHealth(ctx, item.node, "reconcile")
	if err != nil {
		return nil, false, err
	}
	if !healthCoreRunning(health, item.coreType) {
		snap := s.snapshotNodeDeployConfig(ctx, client, item)
		_, _, mutated, err := r.pushItemWithClient(ctx, client, item, false)
		return snap, mutated, err
	}
	snap := s.snapshotNodeDeployConfig(ctx, client, item)
	mutated, err := r.reconcileHealthyTopoNodeLocked(ctx, loaded, client, item, health, matchKind, prevFullHash)
	return snap, mutated, err
}

func (r *Reconciler) cloneLoadedClusterWithUpdatedNode(loaded *loadedCluster, updatedNode store.Node) *loadedCluster {
	s := r.syncer
	if loaded == nil {
		return nil
	}
	tlsDir := s.nodeTLSCertsDir(updatedNode.ID)
	cloned := *loaded
	cloned.storeNodes = append([]store.Node(nil), loaded.storeNodes...)
	for i := range cloned.storeNodes {
		if cloned.storeNodes[i].ID == updatedNode.ID {
			cloned.storeNodes[i] = updatedNode
			break
		}
	}
	cloned.state.Nodes = append([]topology.NodeConfig(nil), loaded.state.Nodes...)
	tlsDirChanged := false
	for i := range cloned.state.Nodes {
		if cloned.state.Nodes[i].ID == updatedNode.ID {
			if cloned.state.Nodes[i].TLSCertsDir != tlsDir {
				tlsDirChanged = true
			}
			cloned.state.Nodes[i].TLSCertsDir = tlsDir
			break
		}
	}
	cloned.nodeContexts = make(map[int64]core.NodeContext, len(loaded.nodeContexts))
	for id, nctx := range loaded.nodeContexts {
		if id == updatedNode.ID {
			nctx.Node.TLSCertsDir = tlsDir
			if normalizeNodeCoreType(updatedNode.CoreType) == core.CoreTypeSingbox {
				nctx.BuildTags = singboxBuildTagsFromNode(updatedNode)
			}
		}
		cloned.nodeContexts[id] = nctx
	}
	if tlsDirChanged {
		cloned.compiled = nil
	}
	return &cloned
}

func (r *Reconciler) reconcileHealthyTopoNodeLocked(
	ctx context.Context,
	loaded *loadedCluster,
	client AgentClient,
	item renderedNodeConfig,
	health *proto.HealthResponse,
	matchKind topoMatchKind,
	prevFullHash string,
) (bool, error) {
	healthHash := strings.TrimSpace(health.ConfigHash)
	wireVerified := (matchKind == topoMatchWireBaseline && (healthHash == "" || hashMatchesItem(healthHash, item))) ||
		(matchKind == topoMatchWirePersisted && hashMatchesItem(healthHash, item))
	if wireVerified {
		r.markNodeConverged(ctx, item, health, firstNonEmpty(healthHash, prevFullHash))
		return false, nil
	}

	if matchKind == topoMatchUserOnlyDrift && item.caps.SupportsLiveUserSync {
		if hashMatchesItem(healthHash, item) {
			if err := r.pushNodeUsersLiveLocked(ctx, loaded, item.node, true); err != nil {
				return false, err
			}
			r.markNodeConverged(ctx, item, health, healthHash)
			return false, nil
		}
		if healthHash == "" || strings.EqualFold(healthHash, prevFullHash) {
			if err := r.pushNodeUsersLiveLocked(ctx, loaded, item.node, false); err != nil {
				return false, err
			}
			_, _, mutated, err := r.pushItemWithClient(ctx, client, item, true)
			return mutated, err
		}
	}

	_, _, mutated, err := r.pushItemWithClient(ctx, client, item, false)
	return mutated, err
}

func (r *Reconciler) recordAppliedItem(item renderedNodeConfig, fullHash string) {
	s := r.syncer
	s.recordAppliedConfig(item.node.ID, nodeAppliedConfig{
		agentAddr:       nodeEndpointKey(item.node),
		fullHash:        fullHash,
		structuralHash:  item.structuralHash,
		chainRoutingSig: item.chainRoutingSig,
		nodeStructSig:   item.nodeStructSig,
		usersHash:       item.usersHash,
	})
}

func (r *Reconciler) markNodeConverged(ctx context.Context, item renderedNodeConfig, health *proto.HealthResponse, matchedHash string) {
	s := r.syncer
	effectiveHash := firstNonEmpty(matchedHash, item.hash)
	r.recordAppliedItem(item, effectiveHash)
	now := s.now().UTC()
	ver := firstNonEmpty(healthCoreVersion(health), item.node.LastCoreVersion, item.node.LastXrayVersion)
	_ = s.store.UpdateNodeRuntimeStatus(ctx, item.node.ID, now, ver, effectiveHash)
	if item.structuralHash != "" && !strings.EqualFold(item.node.LastStructuralHash, item.structuralHash) {
		_ = s.store.UpdateNodeStructuralHash(ctx, item.node.ID, item.structuralHash)
	}
}

// ReconcileCluster loads enabled nodes, subscriptions, chains, and gateways
// from PostgreSQL, decrypts secrets via crypto.Box, validates and builds all per-core
// configs fail-closed BEFORE pushing to any node, pushes in reverse topological DAG waves
// (independent nodes in each wave concurrently up to 16 under per-node locks)
// via /agent/v1/core/config (or legacy /agent/v1/xray/config fallback), and persists
// node status fields in PostgreSQL.
func (r *Reconciler) ReconcileCluster(ctx context.Context) error {
	s := r.syncer
	if err := r.EnsureClusterTLSCerts(ctx); err != nil {
		recErr := ensureReconcileError(err)
		s.logReconcileError(ctx, recErr)
		return recErr
	}

	if err := r.reconcileClusterLocked(ctx); err != nil {
		recErr := ensureReconcileError(err)
		s.logReconcileError(ctx, recErr)
		return recErr
	}
	return nil
}

func (r *Reconciler) reconcileClusterLocked(ctx context.Context) error {
	s := r.syncer
	if err := ctx.Err(); err != nil {
		return &ReconcileError{
			Stage:  ReconcileStageApply,
			Reason: SanitizeReconcileText(err.Error()),
			Err:    err,
		}
	}

	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return err
	}
	waves := collectEnabledTopoWaves(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	if len(waves) == 0 {
		return nil
	}
	rendered, err := s.getNodeConfig().renderGraphNodes(loaded, flattenTopoWaves(waves))
	if err != nil {
		return err
	}
	return s.pushTopoWaves(ctx, loaded, indexRenderedByNodeID(rendered), waves)
}

// SyncNode builds and pushes the core configuration for a single enabled node
// and persists its updated status fields in PostgreSQL.
func (r *Reconciler) SyncNode(ctx context.Context, nodeID int64) (string, error) {
	s := r.syncer
	if nodeID <= 0 {
		return "", fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := r.ensureNodeTLSCertsByIDUnlocked(ctx, nodeID); err != nil {
		return "", err
	}

	unlock := s.lockNode(nodeID)
	defer unlock()

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return "", fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}
	if !node.Enabled {
		return "", fmt.Errorf("%w: %s", ErrNodeDisabled, node.Name)
	}
	if normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return "", fmt.Errorf("%w: %s", ErrCoreNotConfigured, node.Name)
	}
	primedNode, _, err := s.getTelemetry().primeNodeRuntimeInfo(ctx, *node)
	if err != nil {
		return "", err
	}

	loaded, err := s.loadClusterState(ctx, true, primedNode.ID)
	if err != nil {
		return "", err
	}
	item, err := s.getNodeConfig().renderClusterNodeConfig(loaded, primedNode)
	if err != nil {
		return "", fmt.Errorf("sync: build config for node %q: %w", node.Name, err)
	}
	_, appliedHash, err := r.pushItemWithOptions(ctx, item, false)
	if err != nil {
		return "", err
	}
	return appliedHash, nil
}

// SyncUsersLive pushes the live active user list per client inbound tag (client, client-*)
// to all enabled nodes via POST /agent/v1/xray/users/sync without restarting Xray and
// strictly excluding protected transit-* and api inbounds and chain-* transit accounts.
func (r *Reconciler) SyncUsersLive(ctx context.Context) error {
	return r.syncUsersLiveWithRevoked(ctx, nil)
}

func (r *Reconciler) syncUsersLiveWithRevoked(ctx context.Context, revokedEmails []string) error {
	return r.syncUsersLiveLocked(ctx, revokedEmails)
}

func (r *Reconciler) maybeApplyDriftedConfigOnRestartLocked(ctx context.Context, node store.Node) (bool, string, error) {
	s := r.syncer
	if !node.Enabled || !s.hasAppliedBaseline(node.ID, nodeEndpointKey(node)) {
		return false, "", nil
	}
	loaded, err := s.loadClusterState(ctx, false, 0)
	if err != nil {
		return false, "", fmt.Errorf("sync: load cluster state before restart on node %q: %w", node.Name, err)
	}
	desiredChainSig := loaded.nodeChainRoutingSig(node.Name)
	desiredStructSig := computeNodeStructuralSigWithMirrorsAndRegistry(s.effectiveRegistry(), node, loaded.state, desiredChainSig, loaded.haproxyMirrors[node.ID])
	if !r.nodeHasStructuralDrift(node, desiredChainSig, desiredStructSig) {
		return false, "", nil
	}
	ver, err := r.syncNodeFullConfigLocked(ctx, node)
	return true, ver, err
}

func (r *Reconciler) nodeHasStructuralDrift(node store.Node, desiredChainRoutingSig, desiredNodeStructSig string) bool {
	s := r.syncer
	prev, ok := s.getAppliedConfig(node.ID)
	if !ok || prev.agentAddr != nodeEndpointKey(node) {
		return false
	}
	if prev.chainRoutingSig != desiredChainRoutingSig {
		return true
	}
	return prev.nodeStructSig != "" && prev.nodeStructSig != desiredNodeStructSig
}

func (r *Reconciler) nodeNeedsFullConfigForRouting(
	ctx context.Context,
	snap *store.ClusterSnapshot,
	node store.Node,
	desiredChainRoutingSig, desiredNodeStructSig string,
) bool {
	s := r.syncer
	prev, ok := s.getAppliedConfig(node.ID)
	if !ok {
		prev, ok = s.getPendingAppliedConfig(node.ID)
	}
	hasBaseline := ok && prev.agentAddr == nodeEndpointKey(node)

	if hasBaseline {
		if prev.chainRoutingSig != desiredChainRoutingSig {
			return true
		}
		return prev.nodeStructSig != "" && prev.nodeStructSig != desiredNodeStructSig
	}
	if desiredChainRoutingSig == "" {
		return false
	}
	if strings.TrimSpace(node.LastStructuralHash) == "" {
		return true
	}
	var (
		decrypted *loadedCluster
		err       error
	)
	if snap != nil {
		decrypted, err = s.buildLoadedClusterFromSnapshot(ctx, snap, loadClusterOpts{
			decryptSecrets:    true,
			onlyNodeID:        node.ID,
			allowUnconfigured: true,
			dnsMode:           dnsValidationNonBlockingBestEffort,
		})
	} else {
		decrypted, err = s.loadClusterState(ctx, true, node.ID)
	}
	if err != nil {
		return true
	}
	item, err := s.getNodeConfig().renderClusterNodeConfig(decrypted, node)
	if err != nil {
		return true
	}
	return !strings.EqualFold(node.LastStructuralHash, item.structuralHash)
}

func (r *Reconciler) syncNodeFullConfigLocked(ctx context.Context, node store.Node) (string, error) {
	s := r.syncer
	decrypted, err := s.loadClusterState(ctx, true, node.ID)
	if err != nil {
		return "", fmt.Errorf("sync: load decrypted node state for %q: %w", node.Name, err)
	}
	item, err := s.getNodeConfig().renderClusterNodeConfig(decrypted, node)
	if err != nil {
		return "", fmt.Errorf("sync: build node config for %q: %w", node.Name, err)
	}
	ver, _, err := r.pushItemWithOptions(ctx, item, false)
	return ver, err
}

func (r *Reconciler) syncUsersLiveLocked(ctx context.Context, revokedEmails []string) error {
	s := r.syncer
	if err := ctx.Err(); err != nil {
		return err
	}

	snap, err := s.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: load cluster snapshot: %w", err),
		}
	}
	loaded, err := s.buildLoadedClusterFromSnapshot(ctx, snap, loadClusterOpts{decryptSecrets: false})
	if err != nil {
		return err
	}

	enabled := collectEnabledTopoNodes(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	return s.syncUsersLiveParallel(ctx, snap, loaded, enabled, revokedEmails)
}

func (r *Reconciler) syncSingleNodeUsersOrDriftLocked(
	ctx context.Context,
	snap *store.ClusterSnapshot,
	loaded *loadedCluster,
	node store.Node,
	revokedEmails []string,
) error {
	s := r.syncer
	_, spec, derr := s.getNodeConfig().resolveNodeDriver(node)
	if derr != nil {
		return derr
	}
	if !spec.Capabilities.SupportsLiveUserSync {
		return r.handleNonLiveNodeUserRevocationLocked(ctx, snap, loaded, node, spec, revokedEmails)
	}
	nodeChainSig := loaded.nodeChainRoutingSig(node.Name)
	nodeStructSig := computeNodeStructuralSigWithMirrorsAndRegistry(s.effectiveRegistry(), node, loaded.state, nodeChainSig, loaded.haproxyMirrors[node.ID])
	if r.nodeNeedsFullConfigForRouting(ctx, snap, node, nodeChainSig, nodeStructSig) {
		return r.handleMultiChainXrayUserSyncLocked(ctx, loaded, node, nodeStructSig, revokedEmails)
	}
	return r.pushNodeUsersLiveLocked(ctx, loaded, node, true)
}

const maxScopedInactiveKickEmails = 512

func (r *Reconciler) nodeStructSigChanged(
	node store.Node,
	loaded *loadedCluster,
	nodeStructSig string,
) (prev nodeAppliedConfig, hasPrev bool, structChanged bool, baselineChanged bool) {
	s := r.syncer
	prev, hasPrev = s.getAppliedConfig(node.ID)
	if !hasPrev {
		prev, hasPrev = s.getPendingAppliedConfig(node.ID)
	}
	if !hasPrev || prev.agentAddr != nodeEndpointKey(node) {
		return nodeAppliedConfig{}, false, false, false
	}
	nodeChainSig := loaded.nodeChainRoutingSig(node.Name)
	baselineChanged = prev.chainRoutingSig != nodeChainSig || (prev.nodeStructSig != "" && prev.nodeStructSig != nodeStructSig)
	if prev.nodeStructSig != "" && prev.nodeStructSig != nodeStructSig {
		// Compare using prev.chainRoutingSig so user-only routing churn on multi-chain
		// nodes does not masquerade as a transport/port change.
		sigWithPrevChain := computeNodeStructuralSigWithMirrorsAndRegistry(s.effectiveRegistry(), node, loaded.state, prev.chainRoutingSig, loaded.haproxyMirrors[node.ID])
		structChanged = sigWithPrevChain != prev.nodeStructSig
	}
	return prev, true, structChanged, baselineChanged
}

func (r *Reconciler) handleNonLiveNodeUserRevocationLocked(
	ctx context.Context,
	snap *store.ClusterSnapshot,
	loaded *loadedCluster,
	node store.Node,
	spec core.CoreSpec,
	revokedEmails []string,
) error {
	s := r.syncer
	// Skip cores that do not terminate user sessions (e.g. haproxy, none).
	if !spec.Capabilities.SupportsClientTermination || normalizeNodeCoreType(node.CoreType) != core.CoreTypeSingbox {
		return nil
	}
	nodeEmails := collectNodeScopedEmails(snap, node.ID)
	nodeChainSig := loaded.nodeChainRoutingSig(node.Name)
	nodeStructSig := computeNodeStructuralSigWithMirrorsAndRegistry(s.effectiveRegistry(), node, loaded.state, nodeChainSig, loaded.haproxyMirrors[node.ID])
	prev, hasPrev, nodeStructChanged, baselineChanged := r.nodeStructSigChanged(node, loaded, nodeStructSig)

	kickEmails, usersChanged := r.resolveSingboxRevocationDelta(
		snap, loaded, node.ID, nodeEmails, revokedEmails, prev, hasPrev, baselineChanged || nodeStructChanged,
	)
	if len(kickEmails) == 0 && !usersChanged && !baselineChanged && !nodeStructChanged {
		return nil
	}
	s.notifyPendingChanged()
	if len(kickEmails) > 0 {
		r.kickNodeActiveConnectionsBestEffort(ctx, node, kickEmails)
	}
	if !nodeStructChanged {
		r.scheduleSingboxQuotaReload(node.ID)
	}
	return nil
}

func (r *Reconciler) resolveSingboxRevocationDelta(
	snap *store.ClusterSnapshot,
	loaded *loadedCluster,
	nodeID int64,
	nodeEmails map[string]struct{},
	revokedEmails []string,
	prev nodeAppliedConfig,
	hasPrev, sigChanged bool,
) ([]string, bool) {
	s := r.syncer
	if len(revokedEmails) > 0 {
		return filterEmailsForNode(revokedEmails, nodeEmails), false
	}
	desiredUsersHash, hashOK := nodeScopedActiveUsersHash(loaded, nodeID)
	if hasPrev && prev.usersHash != "" && hashOK {
		usersChanged := !strings.EqualFold(prev.usersHash, desiredUsersHash)
		if !usersChanged && !sigChanged {
			return nil, false
		}
		return collectScopedInactiveEmails(snap, nodeEmails, s.now().UTC(), maxScopedInactiveKickEmails), usersChanged
	}
	return collectScopedInactiveEmails(snap, nodeEmails, s.now().UTC(), maxScopedInactiveKickEmails), false
}

func collectLoadedNodeChainIDs(chains []topology.ChainConfig, nodeID int64) map[int64]struct{} {
	chainIDs := make(map[int64]struct{})
	for _, ch := range chains {
		if !ch.Enabled {
			continue
		}
		for _, hop := range ch.Hops {
			isNode := hop.Kind == topology.ChainHopKindNode || (hop.Kind == "" && hop.NodeID > 0 && hop.GatewayID == 0)
			if isNode && hop.NodeID == nodeID {
				chainIDs[ch.ID] = struct{}{}
				break
			}
		}
	}
	return chainIDs
}

func nodeScopedActiveUsersHash(loaded *loadedCluster, nodeID int64) (string, bool) {
	if loaded == nil || nodeID <= 0 {
		return "", false
	}
	chainIDs := collectLoadedNodeChainIDs(loaded.state.Chains, nodeID)
	byChain := make(map[int64][]proto.XrayUser)
	for _, b := range loaded.state.Bindings {
		if !b.Enabled || b.Status != topology.UserStatusActive {
			continue
		}
		if _, ok := chainIDs[b.ChainID]; !ok {
			continue
		}
		email := strings.TrimSpace(b.XrayEmail)
		if email == "" || isProtectedTransitUser(email) {
			continue
		}
		byChain[b.ChainID] = append(byChain[b.ChainID], proto.XrayUser{
			UUID:  strings.TrimSpace(b.ClientUUID),
			Email: email,
		})
	}
	inbounds := make([]proto.InboundUsers, 0, len(byChain))
	for chainID, users := range byChain {
		inbounds = append(inbounds, proto.InboundUsers{
			Tag:   strconv.FormatInt(chainID, 10),
			Users: users,
		})
	}
	return proto.ComputeUsersHash(inbounds), true
}

func (r *Reconciler) kickNodeActiveConnectionsBestEffort(ctx context.Context, node store.Node, emails []string) {
	s := r.syncer
	if s.clientFactory == nil || len(emails) == 0 {
		return
	}
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil || client == nil {
		return
	}
	closer, ok := client.(ConnectionCloserClient)
	if !ok {
		return
	}
	rpcCtx, cancel := s.withAgentTimeout(ctx)
	_, cerr := closer.CloseConnections(rpcCtx, &proto.CloseConnectionsRequest{Emails: emails})
	cancel()
	if cerr != nil && !isLegacyEndpointNotFoundError(cerr) {
		s.effectiveLogger().WarnContext(ctx, "failed to terminate active sessions for revoked users",
			slog.Int64("node_id", node.ID),
			slog.String("node_name", SanitizeReconcileTextMax(node.Name, maxReconcileNodeNameRunes)),
			slog.String("err", sanitizeSyncError(cerr)),
		)
	}
}

func (r *Reconciler) handleMultiChainXrayUserSyncLocked(
	ctx context.Context,
	loaded *loadedCluster,
	node store.Node,
	nodeStructSig string,
	revokedEmails []string,
) error {
	s := r.syncer
	prev, hasPrev, nodeStructChanged, baselineChanged := r.nodeStructSigChanged(node, loaded, nodeStructSig)
	if len(revokedEmails) > 0 || baselineChanged || nodeStructChanged {
		s.notifyPendingChanged()
	}
	if !nodeStructChanged {
		// Node transports/ports are unchanged; sync active users live so revoked/expired
		// accounts are immediately removed from inbounds while routing cleanup stays pending.
		err := r.pushNodeUsersLiveLocked(ctx, loaded, node, false)
		if len(revokedEmails) > 0 {
			if hasPrev {
				s.stashPendingAppliedConfig(node.ID, prev)
			}
			s.clearAppliedConfig(node.ID)
		}
		return err
	}
	// Transport changed concurrently with routing/user change: stash the prior structural
	// baseline so subsequent revocations before full Apply still detect transport drift,
	// clear appliedNodes so PendingChanges stays dirty, and surface an explicit error.
	if hasPrev {
		s.stashPendingAppliedConfig(node.ID, prev)
	}
	s.clearAppliedConfig(node.ID)
	msg := "pending apply required after transport and routing change"
	if len(revokedEmails) > 0 {
		msg = "pending apply required to remove revoked users after transport change"
	}
	_ = s.store.UpdateNodeLastError(ctx, node.ID, msg)
	s.emitNodeStatusFromModel(ctx, node, true, node.LastSeenAt, firstNonEmpty(node.LastCoreVersion, node.LastXrayVersion), msg)
	return nil
}

func collectNodeChainIDs(chains []store.Chain, nodeID int64) map[int64]struct{} {
	chainIDs := make(map[int64]struct{})
	for _, ch := range chains {
		if !ch.Enabled {
			continue
		}
		for _, hop := range ch.Hops {
			if hop.IsNode() && hop.NodeIDValue() == nodeID {
				chainIDs[ch.ID] = struct{}{}
				break
			}
		}
	}
	return chainIDs
}

func collectNodeScopedEmails(snap *store.ClusterSnapshot, nodeID int64) map[string]struct{} {
	if snap == nil || nodeID <= 0 {
		return nil
	}
	chainIDs := collectNodeChainIDs(snap.Chains, nodeID)
	if len(chainIDs) == 0 {
		return nil
	}
	subIDs := make(map[int64]struct{})
	for _, sc := range snap.SubscriptionChains {
		if _, ok := chainIDs[sc.ChainID]; ok {
			subIDs[sc.SubscriptionID] = struct{}{}
		}
	}
	if len(subIDs) == 0 {
		return nil
	}
	emails := make(map[string]struct{}, len(subIDs))
	for _, sub := range snap.Subscriptions {
		if _, ok := subIDs[sub.ID]; !ok {
			continue
		}
		email := strings.TrimSpace(sub.XrayEmail)
		if email != "" && !isProtectedTransitUser(email) {
			emails[email] = struct{}{}
		}
	}
	return emails
}

func filterEmailsForNode(emails []string, nodeEmails map[string]struct{}) []string {
	if len(emails) == 0 || len(nodeEmails) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(emails))
	var out []string
	for _, raw := range emails {
		email := strings.TrimSpace(raw)
		if email == "" || isProtectedTransitUser(email) {
			continue
		}
		if _, ok := nodeEmails[email]; !ok {
			continue
		}
		if _, dup := seen[email]; dup {
			continue
		}
		seen[email] = struct{}{}
		out = append(out, email)
	}
	sort.Strings(out)
	return out
}

func collectScopedInactiveEmails(snap *store.ClusterSnapshot, nodeEmails map[string]struct{}, now time.Time, maxCount int) []string {
	if snap == nil || len(nodeEmails) == 0 || maxCount <= 0 {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, sub := range snap.Subscriptions {
		email := strings.TrimSpace(sub.XrayEmail)
		if email == "" || isProtectedTransitUser(email) {
			continue
		}
		if _, onNode := nodeEmails[email]; !onNode {
			continue
		}
		if _, dup := seen[email]; dup {
			continue
		}
		if effectiveSubscriptionStatus(sub, now) != topology.UserStatusActive {
			seen[email] = struct{}{}
			out = append(out, email)
		}
	}
	sort.Strings(out)
	if len(out) > maxCount {
		return out[:maxCount]
	}
	return out
}

func desiredNodeUsersHash(loaded *loadedCluster, nodeName string) (string, bool) {
	inboundLists, err := loaded.buildInboundUsers(nodeName)
	if err != nil {
		return "", false
	}
	inbounds := make([]proto.InboundUsers, 0, len(inboundLists))
	for _, il := range inboundLists {
		if isProtectedInboundTag(il.Tag) {
			return "", false
		}
		users := make([]proto.XrayUser, 0, len(il.Users))
		for _, u := range il.Users {
			if isProtectedTransitUser(u.Email) {
				return "", false
			}
			users = append(users, proto.XrayUser{
				UUID:  u.UUID,
				Email: u.Email,
				Flow:  u.Flow,
			})
		}
		inbounds = append(inbounds, proto.InboundUsers{Tag: il.Tag, Users: users})
	}
	return proto.ComputeUsersHash(inbounds), true
}

func (r *Reconciler) pushNodeUsersLiveLocked(ctx context.Context, loaded *loadedCluster, node store.Node, clearErrorOnSuccess bool) error {
	s := r.syncer
	_, spec, derr := s.getNodeConfig().resolveNodeDriver(node)
	if derr != nil {
		return derr
	}
	if !spec.Capabilities.SupportsLiveUserSync {
		return nil
	}

	inboundLists, err := loaded.buildInboundUsers(node.Name)
	if err != nil {
		return fmt.Errorf("sync: build live users for node %q: %w", node.Name, err)
	}

	req := proto.SyncUsersRequest{
		Inbounds: make([]proto.InboundUsers, 0, len(inboundLists)),
	}
	for _, il := range inboundLists {
		if isProtectedInboundTag(il.Tag) {
			return fmt.Errorf("%w: %s", ErrProtectedInbound, il.Tag)
		}
		users := make([]proto.XrayUser, 0, len(il.Users))
		for _, u := range il.Users {
			if isProtectedTransitUser(u.Email) {
				return fmt.Errorf("%w: protected transit account %s", ErrProtectedInbound, u.Email)
			}
			users = append(users, proto.XrayUser{
				UUID:  u.UUID,
				Email: u.Email,
				Flow:  u.Flow,
			})
		}
		req.Inbounds = append(req.Inbounds, proto.InboundUsers{
			Tag:   il.Tag,
			Users: users,
		})
	}

	if len(req.Inbounds) == 0 {
		return nil
	}

	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		return newNodeApplyError(node, ConciseTransportReason(err), err)
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := client.SyncUsers(rpcCtx, &req)
	cancel()
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		wrapped := fmt.Errorf("sync: live user sync on node %q: %w", node.Name, err)
		return newNodeApplyError(node, ConciseTransportReason(err), wrapped)
	}

	if len(resp.Errors) > 0 {
		joined := sanitizeSyncText(strings.Join(resp.Errors, "; "))
		_ = s.store.UpdateNodeLastError(ctx, node.ID, joined)
		s.emitNodeStatusFromModel(ctx, node, true, node.LastSeenAt, node.LastXrayVersion, joined)
		wrapped := fmt.Errorf("sync: live user sync partial errors on node %q: %s", node.Name, joined)
		return newNodeApplyError(node, joined, wrapped)
	}

	if clearErrorOnSuccess {
		_ = s.store.UpdateNodeLastError(ctx, node.ID, "")
		if node.LastError != "" {
			s.emitNodeStatusFromModel(ctx, node, true, node.LastSeenAt, node.LastXrayVersion, "")
		}
	}
	return nil
}

// ReconcileDrift checks every enabled node's reported config_hash and runtime state
// against the desired cluster state in reverse topological DAG waves, pushing updated
// configs whenever config hash drift or stopped core is detected, and reconciling live
// client users via HandlerService so restarted or drifted nodes never lose active users
// or resurrect revoked accounts.
func (r *Reconciler) ReconcileDrift(ctx context.Context) error {
	s := r.syncer
	if err := ctx.Err(); err != nil {
		return err
	}

	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return err
	}
	return s.reconcileGraphDriftWaves(ctx, loaded)
}

func (r *Reconciler) reconcileNodeDriftLocked(ctx context.Context, loaded *loadedCluster, item renderedNodeConfig) error {
	s := r.syncer
	client, health, err := s.getTelemetry().fetchNodeHealth(ctx, item.node, "drift")
	if err != nil {
		return err
	}

	now := s.now().UTC()
	ver := firstNonEmpty(healthCoreVersion(health), item.node.LastCoreVersion, item.node.LastXrayVersion)
	healthHash := strings.TrimSpace(health.ConfigHash)
	observedHash := firstNonEmpty(healthHash, item.node.ObservedConfigHash)
	installedJSON, hasInstalled := encodeInstalledCoresJSON(health.InstalledCores)
	detV4, detV6, detSource, hasDetected := s.getTelemetry().resolveReportedDetectedIPs(item.node.ID, health)
	coreRunning := healthCoreRunning(health, item.coreType)
	s.getTelemetry().persistNodeRuntimeStatusAndNotifyAutoIP(ctx, item.node, store.NodeRuntimeStatus{
		LastSeenAt:         now,
		AgentVersion:       strings.TrimSpace(health.AgentVersion),
		LastXrayVersion:    ver,
		LastCoreVersion:    ver,
		ObservedConfigHash: observedHash,
		InstalledCoresJSON: installedJSON,
		HasInstalledCores:  hasInstalled,
		CoreRunning:        coreRunning,
		DetectedIPv4:       detV4,
		DetectedIPv6:       detV6,
		DetectedIPSource:   detSource,
		HasDetectedIPs:     hasDetected,
	})
	item.node.ObservedConfigHash = observedHash

	hashDrifted := !hashMatchesItem(healthHash, item)
	coreDown := !coreRunning

	if !coreDown && !hashDrifted {
		return r.reconcileConvergedDriftUsersLocked(ctx, loaded, item, health, firstNonEmpty(healthHash, item.hash))
	}

	// When core is running and structural configuration is unchanged (only live-synced
	// client lists drifted since the last known disk hash), reconcile live users via gRPC
	// and persist the updated config on disk with NoRestart: true so user CRUD and
	// quota transitions never trigger disruptive restarts.
	if !coreDown && hashDrifted && item.caps.SupportsLiveUserSync && s.getNodeConfig().isUserOnlyDrift(item.node, healthHash, item.structuralHash) {
		if err := r.pushNodeUsersLiveLocked(ctx, loaded, item.node, false); err != nil {
			return err
		}
		_, _, err = r.pushItemWithOptions(ctx, item, true)
		return err
	}

	pendingState := s.evaluateRenderedNodePending(item, observedHash)

	// Structural or out-of-band disk drift on a running node: never silently push or restart;
	// wait for explicit Apply, except when no structural edits are pending and the agent has
	// no config on disk yet (e.g. replaced agent).
	if !coreDown {
		if !pendingState.hasUnappliedSpecEdits && healthHash == "" {
			_, _, _, err = r.pushItemWithClient(ctx, client, item, false)
			return err
		}
		return nil
	}

	// Core is stopped (crashed core or fresh agent after agent_addr switch):
	// if no unapplied CP structural edits are pending (including when only on-disk config drifted),
	// push the confirmed target config and start it immediately;
	// if unapplied CP structural edits await explicit approval, restart only the existing disk config.
	if !pendingState.hasUnappliedSpecEdits {
		_, _, _, err = r.pushItemWithClient(ctx, client, item, false)
		return err
	}

	return r.recoverStoppedCoreLocked(ctx, client, loaded, item, healthHash, ver, hashDrifted)
}

func (r *Reconciler) recoverStoppedCoreLocked(
	ctx context.Context,
	client AgentClient,
	loaded *loadedCluster,
	item renderedNodeConfig,
	healthHash, ver string,
	hashDrifted bool,
) error {
	s := r.syncer
	// Never silently push pending CP edits when recovering a stopped core.
	// If no config exists on disk yet, leave the node in Pending for explicit Apply.
	if healthHash == "" {
		return nil
	}
	_, spec, err := s.getNodeConfig().resolveNodeDriver(item.node)
	if err != nil {
		return err
	}
	rVer, restarted, msg, err := r.restartCoreWithFallback(ctx, client, item.node, spec)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return fmt.Errorf("sync: recover stopped core on node %q: %w", item.node.Name, err)
	}
	now := s.now().UTC()
	recVer := firstNonEmpty(rVer, ver)
	if !restarted {
		msg = sanitizeSyncText(msg)
		if msg == "" {
			msg = fmt.Sprintf("%s restart reported failure", spec.Type)
		}
		_ = s.store.UpdateNodeLastError(ctx, item.node.ID, msg)
		s.emitNodeStatusFromModel(ctx, item.node, false, &now, recVer, msg)
		return fmt.Errorf("%w: node %q: %s", ErrRestartFailed, item.node.Name, msg)
	}
	_ = s.store.UpdateNodeAgentRuntimeStatus(ctx, item.node.ID, store.NodeRuntimeStatus{
		LastSeenAt:         now,
		LastXrayVersion:    recVer,
		LastCoreVersion:    recVer,
		ObservedConfigHash: firstNonEmpty(healthHash, item.node.ObservedConfigHash),
		CoreRunning:        true,
	})
	_ = s.store.UpdateNodeLastError(ctx, item.node.ID, "")
	if !hashDrifted {
		r.markNodeConverged(ctx, item, &proto.HealthResponse{CoreVersion: recVer, ConfigHash: healthHash}, firstNonEmpty(healthHash, item.hash))
	}
	s.emitNodeStatusFromModel(ctx, item.node, true, &now, recVer, "")
	if item.caps.SupportsLiveUserSync && (!hashDrifted || s.getNodeConfig().isUserOnlyDrift(item.node, healthHash, item.structuralHash)) {
		return r.pushNodeUsersLiveLocked(ctx, loaded, item.node, true)
	}
	return nil
}

// RestartNode triggers POST /agent/v1/core/restart (falling back to /agent/v1/xray/restart
// on legacy xray agents) serialized under the per-node lock, persists updated runtime status
// in PostgreSQL, and re-syncs live users on enabled nodes with SupportsLiveUserSync.
func (r *Reconciler) RestartNode(ctx context.Context, nodeID int64) (string, error) {
	s := r.syncer
	if nodeID <= 0 {
		return "", fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	unlock := s.lockNode(nodeID)
	defer unlock()

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return "", fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}
	if normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return "", fmt.Errorf("%w: %s", ErrCoreNotConfigured, node.Name)
	}
	_, spec, err := s.getNodeConfig().resolveNodeDriver(*node)
	if err != nil {
		return "", err
	}
	if applied, ver, aerr := r.maybeApplyDriftedConfigOnRestartLocked(ctx, *node); applied || aerr != nil {
		return ver, aerr
	}
	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, *node, err)
		return "", err
	}

	ver, restarted, msg, err := r.restartCoreWithFallback(ctx, client, *node, spec)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, *node, err)
		return "", fmt.Errorf("sync: restart node %q: %w", node.Name, err)
	}
	return r.persistAndResyncAfterRestartLocked(ctx, *node, spec, ver, restarted, msg)
}

func (r *Reconciler) persistAndResyncAfterRestartLocked(
	ctx context.Context,
	node store.Node,
	spec core.CoreSpec,
	ver string,
	restarted bool,
	msg string,
) (string, error) {
	s := r.syncer
	now := s.now().UTC()
	ver = firstNonEmpty(ver, node.LastCoreVersion, node.LastXrayVersion)
	if !restarted {
		msg = sanitizeSyncText(msg)
		if msg == "" {
			msg = fmt.Sprintf("%s restart reported failure", spec.Type)
		}
		_ = s.store.UpdateNodeAgentRuntimeStatus(ctx, node.ID, store.NodeRuntimeStatus{
			LastSeenAt:         now,
			LastXrayVersion:    ver,
			LastCoreVersion:    ver,
			ObservedConfigHash: node.ObservedConfigHash,
			CoreRunning:        false,
		})
		_ = s.store.UpdateNodeLastError(ctx, node.ID, msg)
		s.emitNodeStatusFromModel(ctx, node, false, &now, ver, msg)
		return ver, fmt.Errorf("%w: node %q: %s", ErrRestartFailed, node.Name, msg)
	}

	if err := s.store.UpdateNodeAgentRuntimeStatus(ctx, node.ID, store.NodeRuntimeStatus{
		LastSeenAt:         now,
		LastXrayVersion:    ver,
		LastCoreVersion:    ver,
		ObservedConfigHash: node.ObservedConfigHash,
		CoreRunning:        true,
	}); err != nil {
		return ver, fmt.Errorf("sync: update node %q runtime status after restart: %w", node.Name, err)
	}
	if err := s.store.UpdateNodeLastError(ctx, node.ID, ""); err != nil {
		return ver, fmt.Errorf("sync: clear node %q error after restart: %w", node.Name, err)
	}
	s.emitNodeStatusFromModel(ctx, node, true, &now, ver, "")

	if node.Enabled && spec.Capabilities.SupportsLiveUserSync {
		loaded, lerr := s.loadClusterState(ctx, false, 0)
		if lerr != nil {
			return ver, fmt.Errorf("sync: load cluster state after restart on node %q: %w", node.Name, lerr)
		}
		if serr := r.pushNodeUsersLiveLocked(ctx, loaded, node, true); serr != nil {
			return ver, fmt.Errorf("sync: resync live users after restart on node %q: %w", node.Name, serr)
		}
	}
	return ver, nil
}

func (r *Reconciler) restartCoreWithFallback(
	ctx context.Context,
	client AgentClient,
	node store.Node,
	spec core.CoreSpec,
) (ver string, restarted bool, errMsg string, err error) {
	s := r.syncer
	if coreClient, ok := client.(CoreAgentClient); ok {
		rpcCtx, cancel := s.withAgentTimeout(ctx)
		resp, rerr := coreClient.RestartCore(rpcCtx, &proto.RestartCoreRequest{
			GracefulReload: spec.Capabilities.SupportsGracefulReload,
		})
		cancel()
		if rerr == nil {
			return resp.CoreVersion, resp.Restarted, resp.Error, nil
		}
		if !isLegacyEndpointNotFoundError(rerr) || spec.Type != core.CoreTypeXray {
			return "", false, "", rerr
		}
	} else if spec.Type != core.CoreTypeXray {
		return "", false, "", fmt.Errorf("agent client for %q node %q does not support /agent/v1/core/restart", spec.Type, node.Name)
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, rerr := client.RestartXray(rpcCtx)
	cancel()
	if rerr != nil {
		return "", false, "", rerr
	}
	return resp.XrayVersion, resp.Restarted, resp.Error, nil
}

func (r *Reconciler) pushItemWithOptions(ctx context.Context, item renderedNodeConfig, noRestart bool) (string, string, error) {
	s := r.syncer
	client, err := s.clientFactory.ClientForNode(item.node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return "", "", newNodeApplyError(item.node, ConciseTransportReason(err), err)
	}
	if client == nil {
		nerr := fmt.Errorf("sync: client factory returned nil client for node %q", item.node.Name)
		_ = s.recordNodeTransportError(ctx, item.node, nerr)
		return "", "", newNodeApplyError(item.node, SanitizeReconcileText(nerr.Error()), nerr)
	}
	ver, observedHash, _, err := r.pushItemWithClient(ctx, client, item, noRestart)
	return ver, observedHash, err
}

func (r *Reconciler) pushItemWithClient(ctx context.Context, client AgentClient, item renderedNodeConfig, noRestart bool) (ver, observedHash string, mutated bool, err error) {
	s := r.syncer
	if err := r.ensureNodeTLSCertsBeforeApply(ctx, item.node); err != nil {
		s.clearAppliedConfig(item.node.ID)
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return "", "", false, &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    ReconcileStageApply,
			Reason:   sanitizeSyncText(err.Error()),
			Err:      err,
		}
	}
	expectedHash, ver, applied, rolledBack, respHash, respErr, err := r.applyCoreConfigWithFallback(ctx, client, item, noRestart)
	if err != nil {
		s.clearAppliedConfig(item.node.ID)
		_ = s.recordNodeTransportError(ctx, item.node, err)
		wrapped := fmt.Errorf("sync: push config to node %q: %w", item.node.Name, err)
		return "", "", false, &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    classifyTransportErrorStage(err),
			Reason:   ConciseTransportReason(err),
			Err:      wrapped,
		}
	}

	now := s.now().UTC()
	ver = firstNonEmpty(ver, item.node.LastCoreVersion, item.node.LastXrayVersion)
	observedHash = firstNonEmpty(strings.TrimSpace(respHash), item.node.ObservedConfigHash)

	if !applied {
		if prev, ok := s.getAppliedConfig(item.node.ID); ok && !strings.EqualFold(prev.fullHash, strings.TrimSpace(respHash)) {
			s.clearAppliedConfig(item.node.ID)
		}
		msg := sanitizeSyncText(respErr)
		if msg == "" {
			msg = fmt.Sprintf("agent rejected %s config", item.coreType)
		}
		r.recordRejectedApplyStatus(ctx, item.node, now, ver, observedHash, msg)
		s.emitNodeStatusFromModel(ctx, item.node, false, &now, ver, msg)
		wrapped := fmt.Errorf("%w: node %q (rolled_back=%t): %s", ErrConfigApplyFailed, item.node.Name, rolledBack, msg)
		return ver, observedHash, false, &ReconcileError{
			NodeID:     item.node.ID,
			NodeName:   item.node.Name,
			Stage:      ClassifyAgentApplyStage(respErr, rolledBack),
			Reason:     ConciseAgentApplyReason(respErr, item.coreType),
			RolledBack: rolledBack,
			Err:        wrapped,
		}
	}
	if !strings.EqualFold(respHash, expectedHash) {
		s.clearAppliedConfig(item.node.ID)
		msg := "agent applied config hash mismatch"
		r.recordRejectedApplyStatus(ctx, item.node, now, ver, observedHash, msg)
		s.emitNodeStatusFromModel(ctx, item.node, false, &now, ver, msg)
		wrapped := fmt.Errorf("%w: node %q: %s", ErrConfigApplyFailed, item.node.Name, msg)
		return ver, observedHash, true, &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    ReconcileStageApply,
			Reason:   msg,
			Err:      wrapped,
		}
	}

	r.recordAppliedItem(item, expectedHash)

	warnErr := sanitizeSyncText(respErr)
	if err := s.store.UpdateNodeAppliedStatus(ctx, item.node.ID, now, ver, expectedHash, item.structuralHash, warnErr); err != nil {
		wrapped := fmt.Errorf("sync: persist status for node %q: %w", item.node.Name, err)
		return ver, expectedHash, true, &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    ReconcileStageApply,
			Reason:   "failed to persist node status",
			Err:      wrapped,
		}
	}
	s.emitNodeStatusFromModel(ctx, item.node, true, &now, ver, warnErr)
	return ver, expectedHash, true, nil
}

func (r *Reconciler) recordRejectedApplyStatus(ctx context.Context, node store.Node, now time.Time, ver, observedHash, errMsg string) {
	s := r.syncer
	_ = s.store.UpdateNodeAgentRuntimeStatus(ctx, node.ID, store.NodeRuntimeStatus{
		LastSeenAt:         now,
		LastXrayVersion:    ver,
		LastCoreVersion:    ver,
		ObservedConfigHash: observedHash,
		CoreRunning:        node.CoreRunning,
	})
	_ = s.store.UpdateNodeLastError(ctx, node.ID, errMsg)
}

func (r *Reconciler) ensureNodeTLSCertsBeforeApply(ctx context.Context, node store.Node) error {
	return r.syncPersistedNodeTLSCertsBeforeApply(ctx, node, false)
}

func (r *Reconciler) syncPersistedNodeTLSCertsBeforeApply(ctx context.Context, node store.Node, syncIfEmpty bool) error {
	s := r.syncer
	mgr := s.getTLSCertManager()
	if mgr == nil {
		return nil
	}
	return mgr.SyncNodeCertsFromStore(ctx, node, true, syncIfEmpty)
}

// EnsureClusterTLSCerts issues any missing or expired managed TLS certificates across
// all enabled nodes WITHOUT holding syncMu so slow ACME/DNS-01 challenges never block
// cluster synchronization or UI reads.
func (r *Reconciler) EnsureClusterTLSCerts(ctx context.Context) error {
	s := r.syncer
	mgr := s.getTLSCertManager()
	if mgr == nil || s.store == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	nodes, ok := r.listEnabledNodesForTLSPreIssue(ctx)
	if !ok {
		return nil
	}
	for _, n := range nodes {
		if normalizeNodeCoreType(n.CoreType) == core.CoreTypeNone || isUnconfiguredInitialCoreSwitchNode(r.syncer.effectiveRegistry(), n) {
			continue
		}
		if err := r.ensureNodeTLSCertsIssuedUnlocked(ctx, mgr, n); err != nil {
			return err
		}
	}
	return nil
}

func (r *Reconciler) listEnabledNodesForTLSPreIssue(ctx context.Context) ([]store.Node, bool) {
	s := r.syncer
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		// Defer authoritative DB failure handling to the subsequent locked loadClusterState phase.
		return nil, false
	}
	return nodes, true
}

// EnsureNodeTLSCertsDetached issues any missing or expired managed TLS certificates for
// node using a detached ACME-sized timeout budget WITHOUT holding syncMu.
func (r *Reconciler) EnsureNodeTLSCertsDetached(ctx context.Context, node store.Node) error {
	s := r.syncer
	mgr := s.getTLSCertManager()
	if mgr == nil || !node.Enabled || normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return nil
	}
	issueCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.acmePreIssueTimeout(mgr))
	defer cancel()
	return r.ensureNodeTLSCertsIssuedUnlocked(issueCtx, mgr, node)
}

func (r *Reconciler) ensureNodeTLSCertsByIDUnlocked(ctx context.Context, nodeID int64) error {
	s := r.syncer
	mgr := s.getTLSCertManager()
	if mgr == nil || s.store == nil || nodeID <= 0 {
		return nil
	}
	node, ok := r.getNodeForTLSPreIssue(ctx, nodeID)
	if !ok {
		return nil
	}
	return r.ensureNodeTLSCertsIssuedUnlocked(ctx, mgr, node)
}

func (r *Reconciler) getNodeForTLSPreIssue(ctx context.Context, nodeID int64) (store.Node, bool) {
	s := r.syncer
	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil || !node.Enabled || normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return store.Node{}, false
	}
	return *node, true
}

func (r *Reconciler) ensureNodeTLSCertsIssuedUnlocked(ctx context.Context, mgr *NodeTLSCertManager, node store.Node) error {
	s := r.syncer
	if _, err := mgr.EnsureNodeCertsIssued(ctx, node); err != nil {
		s.clearAppliedConfig(node.ID)
		_ = s.recordNodeTransportError(ctx, node, err)
		return &ReconcileError{
			NodeID:   node.ID,
			NodeName: node.Name,
			Stage:    ReconcileStageApply,
			Reason:   sanitizeSyncText(err.Error()),
			Err:      err,
		}
	}
	return nil
}

func (r *Reconciler) acmePreIssueTimeout(mgr *NodeTLSCertManager) time.Duration {
	issueTimeout := defaultNodeTLSIssueTimeout
	if mgr != nil && mgr.ACMEIssueTimeout() > 0 {
		issueTimeout = mgr.ACMEIssueTimeout()
	}
	return max(issueTimeout+30*time.Second, defaultDetachedApplyTimeout)
}

func (r *Reconciler) applyCoreConfigWithFallback(
	ctx context.Context,
	client AgentClient,
	item renderedNodeConfig,
	noRestart bool,
) (expectedHash, ver string, applied, rolledBack bool, respHash, respErr string, err error) {
	s := r.syncer
	if coreClient, ok := client.(CoreAgentClient); ok {
		rpcCtx, cancel := s.withAgentTimeout(ctx)
		resp, aerr := coreClient.ApplyCoreConfig(rpcCtx, &proto.ApplyCoreConfigRequest{
			CoreType:       item.coreType,
			Config:         string(item.raw),
			ExpectedHash:   item.hash,
			NoRestart:      noRestart,
			GracefulReload: item.caps.SupportsGracefulReload,
		})
		cancel()
		if aerr == nil {
			return item.hash, resp.CoreVersion, resp.Applied, resp.RolledBack, resp.ConfigHash, resp.Error, nil
		}
		if !isLegacyEndpointNotFoundError(aerr) || item.coreType != core.CoreTypeXray {
			return "", "", false, false, "", "", aerr
		}
	} else if item.coreType != core.CoreTypeXray {
		return "", "", false, false, "", "", fmt.Errorf("agent client for %q node %q does not support /agent/v1/core/config", item.coreType, item.node.Name)
	}

	if len(item.legacyRaw) == 0 || item.legacyHash == "" {
		return "", "", false, false, "", "", fmt.Errorf("missing legacy xray payload for node %q", item.node.Name)
	}
	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, lerr := client.ApplyConfig(rpcCtx, &proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(item.legacyRaw),
		ExpectedHash: item.legacyHash,
		NoRestart:    noRestart,
	})
	cancel()
	if lerr != nil {
		return "", "", false, false, "", "", lerr
	}
	return item.legacyHash, resp.XrayVersion, resp.Applied, resp.RolledBack, resp.ConfigHash, resp.Error, nil
}

func (r *Reconciler) reconcileConvergedDriftUsersLocked(
	ctx context.Context,
	loaded *loadedCluster,
	item renderedNodeConfig,
	health *proto.HealthResponse,
	matchedHash string,
) error {
	r.markNodeConverged(ctx, item, health, matchedHash)
	if !item.caps.SupportsLiveUserSync {
		return nil
	}
	if reported := strings.TrimSpace(health.UsersHash); reported != "" {
		if desiredHash, ok := desiredNodeUsersHash(loaded, item.node.Name); ok && strings.EqualFold(reported, desiredHash) {
			return nil
		}
	}
	return r.pushNodeUsersLiveLocked(ctx, loaded, item.node, true)
}
