package ipmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RotationState represents the lifecycle state of an IP rotation workflow.
type RotationState string

const (
	StatePlanned     RotationState = "planned"
	StateGated       RotationState = "gated"
	StateCuttingOver RotationState = "cutting_over"
	StateVerifying   RotationState = "verifying"
	StateCompleted   RotationState = "completed"
	StateRollingBack RotationState = "rolling_back"
	StateRolledBack  RotationState = "rolled_back"
	StateFailed      RotationState = "failed"
)

var (
	// ErrInvalidTransition is returned when a rotation action is invalid for the current state.
	ErrInvalidTransition = errors.New("invalid rotation state transition")
	// ErrRotationBusy is returned when another operation is already executing for
	// the rotation or node, or when a non-terminal rotation already exists for the node.
	ErrRotationBusy = errors.New("rotation operation already in progress")
	// ErrGateFailed is returned when one or more pre-cutover gate checks fail.
	ErrGateFailed = errors.New("rotation gate failed")
	// ErrVerifyFailed is returned when post-cutover health probes fail.
	ErrVerifyFailed = errors.New("rotation verification failed")
)

// Rotation mirrors the PostgreSQL ip_rotations table schema.
type Rotation struct {
	ID           int64         `json:"id"`
	NodeID       int64         `json:"node_id"`
	ProviderID   *int64        `json:"provider_id,omitempty"`
	State        RotationState `json:"state"`
	OldIPv4      string        `json:"old_ipv4"`
	NewIPv4      string        `json:"new_ipv4"`
	OldIPv6      string        `json:"old_ipv6"`
	NewIPv6      string        `json:"new_ipv6"`
	PlanJSON     string        `json:"plan_json"`
	RollbackJSON string        `json:"rollback_json"`
	Error        string        `json:"error"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

// NodeRecord provides the node fields needed by RotationManager.
type NodeRecord struct {
	ID         int64
	Name       string
	PublicIPv4 string
	PublicIPv6 string
	RealitySNI string
	Enabled    bool
}

// RotationStore persists IP rotation records (backed by ip_rotations in waygated).
type RotationStore interface {
	CreateRotation(ctx context.Context, rot *Rotation) (int64, error)
	GetRotation(ctx context.Context, id int64) (*Rotation, error)
	UpdateRotation(ctx context.Context, rot *Rotation) error
}

// RotationLister is an optional extension of RotationStore allowing
// RotationManager.Plan to inspect existing rotations for a node so overlapping
// non-terminal rotations are rejected even across process restarts.
type RotationLister interface {
	ListRotationsByNode(ctx context.Context, nodeID int64, limit int) ([]*Rotation, error)
}

const activeRotationListLimit = 1000

func isNonTerminalRotationState(state RotationState) bool {
	switch state {
	case StateCompleted, StateRolledBack, StateFailed:
		return false
	default:
		return true
	}
}

// NodeUpdater reads and updates node public IPv4/IPv6 addresses in the control plane store.
type NodeUpdater interface {
	GetNode(ctx context.Context, nodeID int64) (*NodeRecord, error)
	UpdateNodeIPs(ctx context.Context, nodeID int64, ipv4, ipv6 string) error
}

// ClusterReconciler rebuilds and pushes Xray configurations across the cluster.
type ClusterReconciler interface {
	ReconcileCluster(ctx context.Context) error
}

// AuditRecorder persists sanitized audit entries for mutating operations.
type AuditRecorder interface {
	RecordAudit(ctx context.Context, actor, action, targetKind, targetID string, meta map[string]any) error
}

// ProviderResolver loads a configured Provider instance by provider ID.
type ProviderResolver interface {
	ResolveProvider(ctx context.Context, providerID int64) (Provider, error)
}

// DNSPlanRecord specifies a single DNS A or AAAA record to update during cutover.
type DNSPlanRecord struct {
	DNSProviderID *int64 `json:"dns_provider_id,omitempty"` // optional per-record DNS provider override
	ZoneID        string `json:"zone_id,omitempty"`
	Name          string `json:"name"`   // FQDN
	Family        string `json:"family"` // "ipv4" (A) | "ipv6" (AAAA)
	TTL           int    `json:"ttl,omitempty"`
	Proxied       *bool  `json:"proxied,omitempty"`
}

// PlanRequest specifies the operator inputs for planning an IP rotation.
type PlanRequest struct {
	NodeID        int64
	ProviderID    *int64 // nil defaults to manual mode
	DNSProviderID *int64 // optional Cloudflare/DNS provider ID
	NewIPv4       string // explicit new IPv4 (manual or pre-allocated)
	NewIPv6       string // explicit new IPv6 (manual or pre-allocated)
	AllocateIPv4  bool   // allocate new IPv4 via IPProvider during Cutover
	AllocateIPv6  bool   // allocate new IPv6 via IPProvider during Cutover
	ServerID      string // optional server/VDS override for cloud IPProvider
	Datacenter    string // optional datacenter/home_location for cloud IPProvider
	IPType        string // optional subtype (e.g. Hetzner "primary" | "floating")
	DNSRecords    []DNSPlanRecord
	ProbePort     int    // defaults to DefaultProbePort (443)
	ProbeSNI      string // defaults to node.RealitySNI
	SkipGateProbe bool   // skip pre-cutover reachability probe if new IP isn't bound yet
	AutoRollback  bool   // automatically invoke Rollback if Verify fails
}

// RotationPlan is serialized into ip_rotations.plan_json and tracks crash-resumable
// cutover checkpoints.
type RotationPlan struct {
	NodeID            int64           `json:"node_id"`
	NodeName          string          `json:"node_name"`
	ProviderKind      string          `json:"provider_kind"`
	DNSProviderID     *int64          `json:"dns_provider_id,omitempty"`
	DNSRecords        []DNSPlanRecord `json:"dns_records,omitempty"`
	AllocateIPv4      bool            `json:"allocate_ipv4,omitempty"`
	AllocateIPv6      bool            `json:"allocate_ipv6,omitempty"`
	ServerID          string          `json:"server_id,omitempty"`
	Datacenter        string          `json:"datacenter,omitempty"`
	IPType            string          `json:"ip_type,omitempty"`
	ProbePort         int             `json:"probe_port"`
	ProbeSNI          string          `json:"probe_sni,omitempty"`
	SkipGateProbe     bool            `json:"skip_gate_probe,omitempty"`
	AutoRollback      bool            `json:"auto_rollback,omitempty"`
	Steps             []string        `json:"steps"`
	IPv4AllocatedID   string          `json:"ipv4_allocated_id,omitempty"`
	IPv4Assigned      bool            `json:"ipv4_assigned,omitempty"`
	IPv6AllocatedID   string          `json:"ipv6_allocated_id,omitempty"`
	IPv6Assigned      bool            `json:"ipv6_assigned,omitempty"`
	DNSUpdatedKeys    map[string]bool `json:"dns_updated_keys,omitempty"`
	DNSUpdated        bool            `json:"dns_updated,omitempty"`
	NodeUpdated       bool            `json:"node_updated,omitempty"`
	ClusterReconciled bool            `json:"cluster_reconciled,omitempty"`
}

// RollbackPlan is serialized into ip_rotations.rollback_json and stores all
// prior node/DNS state and rollback checkpoints for crash-resumable recovery.
type RollbackPlan struct {
	NodeID               int64             `json:"node_id"`
	OldIPv4              string            `json:"old_ipv4"`
	OldIPv6              string            `json:"old_ipv6"`
	DNSProviderID        *int64            `json:"dns_provider_id,omitempty"`
	DNSChanges           []DNSRecordChange `json:"dns_changes,omitempty"`
	AllocatedIPv4ID      string            `json:"allocated_ipv4_id,omitempty"`
	AllocatedIPv6ID      string            `json:"allocated_ipv6_id,omitempty"`
	NodeRestored         bool              `json:"node_restored,omitempty"`
	DNSRestoredKeys      map[string]bool   `json:"dns_restored_keys,omitempty"`
	DNSRestored          bool              `json:"dns_restored,omitempty"`
	ClusterReconciled    bool              `json:"cluster_reconciled,omitempty"`
	ReleasedIPIDs        map[string]bool   `json:"released_ip_ids,omitempty"`
	AllocatedIPsReleased bool              `json:"allocated_ips_released,omitempty"`
}

// GateCheck reports the result of a single pre-cutover check.
type GateCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// GateResult summarizes all pre-cutover gate checks.
type GateResult struct {
	Rotation *Rotation   `json:"rotation"`
	Passed   bool        `json:"passed"`
	Checks   []GateCheck `json:"checks"`
}

// VerifyResult summarizes post-cutover verification probes.
type VerifyResult struct {
	Rotation   *Rotation     `json:"rotation"`
	OK         bool          `json:"ok"`
	Checks     []CheckResult `json:"checks"`
	RolledBack bool          `json:"rolled_back,omitempty"`
}

// RotationManagerConfig holds the dependencies of RotationManager.
type RotationManagerConfig struct {
	Store      RotationStore
	Nodes      NodeUpdater
	Reconciler ClusterReconciler
	Prober     Prober
	Providers  ProviderResolver
	Audit      AuditRecorder
	Now        func() time.Time
}

// RotationManager orchestrates the resumable, fail-closed IP rotation workflow:
// planned -> gated -> cutting_over -> verifying -> completed (or rolling_back -> rolled_back / failed).
type RotationManager struct {
	store      RotationStore
	nodes      NodeUpdater
	reconciler ClusterReconciler
	prober     Prober
	providers  ProviderResolver
	audit      AuditRecorder
	now        func() time.Time

	mu           sync.Mutex
	inFlight     map[int64]bool
	nodeInFlight map[int64]bool
	activeByNode map[int64]int64
}

// NewRotationManager creates a RotationManager with fail-closed dependency checks.
func NewRotationManager(cfg RotationManagerConfig) (*RotationManager, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: RotationStore is required", ErrInvalidConfig)
	}
	if cfg.Nodes == nil {
		return nil, fmt.Errorf("%w: NodeUpdater is required", ErrInvalidConfig)
	}
	if cfg.Reconciler == nil {
		return nil, fmt.Errorf("%w: ClusterReconciler is required", ErrInvalidConfig)
	}
	if cfg.Prober == nil {
		return nil, fmt.Errorf("%w: Prober is required", ErrInvalidConfig)
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &RotationManager{
		store:        cfg.Store,
		nodes:        cfg.Nodes,
		reconciler:   cfg.Reconciler,
		prober:       cfg.Prober,
		providers:    cfg.Providers,
		audit:        cfg.Audit,
		now:          nowFn,
		inFlight:     make(map[int64]bool),
		nodeInFlight: make(map[int64]bool),
		activeByNode: make(map[int64]int64),
	}, nil
}

func (m *RotationManager) acquireNode(nodeID int64) (func(), error) {
	m.mu.Lock()
	if m.nodeInFlight[nodeID] {
		m.mu.Unlock()
		return nil, fmt.Errorf("%w: node %d", ErrRotationBusy, nodeID)
	}
	m.nodeInFlight[nodeID] = true
	m.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			delete(m.nodeInFlight, nodeID)
			m.mu.Unlock()
		})
	}, nil
}

// acquireRotationAndNode reserves both rotationID and its target nodeID without
// holding m.mu across store I/O, guaranteeing race-free and deadlock-free mutual
// exclusion across all operations targeting the same rotation or node.
func (m *RotationManager) acquireRotationAndNode(ctx context.Context, rotationID int64) (*Rotation, func(), error) {
	m.mu.Lock()
	if m.inFlight[rotationID] {
		m.mu.Unlock()
		return nil, nil, fmt.Errorf("%w: rotation %d", ErrRotationBusy, rotationID)
	}
	m.inFlight[rotationID] = true
	m.mu.Unlock()

	rot, err := m.store.GetRotation(ctx, rotationID)
	if err != nil {
		m.mu.Lock()
		delete(m.inFlight, rotationID)
		m.mu.Unlock()
		return nil, nil, fmt.Errorf("load rotation %d: %w", rotationID, err)
	}
	if rot == nil {
		m.mu.Lock()
		delete(m.inFlight, rotationID)
		m.mu.Unlock()
		return nil, nil, fmt.Errorf("%w: rotation %d", ErrNotFound, rotationID)
	}

	nodeID := rot.NodeID
	m.mu.Lock()
	if m.nodeInFlight[nodeID] {
		delete(m.inFlight, rotationID)
		m.mu.Unlock()
		return nil, nil, fmt.Errorf("%w: node %d", ErrRotationBusy, nodeID)
	}
	m.nodeInFlight[nodeID] = true
	if isNonTerminalRotationState(rot.State) {
		m.activeByNode[nodeID] = rot.ID
	}
	m.mu.Unlock()

	var once sync.Once
	release := func() {
		once.Do(func() {
			m.mu.Lock()
			delete(m.nodeInFlight, nodeID)
			delete(m.inFlight, rotationID)
			m.mu.Unlock()
		})
	}
	return rot, release, nil
}

func (m *RotationManager) setActiveNode(nodeID, rotationID int64) {
	m.mu.Lock()
	m.activeByNode[nodeID] = rotationID
	m.mu.Unlock()
}

func (m *RotationManager) clearActiveNode(nodeID, rotationID int64) {
	m.mu.Lock()
	if m.activeByNode[nodeID] == rotationID {
		delete(m.activeByNode, nodeID)
	}
	m.mu.Unlock()
}

// ensureNoActiveRotationForNode verifies no non-terminal rotation exists for nodeID.
// Caller must already hold m.nodeInFlight[nodeID].
func (m *RotationManager) ensureNoActiveRotationForNode(ctx context.Context, nodeID int64) error {
	if lister, ok := m.store.(RotationLister); ok {
		rotations, err := lister.ListRotationsByNode(ctx, nodeID, activeRotationListLimit)
		if err != nil {
			return fmt.Errorf("list rotations for node %d: %w", nodeID, err)
		}
		for _, rot := range rotations {
			if rot != nil && rot.NodeID == nodeID && isNonTerminalRotationState(rot.State) {
				return fmt.Errorf("%w: node %d already has active rotation %d (%s)", ErrRotationBusy, nodeID, rot.ID, rot.State)
			}
		}
		return nil
	}

	m.mu.Lock()
	activeID, hasActive := m.activeByNode[nodeID]
	m.mu.Unlock()
	if !hasActive {
		return nil
	}

	cur, err := m.store.GetRotation(ctx, activeID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			m.clearActiveNode(nodeID, activeID)
			return nil
		}
		return fmt.Errorf("load active rotation %d for node %d: %w", activeID, nodeID, err)
	}
	if cur != nil && cur.NodeID == nodeID && isNonTerminalRotationState(cur.State) {
		return fmt.Errorf("%w: node %d already has active rotation %d (%s)", ErrRotationBusy, nodeID, cur.ID, cur.State)
	}
	m.clearActiveNode(nodeID, activeID)
	return nil
}

func (m *RotationManager) resolveIPProvider(ctx context.Context, providerID *int64) (Provider, error) {
	if providerID == nil {
		return newManualProvider(nil)
	}
	if m.providers == nil {
		return nil, fmt.Errorf("%w: ProviderResolver is required when provider_id is set", ErrInvalidConfig)
	}
	return m.providers.ResolveProvider(ctx, *providerID)
}

func (m *RotationManager) resolveDNSProvider(ctx context.Context, providerID *int64) (DNSProvider, error) {
	if providerID == nil {
		return nil, fmt.Errorf("%w: dns_provider_id is required for DNS updates", ErrInvalidConfig)
	}
	if m.providers == nil {
		return nil, fmt.Errorf("%w: ProviderResolver is required for DNS updates", ErrInvalidConfig)
	}
	prov, err := m.providers.ResolveProvider(ctx, *providerID)
	if err != nil {
		return nil, err
	}
	dnsProv, ok := prov.(DNSProvider)
	if !ok || !prov.Capabilities().CanManageDNS {
		return nil, fmt.Errorf("%w: provider %q does not support DNS management", ErrInvalidConfig, prov.Kind())
	}
	return dnsProv, nil
}

func (m *RotationManager) recordAudit(ctx context.Context, actor, action string, rotationID int64, meta map[string]any) {
	if m.audit == nil {
		return
	}
	_ = m.audit.RecordAudit(ctx, actor, action, "ip_rotation", strconv.FormatInt(rotationID, 10), meta)
}

// Plan validates node, target IPs/provider capabilities, DNS records, builds
// structured RotationPlan and RollbackPlan, and persists the rotation in planned state.
func (m *RotationManager) Plan(ctx context.Context, actor string, req PlanRequest) (*Rotation, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return nil, fmt.Errorf("%w: actor is required", ErrInvalidConfig)
	}
	if req.NodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be > 0", ErrInvalidConfig)
	}

	releaseNode, err := m.acquireNode(req.NodeID)
	if err != nil {
		return nil, err
	}
	defer releaseNode()

	if err := m.ensureNoActiveRotationForNode(ctx, req.NodeID); err != nil {
		return nil, err
	}

	node, err := m.loadPlanNode(ctx, req.NodeID)
	if err != nil {
		return nil, err
	}

	prov, err := m.resolveIPProvider(ctx, req.ProviderID)
	if err != nil {
		return nil, fmt.Errorf("resolve ip provider: %w", err)
	}

	newIPv4, newIPv6, err := validatePlanTargets(req, node, prov)
	if err != nil {
		return nil, err
	}

	normDNS, err := m.validatePlanDNSRecords(ctx, req, newIPv4, newIPv6)
	if err != nil {
		return nil, err
	}

	probePort, probeSNI, err := resolvePlanProbeSettings(req, node)
	if err != nil {
		return nil, err
	}

	rot, plan, err := m.buildPlannedRotation(node, prov, req, newIPv4, newIPv6, normDNS, probePort, probeSNI)
	if err != nil {
		return nil, err
	}

	id, err := m.store.CreateRotation(ctx, rot)
	if err != nil {
		return nil, fmt.Errorf("create rotation: %w", err)
	}
	rot.ID = id
	m.setActiveNode(rot.NodeID, rot.ID)

	m.recordAudit(ctx, actor, "ip_rotation.plan", rot.ID, map[string]any{
		"node_id":       rot.NodeID,
		"provider_kind": plan.ProviderKind,
		"old_ipv4":      rot.OldIPv4,
		"new_ipv4":      rot.NewIPv4,
		"old_ipv6":      rot.OldIPv6,
		"new_ipv6":      rot.NewIPv6,
		"dns_records":   len(normDNS),
	})
	return cloneRotation(rot), nil
}

func (m *RotationManager) loadPlanNode(ctx context.Context, nodeID int64) (*NodeRecord, error) {
	node, err := m.nodes.GetNode(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("load node %d: %w", nodeID, err)
	}
	if node == nil {
		return nil, fmt.Errorf("%w: node %d", ErrNotFound, nodeID)
	}
	return node, nil
}

func validatePlanTargets(req PlanRequest, node *NodeRecord, prov Provider) (string, string, error) {
	newIPv4 := strings.TrimSpace(req.NewIPv4)
	newIPv6 := strings.TrimSpace(req.NewIPv6)

	if err := validatePlanProviderCaps(req, prov, newIPv4, newIPv6); err != nil {
		return "", "", err
	}
	if err := validatePlanTargetSelection(req, newIPv4, newIPv6); err != nil {
		return "", "", err
	}
	return normalizeAndCheckPlanIPs(req, node, newIPv4, newIPv6)
}

func validatePlanProviderCaps(req PlanRequest, prov Provider, newIPv4, newIPv6 string) error {
	caps := prov.Capabilities()
	if req.ProviderID != nil && !caps.CanAllocateIP && !caps.RequiresManualIP {
		return fmt.Errorf("%w: provider %q cannot manage IP addresses", ErrInvalidConfig, prov.Kind())
	}
	if req.AllocateIPv4 || req.AllocateIPv6 {
		if _, ok := prov.(IPProvider); !ok || !caps.CanAllocateIP {
			return fmt.Errorf("%w: provider %q cannot allocate IPs automatically", ErrInvalidConfig, prov.Kind())
		}
	}
	if caps.RequiresManualIP && newIPv4 == "" && newIPv6 == "" {
		return fmt.Errorf("%w: manual provider requires explicit new_ipv4 and/or new_ipv6", ErrInvalidConfig)
	}
	return nil
}

func validatePlanTargetSelection(req PlanRequest, newIPv4, newIPv6 string) error {
	if newIPv4 != "" && req.AllocateIPv4 {
		return fmt.Errorf("%w: cannot specify both new_ipv4 and allocate_ipv4", ErrInvalidConfig)
	}
	if newIPv6 != "" && req.AllocateIPv6 {
		return fmt.Errorf("%w: cannot specify both new_ipv6 and allocate_ipv6", ErrInvalidConfig)
	}
	if newIPv4 == "" && newIPv6 == "" && !req.AllocateIPv4 && !req.AllocateIPv6 {
		return fmt.Errorf("%w: rotation must change at least one of IPv4 or IPv6", ErrInvalidConfig)
	}
	return nil
}

func normalizeAndCheckPlanIPs(req PlanRequest, node *NodeRecord, newIPv4, newIPv6 string) (string, string, error) {
	if newIPv4 != "" {
		addr, err := ValidatePublicIPFamily(newIPv4, FamilyIPv4)
		if err != nil {
			return "", "", fmt.Errorf("new_ipv4: %w", err)
		}
		newIPv4 = addr.String()
	}
	if newIPv6 != "" {
		addr, err := ValidatePublicIPFamily(newIPv6, FamilyIPv6)
		if err != nil {
			return "", "", fmt.Errorf("new_ipv6: %w", err)
		}
		newIPv6 = addr.String()
	}

	// Reject no-op manual rotations where every provided IP matches the current IP.
	if !req.AllocateIPv4 && !req.AllocateIPv6 {
		v4Same := newIPv4 == "" || newIPv4 == strings.TrimSpace(node.PublicIPv4)
		v6Same := newIPv6 == "" || newIPv6 == strings.TrimSpace(node.PublicIPv6)
		if v4Same && v6Same {
			return "", "", fmt.Errorf("%w: target IPs are identical to current node IPs", ErrInvalidConfig)
		}
	}
	return newIPv4, newIPv6, nil
}

func (m *RotationManager) validatePlanDNSRecords(ctx context.Context, req PlanRequest, newIPv4, newIPv6 string) ([]DNSPlanRecord, error) {
	if len(req.DNSRecords) == 0 {
		return nil, nil
	}
	validatedProviders := make(map[int64]struct{})
	normDNS := make([]DNSPlanRecord, 0, len(req.DNSRecords))
	seenDNS := make(map[string]struct{}, len(req.DNSRecords))
	for _, dr := range req.DNSRecords {
		effProvID := dr.DNSProviderID
		if effProvID == nil {
			effProvID = req.DNSProviderID
		}
		if err := m.validateRecordDNSProvider(ctx, effProvID, validatedProviders); err != nil {
			return nil, err
		}
		copyRec, key, err := validateOnePlanDNSRecord(dr, newIPv4, newIPv6, req.AllocateIPv4, req.AllocateIPv6)
		if err != nil {
			return nil, err
		}
		if _, dup := seenDNS[key]; dup {
			recType := "A"
			if copyRec.Family == FamilyIPv6 {
				recType = "AAAA"
			}
			return nil, fmt.Errorf("%w: duplicate DNS record %s %s", ErrInvalidConfig, recType, copyRec.Name)
		}
		seenDNS[key] = struct{}{}
		copyRec.DNSProviderID = copyInt64Ptr(dr.DNSProviderID)
		normDNS = append(normDNS, copyRec)
	}
	return normDNS, nil
}

func (m *RotationManager) validateRecordDNSProvider(ctx context.Context, provID *int64, cache map[int64]struct{}) error {
	if provID == nil {
		if _, err := m.resolveDNSProvider(ctx, nil); err != nil {
			return fmt.Errorf("resolve dns provider: %w", err)
		}
		return nil
	}
	if _, ok := cache[*provID]; ok {
		return nil
	}
	if _, err := m.resolveDNSProvider(ctx, provID); err != nil {
		return fmt.Errorf("resolve dns provider: %w", err)
	}
	cache[*provID] = struct{}{}
	return nil
}

func validateOnePlanDNSRecord(dr DNSPlanRecord, newIPv4, newIPv6 string, allocV4, allocV6 bool) (DNSPlanRecord, string, error) {
	fqdn, err := ValidateFQDN(dr.Name)
	if err != nil {
		return DNSPlanRecord{}, "", fmt.Errorf("dns record name: %w", err)
	}
	if err := validatePlanDNSRecordTarget(dr, fqdn, newIPv4, newIPv6, allocV4, allocV6); err != nil {
		return DNSPlanRecord{}, "", err
	}
	if dr.ZoneID != "" {
		if _, err := validateSafePathID(dr.ZoneID, "zone_id"); err != nil {
			return DNSPlanRecord{}, "", err
		}
	}
	if !isValidDNSTTL(dr.TTL) {
		return DNSPlanRecord{}, "", fmt.Errorf("%w: invalid DNS TTL %d", ErrInvalidConfig, dr.TTL)
	}
	recType := "A"
	if dr.Family == FamilyIPv6 {
		recType = "AAAA"
	}
	copyRec := dr
	copyRec.Name = fqdn
	return copyRec, dnsRecordKey(dr.ZoneID, recType, fqdn), nil
}

func validatePlanDNSRecordTarget(dr DNSPlanRecord, fqdn, newIPv4, newIPv6 string, allocV4, allocV6 bool) error {
	if err := ValidateFamily(dr.Family); err != nil {
		return fmt.Errorf("dns record %s: %w", fqdn, err)
	}
	if dr.Family == FamilyIPv4 && newIPv4 == "" && !allocV4 {
		return fmt.Errorf("%w: DNS A record %s requires new_ipv4 or allocate_ipv4", ErrInvalidConfig, fqdn)
	}
	if dr.Family == FamilyIPv6 && newIPv6 == "" && !allocV6 {
		return fmt.Errorf("%w: DNS AAAA record %s requires new_ipv6 or allocate_ipv6", ErrInvalidConfig, fqdn)
	}
	return nil
}

func isValidDNSTTL(ttl int) bool {
	return ttl == 0 || ttl == 1 || (ttl >= 60 && ttl <= 86400)
}

func resolvePlanProbeSettings(req PlanRequest, node *NodeRecord) (int, string, error) {
	probePort := req.ProbePort
	if probePort == 0 {
		probePort = DefaultProbePort
	}
	if err := ValidatePort(probePort); err != nil {
		return 0, "", err
	}

	probeSNI := strings.TrimSpace(req.ProbeSNI)
	if probeSNI == "" {
		probeSNI = strings.TrimSpace(node.RealitySNI)
	}
	if probeSNI != "" {
		normSNI, err := ValidateFQDN(probeSNI)
		if err != nil {
			return 0, "", fmt.Errorf("probe_sni: %w", err)
		}
		probeSNI = normSNI
	}
	return probePort, probeSNI, nil
}

func (m *RotationManager) buildPlannedRotation(
	node *NodeRecord,
	prov Provider,
	req PlanRequest,
	newIPv4, newIPv6 string,
	normDNS []DNSPlanRecord,
	probePort int,
	probeSNI string,
) (*Rotation, RotationPlan, error) {
	steps := buildPlannedSteps(prov.Kind(), req.AllocateIPv4, req.AllocateIPv6, len(normDNS) > 0, newIPv4, newIPv6)

	plan := RotationPlan{
		NodeID:        node.ID,
		NodeName:      node.Name,
		ProviderKind:  prov.Kind(),
		DNSProviderID: copyInt64Ptr(req.DNSProviderID),
		DNSRecords:    normDNS,
		AllocateIPv4:  req.AllocateIPv4,
		AllocateIPv6:  req.AllocateIPv6,
		ServerID:      strings.TrimSpace(req.ServerID),
		Datacenter:    strings.TrimSpace(req.Datacenter),
		IPType:        strings.TrimSpace(req.IPType),
		ProbePort:     probePort,
		ProbeSNI:      probeSNI,
		SkipGateProbe: req.SkipGateProbe,
		AutoRollback:  req.AutoRollback,
		Steps:         steps,
	}
	rollback := RollbackPlan{
		NodeID:        node.ID,
		OldIPv4:       strings.TrimSpace(node.PublicIPv4),
		OldIPv6:       strings.TrimSpace(node.PublicIPv6),
		DNSProviderID: copyInt64Ptr(req.DNSProviderID),
	}

	planBytes, err := json.Marshal(plan)
	if err != nil {
		return nil, RotationPlan{}, fmt.Errorf("marshal plan_json: %w", err)
	}
	rollbackBytes, err := json.Marshal(rollback)
	if err != nil {
		return nil, RotationPlan{}, fmt.Errorf("marshal rollback_json: %w", err)
	}

	now := m.now().UTC()
	rot := &Rotation{
		NodeID:       node.ID,
		ProviderID:   copyInt64Ptr(req.ProviderID),
		State:        StatePlanned,
		OldIPv4:      rollback.OldIPv4,
		NewIPv4:      newIPv4,
		OldIPv6:      rollback.OldIPv6,
		NewIPv6:      newIPv6,
		PlanJSON:     string(planBytes),
		RollbackJSON: string(rollbackBytes),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	return rot, plan, nil
}

type gateCheckCollector struct {
	checks []GateCheck
	allOK  bool
}

func (g *gateCheckCollector) add(name string, ok bool, detail string) {
	g.checks = append(g.checks, GateCheck{Name: name, OK: ok, Detail: detail})
	if !ok {
		g.allOK = false
	}
}

// Gate executes pre-cutover validation checks (IP validity, node drift check,
// provider readiness, and reachability probe when target IP is already known).
// On success it transitions planned -> gated; on failure it remains in planned
// state with rot.Error populated.
func (m *RotationManager) Gate(ctx context.Context, actor string, rotationID int64) (*GateResult, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return nil, fmt.Errorf("%w: actor is required", ErrInvalidConfig)
	}
	rot, release, err := m.acquireRotationAndNode(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	if rot.State != StatePlanned {
		return nil, fmt.Errorf("%w: Gate requires state %q, got %q", ErrInvalidTransition, StatePlanned, rot.State)
	}

	var plan RotationPlan
	if err := decodeStrictJSON([]byte(rot.PlanJSON), &plan); err != nil {
		return nil, fmt.Errorf("decode plan_json: %w", err)
	}

	gc := &gateCheckCollector{allOK: true}
	m.checkGateNodeDrift(ctx, rot, gc)
	checkGateTargetIPs(rot, gc)
	m.checkGateProviders(ctx, rot, &plan, gc)
	m.checkGateProbes(ctx, rot, &plan, gc)

	return m.finalizeGate(ctx, actor, rot, gc)
}

func (m *RotationManager) checkGateNodeDrift(ctx context.Context, rot *Rotation, gc *gateCheckCollector) {
	node, err := m.nodes.GetNode(ctx, rot.NodeID)
	switch {
	case err != nil || node == nil:
		gc.add("node_present", false, fmt.Sprintf("unable to load node %d", rot.NodeID))
	case strings.TrimSpace(node.PublicIPv4) != rot.OldIPv4 || strings.TrimSpace(node.PublicIPv6) != rot.OldIPv6:
		gc.add("node_drift", false, "node public IPs changed since rotation was planned")
	default:
		gc.add("node_drift", true, "node public IPs match planned baseline")
	}
}

func checkGateTargetIPs(rot *Rotation, gc *gateCheckCollector) {
	if rot.NewIPv4 != "" {
		if _, err := ValidatePublicIPFamily(rot.NewIPv4, FamilyIPv4); err != nil {
			gc.add("validate_ipv4", false, err.Error())
		} else {
			gc.add("validate_ipv4", true, rot.NewIPv4+" is a valid public IPv4")
		}
	}
	if rot.NewIPv6 != "" {
		if _, err := ValidatePublicIPFamily(rot.NewIPv6, FamilyIPv6); err != nil {
			gc.add("validate_ipv6", false, err.Error())
		} else {
			gc.add("validate_ipv6", true, rot.NewIPv6+" is a valid public IPv6")
		}
	}
}

func (m *RotationManager) checkGateProviders(ctx context.Context, rot *Rotation, plan *RotationPlan, gc *gateCheckCollector) {
	prov, err := m.resolveIPProvider(ctx, rot.ProviderID)
	switch {
	case err != nil:
		gc.add("ip_provider_ready", false, sanitizeString(err.Error()))
	case (plan.AllocateIPv4 || plan.AllocateIPv6) && !prov.Capabilities().CanAllocateIP:
		gc.add("ip_provider_ready", false, fmt.Sprintf("provider %q cannot allocate IPs", prov.Kind()))
	default:
		gc.add("ip_provider_ready", true, fmt.Sprintf("provider %q ready", prov.Kind()))
	}

	if len(plan.DNSRecords) > 0 {
		checked := make(map[int64]struct{})
		var lastKind string
		var gateErr error
		for _, dr := range plan.DNSRecords {
			effID := dr.DNSProviderID
			if effID == nil {
				effID = plan.DNSProviderID
			}
			if effID != nil {
				if _, ok := checked[*effID]; ok {
					continue
				}
				checked[*effID] = struct{}{}
			}
			dnsProv, err := m.resolveDNSProvider(ctx, effID)
			if err != nil {
				gateErr = err
				break
			}
			lastKind = dnsProv.Kind()
		}
		if gateErr != nil {
			gc.add("dns_provider_ready", false, sanitizeString(gateErr.Error()))
		} else {
			gc.add("dns_provider_ready", true, fmt.Sprintf("dns provider %q ready", lastKind))
		}
	}
}

func (m *RotationManager) checkGateProbes(ctx context.Context, rot *Rotation, plan *RotationPlan, gc *gateCheckCollector) {
	if plan.SkipGateProbe {
		return
	}
	if rot.NewIPv4 != "" {
		res := m.prober.Probe(ctx, ProbeTarget{
			NodeID:   rot.NodeID,
			NodeName: plan.NodeName,
			IP:       rot.NewIPv4,
			Family:   FamilyIPv4,
			Port:     plan.ProbePort,
			SNI:      plan.ProbeSNI,
		})
		gc.add("probe_new_ipv4", res.OK, res.Detail)
	}
	if rot.NewIPv6 != "" {
		res := m.prober.Probe(ctx, ProbeTarget{
			NodeID:   rot.NodeID,
			NodeName: plan.NodeName,
			IP:       rot.NewIPv6,
			Family:   FamilyIPv6,
			Port:     plan.ProbePort,
			SNI:      plan.ProbeSNI,
		})
		gc.add("probe_new_ipv6", res.OK, res.Detail)
	}
}

func (m *RotationManager) finalizeGate(ctx context.Context, actor string, rot *Rotation, gc *gateCheckCollector) (*GateResult, error) {
	rot.UpdatedAt = m.now().UTC()
	if !gc.allOK {
		rot.Error = summarizeFailedGateChecks(gc.checks)
		if err := m.store.UpdateRotation(ctx, rot); err != nil {
			return &GateResult{Rotation: cloneRotation(rot), Passed: false, Checks: gc.checks}, fmt.Errorf("persist gate failure: %w", err)
		}
		m.recordAudit(ctx, actor, "ip_rotation.gate_failed", rot.ID, map[string]any{
			"node_id": rot.NodeID,
			"error":   rot.Error,
		})
		return &GateResult{Rotation: cloneRotation(rot), Passed: false, Checks: gc.checks}, fmt.Errorf("%w: %s", ErrGateFailed, rot.Error)
	}

	rot.State = StateGated
	rot.Error = ""
	if err := m.store.UpdateRotation(ctx, rot); err != nil {
		return nil, fmt.Errorf("persist gated state: %w", err)
	}
	m.recordAudit(ctx, actor, "ip_rotation.gate", rot.ID, map[string]any{
		"node_id": rot.NodeID,
		"state":   rot.State,
	})
	return &GateResult{Rotation: cloneRotation(rot), Passed: true, Checks: gc.checks}, nil
}

// Cutover executes or resumes the IP cutover from gated or interrupted cutting_over state.
// Every side-effecting step checkpoints plan_json and rollback_json before proceeding,
// and prior DNS records are captured in rollback_json BEFORE mutating the node.
func (m *RotationManager) Cutover(ctx context.Context, actor string, rotationID int64) (*Rotation, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return nil, fmt.Errorf("%w: actor is required", ErrInvalidConfig)
	}
	rot, release, err := m.acquireRotationAndNode(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	if rot.State != StateGated && rot.State != StateCuttingOver {
		return nil, fmt.Errorf("%w: Cutover requires state %q or %q, got %q", ErrInvalidTransition, StateGated, StateCuttingOver, rot.State)
	}

	var plan RotationPlan
	if err := decodeStrictJSON([]byte(rot.PlanJSON), &plan); err != nil {
		return nil, fmt.Errorf("decode plan_json: %w", err)
	}
	var rollback RollbackPlan
	if err := decodeStrictJSON([]byte(rot.RollbackJSON), &rollback); err != nil {
		return nil, fmt.Errorf("decode rollback_json: %w", err)
	}

	// Transition to cutting_over and persist before any external mutation.
	if rot.State != StateCuttingOver || rot.Error != "" {
		rot.State = StateCuttingOver
		if err := m.persistCutoverCheckpoint(ctx, rot, &plan, &rollback, ""); err != nil {
			return nil, fmt.Errorf("enter cutting_over: %w", err)
		}
	}

	if err := m.cutoverAllocateIPs(ctx, rot, &plan, &rollback); err != nil {
		return cloneRotation(rot), err
	}
	if err := m.cutoverUpdateDNS(ctx, rot, &plan, &rollback); err != nil {
		return cloneRotation(rot), err
	}
	if err := m.cutoverUpdateNodeIPs(ctx, rot, &plan, &rollback); err != nil {
		return cloneRotation(rot), err
	}
	if err := m.cutoverReconcileCluster(ctx, rot, &plan, &rollback); err != nil {
		return cloneRotation(rot), err
	}

	rot.State = StateVerifying
	if err := m.persistCutoverCheckpoint(ctx, rot, &plan, &rollback, ""); err != nil {
		return cloneRotation(rot), fmt.Errorf("persist verifying state: %w", err)
	}

	m.recordAudit(ctx, actor, "ip_rotation.cutover", rot.ID, map[string]any{
		"node_id":  rot.NodeID,
		"new_ipv4": rot.NewIPv4,
		"new_ipv6": rot.NewIPv6,
		"state":    rot.State,
	})
	return cloneRotation(rot), nil
}

func (m *RotationManager) persistCutoverCheckpoint(ctx context.Context, rot *Rotation, plan *RotationPlan, rollback *RollbackPlan, errMsg string) error {
	planBytes, err := json.Marshal(plan)
	if err != nil {
		return fmt.Errorf("marshal plan_json: %w", err)
	}
	rollbackBytes, err := json.Marshal(rollback)
	if err != nil {
		return fmt.Errorf("marshal rollback_json: %w", err)
	}
	rot.PlanJSON = string(planBytes)
	rot.RollbackJSON = string(rollbackBytes)
	rot.Error = errMsg
	rot.UpdatedAt = m.now().UTC()
	return m.store.UpdateRotation(ctx, rot)
}

func (m *RotationManager) cutoverAllocateIPs(ctx context.Context, rot *Rotation, plan *RotationPlan, rollback *RollbackPlan) error {
	if !plan.AllocateIPv4 && !plan.AllocateIPv6 {
		return nil
	}
	prov, err := m.resolveIPProvider(ctx, rot.ProviderID)
	if err != nil {
		_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, sanitizeString(err.Error()))
		return fmt.Errorf("cutover resolve provider: %w", err)
	}
	ipProv, ok := prov.(IPProvider)
	if !ok {
		msg := fmt.Sprintf("provider %q does not implement IPProvider", prov.Kind())
		_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, msg)
		return errors.New(msg)
	}

	if plan.AllocateIPv4 {
		if err := m.cutoverAllocateFamily(ctx, ipProv, prov.Kind(), rot, plan, rollback, FamilyIPv4); err != nil {
			return err
		}
	}
	if plan.AllocateIPv6 {
		if err := m.cutoverAllocateFamily(ctx, ipProv, prov.Kind(), rot, plan, rollback, FamilyIPv6); err != nil {
			return err
		}
	}
	return nil
}

func (m *RotationManager) cutoverAllocateFamily(
	ctx context.Context,
	ipProv IPProvider,
	provKind string,
	rot *Rotation,
	plan *RotationPlan,
	rollback *RollbackPlan,
	family string,
) error {
	var (
		newIPPtr      *string
		allocIDPtr    *string
		assignedPtr   *bool
		rollbackIDPtr *string
		nameSuffix    string
	)
	if family == FamilyIPv6 {
		newIPPtr = &rot.NewIPv6
		allocIDPtr = &plan.IPv6AllocatedID
		assignedPtr = &plan.IPv6Assigned
		rollbackIDPtr = &rollback.AllocatedIPv6ID
		nameSuffix = "v6"
	} else {
		newIPPtr = &rot.NewIPv4
		allocIDPtr = &plan.IPv4AllocatedID
		assignedPtr = &plan.IPv4Assigned
		rollbackIDPtr = &rollback.AllocatedIPv4ID
		nameSuffix = "v4"
	}

	if *allocIDPtr == "" {
		alloc, err := ipProv.AllocateIP(ctx, AllocateRequest{
			Family:     family,
			Name:       fmt.Sprintf("waygate-%s-%s", plan.NodeName, nameSuffix),
			ServerID:   plan.ServerID,
			Datacenter: plan.Datacenter,
			IPType:     plan.IPType,
		})
		if err != nil {
			_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, sanitizeString(err.Error()))
			return fmt.Errorf("cutover allocate %s: %w", family, err)
		}
		if _, err := ValidatePublicIPFamily(alloc.IP, family); err != nil {
			_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, err.Error())
			return fmt.Errorf("cutover allocated %s invalid: %w", family, err)
		}
		*newIPPtr = alloc.IP
		*allocIDPtr = alloc.ID
		*assignedPtr = alloc.Assigned
		*rollbackIDPtr = formatRollbackIPID(provKind, alloc.ID, alloc.IPType)
		if err := m.persistCutoverCheckpoint(ctx, rot, plan, rollback, ""); err != nil {
			return fmt.Errorf("persist %s allocation checkpoint: %w", family, err)
		}
	}

	if !*assignedPtr {
		if err := ipProv.AssignIP(ctx, AssignRequest{
			IPID:     *allocIDPtr,
			IP:       *newIPPtr,
			IPType:   plan.IPType,
			ServerID: plan.ServerID,
		}); err != nil {
			_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, sanitizeString(err.Error()))
			return fmt.Errorf("cutover assign %s: %w", family, err)
		}
		*assignedPtr = true
		if err := m.persistCutoverCheckpoint(ctx, rot, plan, rollback, ""); err != nil {
			return fmt.Errorf("persist %s assignment checkpoint: %w", family, err)
		}
	}
	return nil
}

func (m *RotationManager) cutoverUpdateDNS(ctx context.Context, rot *Rotation, plan *RotationPlan, rollback *RollbackPlan) error {
	if len(plan.DNSRecords) == 0 || plan.DNSUpdated {
		return nil
	}
	if plan.DNSUpdatedKeys == nil {
		plan.DNSUpdatedKeys = make(map[string]bool)
	}

	resolved := make(map[int64]DNSProvider)
	var defaultProv DNSProvider
	for _, dr := range plan.DNSRecords {
		effProvID := dr.DNSProviderID
		if effProvID == nil {
			effProvID = plan.DNSProviderID
		}
		dnsProv, err := m.resolveCachedDNSProvider(ctx, effProvID, &defaultProv, resolved)
		if err != nil {
			_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, sanitizeString(err.Error()))
			return fmt.Errorf("cutover resolve dns provider: %w", err)
		}
		if err := m.cutoverUpdateOneDNSRecord(ctx, dnsProv, effProvID, dr, rot, plan, rollback); err != nil {
			return err
		}
	}

	plan.DNSUpdated = true
	if err := m.persistCutoverCheckpoint(ctx, rot, plan, rollback, ""); err != nil {
		return fmt.Errorf("persist dns completion checkpoint: %w", err)
	}
	return nil
}

func (m *RotationManager) resolveCachedDNSProvider(
	ctx context.Context,
	provID *int64,
	defaultProv *DNSProvider,
	cache map[int64]DNSProvider,
) (DNSProvider, error) {
	if provID == nil {
		if *defaultProv != nil {
			return *defaultProv, nil
		}
		p, err := m.resolveDNSProvider(ctx, nil)
		if err != nil {
			return nil, err
		}
		*defaultProv = p
		return p, nil
	}
	if p, ok := cache[*provID]; ok {
		return p, nil
	}
	p, err := m.resolveDNSProvider(ctx, provID)
	if err != nil {
		return nil, err
	}
	cache[*provID] = p
	return p, nil
}

func (m *RotationManager) cutoverUpdateOneDNSRecord(
	ctx context.Context,
	dnsProv DNSProvider,
	effProvID *int64,
	dr DNSPlanRecord,
	rot *Rotation,
	plan *RotationPlan,
	rollback *RollbackPlan,
) error {
	recType := "A"
	targetIP := rot.NewIPv4
	if dr.Family == FamilyIPv6 {
		recType = "AAAA"
		targetIP = rot.NewIPv6
	}
	key := dnsRecordKey(dr.ZoneID, recType, dr.Name)
	if plan.DNSUpdatedKeys[key] {
		return nil
	}

	changes, err := dnsProv.UpdateRecords(ctx, DNSUpdateRequest{
		ZoneID: dr.ZoneID,
		Records: []DNSRecord{
			{
				Type:    recType,
				Name:    dr.Name,
				Content: targetIP,
				TTL:     dr.TTL,
				Proxied: dr.Proxied,
			},
		},
	})
	for i := range changes {
		if changes[i].DNSProviderID == nil {
			changes[i].DNSProviderID = copyInt64Ptr(effProvID)
		}
	}
	if len(changes) > 0 {
		rollback.DNSChanges = append(rollback.DNSChanges, changes...)
	}
	if err != nil {
		// Always persist any applied DNS rollback info immediately.
		_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, sanitizeString(err.Error()))
		return fmt.Errorf("cutover update dns %s %s: %w", recType, dr.Name, err)
	}
	plan.DNSUpdatedKeys[key] = true
	if err := m.persistCutoverCheckpoint(ctx, rot, plan, rollback, ""); err != nil {
		return fmt.Errorf("persist dns rollback checkpoint: %w", err)
	}
	return nil
}

func (m *RotationManager) cutoverUpdateNodeIPs(ctx context.Context, rot *Rotation, plan *RotationPlan, rollback *RollbackPlan) error {
	if plan.NodeUpdated {
		return nil
	}
	targetIPv4 := rot.OldIPv4
	if rot.NewIPv4 != "" {
		targetIPv4 = rot.NewIPv4
	}
	targetIPv6 := rot.OldIPv6
	if rot.NewIPv6 != "" {
		targetIPv6 = rot.NewIPv6
	}
	if err := m.nodes.UpdateNodeIPs(ctx, rot.NodeID, targetIPv4, targetIPv6); err != nil {
		_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, sanitizeString(err.Error()))
		return fmt.Errorf("cutover update node ips: %w", err)
	}
	plan.NodeUpdated = true
	if err := m.persistCutoverCheckpoint(ctx, rot, plan, rollback, ""); err != nil {
		return fmt.Errorf("persist node update checkpoint: %w", err)
	}
	return nil
}

func (m *RotationManager) cutoverReconcileCluster(ctx context.Context, rot *Rotation, plan *RotationPlan, rollback *RollbackPlan) error {
	if plan.ClusterReconciled {
		return nil
	}
	if err := m.reconciler.ReconcileCluster(ctx); err != nil {
		_ = m.persistCutoverCheckpoint(ctx, rot, plan, rollback, sanitizeString(err.Error()))
		return fmt.Errorf("cutover reconcile cluster: %w", err)
	}
	plan.ClusterReconciled = true
	return nil
}

// Verify probes the rotated IP(s) via Prober.
// If all probes pass, transitions verifying -> completed.
// If any probe fails, records error and transitions to failed (and triggers
// automatic Rollback when plan.AutoRollback is enabled).
func (m *RotationManager) Verify(ctx context.Context, actor string, rotationID int64) (*VerifyResult, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return nil, fmt.Errorf("%w: actor is required", ErrInvalidConfig)
	}
	rot, release, err := m.acquireRotationAndNode(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	if rot.State != StateVerifying {
		return nil, fmt.Errorf("%w: Verify requires state %q, got %q", ErrInvalidTransition, StateVerifying, rot.State)
	}

	var plan RotationPlan
	if err := decodeStrictJSON([]byte(rot.PlanJSON), &plan); err != nil {
		return nil, fmt.Errorf("decode plan_json: %w", err)
	}

	results, failDetails := m.runVerifyProbes(ctx, rot, &plan)
	if len(results) == 0 {
		return nil, fmt.Errorf("%w: no target IPs recorded for verification", ErrVerifyFailed)
	}

	if len(failDetails) == 0 {
		return m.completeVerification(ctx, actor, rot, results)
	}
	return m.handleVerifyFailure(ctx, actor, rot, &plan, results, failDetails)
}

func (m *RotationManager) runVerifyProbes(ctx context.Context, rot *Rotation, plan *RotationPlan) ([]CheckResult, []string) {
	var (
		results     []CheckResult
		failDetails []string
	)
	probeOne := func(ip, family string) {
		res := m.prober.Probe(ctx, ProbeTarget{
			NodeID:   rot.NodeID,
			NodeName: plan.NodeName,
			IP:       ip,
			Family:   family,
			Port:     plan.ProbePort,
			SNI:      plan.ProbeSNI,
		})
		results = append(results, res)
		if !res.OK {
			failDetails = append(failDetails, fmt.Sprintf("%s (%s): %s", ip, family, res.Detail))
		}
	}
	if rot.NewIPv4 != "" {
		probeOne(rot.NewIPv4, FamilyIPv4)
	}
	if rot.NewIPv6 != "" {
		probeOne(rot.NewIPv6, FamilyIPv6)
	}
	return results, failDetails
}

func (m *RotationManager) completeVerification(ctx context.Context, actor string, rot *Rotation, results []CheckResult) (*VerifyResult, error) {
	rot.UpdatedAt = m.now().UTC()
	rot.State = StateCompleted
	rot.Error = ""
	if err := m.store.UpdateRotation(ctx, rot); err != nil {
		return nil, fmt.Errorf("persist completed state: %w", err)
	}
	m.clearActiveNode(rot.NodeID, rot.ID)
	m.recordAudit(ctx, actor, "ip_rotation.completed", rot.ID, map[string]any{
		"node_id":  rot.NodeID,
		"new_ipv4": rot.NewIPv4,
		"new_ipv6": rot.NewIPv6,
	})
	return &VerifyResult{Rotation: cloneRotation(rot), OK: true, Checks: results}, nil
}

func (m *RotationManager) handleVerifyFailure(
	ctx context.Context,
	actor string,
	rot *Rotation,
	plan *RotationPlan,
	results []CheckResult,
	failDetails []string,
) (*VerifyResult, error) {
	verifyErrMsg := strings.Join(failDetails, "; ")
	rot.UpdatedAt = m.now().UTC()
	rot.State = StateFailed
	rot.Error = verifyErrMsg
	if err := m.store.UpdateRotation(ctx, rot); err != nil {
		return &VerifyResult{Rotation: cloneRotation(rot), OK: false, Checks: results}, fmt.Errorf("persist failed state: %w", err)
	}
	m.recordAudit(ctx, actor, "ip_rotation.verify_failed", rot.ID, map[string]any{
		"node_id":       rot.NodeID,
		"error":         verifyErrMsg,
		"auto_rollback": plan.AutoRollback,
	})

	if plan.AutoRollback {
		// Execute rollback while still holding both the rotation and node locks
		// so no concurrent Plan/Cutover can slip in between Verify failure and rollback.
		rolledRot, rbErr := m.rollbackLocked(ctx, actor, rot)
		if rbErr != nil {
			return &VerifyResult{
				Rotation:   rolledRot,
				OK:         false,
				Checks:     results,
				RolledBack: false,
			}, fmt.Errorf("%w: %s (auto-rollback failed: %w)", ErrVerifyFailed, verifyErrMsg, rbErr)
		}
		return &VerifyResult{
			Rotation:   rolledRot,
			OK:         false,
			Checks:     results,
			RolledBack: true,
		}, fmt.Errorf("%w: %s (auto-rolled back)", ErrVerifyFailed, verifyErrMsg)
	}

	m.clearActiveNode(rot.NodeID, rot.ID)
	return &VerifyResult{Rotation: cloneRotation(rot), OK: false, Checks: results}, fmt.Errorf("%w: %s", ErrVerifyFailed, verifyErrMsg)
}

// Rollback reverts an interrupted or failed rotation back to its prior node IPs
// and prior DNS records stored in rollback_json, reconciles the cluster, and
// transitions to rolled_back. Resumable from cutting_over, verifying, failed,
// or rolling_back.
func (m *RotationManager) Rollback(ctx context.Context, actor string, rotationID int64) (*Rotation, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return nil, fmt.Errorf("%w: actor is required", ErrInvalidConfig)
	}
	rot, release, err := m.acquireRotationAndNode(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	return m.rollbackLocked(ctx, actor, rot)
}

func (m *RotationManager) rollbackLocked(ctx context.Context, actor string, rot *Rotation) (*Rotation, error) {
	switch rot.State {
	case StateCuttingOver, StateVerifying, StateFailed, StateRollingBack:
		// Allowed rollback source states.
	default:
		return nil, fmt.Errorf("%w: Rollback not allowed from state %q", ErrInvalidTransition, rot.State)
	}

	var rollback RollbackPlan
	if err := decodeStrictJSON([]byte(rot.RollbackJSON), &rollback); err != nil {
		return nil, fmt.Errorf("decode rollback_json: %w", err)
	}

	if rot.State != StateRollingBack || rot.Error != "" {
		rot.State = StateRollingBack
		if err := m.persistRollbackCheckpoint(ctx, rot, &rollback, ""); err != nil {
			return nil, fmt.Errorf("enter rolling_back: %w", err)
		}
	}
	m.setActiveNode(rot.NodeID, rot.ID)

	if err := m.rollbackRestoreNodeIPs(ctx, rot, &rollback); err != nil {
		return cloneRotation(rot), err
	}
	if err := m.rollbackRestoreDNS(ctx, rot, &rollback); err != nil {
		return cloneRotation(rot), err
	}
	if err := m.rollbackReconcileCluster(ctx, rot, &rollback); err != nil {
		return cloneRotation(rot), err
	}
	if err := m.rollbackReleaseAllocatedIPs(ctx, rot, &rollback); err != nil {
		return cloneRotation(rot), err
	}

	rot.State = StateRolledBack
	if err := m.persistRollbackCheckpoint(ctx, rot, &rollback, ""); err != nil {
		return cloneRotation(rot), fmt.Errorf("persist rolled_back state: %w", err)
	}
	m.clearActiveNode(rot.NodeID, rot.ID)

	m.recordAudit(ctx, actor, "ip_rotation.rolled_back", rot.ID, map[string]any{
		"node_id":  rot.NodeID,
		"old_ipv4": rollback.OldIPv4,
		"old_ipv6": rollback.OldIPv6,
		"state":    rot.State,
	})
	return cloneRotation(rot), nil
}

func (m *RotationManager) persistRollbackCheckpoint(ctx context.Context, rot *Rotation, rollback *RollbackPlan, errMsg string) error {
	rollbackBytes, err := json.Marshal(rollback)
	if err != nil {
		return fmt.Errorf("marshal rollback_json: %w", err)
	}
	rot.RollbackJSON = string(rollbackBytes)
	rot.Error = errMsg
	rot.UpdatedAt = m.now().UTC()
	return m.store.UpdateRotation(ctx, rot)
}

func (m *RotationManager) rollbackRestoreNodeIPs(ctx context.Context, rot *Rotation, rollback *RollbackPlan) error {
	if rollback.NodeRestored {
		return nil
	}
	if err := m.nodes.UpdateNodeIPs(ctx, rot.NodeID, rollback.OldIPv4, rollback.OldIPv6); err != nil {
		_ = m.persistRollbackCheckpoint(ctx, rot, rollback, sanitizeString(err.Error()))
		return fmt.Errorf("rollback restore node ips: %w", err)
	}
	rollback.NodeRestored = true
	if err := m.persistRollbackCheckpoint(ctx, rot, rollback, ""); err != nil {
		return fmt.Errorf("persist node restore checkpoint: %w", err)
	}
	return nil
}

func (m *RotationManager) rollbackRestoreDNS(ctx context.Context, rot *Rotation, rollback *RollbackPlan) error {
	if len(rollback.DNSChanges) == 0 || rollback.DNSRestored {
		return nil
	}
	if rollback.DNSRestoredKeys == nil {
		rollback.DNSRestoredKeys = make(map[string]bool)
	}

	resolved := make(map[int64]DNSProvider)
	var defaultProv DNSProvider

	// Iterate in reverse order to cleanly unwind mutations.
	for i := len(rollback.DNSChanges) - 1; i >= 0; i-- {
		ch := rollback.DNSChanges[i]
		key := dnsRecordKey(ch.ZoneID, ch.Type, ch.Name)
		if rollback.DNSRestoredKeys[key] {
			continue
		}
		effProvID := ch.DNSProviderID
		if effProvID == nil {
			effProvID = rollback.DNSProviderID
		}
		dnsProv, err := m.resolveCachedDNSProvider(ctx, effProvID, &defaultProv, resolved)
		if err != nil {
			_ = m.persistRollbackCheckpoint(ctx, rot, rollback, sanitizeString(err.Error()))
			return fmt.Errorf("rollback resolve dns provider: %w", err)
		}
		if _, err := dnsProv.UpdateRecords(ctx, DNSUpdateRequest{
			ZoneID:  ch.ZoneID,
			Records: []DNSRecord{buildDNSRestoreRecord(ch)},
		}); err != nil {
			_ = m.persistRollbackCheckpoint(ctx, rot, rollback, sanitizeString(err.Error()))
			return fmt.Errorf("rollback restore dns %s %s: %w", ch.Type, ch.Name, err)
		}
		rollback.DNSRestoredKeys[key] = true
		if err := m.persistRollbackCheckpoint(ctx, rot, rollback, ""); err != nil {
			return fmt.Errorf("persist dns restore checkpoint: %w", err)
		}
	}

	rollback.DNSRestored = true
	if err := m.persistRollbackCheckpoint(ctx, rot, rollback, ""); err != nil {
		return fmt.Errorf("persist dns restore completion checkpoint: %w", err)
	}
	return nil
}

func buildDNSRestoreRecord(ch DNSRecordChange) DNSRecord {
	if ch.Created {
		return DNSRecord{
			Type:   ch.Type,
			Name:   ch.Name,
			Delete: true,
		}
	}
	prevProxied := ch.PreviousProxied
	return DNSRecord{
		Type:    ch.Type,
		Name:    ch.Name,
		Content: ch.PreviousContent,
		TTL:     ch.PreviousTTL,
		Proxied: &prevProxied,
	}
}

func (m *RotationManager) rollbackReconcileCluster(ctx context.Context, rot *Rotation, rollback *RollbackPlan) error {
	if rollback.ClusterReconciled {
		return nil
	}
	if err := m.reconciler.ReconcileCluster(ctx); err != nil {
		_ = m.persistRollbackCheckpoint(ctx, rot, rollback, sanitizeString(err.Error()))
		return fmt.Errorf("rollback reconcile cluster: %w", err)
	}
	rollback.ClusterReconciled = true
	if err := m.persistRollbackCheckpoint(ctx, rot, rollback, ""); err != nil {
		return fmt.Errorf("persist rollback reconcile checkpoint: %w", err)
	}
	return nil
}

func (m *RotationManager) rollbackReleaseAllocatedIPs(ctx context.Context, rot *Rotation, rollback *RollbackPlan) error {
	if (rollback.AllocatedIPv4ID == "" && rollback.AllocatedIPv6ID == "") || rollback.AllocatedIPsReleased {
		return nil
	}
	prov, err := m.resolveIPProvider(ctx, rot.ProviderID)
	if err != nil {
		_ = m.persistRollbackCheckpoint(ctx, rot, rollback, sanitizeString(err.Error()))
		return fmt.Errorf("rollback resolve ip provider: %w", err)
	}
	if ipProv, ok := prov.(IPProvider); ok {
		if rollback.ReleasedIPIDs == nil {
			rollback.ReleasedIPIDs = make(map[string]bool)
		}
		for _, allocID := range []string{rollback.AllocatedIPv4ID, rollback.AllocatedIPv6ID} {
			if allocID == "" || rollback.ReleasedIPIDs[allocID] {
				continue
			}
			if err := ipProv.ReleaseIP(ctx, allocID); err != nil && !errors.Is(err, ErrNotFound) {
				_ = m.persistRollbackCheckpoint(ctx, rot, rollback, sanitizeString(err.Error()))
				return fmt.Errorf("rollback release ip %s: %w", allocID, err)
			}
			rollback.ReleasedIPIDs[allocID] = true
			if err := m.persistRollbackCheckpoint(ctx, rot, rollback, ""); err != nil {
				return fmt.Errorf("persist release ip checkpoint: %w", err)
			}
		}
	}
	rollback.AllocatedIPsReleased = true
	return nil
}

func buildPlannedSteps(providerKind string, allocV4, allocV6, hasDNS bool, newV4, newV6 string) []string {
	var steps []string
	steps = append(steps, "validate target IPs and provider readiness")
	if allocV4 {
		steps = append(steps, fmt.Sprintf("allocate and assign new IPv4 via %s", providerKind))
	}
	if allocV6 {
		steps = append(steps, fmt.Sprintf("allocate and assign new IPv6 via %s", providerKind))
	}
	if hasDNS {
		steps = append(steps, "update DNS records and snapshot prior records for rollback")
	}
	if newV4 != "" || allocV4 || newV6 != "" || allocV6 {
		steps = append(steps, "update node public IP addresses in control plane store")
	}
	steps = append(steps, "reconcile cluster Xray configurations")
	steps = append(steps, "verify reachability of new IP(s) via TCP/TLS probe")
	return steps
}

func summarizeFailedGateChecks(checks []GateCheck) string {
	var failed []string
	for _, c := range checks {
		if !c.OK {
			failed = append(failed, fmt.Sprintf("%s: %s", c.Name, c.Detail))
		}
	}
	return strings.Join(failed, "; ")
}

func formatRollbackIPID(providerKind, ipID, ipType string) string {
	if providerKind == ProviderKindHetzner && ipType != "" && !strings.Contains(ipID, ":") {
		return ipType + ":" + ipID
	}
	return ipID
}

func dnsRecordKey(zoneID, recType, name string) string {
	return zoneID + "|" + recType + "|" + name
}

func copyInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneRotation(r *Rotation) *Rotation {
	if r == nil {
		return nil
	}
	cp := *r
	cp.ProviderID = copyInt64Ptr(r.ProviderID)
	return &cp
}
