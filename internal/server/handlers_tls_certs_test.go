package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestNodeTLSCertsHandlersAuthAuditAndErrors(t *testing.T) {
	t.Parallel()
	tlsSvc := NewMockNodeTLSCertService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.TLSCerts = tlsSvc
	})
	sess := env.fastLogin(t)

	node := &store.Node{
		Name:           "tls-api-node",
		ConnectionMode: store.NodeConnectionModeDirect,
		AgentAddr:      "192.0.2.30:9223",
		PublicIPv4:     "192.0.2.30",
		PublicDomain:   "edge.example.com",
		CoreType:       "xray",
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(context.Background(), node))
	nidStr := strconv.FormatInt(node.ID, 10)

	// Unauthenticated request returns 401.
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/nodes/"+nidStr+"/tls-certs", nil)
	recUnauth := httptest.NewRecorder()
	env.srv.ServeHTTP(recUnauth, reqUnauth)
	assert.Equal(t, http.StatusUnauthorized, recUnauth.Code)

	// List node TLS certs never exposes KeyPEMEnc.
	now := time.Now().UTC().Truncate(time.Second)
	exp := now.Add(60 * 24 * time.Hour)
	cert := store.NodeTLSCert{
		ID:                7,
		NodeID:            node.ID,
		Domain:            "edge.example.com",
		ChallengeType:     store.NodeTLSChallengeDNS01,
		Status:            store.NodeTLSCertStatusValid,
		CertPEM:           "CERT-PEM",
		KeyPEMEnc:         []byte("SECRET-ENCRYPTED-KEY"),
		NotBefore:         &now,
		NotAfter:          &exp,
		Issuer:            "Let's Encrypt",
		FingerprintSHA256: "deadbeef",
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	tlsSvc.EXPECT().ListNodeCerts(mock.Anything, node.ID).Return([]store.NodeTLSCert{cert}, nil).Once()

	recList := env.doReq(http.MethodGet, "/api/v1/nodes/"+nidStr+"/tls-certs", nil, sess)
	require.Equal(t, http.StatusOK, recList.Code)
	assert.NotContains(t, recList.Body.String(), "key_pem")
	assert.NotContains(t, recList.Body.String(), "SECRET-ENCRYPTED-KEY")

	var listResp ListNodeTLSCertsResponse
	require.NoError(t, json.Unmarshal(recList.Body.Bytes(), &listResp))
	require.Len(t, listResp.Items, 1)
	assert.Equal(t, "edge.example.com", listResp.Items[0].Domain)
	assert.True(t, listResp.Items[0].HasCert)

	// POST renew without CSRF fails 403.
	reqNoCSRF := httptest.NewRequest(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil)
	for _, c := range sess.cookies {
		reqNoCSRF.AddCookie(c)
	}
	recNoCSRF := httptest.NewRecorder()
	env.srv.ServeHTTP(recNoCSRF, reqNoCSRF)
	assert.Equal(t, http.StatusForbidden, recNoCSRF.Code)

	// Valid POST renew succeeds and writes audit event.
	tlsSvc.EXPECT().RenewNodeCert(mock.Anything, node.ID, int64(7)).Return(&cert, nil).Once()
	recRenew := env.doReq(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil, sess)
	require.Equal(t, http.StatusOK, recRenew.Code)

	auditRows, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, auditRows)
	assert.Equal(t, "node.tls_cert.renew", auditRows[0].Action)

	// Invalid precondition error returns 400.
	tlsSvc.EXPECT().RenewNodeCert(mock.Anything, node.ID, int64(7)).Return(nil, clustersync.ErrNodeTLSCertInvalid).Once()
	recBad := env.doReq(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil, sess)
	assert.Equal(t, http.StatusBadRequest, recBad.Code)

	// Internal filesystem / secret error on renew MUST be sanitized in 502 response.
	tlsSvc.EXPECT().RenewNodeCert(mock.Anything, node.ID, int64(7)).Return(nil, errors.New("open /var/lib/waygate/pki/ca.key: permission denied Authorization: leaked-tok")).Once()
	recInternal := env.doReq(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil, sess)
	assert.Equal(t, http.StatusBadGateway, recInternal.Code)
	assert.NotContains(t, recInternal.Body.String(), "/var/lib/waygate")
	assert.NotContains(t, recInternal.Body.String(), "permission denied")
	assert.NotContains(t, recInternal.Body.String(), "leaked-tok")

	// Validation error containing an internal path fragment is also sanitized.
	tlsSvc.EXPECT().RenewNodeCert(mock.Anything, node.ID, int64(7)).Return(nil, fmt.Errorf("%w: cannot read /etc/waygate/secret.pem", clustersync.ErrNodeTLSCertInvalid)).Once()
	recBadPath := env.doReq(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil, sess)
	assert.Equal(t, http.StatusBadRequest, recBadPath.Code)
	assert.NotContains(t, recBadPath.Body.String(), "/etc/waygate")
}

type fakeServerZoneDNSProvider struct {
	zones []ipmgmt.DNSZone
}

func (f *fakeServerZoneDNSProvider) Kind() string                           { return "cloudflare" }
func (f *fakeServerZoneDNSProvider) ValidateConfig(map[string]string) error { return nil }
func (f *fakeServerZoneDNSProvider) Capabilities() ipmgmt.Capabilities      { return ipmgmt.Capabilities{} }
func (f *fakeServerZoneDNSProvider) UpdateRecords(context.Context, ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error) {
	return nil, nil
}
func (f *fakeServerZoneDNSProvider) UpsertTXTRecord(context.Context, ipmgmt.TXTUpsertRequest) (ipmgmt.TXTRecordChange, error) {
	return ipmgmt.TXTRecordChange{}, nil
}
func (f *fakeServerZoneDNSProvider) DeleteTXTRecord(context.Context, ipmgmt.TXTDeleteRequest) error {
	return nil
}
func (f *fakeServerZoneDNSProvider) ListZones(context.Context) ([]ipmgmt.DNSZone, error) {
	return f.zones, nil
}

type fakeServerProviderResolver struct {
	byID map[int64]ipmgmt.DNSProvider
}

func (r *fakeServerProviderResolver) ResolveDNSProvider(_ context.Context, providerID int64) (ipmgmt.DNSProvider, error) {
	if p, ok := r.byID[providerID]; ok {
		return p, nil
	}
	return nil, store.ErrNotFound
}

type delegatingTLSCertService struct {
	mgr *clustersync.NodeTLSCertManager
}

func (d *delegatingTLSCertService) ListNodeCerts(ctx context.Context, nodeID int64) ([]store.NodeTLSCert, error) {
	return d.mgr.ListNodeCerts(ctx, nodeID)
}
func (d *delegatingTLSCertService) RenewNodeCert(ctx context.Context, nodeID, certID int64) (*store.NodeTLSCert, error) {
	return d.mgr.RenewNodeCert(ctx, nodeID, certID)
}
func (d *delegatingTLSCertService) ValidateNodeManagedTLSCerts(ctx context.Context, node store.Node) error {
	return d.mgr.ValidateNodeManagedTLSCerts(ctx, node)
}
func (d *delegatingTLSCertService) ReconcileNodeDesiredCerts(ctx context.Context, node store.Node) ([]store.NodeTLSCert, int64, error) {
	return d.mgr.ReconcileNodeDesiredCerts(ctx, node)
}

func TestNodeCreateAndPatchManagedACMEValidationAndReconcile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	delegate := &delegatingTLSCertService{}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.TLSCerts = delegate
	})

	prov := &store.Provider{
		Name:      "cf-server-test",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: "v1:e30=",
	}
	require.NoError(t, env.st.CreateProvider(ctx, prov))

	mgr, err := clustersync.NewNodeTLSCertManager(clustersync.NodeTLSCertManagerConfig{
		Store: env.st,
		Box:   env.box,
		Providers: &fakeServerProviderResolver{
			byID: map[int64]ipmgmt.DNSProvider{
				prov.ID: &fakeServerZoneDNSProvider{
					zones: []ipmgmt.DNSZone{{ID: "zone-1", Name: "example.com"}},
				},
			},
		},
	})
	require.NoError(t, err)
	delegate.mgr = mgr

	sess := env.fastLogin(t)

	// 1. POST /api/v1/nodes rejects dns01 without dns_provider_id.
	recNoProv := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "node-no-prov",
		"connection_mode": "direct",
		"agent_addr":      "192.0.2.40:9223",
		"public_ipv4":     "192.0.2.40",
		"core_type":       "xray",
		"core_config": map[string]any{
			"security_mode":      "tls",
			"tls_cert_source":    "managed_acme",
			"tls_acme_challenge": "dns01",
			"tls_sni":            "edge.example.com",
		},
		"enabled": false,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, recNoProv.Code)

	// 2. POST /api/v1/nodes rejects domain outside provider DNS zones.
	recOutside := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "node-outside",
		"connection_mode": "direct",
		"agent_addr":      "192.0.2.41:9223",
		"public_ipv4":     "192.0.2.41",
		"dns_provider_id": prov.ID,
		"core_type":       "xray",
		"core_config": map[string]any{
			"security_mode":      "tls",
			"tls_cert_source":    "managed_acme",
			"tls_acme_challenge": "dns01",
			"tls_sni":            "evil.outside.invalid",
		},
		"enabled": false,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, recOutside.Code)

	// 3. POST /api/v1/nodes rejects tls_alpn01 with explicit non-443 cdn_port.
	recBadALPN := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "node-bad-alpn",
		"connection_mode": "direct",
		"agent_addr":      "192.0.2.42:9223",
		"public_ipv4":     "192.0.2.42",
		"core_type":       "xray",
		"core_config": map[string]any{
			"security_mode":      "tls",
			"tls_cert_source":    "managed_acme",
			"tls_acme_challenge": "tls_alpn01",
			"tls_sni":            "alpn.example.com",
			"cdn_port":           8443,
		},
		"enabled": false,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, recBadALPN.Code)

	// 4. Valid POST /api/v1/nodes on disabled node succeeds and reconciles node_tls_certs immediately.
	recCreated := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "node-acme-ok",
		"connection_mode": "direct",
		"agent_addr":      "192.0.2.43:9223",
		"public_ipv4":     "192.0.2.43",
		"dns_provider_id": prov.ID,
		"core_type":       "xray",
		"core_config": map[string]any{
			"security_mode":      "tls",
			"tls_cert_source":    "managed_acme",
			"tls_acme_challenge": "dns01",
			"tls_sni":            "edge.example.com",
		},
		"enabled": false,
	}, sess)
	require.Equal(t, http.StatusCreated, recCreated.Code)
	var created NodeDTO
	require.NoError(t, json.Unmarshal(recCreated.Body.Bytes(), &created))
	nidStr := strconv.FormatInt(created.ID, 10)

	recCerts1 := env.doReq(http.MethodGet, "/api/v1/nodes/"+nidStr+"/tls-certs", nil, sess)
	require.Equal(t, http.StatusOK, recCerts1.Code)
	var list1 ListNodeTLSCertsResponse
	require.NoError(t, json.Unmarshal(recCerts1.Body.Bytes(), &list1))
	require.Len(t, list1.Items, 1)
	assert.Equal(t, "edge.example.com", list1.Items[0].Domain)
	assert.Equal(t, store.NodeTLSCertStatusPending, list1.Items[0].Status)

	// 5. PATCH /api/v1/nodes/{id} rejects outside zone domain.
	recPatchBad := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nidStr, map[string]any{
		"core_config": map[string]any{
			"security_mode":      "tls",
			"tls_cert_source":    "managed_acme",
			"tls_acme_challenge": "dns01",
			"tls_sni":            "evil.outside.invalid",
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, recPatchBad.Code)

	// 6. PATCH /api/v1/nodes/{id} on disabled node updates and prunes node_tls_certs rows.
	recPatchOK := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nidStr, map[string]any{
		"core_config": map[string]any{
			"security_mode":      "tls",
			"tls_cert_source":    "managed_acme",
			"tls_acme_challenge": "dns01",
			"tls_sni":            "sub.example.com",
		},
	}, sess)
	require.Equal(t, http.StatusOK, recPatchOK.Code)

	recCerts2 := env.doReq(http.MethodGet, "/api/v1/nodes/"+nidStr+"/tls-certs", nil, sess)
	require.Equal(t, http.StatusOK, recCerts2.Code)
	var list2 ListNodeTLSCertsResponse
	require.NoError(t, json.Unmarshal(recCerts2.Body.Bytes(), &list2))
	require.Len(t, list2.Items, 1)
	assert.Equal(t, "sub.example.com", list2.Items[0].Domain)

	// 7. PATCH /api/v1/nodes/{id} clearing managed_acme prunes stale node_tls_certs rows even when disabled.
	recPatchClear := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nidStr, map[string]any{
		"core_config": map[string]any{
			"security_mode": "reality",
		},
	}, sess)
	require.Equal(t, http.StatusOK, recPatchClear.Code)

	recCerts3 := env.doReq(http.MethodGet, "/api/v1/nodes/"+nidStr+"/tls-certs", nil, sess)
	require.Equal(t, http.StatusOK, recCerts3.Code)
	var list3 ListNodeTLSCertsResponse
	require.NoError(t, json.Unmarshal(recCerts3.Body.Bytes(), &list3))
	assert.Empty(t, list3.Items)
}
