package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// NodeTrafficMode identifies how a node's traffic counters are reconciled in ApplyNodeTrafficBatch.
type NodeTrafficMode string

const (
	// NodeTrafficModeCumulative reconciles raw cumulative Xray counters against node_traffic_baselines.
	NodeTrafficModeCumulative NodeTrafficMode = "cumulative"
	// NodeTrafficModeLegacy applies already-computed incremental deltas from a legacy agent.
	NodeTrafficModeLegacy NodeTrafficMode = "legacy"
)

const (
	subStatusActive   = "active"
	subStatusDisabled = "disabled"
	subStatusExpired  = "expired"
	subStatusLimited  = "limited"
)

// NodeTrafficState stores per-node cumulative traffic epoch metadata in node_traffic_state.
type NodeTrafficState struct {
	NodeID            int64
	InstanceID        string
	NeedsBaselineSeed bool
	UpdatedAt         time.Time
}

// NodeTrafficBaseline stores the last committed cumulative Xray counters for one raw
// xray_email (including any #cN chain suffix) on a node.
type NodeTrafficBaseline struct {
	NodeID        int64
	XrayEmail     string
	UplinkBytes   int64
	DownlinkBytes int64
	UpdatedAt     time.Time
}

// TrafficCounterEntry holds a single per-email uplink/downlink byte pair
// (either raw cumulative Xray totals or legacy incremental deltas).
type TrafficCounterEntry struct {
	Email         string
	UplinkBytes   int64
	DownlinkBytes int64
}

// NodeTrafficReconcileResult captures the pure delta calculation and minimal baseline
// mutations produced by ReconcileNodeCumulativeCounters.
type NodeTrafficReconcileResult struct {
	Deltas           []TrafficCounterEntry
	NextState        NodeTrafficState
	StateChanged     bool
	ResetBaselines   bool
	ChangedBaselines []NodeTrafficBaseline
}

// NodeTrafficBatchEntry carries one node's traffic payload for ApplyNodeTrafficBatch.
type NodeTrafficBatchEntry struct {
	NodeID               int64
	Mode                 NodeTrafficMode
	InstanceID           string
	Counters             []TrafficCounterEntry
	MarkBaselineSeedNeed bool
}

// ApplyNodeTrafficBatchOptions configures email normalization and timestamps for ApplyNodeTrafficBatch.
type ApplyNodeTrafficBatchOptions struct {
	Now time.Time
	// ResolveSubscriptionEmail maps a raw Xray email (e.g. "alice/main#c2") to its
	// subscriptions.xray_email ("alice/main"), returning ok=false to ignore protected
	// transit accounts or malformed entries. When nil, trimmed raw emails are used.
	ResolveSubscriptionEmail func(rawEmail string) (subEmail string, ok bool)
	// LegacyDeltas allows callers to pass node-agnostic incremental deltas into the
	// same atomic transaction alongside per-node entries.
	LegacyDeltas []TrafficCounterEntry
}

// ApplyNodeTrafficBatchResult summarizes what ApplyNodeTrafficBatch committed.
type ApplyNodeTrafficBatchResult struct {
	ActiveStatusChanged bool
	DeactivatedTokens   []string
	DeactivatedEmails   []string
	AppliedNodes        int
	SkippedMissingNodes int
}

type trafficPair struct {
	up   int64
	down int64
}

// ReconcileNodeCumulativeCounters computes incremental per-email deltas and minimal
// PostgreSQL baseline mutations from raw cumulative Xray counters without mutating inputs.
// When emailFilter is non-nil, entries where emailFilter(trimmedEmail) is false are ignored.
func ReconcileNodeCumulativeCounters(
	nodeID int64,
	state NodeTrafficState,
	hasState bool,
	baselines map[string]NodeTrafficBaseline,
	instanceID string,
	totals []TrafficCounterEntry,
	now time.Time,
	emailFilter func(rawEmail string) bool,
) NodeTrafficReconcileResult {
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}

	curID := strings.TrimSpace(instanceID)
	prevID := strings.TrimSpace(state.InstanceID)
	curByEmail, emails := normalizeCumulativeCounters(totals, emailFilter)

	if hasState && state.NeedsBaselineSeed {
		return reconcileBaselineSeed(nodeID, prevID, curID, len(baselines) > 0, curByEmail, emails, now)
	}
	if prevID != "" && curID != "" && curID != prevID {
		return reconcileNewInstanceEpoch(nodeID, curID, curByEmail, emails, now)
	}
	return reconcileSameEpoch(nodeID, state, hasState, baselines, prevID, curID, curByEmail, emails, now)
}

func normalizeCumulativeCounters(
	totals []TrafficCounterEntry,
	emailFilter func(rawEmail string) bool,
) (map[string]trafficPair, []string) {
	if len(totals) == 0 {
		return nil, nil
	}
	curByEmail := make(map[string]trafficPair, len(totals))
	for _, entry := range totals {
		email := strings.TrimSpace(entry.Email)
		if email == "" {
			continue
		}
		if emailFilter != nil && !emailFilter(email) {
			continue
		}
		up := max(entry.UplinkBytes, 0)
		down := max(entry.DownlinkBytes, 0)
		pair := curByEmail[email]
		pair.up = saturatingAddInt64(pair.up, up)
		pair.down = saturatingAddInt64(pair.down, down)
		curByEmail[email] = pair
	}
	if len(curByEmail) == 0 {
		return nil, nil
	}
	emails := make([]string, 0, len(curByEmail))
	for email := range curByEmail {
		emails = append(emails, email)
	}
	sort.Strings(emails)
	return curByEmail, emails
}

func reconcileBaselineSeed(
	nodeID int64,
	prevID, curID string,
	hadBaselines bool,
	curByEmail map[string]trafficPair,
	emails []string,
	now time.Time,
) NodeTrafficReconcileResult {
	nextID := curID
	if nextID == "" {
		nextID = prevID
	}
	changed := make([]NodeTrafficBaseline, 0, len(emails))
	for _, email := range emails {
		cur := curByEmail[email]
		if cur.up == 0 && cur.down == 0 {
			continue
		}
		changed = append(changed, NodeTrafficBaseline{
			NodeID:        nodeID,
			XrayEmail:     email,
			UplinkBytes:   cur.up,
			DownlinkBytes: cur.down,
			UpdatedAt:     now,
		})
	}
	return NodeTrafficReconcileResult{
		NextState: NodeTrafficState{
			NodeID:            nodeID,
			InstanceID:        nextID,
			NeedsBaselineSeed: false,
			UpdatedAt:         now,
		},
		StateChanged:     true,
		ResetBaselines:   hadBaselines,
		ChangedBaselines: changed,
	}
}

func reconcileNewInstanceEpoch(
	nodeID int64,
	curID string,
	curByEmail map[string]trafficPair,
	emails []string,
	now time.Time,
) NodeTrafficReconcileResult {
	deltas := make([]TrafficCounterEntry, 0, len(emails))
	changed := make([]NodeTrafficBaseline, 0, len(emails))
	for _, email := range emails {
		cur := curByEmail[email]
		if cur.up == 0 && cur.down == 0 {
			continue
		}
		deltas = append(deltas, TrafficCounterEntry{
			Email:         email,
			UplinkBytes:   cur.up,
			DownlinkBytes: cur.down,
		})
		changed = append(changed, NodeTrafficBaseline{
			NodeID:        nodeID,
			XrayEmail:     email,
			UplinkBytes:   cur.up,
			DownlinkBytes: cur.down,
			UpdatedAt:     now,
		})
	}
	return NodeTrafficReconcileResult{
		Deltas: deltas,
		NextState: NodeTrafficState{
			NodeID:            nodeID,
			InstanceID:        curID,
			NeedsBaselineSeed: false,
			UpdatedAt:         now,
		},
		StateChanged:     true,
		ResetBaselines:   true,
		ChangedBaselines: changed,
	}
}

func reconcileSameEpoch(
	nodeID int64,
	state NodeTrafficState,
	hasState bool,
	baselines map[string]NodeTrafficBaseline,
	prevID, curID string,
	curByEmail map[string]trafficPair,
	emails []string,
	now time.Time,
) NodeTrafficReconcileResult {
	nextID := prevID
	if curID != "" {
		nextID = curID
	}
	stateChanged := !hasState || nextID != prevID || state.NeedsBaselineSeed

	deltas := make([]TrafficCounterEntry, 0, len(emails))
	changed := make([]NodeTrafficBaseline, 0, len(emails))
	for _, email := range emails {
		cur := curByEmail[email]
		prev, existed := baselines[email]

		dUp := computeDirectionDelta(cur.up, prev.UplinkBytes)
		dDown := computeDirectionDelta(cur.down, prev.DownlinkBytes)
		if dUp > 0 || dDown > 0 {
			deltas = append(deltas, TrafficCounterEntry{
				Email:         email,
				UplinkBytes:   dUp,
				DownlinkBytes: dDown,
			})
		}

		if shouldPersistBaselineRow(existed, prev, cur) {
			changed = append(changed, NodeTrafficBaseline{
				NodeID:        nodeID,
				XrayEmail:     email,
				UplinkBytes:   cur.up,
				DownlinkBytes: cur.down,
				UpdatedAt:     now,
			})
		}
	}

	return NodeTrafficReconcileResult{
		Deltas: deltas,
		NextState: NodeTrafficState{
			NodeID:            nodeID,
			InstanceID:        nextID,
			NeedsBaselineSeed: false,
			UpdatedAt:         now,
		},
		StateChanged:     stateChanged,
		ResetBaselines:   false,
		ChangedBaselines: changed,
	}
}

func computeDirectionDelta(cur, prev int64) int64 {
	if cur >= prev {
		return cur - prev
	}
	return cur
}

func shouldPersistBaselineRow(existed bool, prev NodeTrafficBaseline, cur trafficPair) bool {
	if !existed {
		return cur.up > 0 || cur.down > 0
	}
	return cur.up != prev.UplinkBytes || cur.down != prev.DownlinkBytes
}

// GetNodeTrafficState fetches the persisted cumulative traffic epoch metadata for nodeID.
func (s *Store) GetNodeTrafficState(ctx context.Context, nodeID int64) (NodeTrafficState, bool, error) {
	if nodeID <= 0 {
		return NodeTrafficState{}, false, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	return queryNodeTrafficState(ctx, s.pool, nodeID)
}

// ListNodeTrafficBaselines fetches all stored cumulative baseline rows for nodeID
// ordered by xray_email ASC.
func (s *Store) ListNodeTrafficBaselines(ctx context.Context, nodeID int64) ([]NodeTrafficBaseline, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	return queryNodeTrafficBaselinesSlice(ctx, s.pool, nodeID)
}

// LoadNodeTrafficBaselineState loads a node's traffic epoch state and all per-email
// baselines from a single consistent read-only REPEATABLE READ snapshot.
func (s *Store) LoadNodeTrafficBaselineState(
	ctx context.Context,
	nodeID int64,
) (NodeTrafficState, bool, map[string]NodeTrafficBaseline, error) {
	if nodeID <= 0 {
		return NodeTrafficState{}, false, nil, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
		IsoLevel:   pgx.RepeatableRead,
	})
	if err != nil {
		return NodeTrafficState{}, false, nil, mapDBError("store: begin ro traffic baseline snapshot", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	state, hasState, err := queryNodeTrafficState(ctx, tx, nodeID)
	if err != nil {
		return NodeTrafficState{}, false, nil, err
	}
	baselines, err := queryNodeTrafficBaselinesMap(ctx, tx, nodeID)
	if err != nil {
		return NodeTrafficState{}, false, nil, err
	}
	return state, hasState, baselines, nil
}

// ApplyNodeTrafficBatch atomically reconciles cumulative node baselines (and legacy deltas),
// executes scheduled UTC subscription quota resets, increments subscriptions.traffic_used_bytes,
// and applies automatic quota/expiry status transitions in one PostgreSQL transaction.
// Concurrently deleted nodes are skipped cleanly without rolling back other nodes in the batch.
func (s *Store) ApplyNodeTrafficBatch(
	ctx context.Context,
	entries []NodeTrafficBatchEntry,
	opts ApplyNodeTrafficBatchOptions,
) (ApplyNodeTrafficBatchResult, error) {
	now := opts.Now
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	resolveEmail := opts.ResolveSubscriptionEmail
	if resolveEmail == nil {
		resolveEmail = defaultResolveSubscriptionEmail
	}
	emailFilter := func(raw string) bool {
		_, ok := resolveEmail(raw)
		return ok
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ApplyNodeTrafficBatchResult{}, mapDBError("store: begin apply node traffic batch", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	// Lock only target nodes in deterministic ascending node_id order instead of a
	// schema-wide advisory lock, preventing cross-node serialization and lock-order deadlocks.
	sortedEntries := slices.Clone(entries)
	slices.SortStableFunc(sortedEntries, func(a, b NodeTrafficBatchEntry) int {
		return cmp.Compare(a.NodeID, b.NodeID)
	})

	nodeIDs := collectUniquePositiveNodeIDs(sortedEntries)
	existingNodes, err := lockNodesExistBatchTx(ctx, tx, nodeIDs)
	if err != nil {
		return ApplyNodeTrafficBatchResult{}, err
	}

	stateByNode, baselinesByNode, err := loadNodeTrafficBatchStateTx(ctx, tx, sortedEntries, existingNodes)
	if err != nil {
		return ApplyNodeTrafficBatchResult{}, err
	}

	var (
		res       ApplyNodeTrafficBatchResult
		acc       = newTrafficBatchAccumulator(stateByNode, baselinesByNode)
		deltaByEm = make(map[string]int64)
	)
	for _, entry := range sortedEntries {
		if err := applySingleNodeTrafficBuffered(entry, existingNodes, now, resolveEmail, emailFilter, acc, deltaByEm, &res); err != nil {
			return ApplyNodeTrafficBatchResult{}, err
		}
	}
	if err := acc.flushTx(ctx, tx); err != nil {
		return ApplyNodeTrafficBatchResult{}, err
	}
	accumulateResolvedDeltas(opts.LegacyDeltas, resolveEmail, deltaByEm)

	statusChanged, deactivatedTokens, deactivatedEmails, err := applySubscriptionQuotasTx(ctx, tx, deltaByEm, now)
	if err != nil {
		return ApplyNodeTrafficBatchResult{}, err
	}
	res.ActiveStatusChanged = statusChanged
	res.DeactivatedTokens = deactivatedTokens
	res.DeactivatedEmails = deactivatedEmails

	if err := tx.Commit(ctx); err != nil {
		return ApplyNodeTrafficBatchResult{}, mapDBError("store: commit apply node traffic batch", err)
	}
	committed = true
	return res, nil
}

type trafficBatchAccumulator struct {
	stateByNode     map[int64]NodeTrafficState
	hasStateByNode  map[int64]bool
	baselinesByNode map[int64]map[string]NodeTrafficBaseline
	resetNodeIDs    map[int64]struct{}
	upsertStates    map[int64]NodeTrafficState
	upsertBaselines map[baselineKey]NodeTrafficBaseline
}

type baselineKey struct {
	nodeID int64
	email  string
}

func newTrafficBatchAccumulator(
	stateByNode map[int64]NodeTrafficState,
	baselinesByNode map[int64]map[string]NodeTrafficBaseline,
) *trafficBatchAccumulator {
	hasState := make(map[int64]bool, len(stateByNode))
	for id := range stateByNode {
		hasState[id] = true
	}
	return &trafficBatchAccumulator{
		stateByNode:     stateByNode,
		hasStateByNode:  hasState,
		baselinesByNode: baselinesByNode,
		resetNodeIDs:    make(map[int64]struct{}),
		upsertStates:    make(map[int64]NodeTrafficState),
		upsertBaselines: make(map[baselineKey]NodeTrafficBaseline),
	}
}

func (a *trafficBatchAccumulator) flushTx(ctx context.Context, tx pgx.Tx) error {
	if len(a.resetNodeIDs) > 0 {
		ids := make([]int64, 0, len(a.resetNodeIDs))
		for id := range a.resetNodeIDs {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		if _, err := tx.Exec(ctx, `DELETE FROM node_traffic_baselines WHERE node_id = ANY($1::bigint[])`, ids); err != nil {
			return mapDBError("store: reset node traffic baselines", err)
		}
	}
	if len(a.upsertStates) > 0 {
		if err := bulkUpsertNodeTrafficStatesTx(ctx, tx, a.upsertStates); err != nil {
			return err
		}
	}
	if len(a.upsertBaselines) > 0 {
		if err := bulkUpsertNodeTrafficBaselinesTx(ctx, tx, a.upsertBaselines); err != nil {
			return err
		}
	}
	return nil
}

func collectUniquePositiveNodeIDs(sortedEntries []NodeTrafficBatchEntry) []int64 {
	var ids []int64
	for _, entry := range sortedEntries {
		if entry.NodeID <= 0 {
			continue
		}
		if len(ids) == 0 || ids[len(ids)-1] != entry.NodeID {
			ids = append(ids, entry.NodeID)
		}
	}
	return ids
}

func loadNodeTrafficBatchStateTx(
	ctx context.Context,
	tx pgx.Tx,
	sortedEntries []NodeTrafficBatchEntry,
	existingNodes map[int64]bool,
) (map[int64]NodeTrafficState, map[int64]map[string]NodeTrafficBaseline, error) {
	var (
		stateIDs    []int64
		baselineIDs []int64
		seenState   = make(map[int64]struct{})
		seenBase    = make(map[int64]struct{})
	)
	for _, e := range sortedEntries {
		if e.NodeID <= 0 || !existingNodes[e.NodeID] {
			continue
		}
		if e.Mode == NodeTrafficModeCumulative {
			if _, ok := seenState[e.NodeID]; !ok {
				seenState[e.NodeID] = struct{}{}
				stateIDs = append(stateIDs, e.NodeID)
			}
			if _, ok := seenBase[e.NodeID]; !ok {
				seenBase[e.NodeID] = struct{}{}
				baselineIDs = append(baselineIDs, e.NodeID)
			}
		} else if e.MarkBaselineSeedNeed {
			if _, ok := seenState[e.NodeID]; !ok {
				seenState[e.NodeID] = struct{}{}
				stateIDs = append(stateIDs, e.NodeID)
			}
		}
	}
	states, err := queryNodeTrafficStatesBatch(ctx, tx, stateIDs)
	if err != nil {
		return nil, nil, err
	}
	baselines, err := queryNodeTrafficBaselinesBatch(ctx, tx, baselineIDs)
	if err != nil {
		return nil, nil, err
	}
	return states, baselines, nil
}

func applySingleNodeTrafficBuffered(
	entry NodeTrafficBatchEntry,
	existingNodes map[int64]bool,
	now time.Time,
	resolveEmail func(string) (string, bool),
	emailFilter func(string) bool,
	acc *trafficBatchAccumulator,
	deltaByEmail map[string]int64,
	res *ApplyNodeTrafficBatchResult,
) error {
	if entry.NodeID <= 0 {
		return nil
	}
	if !existingNodes[entry.NodeID] {
		res.SkippedMissingNodes++
		return nil
	}
	switch entry.Mode {
	case NodeTrafficModeCumulative:
		applyCumulativeNodeBuffered(entry, now, resolveEmail, emailFilter, acc, deltaByEmail)
		res.AppliedNodes++
	case NodeTrafficModeLegacy, "":
		applyLegacyNodeBuffered(entry, now, resolveEmail, acc, deltaByEmail)
		res.AppliedNodes++
	default:
		return fmt.Errorf("%w: unsupported node traffic mode %q", ErrInvalidInput, entry.Mode)
	}
	return nil
}

func applyCumulativeNodeBuffered(
	entry NodeTrafficBatchEntry,
	now time.Time,
	resolveEmail func(string) (string, bool),
	emailFilter func(string) bool,
	acc *trafficBatchAccumulator,
	deltaByEmail map[string]int64,
) {
	state, hasState := acc.stateByNode[entry.NodeID]
	if !hasState {
		state = NodeTrafficState{NodeID: entry.NodeID}
	}
	baselines := acc.baselinesByNode[entry.NodeID]

	rec := ReconcileNodeCumulativeCounters(
		entry.NodeID,
		state,
		acc.hasStateByNode[entry.NodeID],
		baselines,
		entry.InstanceID,
		entry.Counters,
		now,
		emailFilter,
	)
	if rec.ResetBaselines {
		acc.resetNodeIDs[entry.NodeID] = struct{}{}
		baselines = make(map[string]NodeTrafficBaseline, len(rec.ChangedBaselines))
		acc.baselinesByNode[entry.NodeID] = baselines
		// Clear any previously buffered baseline upserts for this node so the reset DELETE wins cleanly.
		for k := range acc.upsertBaselines {
			if k.nodeID == entry.NodeID {
				delete(acc.upsertBaselines, k)
			}
		}
	}
	if baselines == nil && len(rec.ChangedBaselines) > 0 {
		baselines = make(map[string]NodeTrafficBaseline, len(rec.ChangedBaselines))
		acc.baselinesByNode[entry.NodeID] = baselines
	}
	if rec.StateChanged {
		acc.stateByNode[entry.NodeID] = rec.NextState
		acc.hasStateByNode[entry.NodeID] = true
		acc.upsertStates[entry.NodeID] = rec.NextState
	}
	for _, b := range rec.ChangedBaselines {
		baselines[b.XrayEmail] = b
		acc.upsertBaselines[baselineKey{nodeID: b.NodeID, email: b.XrayEmail}] = b
	}
	accumulateResolvedDeltas(rec.Deltas, resolveEmail, deltaByEmail)
}

func applyLegacyNodeBuffered(
	entry NodeTrafficBatchEntry,
	now time.Time,
	resolveEmail func(string) (string, bool),
	acc *trafficBatchAccumulator,
	deltaByEmail map[string]int64,
) {
	hasPositiveDelta := accumulateResolvedDeltas(entry.Counters, resolveEmail, deltaByEmail)
	if !entry.MarkBaselineSeedNeed || !hasPositiveDelta {
		return
	}
	state := acc.stateByNode[entry.NodeID]
	if acc.hasStateByNode[entry.NodeID] && state.NeedsBaselineSeed {
		return
	}
	next := NodeTrafficState{
		NodeID:            entry.NodeID,
		InstanceID:        state.InstanceID,
		NeedsBaselineSeed: true,
		UpdatedAt:         now,
	}
	acc.stateByNode[entry.NodeID] = next
	acc.hasStateByNode[entry.NodeID] = true
	acc.upsertStates[entry.NodeID] = next
}

func accumulateResolvedDeltas(
	entries []TrafficCounterEntry,
	resolveEmail func(string) (string, bool),
	deltaByEmail map[string]int64,
) bool {
	anyPositive := false
	for _, entry := range entries {
		subEmail, ok := resolveEmail(entry.Email)
		if !ok || subEmail == "" {
			continue
		}
		var total int64
		if entry.UplinkBytes > 0 {
			total = saturatingAddInt64(total, entry.UplinkBytes)
		}
		if entry.DownlinkBytes > 0 {
			total = saturatingAddInt64(total, entry.DownlinkBytes)
		}
		if total > 0 {
			deltaByEmail[subEmail] = saturatingAddInt64(deltaByEmail[subEmail], total)
			anyPositive = true
		}
	}
	return anyPositive
}

type subscriptionQuotaUpdate struct {
	id          int64
	usedBytes   int64
	lastResetAt *time.Time
	status      string
}

func applySubscriptionQuotasTx(
	ctx context.Context,
	tx pgx.Tx,
	deltaByEmail map[string]int64,
	now time.Time,
) (bool, []string, []string, error) {
	changedEmails := collectPositiveDeltaEmails(deltaByEmail)
	changedIDs, err := listCandidateQuotaSubscriptionIDsTx(ctx, tx, changedEmails, now)
	if err != nil {
		return false, nil, nil, err
	}
	if len(changedIDs) == 0 {
		return false, nil, nil, nil
	}
	subs, err := listSubscriptionsByIDsForUpdateTx(ctx, tx, changedIDs)
	if err != nil {
		return false, nil, nil, err
	}

	var (
		updates             = make([]subscriptionQuotaUpdate, 0, len(subs))
		activeStatusChanged bool
		deactivatedTokens   []string
		deactivatedEmails   []string
	)
	for i := range subs {
		upd, dirty, changed, deactivated := computeSubscriptionQuotaUpdate(subs[i], deltaByEmail[subs[i].XrayEmail], now)
		if dirty {
			updates = append(updates, upd)
		}
		if changed {
			activeStatusChanged = true
		}
		if deactivated {
			if subs[i].SubToken != "" {
				deactivatedTokens = append(deactivatedTokens, subs[i].SubToken)
			}
			if subs[i].XrayEmail != "" {
				deactivatedEmails = append(deactivatedEmails, subs[i].XrayEmail)
			}
		}
	}
	if err := bulkUpdateSubscriptionQuotasTx(ctx, tx, updates, now); err != nil {
		return false, nil, nil, err
	}
	sort.Strings(deactivatedEmails)
	return activeStatusChanged, deactivatedTokens, deactivatedEmails, nil
}

func collectPositiveDeltaEmails(deltaByEmail map[string]int64) []string {
	if len(deltaByEmail) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(deltaByEmail))
	for email, delta := range deltaByEmail {
		if delta > 0 && email != "" {
			out = append(out, email)
		}
	}
	sort.Strings(out)
	return out
}

func computeSubscriptionQuotaUpdate(
	sub Subscription,
	delta int64,
	now time.Time,
) (upd subscriptionQuotaUpdate, dirty bool, statusTransition bool, deactivated bool) {
	prevStatus := sub.Status
	resetApplied := ShouldResetSubscriptionTraffic(sub, now)
	if resetApplied {
		sub.TrafficUsedBytes = 0
		resetCopy := now
		sub.LastResetAt = &resetCopy
	}

	safeDelta := int64(0)
	if delta > 0 && sub.TrafficUsedBytes < math.MaxInt64 {
		safeDelta = min(delta, math.MaxInt64-sub.TrafficUsedBytes)
		sub.TrafficUsedBytes += safeDelta
	}

	targetStatus := EvaluateSubscriptionQuotaStatus(sub, now, resetApplied)
	statusChanged := targetStatus != prevStatus
	if !resetApplied && safeDelta == 0 && !statusChanged {
		return subscriptionQuotaUpdate{}, false, false, false
	}

	upd = subscriptionQuotaUpdate{
		id:          sub.ID,
		usedBytes:   sub.TrafficUsedBytes,
		lastResetAt: utcPtrTime(sub.LastResetAt),
		status:      targetStatus,
	}
	if !statusChanged {
		return upd, true, false, false
	}
	prevEffectiveActive := sub.UserStatus == subStatusActive && prevStatus == subStatusActive
	newEffectiveActive := sub.UserStatus == subStatusActive && targetStatus == subStatusActive
	return upd, true, prevEffectiveActive != newEffectiveActive, prevEffectiveActive && !newEffectiveActive
}

func bulkUpdateSubscriptionQuotasTx(ctx context.Context, tx pgx.Tx, updates []subscriptionQuotaUpdate, now time.Time) error {
	if len(updates) == 0 {
		return nil
	}
	ids := make([]int64, len(updates))
	used := make([]int64, len(updates))
	lastResets := make([]*time.Time, len(updates))
	statuses := make([]string, len(updates))
	for i, u := range updates {
		ids[i] = u.id
		used[i] = u.usedBytes
		lastResets[i] = u.lastResetAt
		statuses[i] = u.status
	}
	if _, err := tx.Exec(ctx, `
		UPDATE subscriptions AS s
		SET traffic_used_bytes = u.traffic_used_bytes,
		    last_reset_at = u.last_reset_at,
		    status = u.status,
		    updated_at = $5
		FROM unnest($1::bigint[], $2::bigint[], $3::timestamptz[], $4::text[])
		    AS u(id, traffic_used_bytes, last_reset_at, status)
		WHERE s.id = u.id`,
		ids, used, lastResets, statuses, now,
	); err != nil {
		return mapDBError("store: bulk update subscription traffic and quota", err)
	}
	return nil
}

// EvaluateSubscriptionQuotaStatus computes the automatic subscription status
// ("active", "limited", "expired") at now without ever overriding "disabled".
func EvaluateSubscriptionQuotaStatus(sub Subscription, now time.Time, resetApplied bool) string {
	if sub.Status == subStatusDisabled {
		return subStatusDisabled
	}
	if sub.ExpireAt != nil && !sub.ExpireAt.IsZero() && !now.Before(sub.ExpireAt.UTC()) {
		return subStatusExpired
	}
	if sub.Status == subStatusExpired {
		return subStatusExpired
	}
	if sub.TrafficLimitBytes > 0 && sub.TrafficUsedBytes >= sub.TrafficLimitBytes {
		return subStatusLimited
	}
	if resetApplied && sub.Status == subStatusLimited {
		return subStatusActive
	}
	return sub.Status
}

// ShouldResetSubscriptionTraffic reports whether a subscription's UTC quota period
// ("day", "week", or "month") has rolled over between its reference timestamp and now.
func ShouldResetSubscriptionTraffic(sub Subscription, now time.Time) bool {
	if sub.TrafficResetStrategy == "" || sub.TrafficResetStrategy == "none" {
		return false
	}
	ref := sub.CreatedAt.UTC()
	if sub.LastResetAt != nil && !sub.LastResetAt.IsZero() {
		ref = sub.LastResetAt.UTC()
	}
	if ref.IsZero() || now.Before(ref) {
		return false
	}
	switch sub.TrafficResetStrategy {
	case "day":
		return startOfUTCDay(now).After(startOfUTCDay(ref))
	case "week":
		return startOfUTCWeek(now).After(startOfUTCWeek(ref))
	case "month":
		return startOfUTCMonth(now).After(startOfUTCMonth(ref))
	default:
		return false
	}
}

func startOfUTCDay(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func startOfUTCWeek(t time.Time) time.Time {
	day := startOfUTCDay(t)
	offset := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -offset)
}

func startOfUTCMonth(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
}

type pgQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func lockNodesExistBatchTx(ctx context.Context, q pgQuerier, nodeIDs []int64) (map[int64]bool, error) {
	existing := make(map[int64]bool, len(nodeIDs))
	if len(nodeIDs) == 0 {
		return existing, nil
	}
	rows, err := q.Query(ctx, `SELECT id FROM nodes WHERE id = ANY($1::bigint[]) ORDER BY id ASC FOR UPDATE`, nodeIDs)
	if err != nil {
		return nil, mapDBError("store: lock nodes exist", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: scan locked node id: %w", err)
		}
		existing[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate locked node ids: %w", err)
	}
	return existing, nil
}

func queryNodeTrafficStatesBatch(ctx context.Context, q pgQuerier, nodeIDs []int64) (map[int64]NodeTrafficState, error) {
	out := make(map[int64]NodeTrafficState, len(nodeIDs))
	if len(nodeIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT node_id, instance_id, needs_baseline_seed, updated_at
		FROM node_traffic_state
		WHERE node_id = ANY($1::bigint[])`, nodeIDs)
	if err != nil {
		return nil, mapDBError("store: batch get node traffic state", err)
	}
	defer rows.Close()

	for rows.Next() {
		var st NodeTrafficState
		if err := rows.Scan(&st.NodeID, &st.InstanceID, &st.NeedsBaselineSeed, &st.UpdatedAt); err != nil {
			return nil, fmt.Errorf("store: scan node traffic state: %w", err)
		}
		st.UpdatedAt = utcTime(st.UpdatedAt)
		out[st.NodeID] = st
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate node traffic states: %w", err)
	}
	return out, nil
}

func queryNodeTrafficBaselinesBatch(ctx context.Context, q pgQuerier, nodeIDs []int64) (map[int64]map[string]NodeTrafficBaseline, error) {
	out := make(map[int64]map[string]NodeTrafficBaseline, len(nodeIDs))
	if len(nodeIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT node_id, xray_email, uplink_bytes, downlink_bytes, updated_at
		FROM node_traffic_baselines
		WHERE node_id = ANY($1::bigint[])
		ORDER BY node_id ASC, xray_email ASC`, nodeIDs)
	if err != nil {
		return nil, mapDBError("store: batch list node traffic baselines", err)
	}
	defer rows.Close()

	for rows.Next() {
		var b NodeTrafficBaseline
		if err := rows.Scan(&b.NodeID, &b.XrayEmail, &b.UplinkBytes, &b.DownlinkBytes, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("store: scan node traffic baseline: %w", err)
		}
		b.UpdatedAt = utcTime(b.UpdatedAt)
		byEmail := out[b.NodeID]
		if byEmail == nil {
			byEmail = make(map[string]NodeTrafficBaseline)
			out[b.NodeID] = byEmail
		}
		byEmail[b.XrayEmail] = b
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate node traffic baselines: %w", err)
	}
	return out, nil
}

func queryNodeTrafficState(ctx context.Context, q pgQuerier, nodeID int64) (NodeTrafficState, bool, error) {
	var st NodeTrafficState
	err := q.QueryRow(ctx, `
		SELECT node_id, instance_id, needs_baseline_seed, updated_at
		FROM node_traffic_state
		WHERE node_id = $1`, nodeID,
	).Scan(&st.NodeID, &st.InstanceID, &st.NeedsBaselineSeed, &st.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return NodeTrafficState{NodeID: nodeID}, false, nil
	}
	if err != nil {
		return NodeTrafficState{}, false, mapDBError("store: get node traffic state", err)
	}
	st.UpdatedAt = utcTime(st.UpdatedAt)
	return st, true, nil
}

func queryNodeTrafficBaselinesSlice(ctx context.Context, q pgQuerier, nodeID int64) ([]NodeTrafficBaseline, error) {
	rows, err := q.Query(ctx, `
		SELECT node_id, xray_email, uplink_bytes, downlink_bytes, updated_at
		FROM node_traffic_baselines
		WHERE node_id = $1
		ORDER BY xray_email ASC`, nodeID)
	if err != nil {
		return nil, mapDBError("store: list node traffic baselines", err)
	}
	defer rows.Close()

	var out []NodeTrafficBaseline
	for rows.Next() {
		var b NodeTrafficBaseline
		if err := rows.Scan(&b.NodeID, &b.XrayEmail, &b.UplinkBytes, &b.DownlinkBytes, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("store: scan node traffic baseline: %w", err)
		}
		b.UpdatedAt = utcTime(b.UpdatedAt)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate node traffic baselines: %w", err)
	}
	return out, nil
}

func queryNodeTrafficBaselinesMap(ctx context.Context, q pgQuerier, nodeID int64) (map[string]NodeTrafficBaseline, error) {
	slice, err := queryNodeTrafficBaselinesSlice(ctx, q, nodeID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]NodeTrafficBaseline, len(slice))
	for _, b := range slice {
		out[b.XrayEmail] = b
	}
	return out, nil
}

func listCandidateQuotaSubscriptionIDsTx(
	ctx context.Context,
	tx pgx.Tx,
	changedEmails []string,
	now time.Time,
) ([]int64, error) {
	if changedEmails == nil {
		changedEmails = []string{}
	}
	rows, err := tx.Query(ctx, `
		SELECT s.id
		FROM subscriptions s
		WHERE (cardinality($1::text[]) > 0 AND s.xray_email = ANY($1::text[]))
		   OR (s.status NOT IN ('disabled', 'expired') AND s.expire_at IS NOT NULL AND s.expire_at <= $2)
		   OR (s.status NOT IN ('disabled', 'expired', 'limited') AND s.traffic_limit_bytes > 0 AND s.traffic_used_bytes >= s.traffic_limit_bytes)
		   OR (s.traffic_reset_strategy = 'day' AND COALESCE(s.last_reset_at, s.created_at) < $3)
		   OR (s.traffic_reset_strategy = 'week' AND COALESCE(s.last_reset_at, s.created_at) < $4)
		   OR (s.traffic_reset_strategy = 'month' AND COALESCE(s.last_reset_at, s.created_at) < $5)
		ORDER BY s.id ASC`,
		changedEmails, now, startOfUTCDay(now), startOfUTCWeek(now), startOfUTCMonth(now),
	)
	if err != nil {
		return nil, mapDBError("store: select candidate quota subscription ids", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: scan candidate quota subscription id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate candidate quota subscription ids: %w", err)
	}
	return ids, nil
}

func listSubscriptionsByIDsForUpdateTx(ctx context.Context, tx pgx.Tx, ids []int64) ([]Subscription, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.id = ANY($1) ORDER BY s.id ASC FOR UPDATE OF s`,
		ids,
	)
	if err != nil {
		return nil, mapDBError("store: lock subscriptions in tx", err)
	}
	defer rows.Close()

	var out []Subscription
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan subscription: %w", err)
		}
		out = append(out, *sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscriptions: %w", err)
	}
	return out, nil
}

func bulkUpsertNodeTrafficStatesTx(ctx context.Context, tx pgx.Tx, states map[int64]NodeTrafficState) error {
	keys := make([]int64, 0, len(states))
	for id := range states {
		keys = append(keys, id)
	}
	slices.Sort(keys)

	nodeIDs := make([]int64, len(keys))
	instanceIDs := make([]string, len(keys))
	needsSeeds := make([]bool, len(keys))
	updatedAts := make([]time.Time, len(keys))
	for i, id := range keys {
		st := states[id]
		updatedAt := st.UpdatedAt
		if updatedAt.IsZero() {
			updatedAt = nowUTC()
		} else {
			updatedAt = utcTime(updatedAt)
		}
		nodeIDs[i] = st.NodeID
		instanceIDs[i] = st.InstanceID
		needsSeeds[i] = st.NeedsBaselineSeed
		updatedAts[i] = updatedAt
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO node_traffic_state(node_id, instance_id, needs_baseline_seed, updated_at)
		SELECT * FROM unnest($1::bigint[], $2::text[], $3::boolean[], $4::timestamptz[])
		ON CONFLICT(node_id) DO UPDATE SET
			instance_id = excluded.instance_id,
			needs_baseline_seed = excluded.needs_baseline_seed,
			updated_at = excluded.updated_at`,
		nodeIDs, instanceIDs, needsSeeds, updatedAts,
	); err != nil {
		return mapDBError("store: bulk upsert node traffic state", err)
	}
	return nil
}

func bulkUpsertNodeTrafficBaselinesTx(ctx context.Context, tx pgx.Tx, baselines map[baselineKey]NodeTrafficBaseline) error {
	keys := make([]baselineKey, 0, len(baselines))
	for k := range baselines {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b baselineKey) int {
		if c := cmp.Compare(a.nodeID, b.nodeID); c != 0 {
			return c
		}
		return cmp.Compare(a.email, b.email)
	})

	nodeIDs := make([]int64, len(keys))
	emails := make([]string, len(keys))
	uplinks := make([]int64, len(keys))
	downlinks := make([]int64, len(keys))
	updatedAts := make([]time.Time, len(keys))
	for i, k := range keys {
		b := baselines[k]
		updatedAt := b.UpdatedAt
		if updatedAt.IsZero() {
			updatedAt = nowUTC()
		} else {
			updatedAt = utcTime(updatedAt)
		}
		nodeIDs[i] = b.NodeID
		emails[i] = b.XrayEmail
		uplinks[i] = b.UplinkBytes
		downlinks[i] = b.DownlinkBytes
		updatedAts[i] = updatedAt
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO node_traffic_baselines(node_id, xray_email, uplink_bytes, downlink_bytes, updated_at)
		SELECT * FROM unnest($1::bigint[], $2::text[], $3::bigint[], $4::bigint[], $5::timestamptz[])
		ON CONFLICT(node_id, xray_email) DO UPDATE SET
			uplink_bytes = excluded.uplink_bytes,
			downlink_bytes = excluded.downlink_bytes,
			updated_at = excluded.updated_at`,
		nodeIDs, emails, uplinks, downlinks, updatedAts,
	); err != nil {
		return mapDBError("store: bulk upsert node traffic baselines", err)
	}
	return nil
}

func defaultResolveSubscriptionEmail(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	return trimmed, true
}

func saturatingAddInt64(a, b int64) int64 {
	if b <= 0 {
		return a
	}
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}
