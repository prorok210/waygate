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
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

const (
	defaultJoinTokenTTLMin = 15
	minJoinTokenTTLMin     = 1
	maxJoinTokenTTLMin     = 1440 // 24 hours
	rawJoinTokenBytes      = 32
)

type createNodeJoinTokenRequest struct {
	NodeName        string            `json:"node_name"`
	TTLMinutes      *int              `json:"ttl_minutes"`
	HostLabelBase   string            `json:"host_label_base"`
	PublicDomain    string            `json:"public_domain"`
	PublicIPv4      string            `json:"public_ipv4"`
	PublicIPv6      string            `json:"public_ipv6"`
	Enabled         *bool             `json:"enabled"`
	IPProviderID    *int64            `json:"ip_provider_id"`
	IPProviderMeta  OptionalStringMap `json:"ip_provider_meta"`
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

	auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.join_token.create", "node_join_token", strconv.FormatInt(rec.ID, 10), joinTokenAuditMeta(rec, ttlMinutes))

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, CreateNodeJoinTokenResponse{
		ID:            rec.ID,
		Token:         rawToken,
		NodeName:      rec.NodeName,
		ServerURL:     serverURL,
		CASHA256:      caFP,
		JoinCommand:   joinCmd,
		TunnelEnabled: true,
		ExpiresAt:     rec.ExpiresAt,
		CreatedAt:     now,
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
	ipMetaJSON, err := validateAndMarshalProviderMeta(req.IPProviderMeta.Value, "ip_provider_meta")
	if err != nil {
		return nil, 0, err
	}
	dnsMetaJSON, err := validateAndMarshalProviderMeta(req.DNSProviderMeta.Value, "dns_provider_meta")
	if err != nil {
		return nil, 0, err
	}
	if err := s.validateSingleNodeProviderBinding(ctx, req.IPProviderID, "ip_provider_id", "vm"); err != nil {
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
		IPProviderID:        cloneInt64Ptr(req.IPProviderID),
		IPProviderMetaJSON:  ipMetaJSON,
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
	if v4 := strings.TrimSpace(req.PublicIPv4); v4 != "" {
		ip, ipErr := ipmgmt.ValidatePublicIPFamily(v4, ipmgmt.FamilyIPv4)
		if ipErr != nil {
			return "", "", "", "", errors.New("invalid public_ipv4")
		}
		publicIPv4 = ip.String()
	}
	if v6 := strings.TrimSpace(req.PublicIPv6); v6 != "" {
		ip, ipErr := ipmgmt.ValidatePublicIPFamily(v6, ipmgmt.FamilyIPv6)
		if ipErr != nil {
			return "", "", "", "", errors.New("invalid public_ipv6")
		}
		publicIPv6 = ip.String()
	}
	if rawDomain := strings.TrimSpace(req.PublicDomain); rawDomain != "" {
		dom, domErr := xray.ValidatePublicDomain(rawDomain)
		if domErr != nil {
			return "", "", "", "", errors.New("invalid public_domain")
		}
		publicDomain = dom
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
	if rec.IPProviderID != nil {
		meta["ip_provider_id"] = *rec.IPProviderID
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
		ID:            tok.ID,
		NodeName:      tok.NodeName,
		HostLabelBase: tok.HostLabelBase,
		PublicDomain:  tok.PublicDomain,
		PublicIPv4:    tok.PublicIPv4,
		PublicIPv6:    tok.PublicIPv6,
		Enabled:       tok.EffectiveEnabled(),
		IPProviderID:  cloneInt64Ptr(tok.IPProviderID),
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
