package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestMirrorSettingsEndpointsValidationHydrationAndAudit(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// Unauthenticated GET rejected with 401.
	recUnauth := env.doReq(http.MethodGet, "/api/v1/settings/mirrors", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, recUnauth.Code)

	// Unsupported method returns 405.
	rec405 := env.doReq(http.MethodDelete, "/api/v1/settings/mirrors", nil, sess)
	assert.Equal(t, http.StatusMethodNotAllowed, rec405.Code)

	// Default GET returns empty zones list and defaults.
	recGet := env.doReq(http.MethodGet, "/api/v1/settings/mirrors", nil, sess)
	require.Equal(t, http.StatusOK, recGet.Code)
	var initial MirrorSettingsDTO
	require.NoError(t, json.Unmarshal(recGet.Body.Bytes(), &initial))
	assert.Empty(t, initial.Zones)
	assert.Equal(t, mirrorStrategyWordPair, initial.SubdomainStrategy)
	assert.Equal(t, mirrorDefaultTLSAuto, initial.DefaultTLSMode)
	assert.Equal(t, "letsencrypt", initial.DefaultACMEProvider)
	assert.True(t, initial.DefaultAutoDNS)
	assert.False(t, initial.DefaultDNSProxied)

	// Create a Cloudflare DNS provider and a non-DNS VM provider.
	cfProv := &store.Provider{Name: "cf-main", Kind: "cloudflare", Category: "dns", ConfigEnc: "enc"}
	require.NoError(t, env.st.CreateProvider(ctx, cfProv))
	vmProv := &store.Provider{Name: "hetzner-vm", Kind: "hetzner", Category: "vm", ConfigEnc: "enc"}
	require.NoError(t, env.st.CreateProvider(ctx, vmProv))

	// PUT referencing a VM (non-DNS) provider fails closed with 400.
	recBadProv := env.doReq(http.MethodPut, "/api/v1/settings/mirrors", UpdateMirrorSettingsRequest{
		Zones: []BoundMirrorZoneInput{
			{DNSProviderID: vmProv.ID, ZoneID: "z1", ZoneName: "example.com", IsDefault: true},
		},
		SubdomainStrategy:   mirrorStrategyWordPair,
		DefaultTLSMode:      mirrorDefaultTLSAuto,
		DefaultACMEProvider: "letsencrypt",
		DefaultAutoDNS:      true,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, recBadProv.Code)

	// PUT with prefix_word strategy missing prefix fails closed with 400.
	recBadPrefix := env.doReq(http.MethodPut, "/api/v1/settings/mirrors", UpdateMirrorSettingsRequest{
		Zones:               []BoundMirrorZoneInput{},
		SubdomainStrategy:   mirrorStrategyPrefixWord,
		SubdomainPrefix:     "",
		DefaultTLSMode:      mirrorDefaultTLSAuto,
		DefaultACMEProvider: "letsencrypt",
		DefaultAutoDNS:      true,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, recBadPrefix.Code)

	// PUT valid settings binds two zones (deduped), auto-promotes default, hydrates live provider metadata.
	recPut := env.doReq(http.MethodPut, "/api/v1/settings/mirrors", UpdateMirrorSettingsRequest{
		Zones: []BoundMirrorZoneInput{
			{DNSProviderID: cfProv.ID, ZoneID: "z-example-1", ZoneName: "Example.COM.", IsDefault: false},
			{DNSProviderID: cfProv.ID, ZoneID: "z-example-1", ZoneName: "example.com", IsDefault: false},
			{DNSProviderID: cfProv.ID, ZoneID: "z-edge-2", ZoneName: "edge.example.com", IsDefault: false},
		},
		SubdomainStrategy:   mirrorStrategyPrefixWord,
		SubdomainPrefix:     "CDN",
		DefaultTLSMode:      mirrorDefaultTLSAuto,
		DefaultACMEProvider: "letsencrypt_staging",
		DefaultACMEEmail:    "Ops@Example.com",
		DefaultAutoDNS:      true,
		DefaultDNSProxied:   true,
	}, sess)
	require.Equal(t, http.StatusOK, recPut.Code)
	var saved MirrorSettingsDTO
	require.NoError(t, json.Unmarshal(recPut.Body.Bytes(), &saved))
	require.Len(t, saved.Zones, 2)
	assert.Equal(t, "example.com", saved.Zones[0].ZoneName)
	assert.True(t, saved.Zones[0].IsDefault)
	assert.Equal(t, "cf-main", saved.Zones[0].ProviderName)
	assert.Equal(t, "cloudflare", saved.Zones[0].ProviderKind)
	assert.True(t, saved.Zones[0].CanManageTXT)
	assert.False(t, saved.Zones[0].ProviderMissing)
	assert.Equal(t, "cdn", saved.SubdomainPrefix)
	assert.Equal(t, "ops@example.com", saved.DefaultACMEEmail)
	assert.True(t, saved.DefaultDNSProxied)

	// Audit log entry recorded.
	audits, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "settings.mirrors.update", Limit: 5})
	require.NoError(t, err)
	require.Len(t, audits, 1)

	// Reloading RuntimeSettingsManager from PostgreSQL preserves persisted settings.
	reloadedMgr, err := NewRuntimeSettingsManager(RuntimeSettingsConfig{Store: env.st})
	require.NoError(t, err)
	reloadedDTO, err := reloadedMgr.GetMirrorSettings(ctx)
	require.NoError(t, err)
	require.Len(t, reloadedDTO.Zones, 2)
	assert.Equal(t, "z-example-1", reloadedDTO.Zones[0].ZoneID)

	// Deleting the DNS provider marks bound zones provider_missing=true instead of failing GET.
	require.NoError(t, env.st.DeleteProvider(ctx, cfProv.ID))
	recAfterDel := env.doReq(http.MethodGet, "/api/v1/settings/mirrors", nil, sess)
	require.Equal(t, http.StatusOK, recAfterDel.Code)
	var afterDel MirrorSettingsDTO
	require.NoError(t, json.Unmarshal(recAfterDel.Body.Bytes(), &afterDel))
	require.Len(t, afterDel.Zones, 2)
	assert.True(t, afterDel.Zones[0].ProviderMissing)
	assert.False(t, afterDel.Zones[0].CanManageTXT)
}

func TestHandleDeleteMirrorPostDeleteCleanupReturns200AndRecordsAudit(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	mockMirrors := NewMockMirrorService(t)
	env.srv.mirrors = mockMirrors

	// 1. Post-delete cleanup warning (e.g. offline node) still returns 200 OK and records mirror.delete audit with cleanup_warning.
	mockMirrors.EXPECT().GetMirror(mock.Anything, int64(42)).Return(&store.SubscriptionMirror{
		ID:         42,
		NodeID:     7,
		Domain:     "offline-del.example.com",
		ListenPort: 2096,
	}, nil).Once()
	mockMirrors.EXPECT().DeleteMirror(mock.Anything, int64(42), true).Return(&clustersync.MirrorPostDeleteError{
		Err: errors.New("reconcile node after mirror delete: tunnel offline"),
	}).Once()

	rec := env.doReq(http.MethodDelete, "/api/v1/mirrors/42?cleanup_dns=true", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)

	var okResp OKResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &okResp))
	assert.True(t, okResp.OK)

	audits, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "mirror.delete", Limit: 5})
	require.NoError(t, err)
	require.Len(t, audits, 1)
	assert.Equal(t, "42", audits[0].TargetID)
	assert.Contains(t, audits[0].MetaJSON, "cleanup_warning")
	assert.Contains(t, audits[0].MetaJSON, "tunnel offline")

	// 2. Pre-delete failure (not found) still returns 404 and does not add a duplicate audit entry.
	mockMirrors.EXPECT().GetMirror(mock.Anything, int64(99)).Return(nil, store.ErrNotFound).Once()
	rec404 := env.doReq(http.MethodDelete, "/api/v1/mirrors/99", nil, sess)
	assert.Equal(t, http.StatusNotFound, rec404.Code)

	auditsAfter, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "mirror.delete", Limit: 5})
	require.NoError(t, err)
	require.Len(t, auditsAfter, 1)
}
