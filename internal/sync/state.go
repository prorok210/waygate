package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

const maxPersistedErrorRunes = 256

type loadedCluster struct {
	state      xray.ClusterState
	storeNodes []store.Node
}

// loadClusterState loads cluster nodes, users, egress slots, and (when decryptSecrets is true)
// decrypts REALITY private keys and active upstream configs via crypto.Box.
// If onlyNodeID > 0, only that node's REALITY private key is decrypted (for single-node sync);
// otherwise all enabled nodes' REALITY private keys are decrypted (for full cluster reconcile).
func (s *ClusterSyncer) loadClusterState(ctx context.Context, decryptSecrets bool, onlyNodeID int64) (*loadedCluster, error) {
	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: list nodes: %w", err)
	}
	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: list subscriptions: %w", err)
	}
	slots, err := s.store.ListEgressSlots(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list egress slots: %w", err)
	}
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list chains: %w", err)
	}

	nodeConfigs, err := s.buildClusterNodeConfigs(allNodes, decryptSecrets, onlyNodeID)
	if err != nil {
		return nil, err
	}

	clusterIPs := xray.CollectClusterIPs(nodeConfigs)
	if decryptSecrets && s.resolveIPs != nil {
		if err := s.validateExternalRealityDests(ctx, nodeConfigs, clusterIPs, onlyNodeID); err != nil {
			return nil, err
		}
	}

	slotConfigs, err := s.buildClusterSlotConfigs(ctx, slots, clusterIPs, decryptSecrets)
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	var (
		chainConfigs []xray.ChainConfig
		bindings     []xray.SubscriptionBinding
	)
	if len(chains) > 0 {
		chainConfigs, bindings, err = s.loadGraphChainState(ctx, chains, subs, clusterIPs, decryptSecrets, now)
		if err != nil {
			return nil, err
		}
	}

	return &loadedCluster{
		state: xray.ClusterState{
			Nodes:         nodeConfigs,
			Users:         buildUserEntries(subs, now),
			Slots:         slotConfigs,
			Chains:        chainConfigs,
			Bindings:      bindings,
			APIPort:       s.apiPort,
			XHTTPPath:     s.xhttpPath,
			XHTTPMode:     s.xhttpMode,
			XPaddingBytes: s.xPaddingBytes,
			Fingerprint:   s.fingerprint,
		},
		storeNodes: allNodes,
	}, nil
}

func (s *ClusterSyncer) loadGraphChainState(
	ctx context.Context,
	chains []store.Chain,
	subs []store.Subscription,
	clusterIPs []netip.Addr,
	decryptSecrets bool,
	now time.Time,
) ([]xray.ChainConfig, []xray.SubscriptionBinding, error) {
	gateways, err := s.store.ListExternalGateways(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("sync: list external gateways: %w", err)
	}
	subChains, err := s.store.ListAllSubscriptionChains(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("sync: list subscription chains: %w", err)
	}
	chainConfigs, err := s.buildClusterChainConfigs(ctx, chains, gateways, clusterIPs, decryptSecrets)
	if err != nil {
		return nil, nil, err
	}
	return chainConfigs, buildSubscriptionBindings(subs, subChains, now), nil
}

func (s *ClusterSyncer) buildClusterChainConfigs(
	ctx context.Context,
	chains []store.Chain,
	gateways []store.ExternalGateway,
	clusterIPs []netip.Addr,
	decryptSecrets bool,
) ([]xray.ChainConfig, error) {
	gwByID := make(map[int64]store.ExternalGateway, len(gateways))
	for _, gw := range gateways {
		gwByID[gw.ID] = gw
	}
	parsedByGW := make(map[int64]*upstream.ParsedUpstream)

	out := make([]xray.ChainConfig, 0, len(chains))
	for _, c := range chains {
		cc := xray.ChainConfig{
			ID:         c.ID,
			Name:       c.Name,
			Label:      c.Label,
			EntryPort:  c.EntryPort,
			EgressMode: c.EgressMode,
			GatewayID:  derefInt64(c.GatewayID),
			Enabled:    c.Enabled,
			Hops:       make([]xray.ChainHopConfig, len(c.Hops)),
		}
		for i, h := range c.Hops {
			cc.Hops[i] = xray.ChainHopConfig{
				HopOrder:      h.HopOrder,
				NodeID:        h.NodeID,
				TransitFamily: h.TransitFamily,
				TransitUUID:   h.TransitUUID,
			}
		}
		if decryptSecrets && c.Enabled && c.EgressMode == xray.ChainModeGateway {
			outboundJSON, err := s.resolveChainGatewayOutbound(ctx, c, gwByID, parsedByGW, clusterIPs)
			if err != nil {
				return nil, err
			}
			cc.GatewayOutbound = outboundJSON
		}
		out = append(out, cc)
	}
	return out, nil
}

func (s *ClusterSyncer) resolveChainGatewayOutbound(
	ctx context.Context,
	c store.Chain,
	gwByID map[int64]store.ExternalGateway,
	parsedByGW map[int64]*upstream.ParsedUpstream,
	clusterIPs []netip.Addr,
) (json.RawMessage, error) {
	if c.GatewayID == nil || *c.GatewayID <= 0 {
		return nil, fmt.Errorf("sync: chain %d in gateway mode has no gateway_id", c.ID)
	}
	gw, ok := gwByID[*c.GatewayID]
	if !ok {
		return nil, fmt.Errorf("sync: chain %d references missing gateway %d", c.ID, *c.GatewayID)
	}
	parsed, cached := parsedByGW[gw.ID]
	if !cached {
		if gw.ConfigEnc == "" {
			return nil, fmt.Errorf("sync: gateway %d for chain %d missing encrypted config", gw.ID, c.ID)
		}
		plainCfg, err := s.box.DecryptString(gw.ConfigEnc)
		if err != nil {
			return nil, fmt.Errorf("sync: decrypt gateway %d config for chain %d failed", gw.ID, c.ID)
		}
		valOpts := upstream.ValidateOptions{ClusterIPs: clusterIPs}
		if s.resolveIPs != nil {
			valOpts.ResolveIPs = func(host string) ([]netip.Addr, error) {
				return s.resolveIPs(ctx, host)
			}
		}
		parsed, err = upstream.ParseNormalized(plainCfg, valOpts)
		if err != nil {
			return nil, fmt.Errorf("sync: validate gateway %d for chain %d: %w", gw.ID, c.ID, err)
		}
		if gw.Protocol != "" && parsed.Protocol != gw.Protocol {
			return nil, fmt.Errorf("sync: gateway %d protocol mismatch", gw.ID)
		}
		parsedByGW[gw.ID] = parsed
	}
	outboundJSON, err := parsed.BuildXrayOutbound(fmt.Sprintf("egress-c%d", c.ID))
	if err != nil {
		return nil, fmt.Errorf("sync: build gateway outbound for chain %d: %w", c.ID, err)
	}
	return outboundJSON, nil
}

func buildSubscriptionBindings(subs []store.Subscription, subChains []store.SubscriptionChain, now time.Time) []xray.SubscriptionBinding {
	subByID := make(map[int64]store.Subscription, len(subs))
	for _, sub := range subs {
		subByID[sub.ID] = sub
	}
	out := make([]xray.SubscriptionBinding, 0, len(subChains))
	for _, sc := range subChains {
		sub, ok := subByID[sc.SubscriptionID]
		if !ok {
			continue
		}
		email := strings.TrimSpace(sub.XrayEmail)
		if email == "" || isProtectedTransitUser(email) {
			continue
		}
		status := effectiveSubscriptionStatus(sub, now)
		out = append(out, xray.SubscriptionBinding{
			XrayEmail:  email,
			SubToken:   sub.SubToken,
			ChainID:    sc.ChainID,
			ClientUUID: sc.ClientUUID,
			Status:     status,
			Enabled:    status == xray.UserStatusActive,
		})
	}
	return out
}

func (s *ClusterSyncer) buildClusterNodeConfigs(allNodes []store.Node, decryptSecrets bool, onlyNodeID int64) ([]xray.NodeConfig, error) {
	nodeConfigs := make([]xray.NodeConfig, 0, len(allNodes))
	for _, n := range allNodes {
		slotPorts, err := parseRelaySlotPorts(n.RelaySlotPortsJSON)
		if err != nil {
			return nil, fmt.Errorf("sync: node %q relay_slot_ports: %w", n.Name, err)
		}

		privKey, err := s.maybeDecryptNodeKey(n, decryptSecrets, onlyNodeID)
		if err != nil {
			return nil, err
		}

		nodeConfigs = append(nodeConfigs, xray.NodeConfig{
			ID:                n.ID,
			Name:              n.Name,
			Role:              n.Role,
			PublicIPv4:        n.PublicIPv4,
			PublicIPv6:        n.PublicIPv6,
			PublicDomain:      n.PublicDomain,
			PublishIPv6:       n.PublishIPv6,
			WGIP:              n.WGIP,
			RealityMode:       n.RealityMode,
			RealitySNI:        n.RealitySNI,
			RealityDest:       n.RealityDest,
			CoverTLSPort:      n.CoverTLSPort,
			ExitSNIMux:        n.ExitSNIMux,
			DirectPort:        n.DirectPort,
			TransitPort:       n.TransitPort,
			RelaySlotPorts:    slotPorts,
			ClientTransport:   n.ClientTransport,
			TargetExitNodeID:  derefInt64(n.TargetExitNodeID),
			RealityPrivateKey: privKey,
			RealityPublicKey:  n.RealityPublicKey,
			RealityShortID:    n.RealityShortID,
			HostLabelBase:     s.resolveNodeHostLabel(n),
			Enabled:           n.Enabled,
		})
	}
	return nodeConfigs, nil
}

func (s *ClusterSyncer) maybeDecryptNodeKey(n store.Node, decryptSecrets bool, onlyNodeID int64) (string, error) {
	needKey := decryptSecrets && ((onlyNodeID > 0 && n.ID == onlyNodeID) || (onlyNodeID == 0 && n.Enabled))
	if !needKey {
		return "", nil
	}
	if n.RealityPrivateKeyEnc == "" {
		return "", fmt.Errorf("sync: node %q missing encrypted reality private key", n.Name)
	}
	plainKey, err := s.box.DecryptString(n.RealityPrivateKeyEnc)
	if err != nil {
		return "", fmt.Errorf("sync: decrypt reality private key for node %q failed", n.Name)
	}
	return plainKey, nil
}

func (s *ClusterSyncer) resolveNodeHostLabel(n store.Node) string {
	if strings.TrimSpace(n.HostLabelBase) != "" {
		return n.HostLabelBase
	}
	relayLabel, exitLabel := s.defaultRelayLabel, s.defaultExitLabel
	if s.defaultLabelsFunc != nil {
		rLbl, eLbl := s.defaultLabelsFunc()
		if strings.TrimSpace(rLbl) != "" {
			relayLabel = strings.TrimSpace(rLbl)
		}
		if strings.TrimSpace(eLbl) != "" {
			exitLabel = strings.TrimSpace(eLbl)
		}
	}
	switch n.Role {
	case xray.RoleRelay:
		return relayLabel
	case xray.RoleExit:
		return exitLabel
	default:
		return n.HostLabelBase
	}
}

func (s *ClusterSyncer) validateExternalRealityDests(ctx context.Context, nodeConfigs []xray.NodeConfig, clusterIPs []netip.Addr, onlyNodeID int64) error {
	for _, nc := range nodeConfigs {
		needValidate := (onlyNodeID > 0 && nc.ID == onlyNodeID) || (onlyNodeID == 0 && nc.Enabled)
		if !needValidate || nc.RealityMode != xray.RealityModeExternal {
			continue
		}
		if err := xray.ValidateExternalDestWithResolver(ctx, nc.RealityDest, clusterIPs, s.resolveIPs); err != nil {
			return fmt.Errorf("sync: validate external reality_dest for node %q: %w", nc.Name, err)
		}
	}
	return nil
}

func (s *ClusterSyncer) buildClusterSlotConfigs(ctx context.Context, slots []store.EgressSlot, clusterIPs []netip.Addr, decryptSecrets bool) ([]xray.EgressSlot, error) {
	slotConfigs := make([]xray.EgressSlot, 0, len(slots))
	for _, sl := range slots {
		es := xray.EgressSlot{
			Slot:        sl.Slot,
			Mode:        sl.Mode,
			TransitUUID: sl.TransitUUID,
			Label:       sl.Label,
		}
		if decryptSecrets && sl.Mode == xray.SlotModeUpstream {
			outboundJSON, err := s.resolveSlotUpstreamOutbound(ctx, sl, clusterIPs)
			if err != nil {
				return nil, err
			}
			es.UpstreamOutbound = outboundJSON
		}
		slotConfigs = append(slotConfigs, es)
	}
	return slotConfigs, nil
}

func (s *ClusterSyncer) resolveSlotUpstreamOutbound(ctx context.Context, sl store.EgressSlot, clusterIPs []netip.Addr) (json.RawMessage, error) {
	if sl.ActiveUpstreamID == nil || *sl.ActiveUpstreamID <= 0 {
		return nil, fmt.Errorf("sync: egress slot %d in upstream mode has no active_upstream_id", sl.Slot)
	}
	up, err := s.store.GetUpstreamByID(ctx, *sl.ActiveUpstreamID)
	if err != nil {
		return nil, fmt.Errorf("sync: load active upstream for slot %d: %w", sl.Slot, err)
	}
	if up.Slot != sl.Slot {
		return nil, fmt.Errorf("sync: active upstream %d belongs to slot %d, not slot %d", up.ID, up.Slot, sl.Slot)
	}
	if up.ConfigEnc == "" {
		return nil, fmt.Errorf("sync: upstream %d for slot %d missing encrypted config", up.ID, sl.Slot)
	}
	plainCfg, err := s.box.DecryptString(up.ConfigEnc)
	if err != nil {
		return nil, fmt.Errorf("sync: decrypt upstream config for slot %d failed", sl.Slot)
	}
	valOpts := upstream.ValidateOptions{
		ClusterIPs: clusterIPs,
	}
	if s.resolveIPs != nil {
		valOpts.ResolveIPs = func(host string) ([]netip.Addr, error) {
			return s.resolveIPs(ctx, host)
		}
	}
	parsed, err := upstream.ParseNormalized(plainCfg, valOpts)
	if err != nil {
		return nil, fmt.Errorf("sync: validate upstream %d for slot %d: %w", up.ID, sl.Slot, err)
	}
	if up.Protocol != "" && parsed.Protocol != up.Protocol {
		return nil, fmt.Errorf("sync: upstream %d protocol mismatch", up.ID)
	}
	outboundJSON, err := parsed.BuildXrayOutbound(fmt.Sprintf("egress-%d", sl.Slot))
	if err != nil {
		return nil, fmt.Errorf("sync: build outbound for slot %d: %w", sl.Slot, err)
	}
	return outboundJSON, nil
}

func buildUserEntries(subs []store.Subscription, now time.Time) []xray.UserEntry {
	userEntries := make([]xray.UserEntry, 0, len(subs))
	for _, sub := range subs {
		email := strings.TrimSpace(sub.XrayEmail)
		if email == "" || isProtectedTransitUser(email) {
			continue
		}
		userEntries = append(userEntries, xray.UserEntry{
			Username:     email,
			VLESSUUID:    sub.VLESSUUID,
			Status:       effectiveSubscriptionStatus(sub, now),
			AssignedSlot: sub.AssignedSlot,
			AllowDirect:  sub.AllowDirect,
		})
	}
	return userEntries
}

func effectiveSubscriptionStatus(sub store.Subscription, now time.Time) string {
	// Fail-closed: if the parent User is disabled (or not active), drop all subscriptions immediately.
	if sub.UserStatus != xray.UserStatusActive {
		return xray.UserStatusDisabled
	}
	switch sub.Status {
	case xray.UserStatusDisabled:
		return xray.UserStatusDisabled
	case xray.UserStatusExpired:
		return xray.UserStatusExpired
	case xray.UserStatusLimited:
		return xray.UserStatusLimited
	case xray.UserStatusActive:
	default:
		return xray.UserStatusDisabled
	}
	if sub.ExpireAt != nil && !sub.ExpireAt.IsZero() && !now.Before(sub.ExpireAt.UTC()) {
		return xray.UserStatusExpired
	}
	if sub.TrafficLimitBytes > 0 && sub.TrafficUsedBytes >= sub.TrafficLimitBytes {
		return xray.UserStatusLimited
	}
	return xray.UserStatusActive
}

// FormatSubscriptionXrayEmail returns a deterministic, sanitized "<username>/<sub-name>"
// identifier suitable for Xray's email field, guaranteed non-empty and never prefixed
// with "transit-" or "egress-".
func FormatSubscriptionXrayEmail(username, subName string) string {
	cleanUser := sanitizeXrayEmailSegment(username, "user")
	lowerUser := strings.ToLower(cleanUser)
	if lowerUser == "transit" || lowerUser == "egress" || lowerUser == "chain" ||
		strings.HasPrefix(lowerUser, "transit-") ||
		strings.HasPrefix(lowerUser, "egress-") ||
		strings.HasPrefix(lowerUser, "chain-") {
		cleanUser = "u-" + cleanUser
	}
	cleanSub := sanitizeXrayEmailSegment(subName, "sub")
	combined := cleanUser + "/" + cleanSub
	if len(combined) > 128 {
		combined = strings.TrimRight(combined[:128], "-.")
		if !strings.Contains(combined, "/") {
			combined = cleanUser[:min(len(cleanUser), 60)] + "/sub"
		}
	}
	return combined
}

// NextSubscriptionXrayEmail generates a unique Xray email for (username, subName),
// appending "-<n>" on collision against existing subscriptions in store.
func NextSubscriptionXrayEmail(ctx context.Context, st *store.Store, username, subName string) (string, error) {
	if st == nil {
		return "", fmt.Errorf("%w: store is required", ErrInvalidConfig)
	}
	base := FormatSubscriptionXrayEmail(username, subName)
	_, err := st.GetSubscriptionByXrayEmail(ctx, base)
	if errors.Is(err, store.ErrNotFound) {
		return base, nil
	}
	if err != nil {
		return "", fmt.Errorf("sync: check xray_email availability: %w", err)
	}
	for n := 2; n <= 10000; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		_, err := st.GetSubscriptionByXrayEmail(ctx, candidate)
		if errors.Is(err, store.ErrNotFound) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("sync: check xray_email availability: %w", err)
		}
	}
	return "", fmt.Errorf("sync: unable to allocate unique xray_email for %q", base)
}

func isAllowedXraySegmentByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
		c == '_' || c == '.' || c == '@'
}

func sanitizeXrayEmailSegment(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback
	}
	var b strings.Builder
	prevDash := false
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if isAllowedXraySegmentByte(c) {
			b.WriteByte(c)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	cleaned := strings.Trim(b.String(), "-.")
	if len(cleaned) > 60 {
		cleaned = strings.TrimRight(cleaned[:60], "-.")
	}
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

func parseRelaySlotPorts(raw string) (map[int]int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		return nil, nil
	}
	var strMap map[string]int
	dec := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	if err := dec.Decode(&strMap); err != nil {
		return nil, errors.New("malformed relay_slot_ports_json")
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing data in relay_slot_ports_json")
	}
	if len(strMap) == 0 {
		return nil, nil
	}
	out := make(map[int]int, len(strMap))
	for k, port := range strMap {
		slot, err := strconv.Atoi(strings.TrimSpace(k))
		if err != nil || slot < 1 {
			return nil, fmt.Errorf("invalid slot key %q", k)
		}
		if port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid port %d for slot %d", port, slot)
		}
		out[slot] = port
	}
	return out, nil
}

func isProtectedInboundTag(tag string) bool {
	lower := strings.ToLower(strings.TrimSpace(tag))
	return strings.HasPrefix(lower, "transit") || lower == "api"
}

func isProtectedTransitUser(email string) bool {
	lower := strings.ToLower(strings.TrimSpace(email))
	return strings.HasPrefix(lower, "egress-") ||
		strings.HasPrefix(lower, "transit-") ||
		strings.HasPrefix(lower, "chain-")
}

func sanitizeSyncError(err error) string {
	if err == nil {
		return ""
	}
	return sanitizeSyncText(err.Error())
}

func sanitizeSyncText(s string) string {
	if s == "" {
		return ""
	}
	upper := strings.ToUpper(s)
	if strings.Contains(upper, "-----BEGIN ") ||
		strings.Contains(upper, "PRIVATE KEY") ||
		strings.Contains(upper, "PRIVATEKEY") ||
		strings.Contains(upper, "BEARER ") {
		return "[redacted]"
	}
	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if r == ' ' {
			if prevSpace {
				continue
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(cleaned) > maxPersistedErrorRunes {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:maxPersistedErrorRunes]))
	}
	return cleaned
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
