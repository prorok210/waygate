package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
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
	AppliedNodes        int
	SkippedMissingNodes int
}

type trafficPair struct {
	up   int64
	down int64
}

// ReconcileNodeCumulativeCounters computes incremental per-email deltas and minimal
// SQLite baseline mutations from raw cumulative Xray counters without mutating inputs.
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
		now = now.UTC()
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

// GetNodeTrafficState fetches the persisted cumulative traffic epoch metadata for nodeID
// via the read-only WAL pool.
func (s *Store) GetNodeTrafficState(ctx context.Context, nodeID int64) (NodeTrafficState, bool, error) {
	if nodeID <= 0 {
		return NodeTrafficState{}, false, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	return queryNodeTrafficState(ctx, s.reader(), nodeID)
}

// ListNodeTrafficBaselines fetches all stored cumulative baseline rows for nodeID
// ordered by xray_email ASC via the read-only WAL pool.
func (s *Store) ListNodeTrafficBaselines(ctx context.Context, nodeID int64) ([]NodeTrafficBaseline, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	return queryNodeTrafficBaselinesSlice(ctx, s.reader(), nodeID)
}

// LoadNodeTrafficBaselineState loads a node's traffic epoch state and all per-email
// baselines from a single consistent read-only WAL snapshot.
func (s *Store) LoadNodeTrafficBaselineState(
	ctx context.Context,
	nodeID int64,
) (NodeTrafficState, bool, map[string]NodeTrafficBaseline, error) {
	if nodeID <= 0 {
		return NodeTrafficState{}, false, nil, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	tx, err := s.reader().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return NodeTrafficState{}, false, nil, mapDBError("store: begin ro traffic baseline snapshot", err)
	}
	defer func() { _ = tx.Rollback() }()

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
// and applies automatic quota/expiry status transitions in one SQLite RW transaction.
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
		now = now.UTC()
	}
	resolveEmail := opts.ResolveSubscriptionEmail
	if resolveEmail == nil {
		resolveEmail = defaultResolveSubscriptionEmail
	}
	emailFilter := func(raw string) bool {
		_, ok := resolveEmail(raw)
		return ok
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ApplyNodeTrafficBatchResult{}, mapDBError("store: begin apply node traffic batch", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var res ApplyNodeTrafficBatchResult
	deltaByEmail := make(map[string]int64)

	for _, entry := range entries {
		if err := applySingleNodeTrafficTx(ctx, tx, entry, now, resolveEmail, emailFilter, deltaByEmail, &res); err != nil {
			return ApplyNodeTrafficBatchResult{}, err
		}
	}
	accumulateResolvedDeltas(opts.LegacyDeltas, resolveEmail, deltaByEmail)

	statusChanged, err := applySubscriptionQuotasTx(ctx, tx, deltaByEmail, now)
	if err != nil {
		return ApplyNodeTrafficBatchResult{}, err
	}
	res.ActiveStatusChanged = statusChanged

	if err := tx.Commit(); err != nil {
		return ApplyNodeTrafficBatchResult{}, mapDBError("store: commit apply node traffic batch", err)
	}
	committed = true
	return res, nil
}

func applySingleNodeTrafficTx(
	ctx context.Context,
	tx *sql.Tx,
	entry NodeTrafficBatchEntry,
	now time.Time,
	resolveEmail func(string) (string, bool),
	emailFilter func(string) bool,
	deltaByEmail map[string]int64,
	res *ApplyNodeTrafficBatchResult,
) error {
	if entry.NodeID <= 0 {
		return nil
	}
	exists, err := nodeExistsTx(ctx, tx, entry.NodeID)
	if err != nil {
		return err
	}
	if !exists {
		res.SkippedMissingNodes++
		return nil
	}

	switch entry.Mode {
	case NodeTrafficModeCumulative:
		if err := applyCumulativeNodeTx(ctx, tx, entry, now, resolveEmail, emailFilter, deltaByEmail); err != nil {
			return err
		}
		res.AppliedNodes++
	case NodeTrafficModeLegacy, "":
		if err := applyLegacyNodeTx(ctx, tx, entry, now, resolveEmail, deltaByEmail); err != nil {
			return err
		}
		res.AppliedNodes++
	default:
		return fmt.Errorf("%w: unsupported node traffic mode %q", ErrInvalidInput, entry.Mode)
	}
	return nil
}

func applyCumulativeNodeTx(
	ctx context.Context,
	tx *sql.Tx,
	entry NodeTrafficBatchEntry,
	now time.Time,
	resolveEmail func(string) (string, bool),
	emailFilter func(string) bool,
	deltaByEmail map[string]int64,
) error {
	state, hasState, err := queryNodeTrafficState(ctx, tx, entry.NodeID)
	if err != nil {
		return err
	}
	baselines, err := queryNodeTrafficBaselinesMap(ctx, tx, entry.NodeID)
	if err != nil {
		return err
	}

	rec := ReconcileNodeCumulativeCounters(
		entry.NodeID,
		state,
		hasState,
		baselines,
		entry.InstanceID,
		entry.Counters,
		now,
		emailFilter,
	)

	if rec.ResetBaselines {
		if _, err := tx.ExecContext(ctx, `DELETE FROM node_traffic_baselines WHERE node_id = ?`, entry.NodeID); err != nil {
			return mapDBError("store: reset node traffic baselines", err)
		}
	}
	if rec.StateChanged {
		if err := upsertNodeTrafficStateTx(ctx, tx, rec.NextState); err != nil {
			return err
		}
	}
	for _, b := range rec.ChangedBaselines {
		if err := upsertNodeTrafficBaselineTx(ctx, tx, b); err != nil {
			return err
		}
	}
	accumulateResolvedDeltas(rec.Deltas, resolveEmail, deltaByEmail)
	return nil
}

func applyLegacyNodeTx(
	ctx context.Context,
	tx *sql.Tx,
	entry NodeTrafficBatchEntry,
	now time.Time,
	resolveEmail func(string) (string, bool),
	deltaByEmail map[string]int64,
) error {
	hasPositiveDelta := accumulateResolvedDeltas(entry.Counters, resolveEmail, deltaByEmail)
	if !entry.MarkBaselineSeedNeed || !hasPositiveDelta {
		return nil
	}
	state, hasState, err := queryNodeTrafficState(ctx, tx, entry.NodeID)
	if err != nil {
		return err
	}
	// Mark seed needed only when a legacy agent actually billed positive deltas (pre-existing
	// upgraded nodes are already seeded by migration 0014; empty responses during a Health/Metrics
	// stop race on a fresh cumulative node must never flip needs_baseline_seed).
	if hasState && state.NeedsBaselineSeed {
		return nil
	}
	return upsertNodeTrafficStateTx(ctx, tx, NodeTrafficState{
		NodeID:            entry.NodeID,
		InstanceID:        state.InstanceID,
		NeedsBaselineSeed: true,
		UpdatedAt:         now,
	})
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

func applySubscriptionQuotasTx(
	ctx context.Context,
	tx *sql.Tx,
	deltaByEmail map[string]int64,
	now time.Time,
) (bool, error) {
	subs, err := listSubscriptionsQuery(ctx, tx)
	if err != nil {
		return false, err
	}
	activeStatusChanged := false
	nowStr := formatTime(now)
	for i := range subs {
		sub := subs[i]
		changed, err := updateOneSubscriptionQuotaTx(ctx, tx, sub, deltaByEmail[sub.XrayEmail], now, nowStr)
		if err != nil {
			return false, err
		}
		if changed {
			activeStatusChanged = true
		}
	}
	return activeStatusChanged, nil
}

func updateOneSubscriptionQuotaTx(
	ctx context.Context,
	tx *sql.Tx,
	sub Subscription,
	delta int64,
	now time.Time,
	nowStr string,
) (bool, error) {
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
		return false, nil
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE subscriptions
		SET traffic_used_bytes = ?, last_reset_at = ?, status = ?, updated_at = ?
		WHERE id = ?`,
		sub.TrafficUsedBytes, formatNullTime(sub.LastResetAt), targetStatus, nowStr, sub.ID,
	); err != nil {
		return false, mapDBError("store: update subscription traffic and quota", err)
	}

	if !statusChanged {
		return false, nil
	}
	prevEffectiveActive := sub.UserStatus == subStatusActive && prevStatus == subStatusActive
	newEffectiveActive := sub.UserStatus == subStatusActive && targetStatus == subStatusActive
	return prevEffectiveActive != newEffectiveActive, nil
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

type sqlQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func nodeExistsTx(ctx context.Context, q sqlQuerier, nodeID int64) (bool, error) {
	var exists int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM nodes WHERE id = ?`, nodeID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, mapDBError("store: check node exists", err)
	}
	return true, nil
}

func queryNodeTrafficState(ctx context.Context, q sqlQuerier, nodeID int64) (NodeTrafficState, bool, error) {
	var (
		st         NodeTrafficState
		needsSeed  int
		updatedRaw string
	)
	err := q.QueryRowContext(ctx, `
		SELECT node_id, instance_id, needs_baseline_seed, updated_at
		FROM node_traffic_state
		WHERE node_id = ?`, nodeID,
	).Scan(&st.NodeID, &st.InstanceID, &needsSeed, &updatedRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return NodeTrafficState{NodeID: nodeID}, false, nil
	}
	if err != nil {
		return NodeTrafficState{}, false, mapDBError("store: get node traffic state", err)
	}
	st.NeedsBaselineSeed = intToBool(needsSeed)
	if st.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return NodeTrafficState{}, false, err
	}
	return st, true, nil
}

func queryNodeTrafficBaselinesSlice(ctx context.Context, q sqlQuerier, nodeID int64) ([]NodeTrafficBaseline, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT node_id, xray_email, uplink_bytes, downlink_bytes, updated_at
		FROM node_traffic_baselines
		WHERE node_id = ?
		ORDER BY xray_email ASC`, nodeID)
	if err != nil {
		return nil, mapDBError("store: list node traffic baselines", err)
	}
	defer func() { _ = rows.Close() }()

	var out []NodeTrafficBaseline
	for rows.Next() {
		var (
			b          NodeTrafficBaseline
			updatedRaw string
		)
		if err := rows.Scan(&b.NodeID, &b.XrayEmail, &b.UplinkBytes, &b.DownlinkBytes, &updatedRaw); err != nil {
			return nil, fmt.Errorf("store: scan node traffic baseline: %w", err)
		}
		if b.UpdatedAt, err = parseTime(updatedRaw); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate node traffic baselines: %w", err)
	}
	return out, nil
}

func queryNodeTrafficBaselinesMap(ctx context.Context, q sqlQuerier, nodeID int64) (map[string]NodeTrafficBaseline, error) {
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

func listSubscriptionsQuery(ctx context.Context, q sqlQuerier) ([]Subscription, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` ORDER BY u.username ASC, s.name ASC, s.id ASC`)
	if err != nil {
		return nil, mapDBError("store: list subscriptions in tx", err)
	}
	defer func() { _ = rows.Close() }()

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

func upsertNodeTrafficStateTx(ctx context.Context, tx *sql.Tx, st NodeTrafficState) error {
	updatedAt := st.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = nowUTC()
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO node_traffic_state(node_id, instance_id, needs_baseline_seed, updated_at)
		VALUES(?, ?, ?, ?)
		ON CONFLICT(node_id) DO UPDATE SET
			instance_id = excluded.instance_id,
			needs_baseline_seed = excluded.needs_baseline_seed,
			updated_at = excluded.updated_at`,
		st.NodeID, st.InstanceID, boolToInt(st.NeedsBaselineSeed), formatTime(updatedAt),
	)
	if err != nil {
		return mapDBError("store: upsert node traffic state", err)
	}
	return nil
}

func upsertNodeTrafficBaselineTx(ctx context.Context, tx *sql.Tx, b NodeTrafficBaseline) error {
	updatedAt := b.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = nowUTC()
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO node_traffic_baselines(node_id, xray_email, uplink_bytes, downlink_bytes, updated_at)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(node_id, xray_email) DO UPDATE SET
			uplink_bytes = excluded.uplink_bytes,
			downlink_bytes = excluded.downlink_bytes,
			updated_at = excluded.updated_at`,
		b.NodeID, b.XrayEmail, b.UplinkBytes, b.DownlinkBytes, formatTime(updatedAt),
	)
	if err != nil {
		return mapDBError("store: upsert node traffic baseline", err)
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
