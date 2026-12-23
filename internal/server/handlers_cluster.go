package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/xray"
)

const (
	postCommitSyncTimeout  = 60 * time.Second
	postCommitAuditTimeout = 10 * time.Second
)

func detachedTimeoutContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), timeout)
}

type createNodeRequest struct {
	Name              string            `json:"name"`
	ConnectionMode    string            `json:"connection_mode"`
	AgentAddr         string            `json:"agent_addr"`
	CoreType          string            `json:"core_type"`
	CoreConfig        *json.RawMessage  `json:"core_config"`
	ConfigMode        string            `json:"config_mode"`
	PublicIPv4        string            `json:"public_ipv4"`
	PublicIPv6        string            `json:"public_ipv6"`
	PublicDomain      string            `json:"public_domain"`
	PublishIPv6       *bool             `json:"publish_ipv6"`
	WGIP              string            `json:"wg_ip"`
	RealityMode       string            `json:"reality_mode"`
	RealitySNI        string            `json:"reality_sni"`
	RealityDest       string            `json:"reality_dest"`
	CoverTLSPort      *int              `json:"cover_tls_port"`
	ExitSNIMux        *bool             `json:"exit_sni_mux"`
	BehindSNIMux      *bool             `json:"behind_sni_mux"`
	DirectPort        *int              `json:"direct_port"`
	TransitPort       *int              `json:"transit_port"`
	RealityPrivateKey string            `json:"reality_private_key"`
	RealityPublicKey  string            `json:"reality_public_key"`
	RealityShortID    string            `json:"reality_short_id"`
	HostLabelBase     string            `json:"host_label_base"`
	ClientTransport   string            `json:"client_transport"`
	TransitTransport  string            `json:"transit_transport"`
	DNSProviderID     *int64            `json:"dns_provider_id"`
	DNSProviderMeta   OptionalStringMap `json:"dns_provider_meta"`
	Enabled           *bool             `json:"enabled"`
}

type patchNodeRequest struct {
	Name              *string           `json:"name"`
	ConnectionMode    *string           `json:"connection_mode"`
	AgentAddr         *string           `json:"agent_addr"`
	CoreType          *string           `json:"core_type"`
	CoreConfig        *json.RawMessage  `json:"core_config"`
	ConfigMode        *string           `json:"config_mode"`
	PublicIPv4        *string           `json:"public_ipv4"`
	PublicIPv6        *string           `json:"public_ipv6"`
	PublicDomain      *string           `json:"public_domain"`
	PublishIPv6       *bool             `json:"publish_ipv6"`
	WGIP              *string           `json:"wg_ip"`
	RealityMode       *string           `json:"reality_mode"`
	RealitySNI        *string           `json:"reality_sni"`
	RealityDest       *string           `json:"reality_dest"`
	CoverTLSPort      *int              `json:"cover_tls_port"`
	ExitSNIMux        *bool             `json:"exit_sni_mux"`
	BehindSNIMux      *bool             `json:"behind_sni_mux"`
	DirectPort        *int              `json:"direct_port"`
	TransitPort       *int              `json:"transit_port"`
	RealityPrivateKey *string           `json:"reality_private_key"`
	RealityPublicKey  *string           `json:"reality_public_key"`
	RealityShortID    *string           `json:"reality_short_id"`
	HostLabelBase     *string           `json:"host_label_base"`
	ClientTransport   *string           `json:"client_transport"`
	TransitTransport  *string           `json:"transit_transport"`
	DNSProviderID     OptionalInt64     `json:"dns_provider_id"`
	DNSProviderMeta   OptionalStringMap `json:"dns_provider_meta"`
	Enabled           *bool             `json:"enabled"`
}

type subscriptionSpec struct {
	Name                 string       `json:"name"`
	Status               string       `json:"status"`
	TrafficLimitBytes    int64        `json:"traffic_limit_bytes"`
	TrafficResetStrategy string       `json:"traffic_reset_strategy"`
	ExpireAt             OptionalTime `json:"expire_at"`
	ChainIDs             []int64      `json:"chain_ids"`
	Note                 string       `json:"note"`
}

type createUserRequest struct {
	Username            string            `json:"username"`
	DisplayName         string            `json:"display_name"`
	TelegramID          string            `json:"telegram_id"`
	Status              string            `json:"status"`
	Note                string            `json:"note"`
	InitialSubscription *subscriptionSpec `json:"initial_subscription"`
}

type patchUserRequest struct {
	Username    *string `json:"username"`
	DisplayName *string `json:"display_name"`
	TelegramID  *string `json:"telegram_id"`
	Status      *string `json:"status"`
	Note        *string `json:"note"`
}

func (s *Server) routeNodes(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListNodes(w, r)
	case http.MethodPost:
		s.handleCreateNode(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	var enabledFilter *bool
	if rawEnabled := strings.TrimSpace(r.URL.Query().Get("enabled")); rawEnabled != "" {
		b, err := strconv.ParseBool(rawEnabled)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid enabled filter")
			return
		}
		enabledFilter = &b
	}

	nodes, err := s.store.ListNodes(r.Context(), store.NodeFilter{
		EnabledOnly: enabledFilter != nil && *enabledFilter,
	})
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	items := make([]NodeDTO, 0, len(nodes))
	for _, n := range nodes {
		if enabledFilter != nil && !*enabledFilter && n.Enabled {
			continue
		}
		items = append(items, s.enrichNodeDTO(n))
	}
	writeList(w, items)
}

func defaultIntPtr(p *int, def int) int {
	if p != nil {
		return *p
	}
	return def
}

func defaultBoolPtr(p *bool, def bool) bool {
	if p != nil {
		return *p
	}
	return def
}

func defaultTrimmedString(raw, def string) string {
	if s := strings.TrimSpace(raw); s != "" {
		return s
	}
	return def
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func applyTrimmedString(dst, src *string) {
	if src != nil {
		*dst = strings.TrimSpace(*src)
	}
}

func applyPtrValue[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

func buildNodeFromCreateRequest(req createNodeRequest) (*store.Node, error) {
	sniMux, err := resolveCreateNodeSNIMux(req)
	if err != nil {
		return nil, err
	}
	coreType, configMode, coreConfigJSON, err := resolveCreateNodeCoreFields(req)
	if err != nil {
		return nil, err
	}
	dnsMetaJSON, err := validateAndMarshalProviderMeta(req.DNSProviderMeta.Value, "dns_provider_meta")
	if err != nil {
		return nil, err
	}
	if hasStrictControlChars(req.AgentAddr) {
		return nil, errors.New("agent_addr contains control characters")
	}
	connMode := defaultTrimmedString(strings.ToLower(strings.TrimSpace(req.ConnectionMode)), store.NodeConnectionModeDirect)
	if connMode != store.NodeConnectionModeDirect && connMode != store.NodeConnectionModeReverse {
		return nil, errors.New("connection_mode must be 'direct' or 'reverse'")
	}
	n := &store.Node{
		Name:                strings.TrimSpace(req.Name),
		ConnectionMode:      connMode,
		AgentAddr:           strings.TrimSpace(req.AgentAddr),
		CoreType:            coreType,
		CoreConfigJSON:      coreConfigJSON,
		ConfigMode:          configMode,
		PublicIPv4:          strings.TrimSpace(req.PublicIPv4),
		PublicIPv6:          strings.TrimSpace(req.PublicIPv6),
		PublicDomain:        req.PublicDomain,
		PublishIPv6:         defaultBoolPtr(req.PublishIPv6, false),
		WGIP:                strings.TrimSpace(req.WGIP),
		RealityMode:         defaultTrimmedString(req.RealityMode, topology.RealityModeSelfSteal),
		RealitySNI:          strings.TrimSpace(req.RealitySNI),
		RealityDest:         strings.TrimSpace(req.RealityDest),
		CoverTLSPort:        defaultIntPtr(req.CoverTLSPort, 9443),
		ExitSNIMux:          sniMux,
		DirectPort:          defaultIntPtr(req.DirectPort, topology.DefaultDirectPort),
		TransitPort:         defaultIntPtr(req.TransitPort, topology.DefaultTransitPort),
		ClientTransport:     defaultTrimmedString(req.ClientTransport, topology.ClientTransportXHTTP),
		TransitTransport:    defaultTrimmedString(req.TransitTransport, topology.TransitTransportXHTTP),
		RealityPublicKey:    strings.TrimSpace(req.RealityPublicKey),
		RealityShortID:      strings.TrimSpace(req.RealityShortID),
		HostLabelBase:       strings.TrimSpace(req.HostLabelBase),
		DNSProviderID:       cloneInt64Ptr(req.DNSProviderID),
		DNSProviderMetaJSON: dnsMetaJSON,
		Enabled:             defaultBoolPtr(req.Enabled, true),
	}
	legacyMask := legacyNodeMaskFromCreate(req)
	if err := syncNodeCoreAndLegacy(core.DefaultRegistry(), n, req.CoreConfig != nil, legacyMask); err != nil {
		return nil, err
	}
	return n, nil
}

func resolveCreateNodeSNIMux(req createNodeRequest) (bool, error) {
	if req.BehindSNIMux != nil && req.ExitSNIMux != nil && *req.BehindSNIMux != *req.ExitSNIMux {
		return false, errors.New("behind_sni_mux and exit_sni_mux cannot have conflicting values")
	}
	if req.BehindSNIMux != nil {
		return *req.BehindSNIMux, nil
	}
	return defaultBoolPtr(req.ExitSNIMux, false), nil
}

func resolveCreateNodeCoreFields(req createNodeRequest) (string, string, string, error) {
	if err := validateOptionalCoreConfigJSON(req.CoreConfig); err != nil {
		return "", "", "", err
	}
	coreType := defaultTrimmedString(strings.ToLower(strings.TrimSpace(req.CoreType)), core.CoreTypeXray)
	configMode := defaultTrimmedString(strings.ToLower(strings.TrimSpace(req.ConfigMode)), core.ConfigModeManaged)
	coreConfigJSON := "{}"
	if req.CoreConfig != nil {
		trimmed := strings.TrimSpace(string(*req.CoreConfig))
		if trimmed != "" && trimmed != "null" {
			coreConfigJSON = trimmed
		}
	}
	return coreType, configMode, coreConfigJSON, nil
}

func nodeAuditMeta(node *store.Node) map[string]any {
	meta := map[string]any{
		"name":              node.Name,
		"core_type":         node.CoreType,
		"config_mode":       node.ConfigMode,
		"reality_mode":      node.RealityMode,
		"client_transport":  node.ClientTransport,
		"transit_transport": node.TransitTransport,
		"enabled":           node.Enabled,
	}
	if node.PublicDomain != "" {
		meta["public_domain"] = node.PublicDomain
	}
	if node.DNSProviderID != nil {
		meta["dns_provider_id"] = *node.DNSProviderID
	}
	return meta
}

func (s *Server) encryptRealityPrivateKeyForNode(w http.ResponseWriter, nodeID int64, privKey string) (string, bool) {
	if privKey == "" {
		return "", true
	}
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption key is not configured for private key storage")
		return "", false
	}
	enc, err := crypto.EncryptField(s.cipher, privKey, store.AADNodeRealityPrivateKey(nodeID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encrypt reality private key")
		return "", false
	}
	return enc, true
}

func writeNodeMutationStoreError(w http.ResponseWriter, err error, notFoundMsg, conflictMsg string) {
	writeStoreError(w, err, notFoundMsg, conflictMsg)
}

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createNodeRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	node, err := buildNodeFromCreateRequest(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.validateNodeModel(r.Context(), node); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !s.enforceRawConfigPolicy(w, ac, node.ConfigMode, true) {
		return
	}

	privKey, err := validateAndApplyRealityPrivateKey(req.RealityPrivateKey, node.RealityPublicKey != "", node)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var sealRealityKey func(int64) (string, error)
	if privKey != "" {
		if s.cipher == nil {
			writeServiceUnavailable(w, "encryption key is not configured for private key storage")
			return
		}
		sealRealityKey = func(nodeID int64) (string, error) {
			return crypto.EncryptField(s.cipher, privKey, store.AADNodeRealityPrivateKey(nodeID))
		}
	}

	if err := s.store.CreateNodeWithSeal(r.Context(), node, sealRealityKey); err != nil {
		writeNodeMutationStoreError(w, err, "", "node with this name already exists")
		return
	}

	auditCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelAudit()
	s.reconcileNodeTLSCertsBestEffort(auditCtx, *node, "create")
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.create", "node", strconv.FormatInt(node.ID, 10), nodeAuditMeta(node))
	s.publishNodeStatusFromModel("created", *node, false, "")
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusCreated, s.enrichNodeDTO(*node))
}

func (s *Server) routeNodesRealityKeygen(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	kp, err := xray.GenerateRealityKeypair()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate REALITY keypair")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "node.reality_keygen", "node", "", map[string]any{
		"public_key": kp.PublicKey,
		"short_id":   kp.ShortID,
	})
	writeJSON(w, http.StatusOK, kp)
}

func (s *Server) routeNodeByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	switch r.Method {
	case http.MethodPatch:
		s.handlePatchNode(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteNode(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
	}
}

func applyPatchNodeFields(node *store.Node, req patchNodeRequest) error {
	if req.BehindSNIMux != nil && req.ExitSNIMux != nil && *req.BehindSNIMux != *req.ExitSNIMux {
		return errors.New("behind_sni_mux and exit_sni_mux cannot have conflicting values")
	}
	if err := applyPatchNodeCoreFields(node, req); err != nil {
		return err
	}

	if req.AgentAddr != nil && hasStrictControlChars(*req.AgentAddr) {
		return errors.New("agent_addr contains control characters")
	}
	if err := applyPatchNodeConnectionMode(node, req.ConnectionMode); err != nil {
		return err
	}
	applyTrimmedString(&node.Name, req.Name)
	applyTrimmedString(&node.AgentAddr, req.AgentAddr)
	applyTrimmedString(&node.PublicIPv4, req.PublicIPv4)
	applyTrimmedString(&node.PublicIPv6, req.PublicIPv6)
	applyPtrValue(&node.PublicDomain, req.PublicDomain)
	applyPtrValue(&node.PublishIPv6, req.PublishIPv6)
	applyTrimmedString(&node.WGIP, req.WGIP)
	applyTrimmedString(&node.RealityMode, req.RealityMode)
	applyTrimmedString(&node.RealitySNI, req.RealitySNI)
	applyTrimmedString(&node.RealityDest, req.RealityDest)
	applyTrimmedString(&node.RealityPublicKey, req.RealityPublicKey)
	applyTrimmedString(&node.RealityShortID, req.RealityShortID)
	applyTrimmedString(&node.HostLabelBase, req.HostLabelBase)
	applyPtrValue(&node.CoverTLSPort, req.CoverTLSPort)
	applyPtrValue(&node.ExitSNIMux, req.ExitSNIMux)
	applyPtrValue(&node.ExitSNIMux, req.BehindSNIMux)
	applyPtrValue(&node.DirectPort, req.DirectPort)
	applyPtrValue(&node.TransitPort, req.TransitPort)
	applyPtrValue(&node.Enabled, req.Enabled)

	if err := applyPatchNodeTransportAndProviders(node, req); err != nil {
		return err
	}
	legacyMask := legacyNodeMaskFromPatch(req)
	return syncNodeCoreAndLegacy(core.DefaultRegistry(), node, req.CoreConfig != nil, legacyMask)
}

func applyPatchNodeConnectionMode(node *store.Node, raw *string) error {
	if raw == nil {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(*raw))
	if mode != store.NodeConnectionModeDirect && mode != store.NodeConnectionModeReverse {
		return errors.New("connection_mode must be 'direct' or 'reverse'")
	}
	if mode == store.NodeConnectionModeReverse && strings.TrimSpace(node.AgentID) == "" {
		return errors.New("cannot switch node without enrolled agent_id to reverse mode; enroll via join token")
	}
	node.ConnectionMode = mode
	return nil
}

func applyPatchNodeCoreFields(node *store.Node, req patchNodeRequest) error {
	if err := validateOptionalCoreConfigJSON(req.CoreConfig); err != nil {
		return err
	}
	prevCoreType := normalizeCoreTypeForDiff(node.CoreType)
	if req.CoreType != nil {
		ct := strings.ToLower(strings.TrimSpace(*req.CoreType))
		if ct == "" {
			return errors.New("core_type must not be empty")
		}
		node.CoreType = ct
	} else if node.CoreType == "" {
		node.CoreType = core.CoreTypeXray
	}
	if req.ConfigMode != nil {
		cm := strings.ToLower(strings.TrimSpace(*req.ConfigMode))
		if cm == "" {
			return errors.New("config_mode must not be empty")
		}
		node.ConfigMode = cm
	} else if node.ConfigMode == "" {
		node.ConfigMode = core.ConfigModeManaged
	}

	if req.CoreConfig != nil {
		rawStr := strings.TrimSpace(string(*req.CoreConfig))
		if rawStr == "" || rawStr == "null" {
			rawStr = "{}"
		}
		node.CoreConfigJSON = rawStr
	} else if node.CoreType != prevCoreType {
		// Switching core_type cleanly resets old core-specific config JSON unless caller supplies new core_config.
		node.CoreConfigJSON = "{}"
	}
	return nil
}

func applyPatchNodeTransportAndProviders(node *store.Node, req patchNodeRequest) error {
	if req.ClientTransport != nil {
		ct := strings.TrimSpace(*req.ClientTransport)
		if ct == "" {
			return errors.New("client_transport must not be empty")
		}
		node.ClientTransport = ct
	}
	if req.TransitTransport != nil {
		tt := strings.TrimSpace(*req.TransitTransport)
		if tt == "" {
			return errors.New("transit_transport must not be empty")
		}
		node.TransitTransport = tt
	}
	if req.DNSProviderID.Set {
		node.DNSProviderID = cloneInt64Ptr(req.DNSProviderID.Value)
	}
	if req.DNSProviderMeta.Set {
		dnsMetaJSON, err := validateAndMarshalProviderMeta(req.DNSProviderMeta.Value, "dns_provider_meta")
		if err != nil {
			return err
		}
		node.DNSProviderMetaJSON = dnsMetaJSON
	}
	return nil
}

func (s *Server) resolvePatchRealityKey(w http.ResponseWriter, node *store.Node, req patchNodeRequest) (string, bool) {
	var privKey string
	if req.RealityPrivateKey != nil {
		var keyErr error
		privKey, keyErr = validateAndApplyRealityPrivateKey(*req.RealityPrivateKey, req.RealityPublicKey != nil, node)
		if keyErr != nil {
			writeError(w, http.StatusBadRequest, "bad_request", keyErr.Error())
			return "", false
		}
	}
	if privKey != "" || req.RealityPublicKey == nil || node.RealityPublicKey == "" || node.RealityPrivateKeyEnc == "" || s.cipher == nil {
		return privKey, true
	}
	storedPriv, decErr := crypto.DecryptField(s.cipher, node.RealityPrivateKeyEnc, store.AADNodeRealityPrivateKey(node.ID))
	if decErr != nil {
		return "", true
	}
	derivedPub, deriveErr := xray.DeriveRealityPublicKey(strings.TrimSpace(storedPriv))
	if deriveErr == nil && node.RealityPublicKey != derivedPub {
		writeError(w, http.StatusBadRequest, "bad_request", "reality_public_key does not match reality_private_key")
		return "", false
	}
	return "", true
}

func (s *Server) notifyMirrorsAfterNodePatch(ctx context.Context, prevNode, curNode store.Node) {
	if s.mirrors == nil {
		return
	}
	if prevNode.Enabled != curNode.Enabled ||
		prevNode.ConnectionMode != curNode.ConnectionMode ||
		prevNode.CoreType != curNode.CoreType ||
		prevNode.ExitSNIMux != curNode.ExitSNIMux ||
		prevNode.DirectPort != curNode.DirectPort ||
		prevNode.RealitySNI != curNode.RealitySNI ||
		!jsonStringsEqual(prevNode.CoreConfigJSON, curNode.CoreConfigJSON) {
		s.mirrors.OnNodeChanged(ctx, curNode.ID)
	}
}

func jsonStringsEqual(a, b string) bool {
	ta := strings.TrimSpace(a)
	tb := strings.TrimSpace(b)
	if ta == tb {
		return true
	}
	if ta == "" {
		ta = "{}"
	}
	if tb == "" {
		tb = "{}"
	}
	var va, vb any
	if err := json.Unmarshal([]byte(ta), &va); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(tb), &vb); err != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

func (s *Server) notifyNodePostUpdate(prevConnMode, prevAgentAddr, prevIPv4, prevIPv6 string, node *store.Node) {
	if s.tunnelStatus != nil && (!node.Enabled || (prevConnMode == store.NodeConnectionModeReverse && node.ConnectionMode != store.NodeConnectionModeReverse)) {
		s.tunnelStatus.CloseNodeTunnel(node.ID)
	}
	if prevConnMode != node.ConnectionMode || prevAgentAddr != node.AgentAddr {
		s.maybeEvictNode(node.ID, prevAgentAddr)
	}
	if !node.Enabled {
		s.maybeEvictNode(node.ID, node.AgentAddr)
	}
	curIPv4 := canonicalMonitorIP(node.PublicIPv4)
	curIPv6 := canonicalMonitorIP(node.PublicIPv6)
	if prevIPv4 != "" && prevIPv4 != curIPv4 {
		s.maybeResetMonitorTarget(node.ID, prevIPv4)
	}
	if prevIPv6 != "" && prevIPv6 != curIPv6 {
		s.maybeResetMonitorTarget(node.ID, prevIPv6)
	}
	if !node.Enabled || normalizeCoreTypeForDiff(node.CoreType) == core.CoreTypeNone {
		s.maybeResetMonitorTarget(node.ID, curIPv4)
		s.maybeResetMonitorTarget(node.ID, curIPv6)
	}
}

type lockedNodePatchResult struct {
	prevNode       store.Node
	node           *store.Node
	auditMeta      map[string]any
	pendingChanged bool
}

func (s *Server) handlePatchNode(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchNodeRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	res, ok := s.executeLockedNodePatch(w, r, ac, id, req)
	if !ok {
		return
	}
	node := res.node

	postCtx, cancelPost := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelPost()

	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "node.update", "node", strconv.FormatInt(node.ID, 10), res.auditMeta)
	s.notifyMirrorsAfterNodePatch(postCtx, res.prevNode, *node)
	s.publishPatchedNodeStatus(postCtx, *node)
	if res.pendingChanged || res.prevNode.Enabled != node.Enabled || normalizeCoreTypeForDiff(res.prevNode.CoreType) != normalizeCoreTypeForDiff(node.CoreType) {
		s.publishClusterPendingUpdated()
	} else {
		s.notifyTopologyChanged()
	}
	writeJSON(w, http.StatusOK, s.enrichNodeDTO(*node))
}

func (s *Server) executeLockedNodePatch(
	w http.ResponseWriter,
	r *http.Request,
	ac *auth.AuthContext,
	id int64,
	req patchNodeRequest,
) (lockedNodePatchResult, bool) {
	unlockReconcile := s.lockReconcile()
	defer unlockReconcile()

	node, err := s.store.GetNodeByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return lockedNodePatchResult{}, false
	}
	prevNode := *node
	prevAgentAddr := node.AgentAddr
	prevIPv4 := canonicalMonitorIP(node.PublicIPv4)
	prevIPv6 := canonicalMonitorIP(node.PublicIPv6)

	if err := applyPatchNodeFields(node, req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return lockedNodePatchResult{}, false
	}
	if err := s.validateNodeModel(r.Context(), node); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return lockedNodePatchResult{}, false
	}
	if !s.enforceRawConfigPolicy(w, ac, prevNode.ConfigMode, true) || !s.enforceRawConfigPolicy(w, ac, node.ConfigMode, true) {
		return lockedNodePatchResult{}, false
	}
	privKey, keyOK := s.resolvePatchRealityKey(w, node, req)
	if !keyOK || !s.ensureNodeChainsCompatible(w, r, node) || !s.ensureNodeMirrorPortsCompatible(w, r, node) {
		return lockedNodePatchResult{}, false
	}
	if enc, encOK := s.encryptRealityPrivateKeyForNode(w, node.ID, privKey); !encOK {
		return lockedNodePatchResult{}, false
	} else if enc != "" {
		node.RealityPrivateKeyEnc = enc
	}
	if !s.validatePatchNodeStorePreconditions(w, r, prevNode, node) {
		return lockedNodePatchResult{}, false
	}
	persistedInSwitch, coreSwitched, ok := s.coordinatePatchCoreSwitch(w, r, prevNode, node, req.ConfigMode != nil)
	if !ok {
		return lockedNodePatchResult{}, false
	}
	if !persistedInSwitch && !s.persistPatchedNodeUpdate(w, r, prevNode, node, coreSwitched) {
		return lockedNodePatchResult{}, false
	}
	s.reconcileNodeTLSCertsBestEffort(r.Context(), *node, "update")
	s.notifyNodePostUpdate(prevNode.ConnectionMode, prevAgentAddr, prevIPv4, prevIPv6, node)
	auditMeta := nodeAuditMeta(node)
	pendingChanged := s.markNodePendingAfterPatch(prevNode, node, auditMeta)
	return lockedNodePatchResult{
		prevNode:       prevNode,
		node:           node,
		auditMeta:      auditMeta,
		pendingChanged: pendingChanged,
	}, true
}

func (s *Server) persistPatchedNodeUpdate(w http.ResponseWriter, r *http.Request, prevNode store.Node, node *store.Node, coreSwitched bool) bool {
	if err := s.store.UpdateNode(r.Context(), node); err != nil {
		if coreSwitched {
			s.rollbackPatchedCoreSwitch(r.Context(), prevNode, node.CoreType)
		}
		writeNodeMutationStoreError(w, err, "node not found", "node with this name already exists")
		return false
	}
	if refreshed, err := s.store.GetNodeByID(r.Context(), node.ID); err == nil && refreshed != nil {
		*node = *refreshed
	}
	return true
}

func (s *Server) validatePatchNodeStorePreconditions(w http.ResponseWriter, r *http.Request, prevNode store.Node, node *store.Node) bool {
	if node.Name != prevNode.Name {
		if conflict, err := s.store.GetNodeByName(r.Context(), node.Name); err == nil && conflict != nil && conflict.ID != node.ID {
			writeError(w, http.StatusConflict, "conflict", "node with this name already exists")
			return false
		}
	}
	if node.DNSProviderID != nil {
		if *node.DNSProviderID <= 0 {
			writeError(w, http.StatusBadRequest, "bad_request", "dns_provider_id must be a positive provider id")
			return false
		}
		prov, err := s.store.GetProviderByID(r.Context(), *node.DNSProviderID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("dns_provider_id references unknown provider %d", *node.DNSProviderID))
				return false
			}
			writeStoreError(w, err, "", "")
			return false
		}
		if prov.Category != "dns" {
			writeError(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("dns_provider_id provider %d has category %q, expected \"dns\"", *node.DNSProviderID, prov.Category))
			return false
		}
	}
	return true
}

func preparePatchNodeForCoreSwitch(node *store.Node, nextCore string, explicitConfigMode bool) {
	node.ConfigTemplateEnc = ""
	if !explicitConfigMode {
		node.ConfigMode = core.ConfigModeManaged
	}
	if nextCore == core.CoreTypeNone {
		node.CoreConfigJSON = "{}"
		node.ConfigMode = core.ConfigModeManaged
		node.CoreRunning = false
		node.LastCoreVersion = ""
		node.LastXrayVersion = ""
		node.LastConfigHash = ""
		node.ObservedConfigHash = ""
	}
}

func (s *Server) persistOfflineSwitchToNone(w http.ResponseWriter, r *http.Request, node *store.Node) bool {
	resetAt := time.Now().UTC()
	if node.LastSeenAt != nil {
		resetAt = *node.LastSeenAt
	}
	saved, err := s.store.PersistNodeCoreSwitch(r.Context(), node, store.NodeRuntimeStatus{
		LastSeenAt:         resetAt,
		ObservedConfigHash: "",
		CoreRunning:        false,
	})
	if err != nil {
		writeNodeMutationStoreError(w, err, "node not found", "node with this name already exists")
		return false
	}
	*node = *saved
	return true
}

func (s *Server) coordinatePatchCoreSwitch(
	w http.ResponseWriter,
	r *http.Request,
	prevNode store.Node,
	node *store.Node,
	explicitConfigMode bool,
) (persistedInSwitch bool, coreSwitched bool, ok bool) {
	prevCore := normalizeCoreTypeForDiff(prevNode.CoreType)
	nextCore := normalizeCoreTypeForDiff(node.CoreType)
	if prevCore == nextCore {
		return false, false, true
	}
	preparePatchNodeForCoreSwitch(node, nextCore, explicitConfigMode)
	if s.nodes == nil {
		if nextCore == core.CoreTypeNone {
			if !s.persistOfflineSwitchToNone(w, r, node) {
				return false, false, false
			}
			return true, true, true
		}
		return false, false, true
	}
	switchCtx, cancelSwitch := detachedTimeoutContext(r.Context(), postCommitSyncTimeout)
	defer cancelSwitch()
	if patchSwitcher, okPatch := s.nodes.(interface {
		SwitchNodeCoreWithPatchUnlocked(context.Context, store.Node) (*clustersync.CoreSwitchResult, error)
	}); okPatch {
		res, err := patchSwitcher.SwitchNodeCoreWithPatchUnlocked(switchCtx, *node)
		if err != nil {
			s.writePatchCoreSwitchError(w, node.ID, nextCore, err)
			return false, false, false
		}
		if res != nil && res.Node != nil {
			*node = *res.Node
		}
		return true, true, true
	}
	res, err := s.switchNodeCoreFallback(switchCtx, node.ID, nextCore)
	if err != nil {
		s.writePatchCoreSwitchError(w, node.ID, nextCore, err)
		return false, false, false
	}
	copyCoreSwitchRuntimeFields(node, res)
	return false, true, true
}

func (s *Server) switchNodeCoreFallback(ctx context.Context, nodeID int64, nextCore string) (*clustersync.CoreSwitchResult, error) {
	if unlocked, okUnlocked := s.nodes.(interface {
		SwitchNodeCoreUnlocked(context.Context, int64, string) (*clustersync.CoreSwitchResult, error)
	}); okUnlocked {
		return unlocked.SwitchNodeCoreUnlocked(ctx, nodeID, nextCore)
	}
	return s.nodes.SwitchNodeCore(ctx, nodeID, nextCore)
}

func copyCoreSwitchRuntimeFields(node *store.Node, res *clustersync.CoreSwitchResult) {
	if res == nil || res.Node == nil {
		return
	}
	node.CoreRunning = res.Node.CoreRunning
	node.InstalledCoresJSON = res.Node.InstalledCoresJSON
	node.LastSeenAt = res.Node.LastSeenAt
	node.LastCoreVersion = res.Node.LastCoreVersion
	node.LastXrayVersion = res.Node.LastXrayVersion
	node.LastConfigHash = res.Node.LastConfigHash
	node.ObservedConfigHash = res.Node.ObservedConfigHash
	node.LastError = res.Node.LastError
}

func (s *Server) writePatchCoreSwitchError(w http.ResponseWriter, nodeID int64, targetCore string, err error) {
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrConflict) || errors.Is(err, store.ErrInvalidInput) {
		writeNodeMutationStoreError(w, err, "node not found", "node with this name already exists")
		return
	}
	s.effectiveLogger().Warn("node core switch failed",
		"node_id", nodeID,
		"target_core", targetCore,
		"error", sanitizeReconcileDiagnosticText(err.Error(), maxReconcileLogRunes),
	)
	s.writeCoreSwitchError(w, err)
}

func (s *Server) rollbackPatchedCoreSwitch(ctx context.Context, prevNode store.Node, targetCore string) {
	prevCore := normalizeCoreTypeForDiff(prevNode.CoreType)
	if prevCore == normalizeCoreTypeForDiff(targetCore) {
		return
	}
	rbCtx, cancel := detachedTimeoutContext(ctx, postCommitSyncTimeout)
	defer cancel()
	if s.nodes != nil {
		var rbErr error
		if unlocked, okUnlocked := s.nodes.(interface {
			SwitchNodeCoreUnlocked(context.Context, int64, string) (*clustersync.CoreSwitchResult, error)
		}); okUnlocked {
			_, rbErr = unlocked.SwitchNodeCoreUnlocked(rbCtx, prevNode.ID, prevCore)
		} else {
			_, rbErr = s.nodes.SwitchNodeCore(rbCtx, prevNode.ID, prevCore)
		}
		if rbErr != nil {
			s.effectiveLogger().Warn("node patch core switch rollback failed",
				"node_id", prevNode.ID,
				"previous_core", prevCore,
				"target_core", targetCore,
				"error", sanitizeReconcileDiagnosticText(rbErr.Error(), maxReconcileLogRunes),
			)
		}
	}
	restored := prevNode
	_ = s.store.UpdateNode(rbCtx, &restored)
}

func normalizeNodeTransportForDiff(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		return topology.ClientTransportXHTTP
	}
	return t
}

func normalizeRealityModeForDiff(raw string) string {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return topology.RealityModeSelfSteal
	}
	return m
}

func nodeStructuralConfigChanged(prev, cur store.Node) (changed bool, transitFacingChanged bool) {
	transitFacingChanged = nodeTransitConfigChanged(prev, cur)
	changed = transitFacingChanged || nodeLocalConfigChanged(prev, cur)
	return changed, transitFacingChanged
}

func normalizeCoreTypeForDiff(raw string) string {
	ct := strings.ToLower(strings.TrimSpace(raw))
	if ct == "" {
		return core.CoreTypeXray
	}
	return ct
}

func normalizeConfigModeForDiff(raw string) string {
	cm := strings.ToLower(strings.TrimSpace(raw))
	if cm == "" {
		return core.ConfigModeManaged
	}
	return cm
}

func nodeTransitConfigChanged(prev, cur store.Node) bool {
	prevCore := normalizeCoreTypeForDiff(prev.CoreType)
	curCore := normalizeCoreTypeForDiff(cur.CoreType)
	if prevCore != curCore {
		return true
	}
	if prevCore != core.CoreTypeXray && !jsonStringsEqual(prev.CoreConfigJSON, cur.CoreConfigJSON) {
		return true
	}
	if prevCore == core.CoreTypeXray && xrayCoreTransitFieldsChanged(prev.CoreConfigJSON, cur.CoreConfigJSON) {
		return true
	}
	return nodeTransitIPOrTransportChanged(prev, cur) || nodeTransitKeysOrMuxChanged(prev, cur)
}

func nodeTransitIPOrTransportChanged(prev, cur store.Node) bool {
	return prev.TransitPort != cur.TransitPort ||
		normalizeNodeTransportForDiff(prev.TransitTransport) != normalizeNodeTransportForDiff(cur.TransitTransport) ||
		canonicalMonitorIP(prev.PublicIPv4) != canonicalMonitorIP(cur.PublicIPv4) ||
		canonicalMonitorIP(prev.PublicIPv6) != canonicalMonitorIP(cur.PublicIPv6) ||
		strings.TrimSpace(prev.PublicDomain) != strings.TrimSpace(cur.PublicDomain) ||
		canonicalMonitorIP(prev.WGIP) != canonicalMonitorIP(cur.WGIP)
}

func nodeTransitKeysOrMuxChanged(prev, cur store.Node) bool {
	return strings.TrimSpace(prev.RealitySNI) != strings.TrimSpace(cur.RealitySNI) ||
		strings.TrimSpace(prev.RealityPublicKey) != strings.TrimSpace(cur.RealityPublicKey) ||
		strings.TrimSpace(prev.RealityShortID) != strings.TrimSpace(cur.RealityShortID) ||
		prev.ExitSNIMux != cur.ExitSNIMux ||
		prev.DirectPort != cur.DirectPort
}

func xrayCoreTransitFieldsChanged(prevJSON, curJSON string) bool {
	if strings.TrimSpace(prevJSON) == strings.TrimSpace(curJSON) {
		return false
	}
	var prevCfg, curCfg core.XrayCoreConfig
	_ = json.Unmarshal([]byte(prevJSON), &prevCfg)
	_ = json.Unmarshal([]byte(curJSON), &curCfg)
	return string(projectXrayTransitConfigForDiff(prevCfg)) != string(projectXrayTransitConfigForDiff(curCfg))
}

func projectXrayTransitConfigForDiff(cfg core.XrayCoreConfig) []byte {
	normSec := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			return topology.SecurityModeReality
		}
		return s
	}
	normTransitTransport := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return topology.TransitTransportXHTTP
		}
		return s
	}
	b, _ := json.Marshal(struct {
		SecurityMode           string                         `json:"security_mode"`
		TLSSNI                 string                         `json:"tls_sni,omitempty"`
		TransitTransport       string                         `json:"transit_transport"`
		TransitPort            int                            `json:"transit_port,omitempty"`
		TransitSecurityMode    string                         `json:"transit_security_mode"`
		TransitTLSCertSource   string                         `json:"transit_tls_cert_source,omitempty"`
		TransitTLSChallenge    string                         `json:"transit_tls_acme_challenge,omitempty"`
		TransitTLSCertFile     string                         `json:"transit_tls_cert_file,omitempty"`
		TransitTLSKeyFile      string                         `json:"transit_tls_key_file,omitempty"`
		TransitSNI             string                         `json:"transit_sni,omitempty"`
		TransitALPN            []string                       `json:"transit_alpn,omitempty"`
		TransitNoneListenAddr  string                         `json:"transit_none_listen_addr,omitempty"`
		TransitCDNHost         string                         `json:"transit_cdn_host,omitempty"`
		TransitCDNPort         int                            `json:"transit_cdn_port,omitempty"`
		TransitXHTTPPath       string                         `json:"transit_xhttp_path,omitempty"`
		TransitXHTTPMode       string                         `json:"transit_xhttp_mode,omitempty"`
		TransitXHTTPHost       string                         `json:"transit_xhttp_host,omitempty"`
		TransitWSPath          string                         `json:"transit_ws_path,omitempty"`
		TransitWSHost          string                         `json:"transit_ws_host,omitempty"`
		TransitGRPCServiceName string                         `json:"transit_grpc_service_name,omitempty"`
		TransitHTTPUpgradePath string                         `json:"transit_httpupgrade_path,omitempty"`
		TransitHTTPUpgradeHost string                         `json:"transit_httpupgrade_host,omitempty"`
		ShortIDs               []string                       `json:"short_ids,omitempty"`
		TransitXMux            *core.XrayXMuxConfig           `json:"transit_xmux,omitempty"`
		Sockopt                *core.XraySockoptConfig        `json:"sockopt,omitempty"`
		ClientInbounds         []core.XrayClientInboundConfig `json:"client_inbounds,omitempty"`
	}{
		SecurityMode:           normSec(cfg.SecurityMode),
		TLSSNI:                 strings.ToLower(strings.TrimSpace(cfg.TLSSNI)),
		TransitTransport:       normTransitTransport(cfg.TransitTransport),
		TransitPort:            cfg.TransitPort,
		TransitSecurityMode:    normSec(cfg.TransitSecurityMode),
		TransitTLSCertSource:   strings.ToLower(strings.TrimSpace(cfg.TransitTLSCertSource)),
		TransitTLSChallenge:    strings.ToLower(strings.TrimSpace(cfg.TransitTLSACMEChallenge)),
		TransitTLSCertFile:     strings.TrimSpace(cfg.TransitTLSCertFile),
		TransitTLSKeyFile:      strings.TrimSpace(cfg.TransitTLSKeyFile),
		TransitSNI:             strings.ToLower(strings.TrimSpace(cfg.TransitSNI)),
		TransitALPN:            cfg.TransitALPN,
		TransitNoneListenAddr:  strings.TrimSpace(cfg.TransitNoneListenAddr),
		TransitCDNHost:         strings.ToLower(strings.TrimSpace(cfg.TransitCDNHost)),
		TransitCDNPort:         cfg.TransitCDNPort,
		TransitXHTTPPath:       cfg.TransitXHTTPPath,
		TransitXHTTPMode:       strings.ToLower(strings.TrimSpace(cfg.TransitXHTTPMode)),
		TransitXHTTPHost:       strings.ToLower(strings.TrimSpace(cfg.TransitXHTTPHost)),
		TransitWSPath:          cfg.TransitWSPath,
		TransitWSHost:          strings.ToLower(strings.TrimSpace(cfg.TransitWSHost)),
		TransitGRPCServiceName: strings.TrimSpace(cfg.TransitGRPCServiceName),
		TransitHTTPUpgradePath: cfg.TransitHTTPUpgradePath,
		TransitHTTPUpgradeHost: strings.ToLower(strings.TrimSpace(cfg.TransitHTTPUpgradeHost)),
		ShortIDs:               cfg.ShortIDs,
		TransitXMux:            cfg.TransitXMux,
		Sockopt:                cfg.Sockopt,
		ClientInbounds:         cfg.ClientInbounds,
	})
	return b
}

func nodeLocalConfigChanged(prev, cur store.Node) bool {
	return normalizeConfigModeForDiff(prev.ConfigMode) != normalizeConfigModeForDiff(cur.ConfigMode) ||
		!jsonStringsEqual(prev.CoreConfigJSON, cur.CoreConfigJSON) ||
		normalizeNodeTransportForDiff(prev.ClientTransport) != normalizeNodeTransportForDiff(cur.ClientTransport) ||
		normalizeRealityModeForDiff(prev.RealityMode) != normalizeRealityModeForDiff(cur.RealityMode) ||
		strings.TrimSpace(prev.RealityDest) != strings.TrimSpace(cur.RealityDest) ||
		prev.CoverTLSPort != cur.CoverTLSPort ||
		prev.DirectPort != cur.DirectPort ||
		prev.ExitSNIMux != cur.ExitSNIMux ||
		prev.RealityPrivateKeyEnc != cur.RealityPrivateKeyEnc ||
		prev.Enabled != cur.Enabled
}

// markNodePendingAfterPatch records audit metadata when structural node fields change
// on an enabled configured node without triggering a hidden core restart.
func (s *Server) markNodePendingAfterPatch(
	prevNode store.Node,
	node *store.Node,
	auditMeta map[string]any,
) bool {
	if node == nil || !node.Enabled || normalizeCoreTypeForDiff(node.CoreType) == core.CoreTypeNone {
		return false
	}
	changed, _ := nodeStructuralConfigChanged(prevNode, *node)
	if !changed {
		return false
	}
	if auditMeta != nil {
		auditMeta["pending_apply"] = true
	}
	return true
}

func (s *Server) ensureNodeChainsCompatible(w http.ResponseWriter, r *http.Request, node *store.Node) bool {
	allUsing, err := s.store.ListChainsUsingNode(r.Context(), node.ID, false)
	if err != nil {
		writeStoreError(w, err, "", "")
		return false
	}
	if len(allUsing) == 0 {
		return true
	}
	if reason, err := s.checkNodeClientInboundRefs(r.Context(), node, allUsing); err != nil {
		writeStoreError(w, err, "", "")
		return false
	} else if reason != "" {
		writeError(w, http.StatusConflict, "conflict", reason)
		return false
	}
	if reason, err := s.checkNodeTransitInboundRefs(node, allUsing); err != nil {
		writeStoreError(w, err, "", "")
		return false
	} else if reason != "" {
		writeError(w, http.StatusConflict, "conflict", reason)
		return false
	}
	chains := make([]store.Chain, 0, len(allUsing))
	for _, c := range allUsing {
		if c.Enabled {
			chains = append(chains, c)
		}
	}
	if len(chains) == 0 {
		return true
	}
	if !node.Enabled {
		writeError(w, http.StatusConflict, "conflict", fmt.Sprintf("cannot disable node while enabled chain %q uses it", chains[0].Name))
		return false
	}
	if reason := checkNodeEnabledChainAddressConflicts(node, chains); reason != "" {
		writeError(w, http.StatusConflict, "conflict", reason)
		return false
	}
	if err := s.validateCandidateClusterGraph(r.Context(), node); err != nil {
		writeError(w, http.StatusConflict, "conflict", err.Error())
		return false
	}
	return true
}

func checkNodeEnabledChainAddressConflicts(node *store.Node, chains []store.Chain) string {
	for _, c := range chains {
		hops := append([]store.ChainHop(nil), c.Hops...)
		slices.SortFunc(hops, func(a, b store.ChainHop) int {
			return cmp.Compare(a.HopOrder, b.HopOrder)
		})
		for i, h := range hops {
			if !h.IsNode() || h.NodeID == nil || *h.NodeID != node.ID {
				continue
			}
			if reason := checkNodeHopAddressConflict(node, c, h); reason != "" {
				return reason
			}
			if reason := checkNodeOutgoingHopAddressConflict(node, c.Name, hops, i); reason != "" {
				return reason
			}
		}
	}
	return ""
}

func (s *Server) ensureNodeMirrorPortsCompatible(w http.ResponseWriter, r *http.Request, candidate *store.Node) bool {
	if normalizeCoreTypeForDiff(candidate.CoreType) != core.CoreTypeXray {
		return true
	}
	mirrors, err := s.store.ListMirrors(r.Context(), store.MirrorFilter{NodeID: &candidate.ID})
	if err != nil {
		writeStoreError(w, err, "", "")
		return false
	}
	if len(mirrors) == 0 {
		return true
	}
	reg := s.coreRegistry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	inbounds, err := core.ResolveNodeClientInbounds(reg, core.NodeContextFromNode(storeNodeToGraphConfig(*candidate)))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return false
	}
	transitInbounds, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(storeNodeToGraphConfig(*candidate)))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return false
	}
	if msg := findDedicatedMirrorPortCollision(candidate, mirrors, inbounds, transitInbounds); msg != "" {
		writeError(w, http.StatusConflict, "conflict", msg)
		return false
	}
	return true
}

func findDedicatedMirrorPortCollision(
	candidate *store.Node,
	mirrors []store.SubscriptionMirror,
	inbounds []core.ClientInboundDescriptor,
	transitInbounds []core.TransitInboundDescriptor,
) string {
	transitPort := resolveCandidateTransitPort(candidate)
	for _, mir := range mirrors {
		if !mir.Enabled || mir.ListenMode != store.MirrorListenModeDedicatedPort {
			continue
		}
		if mir.ListenPort == transitPort {
			return fmt.Sprintf("mirror %q dedicated port %d collides with transit_port (%d)", mir.Domain, mir.ListenPort, transitPort)
		}
		if scope := findInboundPortOwner(inbounds, mir.ListenPort); scope != "" {
			return fmt.Sprintf("mirror %q dedicated port %d collides with client_inbound %q port %d", mir.Domain, mir.ListenPort, scope, mir.ListenPort)
		}
		if scope := findTransitInboundPortOwner(transitInbounds, mir.ListenPort); scope != "" {
			return fmt.Sprintf("mirror %q dedicated port %d collides with transit_inbound %q port %d", mir.Domain, mir.ListenPort, scope, mir.ListenPort)
		}
	}
	return ""
}

func findTransitInboundPortOwner(inbounds []core.TransitInboundDescriptor, port int) string {
	for _, tin := range inbounds {
		if !tin.IsDefault && tin.ListenPort == port {
			return tin.Tag
		}
	}
	return ""
}

func (s *Server) checkNodeTransitInboundRefs(candidate *store.Node, chains []store.Chain) (string, error) {
	reg := s.coreRegistry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	inbounds, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(storeNodeToGraphConfig(*candidate)))
	if err != nil {
		return "", err
	}
	for _, c := range chains {
		for _, h := range c.Hops {
			if !h.IsNode() || h.NodeID == nil || *h.NodeID != candidate.ID {
				continue
			}
			for _, rawTag := range []string{h.TransitInboundTag, h.FallbackTransitInboundTag} {
				tag := strings.TrimSpace(rawTag)
				if tag == "" {
					continue
				}
				desc, found := core.FindTransitInbound(inbounds, tag)
				if !found {
					return fmt.Sprintf("cannot remove or rename transit_inbound %q on node %q while chain %q references it", tag, candidate.Name, c.Name), nil
				}
				if !desc.Enabled {
					return fmt.Sprintf("cannot disable transit_inbound %q on node %q while chain %q references it", tag, candidate.Name, c.Name), nil
				}
			}
		}
	}
	return "", nil
}

func resolveCandidateTransitPort(candidate *store.Node) int {
	var xc core.XrayCoreConfig
	if raw := strings.TrimSpace(candidate.CoreConfigJSON); raw != "" && raw != "{}" {
		_ = json.Unmarshal([]byte(raw), &xc)
	}
	transitPort := candidate.TransitPort
	if xc.TransitPort > 0 {
		transitPort = xc.TransitPort
	}
	if transitPort <= 0 {
		return topology.DefaultTransitPort
	}
	return transitPort
}

func findInboundPortOwner(inbounds []core.ClientInboundDescriptor, port int) string {
	for _, inb := range inbounds {
		if inb.ListenPort == port {
			if inb.Tag == "" {
				return "primary"
			}
			return inb.Tag
		}
	}
	return ""
}

func (s *Server) checkNodeClientInboundRefs(ctx context.Context, candidate *store.Node, chains []store.Chain) (string, error) {
	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return "", err
	}
	prevByID := make(map[int64]store.Node, len(allNodes))
	candByID := make(map[int64]store.Node, len(allNodes)+1)
	for _, n := range allNodes {
		prevByID[n.ID] = n
		candByID[n.ID] = n
	}
	candByID[candidate.ID] = *candidate

	reg := s.coreRegistry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	inbounds, err := core.ResolveNodeClientInbounds(reg, core.NodeContextFromNode(storeNodeToGraphConfig(*candidate)))
	if err != nil {
		return "", err
	}

	isXray := core.NodeContextFromNode(storeNodeToGraphConfig(*candidate)).EffectiveCoreType() == core.CoreTypeXray
	for _, c := range chains {
		tag := strings.TrimSpace(c.ClientInboundTag)
		if resolveChainTerminatingNodeID(c.Hops, prevByID) != candidate.ID && resolveChainTerminatingNodeID(c.Hops, candByID) != candidate.ID {
			continue
		}
		if tag == "" {
			if isXray {
				if _, found := core.FindClientInbound(inbounds, ""); !found {
					return fmt.Sprintf("cannot disable primary client inbound on node %q while chain %q references it", candidate.Name, c.Name), nil
				}
			}
			continue
		}
		desc, found := core.FindClientInbound(inbounds, tag)
		if !found {
			return fmt.Sprintf("cannot remove or rename client_inbound %q on node %q while chain %q references it", tag, candidate.Name, c.Name), nil
		}
		if !desc.Enabled && c.Enabled && c.EgressMode != topology.ChainModeBlackhole {
			return fmt.Sprintf("cannot disable client_inbound %q on node %q while enabled chain %q references it", tag, candidate.Name, c.Name), nil
		}
	}
	return "", nil
}

func (s *Server) validateCandidateClusterGraph(ctx context.Context, candidate *store.Node) error {
	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return fmt.Errorf("failed to load cluster nodes: %w", err)
	}
	allChains, err := s.store.ListChains(ctx)
	if err != nil {
		return fmt.Errorf("failed to load cluster chains: %w", err)
	}
	reg := s.coreRegistry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	nodeConfigs := buildCandidateGraphNodes(allNodes, *candidate)

	chainConfigs := make([]topology.ChainConfig, 0, len(allChains))
	for _, c := range allChains {
		var gwID int64
		if c.GatewayID != nil {
			gwID = *c.GatewayID
		}
		cc := topology.ChainConfig{
			ID:               c.ID,
			Name:             c.Name,
			Label:            c.Label,
			EntryPort:        c.EntryPort,
			ClientInboundTag: c.ClientInboundTag,
			EgressMode:       c.EgressMode,
			GatewayID:        gwID,
			Enabled:          c.Enabled,
			Hops:             make([]topology.ChainHopConfig, len(c.Hops)),
		}
		for i, h := range c.Hops {
			kind := h.Kind
			if kind == "" {
				if h.IsGateway() {
					kind = topology.ChainHopKindGateway
				} else {
					kind = topology.ChainHopKindNode
				}
			}
			cc.Hops[i] = topology.ChainHopConfig{
				HopOrder:                  h.HopOrder,
				Kind:                      kind,
				NodeID:                    h.NodeIDValue(),
				GatewayID:                 h.GatewayIDValue(),
				TransitFamily:             h.TransitFamily,
				TransitInboundTag:         h.TransitInboundTag,
				FallbackTransitInboundTag: h.FallbackTransitInboundTag,
				TransitUUID:               h.TransitUUID,
			}
		}
		chainConfigs = append(chainConfigs, cc)
	}

	if _, err := core.CompileClusterWithOptions(reg, topology.ClusterState{
		Nodes:  nodeConfigs,
		Chains: chainConfigs,
	}, core.CompileOptions{}); err != nil {
		return fmt.Errorf("node change breaks active chain topology: %w", err)
	}
	return nil
}

func buildCandidateGraphNodes(allNodes []store.Node, candidate store.Node) []topology.NodeConfig {
	nodeConfigs := make([]topology.NodeConfig, 0, len(allNodes)+1)
	seen := false
	for _, n := range allNodes {
		if n.ID == candidate.ID {
			nodeConfigs = append(nodeConfigs, storeNodeToGraphConfig(candidate))
			seen = true
			continue
		}
		nodeConfigs = append(nodeConfigs, storeNodeToGraphConfig(n))
	}
	if !seen {
		nodeConfigs = append(nodeConfigs, storeNodeToGraphConfig(candidate))
	}
	return nodeConfigs
}

func storeNodeToGraphConfig(n store.Node) topology.NodeConfig {
	return topology.NodeConfig{
		ID:               n.ID,
		Name:             n.Name,
		CoreType:         normalizeCoreTypeForDiff(n.CoreType),
		CoreConfigJSON:   n.CoreConfigJSON,
		ConfigMode:       normalizeConfigModeForDiff(n.ConfigMode),
		PublicIPv4:       n.PublicIPv4,
		PublicIPv6:       n.PublicIPv6,
		PublicDomain:     n.PublicDomain,
		PublishIPv6:      n.PublishIPv6,
		WGIP:             n.WGIP,
		RealityMode:      n.RealityMode,
		RealitySNI:       n.RealitySNI,
		RealityDest:      n.RealityDest,
		CoverTLSPort:     n.CoverTLSPort,
		ExitSNIMux:       n.ExitSNIMux,
		DirectPort:       n.DirectPort,
		TransitPort:      n.TransitPort,
		ClientTransport:  n.ClientTransport,
		TransitTransport: n.TransitTransport,
		RealityPublicKey: n.RealityPublicKey,
		RealityShortID:   n.RealityShortID,
		HostLabelBase:    n.HostLabelBase,
		Enabled:          n.Enabled,
	}
}

func checkNodeOutgoingHopAddressConflict(node *store.Node, chainName string, hops []store.ChainHop, idx int) string {
	if idx+1 >= len(hops) {
		return ""
	}
	next := hops[idx+1]
	if next.HopOrder != hops[idx].HopOrder+1 || !next.IsNode() {
		return ""
	}
	switch next.TransitFamily {
	case topology.TransitFamilyIPv6:
		if strings.TrimSpace(node.PublicIPv6) == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses ipv6 transit from this node", chainName)
		}
	case topology.TransitFamilyIPv6Prefer, topology.TransitFamilyIPv4Prefer:
		if strings.TrimSpace(node.PublicIPv4) == "" {
			return fmt.Sprintf("cannot remove public_ipv4 while enabled chain %q uses %s transit from this node", chainName, next.TransitFamily)
		}
		if strings.TrimSpace(node.PublicIPv6) == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses %s transit from this node", chainName, next.TransitFamily)
		}
	}
	return ""
}

func nodeAllowsLoopbackOnlyHop0(node *store.Node, clientInboundTag string) bool {
	if node == nil {
		return false
	}
	coreType := strings.ToLower(strings.TrimSpace(node.CoreType))
	if coreType != "" && coreType != core.CoreTypeXray {
		return false
	}
	inbounds, err := core.ResolveNodeClientInbounds(core.DefaultRegistry(), core.NodeContextFromNode(storeNodeToGraphConfig(*node)))
	if err == nil {
		if desc, found := core.FindClientInbound(inbounds, clientInboundTag); found {
			if !strings.EqualFold(strings.TrimSpace(desc.SecurityMode), topology.SecurityModeNone) {
				return false
			}
			return strings.TrimSpace(desc.CDNHost) != "" || strings.TrimSpace(node.PublicDomain) != ""
		}
	}
	if strings.TrimSpace(clientInboundTag) != "" {
		return false
	}
	var cfg core.XrayCoreConfig
	if strings.TrimSpace(node.CoreConfigJSON) != "" {
		_ = json.Unmarshal([]byte(node.CoreConfigJSON), &cfg)
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.SecurityMode), topology.SecurityModeNone) {
		return false
	}
	return strings.TrimSpace(cfg.CDNHost) != "" || strings.TrimSpace(node.PublicDomain) != ""
}

func checkNodeHopAddressConflict(node *store.Node, c store.Chain, h store.ChainHop) string {
	chainName := c.Name
	if h.HopOrder == 0 {
		if node.PublicIPv4 == "" && node.PublicIPv6 == "" && !nodeAllowsLoopbackOnlyHop0(node, c.ClientInboundTag) {
			return fmt.Sprintf("cannot remove all public IPs while node is entry hop of enabled chain %q", chainName)
		}
		return ""
	}
	switch h.TransitFamily {
	case "", topology.TransitFamilyIPv4:
		if node.PublicIPv4 == "" {
			return fmt.Sprintf("cannot remove public_ipv4 while enabled chain %q uses ipv4 transit", chainName)
		}
	case topology.TransitFamilyIPv6:
		if node.PublicIPv6 == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses ipv6 transit", chainName)
		}
	case topology.TransitFamilyIPv6Prefer, topology.TransitFamilyIPv4Prefer:
		if node.PublicIPv4 == "" {
			return fmt.Sprintf("cannot remove public_ipv4 while enabled chain %q uses %s transit", chainName, h.TransitFamily)
		}
		if node.PublicIPv6 == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses %s transit", chainName, h.TransitFamily)
		}
	case topology.TransitFamilyWG0:
		if node.WGIP == "" {
			return fmt.Sprintf("cannot remove wg_ip while enabled chain %q uses wg0 transit", chainName)
		}
	}
	return ""
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	existing, err := s.store.GetNodeByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if !s.enforceRawConfigPolicy(w, ac, existing.ConfigMode, true) {
		return
	}
	if chains, cErr := s.store.ListChainsUsingNode(r.Context(), id, false); cErr != nil {
		writeStoreError(w, cErr, "", "")
		return
	} else if len(chains) > 0 {
		writeError(w, http.StatusConflict, "conflict", fmt.Sprintf("cannot delete node while referenced by chain %q", chains[0].Name))
		return
	}
	if err := s.store.DeleteNode(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "cannot delete node referenced by existing chain")
		return
	}
	s.maybeEvictNode(existing.ID, existing.AgentAddr)
	if s.tunnelStatus != nil {
		s.tunnelStatus.CloseNodeTunnel(existing.ID)
	}
	s.maybeResetMonitorTarget(existing.ID, existing.PublicIPv4)
	s.maybeResetMonitorTarget(existing.ID, existing.PublicIPv6)
	postCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelAudit()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "node.delete", "node", strconv.FormatInt(id, 10), nil)
	if s.mirrors != nil {
		s.mirrors.OnNodeChanged(postCtx, id)
	}
	if evictor, ok := s.tlsCerts.(interface {
		EvictNode(ctx context.Context, nodeID int64)
	}); ok {
		evictor.EvictNode(postCtx, id)
	}
	deletedNode := *existing
	deletedNode.Enabled = false
	s.publishNodeStatusFromModel("deleted", deletedNode, false, "")
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeNodeSync(w http.ResponseWriter, r *http.Request) {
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
	if _, err := s.store.GetNodeByID(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	syncCtx, cancelSync := detachedTimeoutContext(r.Context(), postCommitSyncTimeout)
	defer cancelSync()
	hash, err := s.nodes.SyncNode(syncCtx, id)

	auditCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelAudit()
	s.publishNodeActionStatusIfNeeded(auditCtx, id, err)
	if err != nil {
		if errors.Is(err, clustersync.ErrCoreNotConfigured) {
			writeError(w, http.StatusConflict, "core_not_configured", "node core is not configured")
			return
		}
		writeError(w, http.StatusBadGateway, "node_sync_failed", "failed to sync node configuration")
		return
	}
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.sync", "node", strconv.FormatInt(id, 10), map[string]any{
		"config_hash": hash,
	})
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, NodeSyncResponse{
		OK:         true,
		NodeID:     id,
		ConfigHash: hash,
	})
}

func (s *Server) routeNodeRestart(w http.ResponseWriter, r *http.Request) {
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
	if _, err := s.store.GetNodeByID(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	syncCtx, cancelSync := detachedTimeoutContext(r.Context(), postCommitSyncTimeout)
	defer cancelSync()
	ver, err := s.nodes.RestartNode(syncCtx, id)

	auditCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelAudit()
	s.publishNodeActionStatusIfNeeded(auditCtx, id, err)
	if err != nil {
		if errors.Is(err, clustersync.ErrCoreNotConfigured) {
			writeError(w, http.StatusConflict, "core_not_configured", "node core is not configured")
			return
		}
		writeError(w, http.StatusBadGateway, "node_restart_failed", "failed to restart node xray")
		return
	}
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.restart", "node", strconv.FormatInt(id, 10), map[string]any{
		"xray_version": ver,
	})
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, NodeRestartResponse{
		OK:          true,
		NodeID:      id,
		XrayVersion: ver,
	})
}

type nodeStatusEmitter interface {
	EmitsNodeStatus() bool
}

func (s *Server) nodeControllerEmitsStatus() bool {
	emitter, ok := s.nodes.(nodeStatusEmitter)
	return ok && emitter != nil && emitter.EmitsNodeStatus()
}

func (s *Server) publishPatchedNodeStatus(ctx context.Context, node store.Node) {
	if s.sseHub == nil || s.sseHub.ClientCount() == 0 {
		return
	}
	statusCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	xrayUp := false
	if node.Enabled {
		if latest, ok := s.latestMetricSample(statusCtx, node.ID, s.now()); ok {
			xrayUp = latest.XrayUp
		}
	}
	s.publishNodeStatusFromModel("updated", node, xrayUp, node.LastError)
}

func (s *Server) publishNodeActionStatusIfNeeded(ctx context.Context, nodeID int64, actionErr error) {
	if s.sseHub == nil || s.sseHub.ClientCount() == 0 || s.nodeControllerEmitsStatus() {
		return
	}
	statusCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	updated, err := s.store.GetNodeByID(statusCtx, nodeID)
	if err != nil || updated == nil {
		return
	}
	errMsg := updated.LastError
	if actionErr != nil && errMsg == "" {
		errMsg = actionErr.Error()
	}
	s.publishNodeStatusFromModel("updated", *updated, actionErr == nil && updated.Enabled, errMsg)
}

func (s *Server) publishNodeStatusFromModel(action string, node store.Node, xrayUp bool, lastErr string) {
	if s.sseHub == nil || s.sseHub.ClientCount() == 0 {
		return
	}
	var lastSeen *time.Time
	if node.LastSeenAt != nil {
		t := *node.LastSeenAt
		lastSeen = &t
	}
	s.sseHub.PublishNodeStatus(SSENodeStatusEvent{
		TS:              s.now().UTC().Unix(),
		Action:          action,
		NodeID:          node.ID,
		Name:            node.Name,
		Enabled:         node.Enabled,
		XrayUp:          xrayUp,
		LastSeenAt:      lastSeen,
		LastXrayVersion: node.LastXrayVersion,
		LastError:       SanitizeSSEText(lastErr, defaultSanitizedSSERunes),
	})
}

func (s *Server) routeUsers(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListUsers(w, r)
	case http.MethodPost:
		s.handleCreateUser(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !isValidAccountStatus(status) {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid status filter")
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	users, err := s.store.ListUsers(r.Context(), store.UserFilter{
		Status: status,
	})
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	userConnectedIPs := s.resolveUserConnectedIPs(r.Context())

	items := make([]UserDTO, 0, len(users))
	for _, u := range users {
		if !matchesUserSearch(u, search) {
			continue
		}
		dto := userSummaryToDTO(u)
		if u.Status == topology.UserStatusActive && len(userConnectedIPs) > 0 {
			dto.ConnectedIP = userConnectedIPs[u.ID]
		}
		items = append(items, dto)
	}
	writeList(w, items)
}

func (s *Server) snapshotConnectedIPs() map[string]string {
	if s.connectedIPs == nil {
		return nil
	}
	return s.connectedIPs.SnapshotConnectedIPs()
}

func (s *Server) resolveUserConnectedIPs(ctx context.Context) map[int64]string {
	onlineByEmail := s.snapshotConnectedIPs()
	if len(onlineByEmail) == 0 {
		return nil
	}
	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{Status: topology.UserStatusActive})
	if err != nil {
		return nil
	}
	byUser := make(map[int64]string)
	for _, sub := range subs {
		if sub.UserStatus != topology.UserStatusActive {
			continue
		}
		if _, already := byUser[sub.UserID]; already {
			continue
		}
		if ip := onlineByEmail[sub.XrayEmail]; ip != "" {
			byUser[sub.UserID] = ip
		}
	}
	return byUser
}

func matchesUserSearch(u store.UserSummary, search string) bool {
	if search == "" {
		return true
	}
	q := strings.ToLower(search)
	return strings.Contains(strings.ToLower(u.Username), q) ||
		strings.Contains(strings.ToLower(u.DisplayName), q) ||
		strings.Contains(strings.ToLower(u.TelegramID), q)
}

func validateOptionalText(raw string, maxRunes int, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > maxRunes || hasControlChars(trimmed) {
		return "", fmt.Errorf("invalid %s", field)
	}
	return trimmed, nil
}

func buildUserFromCreateRequest(req createUserRequest) (*store.User, error) {
	username, err := validateVPNUsername(req.Username)
	if err != nil {
		return nil, err
	}
	displayName, err := validateOptionalText(req.DisplayName, 128, "display_name")
	if err != nil {
		return nil, err
	}
	telegramID, err := validateOptionalText(req.TelegramID, 64, "telegram_id")
	if err != nil {
		return nil, err
	}
	status := defaultTrimmedString(req.Status, topology.UserStatusActive)
	if !isValidAccountStatus(status) {
		return nil, errors.New("invalid user status")
	}
	note, err := validateOptionalText(req.Note, 512, "note")
	if err != nil {
		return nil, err
	}
	return &store.User{
		Username:    username,
		DisplayName: displayName,
		TelegramID:  telegramID,
		Status:      status,
		Note:        note,
	}, nil
}

func buildSubscriptionFromSpec(spec subscriptionSpec) (*store.Subscription, error) {
	name, err := validateSubscriptionName(spec.Name)
	if err != nil {
		return nil, err
	}
	status := defaultTrimmedString(spec.Status, topology.UserStatusActive)
	if !isValidSubscriptionStatus(status) {
		return nil, errors.New("invalid subscription status")
	}
	strategy := defaultTrimmedString(spec.TrafficResetStrategy, "none")
	if !isValidTrafficResetStrategy(strategy) {
		return nil, errors.New("invalid traffic_reset_strategy")
	}
	if spec.TrafficLimitBytes < 0 {
		return nil, errors.New("traffic_limit_bytes must be >= 0")
	}
	note, err := validateOptionalText(spec.Note, 512, "note")
	if err != nil {
		return nil, err
	}
	return &store.Subscription{
		Name:                 name,
		Status:               status,
		TrafficLimitBytes:    spec.TrafficLimitBytes,
		TrafficUsedBytes:     0,
		TrafficResetStrategy: strategy,
		ExpireAt:             spec.ExpireAt.Value,
		Note:                 note,
	}, nil
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createUserRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	user, err := buildUserFromCreateRequest(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	ctx := r.Context()
	subSpec, explicitChainIDs, chainByID, ok := s.prepareInitialSubscriptionForUser(w, r, user, req.InitialSubscription)
	if !ok {
		return
	}
	if subSpec != nil {
		err = s.store.CreateUserWithSubscription(ctx, user, subSpec)
	} else {
		err = s.store.CreateUser(ctx, user)
	}
	if err != nil {
		writeStoreError(w, err, "", "user with this username already exists")
		return
	}
	if !s.finalizeInitialSubscriptionChains(ctx, w, subSpec, req.InitialSubscription, explicitChainIDs, chainByID) {
		return
	}

	detail, err := s.buildUserDetailDTO(ctx, user.ID)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}

	auditMeta := map[string]any{
		"username":                 user.Username,
		"status":                   user.Status,
		"has_initial_subscription": subSpec != nil,
	}
	if subSpec != nil && user.Status == topology.UserStatusActive && subSpec.Status == topology.UserStatusActive {
		s.maybeSyncUsersLive(w, r, "user.create", user.ID, auditMeta)
	}
	auditCtx, cancelAudit := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelAudit()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "user.create", "user", strconv.FormatInt(user.ID, 10), auditMeta)
	writeJSON(w, http.StatusCreated, detail)
}

func (s *Server) prepareInitialSubscriptionForUser(
	w http.ResponseWriter,
	r *http.Request,
	user *store.User,
	spec *subscriptionSpec,
) (*store.Subscription, []int64, map[int64]store.Chain, bool) {
	if spec == nil {
		return nil, nil, nil, true
	}
	subSpec, err := buildSubscriptionFromSpec(*spec)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return nil, nil, nil, false
	}
	var (
		explicitChainIDs []int64
		chainByID        map[int64]store.Chain
	)
	if spec.ChainIDs != nil {
		explicitChainIDs, chainByID, err = s.validateExplicitChainIDs(r.Context(), spec.ChainIDs)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return nil, nil, nil, false
		}
	}
	if err := s.populateSubscriptionCredentials(r, user, subSpec); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return nil, nil, nil, false
	}
	return subSpec, explicitChainIDs, chainByID, true
}

func (s *Server) finalizeInitialSubscriptionChains(
	ctx context.Context,
	w http.ResponseWriter,
	subSpec *store.Subscription,
	spec *subscriptionSpec,
	explicitChainIDs []int64,
	chainByID map[int64]store.Chain,
) bool {
	if subSpec == nil || spec.ChainIDs == nil {
		return true
	}
	if err := s.applyExplicitSubscriptionChains(ctx, subSpec, explicitChainIDs, chainByID); err != nil {
		writeStoreError(w, err, "", "")
		return false
	}
	return true
}

func (s *Server) routeUserByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid user id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		detail, err := s.buildUserDetailDTO(r.Context(), id)
		if err != nil {
			writeStoreError(w, err, "user not found", "")
			return
		}
		if !auth.RoleAtLeast(ac.Admin.Role, auth.RoleOperator) {
			for i := range detail.Subscriptions {
				detail.Subscriptions[i] = maskSubscriptionDTOForViewer(detail.Subscriptions[i])
			}
		}
		writeJSON(w, http.StatusOK, detail)
	case http.MethodPatch:
		s.handlePatchUser(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteUser(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) buildUserDetailDTO(ctx context.Context, userID int64) (UserDetailDTO, error) {
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return UserDetailDTO{}, err
	}
	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{UserID: &userID})
	if err != nil {
		return UserDetailDTO{}, err
	}
	subDTOs, err := s.hydrateSubscriptionDTOs(ctx, subs)
	if err != nil {
		return UserDetailDTO{}, err
	}
	var activeCount int
	var totalUsed, totalLimit int64
	var connectedIP string
	for i, subRec := range subs {
		if u.Status == topology.UserStatusActive && subRec.Status == topology.UserStatusActive {
			activeCount++
			if connectedIP == "" && i < len(subDTOs) && subDTOs[i].ConnectedIP != "" {
				connectedIP = subDTOs[i].ConnectedIP
			}
		}
		totalUsed += subRec.TrafficUsedBytes
		totalLimit += subRec.TrafficLimitBytes
	}
	return UserDetailDTO{
		UserDTO: UserDTO{
			ID:                       u.ID,
			Username:                 u.Username,
			DisplayName:              u.DisplayName,
			TelegramID:               u.TelegramID,
			Status:                   u.Status,
			Note:                     u.Note,
			SubscriptionsCount:       len(subs),
			ActiveSubscriptionsCount: activeCount,
			TotalTrafficUsedBytes:    totalUsed,
			TotalTrafficLimitBytes:   totalLimit,
			ConnectedIP:              connectedIP,
			CreatedAt:                u.CreatedAt,
			UpdatedAt:                u.UpdatedAt,
		},
		Subscriptions: subDTOs,
	}, nil
}

func applyPatchUserIdentity(user *store.User, req patchUserRequest) error {
	if req.Username != nil {
		username, err := validateVPNUsername(*req.Username)
		if err != nil {
			return err
		}
		user.Username = username
	}
	if req.DisplayName != nil {
		displayName, err := validateOptionalText(*req.DisplayName, 128, "display_name")
		if err != nil {
			return err
		}
		user.DisplayName = displayName
	}
	if req.TelegramID != nil {
		telegramID, err := validateOptionalText(*req.TelegramID, 64, "telegram_id")
		if err != nil {
			return err
		}
		user.TelegramID = telegramID
	}
	if req.Status != nil {
		st := strings.TrimSpace(*req.Status)
		if !isValidAccountStatus(st) {
			return errors.New("invalid user status")
		}
		user.Status = st
	}
	if req.Note != nil {
		note, err := validateOptionalText(*req.Note, 512, "note")
		if err != nil {
			return err
		}
		user.Note = note
	}
	return nil
}

func (s *Server) handlePatchUser(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchUserRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	ctx := r.Context()
	user, err := s.store.GetUserByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	prevStatus := user.Status

	if err := applyPatchUserIdentity(user, req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.UpdateUser(ctx, user); err != nil {
		writeStoreError(w, err, "user not found", "user with this username already exists")
		return
	}
	detail, err := s.buildUserDetailDTO(ctx, user.ID)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}

	auditMeta := map[string]any{
		"username": user.Username,
		"status":   user.Status,
	}
	if prevStatus == topology.UserStatusActive && user.Status != topology.UserStatusActive {
		for _, subDTO := range detail.Subscriptions {
			s.invalidateMirrorTokenCache(subDTO.SubToken)
		}
	}
	if prevStatus != user.Status && hasStatusActiveSubscription(detail.Subscriptions) {
		s.maybeSyncUsersLive(w, r, "user.update", user.ID, auditMeta)
	}
	auditCtx, cancelAudit := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelAudit()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "user.update", "user", strconv.FormatInt(user.ID, 10), auditMeta)
	writeJSON(w, http.StatusOK, detail)
}

func hasStatusActiveSubscription(subs []SubscriptionDTO) bool {
	for _, subRec := range subs {
		if subRec.Status == topology.UserStatusActive {
			return true
		}
	}
	return false
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	ctx := r.Context()
	existing, err := s.store.GetUserByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	hadActiveSubs := false
	userSubs, listErr := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{UserID: &id})
	if listErr == nil && existing.Status == topology.UserStatusActive {
		for _, subRec := range userSubs {
			if subRec.Status == topology.UserStatusActive {
				hadActiveSubs = true
				break
			}
		}
	}
	if err := s.store.DeleteUser(ctx, id); err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	auditMeta := map[string]any{
		"username": existing.Username,
	}
	for _, subRec := range userSubs {
		s.invalidateMirrorTokenCache(subRec.SubToken)
	}
	if hadActiveSubs {
		s.maybeSyncUsersLive(w, r, "user.delete", id, auditMeta)
	}
	auditCtx, cancelAudit := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelAudit()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "user.delete", "user", strconv.FormatInt(id, 10), auditMeta)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

type liveUserSyncer interface {
	SyncUsersLive(ctx context.Context) error
}

type nodeClientEvictor interface {
	EvictNodeClient(addr string)
}

type nodeByIDEvictor interface {
	EvictNode(nodeID int64, addr string)
}

func (s *Server) maybeEvictNode(nodeID int64, addr string) {
	if s.nodes == nil {
		return
	}
	if evictor, ok := s.nodes.(nodeByIDEvictor); ok {
		evictor.EvictNode(nodeID, addr)
		return
	}
	s.maybeEvictNodeClient(addr)
}

func (s *Server) maybeEvictNodeClient(addr string) {
	if s.nodes == nil || strings.TrimSpace(addr) == "" {
		return
	}
	if evictor, ok := s.nodes.(nodeClientEvictor); ok {
		evictor.EvictNodeClient(addr)
	}
}

func (s *Server) maybeResetMonitorTarget(nodeID int64, ip string) {
	if s.resetMonitorTarget == nil || nodeID <= 0 {
		return
	}
	canon := canonicalMonitorIP(ip)
	if canon == "" {
		return
	}
	s.resetMonitorTarget(nodeID, canon)
}

func canonicalMonitorIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil && addr.IsValid() && addr.Zone() == "" {
		return addr.Unmap().String()
	}
	return trimmed
}

// maybeSyncUsersLive invokes SyncUsersLive on s.nodes when the wired NodeController
// supports live user synchronization. Sync failures are logged and surfaced via
// X-Waygate-Sync-Warning and audit metadata without rolling back the persisted DB mutation.
func (s *Server) maybeSyncUsersLive(w http.ResponseWriter, r *http.Request, action string, userID int64, auditMeta map[string]any) {
	if s.nodes == nil {
		return
	}
	syncer, ok := s.nodes.(liveUserSyncer)
	if !ok {
		return
	}
	syncCtx, cancel := detachedTimeoutContext(r.Context(), postCommitSyncTimeout)
	defer cancel()
	if err := syncer.SyncUsersLive(syncCtx); err != nil {
		slog.WarnContext(syncCtx, "live user sync failed after user mutation",
			slog.String("action", action),
			slog.Int64("user_id", userID),
			slog.String("error", err.Error()),
		)
		w.Header().Set("X-Waygate-Sync-Warning", "live user sync failed")
		if auditMeta != nil {
			auditMeta["live_sync_ok"] = false
		}
		return
	}
	if auditMeta != nil {
		auditMeta["live_sync_ok"] = true
	}
	s.publishClusterPendingUpdated()
}

func (s *Server) validateNodeModel(ctx context.Context, n *store.Node) error {
	if err := s.validateNodeBasics(n); err != nil {
		return err
	}
	if err := validateNodePublicIPs(n); err != nil {
		return err
	}
	if err := s.validateNodeProviderBindings(ctx, n); err != nil {
		return err
	}
	if normalizeCoreTypeForDiff(n.CoreType) == core.CoreTypeXray {
		if err := s.validateNodeReality(ctx, n); err != nil {
			return err
		}
	}
	if s.tlsCerts != nil && n != nil && normalizeConfigModeForDiff(n.ConfigMode) != core.ConfigModeRaw {
		if err := s.tlsCerts.ValidateNodeManagedTLSCerts(ctx, *n); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) reconcileNodeTLSCertsBestEffort(ctx context.Context, node store.Node, op string) {
	if s == nil || s.tlsCerts == nil || node.ID <= 0 {
		return
	}
	if _, _, err := s.tlsCerts.ReconcileNodeDesiredCerts(ctx, node); err != nil {
		s.effectiveLogger().WarnContext(ctx, "reconcile managed tls certs after node "+op+" failed",
			slog.Int64("node_id", node.ID),
			slog.String("node_name", node.Name),
			slog.String("err", err.Error()),
		)
	}
}

func isValidOptionalPort(p int) bool {
	return p >= 0 && p <= 65535
}

func (s *Server) validateNodeBasics(n *store.Node) error {
	if _, err := validateSafeName(n.Name, 128, "name"); err != nil {
		return err
	}
	if err := validateNodeConnectionModeAndAddr(n); err != nil {
		return err
	}

	drv, err := s.validateNodeCoreAndMode(n)
	if err != nil {
		return err
	}
	if !isValidOptionalPort(n.CoverTLSPort) || !isValidOptionalPort(n.DirectPort) || !isValidOptionalPort(n.TransitPort) {
		return errors.New("node ports must be within 0..65535")
	}
	if utf8.RuneCountInString(n.HostLabelBase) > 64 || hasControlChars(n.HostLabelBase) {
		return errors.New("invalid host_label_base")
	}
	if n.CoreType == core.CoreTypeXray {
		if err := validateNodeXrayTransports(n); err != nil {
			return err
		}
	}
	// When node is managed and has a configured core driver, run driver ValidateNode check.
	// (Raw/template payloads are managed via /config; core_type=none has no driver.)
	if drv != nil && n.ConfigMode == core.ConfigModeManaged {
		return drv.ValidateNode(core.NodeContext{
			Node:           storeNodeToGraphConfig(*n),
			CoreType:       n.CoreType,
			CoreConfigJSON: n.CoreConfigJSON,
			ConfigMode:     n.ConfigMode,
		})
	}
	return nil
}

func validateNodeConnectionModeAndAddr(n *store.Node) error {
	if n.ConnectionMode == "" {
		n.ConnectionMode = store.NodeConnectionModeDirect
	}
	if n.ConnectionMode != store.NodeConnectionModeDirect && n.ConnectionMode != store.NodeConnectionModeReverse {
		return errors.New("connection_mode must be 'direct' or 'reverse'")
	}
	if n.ConnectionMode == store.NodeConnectionModeReverse && strings.TrimSpace(n.AgentID) == "" {
		return errors.New("reverse-tunnel nodes must be enrolled via join token")
	}
	if n.ConnectionMode == store.NodeConnectionModeDirect || strings.TrimSpace(n.AgentAddr) != "" {
		canonAddr, err := validateAgentAddr(n.AgentAddr)
		if err != nil {
			return err
		}
		n.AgentAddr = canonAddr
	}
	return nil
}

func (s *Server) validateNodeCoreAndMode(n *store.Node) (core.CoreDriver, error) {
	coreType := normalizeCoreTypeForDiff(n.CoreType)
	n.CoreType = coreType
	configMode := normalizeConfigModeForDiff(n.ConfigMode)
	n.ConfigMode = configMode
	if configMode != core.ConfigModeManaged && configMode != core.ConfigModeTemplate && configMode != core.ConfigModeRaw {
		return nil, errors.New("config_mode must be 'managed', 'template', or 'raw'")
	}
	if coreType == core.CoreTypeNone {
		if configMode != core.ConfigModeManaged {
			return nil, errors.New("config_mode must be 'managed' when core_type is 'none'")
		}
		if err := ensureEmptyCoreConfigForNone(n.CoreConfigJSON); err != nil {
			return nil, err
		}
		n.CoreConfigJSON = "{}"
		return nil, nil
	}

	reg := s.coreRegistry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	drv, ok := reg.Get(coreType)
	if !ok {
		return nil, fmt.Errorf("unsupported core_type %q", coreType)
	}
	normCoreJSON, err := drv.NormalizeCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return nil, err
	}
	n.CoreConfigJSON = normCoreJSON
	return drv, nil
}

func ensureEmptyCoreConfigForNone(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		return errors.New("core_config must be an empty JSON object when core_type is 'none'")
	}
	if len(obj) > 0 {
		return errors.New("core_config must be empty when core_type is 'none'")
	}
	return nil
}

func validateNodeXrayTransports(n *store.Node) error {
	clientTransport, err := topology.NormalizeClientTransport(n.ClientTransport)
	if err != nil {
		return errors.New("client_transport must be 'xhttp' or 'vision'")
	}
	n.ClientTransport = clientTransport
	transitTransport, err := topology.NormalizeTransitTransport(n.TransitTransport)
	if err != nil {
		return errors.New("transit_transport must be 'xhttp' or 'vision'")
	}
	n.TransitTransport = transitTransport
	return nil
}

func validateOptionalPublicEndpoints(rawIPv4, rawIPv6, rawDomain string) (ipv4, ipv6, domain string, err error) {
	if rawIPv4 != "" {
		ip, ipErr := ipmgmt.ValidatePublicIPFamily(rawIPv4, ipmgmt.FamilyIPv4)
		if ipErr != nil {
			return "", "", "", errors.New("invalid public_ipv4")
		}
		ipv4 = ip.String()
	}
	if rawIPv6 != "" {
		ip, ipErr := ipmgmt.ValidatePublicIPFamily(rawIPv6, ipmgmt.FamilyIPv6)
		if ipErr != nil {
			return "", "", "", errors.New("invalid public_ipv6")
		}
		ipv6 = ip.String()
	}
	if rawDomain != "" {
		normDomain, domErr := topology.ValidatePublicDomain(rawDomain)
		if domErr != nil {
			return "", "", "", errors.New("invalid public_domain")
		}
		domain = normDomain
	}
	return ipv4, ipv6, domain, nil
}

func validateNodePublicIPs(n *store.Node) error {
	ipv4, ipv6, domain, err := validateOptionalPublicEndpoints(n.PublicIPv4, n.PublicIPv6, n.PublicDomain)
	if err != nil {
		return err
	}
	n.PublicIPv4 = ipv4
	n.PublicIPv6 = ipv6
	n.PublicDomain = domain
	if err := topology.ValidateWGIP(n.WGIP); err != nil {
		return errors.New("invalid wg_ip")
	}
	return nil
}

func (s *Server) validateNodeReality(ctx context.Context, n *store.Node) error {
	if n.RealityMode != topology.RealityModeSelfSteal && n.RealityMode != topology.RealityModeExternal {
		return errors.New("reality_mode must be 'self_steal' or 'external'")
	}
	if n.RealitySNI != "" {
		if err := topology.ValidateSNI(n.RealitySNI); err != nil {
			return errors.New("invalid reality_sni")
		}
	}
	if err := validateShortID(n.RealityShortID); err != nil {
		return err
	}
	if n.RealityMode == topology.RealityModeExternal && n.RealityDest == "" {
		return errors.New("reality_dest is required when reality_mode is 'external'")
	}
	dests := topology.CollectNodeExternalRealityDests(storeNodeToGraphConfig(*n))
	if len(dests) == 0 {
		return nil
	}
	clusterIPs, err := s.collectClusterIPs(ctx, n)
	if err != nil {
		return errors.New("failed to verify cluster IPs for external reality_dest")
	}
	for _, dest := range dests {
		if err := topology.ValidateExternalDestWithResolver(ctx, dest, clusterIPs, s.resolveIPs); err != nil {
			return errors.New("invalid external reality_dest")
		}
	}
	return nil
}

func validateAndApplyRealityPrivateKey(privKeyRaw string, pubKeyProvided bool, node *store.Node) (string, error) {
	privKey := strings.TrimSpace(privKeyRaw)
	if privKey == "" {
		return "", nil
	}
	derivedPub, err := xray.DeriveRealityPublicKey(privKey)
	if err != nil {
		return "", errors.New("invalid reality_private_key: must be a 43-character raw base64url X25519 private key")
	}
	if !pubKeyProvided || node.RealityPublicKey == "" {
		node.RealityPublicKey = derivedPub
	} else if node.RealityPublicKey != derivedPub {
		return "", errors.New("reality_public_key does not match reality_private_key")
	}
	return privKey, nil
}

func (s *Server) collectClusterIPs(ctx context.Context, extra *store.Node) ([]netip.Addr, error) {
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	cfgs := make([]topology.NodeConfig, 0, len(nodes)+1)
	for _, n := range nodes {
		cfgs = append(cfgs, topology.NodeConfig{
			PublicIPv4: n.PublicIPv4,
			PublicIPv6: n.PublicIPv6,
		})
	}
	if extra != nil {
		cfgs = append(cfgs, topology.NodeConfig{
			PublicIPv4: extra.PublicIPv4,
			PublicIPv6: extra.PublicIPv6,
		})
	}
	return topology.CollectClusterIPs(cfgs), nil
}

func validateVPNUsername(raw string) (string, error) {
	u, err := validateSafeName(raw, 64, "username")
	if err != nil {
		return "", err
	}
	lower := strings.ToLower(u)
	if lower == "egress" || strings.HasPrefix(lower, "egress-") ||
		lower == "transit" || strings.HasPrefix(lower, "transit-") ||
		lower == "chain" || strings.HasPrefix(lower, "chain-") {
		return "", errors.New("username is reserved for transit accounts")
	}
	return u, nil
}

// validateAgentAddr validates a node's agent_addr fail-closed: it accepts canonical
// literal IPv4/IPv6 host:port (loopback, RFC 1918, ULA, CGNAT, or public — rejecting
// wildcards, multicast, link-local, zoned, and IPv4-mapped forms) or valid RFC 1123
// DNS hostnames (normalized to lowercase), matching internal/sync and agent mTLS SAN
// verification expectations.
func validateAgentAddr(addr string) (string, error) {
	host, portStr, err := validateAgentAddrSyntax(addr)
	if err != nil {
		return "", err
	}
	canonHost, err := validateAgentAddrHost(addr, host)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(canonHost, portStr), nil
}

func validateAgentAddrSyntax(addr string) (string, string, error) {
	if addr == "" || strings.TrimSpace(addr) != addr || strings.ContainsAny(addr, " \t\r\n/\\@?#%") || strings.Contains(addr, "://") {
		return "", "", errors.New("agent_addr must be canonical host:port without scheme, zone, or path")
	}
	if hasStrictControlChars(addr) {
		return "", "", errors.New("agent_addr contains control characters")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return "", "", errors.New("agent_addr must be valid host:port")
	}
	if err := validatePortString(portStr); err != nil {
		return "", "", errors.New("agent_addr has invalid port")
	}
	return host, portStr, nil
}

func validateAgentAddrHost(addr, host string) (string, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return validateAgentAddrIP(addr, ip)
	}
	if strings.HasPrefix(addr, "[") || strings.ContainsAny(host, ":[]") {
		return "", errors.New("agent_addr host must be a valid literal IP or RFC 1123 DNS hostname")
	}
	return validateAgentAddrDNS(host)
}

func validateAgentAddrIP(addr string, ip netip.Addr) (string, error) {
	if !ip.IsValid() || ip.Zone() != "" || ip.Is4In6() {
		return "", errors.New("agent_addr must use a canonical IPv4 or IPv6 literal without zone or IPv4-mapped form")
	}
	if ip.Is4() && strings.HasPrefix(addr, "[") {
		return "", errors.New("agent_addr IPv4 literal must not be bracketed")
	}
	if ip.Is6() && strings.ContainsRune(addr, '.') {
		return "", errors.New("agent_addr IPv6 literal must use canonical hex notation")
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return "", errors.New("agent_addr cannot be wildcard, link-local, or multicast IP")
	}
	return ip.String(), nil
}

func validateAgentAddrDNS(host string) (string, error) {
	if len(host) == 0 || len(host) > 253 {
		return "", errors.New("agent_addr hostname length must be 1..253")
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", errors.New("agent_addr hostname must not start or end with '.'")
	}
	// Validate strict ASCII before lowercasing so Unicode case-folding characters
	// such as U+212A (Kelvin sign) cannot normalize into ASCII letters.
	if !allBytesIn(host, isRawAgentDNSHostChar) {
		return "", errors.New("agent_addr hostname contains invalid characters")
	}
	lower := strings.ToLower(host)
	labels := strings.Split(lower, ".")
	allNumeric := true
	for _, lbl := range labels {
		numeric, err := validateAgentDNSLabel(lbl)
		if err != nil {
			return "", err
		}
		if !numeric {
			allNumeric = false
		}
	}
	if allNumeric {
		return "", errors.New("agent_addr numeric IP-like hostnames are forbidden")
	}
	last := labels[len(labels)-1]
	if isNumericAgentDNSLabel(last) || !hasLowerASCIIAlpha(last) {
		return "", errors.New("agent_addr hostname final label must contain an ASCII letter and not be numeric")
	}
	return lower, nil
}

func validateAgentDNSLabel(lbl string) (bool, error) {
	if len(lbl) == 0 || len(lbl) > 63 {
		return false, errors.New("agent_addr hostname label length must be 1..63")
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return false, errors.New("agent_addr hostname label must not start or end with '-'")
	}
	for i := 0; i < len(lbl); i++ {
		if !isAgentDNSLabelChar(lbl[i]) {
			return false, errors.New("agent_addr hostname contains invalid characters")
		}
	}
	return isNumericAgentDNSLabel(lbl), nil
}

func isNumericAgentDNSLabel(lbl string) bool {
	if lbl == "" {
		return false
	}
	if strings.HasPrefix(lbl, "0x") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		})
	}
	if strings.HasPrefix(lbl, "0o") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return c >= '0' && c <= '7'
		})
	}
	if strings.HasPrefix(lbl, "0b") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return c == '0' || c == '1'
		})
	}
	return allBytesIn(lbl, func(c byte) bool {
		return c >= '0' && c <= '9'
	})
}

func allBytesIn(s string, pred func(byte) bool) bool {
	for i := 0; i < len(s); i++ {
		if !pred(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func isAgentDNSLabelChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
}

func isRawAgentDNSHostChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.'
}

func hasLowerASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'a' && s[i] <= 'z' {
			return true
		}
	}
	return false
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func validateShortID(sid string) error {
	if sid == "" {
		return nil
	}
	if len(sid) > 16 || len(sid)%2 != 0 {
		return errors.New("reality_short_id must be even-length hex up to 16 characters")
	}
	for i := 0; i < len(sid); i++ {
		if !isHexByte(sid[i]) {
			return errors.New("reality_short_id must be valid hex")
		}
	}
	return nil
}

func isSafeNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
		r == '_' || r == '-' || r == '.' || r == '@'
}

func validateSafeName(raw string, maxLen int, field string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) < 1 || len(s) > maxLen {
		return "", fmt.Errorf("%s length must be 1..%d", field, maxLen)
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", fmt.Errorf("%s must not contain spaces or control characters", field)
		}
		if !isSafeNameRune(r) {
			return "", fmt.Errorf("%s contains unsupported characters", field)
		}
	}
	return s, nil
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return true
		}
	}
	return false
}

func isValidAccountStatus(status string) bool {
	return status == topology.UserStatusActive || status == topology.UserStatusDisabled
}

func isValidSubscriptionStatus(status string) bool {
	switch status {
	case topology.UserStatusActive, topology.UserStatusDisabled, topology.UserStatusExpired, topology.UserStatusLimited:
		return true
	default:
		return false
	}
}

func validateSubscriptionName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "default", nil
	}
	if utf8.RuneCountInString(trimmed) > 64 || hasControlChars(trimmed) || strings.ContainsAny(trimmed, "/\\") {
		return "", errors.New("invalid subscription name")
	}
	return trimmed, nil
}

func isValidTrafficResetStrategy(s string) bool {
	switch s {
	case "none", "day", "week", "month":
		return true
	default:
		return false
	}
}

func generateUUIDv4() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

type legacyNodeFieldMask struct {
	ClientTransport  bool
	TransitTransport bool
	RealityMode      bool
	RealitySNI       bool
	RealityDest      bool
	CoverTLSPort     bool
	ExitSNIMux       bool
	DirectPort       bool
	TransitPort      bool
	RealityShortID   bool
}

func legacyNodeMaskFromCreate(req createNodeRequest) legacyNodeFieldMask {
	return legacyNodeFieldMask{
		ClientTransport:  strings.TrimSpace(req.ClientTransport) != "",
		TransitTransport: strings.TrimSpace(req.TransitTransport) != "",
		RealityMode:      strings.TrimSpace(req.RealityMode) != "",
		RealitySNI:       strings.TrimSpace(req.RealitySNI) != "",
		RealityDest:      strings.TrimSpace(req.RealityDest) != "",
		CoverTLSPort:     req.CoverTLSPort != nil,
		ExitSNIMux:       req.ExitSNIMux != nil || req.BehindSNIMux != nil,
		DirectPort:       req.DirectPort != nil,
		TransitPort:      req.TransitPort != nil,
		RealityShortID:   strings.TrimSpace(req.RealityShortID) != "",
	}
}

func legacyNodeMaskFromPatch(req patchNodeRequest) legacyNodeFieldMask {
	return legacyNodeFieldMask{
		ClientTransport:  req.ClientTransport != nil,
		TransitTransport: req.TransitTransport != nil,
		RealityMode:      req.RealityMode != nil,
		RealitySNI:       req.RealitySNI != nil,
		RealityDest:      req.RealityDest != nil,
		CoverTLSPort:     req.CoverTLSPort != nil,
		ExitSNIMux:       req.ExitSNIMux != nil || req.BehindSNIMux != nil,
		DirectPort:       req.DirectPort != nil,
		TransitPort:      req.TransitPort != nil,
		RealityShortID:   req.RealityShortID != nil,
	}
}

func syncNodeCoreAndLegacy(reg *core.Registry, node *store.Node, coreConfigExplicit bool, mask legacyNodeFieldMask) error {
	if node == nil {
		return nil
	}
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	coreType := normalizeCoreTypeForDiff(node.CoreType)
	node.CoreType = coreType
	if coreType == core.CoreTypeNone {
		if err := ensureEmptyCoreConfigForNone(node.CoreConfigJSON); err != nil {
			return err
		}
		node.CoreConfigJSON = "{}"
		return nil
	}
	drv, ok := reg.Get(coreType)
	if !ok {
		return fmt.Errorf("unsupported core_type %q", coreType)
	}
	rawSubmittedJSON := node.CoreConfigJSON
	normJSON, err := drv.NormalizeCoreConfig(node.CoreConfigJSON)
	if err != nil {
		return err
	}
	node.CoreConfigJSON = normJSON

	if coreType == core.CoreTypeSingbox {
		return syncSingboxNodeCoreAndLegacy(node, normJSON, rawSubmittedJSON, coreConfigExplicit, mask)
	}
	if coreType != core.CoreTypeXray {
		return nil
	}

	var parsedCfg core.XrayCoreConfig
	if err := json.Unmarshal([]byte(normJSON), &parsedCfg); err != nil {
		return fmt.Errorf("decode xray core_config: %w", err)
	}
	if coreConfigExplicit {
		applyCoreConfigToNodeFields(node, parsedCfg, mask)
	}
	if err := applyLegacyMaskToCoreConfig(node, &parsedCfg, mask); err != nil {
		return err
	}

	updatedRaw, err := json.Marshal(parsedCfg)
	if err != nil {
		return err
	}
	tempNC := storeNodeToGraphConfig(*node)
	tempNC.CoreConfigJSON = string(updatedRaw)
	if _, err := driverxray.SyncXrayNodeConfig(&tempNC); err != nil {
		return err
	}
	copySyncedXrayFieldsToStoreNode(node, tempNC)
	return nil
}

func syncSingboxNodeCoreAndLegacy(node *store.Node, normJSON, rawSubmittedJSON string, coreConfigExplicit bool, mask legacyNodeFieldMask) error {
	var rawMerge string
	if coreConfigExplicit {
		rawMerge = rawSubmittedJSON
	}
	tempNC := storeNodeToGraphConfig(*node)
	tempNC.CoreConfigJSON = normJSON
	merged, err := driversingbox.MergeSingboxCoreConfigFromNode(tempNC, rawMerge)
	if err != nil {
		return err
	}
	applySingboxLegacyMask(node, &merged, mask)
	if err := driversingbox.ApplySingboxCoreConfigToNode(merged, &tempNC); err != nil {
		return err
	}
	node.CoreConfigJSON = tempNC.CoreConfigJSON
	node.RealityMode = tempNC.RealityMode
	node.RealitySNI = tempNC.RealitySNI
	node.RealityDest = tempNC.RealityDest
	node.CoverTLSPort = tempNC.CoverTLSPort
	return nil
}

func applySingboxLegacyMask(node *store.Node, cfg *driversingbox.CoreConfig, mask legacyNodeFieldMask) {
	if mask.RealityMode {
		cfg.RealityMode = strings.ToLower(strings.TrimSpace(node.RealityMode))
	}
	if mask.RealitySNI {
		cfg.RealitySNI = node.RealitySNI
	}
	if mask.RealityDest {
		cfg.RealityDest = node.RealityDest
	} else if mask.RealityMode && cfg.RealityMode == topology.RealityModeSelfSteal {
		cfg.RealityDest = ""
	}
	if mask.CoverTLSPort {
		cfg.CoverTLSPort = node.CoverTLSPort
	} else if mask.RealityMode && cfg.RealityMode == topology.RealityModeExternal {
		cfg.CoverTLSPort = 0
	}
}

func applyCoreConfigToNodeFields(node *store.Node, parsedCfg core.XrayCoreConfig, mask legacyNodeFieldMask) {
	applyCoreConfigTransportAndPorts(node, parsedCfg, mask)
	applyCoreConfigRealityFields(node, parsedCfg, mask)
}

func applyCoreConfigTransportAndPorts(node *store.Node, parsedCfg core.XrayCoreConfig, mask legacyNodeFieldMask) {
	if !mask.ClientTransport && (parsedCfg.ClientTransport == topology.ClientTransportXHTTP || parsedCfg.ClientTransport == topology.ClientTransportVision) {
		node.ClientTransport = parsedCfg.ClientTransport
	}
	if !mask.TransitTransport && parsedCfg.TransitTransport != "" {
		if parsedCfg.TransitTransport == topology.TransitTransportVision {
			node.TransitTransport = topology.TransitTransportVision
		} else {
			node.TransitTransport = topology.TransitTransportXHTTP
		}
	}
	if !mask.DirectPort && parsedCfg.DirectPort > 0 {
		node.DirectPort = parsedCfg.DirectPort
	}
	if !mask.TransitPort && parsedCfg.TransitPort > 0 {
		node.TransitPort = parsedCfg.TransitPort
	}
}

func applyCoreConfigRealityFields(node *store.Node, parsedCfg core.XrayCoreConfig, mask legacyNodeFieldMask) {
	if !mask.RealityMode && parsedCfg.RealityMode != "" {
		node.RealityMode = parsedCfg.RealityMode
	}
	if !mask.RealitySNI && parsedCfg.RealitySNI != "" {
		node.RealitySNI = parsedCfg.RealitySNI
	}
	if !mask.RealityDest && parsedCfg.RealityDest != "" {
		node.RealityDest = parsedCfg.RealityDest
	}
	if !mask.CoverTLSPort && parsedCfg.CoverTLSPort > 0 {
		node.CoverTLSPort = parsedCfg.CoverTLSPort
	}
	if !mask.ExitSNIMux && parsedCfg.ExitSNIMux != nil {
		node.ExitSNIMux = *parsedCfg.ExitSNIMux
	}
	if !mask.RealityShortID && len(parsedCfg.ShortIDs) > 0 {
		node.RealityShortID = parsedCfg.ShortIDs[0]
	}
}

func applyLegacyMaskToCoreConfig(node *store.Node, parsedCfg *core.XrayCoreConfig, mask legacyNodeFieldMask) error {
	if mask.ClientTransport {
		ct, err := topology.NormalizeClientTransport(node.ClientTransport)
		if err != nil {
			return errors.New("client_transport must be 'xhttp' or 'vision'")
		}
		node.ClientTransport = ct
		parsedCfg.ClientTransport = ct
	}
	if mask.TransitTransport {
		tt, err := topology.NormalizeTransitTransport(node.TransitTransport)
		if err != nil {
			return errors.New("transit_transport must be 'xhttp' or 'vision'")
		}
		node.TransitTransport = tt
		parsedCfg.TransitTransport = tt
	}
	if mask.RealityMode {
		parsedCfg.RealityMode = node.RealityMode
	}
	if mask.RealitySNI {
		parsedCfg.RealitySNI = node.RealitySNI
	}
	if mask.RealityDest {
		parsedCfg.RealityDest = node.RealityDest
	}
	if mask.CoverTLSPort {
		parsedCfg.CoverTLSPort = node.CoverTLSPort
	}
	if mask.ExitSNIMux {
		v := node.ExitSNIMux
		parsedCfg.ExitSNIMux = &v
	}
	if mask.DirectPort {
		parsedCfg.DirectPort = node.DirectPort
	}
	if mask.TransitPort {
		parsedCfg.TransitPort = node.TransitPort
	}
	if mask.RealityShortID {
		if node.RealityShortID == "" {
			parsedCfg.ShortIDs = nil
		} else {
			parsedCfg.ShortIDs = []string{node.RealityShortID}
		}
	}
	return nil
}

func copySyncedXrayFieldsToStoreNode(node *store.Node, tempNC topology.NodeConfig) {
	node.CoreConfigJSON = tempNC.CoreConfigJSON
	if tempNC.ClientTransport == topology.ClientTransportXHTTP || tempNC.ClientTransport == topology.ClientTransportVision {
		node.ClientTransport = tempNC.ClientTransport
	} else if node.ClientTransport == "" {
		node.ClientTransport = topology.ClientTransportXHTTP
	}
	node.TransitTransport = tempNC.TransitTransport
	node.RealityMode = tempNC.RealityMode
	node.RealitySNI = tempNC.RealitySNI
	node.RealityDest = tempNC.RealityDest
	node.CoverTLSPort = tempNC.CoverTLSPort
	node.ExitSNIMux = tempNC.ExitSNIMux
	node.DirectPort = tempNC.DirectPort
	node.TransitPort = tempNC.TransitPort
}
