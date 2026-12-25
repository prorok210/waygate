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
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func generateTestCertPEMPair(t *testing.T, dnsName string) string {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func testOpenAPIMirrors(t *testing.T, h *contractHarness) {
	t.Helper()
	mockMirrors := NewMockMirrorService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Mirrors = mockMirrors
	})
	sess := env.fastLogin(t)

	now := time.Now().UTC().Truncate(time.Second)
	notAfter := now.Add(365 * 24 * time.Hour)
	sample := store.SubscriptionMirror{
		ID:                 1,
		NodeID:             10,
		NodeName:           "rev-node-1",
		NodeConnectionMode: store.NodeConnectionModeReverse,
		Domain:             "m1.example.com",
		ListenMode:         store.MirrorListenModeDedicatedPort,
		ListenPort:         2096,
		TLSMode:            store.MirrorTLSModeCustomPEM,
		CertPEM:            "CERT",
		CertNotAfter:       &notAfter,
		CertIssuer:         "Example CA",
		CertFingerprint:    "deadbeef",
		Enabled:            true,
		Status:             store.MirrorStatusActive,
		LastCheckAt:        &now,
		LastLatencyMs:      19,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	mockMirrors.EXPECT().ListMirrors(mock.Anything, store.MirrorFilter{}).Return([]store.SubscriptionMirror{sample}, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/mirrors", nil, sess, http.StatusOK)

	mockMirrors.EXPECT().PreflightMirror(mock.Anything, mock.Anything).Return(&clustersync.MirrorPreflightResult{
		OK:                    false,
		NodeOnline:            true,
		NodeCoreType:          "none",
		MirrorSupported:       true,
		CanBindPrivilegedPort: false,
		ResolvedIPs:           []string{"198.51.100.10"},
		PortConflict:          false,
		Errors:                []string{"node agent lacks CAP_NET_BIND_SERVICE permission to bind privileged port 443"},
		Warnings:              []string{},
		Hints: []clustersync.MirrorPreflightHint{
			{
				Code:     "missing_cap_net_bind_service",
				Severity: "error",
				Message:  "CAP_NET_BIND_SERVICE is required",
				Hint:     "Configure systemd drop-in override",
				Snippet:  "[Service]\nAmbientCapabilities=CAP_NET_BIND_SERVICE",
			},
		},
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/mirrors/preflight", map[string]any{
		"node_id":     10,
		"domain":      "m1.example.com",
		"listen_mode": "dedicated_port",
		"listen_port": 443,
	}, sess, http.StatusOK)

	mockMirrors.EXPECT().CreateMirror(mock.Anything, mock.Anything).Return(&sample, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/mirrors", map[string]any{
		"node_id":     10,
		"domain":      "m1.example.com",
		"listen_mode": "dedicated_port",
		"listen_port": 2096,
		"tls_mode":    "custom_pem",
		"cert_pem":    "CERT",
		"key_pem":     "KEY",
	}, sess, http.StatusCreated)

	mockMirrors.EXPECT().GetMirror(mock.Anything, int64(1)).Return(&sample, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/mirrors/1", nil, sess, http.StatusOK)

	disabled := sample
	disabled.Enabled = false
	disabled.Status = store.MirrorStatusDisabled
	mockMirrors.EXPECT().UpdateMirror(mock.Anything, int64(1), mock.Anything).Return(&disabled, nil).Once()
	h.do(env, http.MethodPatch, "/api/v1/mirrors/1", map[string]any{"enabled": false}, sess, http.StatusOK)

	mockMirrors.EXPECT().CheckMirror(mock.Anything, int64(1)).Return(&sample, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/mirrors/1/check", nil, sess, http.StatusOK)

	acmeSample := sample
	acmeSample.TLSMode = store.MirrorTLSModeACMEDNS01
	acmeSample.ACMEProvider = "letsencrypt"
	acmeSample.ACMEEmail = "ops@example.com"
	acmeSample.AutoDNS = true
	dnsID := int64(3)
	acmeSample.DNSProviderID = &dnsID
	mockMirrors.EXPECT().RenewMirror(mock.Anything, int64(1)).Return(&acmeSample, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/mirrors/1/renew", nil, sess, http.StatusOK)

	mockMirrors.EXPECT().GetMirror(mock.Anything, int64(1)).Return(&sample, nil).Once()
	mockMirrors.EXPECT().DeleteMirror(mock.Anything, int64(1), false).Return(nil).Once()
	h.do(env, http.MethodDelete, "/api/v1/mirrors/1", nil, sess, http.StatusOK)

	mockMirrors.EXPECT().GetMirror(mock.Anything, int64(1)).Return(&acmeSample, nil).Once()
	mockMirrors.EXPECT().DeleteMirror(mock.Anything, int64(1), true).Return(nil).Once()
	h.do(env, http.MethodDelete, "/api/v1/mirrors/1?cleanup_dns=true", nil, sess, http.StatusOK)
}

func TestMirrorSubProxyHandlerIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)

	rev1 := &store.Node{
		Name: "rev-1", ConnectionMode: store.NodeConnectionModeReverse, AgentID: "agent-1",
		AgentAddr: "192.0.2.1:9223", PublicIPv4: "192.0.2.1", CoreType: "xray",
		RealityMode: "self_steal", RealitySNI: "www.example.com", RealityDest: "www.example.com:443",
		CoverTLSPort: 443, DirectPort: 443, TransitPort: 8443, HostLabelBase: "rev1", Enabled: true,
	}
	rev2 := &store.Node{
		Name: "rev-2", ConnectionMode: store.NodeConnectionModeReverse, AgentID: "agent-2",
		AgentAddr: "192.0.2.2:9223", PublicIPv4: "192.0.2.2", CoreType: "xray",
		RealityMode: "self_steal", RealitySNI: "www.example.com", RealityDest: "www.example.com:443",
		CoverTLSPort: 443, DirectPort: 443, TransitPort: 8443, HostLabelBase: "rev2", Enabled: true,
	}
	require.NoError(t, env.st.CreateNode(ctx, rev1))
	require.NoError(t, env.st.CreateNode(ctx, rev2))

	c1 := generateTestCertPEMPair(t, "m1.example.com")
	c2 := generateTestCertPEMPair(t, "m2.example.com")
	c3 := generateTestCertPEMPair(t, "m3.example.com")

	// Provisioning mirror owned by node 1 (must still pass /healthz over yamux).
	_, err := env.st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID: rev1.ID, Domain: "m1.example.com", ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 2096, TLSMode: store.MirrorTLSModeCustomPEM, CertPEM: c1,
		Enabled: true, Status: store.MirrorStatusProvisioning,
	})
	require.NoError(t, err)
	// Active mirror owned by node 2.
	_, err = env.st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID: rev2.ID, Domain: "m2.example.com", ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 2096, TLSMode: store.MirrorTLSModeCustomPEM, CertPEM: c2,
		Enabled: true, Status: store.MirrorStatusActive,
	})
	require.NoError(t, err)
	// Disabled mirror on node 1.
	_, err = env.st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID: rev1.ID, Domain: "m3.example.com", ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 2096, TLSMode: store.MirrorTLSModeCustomPEM, CertPEM: c3,
		Enabled: false, Status: store.MirrorStatusDisabled,
	})
	require.NoError(t, err)

	// Create test user + subscription token.
	u := &store.User{Username: "alice", Status: "active"}
	require.NoError(t, env.st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID: u.ID, Name: "default", XrayEmail: "alice@default.waygate.local",
		VLESSUUID: "11111111-1111-4111-8111-111111111111", SubToken: "00001111222233330000111122223333",
		Status: "active", TrafficResetStrategy: "none",
	}
	require.NoError(t, env.st.CreateSubscription(ctx, subRec))

	sp, err := clustersync.NewSubProvider(clustersync.SubProviderConfig{
		Store: stPtr(env.st), SubBaseURL: "https://sub.example.com", SubPrefix: "s",
	})
	require.NoError(t, err)
	subH, err := sub.NewHandler("s", sp, sub.WithTrustProxy(true))
	require.NoError(t, err)

	dynFn := func() sub.DynamicHandlerConfig { return sub.DynamicHandlerConfig{Prefix: "s"} }
	node1Proxy := NewMirrorSubProxyHandler(rev1.ID, env.st, subH, dynFn)

	// 1. Valid request on node 1's mirror serves /healthz and /s/<token>.
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Host = "m1.example.com:2096"
	req.Header.Set("X-Waygate-Mirror-Origin", "https://m1.example.com:2096")
	req.Header.Set("X-Forwarded-For", "198.51.100.42")
	rec := httptest.NewRecorder()
	node1Proxy.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	subReq := httptest.NewRequest(http.MethodGet, "/s/"+subRec.SubToken+"?format=json", nil)
	subReq.Host = "m1.example.com:2096"
	subReq.Header.Set("X-Waygate-Mirror-Origin", "https://m1.example.com:2096")
	subRecW := httptest.NewRecorder()
	node1Proxy.ServeHTTP(subRecW, subReq)
	assert.Equal(t, http.StatusOK, subRecW.Code)

	// 2. Admin API routes are strictly unreachable over reverse sub proxy.
	adminReq := httptest.NewRequest(http.MethodGet, "/api/v1/nodes", nil)
	adminReq.Host = "m1.example.com:2096"
	adminRec := httptest.NewRecorder()
	node1Proxy.ServeHTTP(adminRec, adminReq)
	assert.Equal(t, http.StatusNotFound, adminRec.Code)

	// 3. Cross-node ownership: requesting node 2's mirror over node 1's handler fails with 403.
	crossReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	crossReq.Host = "m2.example.com:2096"
	crossRec := httptest.NewRecorder()
	node1Proxy.ServeHTTP(crossRec, crossReq)
	assert.Equal(t, http.StatusForbidden, crossRec.Code)

	// 4. Disabled mirror fails with 403.
	disReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	disReq.Host = "m3.example.com:2096"
	disRec := httptest.NewRecorder()
	node1Proxy.ServeHTTP(disRec, disReq)
	assert.Equal(t, http.StatusForbidden, disRec.Code)

	// 5. Method other than GET/HEAD rejected with 405.
	postReq := httptest.NewRequest(http.MethodPost, "/s/"+subRec.SubToken, strings.NewReader("{}"))
	postReq.Host = "m1.example.com:2096"
	postRec := httptest.NewRecorder()
	node1Proxy.ServeHTTP(postRec, postReq)
	assert.Equal(t, http.StatusMethodNotAllowed, postRec.Code)

	// 6. Disabling node 1 causes fail-closed 403 even for m1.
	rev1.Enabled = false
	require.NoError(t, env.st.UpdateNode(ctx, rev1))
	disNodeReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	disNodeReq.Host = "m1.example.com:2096"
	disNodeRec := httptest.NewRecorder()
	node1Proxy.ServeHTTP(disNodeRec, disNodeReq)
	assert.Equal(t, http.StatusForbidden, disNodeRec.Code)

	// 7. Right-to-left X-Forwarded-For parsing skips trusted proxy hops and rejects spoofed left entries.
	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("10.250.0.0/24"),
	}
	assert.Equal(t, "198.51.100.77", parseValidForwardedClientIP([]string{"203.0.113.1, 198.51.100.77, 10.250.0.2"}, trusted))
	assert.Equal(t, "198.51.100.88", parseValidForwardedClientIP([]string{"203.0.113.1", "198.51.100.88, 127.0.0.1"}, trusted))
	assert.Equal(t, "127.0.0.1", parseValidForwardedClientIP([]string{"203.0.113.9, invalid-hop, 127.0.0.1"}, trusted))
	assert.Empty(t, parseValidForwardedClientIP([]string{"203.0.113.9, invalid-hop"}, trusted))
}

func TestRuntimeSettingsMirrorMergeAndPrefixHook(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)

	mgr, err := NewRuntimeSettingsManager(RuntimeSettingsConfig{
		Store: env.st,
		General: clustersync.GeneralSettings{
			SubBaseURL:         "https://primary.example.com",
			SubMirrorURLs:      []string{"https://manual1.example.com", "https://dup.example.com:2096"},
			SubPrefix:          "s",
			ProfileTitle:       "Test",
			ProfileUpdateHours: 12,
		},
	})
	require.NoError(t, err)

	var prefixHookCalls atomic.Int32
	mgr.SetOnSubPrefixChanged(func(context.Context) {
		prefixHookCalls.Add(1)
	})
	mgr.SetManagedMirrorURLs([]string{
		"https://managed1.example.com:2096",
		"https://dup.example.com:2096",
		"https://primary.example.com",
	})

	// Manual API continues returning ONLY manual sub_mirror_urls.
	manualDTO, err := mgr.GetGeneralSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"https://manual1.example.com", "https://dup.example.com:2096"}, manualDTO.SubMirrorURLs)

	// Subscription config & BuildSubMirrors return deduped active managed + manual excluding primary.
	dyn := mgr.CurrentDynamicHandlerConfig()
	assert.Equal(t, []string{
		"https://managed1.example.com:2096",
		"https://dup.example.com:2096",
		"https://manual1.example.com",
	}, dyn.MirrorURLs)
	eff := mgr.CurrentEffectiveGeneralSettings()
	assert.Equal(t, dyn.MirrorURLs, eff.SubMirrorURLs)
	links := mgr.BuildSubMirrors("tok123")
	require.Len(t, links, 3)

	// Capped at MaxSubMirrorURLs (64).
	manyManaged := make([]string, config.MaxSubMirrorURLs+5)
	for i := range manyManaged {
		manyManaged[i] = fmt.Sprintf("https://m%d.example.com:2096", i)
	}
	mgr.SetManagedMirrorURLs(manyManaged)
	assert.Len(t, mgr.CurrentEffectiveMirrorURLs(), config.MaxSubMirrorURLs)

	// Updating sub_prefix triggers OnSubPrefixChanged callback cleanly.
	_, err = mgr.UpdateGeneralSettings(ctx, UpdateGeneralSettingsRequest{
		ProfileTitle:       "Test",
		ProfileUpdateHours: 12,
		SubBaseURL:         "https://primary.example.com",
		SubPrefix:          "newpfx",
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), prefixHookCalls.Load())
}

func TestMirrorAdminHandlersAuditAndValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mockMirrors := NewMockMirrorService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Mirrors = mockMirrors
	})
	sess := env.fastLogin(t)

	now := time.Now().UTC()
	created := store.SubscriptionMirror{
		ID: 5, NodeID: 2, NodeName: "edge-2", NodeConnectionMode: store.NodeConnectionModeReverse,
		Domain: "audit.example.com", ListenMode: store.MirrorListenModeDedicatedPort, ListenPort: 2096,
		TLSMode: store.MirrorTLSModeCustomPEM, CertPEM: "CERT", KeyPEMEnc: []byte("SECRET-KEY-BYTES"),
		Enabled: true, Status: store.MirrorStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	mockMirrors.EXPECT().CreateMirror(mock.Anything, mock.Anything).Return(&created, nil).Once()

	body := map[string]any{
		"node_id": 2, "domain": "audit.example.com", "listen_port": 2096,
		"cert_pem": "CERT", "key_pem": "-----BEGIN PRIVATE KEY-----\nSECRET\n-----END PRIVATE KEY-----",
	}
	rec := env.doReq(http.MethodPost, "/api/v1/mirrors", body, sess)
	require.Equal(t, http.StatusCreated, rec.Code)
	assert.NotContains(t, rec.Body.String(), "PRIVATE KEY")

	// Verify audit_log entry exists and NEVER persists PEM key material.
	logs, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{TargetKind: "mirror", Limit: 10})
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Equal(t, "mirror.create", logs[0].Action)
	assert.NotContains(t, logs[0].MetaJSON, "PRIVATE KEY")
	assert.NotContains(t, logs[0].MetaJSON, "CERT")
	assert.NotContains(t, logs[0].MetaJSON, "0x")
	var createMeta map[string]any
	require.NoError(t, json.Unmarshal([]byte(logs[0].MetaJSON), &createMeta))
	dnsVal, hasDNSKey := createMeta["dns_provider_id"]
	assert.True(t, hasDNSKey)
	assert.Nil(t, dnsVal)

	// Invalid ?node_id query fails with 400.
	badQueryRec := env.doReq(http.MethodGet, "/api/v1/mirrors?node_id=bad", nil, sess)
	assert.Equal(t, http.StatusBadRequest, badQueryRec.Code)

	// Invalid ?cleanup_dns query fails closed with 400.
	badDelRec := env.doReq(http.MethodDelete, "/api/v1/mirrors/5?cleanup_dns=notabool", nil, sess)
	assert.Equal(t, http.StatusBadRequest, badDelRec.Code)
}

func TestMirrorAuditLogDNSProviderIDValue(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mockMirrors := NewMockMirrorService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Mirrors = mockMirrors
	})
	sess := env.fastLogin(t)

	now := time.Now().UTC()
	dnsIDCreate := int64(7)
	created := store.SubscriptionMirror{
		ID: 11, NodeID: 2, NodeName: "edge-2", NodeConnectionMode: store.NodeConnectionModeReverse,
		Domain: "dns-audit.example.com", ListenMode: store.MirrorListenModeDedicatedPort, ListenPort: 2096,
		TLSMode: store.MirrorTLSModeACMEDNS01, DNSProviderID: &dnsIDCreate, AutoDNS: true,
		Enabled: true, Status: store.MirrorStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	mockMirrors.EXPECT().CreateMirror(mock.Anything, mock.Anything).Return(&created, nil).Once()

	rec := env.doReq(http.MethodPost, "/api/v1/mirrors", map[string]any{
		"node_id": 2, "domain": "dns-audit.example.com", "listen_port": 2096,
		"tls_mode": store.MirrorTLSModeACMEDNS01, "dns_provider_id": dnsIDCreate, "auto_dns": true,
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code)

	dnsIDUpdate := int64(9)
	updatedWithDNS := created
	updatedWithDNS.DNSProviderID = &dnsIDUpdate
	mockMirrors.EXPECT().UpdateMirror(mock.Anything, int64(11), mock.Anything).Return(&updatedWithDNS, nil).Once()

	patchRec := env.doReq(http.MethodPatch, "/api/v1/mirrors/11", map[string]any{
		"dns_provider_id": dnsIDUpdate,
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code)

	updatedCleared := created
	updatedCleared.DNSProviderID = nil
	updatedCleared.AutoDNS = false
	mockMirrors.EXPECT().UpdateMirror(mock.Anything, int64(11), mock.Anything).Return(&updatedCleared, nil).Once()

	clearRec := env.doReq(http.MethodPatch, "/api/v1/mirrors/11", map[string]any{
		"clear_dns_provider": true,
		"auto_dns":           false,
	}, sess)
	require.Equal(t, http.StatusOK, clearRec.Code)

	createLogs, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "mirror.create", TargetKind: "mirror", Limit: 10})
	require.NoError(t, err)
	require.Len(t, createLogs, 1)
	assert.NotContains(t, createLogs[0].MetaJSON, "0x")
	var createMeta map[string]any
	require.NoError(t, json.Unmarshal([]byte(createLogs[0].MetaJSON), &createMeta))
	require.IsType(t, float64(0), createMeta["dns_provider_id"])
	assert.InDelta(t, float64(7), createMeta["dns_provider_id"], 0)

	updateLogs, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "mirror.update", TargetKind: "mirror", Limit: 10})
	require.NoError(t, err)
	require.Len(t, updateLogs, 2)

	var seenID9, seenNil bool
	for _, entry := range updateLogs {
		assert.NotContains(t, entry.MetaJSON, "0x")
		var meta map[string]any
		require.NoError(t, json.Unmarshal([]byte(entry.MetaJSON), &meta))
		val, ok := meta["dns_provider_id"]
		require.True(t, ok, "expected dns_provider_id key in mirror.update audit meta")
		switch v := val.(type) {
		case float64:
			if v == 9 {
				seenID9 = true
			}
		case nil:
			seenNil = true
		default:
			t.Fatalf("unexpected dns_provider_id type %T (%v) in mirror.update audit meta", val, val)
		}
	}
	assert.True(t, seenID9, "expected mirror.update audit entry with dns_provider_id=9")
	assert.True(t, seenNil, "expected mirror.update audit entry with dns_provider_id=null")
}

func TestMirrorProvisionRealTCPWriteTimeoutBypass(t *testing.T) {
	mockMirrors := NewMockMirrorService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Mirrors = mockMirrors
	})
	sess := env.fastLogin(t)

	now := time.Now().UTC()
	provisioning := store.SubscriptionMirror{
		ID: 7, NodeID: 2, NodeName: "edge-2", NodeConnectionMode: store.NodeConnectionModeReverse,
		Domain: "slow-dns01.example.com", ListenMode: store.MirrorListenModeDedicatedPort, ListenPort: 2096,
		TLSMode: store.MirrorTLSModeACMEDNS01, Enabled: true, Status: store.MirrorStatusProvisioning,
		CreatedAt: now, UpdatedAt: now,
	}
	renewed := provisioning
	renewed.Status = store.MirrorStatusActive

	var createHasDeadline, patchHasDeadline atomic.Bool
	var renewDeadlineRemaining atomic.Int64
	mockMirrors.EXPECT().CreateMirror(mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, _ clustersync.CreateMirrorInput) (*store.SubscriptionMirror, error) {
			_, ok := ctx.Deadline()
			createHasDeadline.Store(ok)
			return &provisioning, nil
		},
	).Once()
	mockMirrors.EXPECT().UpdateMirror(mock.Anything, int64(7), mock.Anything).RunAndReturn(
		func(ctx context.Context, _ int64, _ clustersync.UpdateMirrorInput) (*store.SubscriptionMirror, error) {
			_, ok := ctx.Deadline()
			patchHasDeadline.Store(ok)
			return &provisioning, nil
		},
	).Once()
	mockMirrors.EXPECT().RenewMirror(mock.Anything, int64(7)).RunAndReturn(
		func(ctx context.Context, _ int64) (*store.SubscriptionMirror, error) {
			if dl, ok := ctx.Deadline(); ok {
				renewDeadlineRemaining.Store(int64(time.Until(dl)))
			}
			// Sleep past http.Server.WriteTimeout (50ms) to verify SetWriteDeadline extended it for synchronous /renew.
			time.Sleep(110 * time.Millisecond)
			return &renewed, nil
		},
	).Once()

	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	httpSrv := &http.Server{
		Handler:           env.srv,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      50 * time.Millisecond, // must be extended by mirrorRenewContext for /renew
	}
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = httpSrv.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = httpSrv.Close()
		<-serveDone
	})

	baseURL := "http://" + ln.Addr().String()
	client := &http.Client{Timeout: 5 * time.Second}

	doAuthReq := func(method, path string, payload any) *http.Response {
		var body []byte
		if payload != nil {
			var merr error
			body, merr = json.Marshal(payload)
			require.NoError(t, merr)
		}
		req, rerr := http.NewRequestWithContext(context.Background(), method, baseURL+path, bytes.NewReader(body))
		require.NoError(t, rerr)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", baseURL)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set(auth.CSRFHeaderName, sess.csrf)
		for _, c := range sess.cookies {
			req.AddCookie(c)
		}
		resp, derr := client.Do(req)
		require.NoError(t, derr)
		return resp
	}

	dnsProvID := int64(1)
	createResp := doAuthReq(http.MethodPost, "/api/v1/mirrors", map[string]any{
		"node_id": 2, "domain": "slow-dns01.example.com", "listen_port": 2096,
		"tls_mode": store.MirrorTLSModeACMEDNS01, "dns_provider_id": dnsProvID,
	})
	defer func() { _ = createResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var createdDTO MirrorDTO
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdDTO))
	assert.Equal(t, store.MirrorStatusProvisioning, createdDTO.Status)
	assert.False(t, createHasDeadline.Load(), "async POST /api/v1/mirrors should not inject a 3-minute provision deadline")

	patchResp := doAuthReq(http.MethodPatch, "/api/v1/mirrors/7", map[string]any{
		"domain": "slow-dns01-updated.example.com",
	})
	defer func() { _ = patchResp.Body.Close() }()
	require.Equal(t, http.StatusOK, patchResp.StatusCode)
	var patchedDTO MirrorDTO
	require.NoError(t, json.NewDecoder(patchResp.Body).Decode(&patchedDTO))
	assert.Equal(t, store.MirrorStatusProvisioning, patchedDTO.Status)
	assert.False(t, patchHasDeadline.Load(), "async PATCH /api/v1/mirrors/{id} should not inject a 3-minute provision deadline")

	renewResp := doAuthReq(http.MethodPost, "/api/v1/mirrors/7/renew", nil)
	defer func() { _ = renewResp.Body.Close() }()
	require.Equal(t, http.StatusOK, renewResp.StatusCode)
	assert.Greater(t, time.Duration(renewDeadlineRemaining.Load()), 2*time.Minute)
}

func stPtr(s *store.Store) *store.Store { return s }
