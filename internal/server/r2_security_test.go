package server

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

type r2SyncRecorder struct {
	mu      sync.Mutex
	headers http.Header
	code    int
	buf     bytes.Buffer
}

func newSyncResponseRecorder() *r2SyncRecorder {
	return &r2SyncRecorder{headers: make(http.Header), code: http.StatusOK}
}

func (r *r2SyncRecorder) Header() http.Header {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.headers
}

func (r *r2SyncRecorder) WriteHeader(code int) {
	r.mu.Lock()
	r.code = code
	r.mu.Unlock()
}

func (r *r2SyncRecorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.Write(p)
}

func (r *r2SyncRecorder) Flush() {}

func (r *r2SyncRecorder) bodyString() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.String()
}

func TestR2OfflineNodePKIRevokeUsesPersistedSerialAndExposesCertMetadata(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()
	sess := env.fastLogin(t)
	env.fastStepUp(t, sess)

	exp := env.now.UTC().Add(180 * 24 * time.Hour).Truncate(time.Second)
	node := &store.Node{
		Name:              "offline-rev-node",
		ConnectionMode:    store.NodeConnectionModeReverse,
		AgentID:           "agent-offline-rev-01",
		CoreType:          "none",
		CoreConfigJSON:    "{}",
		ConfigMode:        "managed",
		LastCertSerialHex: "00deadbeefcafe01",
		LastCertExpiresAt: &exp,
		Enabled:           true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	// List & detail endpoints expose persisted cert serial & expiry even while tunnel is offline.
	listRec := env.doReq(http.MethodGet, "/api/v1/nodes", nil, sess)
	require.Equal(t, http.StatusOK, listRec.Code)
	var listResp ListEnvelope[NodeDTO]
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &listResp))
	require.Len(t, listResp.Items, 1)
	assert.Equal(t, "deadbeefcafe01", listResp.Items[0].LastCertSerialHex)
	require.NotNil(t, listResp.Items[0].LastCertExpiresAt)
	assert.True(t, listResp.Items[0].LastCertExpiresAt.UTC().Equal(exp))

	idStr := strconv.FormatInt(node.ID, 10)
	detailRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+idStr+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, detailRec.Code, detailRec.Body.String())
	var detail NodeDetailDTO
	require.NoError(t, json.Unmarshal(detailRec.Body.Bytes(), &detail))
	assert.Equal(t, "deadbeefcafe01", detail.Node.LastCertSerialHex)
	assert.Equal(t, pki.CertStatusValid, detail.MTLSCert.Status)
	assert.Equal(t, "deadbeefcafe01", detail.MTLSCert.Serial)
	require.NotNil(t, detail.MTLSCert.NotAfter)
	assert.True(t, detail.MTLSCert.NotAfter.UTC().Equal(exp))

	// Revoke offline reverse node with empty body -> resolves persisted serial without 400.
	revRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/pki/revoke", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, revRec.Code, revRec.Body.String())
	var revResp RevokeNodePKIResponse
	require.NoError(t, json.Unmarshal(revRec.Body.Bytes(), &revResp))
	assert.True(t, revResp.OK)
	assert.Equal(t, node.ID, revResp.NodeID)
	assert.Equal(t, "deadbeefcafe01", revResp.SerialHex)
	assert.Zero(t, revResp.SessionsClosed)

	revoked, err := env.st.IsCertSerialRevoked(ctx, "DEADBEEFCAFE01")
	require.NoError(t, err)
	assert.True(t, revoked)
}

func TestR2ReverseNodePKIDetailAndRevokeIgnoreStaleLocalCertFile(t *testing.T) {
	pkiDir := t.TempDir()
	nodesDir := filepath.Join(pkiDir, "nodes")
	require.NoError(t, os.MkdirAll(nodesDir, 0o700))

	// Write a stale local node cert file with serial 0xaaaa matching the reverse node's name.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(0xaaaa),
		Subject:      pkix.Name{CommonName: "rev-stale-file"},
		NotBefore:    now.Add(-24 * time.Hour),
		NotAfter:     now.Add(90 * 24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	require.NoError(t, os.WriteFile(filepath.Join(nodesDir, "rev-stale-file.crt"), certPEM, 0o600))

	env := newTestEnv(t, func(cfg *Config) {
		cfg.PKIDir = pkiDir
	})
	ctx := context.Background()
	sess := env.fastLogin(t)
	env.fastStepUp(t, sess)

	exp := env.now.UTC().Add(200 * 24 * time.Hour).Truncate(time.Second)
	node := &store.Node{
		Name:              "rev-stale-file",
		ConnectionMode:    store.NodeConnectionModeReverse,
		AgentID:           "agent-rev-stale-01",
		CoreType:          "none",
		CoreConfigJSON:    "{}",
		ConfigMode:        "managed",
		LastCertSerialHex: "bbbb",
		LastCertExpiresAt: &exp,
		Enabled:           true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	idStr := strconv.FormatInt(node.ID, 10)
	detailRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+idStr+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, detailRec.Code, detailRec.Body.String())
	var detail NodeDetailDTO
	require.NoError(t, json.Unmarshal(detailRec.Body.Bytes(), &detail))
	assert.Equal(t, "bbbb", detail.MTLSCert.Serial, "reverse node detail must ignore stale local cert file serial aaaa")
	assert.Equal(t, pki.CertStatusValid, detail.MTLSCert.Status)
	require.NotNil(t, detail.MTLSCert.NotAfter)
	assert.True(t, detail.MTLSCert.NotAfter.UTC().Equal(exp))

	revRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/pki/revoke", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, revRec.Code, revRec.Body.String())
	var revResp RevokeNodePKIResponse
	require.NoError(t, json.Unmarshal(revRec.Body.Bytes(), &revResp))
	assert.Equal(t, "bbbb", revResp.SerialHex, "reverse node revoke must revoke persisted serial bbbb, not stale local file aaaa")

	revokedB, err := env.st.IsCertSerialRevoked(ctx, "bbbb")
	require.NoError(t, err)
	assert.True(t, revokedB)
	revokedA, err := env.st.IsCertSerialRevoked(ctx, "aaaa")
	require.NoError(t, err)
	assert.False(t, revokedA)
}

func TestR2AdminResetPasswordFifthStepUpFailureRevokesSessionAndDisconnectsSSE(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.StepUpLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 30, Window: time.Minute, Now: cfg.Now})
	})
	ctx := context.Background()
	sess := env.fastLogin(t)

	target, err := env.srv.auth.CreateAdminWithActorAndRole(ctx, "admin", "reset-target", "TargetPass#123456", auth.RoleOperator)
	require.NoError(t, err)
	targetIDStr := strconv.FormatInt(target.ID, 10)

	// Open a live SSE stream bound to the owner's session.
	sseCtx, cancelSSE := context.WithCancel(context.Background())
	defer cancelSSE()
	sseReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/v1/events/stream", nil).WithContext(sseCtx)
	for _, c := range sess.cookies {
		sseReq.AddCookie(c)
	}
	sseRec := newSyncResponseRecorder()
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		env.srv.ServeHTTP(sseRec, sseReq)
	}()
	require.Eventually(t, func() bool {
		return env.srv.sseHub.ClientCount() == 1
	}, 2*time.Second, 10*time.Millisecond)

	// First 7 failed step-up attempts on reset-password return 400 with remaining-attempts detail
	// and keep session/SSE alive (progressive cooldown kicks in after failure 3).
	for i := range 7 {
		rec := env.doReq(http.MethodPost, "/api/v1/admins/"+targetIDStr+"/reset-password", map[string]any{
			"new_password":     "FreshTargetPass#9999",
			"current_password": "WrongOwnerPassword#1",
		}, sess)
		require.Equalf(t, http.StatusBadRequest, rec.Code, "attempt %d: %s", i+1, rec.Body.String())
		rem := auth.MaxStepUpFailuresPerSession - (i + 1)
		assert.Contains(t, rec.Body.String(), strconv.Itoa(rem)+" attempt")
		if i == 2 {
			// Rapid 4th attempt before cooldown elapses MUST be throttled with 429.
			throttled := env.doReq(http.MethodPost, "/api/v1/admins/"+targetIDStr+"/reset-password", map[string]any{
				"new_password":     "FreshTargetPass#9999",
				"current_password": "WrongOwnerPassword#1",
			}, sess)
			require.Equal(t, http.StatusTooManyRequests, throttled.Code, throttled.Body.String())
			assert.NotEmpty(t, throttled.Header().Get("Retry-After"))
		}
		if i >= 2 {
			env.advance(6 * time.Minute)
		}
	}
	assert.Equal(t, 1, env.srv.sseHub.ClientCount(), "SSE client must stay connected before 8th failure")

	// 8th consecutive failed attempt MUST return 401 session_revoked (never 500!), clear cookies, and drop SSE!
	rec8 := env.doReq(http.MethodPost, "/api/v1/admins/"+targetIDStr+"/reset-password", map[string]any{
		"new_password":     "FreshTargetPass#9999",
		"current_password": "WrongOwnerPassword#1",
	}, sess)
	require.Equal(t, http.StatusUnauthorized, rec8.Code, rec8.Body.String())
	assert.Contains(t, rec8.Body.String(), "session_revoked")
	assert.Contains(t, strings.Join(rec8.Header().Values("Set-Cookie"), ";"), "Max-Age=0")

	select {
	case <-sseDone:
	case <-time.After(2 * time.Second):
		t.Fatal("expected SSE connection to close on 8th failed reset-password step-up")
	}
	assert.Equal(t, 0, env.srv.sseHub.ClientCount())

	meAfter := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	assert.Equal(t, http.StatusUnauthorized, meAfter.Code)
}

func TestR2ChangePasswordAndTOTPDisableCloseStepUpAndCrossSessionTOTPBackoffBypass(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 100, Window: time.Minute, Now: cfg.Now})
		cfg.StepUpLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 100, Window: time.Minute, Now: cfg.Now})
	})

	// 1. 8 consecutive failed attempts on change-password (no TOTP yet) revoke the session.
	s1 := env.fastLogin(t)
	for i := range 7 {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
			"current_password": "WrongPassword#12345",
			"new_password":     "NewStrongPass#2026!",
		}, s1)
		require.Equalf(t, http.StatusBadRequest, rec.Code, "change-password attempt %d", i+1)
		if i >= 2 {
			env.advance(6 * time.Minute)
		}
	}
	rec8 := env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": "WrongPassword#12345",
		"new_password":     "NewStrongPass#2026!",
	}, s1)
	require.Equal(t, http.StatusUnauthorized, rec8.Code, rec8.Body.String())
	assert.Contains(t, rec8.Body.String(), "session_revoked")
	assert.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s1).Code)

	// 2. Enable TOTP on the admin account (advance past stepUpBackoff cooldown from step 1).
	env.advance(6 * time.Minute)
	s2 := env.fastLogin(t)
	env.stepUp(t, s2)
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, s2)
	require.Equal(t, http.StatusOK, setupRec.Code)
	var setupResp TOTPSetupResponse
	require.NoError(t, json.Unmarshal(setupRec.Body.Bytes(), &setupResp))
	code1, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	require.NoError(t, err)
	enableRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": code1}, s2)
	require.Equal(t, http.StatusOK, enableRec.Code)

	// Helper to log in with password + TOTP on a new session.
	loginWithTOTP := func() *clientSession {
		env.advance(35 * time.Second)
		chalRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
			"username": "admin",
			"password": env.adminPwd,
		}, nil)
		require.Equal(t, http.StatusOK, chalRec.Code)
		var lr LoginResponse
		require.NoError(t, json.Unmarshal(chalRec.Body.Bytes(), &lr))
		code, genErr := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
		require.NoError(t, genErr)
		totpRec := env.doReq(http.MethodPost, "/api/v1/auth/totp", map[string]string{
			"challenge_token": lr.ChallengeToken,
			"code":            code,
		}, nil)
		require.Equal(t, http.StatusOK, totpRec.Code)
		var out LoginResponse
		require.NoError(t, json.Unmarshal(totpRec.Body.Bytes(), &out))
		return &clientSession{cookies: totpRec.Result().Cookies(), csrf: out.CSRFToken}
	}

	// 3. 8 consecutive failed password attempts on totp/disable revoke the session with 401 session_revoked.
	sDisable := loginWithTOTP()
	for i := range 7 {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
			"password": "WrongPassword#12345",
			"code":     "000000",
		}, sDisable)
		require.Equalf(t, http.StatusBadRequest, rec.Code, "totp/disable attempt %d", i+1)
		if i >= 2 {
			env.advance(6 * time.Minute)
		}
	}
	recDis8 := env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
		"password": "WrongPassword#12345",
		"code":     "000000",
	}, sDisable)
	require.Equal(t, http.StatusUnauthorized, recDis8.Code, recDis8.Body.String())
	assert.Contains(t, recDis8.Body.String(), "session_revoked")
	assert.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sDisable).Code)

	// 4. Cross-session TOTP brute-force bypass closed: 3 bad TOTP codes via change-password on sessA
	// + 2 bad TOTP codes via totp/disable on sessB MUST trip per-account totpBackoff -> sessC gets 429!
	env.advance(6 * time.Minute)
	sessA := loginWithTOTP()
	sessB := loginWithTOTP()
	sessC := loginWithTOTP()

	for i := range 3 {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
			"current_password": env.adminPwd,
			"new_password":     "NewStrongPass#2026!",
			"totp_code":        "000000",
		}, sessA)
		require.Equalf(t, http.StatusBadRequest, rec.Code, "sessA change-password bad TOTP %d", i+1)
	}
	for i := range 2 {
		// Advance past short stepUpBackoff cooldown so attempt reaches totpBackoff counter.
		env.advance(20 * time.Second)
		rec := env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
			"password": env.adminPwd,
			"code":     "000000",
		}, sessB)
		require.Equalf(t, http.StatusBadRequest, rec.Code, "sessB totp/disable bad TOTP %d", i+1)
	}

	// Attempt #6 on fresh sessC across change-password, totp/disable, and step-up MUST all return 429 + Retry-After.
	for _, tc := range []struct {
		path string
		body map[string]string
	}{
		{"/api/v1/auth/change-password", map[string]string{"current_password": env.adminPwd, "new_password": "NewStrongPass#2026!", "totp_code": "111111"}},
		{"/api/v1/auth/totp/disable", map[string]string{"password": env.adminPwd, "code": "111111"}},
		{"/api/v1/auth/step-up", map[string]string{"password": env.adminPwd, "totp_code": "111111"}},
	} {
		throttled := env.doReq(http.MethodPost, tc.path, tc.body, sessC)
		assert.Equalf(t, http.StatusTooManyRequests, throttled.Code, "expected 429 on %s: %s", tc.path, throttled.Body.String())
		assert.NotEmpty(t, throttled.Header().Get("Retry-After"))
	}
}

func TestR2TOTPBackoffAlertDispatchesCriticalTelegramDedupedAndSSE(t *testing.T) {
	t.Parallel()
	mockNotifier := NewMockAlertNotifier(t)
	var notifiedCount atomic.Int32
	mockNotifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev metrics.AlertEvent) bool {
		return ev.RuleName == "security:totp_backoff" &&
			ev.Severity == metrics.SeverityCritical &&
			strings.Contains(ev.Message, "admin")
	})).RunAndReturn(func(context.Context, metrics.AlertEvent) error {
		notifiedCount.Add(1)
		return nil
	}).Times(2)

	env := newTestEnv(t, func(cfg *Config) {
		cfg.AlertNotifier = mockNotifier
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 100, Window: time.Minute, Now: cfg.Now})
	})
	sess := env.fastLogin(t)

	// Subscribe an SSE client so we verify PublishAlertTransition receives the critical alert.
	sseCtx, cancelSSE := context.WithCancel(context.Background())
	defer cancelSSE()
	sseReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/v1/events/stream", nil).WithContext(sseCtx)
	for _, c := range sess.cookies {
		sseReq.AddCookie(c)
	}
	sseRec := newSyncResponseRecorder()
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		env.srv.ServeHTTP(sseRec, sseReq)
	}()
	require.Eventually(t, func() bool {
		return env.srv.sseHub.ClientCount() == 1
	}, 2*time.Second, 10*time.Millisecond)

	adminIdent := auth.AdminIdentity{ID: 1, Username: "admin", Role: auth.RoleOwner, TOTPEnabled: true}

	// 1. First trigger -> notifies Telegram (count=1), writes critical AlertEvent, broadcasts SSE.
	env.srv.handleTOTPBackoffAlert(context.Background(), adminIdent, "198.51.100.42", 10*time.Second)
	assert.Equal(t, int32(1), notifiedCount.Load())

	require.Eventually(t, func() bool {
		body := sseRec.bodyString()
		return strings.Contains(body, "event: alert_transition") &&
			strings.Contains(body, `"rule_name":"security:totp_backoff"`) &&
			strings.Contains(body, `"severity":"critical"`)
	}, 2*time.Second, 10*time.Millisecond)

	// 2. Second trigger within dedup window (5m) -> deduplicates Telegram SendAlert (stays count=1).
	env.advance(2 * time.Minute)
	env.srv.handleTOTPBackoffAlert(context.Background(), adminIdent, "198.51.100.42", 30*time.Second)
	assert.Equal(t, int32(1), notifiedCount.Load(), "second trigger inside dedup window must not spam notifier")

	// 3. After dedup window (>5m) -> notifies Telegram again (count=2).
	env.advance(4 * time.Minute)
	env.srv.handleTOTPBackoffAlert(context.Background(), adminIdent, "198.51.100.42", 90*time.Second)
	assert.Equal(t, int32(2), notifiedCount.Load())

	// Verify DB AlertEvent persisted with critical severity.
	events, err := env.st.ListAlertEventsFiltered(context.Background(), metrics.AlertStateResolved, store.AlertSourceWebhook, 20)
	require.NoError(t, err)
	foundCritical := false
	for _, ev := range events {
		if ev.RuleName == "security:totp_backoff" && ev.Severity == metrics.SeverityCritical {
			foundCritical = true
			break
		}
	}
	assert.True(t, foundCritical, "expected critical security:totp_backoff event in alert_events")

	cancelSSE()
	<-sseDone
}

type r2TestAndZoneProvider struct {
	fakeServerZoneDNSProvider
}

func (p *r2TestAndZoneProvider) TestConnection(context.Context) (ipmgmt.ConnectionTestResult, error) {
	return ipmgmt.ConnectionTestResult{OK: true, Detail: "ok", AccountHint: "example.com"}, nil
}

func TestR2StepUpAuditAndAllowedCustomAPIOrigins(t *testing.T) {
	t.Parallel()
	reg := ipmgmt.NewRegistry()
	resolver := &trackingProviderResolver{
		prov: &r2TestAndZoneProvider{
			fakeServerZoneDNSProvider: fakeServerZoneDNSProvider{
				zones: []ipmgmt.DNSZone{{ID: "z1", Name: "example.com"}},
			},
		},
	}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = resolver
		cfg.AllowedCustomAPIOrigins = []string{
			"https://cf-proxy.example.com",
			"https://tg-proxy.example.com:8443",
		}
	})
	ctx := context.Background()
	sess := env.fastLogin(t)

	// 1. Public /api/v1/health MUST NOT expose allowed_custom_api_origins.
	healthRec := env.doReq(http.MethodGet, "/api/v1/health", nil, nil)
	require.Equal(t, http.StatusOK, healthRec.Code)
	assert.NotContains(t, healthRec.Body.String(), "cf-proxy.example.com")
	assert.NotContains(t, healthRec.Body.String(), "tg-proxy.example.com")

	// 2. Authenticated GET /api/v1/settings/telegram exposes allowed_custom_api_origins.
	tgGetRec := env.doReq(http.MethodGet, "/api/v1/settings/telegram", nil, sess)
	require.Equal(t, http.StatusOK, tgGetRec.Code)
	var tgDTO TelegramSettingsDTO
	require.NoError(t, json.Unmarshal(tgGetRec.Body.Bytes(), &tgDTO))
	assert.Equal(t, []string{"https://cf-proxy.example.com", "https://tg-proxy.example.com:8443"}, tgDTO.AllowedCustomAPIOrigins)

	// 3. Authenticated GET /api/v1/providers/catalog turns base_url into select options using allowed_custom_api_origins.
	catRec := env.doReq(http.MethodGet, "/api/v1/providers/catalog", nil, sess)
	require.Equal(t, http.StatusOK, catRec.Code)
	var catResp ListEnvelope[ProviderDescriptorDTO]
	require.NoError(t, json.Unmarshal(catRec.Body.Bytes(), &catResp))
	require.Len(t, catResp.Items, 1)
	var baseURLField *ProviderFieldDTO
	for i := range catResp.Items[0].Fields {
		if catResp.Items[0].Fields[i].Key == "base_url" {
			baseURLField = &catResp.Items[0].Fields[i]
			break
		}
	}
	require.NotNil(t, baseURLField)
	assert.Equal(t, "select", baseURLField.Type)
	assert.Equal(t, []string{
		ipmgmt.DefaultCloudflareBaseURL,
		"https://cf-proxy.example.com/client/v4",
		"https://tg-proxy.example.com:8443/client/v4",
	}, baseURLField.Options)

	// 4. Step-up enforcement before verifying step-up:
	// - POST /providers, POST /providers/test, POST /providers/zones (ad-hoc), PUT /settings/telegram -> 403 step_up_required
	for _, tc := range []struct {
		method string
		path   string
		body   map[string]any
	}{
		{http.MethodPost, "/api/v1/providers", map[string]any{"name": "cf-1", "kind": "cloudflare", "config": map[string]string{"api_token": "tok-1"}}},
		{http.MethodPost, "/api/v1/providers/test", map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "tok-1"}}},
		{http.MethodPost, "/api/v1/providers/zones", map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "tok-1"}}},
		{http.MethodPut, "/api/v1/settings/telegram", map[string]any{"enabled": false, "allowed_chat_ids": []int64{}, "api_base_url": "https://api.telegram.org"}},
		{http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
			"title":                   "Custom",
			"custom_template_enabled": true,
			"custom_template_html":    "<!DOCTYPE html><html><body>{{.Title}}</body></html>",
		}},
	} {
		rec := env.doReq(tc.method, tc.path, tc.body, sess)
		require.Equalf(t, http.StatusForbidden, rec.Code, "%s %s must require step-up: %s", tc.method, tc.path, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "step_up_required")
	}

	// Non-template appearance update on PUT /settings/subscription-page still works WITHOUT step-up!
	appearRec := env.doReq(http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
		"title":        "Friendly Brand",
		"default_lang": "en",
	}, sess)
	require.Equal(t, http.StatusOK, appearRec.Code, appearRec.Body.String())

	// 5. Complete step-up -> create provider with allowed custom origin, test, list zones, and verify audit events!
	env.stepUp(t, sess)
	const secretTok = "cf-super-secret-audit-tok"
	customURL := "https://cf-proxy.example.com/client/v4"
	createRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-proxy-prov",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": secretTok, "base_url": customURL},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created ProviderDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))

	testRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
	}, sess)
	require.Equal(t, http.StatusOK, testRec.Code, testRec.Body.String())

	zonesRec := env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
	}, sess)
	require.Equal(t, http.StatusOK, zonesRec.Code, zonesRec.Body.String())

	// Verify provider.test and provider.zones.list audit entries record provider_id, kind, custom_base_url, and ZERO secrets.
	testAudits, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "provider.test", Limit: 5})
	require.NoError(t, err)
	require.NotEmpty(t, testAudits)
	assert.Contains(t, testAudits[0].MetaJSON, `"kind":"cloudflare"`)
	assert.Contains(t, testAudits[0].MetaJSON, `"custom_base_url":"`+customURL+`"`)
	assert.Contains(t, testAudits[0].MetaJSON, `"provider_id":`+strconv.FormatInt(created.ID, 10))
	assertNoSecretLeak(t, "audit provider.test", testAudits[0].MetaJSON, secretTok)

	zonesAudits, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "provider.zones.list", Limit: 5})
	require.NoError(t, err)
	require.NotEmpty(t, zonesAudits)
	assert.Contains(t, zonesAudits[0].MetaJSON, `"kind":"cloudflare"`)
	assert.Contains(t, zonesAudits[0].MetaJSON, `"custom_base_url":"`+customURL+`"`)
	assert.Contains(t, zonesAudits[0].MetaJSON, `"provider_id":`+strconv.FormatInt(created.ID, 10))
	assertNoSecretLeak(t, "audit provider.zones.list", zonesAudits[0].MetaJSON, secretTok)

	// Custom template update succeeds after step-up.
	tplRec := env.doReq(http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
		"title":                   "Custom",
		"custom_template_enabled": true,
		"custom_template_html":    "<!DOCTYPE html><html><body>{{.Title}}</body></html>",
	}, sess)
	require.Equal(t, http.StatusOK, tplRec.Code, tplRec.Body.String())

	// Saved-provider PATCH & DELETE require step-up on a fresh non-stepped-up session.
	freshSess := env.fastLogin(t)
	provPath := "/api/v1/providers/" + strconv.FormatInt(created.ID, 10)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPatch, provPath, map[string]any{"name": "renamed"}, freshSess).Code)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodDelete, provPath, nil, freshSess).Code)
	// Read-only saved-provider test and zone listing work smoothly without step-up.
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPost, provPath+"/test", nil, freshSess).Code)
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
	}, freshSess).Code)
}

func TestR2ProbeAgentPerAdminRateLimit(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	nc.EXPECT().ProbeAgent(mock.Anything, "10.250.0.10:9223").Return(&clustersync.AgentProbeResult{
		AgentVersion: "0.1.0",
		CoreType:     "none",
		Hostname:     "edge-1",
	}, nil).Times(16)

	// Exercise the default server ProbeAgentLimiter (15/min per admin).
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})

	sessOwner := env.fastLogin(t)
	_, err := env.srv.auth.CreateAdminWithActorAndRole(context.Background(), "admin", "probe-op", "ProbeOpPass#12345", auth.RoleOperator)
	require.NoError(t, err)
	opLogin := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "probe-op",
		"password": "ProbeOpPass#12345",
	}, nil)
	require.Equal(t, http.StatusOK, opLogin.Code)
	var opResp LoginResponse
	require.NoError(t, json.Unmarshal(opLogin.Body.Bytes(), &opResp))
	sessOp := &clientSession{cookies: opLogin.Result().Cookies(), csrf: opResp.CSRFToken}

	body := map[string]string{"agent_addr": "10.250.0.10:9223"}
	for i := range 15 {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", body, sessOwner)
		require.Equalf(t, http.StatusOK, rec.Code, "default probe-agent request %d/15 must succeed", i+1)
	}

	limited := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", body, sessOwner)
	require.Equal(t, http.StatusTooManyRequests, limited.Code, limited.Body.String())
	assert.Contains(t, limited.Body.String(), "rate_limited")
	assert.NotEmpty(t, limited.Header().Get("Retry-After"))

	// Per-admin bucket: operator is NOT blocked by owner's rate-limit exhaustion.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", body, sessOp).Code)
}
