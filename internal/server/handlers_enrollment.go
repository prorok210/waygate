package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
)

const (
	defaultJoinTokenTTLMin = 15
	minJoinTokenTTLMin     = 1
	maxJoinTokenTTLMin     = 1440 // 24 hours
	rawJoinTokenBytes      = 32
)

type createNodeJoinTokenRequest struct {
	NodeName   string `json:"node_name"`
	TTLMinutes *int   `json:"ttl_minutes"`
}

func (s *Server) routeNodeJoinTokens(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListNodeJoinTokens(w, r)
	case http.MethodPost:
		s.handleCreateNodeJoinToken(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) routeNodeJoinTokenByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.RevokeNodeJoinToken(r.Context(), id, s.now().UTC()); err != nil {
		writeStoreError(w, err, "join token not found", "join token is already used or revoked")
		return
	}
	auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.join_token.revoke", "node_join_token", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) handleListNodeJoinTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.store.ListNodeJoinTokens(r.Context(), 50)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	now := s.now().UTC()
	items := make([]NodeJoinTokenDTO, 0, len(tokens))
	for _, tok := range tokens {
		items = append(items, joinTokenToDTO(tok, now))
	}
	caFP, _ := s.loadCAFingerprintSHA256()
	writeJSON(w, http.StatusOK, ListNodeJoinTokensResponse{
		Items:         items,
		Total:         len(items),
		TunnelEnabled: s.agentTunnelEnabled,
		ServerURL:     s.effectiveTunnelServerURL(),
		CASHA256:      caFP,
	})
}

func (s *Server) handleCreateNodeJoinToken(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createNodeJoinTokenRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	if !s.agentTunnelEnabled {
		writeError(w, http.StatusServiceUnavailable, "tunnel_unavailable", "reverse tunnel listener is not configured; set agent_tunnel_listen in waygated config")
		return
	}

	nodeName, ttlMinutes, err := validateCreateJoinTokenRequest(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	caFP, err := s.loadCAFingerprintSHA256()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "pki_unavailable", "internal mTLS CA is not initialized; run 'waygated pki init'")
		return
	}

	rawToken, tokenHash, err := generateJoinTokenPair()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate join token")
		return
	}

	now := s.now().UTC()
	expiresAt := now.Add(time.Duration(ttlMinutes) * time.Minute)
	rec := &store.NodeJoinToken{
		TokenHash: tokenHash,
		NodeName:  nodeName,
		CreatedBy: ac.Admin.Username,
		ExpiresAt: expiresAt,
		CreatedAt: now,
	}
	if err := s.store.CreateNodeJoinToken(r.Context(), rec); err != nil {
		writeStoreError(w, err, "", "join token conflict")
		return
	}

	serverURL := s.effectiveTunnelServerURL()
	joinCmd := formatJoinCommand(serverURL, rawToken, caFP, nodeName)

	auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.join_token.create", "node_join_token", strconv.FormatInt(rec.ID, 10), map[string]any{
		"node_name":   nodeName,
		"ttl_minutes": ttlMinutes,
		"expires_at":  expiresAt.Format(time.RFC3339),
	})

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, CreateNodeJoinTokenResponse{
		ID:            rec.ID,
		Token:         rawToken,
		NodeName:      nodeName,
		ServerURL:     serverURL,
		CASHA256:      caFP,
		JoinCommand:   joinCmd,
		TunnelEnabled: true,
		ExpiresAt:     expiresAt,
		CreatedAt:     now,
	})
}

func validateCreateJoinTokenRequest(req createNodeJoinTokenRequest) (string, int, error) {
	nodeName := strings.TrimSpace(req.NodeName)
	if nodeName != "" {
		if _, err := validateSafeName(nodeName, 128, "node_name"); err != nil {
			return "", 0, err
		}
	}
	ttl := defaultJoinTokenTTLMin
	if req.TTLMinutes != nil {
		ttl = *req.TTLMinutes
	}
	if ttl < minJoinTokenTTLMin || ttl > maxJoinTokenTTLMin {
		return "", 0, fmt.Errorf("ttl_minutes must be between %d and %d", minJoinTokenTTLMin, maxJoinTokenTTLMin)
	}
	return nodeName, ttl, nil
}

func generateJoinTokenPair() (rawToken, tokenHash string, err error) {
	var buf [rawJoinTokenBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", "", err
	}
	rawToken = "wgj_" + base64.RawURLEncoding.EncodeToString(buf[:])
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash = hex.EncodeToString(sum[:])
	return rawToken, tokenHash, nil
}

// HashJoinToken computes the canonical hex SHA-256 digest of a raw join token.
func HashJoinToken(rawToken string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawToken)))
	return hex.EncodeToString(sum[:])
}

func (s *Server) loadCAFingerprintSHA256() (string, error) {
	if s == nil || s.pkiDir == "" {
		return "", errors.New("pki_dir not configured")
	}
	caPEM, err := pki.LoadCertPEM(filepath.Join(s.pkiDir, "ca.crt"))
	if err != nil {
		return "", err
	}
	return pki.CAFingerprintSHA256FromPEM(caPEM)
}

func (s *Server) effectiveTunnelServerURL() string {
	if s.agentTunnelPublicURL != "" {
		return s.agentTunnelPublicURL
	}
	if s.agentTunnelListen == "" {
		return ""
	}
	host, port, err := net.SplitHostPort(s.agentTunnelListen)
	if err == nil && port != "" {
		if host == "" {
			return "tls://<control-plane-host>:" + port
		}
		if ip, perr := netip.ParseAddr(host); perr == nil && ip.IsUnspecified() {
			return "tls://<control-plane-host>:" + port
		}
	}
	return "tls://" + s.agentTunnelListen
}

func formatJoinCommand(serverURL, rawToken, caFP, nodeName string) string {
	var b strings.Builder
	b.WriteString("waygate-agent join --server ")
	b.WriteString(shellQuoteArg(serverURL))
	b.WriteString(" --token ")
	b.WriteString(shellQuoteArg(rawToken))
	b.WriteString(" --ca-sha256 ")
	b.WriteString(shellQuoteArg(caFP))
	if nodeName != "" {
		b.WriteString(" --name ")
		b.WriteString(shellQuoteArg(nodeName))
	}
	return b.String()
}

func shellQuoteArg(s string) string {
	if s == "" {
		return "''"
	}
	for i := 0; i < len(s); i++ {
		if !isShellSafeByte(s[i]) {
			return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
		}
	}
	return s
}

func isShellSafeByte(c byte) bool {
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
		return true
	}
	return strings.IndexByte("-_.:/@", c) >= 0
}

func joinTokenToDTO(tok store.NodeJoinToken, now time.Time) NodeJoinTokenDTO {
	return NodeJoinTokenDTO{
		ID:         tok.ID,
		NodeName:   tok.NodeName,
		CreatedBy:  tok.CreatedBy,
		Status:     tok.Status(now),
		ExpiresAt:  tok.ExpiresAt,
		UsedAt:     tok.UsedAt,
		UsedNodeID: tok.UsedNodeID,
		RevokedAt:  tok.RevokedAt,
		CreatedAt:  tok.CreatedAt,
	}
}
