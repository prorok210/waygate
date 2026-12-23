package cluster

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/topology"
)

type stubProber struct{}

func (stubProber) Probe(_ context.Context, target ipmgmt.ProbeTarget) ipmgmt.CheckResult {
	return ipmgmt.CheckResult{
		NodeID:    target.NodeID,
		IP:        target.IP,
		Family:    target.Family,
		Port:      target.Port,
		OK:        true,
		RTTMs:     12,
		Detail:    "ok",
		CheckedAt: time.Now().UTC().Truncate(time.Second),
	}
}

type stubCheckStore struct {
	st *store.Store
}

func (s stubCheckStore) RecordIPCheck(ctx context.Context, res ipmgmt.CheckResult) error {
	row := &store.IPCheck{
		NodeID:    res.NodeID,
		IP:        res.IP,
		Family:    res.Family,
		Port:      res.Port,
		OK:        res.OK,
		RTTMs:     res.RTTMs,
		Detail:    res.Detail,
		CheckedAt: res.CheckedAt,
	}
	return s.st.InsertIPCheck(ctx, row)
}

type stubProvider struct {
	kind   string
	canDNS bool
}

func (p stubProvider) Kind() string                             { return p.kind }
func (p stubProvider) ValidateConfig(_ map[string]string) error { return nil }
func (p stubProvider) Capabilities() ipmgmt.Capabilities {
	return ipmgmt.Capabilities{CanManageDNS: p.canDNS}
}

type stubDNSProvider struct {
	stubProvider
	updateFn func(ctx context.Context, req ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error)
}

func (p stubDNSProvider) UpdateRecords(ctx context.Context, req ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error) {
	return p.updateFn(ctx, req)
}

type stubProviderResolver struct {
	resolveFn func(ctx context.Context, id int64) (ipmgmt.Provider, error)
}

func (r stubProviderResolver) ResolveProviderByID(ctx context.Context, id int64) (ipmgmt.Provider, error) {
	return r.resolveFn(ctx, id)
}

func TestIPServiceChecksAndDNSSync(t *testing.T) {
	t.Parallel()

	st := storetest.Open(t)
	ctx := context.Background()
	box, err := crypto.NewBox(make([]byte, crypto.KeySize))
	require.NoError(t, err)

	noneNode := ToMonitoredNodeWithCluster(store.Node{ID: 1, Name: "n-none", CoreType: core.CoreTypeNone, PublicIPv4: "198.51.100.1"}, nil, nil, true)
	assert.Equal(t, core.CoreTypeNone, noneNode.CoreType)
	assert.True(t, noneNode.Enabled)

	assert.True(t, isSensitiveConfigKey("api_token"))
	assert.False(t, isSensitiveConfigKey("auth_scheme"))
	assert.Equal(t, "err [REDACTED]", sanitizeProviderMessage(errors.New("err secret123"), "secret123"))
	assert.Empty(t, sanitizeProviderMessage(nil))
	assert.Equal(t, "b", firstNonEmptyString("", "  ", "b", "c"))

	_, _, err = resolveNodeDNSSyncIPs(&store.Node{PublicIPv6: "2001:db8::1", PublishIPv6: false})
	require.Error(t, err)
	_, _, err = resolveNodeDNSSyncIPs(&store.Node{})
	require.Error(t, err)

	var nilSvc *IPService
	_, err = nilSvc.SyncNodeDNS(ctx, "admin", 1)
	require.ErrorIs(t, err, ipmgmt.ErrInvalidConfig)

	prov := &store.Provider{Name: "cf-1", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "enc"}
	require.NoError(t, st.CreateProvider(ctx, prov))
	encCfg, err := box.EncryptStringV2(`{"api_token":"super-secret-token"}`, store.AADProviderConfig(prov.ID))
	require.NoError(t, err)
	prov.ConfigEnc = encCfg
	require.NoError(t, st.UpdateProvider(ctx, prov))

	node := &store.Node{
		Name:             "dns-1",
		AgentAddr:        "198.51.100.30:9223",
		PublicIPv4:       "198.51.100.30",
		PublicIPv6:       "2001:db8::30",
		PublishIPv6:      true,
		PublicDomain:     "dns1.example.com",
		RealitySNI:       "dns1.example.com",
		RealityPublicKey: "pub-key",
		DNSProviderID:    &prov.ID,
		Enabled:          true,
	}
	require.NoError(t, st.CreateNode(ctx, node))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "dns-chain",
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &node.ID}},
	}))

	mon, err := ipmgmt.NewMonitor(ipmgmt.MonitorConfig{Prober: stubProber{}, Store: stubCheckStore{st: st}})
	require.NoError(t, err)
	audit := auth.NewAuditLogger(st, nil)

	svc := &IPService{
		Store:   st,
		Box:     box,
		Monitor: mon,
		Audit:   audit,
		Providers: stubProviderResolver{resolveFn: func(_ context.Context, _ int64) (ipmgmt.Provider, error) {
			return stubDNSProvider{
				stubProvider: stubProvider{kind: ipmgmt.ProviderKindCloudflare, canDNS: true},
				updateFn: func(_ context.Context, req ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error) {
					require.Len(t, req.Records, 2)
					assert.Equal(t, "A", req.Records[0].Type)
					assert.Equal(t, "198.51.100.30", req.Records[0].Content)
					require.NotNil(t, req.Records[0].Proxied)
					assert.False(t, *req.Records[0].Proxied)
					assert.Equal(t, "AAAA", req.Records[1].Type)
					assert.Equal(t, "2001:db8::30", req.Records[1].Content)
					return []ipmgmt.DNSRecordChange{{
						Type:       req.Records[0].Type,
						Name:       req.Records[0].Name,
						ZoneID:     "zone-1",
						RecordID:   "rec-1",
						NewContent: req.Records[0].Content,
						NewTTL:     120,
					}}, nil
				},
			}, nil
		}},
	}

	_, err = svc.SyncNodeDNS(ctx, "admin", 0)
	require.ErrorIs(t, err, ipmgmt.ErrInvalidConfig)

	checks, err := svc.RunChecks(ctx, node.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, checks)
	assert.Positive(t, checks[0].ID)

	allChecks, err := svc.RunChecks(ctx, 0)
	require.NoError(t, err)
	assert.NotEmpty(t, allChecks)

	resp, err := svc.SyncNodeDNS(ctx, "admin", node.ID)
	require.NoError(t, err)
	assert.True(t, resp.OK)
	assert.Equal(t, "zone-1", resp.ZoneID)
	require.Len(t, resp.Changes, 1)

	// Concurrent lock conflict.
	release, err := svc.acquireNodeOp(node.ID)
	require.NoError(t, err)
	_, err = svc.SyncNodeDNS(ctx, "admin", node.ID)
	require.ErrorIs(t, err, store.ErrConflict)
	release()

	// Unsupported provider capability fails closed.
	svc.Providers = stubProviderResolver{resolveFn: func(_ context.Context, _ int64) (ipmgmt.Provider, error) {
		return stubProvider{kind: "noop", canDNS: false}, nil
	}}
	_, err = svc.SyncNodeDNS(ctx, "admin", node.ID)
	require.ErrorIs(t, err, ipmgmt.ErrUnsupported)

	// Partial/update failure triggers audit with secret redaction.
	svc.Providers = stubProviderResolver{resolveFn: func(_ context.Context, _ int64) (ipmgmt.Provider, error) {
		return stubDNSProvider{
			stubProvider: stubProvider{kind: ipmgmt.ProviderKindCloudflare, canDNS: true},
			updateFn: func(_ context.Context, _ ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error) {
				return nil, errors.New("api failed with super-secret-token")
			},
		}, nil
	}}
	_, err = svc.SyncNodeDNS(ctx, "admin", node.ID)
	require.Error(t, err)
	entries, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "node.dns.sync.failed", Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	assert.NotContains(t, entries[0].MetaJSON, "super-secret-token")
	assert.Contains(t, entries[0].MetaJSON, "[REDACTED]")

	// Missing DNS provider on node.
	unbound := &store.Node{Name: "unbound", AgentAddr: "198.51.100.31:9223", PublicIPv4: "198.51.100.31", Enabled: true}
	require.NoError(t, st.CreateNode(ctx, unbound))
	_, err = svc.SyncNodeDNS(ctx, "admin", unbound.ID)
	require.ErrorIs(t, err, ipmgmt.ErrInvalidConfig)
}
