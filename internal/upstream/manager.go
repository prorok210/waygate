package upstream

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxHistoryLookup = 64
	maxErrorRunes    = 256
	maxSlotLabelLen  = 64
)

// ManagerConfig configures the upstream lifecycle orchestrator.
type ManagerConfig struct {
	Repo            Repository
	Cipher          Cipher
	Prober          ExitProber
	Reconciler      ClusterReconciler
	Audit           AuditRecorder
	ClusterIPs      []netip.Addr
	ClusterIPsFunc  func(ctx context.Context) ([]netip.Addr, error)
	ResolveIPs      func(host string) ([]netip.Addr, error)
	DefaultProbeURL string
	ProbeTimeout    time.Duration
	RevertTimeout   time.Duration
	Now             func() time.Time
	ReconcileMu     *sync.Mutex
}

// Manager orchestrates fail-closed upstream creation, isolated probing,
// atomic slot switching with automatic rollback on reconcile failure,
// one-click rollback from history, and direct/blackhole mode transitions.
type Manager struct {
	repo            Repository
	cipher          Cipher
	prober          ExitProber
	reconciler      ClusterReconciler
	audit           AuditRecorder
	clusterIPs      []netip.Addr
	clusterIPsFunc  func(ctx context.Context) ([]netip.Addr, error)
	resolveIPs      func(host string) ([]netip.Addr, error)
	defaultProbeURL string
	probeTimeout    time.Duration
	revertTimeout   time.Duration
	now             func() time.Time

	reconcileMu *sync.Mutex
}

// NewManager validates dependencies and constructs a Manager.
func NewManager(cfg ManagerConfig) (*Manager, error) {
	if cfg.Repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidConfig)
	}
	if cfg.Cipher == nil {
		return nil, fmt.Errorf("%w: cipher is required", ErrInvalidConfig)
	}
	if cfg.Prober == nil {
		return nil, fmt.Errorf("%w: exit prober is required", ErrInvalidConfig)
	}
	if cfg.Reconciler == nil {
		return nil, fmt.Errorf("%w: cluster reconciler is required", ErrInvalidConfig)
	}
	if cfg.Audit == nil {
		return nil, fmt.Errorf("%w: audit recorder is required", ErrInvalidConfig)
	}

	cips := make([]netip.Addr, 0, len(cfg.ClusterIPs))
	for _, ip := range cfg.ClusterIPs {
		if ip.IsValid() {
			cips = append(cips, ip.Unmap())
		}
	}

	defaultURL := strings.TrimSpace(cfg.DefaultProbeURL)
	if defaultURL != "" {
		validated, err := validateProbeURL(defaultURL, ValidateOptions{ClusterIPs: cips})
		if err != nil {
			return nil, fmt.Errorf("%w: invalid default probe URL", err)
		}
		defaultURL = validated
	}

	probeTimeout := cfg.ProbeTimeout
	if probeTimeout <= 0 || probeTimeout > MaxProbeTimeout {
		probeTimeout = DefaultProbeTimeout
	}

	revertTimeout := cfg.RevertTimeout
	if revertTimeout <= 0 {
		revertTimeout = DefaultRevertTimeout
	}

	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}

	reconcileMu := cfg.ReconcileMu
	if reconcileMu == nil {
		reconcileMu = &sync.Mutex{}
	}

	return &Manager{
		repo:            cfg.Repo,
		cipher:          cfg.Cipher,
		prober:          cfg.Prober,
		reconciler:      cfg.Reconciler,
		audit:           cfg.Audit,
		clusterIPs:      cips,
		clusterIPsFunc:  cfg.ClusterIPsFunc,
		resolveIPs:      cfg.ResolveIPs,
		defaultProbeURL: defaultURL,
		probeTimeout:    probeTimeout,
		revertTimeout:   revertTimeout,
		now:             nowFn,
		reconcileMu:     reconcileMu,
	}, nil
}

func (m *Manager) lockReconcile() func() {
	if m == nil || m.reconcileMu == nil {
		return func() {}
	}
	m.reconcileMu.Lock()
	return m.reconcileMu.Unlock
}

// Create parses and validates rawInput fail-closed, encrypts the canonical
// config via Cipher, persists only the encrypted blob and redacted Summary,
// and records a secret-free audit entry.
func (m *Manager) Create(ctx context.Context, actor string, slot int, name string, rawInput string) (Upstream, error) {
	if err := validateMutableSlot(slot); err != nil {
		return Upstream{}, err
	}
	cleanActor, err := validateActor(actor)
	if err != nil {
		return Upstream{}, err
	}

	opts, err := m.validateOptions(ctx)
	if err != nil {
		return Upstream{}, err
	}

	parsed, err := ParseAndValidate(rawInput, opts)
	if err != nil {
		return Upstream{}, err
	}

	finalName := parsed.Name
	if strings.TrimSpace(name) != "" {
		finalName = sanitizeName(name, parsed.Name)
	}

	enc, err := m.cipher.EncryptString(parsed.NormalizedConfig)
	if err != nil || enc == "" {
		return Upstream{}, fmt.Errorf("%w: failed to encrypt upstream config", ErrInvalidConfig)
	}

	summaryBytes, err := json.Marshal(parsed.Summary)
	if err != nil {
		return Upstream{}, fmt.Errorf("%w: failed to serialize upstream summary", ErrInvalidConfig)
	}

	u := Upstream{
		Slot:        slot,
		Name:        finalName,
		Protocol:    parsed.Protocol,
		ConfigEnc:   enc,
		Summary:     parsed.Summary,
		SummaryJSON: string(summaryBytes),
		CreatedAt:   m.now(),
	}

	created, err := m.repo.CreateUpstream(ctx, u)
	if err != nil {
		return Upstream{}, fmt.Errorf("upstream: persist upstream: %w", err)
	}

	if err := m.ensureSlotExists(ctx, slot); err != nil {
		return Upstream{}, err
	}

	auditMeta := map[string]any{
		"slot":      slot,
		"name":      created.Name,
		"protocol":  parsed.Summary.Protocol,
		"host":      parsed.Summary.Host,
		"port":      parsed.Summary.Port,
		"transport": parsed.Summary.Transport,
		"security":  parsed.Summary.Security,
	}
	if parsed.Summary.SNI != "" {
		auditMeta["sni"] = parsed.Summary.SNI
	}
	if err := m.audit.RecordAudit(ctx, cleanActor, "upstream.create", "upstream", strconv.FormatInt(created.ID, 10), auditMeta); err != nil {
		return created, fmt.Errorf("upstream: record create audit: %w", err)
	}

	return created, nil
}

// Probe decrypts the stored upstream config, builds its deterministic Xray
// outbound JSON, executes an isolated probe with timeout <= 10s, and persists
// the probe result (ok, rtt_ms, egress_ip, error).
func (m *Manager) Probe(ctx context.Context, slot int, upstreamID int64, probeURL string) (ProbeResult, error) {
	return m.probeWithTimeout(ctx, slot, upstreamID, probeURL, m.probeTimeout)
}

func (m *Manager) probeWithTimeout(ctx context.Context, slot int, upstreamID int64, probeURL string, timeoutOverride time.Duration) (ProbeResult, error) {
	if err := validateMutableSlot(slot); err != nil {
		return ProbeResult{}, err
	}
	if upstreamID <= 0 {
		return ProbeResult{}, fmt.Errorf("%w: invalid upstream ID", ErrInvalidConfig)
	}

	opts, err := m.validateOptions(ctx)
	if err != nil {
		return ProbeResult{}, err
	}

	effectiveURL, err := m.resolveProbeURL(probeURL, opts)
	if err != nil {
		return ProbeResult{}, err
	}

	outboundJSON, err := m.loadAndBuildSlotOutbound(ctx, slot, upstreamID, opts)
	if err != nil {
		return ProbeResult{}, err
	}

	timeout, err := m.effectiveProbeTimeout(ctx, timeoutOverride)
	if err != nil {
		return ProbeResult{}, err
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, probeErr := m.prober.ProbeOutbound(probeCtx, outboundJSON, effectiveURL, timeout)
	now := m.now()
	if probeErr != nil {
		return m.recordFailedProbe(ctx, upstreamID, res, probeErr, now)
	}

	res = normalizeProbeResult(res, now)
	if err := m.repo.UpdateUpstreamProbe(ctx, upstreamID, res); err != nil {
		return res, fmt.Errorf("upstream: persist probe result: %w", err)
	}
	return res, nil
}

func (m *Manager) resolveProbeURL(probeURL string, opts ValidateOptions) (string, error) {
	effectiveURL := strings.TrimSpace(probeURL)
	if effectiveURL == "" {
		effectiveURL = m.defaultProbeURL
	}
	return validateProbeURL(effectiveURL, opts)
}

func (m *Manager) loadAndBuildSlotOutbound(ctx context.Context, slot int, upstreamID int64, opts ValidateOptions) (json.RawMessage, error) {
	u, err := m.repo.GetUpstream(ctx, upstreamID)
	if err != nil {
		return nil, err
	}
	if u.Slot != slot {
		return nil, fmt.Errorf("%w: upstream %d belongs to slot %d, not %d", ErrSlotMismatch, upstreamID, u.Slot, slot)
	}
	parsed, err := m.decryptAndValidate(u.ConfigEnc, opts)
	if err != nil {
		return nil, err
	}
	return parsed.BuildXrayOutbound(fmt.Sprintf("egress-%d", slot))
}

func (m *Manager) effectiveProbeTimeout(ctx context.Context, timeoutOverride time.Duration) (time.Duration, error) {
	timeout := clampProbeTimeout(timeoutOverride, m.probeTimeout)
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return 0, fmt.Errorf("%w: context deadline exceeded", ErrProbeFailed)
		}
		if remaining < timeout {
			timeout = remaining
		}
	}
	return timeout, nil
}

func (m *Manager) recordFailedProbe(ctx context.Context, upstreamID int64, res ProbeResult, probeErr error, now time.Time) (ProbeResult, error) {
	failed := ProbeResult{
		OK:       false,
		RTTMs:    maxInt64(res.RTTMs, 0),
		Error:    sanitizeErrorText(probeErr.Error()),
		ProbedAt: now,
	}
	persistCtx, pCancel := context.WithTimeout(context.WithoutCancel(ctx), m.revertTimeout)
	defer pCancel()
	if updateErr := m.repo.UpdateUpstreamProbe(persistCtx, upstreamID, failed); updateErr != nil {
		return failed, fmt.Errorf("%w: %w (and failed to persist probe result: %w)", ErrProbeFailed, probeErr, updateErr)
	}
	return failed, fmt.Errorf("%w: %w", ErrProbeFailed, probeErr)
}

func normalizeProbeResult(res ProbeResult, now time.Time) ProbeResult {
	if res.ProbedAt.IsZero() {
		res.ProbedAt = now
	}
	if res.RTTMs < 0 {
		res.RTTMs = 0
	}
	if res.EgressIP != "" {
		ip, ipErr := netip.ParseAddr(strings.TrimSpace(res.EgressIP))
		if ipErr != nil || ip.Zone() != "" {
			res.EgressIP = ""
		} else {
			res.EgressIP = ip.Unmap().String()
		}
	}
	res.Error = sanitizeErrorText(res.Error)
	if !res.OK && res.Error == "" {
		res.Error = "probe reported failure"
	}
	return res
}

// Apply activates upstreamID on slot (>= 1). By default it fails closed unless
// the upstream has a passing probe (or opts.RunProbe succeeds). If cluster
// reconciliation fails, Apply immediately restores the previous slot state and
// calls ReconcileCluster to revert before returning an explicit error.
func (m *Manager) Apply(ctx context.Context, actor string, slot int, upstreamID int64, opts ApplyOptions) (Slot, error) {
	if err := validateMutableSlot(slot); err != nil {
		return Slot{}, err
	}
	if upstreamID <= 0 {
		return Slot{}, fmt.Errorf("%w: invalid upstream ID", ErrInvalidConfig)
	}
	cleanActor, err := validateActor(actor)
	if err != nil {
		return Slot{}, err
	}
	cleanLabel, hasLabel, err := parseOptionalLabel(opts.Label)
	if err != nil {
		return Slot{}, err
	}

	valOpts, err := m.validateOptions(ctx)
	if err != nil {
		return Slot{}, err
	}
	u, err := m.loadValidatedUpstreamForSlot(ctx, slot, upstreamID, valOpts)
	if err != nil {
		return Slot{}, err
	}
	if err := m.ensureProbeGate(ctx, slot, upstreamID, u, opts); err != nil {
		return Slot{}, err
	}

	unlock := m.lockReconcile()
	defer unlock()

	// Re-verify upstream under lock before mutating slot state.
	u, err = m.repo.GetUpstream(ctx, upstreamID)
	if err != nil {
		return Slot{}, err
	}
	if u.Slot != slot {
		return Slot{}, fmt.Errorf("%w: upstream %d belongs to slot %d, not %d", ErrSlotMismatch, upstreamID, u.Slot, slot)
	}

	prevSlot, prevExisted, err := m.getSlotOrMissing(ctx, slot)
	if err != nil {
		return Slot{}, err
	}
	transitUUID, err := resolveOrGenerateTransitUUID(prevSlot.TransitUUID)
	if err != nil {
		return Slot{}, err
	}
	nextLabel := prevSlot.Label
	if hasLabel {
		nextLabel = cleanLabel
	}

	uid := upstreamID
	nextSlot := Slot{
		Slot:             slot,
		Mode:             SlotModeUpstream,
		ActiveUpstreamID: &uid,
		TransitUUID:      transitUUID,
		Label:            nextLabel,
		UpdatedAt:        m.now(),
	}

	return m.applySlotTransition(ctx, cleanActor, prevSlot, prevExisted, nextSlot, "upstream.apply")
}

func parseOptionalLabel(label *string) (string, bool, error) {
	if label == nil {
		return "", false, nil
	}
	clean, err := validateSlotLabel(*label)
	if err != nil {
		return "", false, err
	}
	return clean, true, nil
}

func (m *Manager) loadValidatedUpstreamForSlot(ctx context.Context, slot int, upstreamID int64, valOpts ValidateOptions) (Upstream, error) {
	u, err := m.repo.GetUpstream(ctx, upstreamID)
	if err != nil {
		return Upstream{}, err
	}
	if u.Slot != slot {
		return Upstream{}, fmt.Errorf("%w: upstream %d belongs to slot %d, not %d", ErrSlotMismatch, upstreamID, u.Slot, slot)
	}
	if _, err := m.decryptAndValidate(u.ConfigEnc, valOpts); err != nil {
		return Upstream{}, err
	}
	return u, nil
}

func (m *Manager) ensureProbeGate(ctx context.Context, slot int, upstreamID int64, u Upstream, opts ApplyOptions) error {
	if opts.RunProbe {
		res, err := m.probeWithTimeout(ctx, slot, upstreamID, opts.ProbeURL, opts.ProbeTimeout)
		if err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("%w: %s", ErrProbeFailed, sanitizeErrorText(res.Error))
		}
		return nil
	}
	if opts.SkipProbeCheck {
		return nil
	}
	if u.LastProbeOK == nil {
		return ErrProbeRequired
	}
	if !*u.LastProbeOK {
		return fmt.Errorf("%w: last recorded probe failed", ErrProbeFailed)
	}
	if opts.MaxProbeAge > 0 && (u.LastProbeAt == nil || m.now().Sub(*u.LastProbeAt) > opts.MaxProbeAge) {
		return ErrProbeStale
	}
	return nil
}

// Rollback reverts slot (>= 1) to its immediately previous distinct state from
// upstream_history, reconciles the cluster, and records history + audit entries.
// Fails closed if no rollback target exists or if the target upstream is invalid.
func (m *Manager) Rollback(ctx context.Context, actor string, slot int) (Slot, error) {
	if err := validateMutableSlot(slot); err != nil {
		return Slot{}, err
	}
	cleanActor, err := validateActor(actor)
	if err != nil {
		return Slot{}, err
	}
	valOpts, err := m.validateOptions(ctx)
	if err != nil {
		return Slot{}, err
	}

	unlock := m.lockReconcile()
	defer unlock()

	prevSlot, prevExisted, err := m.getSlotOrMissing(ctx, slot)
	if err != nil {
		return Slot{}, err
	}
	if !prevExisted {
		return Slot{}, ErrNoRollbackTarget
	}

	target, err := m.selectAndValidateRollbackTarget(ctx, slot, prevSlot, valOpts)
	if err != nil {
		return Slot{}, err
	}

	transitUUID, err := resolveOrGenerateTransitUUID(prevSlot.TransitUUID)
	if err != nil {
		return Slot{}, err
	}

	nextSlot := Slot{
		Slot:             slot,
		Mode:             target.Mode,
		ActiveUpstreamID: cloneInt64Ptr(target.UpstreamID),
		TransitUUID:      transitUUID,
		Label:            prevSlot.Label,
		UpdatedAt:        m.now(),
	}

	return m.applySlotTransition(ctx, cleanActor, prevSlot, true, nextSlot, "upstream.rollback")
}

func (m *Manager) selectAndValidateRollbackTarget(ctx context.Context, slot int, prevSlot Slot, valOpts ValidateOptions) (HistoryEntry, error) {
	entries, err := m.repo.ListHistory(ctx, slot, maxHistoryLookup)
	if err != nil {
		return HistoryEntry{}, fmt.Errorf("upstream: list history: %w", err)
	}
	target, found := findPreviousHistoryEntry(entries, prevSlot)
	if !found {
		return HistoryEntry{}, ErrNoRollbackTarget
	}
	if err := m.validateRollbackTarget(ctx, slot, &target, valOpts); err != nil {
		return HistoryEntry{}, err
	}
	return target, nil
}

func findPreviousHistoryEntry(entries []HistoryEntry, prevSlot Slot) (HistoryEntry, bool) {
	for i := range entries {
		e := entries[i]
		if !slotMatchesHistory(prevSlot, e) {
			return e, true
		}
	}
	return HistoryEntry{}, false
}

func (m *Manager) validateRollbackTarget(ctx context.Context, slot int, target *HistoryEntry, valOpts ValidateOptions) error {
	switch target.Mode {
	case SlotModeDirect, SlotModeBlackhole:
		target.UpstreamID = nil
		return nil
	case SlotModeUpstream:
		if target.UpstreamID == nil || *target.UpstreamID <= 0 {
			return fmt.Errorf("%w: rollback history entry missing upstream ID", ErrInvalidConfig)
		}
		u, err := m.repo.GetUpstream(ctx, *target.UpstreamID)
		if err != nil {
			return fmt.Errorf("upstream: load rollback target upstream: %w", err)
		}
		if u.Slot != slot {
			return fmt.Errorf("%w: rollback upstream %d belongs to slot %d", ErrSlotMismatch, u.ID, u.Slot)
		}
		if _, err := m.decryptAndValidate(u.ConfigEnc, valOpts); err != nil {
			return err
		}
		return nil
	default:
		return fmt.Errorf("%w: invalid mode in rollback history", ErrInvalidSlotMode)
	}
}

// SetSlotMode switches slot (>= 1) to "direct" or "blackhole", records history
// and audit, and automatically restores the previous slot state if cluster
// reconciliation fails.
func (m *Manager) SetSlotMode(ctx context.Context, actor string, slot int, mode string) (Slot, error) {
	return m.SetSlotModeWithOptions(ctx, actor, slot, mode, SetModeOptions{})
}

// SetSlotModeWithOptions switches slot (>= 1) to "direct" or "blackhole" and
// optionally updates slot metadata (such as Label) atomically under reconcileMu,
// recording history and audit and reverting both mode and metadata on reconcile failure.
func (m *Manager) SetSlotModeWithOptions(ctx context.Context, actor string, slot int, mode string, opts SetModeOptions) (Slot, error) {
	if err := validateMutableSlot(slot); err != nil {
		return Slot{}, err
	}
	cleanActor, err := validateActor(actor)
	if err != nil {
		return Slot{}, err
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != SlotModeDirect && mode != SlotModeBlackhole {
		return Slot{}, fmt.Errorf("%w: SetSlotMode only accepts %q or %q", ErrInvalidSlotMode, SlotModeDirect, SlotModeBlackhole)
	}
	var (
		hasLabel   bool
		cleanLabel string
	)
	if opts.Label != nil {
		cleanLabel, err = validateSlotLabel(*opts.Label)
		if err != nil {
			return Slot{}, err
		}
		hasLabel = true
	}

	unlock := m.lockReconcile()
	defer unlock()

	prevSlot, prevExisted, err := m.getSlotOrMissing(ctx, slot)
	if err != nil {
		return Slot{}, err
	}

	transitUUID, err := resolveOrGenerateTransitUUID(prevSlot.TransitUUID)
	if err != nil {
		return Slot{}, err
	}
	nextLabel := prevSlot.Label
	if hasLabel {
		nextLabel = cleanLabel
	}

	nextSlot := Slot{
		Slot:             slot,
		Mode:             mode,
		ActiveUpstreamID: nil,
		TransitUUID:      transitUUID,
		Label:            nextLabel,
		UpdatedAt:        m.now(),
	}

	return m.applySlotTransition(ctx, cleanActor, prevSlot, prevExisted, nextSlot, "slot.mode.set")
}

// BuildUpstreamOutbound decrypts and re-validates a stored upstream fail-closed
// and builds its deterministic Xray outbound JSON with the given tag.
func (m *Manager) BuildUpstreamOutbound(ctx context.Context, upstreamID int64, tag string) (json.RawMessage, error) {
	if upstreamID <= 0 {
		return nil, fmt.Errorf("%w: invalid upstream ID", ErrInvalidConfig)
	}
	if err := validateTag(tag); err != nil {
		return nil, err
	}
	opts, err := m.validateOptions(ctx)
	if err != nil {
		return nil, err
	}
	u, err := m.repo.GetUpstream(ctx, upstreamID)
	if err != nil {
		return nil, err
	}
	parsed, err := m.decryptAndValidate(u.ConfigEnc, opts)
	if err != nil {
		return nil, err
	}
	return parsed.BuildXrayOutbound(tag)
}

// applySlotTransition performs the atomic slot mutation with fail-closed rollback
// whenever ReconcileCluster fails. Caller MUST hold m.reconcileMu.
func (m *Manager) applySlotTransition(
	ctx context.Context,
	actor string,
	prevSlot Slot,
	prevExisted bool,
	nextSlot Slot,
	auditAction string,
) (Slot, error) {
	if err := m.repo.UpsertSlot(ctx, nextSlot); err != nil {
		return Slot{}, fmt.Errorf("upstream: update slot %d: %w", nextSlot.Slot, err)
	}

	if recErr := m.reconciler.ReconcileCluster(ctx); recErr != nil {
		return m.revertFailedTransition(ctx, actor, prevSlot, prevExisted, nextSlot, auditAction, recErr)
	}

	// Seed baseline into upstream_history if slot existed prior to any history entries,
	// so one-click Rollback can restore the pre-transition state.
	if prevExisted {
		if err := m.seedBaselineHistoryIfEmpty(ctx, prevSlot, nextSlot); err != nil {
			return nextSlot, err
		}
	}

	entry := HistoryEntry{
		Slot:       nextSlot.Slot,
		UpstreamID: cloneInt64Ptr(nextSlot.ActiveUpstreamID),
		Mode:       nextSlot.Mode,
		AppliedBy:  actor,
		AppliedAt:  nextSlot.UpdatedAt,
	}
	if _, err := m.repo.AppendHistory(ctx, entry); err != nil {
		return nextSlot, fmt.Errorf("upstream: append history: %w", err)
	}

	meta := buildTransitionAuditMeta(nextSlot, prevSlot, prevExisted)
	if err := m.audit.RecordAudit(ctx, actor, auditAction, "slot", strconv.Itoa(nextSlot.Slot), meta); err != nil {
		return nextSlot, fmt.Errorf("upstream: record transition audit: %w", err)
	}

	return nextSlot, nil
}

func (m *Manager) revertFailedTransition(
	ctx context.Context,
	actor string,
	prevSlot Slot,
	prevExisted bool,
	nextSlot Slot,
	auditAction string,
	recErr error,
) (Slot, error) {
	restoreSlot := prevSlot
	if !prevExisted {
		restoreSlot = Slot{
			Slot:             nextSlot.Slot,
			Mode:             SlotModeBlackhole,
			ActiveUpstreamID: nil,
			TransitUUID:      nextSlot.TransitUUID,
			Label:            prevSlot.Label,
			UpdatedAt:        m.now(),
		}
	} else if strings.TrimSpace(restoreSlot.TransitUUID) == "" {
		restoreSlot.TransitUUID = nextSlot.TransitUUID
	}

	revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.revertTimeout)
	defer cancel()

	upsertRevErr := m.repo.UpsertSlot(revertCtx, restoreSlot)
	recRevErr := m.reconciler.ReconcileCluster(revertCtx)

	reverted := upsertRevErr == nil && recRevErr == nil
	failAction := auditAction + ".reverted"
	if !reverted {
		failAction = auditAction + ".revert_failed"
	}
	meta := buildTransitionAuditMeta(nextSlot, prevSlot, prevExisted)
	meta["reverted"] = reverted
	meta["error"] = sanitizeErrorText(recErr.Error())
	_ = m.audit.RecordAudit(revertCtx, actor, failAction, "slot", strconv.Itoa(nextSlot.Slot), meta)

	if !reverted {
		return Slot{}, fmt.Errorf("%w: %w; %w: %w", ErrReconcileFailed, recErr, ErrRevertFailed, errors.Join(upsertRevErr, recRevErr))
	}
	return Slot{}, fmt.Errorf("%w (previous slot state restored): %w", ErrReconcileFailed, recErr)
}

func (m *Manager) seedBaselineHistoryIfEmpty(ctx context.Context, prevSlot, nextSlot Slot) error {
	existing, err := m.repo.ListHistory(ctx, nextSlot.Slot, 1)
	if err != nil {
		return fmt.Errorf("upstream: check slot history: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}
	baselineAt := prevSlot.UpdatedAt
	if baselineAt.IsZero() {
		baselineAt = nextSlot.UpdatedAt
	}
	baseline := HistoryEntry{
		Slot:       nextSlot.Slot,
		UpstreamID: cloneInt64Ptr(prevSlot.ActiveUpstreamID),
		Mode:       prevSlot.Mode,
		AppliedBy:  "system",
		AppliedAt:  baselineAt,
	}
	if _, err := m.repo.AppendHistory(ctx, baseline); err != nil {
		return fmt.Errorf("upstream: seed baseline history: %w", err)
	}
	return nil
}

func (m *Manager) ensureSlotExists(ctx context.Context, slot int) error {
	unlock := m.lockReconcile()
	defer unlock()

	existing, existed, err := m.getSlotOrMissing(ctx, slot)
	if err != nil {
		return err
	}
	if existed && strings.TrimSpace(existing.TransitUUID) != "" {
		return nil
	}
	transitUUID, err := resolveOrGenerateTransitUUID(existing.TransitUUID)
	if err != nil {
		return err
	}
	if !existed {
		existing = Slot{
			Slot:        slot,
			Mode:        SlotModeBlackhole,
			TransitUUID: transitUUID,
			UpdatedAt:   m.now(),
		}
	} else {
		existing.TransitUUID = transitUUID
		existing.UpdatedAt = m.now()
	}
	if err := m.repo.UpsertSlot(ctx, existing); err != nil {
		return fmt.Errorf("upstream: initialize slot %d: %w", slot, err)
	}
	return nil
}

func resolveOrGenerateTransitUUID(existing string) (string, error) {
	trimmed := strings.TrimSpace(existing)
	if trimmed != "" {
		return trimmed, nil
	}
	return generateUUIDv4()
}

func generateUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("upstream: generate transit UUID: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func validateSlotLabel(raw string) (string, error) {
	if hasControlChars(raw) {
		return "", fmt.Errorf("%w: slot label contains control characters", ErrInvalidConfig)
	}
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > maxSlotLabelLen {
		return "", fmt.Errorf("%w: slot label exceeds %d characters", ErrInvalidConfig, maxSlotLabelLen)
	}
	return trimmed, nil
}

func (m *Manager) validateOptions(ctx context.Context) (ValidateOptions, error) {
	cips := append([]netip.Addr(nil), m.clusterIPs...)
	if m.clusterIPsFunc != nil {
		dyn, err := m.clusterIPsFunc(ctx)
		if err != nil {
			return ValidateOptions{}, fmt.Errorf("upstream: resolve cluster IPs: %w", err)
		}
		for _, ip := range dyn {
			if ip.IsValid() {
				cips = append(cips, ip.Unmap())
			}
		}
	}
	return ValidateOptions{
		ClusterIPs: cips,
		ResolveIPs: m.resolveIPs,
	}, nil
}

func (m *Manager) decryptAndValidate(configEnc string, opts ValidateOptions) (*ParsedUpstream, error) {
	if configEnc == "" {
		return nil, fmt.Errorf("%w: empty encrypted upstream config", ErrInvalidConfig)
	}
	plain, err := m.cipher.DecryptString(configEnc)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to decrypt upstream config", ErrInvalidConfig)
	}
	return ParseNormalized(plain, opts)
}

func (m *Manager) getSlotOrMissing(ctx context.Context, slot int) (Slot, bool, error) {
	s, err := m.repo.GetSlot(ctx, slot)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Slot{Slot: slot}, false, nil
		}
		return Slot{}, false, fmt.Errorf("upstream: get slot %d: %w", slot, err)
	}
	s.ActiveUpstreamID = cloneInt64Ptr(s.ActiveUpstreamID)
	return s, true, nil
}

func validateMutableSlot(slot int) error {
	if slot == 0 {
		return ErrReservedSlot
	}
	if slot < 0 {
		return fmt.Errorf("%w: slot must be >= 1", ErrInvalidConfig)
	}
	return nil
}

func validateActor(actor string) (string, error) {
	clean := sanitizeName(actor, "")
	if clean == "" {
		return "", fmt.Errorf("%w: actor is required", ErrInvalidConfig)
	}
	return clean, nil
}

func clampProbeTimeout(override, fallback time.Duration) time.Duration {
	t := override
	if t <= 0 {
		t = fallback
	}
	if t <= 0 || t > MaxProbeTimeout {
		return MaxProbeTimeout
	}
	return t
}

func slotMatchesHistory(s Slot, h HistoryEntry) bool {
	if s.Mode != h.Mode {
		return false
	}
	return equalInt64Ptr(s.ActiveUpstreamID, h.UpstreamID)
}

func equalInt64Ptr(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func buildTransitionAuditMeta(nextSlot, prevSlot Slot, prevExisted bool) map[string]any {
	meta := map[string]any{
		"slot": nextSlot.Slot,
		"mode": nextSlot.Mode,
	}
	if nextSlot.ActiveUpstreamID != nil {
		meta["upstream_id"] = *nextSlot.ActiveUpstreamID
	}
	if prevExisted {
		meta["previous_mode"] = prevSlot.Mode
		if prevSlot.ActiveUpstreamID != nil {
			meta["previous_upstream_id"] = *prevSlot.ActiveUpstreamID
		}
	}
	return meta
}

func sanitizeErrorText(msg string) string {
	cleaned := sanitizeName(msg, "")
	runes := []rune(cleaned)
	if len(runes) > maxErrorRunes {
		return string(runes[:maxErrorRunes])
	}
	return cleaned
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
