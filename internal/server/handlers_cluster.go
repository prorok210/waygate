package server

import (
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
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

type createNodeRequest struct {
	Name              string      `json:"name"`
	Role              string      `json:"role"`
	AgentAddr         string      `json:"agent_addr"`
	PublicIPv4        string      `json:"public_ipv4"`
	PublicIPv6        string      `json:"public_ipv6"`
	RealityMode       string      `json:"reality_mode"`
	RealitySNI        string      `json:"reality_sni"`
	RealityDest       string      `json:"reality_dest"`
	CoverTLSPort      *int        `json:"cover_tls_port"`
	ExitSNIMux        *bool       `json:"exit_sni_mux"`
	DirectPort        *int        `json:"direct_port"`
	TransitPort       *int        `json:"transit_port"`
	RelaySlotPorts    map[int]int `json:"relay_slot_ports"`
	RealityPrivateKey string      `json:"reality_private_key"`
	RealityPublicKey  string      `json:"reality_public_key"`
	RealityShortID    string      `json:"reality_short_id"`
	HostLabelBase     string      `json:"host_label_base"`
	ClientTransport   string      `json:"client_transport"`
	TargetExitNodeID  *int64      `json:"target_exit_node_id"`
	Enabled           *bool       `json:"enabled"`
}

type patchNodeRequest struct {
	Name              *string       `json:"name"`
	Role              *string       `json:"role"`
	AgentAddr         *string       `json:"agent_addr"`
	PublicIPv4        *string       `json:"public_ipv4"`
	PublicIPv6        *string       `json:"public_ipv6"`
	RealityMode       *string       `json:"reality_mode"`
	RealitySNI        *string       `json:"reality_sni"`
	RealityDest       *string       `json:"reality_dest"`
	CoverTLSPort      *int          `json:"cover_tls_port"`
	ExitSNIMux        *bool         `json:"exit_sni_mux"`
	DirectPort        *int          `json:"direct_port"`
	TransitPort       *int          `json:"transit_port"`
	RelaySlotPorts    map[int]int   `json:"relay_slot_ports"`
	RealityPrivateKey *string       `json:"reality_private_key"`
	RealityPublicKey  *string       `json:"reality_public_key"`
	RealityShortID    *string       `json:"reality_short_id"`
	HostLabelBase     *string       `json:"host_label_base"`
	ClientTransport   *string       `json:"client_transport"`
	TargetExitNodeID  OptionalInt64 `json:"target_exit_node_id"`
	Enabled           *bool         `json:"enabled"`
}

type createUserRequest struct {
	Username             string       `json:"username"`
	Status               string       `json:"status"`
	TrafficLimitBytes    int64        `json:"traffic_limit_bytes"`
	TrafficResetStrategy string       `json:"traffic_reset_strategy"`
	ExpireAt             OptionalTime `json:"expire_at"`
	AssignedSlot         int          `json:"assigned_slot"`
	AllowDirect          *bool        `json:"allow_direct"`
	Note                 string       `json:"note"`
}

type patchUserRequest struct {
	Username             *string      `json:"username"`
	Status               *string      `json:"status"`
	TrafficLimitBytes    *int64       `json:"traffic_limit_bytes"`
	TrafficResetStrategy *string      `json:"traffic_reset_strategy"`
	ExpireAt             OptionalTime `json:"expire_at"`
	AssignedSlot         *int         `json:"assigned_slot"`
	AllowDirect          *bool        `json:"allow_direct"`
	Note                 *string      `json:"note"`
	ResetTraffic         bool         `json:"reset_traffic"`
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
	role := strings.TrimSpace(r.URL.Query().Get("role"))
	if role != "" && role != xray.RoleExit && role != xray.RoleRelay {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid role filter")
		return
	}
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
		Role:        role,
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
		items = append(items, nodeToDTO(n))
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
	portsJSON, err := encodeRelaySlotPorts(req.RelaySlotPorts)
	if err != nil {
		return nil, err
	}
	return &store.Node{
		Name:               strings.TrimSpace(req.Name),
		Role:               strings.TrimSpace(req.Role),
		AgentAddr:          strings.TrimSpace(req.AgentAddr),
		PublicIPv4:         strings.TrimSpace(req.PublicIPv4),
		PublicIPv6:         strings.TrimSpace(req.PublicIPv6),
		RealityMode:        defaultTrimmedString(req.RealityMode, xray.RealityModeSelfSteal),
		RealitySNI:         strings.TrimSpace(req.RealitySNI),
		RealityDest:        strings.TrimSpace(req.RealityDest),
		CoverTLSPort:       defaultIntPtr(req.CoverTLSPort, 9443),
		ExitSNIMux:         defaultBoolPtr(req.ExitSNIMux, false),
		DirectPort:         defaultIntPtr(req.DirectPort, xray.DefaultDirectPort),
		TransitPort:        defaultIntPtr(req.TransitPort, xray.DefaultTransitPort),
		RelaySlotPortsJSON: portsJSON,
		ClientTransport:    defaultTrimmedString(req.ClientTransport, xray.ClientTransportXHTTP),
		TargetExitNodeID:   cloneInt64Ptr(req.TargetExitNodeID),
		RealityPublicKey:   strings.TrimSpace(req.RealityPublicKey),
		RealityShortID:     strings.TrimSpace(req.RealityShortID),
		HostLabelBase:      strings.TrimSpace(req.HostLabelBase),
		Enabled:            defaultBoolPtr(req.Enabled, true),
	}, nil
}

func nodeAuditMeta(node *store.Node) map[string]any {
	meta := map[string]any{
		"name":             node.Name,
		"role":             node.Role,
		"reality_mode":     node.RealityMode,
		"client_transport": node.ClientTransport,
		"enabled":          node.Enabled,
	}
	if node.TargetExitNodeID != nil {
		meta["target_exit_node_id"] = *node.TargetExitNodeID
	}
	return meta
}

func (s *Server) encryptRealityPrivateKey(w http.ResponseWriter, privKey string) (string, bool) {
	if privKey == "" {
		return "", true
	}
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption key is not configured for private key storage")
		return "", false
	}
	enc, err := s.cipher.EncryptString(privKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encrypt reality private key")
		return "", false
	}
	return enc, true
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

	privKey, err := validateAndApplyRealityPrivateKey(req.RealityPrivateKey, node.RealityPublicKey != "", node)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if enc, ok := s.encryptRealityPrivateKey(w, privKey); !ok {
		return
	} else if enc != "" {
		node.RealityPrivateKeyEnc = enc
	}

	if err := s.store.CreateNode(r.Context(), node); err != nil {
		writeStoreError(w, err, "", "node with this name already exists")
		return
	}

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "node.create", "node", strconv.FormatInt(node.ID, 10), nodeAuditMeta(node))
	writeJSON(w, http.StatusCreated, nodeToDTO(*node))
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
	applyTrimmedString(&node.Name, req.Name)
	applyTrimmedString(&node.Role, req.Role)
	applyTrimmedString(&node.AgentAddr, req.AgentAddr)
	applyTrimmedString(&node.PublicIPv4, req.PublicIPv4)
	applyTrimmedString(&node.PublicIPv6, req.PublicIPv6)
	applyTrimmedString(&node.RealityMode, req.RealityMode)
	applyTrimmedString(&node.RealitySNI, req.RealitySNI)
	applyTrimmedString(&node.RealityDest, req.RealityDest)
	applyTrimmedString(&node.RealityPublicKey, req.RealityPublicKey)
	applyTrimmedString(&node.RealityShortID, req.RealityShortID)
	applyTrimmedString(&node.HostLabelBase, req.HostLabelBase)
	applyPtrValue(&node.CoverTLSPort, req.CoverTLSPort)
	applyPtrValue(&node.ExitSNIMux, req.ExitSNIMux)
	applyPtrValue(&node.DirectPort, req.DirectPort)
	applyPtrValue(&node.TransitPort, req.TransitPort)
	applyPtrValue(&node.Enabled, req.Enabled)

	if req.RelaySlotPorts != nil {
		portsJSON, err := encodeRelaySlotPorts(req.RelaySlotPorts)
		if err != nil {
			return err
		}
		node.RelaySlotPortsJSON = portsJSON
	}
	if req.ClientTransport != nil {
		ct := strings.TrimSpace(*req.ClientTransport)
		if ct == "" {
			return errors.New("client_transport must be 'xhttp' or 'vision'")
		}
		node.ClientTransport = ct
	}
	if req.TargetExitNodeID.Set {
		node.TargetExitNodeID = cloneInt64Ptr(req.TargetExitNodeID.Value)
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
	storedPriv, decErr := s.cipher.DecryptString(node.RealityPrivateKeyEnc)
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

func (s *Server) ensureExitUnpinned(w http.ResponseWriter, r *http.Request, prevRole string, node *store.Node) bool {
	if prevRole != xray.RoleExit || (node.Enabled && node.Role == xray.RoleExit) {
		return true
	}
	pinning, err := s.findPinningEnabledRelays(r.Context(), node.ID)
	if err != nil {
		writeStoreError(w, err, "", "")
		return false
	}
	if len(pinning) == 0 {
		return true
	}
	action := "disable exit node"
	if node.Role != xray.RoleExit {
		action = "change exit node role"
	}
	writeError(w, http.StatusConflict, "conflict", fmt.Sprintf("cannot %s while enabled relay(s) pin it: %s", action, strings.Join(pinning, ", ")))
	return false
}

func (s *Server) notifyNodePostUpdate(prevAgentAddr, prevIPv4, prevIPv6 string, node *store.Node) {
	if prevAgentAddr != node.AgentAddr {
		s.maybeEvictNodeClient(prevAgentAddr)
	}
	if !node.Enabled {
		s.maybeEvictNodeClient(node.AgentAddr)
	}
	curIPv4 := canonicalMonitorIP(node.PublicIPv4)
	curIPv6 := canonicalMonitorIP(node.PublicIPv6)
	if prevIPv4 != "" && prevIPv4 != curIPv4 {
		s.maybeResetMonitorTarget(node.ID, prevIPv4)
	}
	if prevIPv6 != "" && prevIPv6 != curIPv6 {
		s.maybeResetMonitorTarget(node.ID, prevIPv6)
	}
	if !node.Enabled {
		s.maybeResetMonitorTarget(node.ID, curIPv4)
		s.maybeResetMonitorTarget(node.ID, curIPv6)
	}
}

func (s *Server) handlePatchNode(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchNodeRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	node, err := s.store.GetNodeByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	prevRole := node.Role
	prevAgentAddr := node.AgentAddr
	prevIPv4 := canonicalMonitorIP(node.PublicIPv4)
	prevIPv6 := canonicalMonitorIP(node.PublicIPv6)

	if err := applyPatchNodeFields(node, req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.validateNodeModel(r.Context(), node); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	privKey, ok := s.resolvePatchRealityKey(w, node, req)
	if !ok {
		return
	}
	if !s.ensureExitUnpinned(w, r, prevRole, node) {
		return
	}
	if enc, ok := s.encryptRealityPrivateKey(w, privKey); !ok {
		return
	} else if enc != "" {
		node.RealityPrivateKeyEnc = enc
	}

	if err := s.store.UpdateNode(r.Context(), node); err != nil {
		writeStoreError(w, err, "node not found", "node with this name already exists")
		return
	}
	s.notifyNodePostUpdate(prevAgentAddr, prevIPv4, prevIPv6, node)

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "node.update", "node", strconv.FormatInt(node.ID, 10), nodeAuditMeta(node))
	writeJSON(w, http.StatusOK, nodeToDTO(*node))
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	existing, err := s.store.GetNodeByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if err := s.store.DeleteNode(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	s.maybeEvictNodeClient(existing.AgentAddr)
	s.maybeResetMonitorTarget(existing.ID, existing.PublicIPv4)
	s.maybeResetMonitorTarget(existing.ID, existing.PublicIPv6)
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "node.delete", "node", strconv.FormatInt(id, 10), nil)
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

	hash, err := s.nodes.SyncNode(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadGateway, "node_sync_failed", "failed to sync node configuration")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "node.sync", "node", strconv.FormatInt(id, 10), map[string]any{
		"config_hash": hash,
	})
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

	ver, err := s.nodes.RestartNode(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadGateway, "node_restart_failed", "failed to restart node xray")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "node.restart", "node", strconv.FormatInt(id, 10), map[string]any{
		"xray_version": ver,
	})
	writeJSON(w, http.StatusOK, NodeRestartResponse{
		OK:          true,
		NodeID:      id,
		XrayVersion: ver,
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
	if status != "" && !isValidUserStatus(status) {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid status filter")
		return
	}
	var slotPtr *int
	if rawSlot := strings.TrimSpace(r.URL.Query().Get("slot")); rawSlot != "" {
		slot, err := parseSlotParam(rawSlot)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid slot filter")
			return
		}
		slotPtr = &slot
	}

	users, err := s.store.ListUsers(r.Context(), store.UserFilter{
		Status:       status,
		AssignedSlot: slotPtr,
	})
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	items := make([]UserDTO, 0, len(users))
	for _, u := range users {
		items = append(items, userToDTO(u, s.subPreviewer))
	}
	writeList(w, items)
}

func buildUserFromCreateRequest(req createUserRequest) (*store.User, error) {
	username, err := validateVPNUsername(req.Username)
	if err != nil {
		return nil, err
	}
	status := defaultTrimmedString(req.Status, xray.UserStatusActive)
	if !isValidUserStatus(status) {
		return nil, errors.New("invalid user status")
	}
	strategy := defaultTrimmedString(req.TrafficResetStrategy, "none")
	if !isValidTrafficResetStrategy(strategy) {
		return nil, errors.New("invalid traffic_reset_strategy")
	}
	if req.TrafficLimitBytes < 0 {
		return nil, errors.New("traffic_limit_bytes must be >= 0")
	}
	if req.AssignedSlot < 0 {
		return nil, errors.New("assigned_slot must be >= 0")
	}
	if len(req.Note) > 512 || hasControlChars(req.Note) {
		return nil, errors.New("invalid note")
	}
	return &store.User{
		Username:             username,
		Status:               status,
		TrafficLimitBytes:    req.TrafficLimitBytes,
		TrafficUsedBytes:     0,
		TrafficResetStrategy: strategy,
		ExpireAt:             req.ExpireAt.Value,
		AssignedSlot:         req.AssignedSlot,
		AllowDirect:          defaultBoolPtr(req.AllowDirect, true),
		Note:                 strings.TrimSpace(req.Note),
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

	vlessUUID, err := generateUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate vless_uuid")
		return
	}
	subToken, err := crypto.RandomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate sub_token")
		return
	}
	user.VLESSUUID = vlessUUID
	user.SubToken = subToken

	if err := s.store.CreateUser(r.Context(), user); err != nil {
		writeStoreError(w, err, "", "user with this username already exists")
		return
	}

	auditMeta := map[string]any{
		"username":      user.Username,
		"status":        user.Status,
		"assigned_slot": user.AssignedSlot,
		"allow_direct":  user.AllowDirect,
	}
	if user.Status == xray.UserStatusActive {
		s.maybeSyncUsersLive(w, r, "user.create", user.ID, auditMeta)
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "user.create", "user", strconv.FormatInt(user.ID, 10), auditMeta)
	writeJSON(w, http.StatusCreated, userToDTO(*user, s.subPreviewer))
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
	case http.MethodPatch:
		s.handlePatchUser(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteUser(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
	}
}

func applyPatchUserIdentity(user *store.User, req patchUserRequest) error {
	if req.Username != nil {
		username, err := validateVPNUsername(*req.Username)
		if err != nil {
			return err
		}
		user.Username = username
	}
	if req.Status != nil {
		st := strings.TrimSpace(*req.Status)
		if !isValidUserStatus(st) {
			return errors.New("invalid user status")
		}
		user.Status = st
	}
	if req.AssignedSlot != nil {
		if *req.AssignedSlot < 0 {
			return errors.New("assigned_slot must be >= 0")
		}
		user.AssignedSlot = *req.AssignedSlot
	}
	applyPtrValue(&user.AllowDirect, req.AllowDirect)
	if req.Note != nil {
		if len(*req.Note) > 512 || hasControlChars(*req.Note) {
			return errors.New("invalid note")
		}
		user.Note = strings.TrimSpace(*req.Note)
	}
	return nil
}

func applyPatchUserQuota(user *store.User, req patchUserRequest, now time.Time) error {
	if req.TrafficLimitBytes != nil {
		if *req.TrafficLimitBytes < 0 {
			return errors.New("traffic_limit_bytes must be >= 0")
		}
		user.TrafficLimitBytes = *req.TrafficLimitBytes
	}
	if req.TrafficResetStrategy != nil {
		strategy := strings.TrimSpace(*req.TrafficResetStrategy)
		if !isValidTrafficResetStrategy(strategy) {
			return errors.New("invalid traffic_reset_strategy")
		}
		user.TrafficResetStrategy = strategy
	}
	if req.ExpireAt.Set {
		user.ExpireAt = req.ExpireAt.Value
	}
	if req.ResetTraffic {
		user.TrafficUsedBytes = 0
		user.LastResetAt = &now
	}
	// Synchronously re-evaluate effective status when quota, expiry, or traffic reset
	// changes on a non-disabled user so live Xray access reflects the update immediately.
	quotaOrExpiryChanged := req.TrafficLimitBytes != nil || req.ExpireAt.Set || req.ResetTraffic
	if quotaOrExpiryChanged && user.Status != xray.UserStatusDisabled {
		user.Status = reevaluateUserQuotaStatus(user, now)
	}
	return nil
}

func userPatchAffectsLiveSync(prev store.User, cur *store.User) bool {
	statusAffectsLive := prev.Status != cur.Status && (prev.Status == xray.UserStatusActive || cur.Status == xray.UserStatusActive)
	activeConfigChanged := cur.Status == xray.UserStatusActive &&
		(prev.AssignedSlot != cur.AssignedSlot || prev.VLESSUUID != cur.VLESSUUID || prev.AllowDirect != cur.AllowDirect || prev.Username != cur.Username)
	return statusAffectsLive || activeConfigChanged
}

func (s *Server) handlePatchUser(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchUserRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	user, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	prev := *user

	if err := applyPatchUserIdentity(user, req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := applyPatchUserQuota(user, req, s.now().UTC()); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.UpdateUser(r.Context(), user); err != nil {
		writeStoreError(w, err, "user not found", "user with this username already exists")
		return
	}

	auditMeta := map[string]any{
		"username":      user.Username,
		"status":        user.Status,
		"assigned_slot": user.AssignedSlot,
		"reset_traffic": req.ResetTraffic,
	}
	if userPatchAffectsLiveSync(prev, user) {
		s.maybeSyncUsersLive(w, r, "user.update", user.ID, auditMeta)
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "user.update", "user", strconv.FormatInt(user.ID, 10), auditMeta)
	writeJSON(w, http.StatusOK, userToDTO(*user, s.subPreviewer))
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	existing, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	auditMeta := map[string]any{}
	if existing.Status == xray.UserStatusActive {
		s.maybeSyncUsersLive(w, r, "user.delete", id, auditMeta)
	}
	if len(auditMeta) == 0 {
		auditMeta = nil
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "user.delete", "user", strconv.FormatInt(id, 10), auditMeta)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

type liveUserSyncer interface {
	SyncUsersLive(ctx context.Context) error
}

type nodeClientEvictor interface {
	EvictNodeClient(addr string)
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

func reevaluateUserQuotaStatus(u *store.User, now time.Time) string {
	if u.Status == xray.UserStatusDisabled {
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
	if err := syncer.SyncUsersLive(r.Context()); err != nil {
		slog.WarnContext(r.Context(), "live user sync failed after user mutation",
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
}

func (s *Server) routeUserRotateToken(w http.ResponseWriter, r *http.Request) {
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
		writeError(w, http.StatusBadRequest, "bad_request", "invalid user id")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	newToken, err := crypto.RandomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate subscription token")
		return
	}
	if err := s.store.RotateUserSubToken(r.Context(), id, newToken); err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}

	user, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "user.rotate_token", "user", strconv.FormatInt(id, 10), map[string]any{
		"username": user.Username,
	})
	writeJSON(w, http.StatusOK, userToDTO(*user, s.subPreviewer))
}

func (s *Server) routeUserSubscription(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid user id")
		return
	}

	user, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}

	subURL := s.subPreviewer.BuildSubURL(user.SubToken)
	qrSVG, err := s.subPreviewer.RenderQRSVG(subURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to render subscription QR")
		return
	}

	sep := "?"
	if strings.Contains(subURL, "?") {
		sep = "&"
	}
	writeJSON(w, http.StatusOK, SubscriptionPreviewDTO{
		SubURL: subURL,
		Formats: SubscriptionFormatsDTO{
			VLESS:   subURL + sep + "format=vless",
			SingBox: subURL + sep + "format=singbox",
			Clash:   subURL + sep + "format=clash",
			HTML:    subURL + sep + "format=html",
		},
		QRSVG: qrSVG,
	})
}

func (s *Server) validateNodeModel(ctx context.Context, n *store.Node) error {
	if err := validateNodeBasics(n); err != nil {
		return err
	}
	if err := validateNodePublicIPs(n); err != nil {
		return err
	}
	if err := s.validateNodeTargetExit(ctx, n); err != nil {
		return err
	}
	return s.validateNodeReality(ctx, n)
}

func isValidOptionalPort(p int) bool {
	return p >= 0 && p <= 65535
}

func validateNodeBasics(n *store.Node) error {
	if _, err := validateSafeName(n.Name, 128, "name"); err != nil {
		return err
	}
	if n.Role != xray.RoleExit && n.Role != xray.RoleRelay {
		return errors.New("role must be 'exit' or 'relay'")
	}
	canonAddr, err := validateAgentAddr(n.AgentAddr)
	if err != nil {
		return err
	}
	n.AgentAddr = canonAddr
	if !isValidOptionalPort(n.CoverTLSPort) || !isValidOptionalPort(n.DirectPort) || !isValidOptionalPort(n.TransitPort) {
		return errors.New("node ports must be within 0..65535")
	}
	if len(n.HostLabelBase) > 64 || hasControlChars(n.HostLabelBase) {
		return errors.New("invalid host_label_base")
	}
	clientTransport, err := xray.NormalizeClientTransport(n.ClientTransport)
	if err != nil {
		return errors.New("client_transport must be 'xhttp' or 'vision'")
	}
	n.ClientTransport = clientTransport
	return nil
}

func validateNodePublicIPs(n *store.Node) error {
	if n.PublicIPv4 != "" {
		ip, err := ipmgmt.ValidatePublicIPFamily(n.PublicIPv4, ipmgmt.FamilyIPv4)
		if err != nil {
			return errors.New("invalid public_ipv4")
		}
		n.PublicIPv4 = ip.String()
	}
	if n.PublicIPv6 != "" {
		ip, err := ipmgmt.ValidatePublicIPFamily(n.PublicIPv6, ipmgmt.FamilyIPv6)
		if err != nil {
			return errors.New("invalid public_ipv6")
		}
		n.PublicIPv6 = ip.String()
	}
	return nil
}

func (s *Server) validateNodeTargetExit(ctx context.Context, n *store.Node) error {
	if n.TargetExitNodeID == nil {
		return nil
	}
	if n.Role != xray.RoleRelay {
		return errors.New("target_exit_node_id is only allowed for relay nodes")
	}
	targetID := *n.TargetExitNodeID
	if targetID <= 0 {
		return errors.New("target_exit_node_id must be a positive integer")
	}
	if n.ID > 0 && targetID == n.ID {
		return errors.New("target_exit_node_id cannot reference the node itself")
	}
	targetNode, err := s.store.GetNodeByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errors.New("target_exit_node_id references a non-existent node")
		}
		return errors.New("failed to verify target_exit_node_id")
	}
	if targetNode.Role != xray.RoleExit {
		return errors.New("target_exit_node_id must reference an exit node")
	}
	if n.Enabled && !targetNode.Enabled {
		return errors.New("target_exit_node_id references a disabled exit node")
	}
	return nil
}

func (s *Server) validateNodeReality(ctx context.Context, n *store.Node) error {
	if n.RealityMode != xray.RealityModeSelfSteal && n.RealityMode != xray.RealityModeExternal {
		return errors.New("reality_mode must be 'self_steal' or 'external'")
	}
	if n.RealitySNI != "" {
		if err := xray.ValidateSNI(n.RealitySNI); err != nil {
			return errors.New("invalid reality_sni")
		}
	}
	if err := validateShortID(n.RealityShortID); err != nil {
		return err
	}
	if n.RealityMode != xray.RealityModeExternal {
		return nil
	}
	if n.RealityDest == "" {
		return errors.New("reality_dest is required when reality_mode is 'external'")
	}
	clusterIPs, err := s.collectClusterIPs(ctx, n)
	if err != nil {
		return errors.New("failed to verify cluster IPs for external reality_dest")
	}
	if err := xray.ValidateExternalDestWithResolver(ctx, n.RealityDest, clusterIPs, s.resolveIPs); err != nil {
		return errors.New("invalid external reality_dest")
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

func (s *Server) findPinningEnabledRelays(ctx context.Context, exitNodeID int64) ([]string, error) {
	relays, err := s.store.ListNodes(ctx, store.NodeFilter{
		Role:        xray.RoleRelay,
		EnabledOnly: true,
	})
	if err != nil {
		return nil, err
	}
	var pinning []string
	for _, r := range relays {
		if r.TargetExitNodeID != nil && *r.TargetExitNodeID == exitNodeID {
			pinning = append(pinning, r.Name)
		}
	}
	sort.Strings(pinning)
	return pinning, nil
}

func (s *Server) collectClusterIPs(ctx context.Context, extra *store.Node) ([]netip.Addr, error) {
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	cfgs := make([]xray.NodeConfig, 0, len(nodes)+1)
	for _, n := range nodes {
		cfgs = append(cfgs, xray.NodeConfig{
			PublicIPv4: n.PublicIPv4,
			PublicIPv6: n.PublicIPv6,
		})
	}
	if extra != nil {
		cfgs = append(cfgs, xray.NodeConfig{
			PublicIPv4: extra.PublicIPv4,
			PublicIPv6: extra.PublicIPv6,
		})
	}
	return xray.CollectClusterIPs(cfgs), nil
}

func validateVPNUsername(raw string) (string, error) {
	u, err := validateSafeName(raw, 64, "username")
	if err != nil {
		return "", err
	}
	lower := strings.ToLower(u)
	if lower == "egress" || strings.HasPrefix(lower, "egress-") {
		return "", errors.New("username is reserved for transit accounts")
	}
	return u, nil
}

// validateAgentAddr strictly requires a canonical literal loopback (127.0.0.0/8, ::1)
// or RFC 1918 / ULA (fc00::/7) ip:port without scheme, zone, or path, matching
// internal/sync and agent mTLS expectations.
func validateAgentAddr(addr string) (string, error) {
	host, portStr, err := validateAgentAddrSyntax(addr)
	if err != nil {
		return "", err
	}
	ip, err := validateAgentAddrIP(addr, host)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(ip.String(), portStr), nil
}

func validateAgentAddrSyntax(addr string) (string, string, error) {
	if addr == "" || strings.TrimSpace(addr) != addr || strings.ContainsAny(addr, " \t\r\n/\\@?#%") || strings.Contains(addr, "://") {
		return "", "", errors.New("agent_addr must be literal ip:port without scheme, zone, or path")
	}
	for _, r := range addr {
		if r < 0x20 || r == 0x7f {
			return "", "", errors.New("agent_addr contains control characters")
		}
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return "", "", errors.New("agent_addr must be valid ip:port")
	}
	if err := validatePortString(portStr); err != nil {
		return "", "", errors.New("agent_addr has invalid port")
	}
	return host, portStr, nil
}

func validateAgentAddrIP(addr, host string) (netip.Addr, error) {
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsValid() {
		return netip.Addr{}, errors.New("agent_addr host must be a literal loopback or RFC 1918 / ULA IP")
	}
	if ip.Zone() != "" || ip.Is4In6() {
		return netip.Addr{}, errors.New("agent_addr must use a canonical IPv4 or IPv6 literal without zone or IPv4-mapped form")
	}
	if ip.Is4() && strings.HasPrefix(addr, "[") {
		return netip.Addr{}, errors.New("agent_addr IPv4 literal must not be bracketed")
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return netip.Addr{}, errors.New("agent_addr cannot be wildcard, link-local, or multicast IP")
	}
	for _, pfx := range allowedAdminPrefixes {
		if pfx.Contains(ip) {
			return ip, nil
		}
	}
	return netip.Addr{}, errors.New("agent_addr IP must be loopback or RFC 1918 / ULA overlay address")
}

func encodeRelaySlotPorts(ports map[int]int) (string, error) {
	if len(ports) == 0 {
		return "{}", nil
	}
	for slot, port := range ports {
		if slot < 1 {
			return "", errors.New("relay_slot_ports slot index must be >= 1")
		}
		if port < 1 || port > 65535 {
			return "", errors.New("relay_slot_ports port must be in 1..65535")
		}
	}
	raw, err := json.Marshal(ports)
	if err != nil {
		return "", errors.New("invalid relay_slot_ports")
	}
	return string(raw), nil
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

func isValidUserStatus(status string) bool {
	switch status {
	case xray.UserStatusActive, xray.UserStatusDisabled, xray.UserStatusExpired, xray.UserStatusLimited:
		return true
	default:
		return false
	}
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
