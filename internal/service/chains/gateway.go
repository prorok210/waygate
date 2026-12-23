package chains

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
)

type GatewayService struct {
	Store             *store.Store
	Cipher            auth.Cipher
	Syncer            *clustersync.ClusterSyncer
	Audit             *auth.AuditLogger
	ResolveIPs        func(context.Context, string) ([]netip.Addr, error)
	DefaultProbeURL   string
	ProbeTimeout      time.Duration
	Now               func() time.Time
	ReconcileMu       *sync.Mutex
	OnPendingChanged  func()
	OnTopologyChanged func()
}

func (g *GatewayService) notifyPendingChanged() {
	if g != nil && g.OnPendingChanged != nil {
		g.OnPendingChanged()
	}
}

func (g *GatewayService) notifyTopologyChanged() {
	if g != nil && g.OnTopologyChanged != nil {
		g.OnTopologyChanged()
	}
}

func (g *GatewayService) CreateGateway(ctx context.Context, actor, name, rawConfig string) (*store.ExternalGateway, error) {
	parsed, valErr := parseAndValidateGateway(ctx, g.Store, g.ResolveIPs, rawConfig)
	if valErr != nil {
		return nil, valErr
	}
	gwName, err := resolveGatewayName(name, parsed)
	if err != nil {
		return nil, err
	}
	if g.Cipher == nil {
		return nil, fmt.Errorf("%w: encryption key is not configured", upstream.ErrInvalidConfig)
	}
	summaryBytes, err := json.Marshal(parsed.Summary)
	if err != nil {
		return nil, fmt.Errorf("serialize gateway summary: %w", err)
	}

	now := g.currentTime()
	gw := &store.ExternalGateway{
		Name:        gwName,
		Protocol:    parsed.Protocol,
		SummaryJSON: string(summaryBytes),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	sealFn := func(gwID int64) (string, error) {
		return crypto.EncryptField(g.Cipher, parsed.NormalizedConfig, store.AADExternalGatewayConfig(gwID))
	}
	if err := g.Store.CreateExternalGatewayWithSeal(ctx, gw, sealFn); err != nil {
		return nil, err
	}
	g.notifyTopologyChanged()
	g.recordAudit(ctx, actor, "gateway.create", gw.ID, gatewayAuditMeta(gw.Name, parsed.Summary))
	return gw, nil
}

func (g *GatewayService) GetGateway(ctx context.Context, id int64) (*store.ExternalGateway, error) {
	return g.Store.GetExternalGatewayByID(ctx, id)
}

func (g *GatewayService) ListGateways(ctx context.Context) ([]store.ExternalGateway, error) {
	return g.Store.ListExternalGateways(ctx)
}

type parsedGatewayUpdate struct {
	hasName   bool
	cleanName string
	parsed    *upstream.ParsedUpstream
	enc       string
	sumJSON   string
}

func (g *GatewayService) parseGatewayUpdateRequest(ctx context.Context, gatewayID int64, req UpdateGatewayRequest) (parsedGatewayUpdate, error) {
	var out parsedGatewayUpdate
	if req.Name != nil {
		n, nErr := normalizeGatewayName(*req.Name)
		if nErr != nil {
			return out, nErr
		}
		out.cleanName = n
		out.hasName = true
	}
	if req.RawConfig != nil {
		p, err := parseAndValidateGateway(ctx, g.Store, g.ResolveIPs, *req.RawConfig)
		if err != nil {
			return out, err
		}
		e, sJSON, err := encryptAndSummarizeGateway(g.Cipher, gatewayID, p)
		if err != nil {
			return out, err
		}
		out.parsed = p
		out.enc = e
		out.sumJSON = sJSON
	}
	return out, nil
}

func (g *GatewayService) UpdateGateway(ctx context.Context, actor string, id int64, req UpdateGatewayRequest) (*store.ExternalGateway, error) {
	upd, err := g.parseGatewayUpdateRequest(ctx, id, req)
	if err != nil {
		return nil, err
	}

	var (
		savedGW       *store.ExternalGateway
		needReconcile bool
	)
	err = runWithDNSCacheRetry(
		func() error { return g.prevalidateGatewayUpdateDNS(ctx, id, req.RawConfig != nil, upd) },
		func() error {
			unlock := g.lockReconcile()
			defer unlock()
			var commitErr error
			savedGW, needReconcile, commitErr = g.commitValidatedGatewayUpdate(ctx, id, req.RawConfig != nil, upd)
			return commitErr
		},
	)
	if err != nil {
		return nil, err
	}
	if needReconcile {
		g.notifyPendingChanged()
	}
	g.notifyTopologyChanged()

	meta := map[string]any{"name": savedGW.Name, "protocol": savedGW.Protocol}
	if upd.parsed != nil {
		meta = gatewayAuditMeta(savedGW.Name, upd.parsed.Summary)
	}
	g.recordAudit(ctx, actor, "gateway.update", id, meta)
	readCtx, cancelRead := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelRead()
	return g.Store.GetExternalGatewayByID(readCtx, id)
}

func applyParsedGatewayUpdate(gw *store.ExternalGateway, upd parsedGatewayUpdate) {
	if upd.hasName {
		gw.Name = upd.cleanName
	}
	if upd.parsed != nil {
		gw.Protocol = upd.parsed.Protocol
		gw.ConfigEnc = upd.enc
		gw.SummaryJSON = upd.sumJSON
	}
}

func (g *GatewayService) prevalidateGatewayUpdateDNS(
	ctx context.Context,
	id int64,
	hasRawConfig bool,
	upd parsedGatewayUpdate,
) error {
	if !hasRawConfig || g.Syncer == nil {
		return nil
	}
	preSnap, err := g.Store.LoadClusterSnapshot(ctx)
	if err != nil {
		return err
	}
	gw, ok := findGatewayInSnapshot(preSnap.Gateways, id)
	if !ok || !snapshotHasEnabledChainUsingGateway(preSnap.Chains, id) {
		return nil
	}
	applyParsedGatewayUpdate(&gw, upd)
	candSnap := cloneSnapshotWithGateway(preSnap, gw)
	valCtx, cancelVal := detachedTimeoutContext(ctx, postCommitSyncTimeout)
	defer cancelVal()
	if valErr := g.Syncer.PrevalidateClusterSnapshotDNS(valCtx, candSnap); valErr != nil {
		return fmt.Errorf("%w: %w", ErrChainReconcileFailed, valErr)
	}
	if valErr := g.Syncer.ValidateClusterSnapshot(valCtx, candSnap); valErr != nil {
		return fmt.Errorf("%w: %w", ErrChainReconcileFailed, valErr)
	}
	return nil
}

func (g *GatewayService) commitValidatedGatewayUpdate(
	ctx context.Context,
	id int64,
	hasRawConfig bool,
	upd parsedGatewayUpdate,
) (*store.ExternalGateway, bool, error) {
	var (
		savedGW       *store.ExternalGateway
		needReconcile bool
	)
	err := g.Store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
		snap, err := ttx.LoadSnapshot(txCtx)
		if err != nil {
			return err
		}
		gw, ok := findGatewayInSnapshot(snap.Gateways, id)
		if !ok {
			return store.ErrNotFound
		}
		applyParsedGatewayUpdate(&gw, upd)
		needReconcile = hasRawConfig && g.Syncer != nil && snapshotHasEnabledChainUsingGateway(snap.Chains, id)
		if needReconcile {
			candSnap := cloneSnapshotWithGateway(snap, gw)
			valCtx, cancelVal := detachedTimeoutContext(txCtx, postCommitSyncTimeout)
			valErr := g.Syncer.ValidateClusterSnapshotInTx(valCtx, candSnap)
			cancelVal()
			if valErr != nil {
				return fmt.Errorf("%w: %w", ErrChainReconcileFailed, valErr)
			}
		}
		if err := ttx.UpdateExternalGateway(txCtx, &gw); err != nil {
			return err
		}
		savedGW = &gw
		return nil
	})
	return savedGW, needReconcile, err
}

func findGatewayInSnapshot(gateways []store.ExternalGateway, id int64) (store.ExternalGateway, bool) {
	for _, gw := range gateways {
		if gw.ID == id {
			return gw, true
		}
	}
	return store.ExternalGateway{}, false
}

func snapshotHasEnabledChainUsingGateway(chains []store.Chain, gwID int64) bool {
	for i := range chains {
		ch := &chains[i]
		if !ch.Enabled {
			continue
		}
		if ch.GatewayID != nil && *ch.GatewayID == gwID {
			return true
		}
		for _, h := range ch.Hops {
			if h.IsGateway() && h.GatewayIDValue() == gwID {
				return true
			}
		}
	}
	return false
}

func cloneSnapshotWithGateway(snap *store.ClusterSnapshot, updated store.ExternalGateway) *store.ClusterSnapshot {
	cp := *snap
	cp.Gateways = make([]store.ExternalGateway, len(snap.Gateways))
	for i, gw := range snap.Gateways {
		if gw.ID == updated.ID {
			cp.Gateways[i] = updated
		} else {
			cp.Gateways[i] = gw
		}
	}
	return &cp
}

func (g *GatewayService) DeleteGateway(ctx context.Context, actor string, id int64) error {
	if err := g.Store.DeleteExternalGateway(ctx, id); err != nil {
		return err
	}
	g.notifyTopologyChanged()
	g.recordAudit(ctx, actor, "gateway.delete", id, nil)
	return nil
}

func (g *GatewayService) ProbeGateway(ctx context.Context, actor string, id, nodeID int64, probeURL string) (upstream.ProbeResult, error) {
	if g.Syncer == nil {
		return upstream.ProbeResult{}, errors.New("gateway probe syncer is not configured")
	}
	gw, err := g.Store.GetExternalGatewayByID(ctx, id)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	res, validURL, err := probeGatewayThroughNode(ctx, g.Store, g.Cipher, g.Syncer, g.ResolveIPs, gw, nodeID, effectiveProbeURL(probeURL, g.DefaultProbeURL), g.effectiveProbeTimeout(), fmt.Sprintf("egress-gw-%d", id), g.currentTime())
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	if uErr := g.Store.UpdateExternalGatewayProbe(ctx, id, res.OK, res.RTTMs, res.EgressIP, res.ProbedAt, res.Error); uErr != nil {
		return res, fmt.Errorf("persist gateway probe result: %w", uErr)
	}
	g.recordAudit(ctx, actor, "gateway.probe", id, map[string]any{
		"node_id":   nodeID,
		"probe_url": validURL,
		"ok":        res.OK,
		"rtt_ms":    res.RTTMs,
	})
	return res, nil
}

func (g *GatewayService) ProbeRawGateway(ctx context.Context, actor, rawConfig string, nodeID int64, probeURL string) (upstream.ProbeResult, error) {
	if g.Syncer == nil {
		return upstream.ProbeResult{}, errors.New("gateway probe syncer is not configured")
	}
	valOpts, err := buildGatewayValidateOpts(ctx, g.Store, g.ResolveIPs)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	parsed, err := upstream.ParseAndValidate(rawConfig, valOpts)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	res, validURL, err := probeParsedGatewayThroughNode(ctx, g.Syncer, parsed, valOpts, nodeID, effectiveProbeURL(probeURL, g.DefaultProbeURL), g.effectiveProbeTimeout(), "egress-gw-preview", g.currentTime())
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	g.recordAuditTarget(ctx, actor, "gateway.probe_raw", "", map[string]any{
		"protocol":  parsed.Summary.Protocol,
		"host":      parsed.Summary.Host,
		"port":      parsed.Summary.Port,
		"node_id":   nodeID,
		"probe_url": validURL,
		"ok":        res.OK,
		"rtt_ms":    res.RTTMs,
	})
	return res, nil
}

func (g *GatewayService) lockReconcile() func() {
	if g.ReconcileMu == nil {
		return func() {}
	}
	g.ReconcileMu.Lock()
	return g.ReconcileMu.Unlock
}

func (g *GatewayService) currentTime() time.Time {
	if g.Now != nil {
		return g.Now().UTC()
	}
	return time.Now().UTC()
}

func (g *GatewayService) effectiveProbeTimeout() time.Duration {
	if g.ProbeTimeout > 0 && g.ProbeTimeout <= upstream.MaxProbeTimeout {
		return g.ProbeTimeout
	}
	return upstream.DefaultProbeTimeout
}

func (g *GatewayService) recordAudit(ctx context.Context, actor, action string, targetID int64, meta map[string]any) {
	g.recordAuditTarget(ctx, actor, action, strconv.FormatInt(targetID, 10), meta)
}

func (g *GatewayService) recordAuditTarget(ctx context.Context, actor, action, target string, meta map[string]any) {
	if g.Audit == nil {
		return
	}
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	_ = g.Audit.Record(auditCtx, actor, action, "gateway", target, meta)
}

func parseAndValidateGateway(
	ctx context.Context,
	st *store.Store,
	resolveIPs func(context.Context, string) ([]netip.Addr, error),
	rawConfig string,
) (*upstream.ParsedUpstream, error) {
	valOpts, err := buildGatewayValidateOpts(ctx, st, resolveIPs)
	if err != nil {
		return nil, err
	}
	return upstream.ParseAndValidate(rawConfig, valOpts)
}

func buildGatewayValidateOpts(
	ctx context.Context,
	st *store.Store,
	resolveIPs func(context.Context, string) ([]netip.Addr, error),
) (upstream.ValidateOptions, error) {
	clusterIPs, err := cluster.CollectClusterIPs(ctx, st)
	if err != nil {
		return upstream.ValidateOptions{}, err
	}
	opts := upstream.ValidateOptions{ClusterIPs: clusterIPs}
	if resolveIPs != nil {
		opts.ResolveIPs = func(host string) ([]netip.Addr, error) {
			return resolveIPs(ctx, host)
		}
	}
	return opts, nil
}

func probeGatewayThroughNode(
	ctx context.Context,
	st *store.Store,
	cipher auth.Cipher,
	syncer *clustersync.ClusterSyncer,
	resolveIPs func(context.Context, string) ([]netip.Addr, error),
	gw *store.ExternalGateway,
	nodeID int64,
	probeURL string,
	timeout time.Duration,
	outboundTag string,
	now time.Time,
) (upstream.ProbeResult, string, error) {
	if cipher == nil {
		return upstream.ProbeResult{}, "", fmt.Errorf("%w: encryption key is not configured", upstream.ErrInvalidConfig)
	}
	valOpts, err := buildGatewayValidateOpts(ctx, st, resolveIPs)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	plainCfg, err := crypto.DecryptField(cipher, gw.ConfigEnc, store.AADExternalGatewayConfig(gw.ID))
	if err != nil {
		return upstream.ProbeResult{}, "", fmt.Errorf("decrypt external gateway %d: %w", gw.ID, err)
	}
	parsed, err := upstream.ParseNormalized(plainCfg, valOpts)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	return probeParsedGatewayThroughNode(ctx, syncer, parsed, valOpts, nodeID, probeURL, timeout, outboundTag, now)
}

func probeParsedGatewayThroughNode(
	ctx context.Context,
	syncer *clustersync.ClusterSyncer,
	parsed *upstream.ParsedUpstream,
	valOpts upstream.ValidateOptions,
	nodeID int64,
	probeURL string,
	timeout time.Duration,
	outboundTag string,
	now time.Time,
) (upstream.ProbeResult, string, error) {
	validURL, err := upstream.ValidateProbeURL(probeURL, valOpts)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	outboundJSON, err := parsed.BuildXrayOutbound(outboundTag)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := syncer.ProbeUpstreamOnNode(probeCtx, nodeID, outboundJSON, validURL, timeout)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	res := upstream.ProbeResult{
		OK:       resp.OK,
		RTTMs:    max(resp.RTTMs, 0),
		EgressIP: sanitizeProbeEgressIP(resp.EgressIP),
		Error:    sanitizeShortError(resp.Error),
		ProbedAt: now,
	}
	if !res.OK && res.Error == "" {
		res.Error = "probe reported failure"
	}
	return res, validURL, nil
}

func encryptAndSummarizeGateway(cipher auth.Cipher, gatewayID int64, parsed *upstream.ParsedUpstream) (string, string, error) {
	if cipher == nil {
		return "", "", fmt.Errorf("%w: encryption key is not configured", upstream.ErrInvalidConfig)
	}
	enc, err := crypto.EncryptField(cipher, parsed.NormalizedConfig, store.AADExternalGatewayConfig(gatewayID))
	if err != nil {
		return "", "", fmt.Errorf("encrypt gateway config: %w", err)
	}
	summaryBytes, err := json.Marshal(parsed.Summary)
	if err != nil {
		return "", "", fmt.Errorf("serialize gateway summary: %w", err)
	}
	return enc, string(summaryBytes), nil
}

func resolveGatewayName(raw string, parsed *upstream.ParsedUpstream) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" && parsed != nil {
		name = strings.TrimSpace(parsed.Name)
	}
	if name == "" && parsed != nil {
		name = parsed.Protocol + "-" + parsed.Summary.Host
	}
	return normalizeGatewayName(name)
}

func normalizeGatewayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > upstream.MaxNameRunes || hasASCIIControlChars(name) {
		return "", fmt.Errorf("%w: invalid gateway name", store.ErrInvalidInput)
	}
	return name, nil
}

func hasASCIIControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func effectiveProbeURL(probeURL, fallback string) string {
	if trimmed := strings.TrimSpace(probeURL); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(fallback)
}

func gatewayAuditMeta(name string, summary upstream.Summary) map[string]any {
	meta := map[string]any{
		"name":     name,
		"protocol": summary.Protocol,
		"host":     summary.Host,
		"port":     summary.Port,
	}
	if summary.Transport != "" {
		meta["transport"] = summary.Transport
	}
	if summary.Security != "" {
		meta["security"] = summary.Security
	}
	if summary.SNI != "" {
		meta["sni"] = summary.SNI
	}
	return meta
}
