package cluster

import (
	"context"
	"sync"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver" // register default core drivers
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

// NodeController bridges ClusterSyncer to server.NodeController and coordinates
// reconcile locking, detached ACME issuance, live user sync, and client eviction.
type NodeController struct {
	syncer      *clustersync.ClusterSyncer
	reconcileMu *sync.Mutex
}

var (
	_ server.NodeController = (*NodeController)(nil)
	_ interface {
		SyncUsersLive(context.Context) error
		EvictNodeClient(string)
		EvictNode(int64, string)
	} = (*NodeController)(nil)
)

// NewNodeController constructs a NodeController wrapping syncer and reconcileMu.
func NewNodeController(syncer *clustersync.ClusterSyncer, reconcileMu *sync.Mutex) *NodeController {
	return &NodeController{
		syncer:      syncer,
		reconcileMu: reconcileMu,
	}
}

func (a *NodeController) lockReconcile() func() {
	if a == nil || a.reconcileMu == nil {
		return func() {}
	}
	a.reconcileMu.Lock()
	return a.reconcileMu.Unlock
}

func (a *NodeController) SyncNode(ctx context.Context, nodeID int64) (string, error) {
	return a.syncer.SyncNode(ctx, nodeID)
}

func (a *NodeController) RestartNode(ctx context.Context, nodeID int64) (string, error) {
	return a.syncer.RestartNode(ctx, nodeID)
}

func (a *NodeController) ReconcileCluster(ctx context.Context) error {
	return a.syncer.ReconcileCluster(ctx)
}

func (a *NodeController) GetNodeHostInfo(ctx context.Context, nodeID int64) (*proto.HostInfoResponse, error) {
	return a.syncer.GetNodeHostInfo(ctx, nodeID)
}

func (a *NodeController) GetNodeConfig(ctx context.Context, nodeID int64, revealSecrets bool) (*clustersync.NodeConfigSnapshot, error) {
	return a.syncer.GetNodeConfig(ctx, nodeID, revealSecrets)
}

func (a *NodeController) PreviewNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigPreview, error) {
	return a.syncer.PreviewNodeConfig(ctx, nodeID, candidate)
}

func (a *NodeController) ValidateNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigValidation, error) {
	return a.syncer.ValidateNodeConfig(ctx, nodeID, candidate)
}

func (a *NodeController) UpdateNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigApplyResult, error) {
	unlock := a.lockReconcile()
	result, saved, syncEmptyCerts, err := a.syncer.PersistNodeConfig(ctx, nodeID, candidate)
	unlock()
	if err != nil || !candidate.Apply {
		return result, err
	}
	// Run ACME issuance outside reconcileMu and per-node sync locks with a full ACME timeout budget.
	if saved != nil && saved.Enabled {
		if ierr := a.syncer.EnsureNodeTLSCertsDetached(ctx, *saved); ierr != nil {
			result.ApplyError = clustersync.SanitizeReconcileText(ierr.Error())
			return result, nil
		}
	}
	unlockApply := a.lockReconcile()
	defer unlockApply()
	a.syncer.ApplyPersistedNodeConfig(ctx, saved, result, syncEmptyCerts)
	return result, nil
}

func (a *NodeController) ResetNodeConfig(ctx context.Context, nodeID int64, apply bool) (*clustersync.NodeConfigApplyResult, error) {
	managed := core.ConfigModeManaged
	emptyTmpl := ""
	return a.UpdateNodeConfig(ctx, nodeID, clustersync.NodeConfigCandidate{
		ConfigMode:     &managed,
		ConfigTemplate: &emptyTmpl,
		Apply:          apply,
	})
}

func (a *NodeController) ProbeAgent(ctx context.Context, agentAddr string) (*clustersync.AgentProbeResult, error) {
	return a.syncer.ProbeAgent(ctx, agentAddr)
}

func (a *NodeController) SwitchNodeCore(ctx context.Context, nodeID int64, targetCoreType string) (*clustersync.CoreSwitchResult, error) {
	unlock := a.lockReconcile()
	defer unlock()
	return a.syncer.SwitchNodeCore(ctx, nodeID, targetCoreType)
}

// SwitchNodeCoreUnlocked invokes SwitchNodeCore without re-acquiring reconcileMu;
// callers MUST already hold reconcileMu (e.g., Server.handlePatchNode).
func (a *NodeController) SwitchNodeCoreUnlocked(ctx context.Context, nodeID int64, targetCoreType string) (*clustersync.CoreSwitchResult, error) {
	return a.syncer.SwitchNodeCore(ctx, nodeID, targetCoreType)
}

// SwitchNodeCoreWithPatchUnlocked atomically activates target core on the agent and persists
// the patched node model + core-switch runtime status reset in one PostgreSQL transaction
// without re-acquiring reconcileMu.
func (a *NodeController) SwitchNodeCoreWithPatchUnlocked(ctx context.Context, candidate store.Node) (*clustersync.CoreSwitchResult, error) {
	return a.syncer.SwitchNodeCoreWithPatch(ctx, candidate)
}

func (a *NodeController) InstallNodeCore(ctx context.Context, nodeID int64, req clustersync.CoreInstallRequest) (*clustersync.CoreInstallResult, error) {
	return a.syncer.InstallNodeCore(ctx, nodeID, req)
}

func (a *NodeController) GetNodeCoreInstallStatus(ctx context.Context, nodeID int64) (*proto.InstallCoreStatusResponse, error) {
	return a.syncer.GetNodeCoreInstallStatus(ctx, nodeID)
}

func (a *NodeController) ListNodeCoreReleases(ctx context.Context, nodeID int64, coreType string, includePrerelease, forceRefresh bool) (*clustersync.CoreReleaseCatalog, error) {
	return a.syncer.ListNodeCoreReleases(ctx, nodeID, coreType, includePrerelease, forceRefresh)
}

func (a *NodeController) GetClusterPendingChanges(ctx context.Context) (*clustersync.ClusterPendingChanges, error) {
	return a.syncer.PendingChanges(ctx)
}

func (a *NodeController) ApplyClusterChanges(ctx context.Context) (*clustersync.ClusterApplyResult, error) {
	// Pre-issue missing/expired ACME certificates ONCE before acquiring reconcileMu
	// so slow external ACME/DNS-01 challenges never stall unrelated cluster mutations.
	if err := a.syncer.EnsureClusterTLSCerts(ctx); err != nil {
		return nil, err
	}
	unlock := a.lockReconcile()
	defer unlock()
	return a.syncer.ApplyPendingChangesAfterTLSPreIssue(ctx)
}

func (a *NodeController) SyncUsersLive(ctx context.Context) error {
	return a.syncer.SyncUsersLive(ctx)
}

func (a *NodeController) EvictNodeClient(addr string) {
	if a == nil || a.syncer == nil {
		return
	}
	a.syncer.EvictNodeClient(addr)
}

func (a *NodeController) EvictNode(nodeID int64, addr string) {
	if a == nil || a.syncer == nil {
		return
	}
	a.syncer.EvictNode(nodeID, addr)
}

func (a *NodeController) EmitsNodeStatus() bool {
	return a != nil && a.syncer != nil
}
