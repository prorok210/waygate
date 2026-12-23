package cluster

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/xray"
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

func TestNodeCompatHelpersAndAddressConflicts(t *testing.T) {
	t.Parallel()

	n1 := store.Node{ID: 1, Name: "edge-1", PublicIPv4: "198.51.100.1", PublicIPv6: "2001:db8::1", WGIP: "10.250.0.1", Enabled: true}
	n2 := store.Node{ID: 2, Name: "edge-2", PublicIPv4: "198.51.100.2", Enabled: true}

	replaced := n1
	replaced.Name = "edge-1-new"
	n3 := store.Node{ID: 3, Name: "edge-3", Enabled: true}
	built := BuildCandidateGraphNodes([]store.Node{n1, n2}, replaced)
	require.Len(t, built, 2)
	assert.Equal(t, "edge-1-new", built[0].Name)
	appended := BuildCandidateGraphNodes([]store.Node{n1, n2}, n3)
	require.Len(t, appended, 3)

	id1 := int64(1)
	id2 := int64(2)
	chains := []store.Chain{
		{
			Name:    "c-v4",
			Enabled: true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id2},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &id1, TransitFamily: topology.TransitFamilyIPv4},
			},
		},
	}
	assert.Empty(t, CheckNodeEnabledChainAddressConflicts(&n1, chains))
	noV4 := n1
	noV4.PublicIPv4 = ""
	assert.Contains(t, CheckNodeEnabledChainAddressConflicts(&noV4, chains), "public_ipv4")

	// Loopback-only hop 0 allowed for security_mode=none with cdn_host.
	loopEntry := store.Node{
		ID:             1,
		Name:           "cdn-entry",
		CoreType:       core.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"none","cdn_host":"cdn.example.com"}`,
	}
	entryChain := []store.Chain{{
		Name:    "c-cdn",
		Enabled: true,
		Hops:    []store.ChainHop{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id1}},
	}}
	assert.Empty(t, CheckNodeEnabledChainAddressConflicts(&loopEntry, entryChain))

	// Outgoing ipv6_prefer requires both IPv4 and IPv6.
	preferChain := []store.Chain{{
		Name:    "c-prefer",
		Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id1},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &id2, TransitFamily: topology.TransitFamilyIPv6Prefer},
		},
	}}
	noV6 := n1
	noV6.PublicIPv6 = ""
	assert.Contains(t, CheckNodeEnabledChainAddressConflicts(&noV6, preferChain), "public_ipv6")

	// wg0 conflict.
	wgChain := []store.Chain{{
		Name:    "c-wg",
		Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id2},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &id1, TransitFamily: topology.TransitFamilyWG0},
		},
	}}
	noWG := n1
	noWG.WGIP = ""
	assert.Contains(t, CheckNodeEnabledChainAddressConflicts(&noWG, wgChain), "wg_ip")

	// Dedicated mirror port collisions.
	cand := &store.Node{TransitPort: 8444}
	mirrors := []store.SubscriptionMirror{
		{Domain: "m1.example.com", Enabled: true, ListenMode: store.MirrorListenModeDedicatedPort, ListenPort: 8444},
	}
	assert.Contains(t, FindDedicatedMirrorPortCollision(cand, mirrors, nil, nil), "transit_port")

	mirrors[0].ListenPort = 443
	assert.Contains(t, FindDedicatedMirrorPortCollision(cand, mirrors, []core.ClientInboundDescriptor{{Tag: "", ListenPort: 443}}, nil), "primary")

	mirrors[0].ListenPort = 9444
	assert.Contains(t, FindDedicatedMirrorPortCollision(cand, mirrors, nil, []core.TransitInboundDescriptor{{Tag: "t-alt", ListenPort: 9444}}), "t-alt")

	mirrors[0].ListenPort = 10443
	assert.Empty(t, FindDedicatedMirrorPortCollision(cand, mirrors, nil, nil))
}

func TestNodeCompatStoreRefsAndGraphValidation(t *testing.T) {
	t.Parallel()

	st := storetest.Open(t)
	ctx := context.Background()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	node := &store.Node{
		Name:                 "xr-refs",
		AgentAddr:            "198.51.100.10:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"ci-alt","port":8445,"transport":"xhttp"}],"transit_inbounds":[{"tag":"ti-alt","port":8446,"transport":"xhttp"}]}`,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "xr.example.com",
		RealityPrivateKeyEnc: "placeholder",
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       "01ab",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	entryNode := &store.Node{
		Name:                 "xr-entry",
		AgentAddr:            "198.51.100.9:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"ci-alt","port":8445,"transport":"xhttp"}]}`,
		PublicIPv4:           "198.51.100.9",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "xr-entry.example.com",
		RealityPrivateKeyEnc: "placeholder",
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       "01ab",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, entryNode))

	transitUUID, err := GenerateUUIDv4()
	require.NoError(t, err)
	ch := &store.Chain{
		Name:             "chain-refs",
		EgressMode:       topology.ChainModeDirect,
		ClientInboundTag: "ci-alt",
		Enabled:          true,
		Hops: []store.ChainHop{
			{
				HopOrder: 0,
				Kind:     topology.ChainHopKindNode,
				NodeID:   &entryNode.ID,
			},
			{
				HopOrder:          1,
				Kind:              topology.ChainHopKindNode,
				NodeID:            &node.ID,
				TransitFamily:     topology.TransitFamilyIPv4,
				TransitInboundTag: "ti-alt",
				TransitUUID:       transitUUID,
			},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	missingTransit := *node
	missingTransit.CoreConfigJSON = `{"client_inbounds":[{"tag":"ci-alt","port":8445,"transport":"xhttp"}]}`
	reason, err := CheckNodeTransitInboundRefs(nil, &missingTransit, []store.Chain{*ch})
	require.NoError(t, err)
	assert.Contains(t, reason, "ti-alt")

	missingClient := *entryNode
	missingClient.CoreConfigJSON = `{}`
	reason, err = CheckNodeClientInboundRefs(ctx, st, nil, &missingClient, []store.Chain{*ch})
	require.NoError(t, err)
	assert.Contains(t, reason, "ci-alt")

	reason, err = CheckNodeClientInboundRefs(ctx, st, nil, entryNode, []store.Chain{*ch})
	require.NoError(t, err)
	assert.Empty(t, reason)

	// Routing profile binding blocks core_type switch.
	prof := &store.RoutingProfile{Name: "rp-1", CoreType: core.CoreTypeXray, RulesJSON: "[]", Enabled: true}
	require.NoError(t, st.CreateRoutingProfile(ctx, prof))
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, node.ID, []store.NodeRoutingProfile{{NodeID: node.ID, ProfileID: prof.ID, Priority: 1}}))
	reason, err = CheckNodeRoutingProfileCoreTypeConflict(ctx, st, core.CoreTypeXray, core.CoreTypeXray, node.ID)
	require.NoError(t, err)
	assert.Empty(t, reason)
	reason, err = CheckNodeRoutingProfileCoreTypeConflict(ctx, st, core.CoreTypeXray, core.CoreTypeSingbox, node.ID)
	require.NoError(t, err)
	assert.Contains(t, reason, "routing profile")

	// ValidateCandidateClusterGraph rejects breaking changes cleanly.
	require.NoError(t, ValidateCandidateClusterGraph(ctx, st, nil, node))
	broken := *node
	broken.PublicIPv4 = ""
	broken.PublicIPv6 = ""
	require.Error(t, ValidateCandidateClusterGraph(ctx, st, nil, &broken))
}

func TestMetricsStoreAggregationsAlertsAndMutes(t *testing.T) {
	t.Parallel()

	st := storetest.Open(t)
	ctx := context.Background()

	node := &store.Node{Name: "ms-1", AgentAddr: "198.51.100.20:9223", PublicIPv4: "198.51.100.20", Enabled: true}
	require.NoError(t, st.CreateNode(ctx, node))

	ms := NewMetricsStore(st)
	now := time.Now().UTC().Truncate(time.Minute)
	require.NoError(t, ms.InsertSamples(ctx, nil))
	require.NoError(t, ms.InsertSample(ctx, metrics.Sample{
		NodeID:        node.ID,
		Timestamp:     now.Unix(),
		CPUPct:        40,
		MemUsedBytes:  512,
		MemTotalBytes: 1024,
		NetRxBps:      100,
		NetTxBps:      200,
		XrayUp:        true,
		ActiveUsers:   4,
	}))

	agg, err := ms.QueryAggregatedSamples(ctx, node.ID, now.Unix()-60, now.Unix()+60, 60)
	require.NoError(t, err)
	require.Len(t, agg, 1)
	assert.InDelta(t, 50.0, agg[0].MemUsedPct, 1e-6)

	rule := &store.AlertRule{Name: "High CPU", Metric: metrics.MetricCPUPct, Operator: ">", Threshold: 80, DurationSec: 60, Severity: "warning", Enabled: true}
	require.NoError(t, st.CreateAlertRule(ctx, rule))
	rules, err := ms.ListAlertRules(ctx)
	require.NoError(t, err)
	foundRule := false
	for _, r := range rules {
		if r.ID == rule.ID && r.Name == "High CPU" {
			foundRule = true
		}
	}
	assert.True(t, foundRule, "expected created alert rule in ListAlertRules result")

	evID, err := ms.CreateAlertEvent(ctx, metrics.AlertEvent{
		RuleID:   rule.ID,
		NodeID:   &node.ID,
		RuleName: rule.Name,
		Severity: "warning",
		State:    metrics.AlertStateFiring,
		Value:    95,
		Message:  "cpu high",
		FiredAt:  now,
	})
	require.NoError(t, err)

	firing, err := ms.ListActiveAlertEvents(ctx)
	require.NoError(t, err)
	require.Len(t, firing, 1)
	assert.Equal(t, node.Name, firing[0].NodeName)
	assert.Equal(t, rule.Name, firing[0].RuleName)

	mute := &store.AlertMute{RuleID: &rule.ID, NodeID: &node.ID, Mode: "until_resolved", Reason: "maint"}
	require.NoError(t, st.CreateAlertMute(ctx, mute))
	mutes, err := ms.ListAlertMutes(ctx)
	require.NoError(t, err)
	require.Len(t, mutes, 1)
	require.NoError(t, ms.ClearUntilResolvedMutes(ctx, rule.ID, &node.ID))
	require.NoError(t, ms.ResolveAlertEvent(ctx, evID, now.Add(time.Minute), 10, "ok"))

	assert.Equal(t, int64(math.MaxInt64), clampUint64ToInt64(math.MaxUint64))
	assert.Equal(t, uint64(0), clampInt64ToUint64(-5))
	assert.Nil(t, cloneInt64Ptr(nil))
	assert.Nil(t, cloneTimePtr(nil))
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

func TestReloadableAgentClientFactoryReloadAndCallbacks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cli, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ca.crt"), ca.CertPEM, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "waygated.crt"), cli.CertPEM, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "waygated.key"), cli.KeyPEM, 0o600))

	f := NewReloadableAgentClientFactory(dir, 3*time.Second, nil, nil)
	f.SetRevocationChecker(func(_ context.Context, _ string) (bool, error) { return false, nil })
	f.SetOnPeerCertObserved(func(_ int64, _ string, _ time.Time) {})
	require.NoError(t, f.Reload())
	require.NotNil(t, f.MinExpiryDays(time.Now()))
	require.NoError(t, f.Reload()) // exercises reload path on initialized factory
	f.Evict("198.51.100.1:9223")
	f.Reset()
	f.Close()
}
