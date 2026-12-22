package server

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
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

	serialHex, err := s.resolveNodeCertSerialForRevoke(node, req.SerialHex)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	subjectCN := strings.TrimSpace(node.AgentID)
	if subjectCN == "" {
		subjectCN = node.Name
	}
	entry := &store.RevokedCertSerial{
		SerialHex: serialHex,
		SubjectCN: subjectCN,
		Reason:    reason,
		RevokedBy: ac.Admin.Username,
		RevokedAt: s.now().UTC(),
	}
	if err := s.store.RevokeCertSerial(ctx, entry); err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	sessionsClosed := s.closeRevokedNodeTunnels(node.ID, entry.SerialHex)
	if s.evictNodeMTLSClient != nil {
		s.evictNodeMTLSClient(*node, entry.SerialHex)
	}

	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.pki.revoke", "node", strconv.FormatInt(node.ID, 10), map[string]any{
		"node_id":         node.ID,
		"node_name":       node.Name,
		"serial_hex":      entry.SerialHex,
		"reason":          entry.Reason,
		"sessions_closed": sessionsClosed,
	})

	writeJSON(w, http.StatusOK, RevokeNodePKIResponse{
		OK:             true,
		NodeID:         node.ID,
		SerialHex:      entry.SerialHex,
		RevokedAt:      entry.RevokedAt,
		SessionsClosed: sessionsClosed,
	})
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
