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
	users, err := s.store.ListUsers(ctx, store.UserFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: list users: %w", err)
	}
	slots, err := s.store.ListEgressSlots(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list egress slots: %w", err)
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

	return &loadedCluster{
		state: xray.ClusterState{
			Nodes:         nodeConfigs,
			Users:         buildUserEntries(users, s.now().UTC()),
			Slots:         slotConfigs,
			APIPort:       s.apiPort,
			XHTTPPath:     s.xhttpPath,
			XHTTPMode:     s.xhttpMode,
			XPaddingBytes: s.xPaddingBytes,
			Fingerprint:   s.fingerprint,
		},
		storeNodes: allNodes,
	}, nil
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
	switch n.Role {
	case xray.RoleRelay:
		return s.defaultRelayLabel
	case xray.RoleExit:
		return s.defaultExitLabel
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

func buildUserEntries(users []store.User, now time.Time) []xray.UserEntry {
	userEntries := make([]xray.UserEntry, 0, len(users))
	for _, u := range users {
		userEntries = append(userEntries, xray.UserEntry{
			Username:     u.Username,
			VLESSUUID:    u.VLESSUUID,
			Status:       effectiveUserStatus(u, now),
			AssignedSlot: u.AssignedSlot,
			AllowDirect:  u.AllowDirect,
		})
	}
	return userEntries
}

func effectiveUserStatus(u store.User, now time.Time) string {
	switch u.Status {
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
	if u.ExpireAt != nil && !u.ExpireAt.IsZero() && !now.Before(u.ExpireAt.UTC()) {
		return xray.UserStatusExpired
	}
	if u.TrafficLimitBytes > 0 && u.TrafficUsedBytes >= u.TrafficLimitBytes {
		return xray.UserStatusLimited
	}
	return xray.UserStatusActive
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
	return lower == "transit" ||
		lower == "transit-v4" ||
		lower == "transit-v6" ||
		strings.HasPrefix(lower, "transit-") ||
		lower == "api"
}

func isProtectedTransitUser(email string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(email)), "egress-")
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
