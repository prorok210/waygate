package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
)

func issueTestDomainCertPair(t *testing.T, domain string) (string, string) {
	t.Helper()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	leaf, err := pki.IssueNodeCert(ca, domain, []netip.Addr{netip.MustParseAddr("192.0.2.10")}, []string{domain})
	require.NoError(t, err)
	return string(leaf.CertPEM), string(leaf.KeyPEM)
}

func TestTLSCertStoreSyncPrunePermissionsAndSecurity(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	certsDir := filepath.Join(base, "tls-certs")

	store, err := NewTLSCertStore(TLSCertStoreConfig{
		CertsDir: certsDir,
	})
	require.NoError(t, err)
	assert.Equal(t, certsDir, store.Dir())

	cert1, key1 := issueTestDomainCertPair(t, "edge1.example.com")
	cert2, key2 := issueTestDomainCertPair(t, "edge2.example.com")

	// Initial sync writes strict 0700 dir and 0600 PEM files.
	resp1, err := store.Sync(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{
			{Domain: "edge1.example.com", CertPEM: cert1, KeyPEM: key1},
			{Domain: "edge2.example.com", CertPEM: cert2, KeyPEM: key2},
		},
	})
	require.NoError(t, err)
	assert.True(t, resp1.Changed)
	require.Len(t, resp1.Synced, 2)
	assert.True(t, resp1.Synced[0].Changed)

	dirInfo, err := os.Stat(certsDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())

	keyInfo, err := os.Stat(resp1.Synced[0].KeyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), keyInfo.Mode().Perm())

	// Identical sync is idempotent and reports changed=false.
	resp2, err := store.Sync(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{
			{Domain: "edge1.example.com", CertPEM: cert1, KeyPEM: key1},
			{Domain: "edge2.example.com", CertPEM: cert2, KeyPEM: key2},
		},
	})
	require.NoError(t, err)
	assert.False(t, resp2.Changed)
	assert.False(t, resp2.Synced[0].Changed)

	// Rotating cert1 + removing edge2 rotates edge1 and prunes edge2 files.
	cert1New, key1New := issueTestDomainCertPair(t, "edge1.example.com")
	resp3, err := store.Sync(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{
			{Domain: "edge1.example.com", CertPEM: cert1New, KeyPEM: key1New},
		},
	})
	require.NoError(t, err)
	assert.True(t, resp3.Changed)
	assert.Equal(t, 2, resp3.Pruned) // edge2.example.com.crt and .key
	_, statErr := os.Stat(filepath.Join(certsDir, "edge2.example.com.crt"))
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Mismatched keypair and wrong SAN must be rejected fail-closed.
	_, err = store.Sync(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{
			{Domain: "edge1.example.com", CertPEM: cert1New, KeyPEM: key2},
		},
	})
	require.ErrorIs(t, err, ErrInvalidTLSCert)

	_, err = store.Sync(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{
			{Domain: "other.example.com", CertPEM: cert1New, KeyPEM: key1New},
		},
	})
	require.ErrorIs(t, err, ErrInvalidTLSCert)

	// Symlink directory must be refused.
	symlinkDir := filepath.Join(base, "tls-symlink")
	require.NoError(t, os.Symlink(certsDir, symlinkDir))
	_, err = NewTLSCertStore(TLSCertStoreConfig{CertsDir: symlinkDir})
	require.ErrorIs(t, err, ErrSymlink)

	// Symlink target cert file must be refused.
	evilTarget := filepath.Join(base, "outside.crt")
	require.NoError(t, os.WriteFile(evilTarget, []byte("evil"), 0o600))
	require.NoError(t, os.Remove(filepath.Join(certsDir, "edge1.example.com.crt")))
	require.NoError(t, os.Symlink(evilTarget, filepath.Join(certsDir, "edge1.example.com.crt")))
	_, err = store.Sync(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{
			{Domain: "edge1.example.com", CertPEM: cert1New, KeyPEM: key1New},
		},
	})
	require.ErrorIs(t, err, ErrSymlink)
}

type mockReloadCoreManager struct {
	coreType    string
	running     bool
	reloadErr   error
	reloadCalls int
	restartResp proto.RestartCoreResponse
	restartErr  error
	restartCall int
}

func (m *mockReloadCoreManager) CoreType() string { return m.coreType }
func (m *mockReloadCoreManager) Capabilities() proto.CoreCapabilities {
	return proto.CoreCapabilities{}
}
func (m *mockReloadCoreManager) Status(_ context.Context) proto.CoreStatus {
	return proto.CoreStatus{CoreType: m.coreType, CoreRunning: m.running}
}
func (m *mockReloadCoreManager) GetConfig(_ context.Context) (proto.GetCoreConfigResponse, error) {
	return proto.GetCoreConfigResponse{}, nil
}
func (m *mockReloadCoreManager) ValidateConfig(_ context.Context, _ proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	return proto.ValidateCoreConfigResponse{Valid: true}, nil
}
func (m *mockReloadCoreManager) ApplyConfig(_ context.Context, _ proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	return proto.ApplyCoreConfigResponse{Applied: true}, nil
}
func (m *mockReloadCoreManager) Restart(_ context.Context, _ proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	m.restartCall++
	return m.restartResp, m.restartErr
}
func (m *mockReloadCoreManager) Reload(_ context.Context) (proto.RestartCoreResponse, error) {
	m.reloadCalls++
	if m.reloadErr != nil {
		return proto.RestartCoreResponse{}, m.reloadErr
	}
	return proto.RestartCoreResponse{Restarted: true, Reloaded: true}, nil
}

func TestServerSyncTLSCertsEndpointAndReloadBehavior(t *testing.T) {
	t.Parallel()
	certsDir := filepath.Join(t.TempDir(), "tls-certs")
	coreMgr := &mockReloadCoreManager{
		coreType:    CoreTypeXray,
		running:     true,
		reloadErr:   errors.Join(ErrUnsupportedCoreOperation, errors.New("xray cannot reload")),
		restartResp: proto.RestartCoreResponse{Restarted: true, CoreType: CoreTypeXray},
	}

	srv, err := NewServer(ServerConfig{
		TunnelOnly:  true,
		Role:        "node",
		CoreManager: coreMgr,
		TLSCertsDir: certsDir,
	})
	require.NoError(t, err)

	// Health reports configured TLSCertsDir.
	hReq := httptest.NewRequest(http.MethodGet, proto.PathHealth, nil)
	hRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(hRec, hReq)
	require.Equal(t, http.StatusOK, hRec.Code)
	var hResp proto.HealthResponse
	require.NoError(t, json.Unmarshal(hRec.Body.Bytes(), &hResp))
	assert.Equal(t, certsDir, hResp.TLSCertsDir)

	// First sync on running xray falls back from Reload -> Restart cleanly.
	cert1, key1 := issueTestDomainCertPair(t, "node1.example.com")
	body, err := json.Marshal(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{{Domain: "node1.example.com", CertPEM: cert1, KeyPEM: key1}},
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, proto.PathTLSCertsSync, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp proto.SyncTLSCertsResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.True(t, resp.Changed)
	assert.True(t, resp.CoreReloaded)
	assert.Equal(t, 1, coreMgr.reloadCalls)
	assert.Equal(t, 1, coreMgr.restartCall)

	// SkipCoreReload suppresses restart even when cert rotates via /v1/tls-certs/sync alias.
	cert2, key2 := issueTestDomainCertPair(t, "node1.example.com")
	body2, err := json.Marshal(proto.SyncTLSCertsRequest{
		Certs:          []proto.TLSCertSyncItem{{Domain: "node1.example.com", CertPEM: cert2, KeyPEM: key2}},
		SkipCoreReload: true,
	})
	require.NoError(t, err)
	req2 := httptest.NewRequest(http.MethodPost, "/v1/tls-certs/sync", bytes.NewReader(body2))
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)
	var resp2 proto.SyncTLSCertsResponse
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &resp2))
	assert.True(t, resp2.Changed)
	assert.False(t, resp2.CoreReloaded)
	assert.Equal(t, 1, coreMgr.restartCall)

	// Strict 0600 file permissions.
	st, err := os.Stat(filepath.Join(certsDir, "node1.example.com.key"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), st.Mode().Perm())
}

func TestServerSyncTLSCertsGracefulReloadOnSingbox(t *testing.T) {
	t.Parallel()
	certsDir := filepath.Join(t.TempDir(), "tls-certs")
	coreMgr := &mockReloadCoreManager{
		coreType: CoreTypeSingbox,
		running:  true,
	}

	srv, err := NewServer(ServerConfig{
		TunnelOnly:  true,
		Role:        "node",
		CoreManager: coreMgr,
		TLSCertsDir: certsDir,
	})
	require.NoError(t, err)

	certPEM, keyPEM := issueTestDomainCertPair(t, "sb.example.com")
	body, err := json.Marshal(proto.SyncTLSCertsRequest{
		Certs: []proto.TLSCertSyncItem{{Domain: "sb.example.com", CertPEM: certPEM, KeyPEM: keyPEM}},
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, proto.PathTLSCertsSync, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp proto.SyncTLSCertsResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.True(t, resp.Changed)
	assert.True(t, resp.CoreReloaded)
	assert.Empty(t, resp.CoreReloadError)
	assert.Equal(t, 1, coreMgr.reloadCalls)
	assert.Equal(t, 0, coreMgr.restartCall)

	dirInfo, err := os.Stat(certsDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	keyInfo, err := os.Stat(filepath.Join(certsDir, "sb.example.com.key"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), keyInfo.Mode().Perm())
}
