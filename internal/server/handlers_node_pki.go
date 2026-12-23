package server

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/webhooks"
)

type revokeNodePKIRequest struct {
	SerialHex string `json:"serial_hex"`
	Reason    string `json:"reason"`
}

// TunnelCertRevoker is an optional extension of TunnelStatusProvider that can terminate
// live reverse-tunnel sessions by node ID or certificate serial and report the closed count.
type TunnelCertRevoker interface {
	CloseNodeOrSerial(nodeID int64, serialHex string) int
}

func (s *Server) routeNodePKIRevoke(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.requireRole(w, ac, auth.RoleOwner) {
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}

	nodeID, req, reason, ok := parseNodePKIRevokeInput(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}

	subjectCN := strings.TrimSpace(node.AgentID)
	if subjectCN == "" {
		subjectCN = node.Name
	}
	revokedAt := s.now().UTC()
	primarySerial, revokedSerials, ok := s.revokeNodePKISerials(ctx, w, node, subjectCN, req.SerialHex, reason, ac.Admin.Username, revokedAt)
	if !ok {
		return
	}

	sessionsClosed := 0
	if _, ok := s.tunnelStatus.(TunnelCertRevoker); ok {
		for _, serial := range revokedSerials {
			sessionsClosed += s.closeRevokedNodeTunnels(node.ID, serial)
		}
	} else {
		sessionsClosed = s.closeRevokedNodeTunnels(node.ID, primarySerial)
	}
	if s.evictNodeMTLSClient != nil {
		s.evictNodeMTLSClient(*node, primarySerial)
	}

	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.pki.revoke", "node", strconv.FormatInt(node.ID, 10), map[string]any{
		"node_id":         node.ID,
		"node_name":       node.Name,
		"serial_hex":      primarySerial,
		"revoked_serials": revokedSerials,
		"reason":          reason,
		"sessions_closed": sessionsClosed,
	})

	s.emitWebhookEvent(webhooks.EventNodeCertRevoked, map[string]any{
		"node_id":         node.ID,
		"node_name":       node.Name,
		"serial_hex":      primarySerial,
		"revoked_serials": revokedSerials,
		"reason":          reason,
		"sessions_closed": sessionsClosed,
	})

	writeJSON(w, http.StatusOK, RevokeNodePKIResponse{
		OK:             true,
		NodeID:         node.ID,
		SerialHex:      primarySerial,
		RevokedAt:      revokedAt,
		SessionsClosed: sessionsClosed,
	})
}

func (s *Server) revokeNodePKISerials(
	ctx context.Context,
	w http.ResponseWriter,
	node *store.Node,
	subjectCN, rawSerial, reason, actor string,
	revokedAt time.Time,
) (string, []string, bool) {
	if strings.TrimSpace(rawSerial) != "" {
		serialHex, err := store.NormalizeCertSerialHex(rawSerial)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return "", nil, false
		}
		entry := &store.RevokedCertSerial{
			SerialHex: serialHex,
			SubjectCN: subjectCN,
			Reason:    reason,
			RevokedBy: actor,
			RevokedAt: revokedAt,
		}
		if err := s.store.RevokeNodeCertSerial(ctx, node.ID, entry); err != nil {
			writeStoreError(w, err, "", "certificate serial belongs to another node")
			return "", nil, false
		}
		return entry.SerialHex, []string{entry.SerialHex}, true
	}
	fallbackSerial, fbErr := s.resolveNodeCertSerialForRevoke(node, "")
	if fbErr != nil && errors.Is(fbErr, store.ErrInvalidInput) {
		writeError(w, http.StatusBadRequest, "bad_request", fbErr.Error())
		return "", nil, false
	}
	serials, err := s.store.RevokeAllNodeCertificates(ctx, node.ID, subjectCN, reason, actor, revokedAt, fallbackSerial)
	if err != nil {
		writeStoreError(w, err, "", "")
		return "", nil, false
	}
	if len(serials) == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "serial_hex is required when node has no active tunnel session, local node certificate, or recorded certificate serial")
		return "", nil, false
	}
	primarySerial := serials[0]
	if fallbackSerial != "" {
		primarySerial = fallbackSerial
	}
	return primarySerial, serials, true
}

func parseNodePKIRevokeInput(w http.ResponseWriter, r *http.Request) (int64, revokeNodePKIRequest, string, bool) {
	nodeID, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return 0, revokeNodePKIRequest{}, "", false
	}
	var req revokeNodePKIRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return 0, revokeNodePKIRequest{}, "", false
	}
	reason, err := validateOptionalText(req.Reason, 256, "reason")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return 0, revokeNodePKIRequest{}, "", false
	}
	if reason == "" {
		reason = "revoked via admin API"
	}
	return nodeID, req, reason, true
}

func (s *Server) resolveNodeCertSerialForRevoke(node *store.Node, rawSerial string) (string, error) {
	if trimmed := strings.TrimSpace(rawSerial); trimmed != "" {
		return store.NormalizeCertSerialHex(trimmed)
	}
	if s.tunnelStatus != nil {
		if snap, ok := s.tunnelStatus.GetTunnelSession(node.ID); ok && snap.Connected && strings.TrimSpace(snap.PeerCertSerial) != "" {
			return store.NormalizeCertSerialHex(snap.PeerCertSerial)
		}
	}
	if node.ConnectionMode != store.NodeConnectionModeReverse {
		if serial, ok := s.loadLocalNodeCertSerial(node.Name); ok {
			return serial, nil
		}
	}
	if persisted := strings.TrimSpace(node.LastCertSerialHex); persisted != "" {
		return store.NormalizeCertSerialHex(persisted)
	}
	return "", errors.New("serial_hex is required when node has no active tunnel session, local node certificate, or recorded certificate serial")
}

func (s *Server) loadLocalNodeCertSerial(nodeName string) (string, bool) {
	if s.pkiDir == "" || strings.TrimSpace(nodeName) == "" {
		return "", false
	}
	if strings.ContainsAny(nodeName, `/\`) || nodeName == "." || nodeName == ".." {
		return "", false
	}
	certPath := filepath.Join(s.pkiDir, "nodes", nodeName+".crt")
	pemBytes, err := pki.LoadCertPEM(certPath)
	if err != nil {
		return "", false
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", false
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || cert.SerialNumber == nil {
		return "", false
	}
	norm, err := store.NormalizeCertSerialHex(cert.SerialNumber.Text(16))
	if err != nil {
		return "", false
	}
	return norm, true
}

func (s *Server) closeRevokedNodeTunnels(nodeID int64, serialHex string) int {
	if s.tunnelStatus == nil {
		return 0
	}
	if revoker, ok := s.tunnelStatus.(TunnelCertRevoker); ok {
		return revoker.CloseNodeOrSerial(nodeID, serialHex)
	}
	wasConnected := false
	if snap, ok := s.tunnelStatus.GetTunnelSession(nodeID); ok && snap.Connected {
		wasConnected = true
	}
	s.tunnelStatus.CloseNodeTunnel(nodeID)
	if wasConnected {
		return 1
	}
	return 0
}
