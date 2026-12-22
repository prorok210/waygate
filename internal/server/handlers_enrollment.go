package server

import (
	"context"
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
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/version"
)

const (
	defaultJoinTokenTTLMin      = 15
	minJoinTokenTTLMin          = 1
	maxJoinTokenTTLMin          = 1440 // 24 hours
	rawJoinTokenBytes           = 32
	defaultAgentInstallerURL    = "https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh"
	taggedAgentInstallerURLTmpl = "https://github.com/prorok210/waygate/releases/download/%s/install-agent.sh"
)

type createNodeJoinTokenRequest struct {
	NodeName        string            `json:"node_name"`
	TTLMinutes      *int              `json:"ttl_minutes"`
	HostLabelBase   string            `json:"host_label_base"`
	PublicDomain    string            `json:"public_domain"`
	PublicIPv4      string            `json:"public_ipv4"`
	PublicIPv6      string            `json:"public_ipv6"`
	Enabled         *bool             `json:"enabled"`
	DNSProviderID   *int64            `json:"dns_provider_id"`
	DNSProviderMeta OptionalStringMap `json:"dns_provider_meta"`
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

	now := s.now().UTC()
	rec, ttlMinutes, err := s.buildNodeJoinTokenRecord(r.Context(), req, ac.Admin.Username, now)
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
	rec.TokenHash = tokenHash

	if err := s.store.CreateNodeJoinToken(r.Context(), rec); err != nil {
		writeNodeMutationStoreError(w, err, "", "join token conflict")
		return
	}

	serverURL := s.effectiveTunnelServerURL()
	joinCmd := formatJoinCommand(serverURL, rawToken, caFP, rec.NodeName)
	manualJoinCmd := formatManualJoinCommand(serverURL, rawToken, caFP, rec.NodeName)

	auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.join_token.create", "node_join_token", strconv.FormatInt(rec.ID, 10), joinTokenAuditMeta(rec, ttlMinutes))

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, CreateNodeJoinTokenResponse{
		ID:                rec.ID,
		Token:             rawToken,
		NodeName:          rec.NodeName,
		ServerURL:         serverURL,
		CASHA256:          caFP,
		JoinCommand:       joinCmd,
		ManualJoinCommand: manualJoinCmd,
		TunnelEnabled:     true,
		ExpiresAt:         rec.ExpiresAt,
		CreatedAt:         now,
	})
}

func (s *Server) buildNodeJoinTokenRecord(
	ctx context.Context,
	req createNodeJoinTokenRequest,
	actor string,
	now time.Time,
) (*store.NodeJoinToken, int, error) {
	nodeName, ttlMinutes, err := validateCreateJoinTokenRequest(req)
	if err != nil {
		return nil, 0, err
	}
	hostLabel, publicDomain, publicIPv4, publicIPv6, err := validateJoinTokenPublicFields(req)
	if err != nil {
		return nil, 0, err
	}
	dnsMetaJSON, err := validateAndMarshalProviderMeta(req.DNSProviderMeta.Value, "dns_provider_meta")
	if err != nil {
		return nil, 0, err
	}
	if err := s.validateSingleNodeProviderBinding(ctx, req.DNSProviderID, "dns_provider_id", "dns"); err != nil {
		return nil, 0, err
	}
	enabledVal := defaultBoolPtr(req.Enabled, true)
	return &store.NodeJoinToken{
		NodeName:            nodeName,
		HostLabelBase:       hostLabel,
		PublicDomain:        publicDomain,
		PublicIPv4:          publicIPv4,
		PublicIPv6:          publicIPv6,
		Enabled:             &enabledVal,
		DNSProviderID:       cloneInt64Ptr(req.DNSProviderID),
		DNSProviderMetaJSON: dnsMetaJSON,
		CreatedBy:           actor,
		ExpiresAt:           now.Add(time.Duration(ttlMinutes) * time.Minute),
		CreatedAt:           now,
	}, ttlMinutes, nil
}

func validateJoinTokenPublicFields(req createNodeJoinTokenRequest) (hostLabel, publicDomain, publicIPv4, publicIPv6 string, err error) {
	hostLabel = strings.TrimSpace(req.HostLabelBase)
	if utf8.RuneCountInString(hostLabel) > 64 || hasControlChars(hostLabel) {
		return "", "", "", "", errors.New("invalid host_label_base")
	}
	publicIPv4, publicIPv6, publicDomain, err = validateOptionalPublicEndpoints(req.PublicIPv4, req.PublicIPv6, req.PublicDomain)
	if err != nil {
		return "", "", "", "", err
	}
	return hostLabel, publicDomain, publicIPv4, publicIPv6, nil
}

func joinTokenAuditMeta(rec *store.NodeJoinToken, ttlMinutes int) map[string]any {
	meta := map[string]any{
		"node_name":   rec.NodeName,
		"ttl_minutes": ttlMinutes,
		"expires_at":  rec.ExpiresAt.Format(time.RFC3339),
		"enabled":     rec.EffectiveEnabled(),
	}
	if rec.PublicDomain != "" {
		meta["public_domain"] = rec.PublicDomain
	}
	if rec.DNSProviderID != nil {
		meta["dns_provider_id"] = *rec.DNSProviderID
	}
	return meta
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

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isReleaseTagChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '+'
}

func pinnedReleaseTag(raw string) string {
	v := strings.TrimSpace(raw)
	if len(v) < 6 || v[0] != 'v' {
		return ""
	}
	parts := strings.SplitN(v[1:], ".", 3)
	if len(parts) != 3 || !isASCIIDigits(parts[0]) || !isASCIIDigits(parts[1]) {
		return ""
	}
	if parts[2] == "" || parts[2][0] < '0' || parts[2][0] > '9' {
		return ""
	}
	for j := 0; j < len(v); j++ {
		if !isReleaseTagChar(v[j]) {
			return ""
		}
	}
	return v
}

func formatJoinCommand(serverURL, rawToken, caFP, nodeName string) string {
	installerURL := defaultAgentInstallerURL
	tag := pinnedReleaseTag(version.Version)
	if tag != "" {
		installerURL = fmt.Sprintf(taggedAgentInstallerURLTmpl, tag)
	}
	var b strings.Builder
	b.WriteString("curl -fsSL ")
	b.WriteString(installerURL)
	b.WriteString(" | sudo WAYGATE_JOIN_TOKEN=")
	b.WriteString(shellSingleQuote(rawToken))
	b.WriteString(" sh -s --")
	if tag != "" {
		b.WriteString(" --version ")
		b.WriteString(shellSingleQuote(tag))
	}
	b.WriteString(" --server ")
	b.WriteString(shellSingleQuote(serverURL))
	b.WriteString(" --ca-sha256 ")
	b.WriteString(shellSingleQuote(caFP))
	if nodeName != "" {
		b.WriteString(" --name ")
		b.WriteString(shellSingleQuote(nodeName))
	}
	return b.String()
}

func formatManualJoinCommand(serverURL, rawToken, caFP, nodeName string) string {
	var b strings.Builder
	b.WriteString("WAYGATE_JOIN_TOKEN=")
	b.WriteString(shellSingleQuote(rawToken))
	b.WriteString(" waygate-agent join --server ")
	b.WriteString(shellSingleQuote(serverURL))
	b.WriteString(" --ca-sha256 ")
	b.WriteString(shellSingleQuote(caFP))
	if nodeName != "" {
		b.WriteString(" --name ")
		b.WriteString(shellSingleQuote(nodeName))
	}
	return b.String()
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func joinTokenToDTO(tok store.NodeJoinToken, now time.Time) NodeJoinTokenDTO {
	return NodeJoinTokenDTO{
		ID:            tok.ID,
		NodeName:      tok.NodeName,
		HostLabelBase: tok.HostLabelBase,
		PublicDomain:  tok.PublicDomain,
		PublicIPv4:    tok.PublicIPv4,
		PublicIPv6:    tok.PublicIPv6,
		Enabled:       tok.EffectiveEnabled(),
		DNSProviderID: cloneInt64Ptr(tok.DNSProviderID),
		CreatedBy:     tok.CreatedBy,
		Status:        tok.Status(now),
		ExpiresAt:     tok.ExpiresAt,
		UsedAt:        tok.UsedAt,
		UsedNodeID:    tok.UsedNodeID,
		RevokedAt:     tok.RevokedAt,
		CreatedAt:     tok.CreatedAt,
	}
}
