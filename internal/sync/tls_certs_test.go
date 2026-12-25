package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/topology"
)

type tlsCertTestACMEIssuer struct {
	mu       sync.Mutex
	calls    []certs.IssueRequest
	err      error
	notAfter time.Time
	seq      int
}

func (f *tlsCertTestACMEIssuer) Issue(ctx context.Context, req certs.IssueRequest) (*certs.IssuedCert, error) {
	f.mu.Lock()
	f.seq++
	seq := f.seq
	f.calls = append(f.calls, req)
	err := f.err
	notAfter := f.notAfter
	f.mu.Unlock()

	if req.InstallALPNChallenge != nil && req.ClearALPNChallenge != nil {
		if ierr := req.InstallALPNChallenge(ctx, req.Domain, "ALPN-CERT", "ALPN-KEY", 60); ierr != nil {
			return nil, ierr
		}
		defer func() { _ = req.ClearALPNChallenge(ctx, req.Domain) }()
	}
	if err != nil {
		return nil, err
	}
	if notAfter.IsZero() {
		notAfter = time.Now().UTC().Add(90 * 24 * time.Hour)
	}
	ca, gerr := pki.InitCA()
	if gerr != nil {
		return nil, gerr
	}
	leaf, gerr := pki.IssueNodeCert(ca, req.Domain, []netip.Addr{netip.MustParseAddr("192.0.2.10")}, []string{req.Domain})
	if gerr != nil {
		return nil, gerr
	}
	return &certs.IssuedCert{
		CertPEM:     string(leaf.CertPEM),
		KeyPEM:      append([]byte(nil), leaf.KeyPEM...),
		NotAfter:    notAfter,
		Issuer:      "Test ACME Authority",
		Fingerprint: string(bytes.Repeat([]byte{'a' + byte(seq%10)}, 64)),
	}, nil
}

type tlsSyncFakeAgent struct {
	mu          sync.Mutex
	order       []string
	tlsCertsDir string
	tlsSyncs    []proto.SyncTLSCertsRequest
	coreApplies []proto.ApplyCoreConfigRequest
	alpnCalls   []proto.MirrorACMEChallengeRequest
	tlsErr      error
}

func (a *tlsSyncFakeAgent) Health(_ context.Context) (*proto.HealthResponse, error) {
	a.mu.Lock()
	dir := a.tlsCertsDir
	a.mu.Unlock()
	return &proto.HealthResponse{CoreType: "xray", CoreRunning: true, TLSCertsDir: dir}, nil
}
func (a *tlsSyncFakeAgent) Metrics(_ context.Context) (*proto.MetricsResponse, error) {
	return &proto.MetricsResponse{}, nil
}
func (a *tlsSyncFakeAgent) GetHostInfo(_ context.Context) (*proto.HostInfoResponse, error) {
	return &proto.HostInfoResponse{}, nil
}
func (a *tlsSyncFakeAgent) ApplyConfig(_ context.Context, _ *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	return &proto.ApplyConfigResponse{Applied: true}, nil
}
func (a *tlsSyncFakeAgent) SyncUsers(_ context.Context, _ *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	return &proto.SyncUsersResponse{}, nil
}
func (a *tlsSyncFakeAgent) ProbeUpstream(_ context.Context, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{}, nil
}
func (a *tlsSyncFakeAgent) RestartXray(_ context.Context) (*proto.RestartResponse, error) {
	return &proto.RestartResponse{Restarted: true}, nil
}
func (a *tlsSyncFakeAgent) CloseIdleConnections() {}

func (a *tlsSyncFakeAgent) GetCoreConfig(_ context.Context) (*proto.GetCoreConfigResponse, error) {
	return &proto.GetCoreConfigResponse{CoreType: "xray", CoreRunning: true}, nil
}
func (a *tlsSyncFakeAgent) ApplyCoreConfig(_ context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	a.mu.Lock()
	a.order = append(a.order, "apply_core")
	a.coreApplies = append(a.coreApplies, *req)
	a.mu.Unlock()
	return &proto.ApplyCoreConfigResponse{
		Applied:     true,
		CoreType:    req.CoreType,
		CoreVersion: "25.5.1",
		ConfigHash:  req.ExpectedHash,
	}, nil
}
func (a *tlsSyncFakeAgent) ValidateCoreConfig(_ context.Context, _ *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error) {
	return &proto.ValidateCoreConfigResponse{Valid: true}, nil
}
func (a *tlsSyncFakeAgent) RestartCore(_ context.Context, _ *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error) {
	return &proto.RestartCoreResponse{Restarted: true}, nil
}
func (a *tlsSyncFakeAgent) SyncTLSCerts(_ context.Context, req *proto.SyncTLSCertsRequest) (*proto.SyncTLSCertsResponse, error) {
	a.mu.Lock()
	a.order = append(a.order, "sync_tls_certs")
	a.tlsSyncs = append(a.tlsSyncs, *req)
	err := a.tlsErr
	a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &proto.SyncTLSCertsResponse{Changed: true, CoreReloaded: !req.SkipCoreReload}, nil
}
func (a *tlsSyncFakeAgent) SyncMirrors(_ context.Context, _ *proto.SyncMirrorsRequest) (*proto.SyncMirrorsResponse, error) {
	return &proto.SyncMirrorsResponse{}, nil
}
func (a *tlsSyncFakeAgent) SetMirrorACMEChallenge(_ context.Context, req *proto.MirrorACMEChallengeRequest) (*proto.MirrorACMEChallengeResponse, error) {
	a.mu.Lock()
	a.alpnCalls = append(a.alpnCalls, *req)
	a.mu.Unlock()
	return &proto.MirrorACMEChallengeResponse{Active: req.Action == proto.ACMEChallengeActionSet, Domain: req.Domain}, nil
}

type singleFakeFactory struct {
	agent AgentClient
}

func (f singleFakeFactory) ClientForNode(_ store.Node) (AgentClient, error) {
	return f.agent, nil
}

func openSyncTLSTestStore(t *testing.T) (*store.Store, *crypto.Box) {
	t.Helper()
	s := storetest.Open(t)
	key := bytes.Repeat([]byte{0x55}, crypto.KeySize)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	return s, box
}

func TestNodeTLSCertManagerPreApplySyncRenewAndBackoff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, box := openSyncTLSTestStore(t)

	prov := &store.Provider{Name: "cf-dns", Kind: "cloudflare", Category: "dns", ConfigEnc: "v1:e30="}
	require.NoError(t, s.CreateProvider(ctx, prov))

	node := &store.Node{
		Name:                "acme-sync-node",
		ConnectionMode:      store.NodeConnectionModeDirect,
		AgentAddr:           "192.0.2.10:9223",
		PublicIPv4:          "192.0.2.10",
		PublicDomain:        "edge.example.com",
		CoreType:            "xray",
		CoreConfigJSON:      `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01"}`,
		DNSProviderID:       &prov.ID,
		DNSProviderMetaJSON: `{"zone_id":"zone-123"}`,
		DirectPort:          8443,
		TransitPort:         8444,
		Enabled:             true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	fakeAgent := &tlsSyncFakeAgent{}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	acmeIssuer := &tlsCertTestACMEIssuer{notAfter: now.Add(90 * 24 * time.Hour)}

	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:           s,
		Box:             box,
		Clients:         singleFakeFactory{agent: fakeAgent},
		Providers:       &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: &fakeMirrorDNSProvider{}}},
		ACME:            acmeIssuer,
		RenewBefore:     30 * 24 * time.Hour,
		RenewBackoffMin: 5 * time.Minute,
		RenewBackoffMax: 6 * time.Hour,
		Clock:           func() time.Time { return now },
	})
	require.NoError(t, err)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)
	syncer.SetTLSCertManager(certMgr)

	mode := "xray"
	rawCfg := []byte(`{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"edge.example.com"}`)
	res, err := syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{
		CoreType:   &mode,
		CoreConfig: (*json.RawMessage)(&rawCfg),
		Apply:      true,
	})
	require.NoError(t, err)
	assert.True(t, res.Applied)

	fakeAgent.mu.Lock()
	require.Equal(t, []string{"sync_tls_certs", "apply_core"}, fakeAgent.order)
	require.Len(t, fakeAgent.tlsSyncs, 1)
	assert.True(t, fakeAgent.tlsSyncs[0].SkipCoreReload)
	require.Len(t, fakeAgent.tlsSyncs[0].Certs, 1)
	assert.Equal(t, "edge.example.com", fakeAgent.tlsSyncs[0].Certs[0].Domain)
	fakeAgent.mu.Unlock()

	certs, err := certMgr.ListNodeCerts(ctx, node.ID)
	require.NoError(t, err)
	require.Len(t, certs, 1)
	assert.Equal(t, store.NodeTLSCertStatusValid, certs[0].Status)
	assert.NotNil(t, certs[0].NotBefore)

	// Manual RenewNodeCert pushes synced cert with SkipCoreReload=false so active core reloads.
	renewed, err := certMgr.RenewNodeCert(ctx, node.ID, certs[0].ID)
	require.NoError(t, err)
	assert.Equal(t, store.NodeTLSCertStatusValid, renewed.Status)

	fakeAgent.mu.Lock()
	require.Len(t, fakeAgent.tlsSyncs, 2)
	assert.False(t, fakeAgent.tlsSyncs[1].SkipCoreReload)
	fakeAgent.mu.Unlock()

	// Advance clock inside 30-day renewal window: status becomes expiring and RunRenewalPass renews.
	now = now.Add(65 * 24 * time.Hour)
	certsExpiring, err := certMgr.ListNodeCerts(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, store.NodeTLSCertStatusExpiring, certsExpiring[0].Status)

	acmeIssuer.mu.Lock()
	acmeIssuer.notAfter = now.Add(90 * 24 * time.Hour)
	acmeIssuer.mu.Unlock()

	certMgr.RunRenewalPass(ctx)
	certsAfterPass, err := certMgr.ListNodeCerts(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, store.NodeTLSCertStatusValid, certsAfterPass[0].Status)

	// Failing scheduled renewal applies exponential backoff and records sanitized error.
	now = now.Add(65 * 24 * time.Hour)
	acmeIssuer.mu.Lock()
	acmeIssuer.err = errors.New("dns api rate limit exceeded")
	callsBefore := len(acmeIssuer.calls)
	acmeIssuer.mu.Unlock()

	certMgr.RunRenewalPass(ctx)
	acmeIssuer.mu.Lock()
	assert.Len(t, acmeIssuer.calls, callsBefore+1)
	acmeIssuer.mu.Unlock()

	// Immediate second pass within backoff window must NOT invoke ACME again.
	certMgr.RunRenewalPass(ctx)
	acmeIssuer.mu.Lock()
	assert.Len(t, acmeIssuer.calls, callsBefore+1)
	acmeIssuer.mu.Unlock()

	certsErr, err := certMgr.ListNodeCerts(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, store.NodeTLSCertStatusError, certsErr[0].Status)
	assert.Contains(t, certsErr[0].LastError, "rate limit")
}

func TestNodeTLSCertManagerTLSALPN01AndMissingProviderError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, box := openSyncTLSTestStore(t)

	nodeALPN := &store.Node{
		Name:           "alpn-node",
		ConnectionMode: store.NodeConnectionModeDirect,
		AgentAddr:      "192.0.2.20:9223",
		PublicIPv4:     "192.0.2.20",
		PublicDomain:   "alpn.example.com",
		CoreType:       "xray",
		CoreConfigJSON: `{"primary_inbound_enabled":false,"client_inbounds":[{"tag":"ws-8443","port":8443,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"alpn.example.com"}]}`,
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, s.CreateNode(ctx, nodeALPN))

	fakeAgent := &tlsSyncFakeAgent{}
	acmeIssuer := &tlsCertTestACMEIssuer{}
	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:   s,
		Box:     box,
		Clients: singleFakeFactory{agent: fakeAgent},
		ACME:    acmeIssuer,
	})
	require.NoError(t, err)

	require.NoError(t, certMgr.EnsureAndSyncNodeCerts(ctx, *nodeALPN, true))
	fakeAgent.mu.Lock()
	require.Len(t, fakeAgent.alpnCalls, 2)
	assert.Equal(t, proto.ACMEChallengeActionSet, fakeAgent.alpnCalls[0].Action)
	assert.Equal(t, proto.ACMEChallengeActionClear, fakeAgent.alpnCalls[1].Action)
	fakeAgent.mu.Unlock()

	// Node with dns01 but nil dns_provider_id fails clearly and marks row status=error.
	nodeNoDNS := &store.Node{
		Name:           "nodns-node",
		ConnectionMode: store.NodeConnectionModeDirect,
		AgentAddr:      "192.0.2.21:9223",
		PublicIPv4:     "192.0.2.21",
		PublicDomain:   "nodns.example.com",
		CoreType:       "xray",
		CoreConfigJSON: `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01"}`,
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, s.CreateNode(ctx, nodeNoDNS))
	err = certMgr.EnsureAndSyncNodeCerts(ctx, *nodeNoDNS, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "dns_provider_id")

	certs, lerr := certMgr.ListNodeCerts(ctx, nodeNoDNS.ID)
	require.NoError(t, lerr)
	require.Len(t, certs, 1)
	assert.Equal(t, store.NodeTLSCertStatusError, certs[0].Status)
}

type fakeZoneListerDNSProvider struct {
	fakeMirrorDNSProvider
	zones []ipmgmt.DNSZone
	err   error
}

func (f *fakeZoneListerDNSProvider) ListZones(_ context.Context) ([]ipmgmt.DNSZone, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.zones, nil
}

func TestNodeTLSCertZoneOwnershipValidationAndALPNPreconditions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, box := openSyncTLSTestStore(t)

	prov := &store.Provider{Name: "cf-primary", Kind: "cloudflare", Category: "dns", ConfigEnc: "v1:e30="}
	require.NoError(t, s.CreateProvider(ctx, prov))

	node := &store.Node{
		Name:           "zone-guard-node",
		ConnectionMode: store.NodeConnectionModeDirect,
		AgentAddr:      "192.0.2.30:9223",
		PublicIPv4:     "192.0.2.30",
		PublicDomain:   "example.com",
		CoreType:       "xray",
		CoreConfigJSON: `{}`,
		DNSProviderID:  &prov.ID,
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	fakeAgent := &tlsSyncFakeAgent{}
	acmeIssuer := &tlsCertTestACMEIssuer{}
	zoneProv := &fakeZoneListerDNSProvider{
		zones: []ipmgmt.DNSZone{
			{ID: "zone-root", Name: "example.com", Status: "active"},
			{ID: "zone-edge", Name: "edge.example.com", Status: "active"},
		},
	}

	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:     s,
		Box:       box,
		Clients:   singleFakeFactory{agent: fakeAgent},
		Providers: &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: zoneProv}},
		ACME:      acmeIssuer,
	})
	require.NoError(t, err)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
	})
	require.NoError(t, err)
	syncer.SetTLSCertManager(certMgr)

	// 1. Domain outside owned zones is rejected on ValidateNodeConfig, UpdateNodeConfig, and EnsureAndSyncNodeCerts.
	outsideRaw := json.RawMessage(`{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"outside.invalid.example"}`)
	valRes, err := syncer.ValidateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &outsideRaw})
	require.NoError(t, err)
	assert.False(t, valRes.Valid)
	require.NotEmpty(t, valRes.Errors)
	assert.Contains(t, valRes.Errors[0], `does not belong to any DNS zone managed by provider "cf-primary"`)

	_, err = syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &outsideRaw})
	require.ErrorIs(t, err, ErrConfigValidation)
	assert.Contains(t, err.Error(), `does not belong to any DNS zone managed by provider "cf-primary"`)

	// Direct issuance call on unowned domain also fails closed before calling ACME.
	badNode := *node
	badNode.CoreConfigJSON = string(outsideRaw)
	err = certMgr.EnsureAndSyncNodeCerts(ctx, badNode, true)
	require.ErrorIs(t, err, ErrNodeTLSCertInvalid)
	assert.Contains(t, err.Error(), `does not belong to any DNS zone managed by provider "cf-primary"`)

	// 2. Explicit non-443 cdn_port on tls_alpn01 fails closed.
	badALPNRaw := json.RawMessage(`{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"edge.example.com","cdn_port":8443}`)
	_, err = syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &badALPNRaw})
	require.ErrorIs(t, err, ErrConfigValidation)
	assert.Contains(t, err.Error(), "requires external port 443")

	// 3. Valid apex (example.com -> zone-root) and longest-suffix subdomain (eu.edge.example.com -> zone-edge).
	validRaw := json.RawMessage(`{
		"security_mode":"tls",
		"tls_cert_source":"managed_acme",
		"tls_acme_challenge":"dns01",
		"tls_sni":"example.com",
		"client_inbounds":[
			{"tag":"eu-edge","port":9443,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"eu.edge.example.com"}
		]
	}`)
	applyRes, err := syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{
		CoreConfig: &validRaw,
		Apply:      true,
	})
	require.NoError(t, err)
	assert.True(t, applyRes.Applied)

	acmeIssuer.mu.Lock()
	zoneByDomain := make(map[string]string, len(acmeIssuer.calls))
	for _, c := range acmeIssuer.calls {
		zoneByDomain[c.Domain] = c.DNSZoneID
	}
	acmeIssuer.mu.Unlock()
	assert.Equal(t, "zone-root", zoneByDomain["example.com"])
	assert.Equal(t, "zone-edge", zoneByDomain["eu.edge.example.com"])

	// 4. Fallback zone_name check in DNSProviderMetaJSON rejects mismatch even when provider has no ZoneLister.
	noListProv := &fakeMirrorDNSProvider{}
	metaMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:     s,
		Box:       box,
		Clients:   singleFakeFactory{agent: fakeAgent},
		Providers: &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: noListProv}},
		ACME:      acmeIssuer,
	})
	require.NoError(t, err)
	metaNode := *node
	metaNode.DNSProviderMetaJSON = `{"zone_id":"z-meta","zone_name":"owned.example.com"}`
	metaNode.CoreConfigJSON = `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"other.example.com"}`
	err = metaMgr.ValidateNodeManagedTLSCerts(ctx, metaNode)
	require.ErrorIs(t, err, ErrNodeTLSCertInvalid)
	assert.Contains(t, err.Error(), `does not belong to any DNS zone managed by provider "cf-primary"`)

	// 5. Multi-zone provider allows a second owned zone even when DNSProviderMetaJSON pins zone1.
	multiZoneProv := &fakeZoneListerDNSProvider{
		zones: []ipmgmt.DNSZone{
			{ID: "zone-1", Name: "zone1.example.com"},
			{ID: "zone-2", Name: "zone2.example.com"},
		},
	}
	multiMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:     s,
		Box:       box,
		Clients:   singleFakeFactory{agent: fakeAgent},
		Providers: &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: multiZoneProv}},
		ACME:      acmeIssuer,
	})
	require.NoError(t, err)
	multiNode := *node
	multiNode.DNSProviderMetaJSON = `{"zone_id":"zone-1","zone_name":"zone1.example.com"}`
	multiNode.CoreConfigJSON = `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"sub.zone2.example.com"}`
	require.NoError(t, multiMgr.ValidateNodeManagedTLSCerts(ctx, multiNode))
}

func TestColdSyncerUsesHealthTLSCertsDirBeforeRendering(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, box := openSyncTLSTestStore(t)

	prov := &store.Provider{
		Name:      "cf-cold-tls",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: "v1:e30=",
	}
	require.NoError(t, s.CreateProvider(ctx, prov))

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encKey, err := box.EncryptString(kp.PrivateKey)
	require.NoError(t, err)

	node := &store.Node{
		Name:                 "cold-tls-node",
		ConnectionMode:       store.NodeConnectionModeReverse,
		AgentAddr:            "tunnel://cold-tls-node",
		PublicIPv4:           "192.0.2.99",
		PublicDomain:         "cold.example.com",
		DNSProviderID:        &prov.ID,
		DNSProviderMetaJSON:  `{"zone_id":"z1","zone_name":"example.com"}`,
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"cold.example.com"}`,
		ConfigMode:           core.ConfigModeManaged,
		RealityPrivateKeyEnc: encKey,
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       "01020304",
		CoverTLSPort:         18443,
		DirectPort:           8443,
		TransitPort:          8444,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.ClientTransportXHTTP,
		Enabled:              true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	require.NoError(t, s.CreateChain(ctx, &store.Chain{
		Name:       "cold-tls-chain",
		Label:      "Cold TLS",
		EntryPort:  8443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	fakeAgent := &tlsSyncFakeAgent{
		tlsCertsDir: "/var/lib/waygate-rev/tls-certs",
	}
	dnsProv := &fakeZoneListerDNSProvider{
		zones: []ipmgmt.DNSZone{{ID: "z1", Name: "example.com"}},
	}
	acmeIssuer := &tlsCertTestACMEIssuer{}

	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:     s,
		Box:       box,
		Clients:   singleFakeFactory{agent: fakeAgent},
		Providers: &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: dnsProv}},
		ACME:      acmeIssuer,
	})
	require.NoError(t, err)

	// Fresh cold ClusterSyncer with empty agentTLSCertsDirs.
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
	})
	require.NoError(t, err)
	syncer.SetTLSCertManager(certMgr)

	rawCfg := json.RawMessage(`{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"cold.example.com"}`)
	res, err := syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{
		CoreConfig: &rawCfg,
		Apply:      true,
	})
	require.NoError(t, err)
	require.True(t, res.Applied)

	fakeAgent.mu.Lock()
	require.NotEmpty(t, fakeAgent.coreApplies)
	renderedWire := fakeAgent.coreApplies[0].Config
	fakeAgent.mu.Unlock()
	assert.Contains(t, renderedWire, "/var/lib/waygate-rev/tls-certs/cold.example.com.crt")
	assert.Contains(t, renderedWire, "/var/lib/waygate-rev/tls-certs/cold.example.com.key")

	// Fresh second ClusterSyncer calling SyncNode cold also primes TLSCertsDir from Health.
	syncer2, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
	})
	require.NoError(t, err)
	syncer2.SetTLSCertManager(certMgr)
	_, err = syncer2.SyncNode(ctx, node.ID)
	require.NoError(t, err)

	fakeAgent.mu.Lock()
	require.Len(t, fakeAgent.coreApplies, 2)
	secondWire := fakeAgent.coreApplies[1].Config
	fakeAgent.mu.Unlock()
	assert.Contains(t, secondWire, "/var/lib/waygate-rev/tls-certs/cold.example.com.crt")
}

func TestTLSALPN01RejectedWhenProxyCoreOwnsPort443(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := storetest.Open(t)
	box, err := crypto.NewBox(bytes.Repeat([]byte{0x44}, crypto.KeySize))
	require.NoError(t, err)
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encKey, err := box.EncryptString(kp.PrivateKey)
	require.NoError(t, err)

	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store: s,
		Box:   box,
	})
	require.NoError(t, err)

	baseNode := func(name, coreType, cfgJSON string, exitSNIMux bool) store.Node {
		return store.Node{
			Name:                 name,
			CoreType:             coreType,
			ConfigMode:           core.ConfigModeManaged,
			CoreConfigJSON:       cfgJSON,
			ExitSNIMux:           exitSNIMux,
			PublicIPv4:           "192.0.2.43",
			PublicDomain:         name + ".example.com",
			RealityPrivateKeyEnc: encKey,
			RealityPublicKey:     kp.PublicKey,
			RealityShortID:       "01020304",
			CoverTLSPort:         18443,
			DirectPort:           8443,
			TransitPort:          8444,
			ClientTransport:      topology.ClientTransportXHTTP,
			TransitTransport:     topology.ClientTransportXHTTP,
			Enabled:              true,
		}
	}

	rejected := []struct {
		name string
		node store.Node
	}{
		{
			name: "xray primary inbound owns TCP 443",
			node: baseNode("xray-primary-443", core.CoreTypeXray,
				`{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"xray-primary-443.example.com"}`, false),
		},
		{
			name: "xray named client inbound owns TCP 443",
			node: baseNode("xray-named-443", core.CoreTypeXray,
				`{"primary_inbound_enabled":false,"client_inbounds":[{"tag":"tls-443","port":443,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"xray-named-443.example.com"}]}`, false),
		},
		{
			name: "xray exit_sni_mux owns TCP 443",
			node: baseNode("xray-sni-mux", core.CoreTypeXray,
				`{"primary_inbound_enabled":false,"client_inbounds":[{"tag":"tls-8443","port":8443,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"xray-sni-mux.example.com"}]}`, true),
		},
		{
			name: "singbox TCP 443 inbound conflicts with TLS-ALPN-01",
			node: baseNode("sb-tcp-443", core.CoreTypeSingbox,
				`{"client_inbounds":[{"tag":"anytls-443","protocol":"anytls","port":443,"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"sb-tcp-443.example.com"}]}`, false),
		},
	}

	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			err := certMgr.ValidateNodeManagedTLSCerts(ctx, tc.node)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "443")
		})
	}

	allowed := []struct {
		name string
		node store.Node
	}{
		{
			name: "xray non-443 named inbound with primary_inbound_enabled=false",
			node: baseNode("xray-8443-ok", core.CoreTypeXray,
				`{"primary_inbound_enabled":false,"client_inbounds":[{"tag":"tls-8443","port":8443,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"xray-8443-ok.example.com"}]}`, false),
		},
		{
			name: "singbox UDP 443 hysteria2 plus TCP 9443 anytls",
			node: baseNode("sb-udp-443-ok", core.CoreTypeSingbox,
				`{"client_inbounds":[{"tag":"hy2-443","protocol":"hysteria2","port":443,"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"sb-udp-443-ok.example.com"},{"tag":"anytls-9443","protocol":"anytls","port":9443,"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"sb-udp-443-ok.example.com"}]}`, false),
		},
	}

	for _, tc := range allowed {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, certMgr.ValidateNodeManagedTLSCerts(ctx, tc.node))
		})
	}
}

type blockingTLSCertACMEIssuer struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockingTLSCertACMEIssuer) Issue(ctx context.Context, req certs.IssueRequest) (*certs.IssuedCert, error) {
	b.once.Do(func() { close(b.entered) })
	select {
	case <-b.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ca, err := pki.InitCA()
	if err != nil {
		return nil, err
	}
	leaf, err := pki.IssueNodeCert(ca, req.Domain, []netip.Addr{netip.MustParseAddr("192.0.2.88")}, []string{req.Domain})
	if err != nil {
		return nil, err
	}
	return &certs.IssuedCert{
		CertPEM:     string(leaf.CertPEM),
		KeyPEM:      append([]byte(nil), leaf.KeyPEM...),
		NotAfter:    time.Now().UTC().Add(90 * 24 * time.Hour),
		Issuer:      "Test ACME",
		Fingerprint: string(bytes.Repeat([]byte{'b'}, 64)),
	}, nil
}

func TestACMEIssuanceRunsOutsideSyncMuAndSurvivesShortAgentTimeout(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := storetest.Open(t)
	box, err := crypto.NewBox(bytes.Repeat([]byte{0x55}, crypto.KeySize))
	require.NoError(t, err)
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encKey, err := box.EncryptString(kp.PrivateKey)
	require.NoError(t, err)

	prov := &store.Provider{Name: "cf-nonblock", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "v1:dummy"}
	require.NoError(t, s.CreateProvider(ctx, prov))

	node := &store.Node{
		Name:                 "acme-unlock-node",
		AgentAddr:            "127.0.0.1:19841",
		PublicIPv4:           "192.0.2.88",
		PublicDomain:         "unlock.example.com",
		DNSProviderID:        &prov.ID,
		DNSProviderMetaJSON:  `{"zone_id":"z1","zone_name":"example.com"}`,
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{}`,
		ConfigMode:           core.ConfigModeManaged,
		RealityPrivateKeyEnc: encKey,
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       "01020304",
		CoverTLSPort:         18443,
		DirectPort:           8443,
		TransitPort:          8444,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.ClientTransportXHTTP,
		Enabled:              true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	fakeAgent := &tlsSyncFakeAgent{tlsCertsDir: "/var/lib/waygate-agent/tls-certs"}
	dnsProv := &fakeZoneListerDNSProvider{zones: []ipmgmt.DNSZone{{ID: "z1", Name: "example.com"}}}
	blockingIssuer := &blockingTLSCertACMEIssuer{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}

	var updatedNodeID atomic.Int64
	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:            s,
		Box:              box,
		Clients:          singleFakeFactory{agent: fakeAgent},
		Providers:        &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: dnsProv}},
		ACME:             blockingIssuer,
		ACMEIssueTimeout: 5 * time.Second,
		OnCertsUpdated: func(nodeID int64) {
			updatedNodeID.Store(nodeID)
		},
	})
	require.NoError(t, err)

	// Configure a short AgentTimeout (150ms) to prove ACME issuance does NOT inherit it.
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
		AgentTimeout:  150 * time.Millisecond,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)
	syncer.SetTLSCertManager(certMgr)

	rawCfg := json.RawMessage(`{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"unlock.example.com"}`)
	type updateOut struct {
		res *NodeConfigApplyResult
		err error
	}
	done := make(chan updateOut, 1)
	go func() {
		res, uerr := syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{
			CoreConfig: &rawCfg,
			Apply:      true,
		})
		done <- updateOut{res: res, err: uerr}
	}()

	select {
	case <-blockingIssuer.entered:
	case <-time.After(3 * time.Second):
		require.FailNow(t, "timed out waiting for ACME issuance to start")
	}

	// While ACME issuance is in-flight, the per-node lock must NOT be held and PendingChanges must not block.
	unlockNode, locked := syncer.tryLockNode(node.ID)
	require.True(t, locked, "per-node lock must not be held during ACME certificate issuance")
	unlockNode()

	pCtx, pCancel := context.WithTimeout(ctx, 1*time.Second)
	_, perr := syncer.PendingChanges(pCtx)
	pCancel()
	require.NoError(t, perr)

	// Hold ACME longer than AgentTimeout (150ms) to prove ACME is not killed by agentTimeout.
	time.Sleep(220 * time.Millisecond)
	close(blockingIssuer.release)

	out := <-done
	require.NoError(t, out.err, "ACME issuance must survive longer than AgentTimeout")
	require.NotNil(t, out.res)
	assert.True(t, out.res.Applied)
	assert.Equal(t, node.ID, updatedNodeID.Load(), "OnCertsUpdated must fire with node ID")
}

func TestUpdateNodeConfigDisableDuringACMEAbortsFailClosed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := storetest.Open(t)
	box, err := crypto.NewBox(bytes.Repeat([]byte{0x66}, crypto.KeySize))
	require.NoError(t, err)
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encKey, err := box.EncryptString(kp.PrivateKey)
	require.NoError(t, err)

	prov := &store.Provider{Name: "cf-disable-race", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "v1:dummy"}
	require.NoError(t, s.CreateProvider(ctx, prov))

	node := &store.Node{
		Name:                 "acme-disable-race",
		AgentAddr:            "127.0.0.1:19842",
		PublicIPv4:           "192.0.2.89",
		PublicDomain:         "disable-race.example.com",
		DNSProviderID:        &prov.ID,
		DNSProviderMetaJSON:  `{"zone_id":"z1","zone_name":"example.com"}`,
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{}`,
		ConfigMode:           core.ConfigModeManaged,
		RealityPrivateKeyEnc: encKey,
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       "01020304",
		CoverTLSPort:         18443,
		DirectPort:           8443,
		TransitPort:          8444,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.ClientTransportXHTTP,
		Enabled:              true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	fakeAgent := &tlsSyncFakeAgent{tlsCertsDir: "/var/lib/waygate-agent/tls-certs"}
	dnsProv := &fakeZoneListerDNSProvider{zones: []ipmgmt.DNSZone{{ID: "z1", Name: "example.com"}}}
	blockingIssuer := &blockingTLSCertACMEIssuer{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}

	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:     s,
		Box:       box,
		Clients:   singleFakeFactory{agent: fakeAgent},
		Providers: &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: dnsProv}},
		ACME:      blockingIssuer,
	})
	require.NoError(t, err)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)
	syncer.SetTLSCertManager(certMgr)

	rawCfg := json.RawMessage(`{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"disable-race.example.com"}`)
	type updateOut struct {
		res *NodeConfigApplyResult
		err error
	}
	done := make(chan updateOut, 1)
	go func() {
		res, uerr := syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{
			CoreConfig: &rawCfg,
			Apply:      true,
		})
		done <- updateOut{res: res, err: uerr}
	}()

	select {
	case <-blockingIssuer.entered:
	case <-time.After(3 * time.Second):
		require.FailNow(t, "timed out waiting for ACME issuance")
	}

	// Simulate another admin disabling the node while ACME issuance is in flight.
	cur, err := s.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	cur.Enabled = false
	require.NoError(t, s.UpdateNode(ctx, cur))

	close(blockingIssuer.release)

	out := <-done
	require.NoError(t, out.err)
	require.NotNil(t, out.res)
	assert.False(t, out.res.Applied)
	assert.Equal(t, ErrNodeDisabled.Error(), out.res.ApplyError)
	require.NotNil(t, out.res.Node)
	assert.False(t, out.res.Node.Enabled, "result.Node must reflect fresh reloaded disabled state")

	fakeAgent.mu.Lock()
	assert.Empty(t, fakeAgent.coreApplies, "must never push config to a node disabled during ACME issuance")
	fakeAgent.mu.Unlock()
}
