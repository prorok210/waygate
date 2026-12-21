package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

const (
	maxNodeProviderMetaKeys     = 32
	maxNodeProviderMetaKeyLen   = 64
	maxNodeProviderMetaValRunes = 512
)

var metaKeyNormalizer = strings.NewReplacer("_", "", "-", "", ".", "")

var forbiddenMetaKeyFragments = []string{
	"apitoken",
	"token",
	"secret",
	"password",
	"passwd",
	"privatekey",
	"privkey",
	"apikey",
	"accesskey",
	"secretkey",
	"credential",
	"passphrase",
	"bearer",
	"authorization",
	"cookie",
	"totp",
	"recovery",
	"preshared",
	"seed",
}

var forbiddenMetaValuePrefixes = []string{
	"bearer ",
	"basic ",
	"$argon2id$",
	"$argon2i$",
	"v1:",
	"otpauth://",
	"vless://",
	"vmess://",
	"trojan://",
	"ss://",
	"socks://",
	"socks5://",
	"socks5h://",
}

var forbiddenMetaValueSubstrings = []string{
	"-----begin ",
	"privatekey",
	"presharedkey",
	"bearer ",
	"basic ",
	"api_key=",
	"apikey=",
	"access_key=",
	"accesskey=",
	"secret=",
	"token=",
	"password=",
	"auth=",
}

type nodeRotateIPRequest struct {
	Family string `json:"family"`
}

func validateAndMarshalProviderMeta(raw map[string]string, field string) (string, error) {
	if len(raw) == 0 {
		return "{}", nil
	}
	if len(raw) > maxNodeProviderMetaKeys {
		return "", fmt.Errorf("%s must contain at most %d keys", field, maxNodeProviderMetaKeys)
	}
	cleaned := make(map[string]string, len(raw))
	for k, v := range raw {
		if k != strings.TrimSpace(k) || hasStrictControlChars(k) {
			return "", fmt.Errorf("%s contains invalid key", field)
		}
		if _, err := validateSafeName(k, maxNodeProviderMetaKeyLen, field+" key"); err != nil {
			return "", err
		}
		if isForbiddenMetaKey(k) {
			return "", fmt.Errorf("%s key %q is not allowed", field, k)
		}
		if hasStrictControlChars(v) {
			return "", fmt.Errorf("%s value for %q contains control characters", field, k)
		}
		if utf8.RuneCountInString(v) > maxNodeProviderMetaValRunes {
			return "", fmt.Errorf("%s value for %q exceeds %d characters", field, k, maxNodeProviderMetaValRunes)
		}
		if isForbiddenMetaValue(v) {
			return "", fmt.Errorf("%s value for %q looks like a credential", field, k)
		}
		cleaned[k] = v
	}
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return "", fmt.Errorf("failed to encode %s", field)
	}
	return string(encoded), nil
}

func hasStrictControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isForbiddenMetaKey(key string) bool {
	norm := metaKeyNormalizer.Replace(strings.ToLower(strings.TrimSpace(key)))
	for _, frag := range forbiddenMetaKeyFragments {
		if strings.Contains(norm, frag) {
			return true
		}
	}
	return false
}

func isForbiddenMetaValue(val string) bool {
	if matchesForbiddenMetaValue(val) {
		return true
	}
	if unescaped, err := url.QueryUnescape(val); err == nil && unescaped != val && matchesForbiddenMetaValue(unescaped) {
		return true
	}
	if unescaped, err := url.PathUnescape(val); err == nil && unescaped != val && matchesForbiddenMetaValue(unescaped) {
		return true
	}
	return false
}

func matchesForbiddenMetaValue(val string) bool {
	lower := strings.ToLower(strings.TrimSpace(val))
	if lower == "" {
		return false
	}
	for _, pfx := range forbiddenMetaValuePrefixes {
		if strings.HasPrefix(lower, pfx) {
			return true
		}
	}
	for _, sub := range forbiddenMetaValueSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return clustersync.ContainsAuthorizationHeader(lower) || clustersync.ContainsURLUserinfo(lower)
}

func (s *Server) validateNodeProviderBindings(ctx context.Context, n *store.Node) error {
	if err := s.validateSingleNodeProviderBinding(ctx, n.IPProviderID, "ip_provider_id", "vm"); err != nil {
		return err
	}
	return s.validateSingleNodeProviderBinding(ctx, n.DNSProviderID, "dns_provider_id", "dns")
}

func (s *Server) validateSingleNodeProviderBinding(ctx context.Context, providerID *int64, field, expectedCategory string) error {
	if providerID == nil {
		return nil
	}
	if *providerID <= 0 {
		return fmt.Errorf("%s must be a positive provider id", field)
	}
	prov, err := s.store.GetProviderByID(ctx, *providerID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%s references unknown provider", field)
		}
		return fmt.Errorf("failed to verify %s", field)
	}
	if prov.Category != expectedCategory {
		return fmt.Errorf("%s must reference a %s provider", field, expectedCategory)
	}
	return nil
}

func (s *Server) routeNodeHostInfo(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if _, err := s.store.GetNodeByID(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	resp, err := s.nodes.GetNodeHostInfo(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeStoreError(w, err, "node not found", "")
			return
		}
		writeError(w, http.StatusBadGateway, "node_hostinfo_failed", "failed to fetch node host info")
		return
	}
	writeJSON(w, http.StatusOK, hostInfoToDTO(id, resp))
}

func (s *Server) routeNodeDetail(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}

	ctx := r.Context()
	node, err := s.store.GetNodeByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}

	detail, err := s.assembleNodeDetail(ctx, node)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) assembleNodeDetail(ctx context.Context, node *store.Node) (NodeDetailDTO, error) {
	ipProvider, err := s.buildNodeBoundProviderDTO(ctx, node.IPProviderID, node.IPProviderMetaJSON)
	if err != nil {
		return NodeDetailDTO{}, err
	}
	dnsProvider, err := s.buildNodeBoundProviderDTO(ctx, node.DNSProviderID, node.DNSProviderMetaJSON)
	if err != nil {
		return NodeDetailDTO{}, err
	}

	chains, err := s.store.ListChainsUsingNode(ctx, node.ID, false)
	if err != nil {
		return NodeDetailDTO{}, err
	}
	checks, err := s.store.GetLatestIPChecks(ctx, node.ID)
	if err != nil {
		return NodeDetailDTO{}, err
	}

	nodeNames := s.nodeNameMap(ctx)
	gatewayNames := s.gatewayNameMap(ctx)
	chainDTOs := make([]ChainDTO, 0, len(chains))
	for _, c := range chains {
		chainDTOs = append(chainDTOs, chainToDTO(c, nodeNames, gatewayNames))
	}
	checkDTOs := make([]IPCheckDTO, 0, len(checks))
	for _, ch := range checks {
		checkDTOs = append(checkDTOs, ipCheckToDTO(ch, nodeNames))
	}

	now := s.now()
	xrayStatus, latestMetrics := s.buildNodeXrayAndMetrics(ctx, node, now)

	return NodeDetailDTO{
		Node:           s.enrichNodeDTO(*node),
		IPProvider:     ipProvider,
		DNSProvider:    dnsProvider,
		XrayStatus:     xrayStatus,
		MTLSCert:       certStatusToDTO(pki.InspectNodeCertFile(s.pkiDir, node.Name, now)),
		Chains:         chainDTOs,
		LatestMetrics:  latestMetrics,
		LatestIPChecks: checkDTOs,
	}, nil
}

func (s *Server) buildNodeXrayAndMetrics(ctx context.Context, node *store.Node, now time.Time) (NodeXrayStatusDTO, *NodeLatestMetricsDTO) {
	var latestMetrics *NodeLatestMetricsDTO
	isNone := normalizeCoreTypeForDiff(node.CoreType) == "none"
	xrayUp := !isNone && node.LastSeenAt != nil && strings.TrimSpace(node.LastError) == ""
	activeUsers := 0
	if sample, hasSample := s.latestMetricSample(ctx, node.ID, now); hasSample {
		if !isNone {
			xrayUp = sample.XrayUp
		}
		activeUsers = sample.ActiveUsers
		latestMetrics = &NodeLatestMetricsDTO{
			TS:            sample.TS,
			CPUPct:        sample.CPUPct,
			MemUsedBytes:  sample.MemUsedBytes,
			MemTotalBytes: sample.MemTotalBytes,
			NetRxBps:      sample.NetRxBps,
			NetTxBps:      sample.NetTxBps,
			DiskUsedPct:   sample.DiskUsedPct,
			Load1:         sample.Load1,
			XrayUp:        sample.XrayUp,
			ActiveUsers:   sample.ActiveUsers,
		}
	}
	return NodeXrayStatusDTO{
		XrayUp:          xrayUp,
		LastSeenAt:      node.LastSeenAt,
		LastXrayVersion: node.LastXrayVersion,
		LastConfigHash:  node.LastConfigHash,
		LastError:       node.LastError,
		ActiveUsers:     activeUsers,
	}, latestMetrics
}

func (s *Server) buildNodeBoundProviderDTO(ctx context.Context, providerID *int64, metaJSON string) (*NodeBoundProviderDTO, error) {
	if providerID == nil || *providerID <= 0 {
		return nil, nil
	}
	p, err := s.store.GetProviderByID(ctx, *providerID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}

	dto := providerToDTO(*p, s.cipher, s.catalog)
	meta := parseProviderMetaOrEmpty(metaJSON)
	caps := ipmgmt.Capabilities{}
	desc, hasDesc := s.catalog.GetDescriptor(p.Kind)
	if hasDesc {
		caps = desc.Capabilities
	}
	if (!hasDesc || desc.Source != ipmgmt.SourcePlugin) && s.providerResolver != nil {
		if inst, rErr := s.providerResolver.ResolveProvider(ctx, *p); rErr == nil && inst != nil {
			caps = inst.Capabilities()
		}
	}
	caps = applyNodeProviderCapabilityOverrides(p.Kind, meta, caps)

	return &NodeBoundProviderDTO{
		ID:             dto.ID,
		Name:           dto.Name,
		Kind:           dto.Kind,
		Category:       dto.Category,
		ConfiguredKeys: dto.ConfiguredKeys,
		Capabilities:   capabilitiesToDTO(caps),
		Meta:           meta,
	}, nil
}

func applyNodeProviderCapabilityOverrides(kind string, meta map[string]string, caps ipmgmt.Capabilities) ipmgmt.Capabilities {
	if kind != ipmgmt.ProviderKindHetzner {
		return caps
	}
	switch strings.ToLower(strings.TrimSpace(meta["ip_type"])) {
	case ipmgmt.HetznerIPTypeFloating:
		caps.CanRotateIP = false
		caps.RotationFlow = nil
	case ipmgmt.HetznerIPTypePrimary:
		caps.CanRotateIP = true
		caps.RotationFlow = ipmgmt.HetznerPrimaryRotationFlow()
	}
	return caps
}

func (s *Server) routeNodeRotateIP(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}

	var req nodeRotateIPRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	family := strings.ToLower(strings.TrimSpace(req.Family))
	if family == "" {
		family = ipmgmt.FamilyIPv4
	}
	if family != ipmgmt.FamilyIPv4 && family != ipmgmt.FamilyIPv6 {
		writeError(w, http.StatusBadRequest, "bad_request", "family must be 'ipv4' or 'ipv6'")
		return
	}

	ctx := r.Context()
	if _, err := s.store.GetNodeByID(ctx, id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.ip == nil {
		writeServiceUnavailable(w, "IP service is not configured")
		return
	}

	// Audit recording is delegated to the wired IPService to avoid duplicate audit entries.
	resp, err := s.ip.RotateNodeIP(ctx, ac.Admin.Username, id, family)
	if err != nil {
		writeIPServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) routeNodeReboot(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	ctx := r.Context()
	if _, err := s.store.GetNodeByID(ctx, id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.ip == nil {
		writeServiceUnavailable(w, "IP service is not configured")
		return
	}

	// Audit recording is delegated to the wired IPService to avoid duplicate audit entries.
	resp, err := s.ip.RebootNode(ctx, ac.Admin.Username, id)
	if err != nil {
		writeIPServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) routeNodeDNSSync(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	ctx := r.Context()
	if _, err := s.store.GetNodeByID(ctx, id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.ip == nil {
		writeServiceUnavailable(w, "IP service is not configured")
		return
	}

	// Audit recording is delegated to the wired IPService to avoid duplicate audit entries.
	resp, err := s.ip.SyncNodeDNS(ctx, ac.Admin.Username, id)
	if err != nil {
		writeIPServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) routeNodeProviderInfo(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}

	ctx := r.Context()
	node, err := s.store.GetNodeByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}

	meta := parseProviderMetaOrEmpty(node.IPProviderMetaJSON)
	serverID := strings.TrimSpace(meta["server_id"])
	resp := NodeProviderInfoDTO{
		NodeID:         node.ID,
		Supported:      false,
		ServerID:       serverID,
		NodePublicIPv4: strings.TrimSpace(node.PublicIPv4),
		NodePublicIPv6: strings.TrimSpace(node.PublicIPv6),
	}
	srvDTO, provider, supported, err := s.fetchNodeProviderServer(ctx, node, serverID)
	if provider != nil {
		resp.ProviderID = &provider.ID
		resp.ProviderName = provider.Name
		resp.ProviderKind = provider.Kind
	}
	if err != nil {
		if errors.Is(err, errResolverUnavailable) {
			writeServiceUnavailable(w, "provider resolver is not configured")
			return
		}
		resp.Supported = supported
		if errors.Is(err, ipmgmt.ErrNotFound) {
			resp.ErrorCode = "server_not_found"
			resp.Error = "cloud server was not found in provider account"
		} else {
			resp.ErrorCode = "provider_error"
			resp.Error = "failed to fetch cloud server status from provider"
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if !supported || srvDTO == nil {
		writeJSON(w, http.StatusOK, resp)
		return
	}

	resp.Supported = true
	resp.Server = srvDTO
	resp.IPv4Drift = !canonicalIPsEqual(resp.NodePublicIPv4, srvDTO.PublicIPv4)
	resp.IPv6Drift = !canonicalIPsEqual(resp.NodePublicIPv6, srvDTO.PublicIPv6)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) fetchNodeProviderServer(
	ctx context.Context,
	node *store.Node,
	serverID string,
) (*CloudServerDTO, *store.Provider, bool, error) {
	if node == nil || node.IPProviderID == nil || *node.IPProviderID <= 0 {
		return nil, nil, false, nil
	}
	p, err := s.store.GetProviderByID(ctx, *node.IPProviderID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, false, nil
		}
		return nil, nil, false, err
	}
	if !s.providerSupportsDiscovery(*p) || serverID == "" {
		return nil, p, false, nil
	}

	callCtx, cancel := context.WithTimeout(ctx, providerDiscoveryTimeout)
	defer cancel()
	disc, err := s.resolveDiscoveryProvider(callCtx, *p)
	if err != nil {
		if errors.Is(err, ipmgmt.ErrUnsupported) {
			return nil, p, false, nil
		}
		return nil, p, true, err
	}
	srv, err := disc.GetServer(callCtx, serverID)
	if err != nil {
		if errors.Is(err, ipmgmt.ErrUnsupported) {
			return nil, p, false, nil
		}
		return nil, p, true, err
	}
	dto := cloudServerToDTO(*srv)
	return &dto, p, true, nil
}

func canonicalIPsEqual(a, b string) bool {
	ta := strings.TrimSpace(a)
	tb := strings.TrimSpace(b)
	if ta == "" || tb == "" {
		return ta == "" && tb == ""
	}
	pa, errA := netip.ParseAddr(ta)
	pb, errB := netip.ParseAddr(tb)
	if errA == nil && errB == nil {
		return pa == pb
	}
	return strings.EqualFold(ta, tb)
}
