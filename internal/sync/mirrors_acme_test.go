package sync

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

type fakeMirrorDNSProvider struct {
	mu          sync.Mutex
	kind        string
	canTXT      bool
	updateErr   error
	onUpdate    func(ctx context.Context, req ipmgmt.DNSUpdateRequest) error
	records     map[string]ipmgmt.DNSRecord
	txtRecords  map[string]string
	updateCalls []ipmgmt.DNSUpdateRequest
}

func (f *fakeMirrorDNSProvider) Kind() string                             { return f.kind }
func (f *fakeMirrorDNSProvider) ValidateConfig(_ map[string]string) error { return nil }
func (f *fakeMirrorDNSProvider) Capabilities() ipmgmt.Capabilities {
	return ipmgmt.Capabilities{
		CanManageDNS: true,
		CanManageTXT: f.canTXT,
	}
}

func (f *fakeMirrorDNSProvider) UpdateRecords(ctx context.Context, req ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error) {
	f.mu.Lock()
	if f.records == nil {
		f.records = make(map[string]ipmgmt.DNSRecord)
	}
	f.updateCalls = append(f.updateCalls, req)
	hook := f.onUpdate
	uerr := f.updateErr
	f.mu.Unlock()
	if hook != nil {
		if err := hook(ctx, req); err != nil {
			return nil, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if uerr != nil {
		return nil, uerr
	}
	changes := make([]ipmgmt.DNSRecordChange, 0, len(req.Records))
	for _, r := range req.Records {
		key := r.Type + "|" + r.Name
		if r.Delete {
			delete(f.records, key)
			changes = append(changes, ipmgmt.DNSRecordChange{RecordID: "del-" + key, Type: r.Type, Name: r.Name, Deleted: true})
			continue
		}
		f.records[key] = r
		prox := false
		if r.Proxied != nil {
			prox = *r.Proxied
		}
		changes = append(changes, ipmgmt.DNSRecordChange{
			RecordID:   "rec-" + key,
			Type:       r.Type,
			Name:       r.Name,
			Created:    true,
			NewContent: r.Content,
			NewProxied: prox,
		})
	}
	return changes, nil
}

func (f *fakeMirrorDNSProvider) UpsertTXTRecord(_ context.Context, req ipmgmt.TXTUpsertRequest) (ipmgmt.TXTRecordChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.txtRecords == nil {
		f.txtRecords = make(map[string]string)
	}
	f.txtRecords[req.Name] = req.Content
	return ipmgmt.TXTRecordChange{ZoneID: "z-1", RecordID: "txt-1", Name: req.Name, Content: req.Content, TTL: 120, Created: true}, nil
}

func (f *fakeMirrorDNSProvider) DeleteTXTRecord(_ context.Context, req ipmgmt.TXTDeleteRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.txtRecords, req.Name)
	return nil
}

type fakeMirrorProviderResolver struct {
	byID map[int64]ipmgmt.DNSProvider
}

func (r *fakeMirrorProviderResolver) ResolveDNSProvider(_ context.Context, id int64) (ipmgmt.DNSProvider, error) {
	p, ok := r.byID[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return p, nil
}

type fakeACMEIssuer struct {
	mu       sync.Mutex
	calls    int
	lastReq  certs.IssueRequest
	onIssue  func(ctx context.Context, req certs.IssueRequest) error
	err      error
	clockFn  func() time.Time
	validFor time.Duration
	t        *testing.T
}

func (f *fakeACMEIssuer) Issue(ctx context.Context, req certs.IssueRequest) (*certs.IssuedCert, error) {
	f.mu.Lock()
	f.calls++
	f.lastReq = req
	onIssue := f.onIssue
	err := f.err
	validFor := f.validFor
	f.mu.Unlock()

	if onIssue != nil {
		if hookErr := onIssue(ctx, req); hookErr != nil {
			return nil, hookErr
		}
	}
	if err != nil {
		return nil, err
	}
	now := f.clockFn().UTC()
	notAfter := now.Add(validFor)
	certPEM, keyPEM, _, _ := generateSyncTestCertPEM(f.t, req.Domain, now.Add(-time.Hour), notAfter)

	switch req.Mode {
	case certs.ModeDNS01:
		_, uerr := req.DNSProvider.UpsertTXTRecord(ctx, ipmgmt.TXTUpsertRequest{
			Name:    "_acme-challenge." + req.Domain,
			Content: "digest-mock",
		})
		if uerr != nil {
			return nil, uerr
		}
		_ = req.DNSProvider.DeleteTXTRecord(ctx, ipmgmt.TXTDeleteRequest{
			Name:    "_acme-challenge." + req.Domain,
			Content: "digest-mock",
		})
	case certs.ModeTLSALPN01:
		if ierr := req.InstallALPNChallenge(ctx, req.Domain, certPEM, keyPEM, 300); ierr != nil {
			return nil, ierr
		}
		_ = req.ClearALPNChallenge(ctx, req.Domain)
	}

	sum := sha256.Sum256([]byte(certPEM))
	return &certs.IssuedCert{
		CertPEM:     certPEM,
		KeyPEM:      []byte(keyPEM),
		NotAfter:    notAfter,
		Issuer:      "Mock Let's Encrypt CA",
		Fingerprint: hex.EncodeToString(sum[:]),
		AccountURL:  "https://acme.example.com/acct/1",
	}, nil
}

func TestMirrorManager_ACMEDNS01ALPN01AutoDNSAndRenewalBackoff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-acme-1", store.NodeConnectionModeReverse)

	cfProvRow := &store.Provider{Name: "cf-dns", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "v1:cipher"}
	require.NoError(t, st.CreateProvider(ctx, cfProvRow))
	noTxtRow := &store.Provider{Name: "basic-dns", Kind: "custom-dns", Category: "dns", ConfigEnc: "v1:cipher"}
	require.NoError(t, st.CreateProvider(ctx, noTxtRow))

	cfDNS := &fakeMirrorDNSProvider{kind: ipmgmt.ProviderKindCloudflare, canTXT: true}
	noTxtDNS := &fakeMirrorDNSProvider{kind: "custom-dns", canTXT: false}
	resolver := &fakeMirrorProviderResolver{
		byID: map[int64]ipmgmt.DNSProvider{
			cfProvRow.ID: cfDNS,
			noTxtRow.ID:  noTxtDNS,
		},
	}

	nowMu := sync.Mutex{}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}

	fakeACME := &fakeACMEIssuer{t: t, clockFn: clock, validFor: 90 * 24 * time.Hour}
	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	factory := &mirrorTestClientFactory{byNode: map[int64]AgentClient{revNode.ID: fakeCli}, offline: map[int64]bool{}}

	var probeSrvAddr string
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		Providers:        resolver,
		ACME:             fakeACME,
		HasTunnelSession: func(int64) bool { return true },
		Clock:            clock,
		SystemRoots:      nil,
		RenewBefore:      30 * 24 * time.Hour,
		RenewBackoffMin:  5 * time.Minute,
		RenewBackoffMax:  1 * time.Hour,
		ProbeDialFn: func(dCtx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(dCtx, network, probeSrvAddr)
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	// Point probe dialer at a live healthy server presenting wildcard/mirror cert on demand?
	// Reuse initial cert-agnostic check via SSRF disabled/pinned fallback: start health server with wildcard SAN or skip status active check here;
	// verify provisioning/cert + agent sync directly!
	_, _, healthPair, healthPool := generateSyncTestCertPEM(t, "dns01.example.com", now.Add(-time.Hour), now.Add(90*24*time.Hour))
	probeSrvAddr = startFakeMirrorHealthServer(t, healthPair, func() int { return http.StatusOK })
	mgr.systemRoots = healthPool

	// Validation: acme_alpn01 on non-443 port rejected; acme_dns01 without TXT provider rejected.
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     revNode.ID,
		Domain:     "badport.example.com",
		ListenPort: 2096,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.ErrorIs(t, err, ErrMirrorInvalid)

	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        revNode.ID,
		Domain:        "notxt.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &noTxtRow.ID,
	})
	require.ErrorIs(t, err, ErrMirrorInvalid)

	// 1. Create acme_dns01 mirror on non-443 port (:2096) with auto_dns=true & dns_proxied=true.
	dnsMir, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        revNode.ID,
		Domain:        "dns01.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		ACMEProvider:  certs.ProviderLetsEncrypt,
		ACMEEmail:     "ops@example.com",
		DNSProviderID: &cfProvRow.ID,
		AutoDNS:       true,
		DNSProxied:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, dnsMir.Status)
	assert.Equal(t, store.MirrorTLSModeACMEDNS01, dnsMir.TLSMode)
	assert.Equal(t, ipmgmt.ProviderKindCloudflare, dnsMir.ACMEDNSProvider)
	assert.True(t, dnsMir.AutoDNS)
	assert.True(t, dnsMir.DNSProxied)

	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, dnsMir.ID)
		if gerr != nil || cur.Status != store.MirrorStatusActive || cur.ACMELastRenewAt == nil {
			return false
		}
		dnsMir = cur
		return true
	}, 3*time.Second, 15*time.Millisecond)
	assert.Contains(t, dnsMir.CertPEM, "BEGIN CERTIFICATE")
	assert.NotEmpty(t, dnsMir.KeyPEMEnc)
	require.NotNil(t, dnsMir.ACMELastRenewAt)
	assert.Empty(t, dnsMir.ACMELastError)

	// Verify auto_dns created A record pointing to revNode.PublicIPv4 with proxied=true, and TXT was cleaned up.
	cfDNS.mu.Lock()
	recA, okA := cfDNS.records["A|dns01.example.com"]
	assert.True(t, okA)
	assert.Equal(t, revNode.PublicIPv4, recA.Content)
	require.NotNil(t, recA.Proxied)
	assert.True(t, *recA.Proxied)
	assert.Empty(t, cfDNS.txtRecords)
	cfDNS.mu.Unlock()

	// 2. Create acme_alpn01 mirror on :443 on a core_type=none node without DNS provider.
	noneNode := createMirrorTestNode(t, st, "rev-acme-none", store.NodeConnectionModeReverse)
	noneNode.CoreType = core.CoreTypeNone
	noneNode.CoreConfigJSON = "{}"
	require.NoError(t, st.UpdateNode(ctx, noneNode))
	factory.byNode[noneNode.ID] = fakeCli

	alpnMir, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:       noneNode.ID,
		Domain:       "alpn01.example.com",
		ListenPort:   443,
		TLSMode:      store.MirrorTLSModeACMEALPN01,
		ACMEProvider: certs.ProviderLetsEncryptStaging,
		ACMEEmail:    "ops@example.com",
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, alpnMir.Status)
	assert.Equal(t, store.MirrorTLSModeACMEALPN01, alpnMir.TLSMode)

	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, alpnMir.ID)
		if gerr != nil || cur.CertPEM == "" {
			return false
		}
		alpnMir = cur
		return !mgr.isProvisioningInFlight(alpnMir.ID)
	}, 3*time.Second, 15*time.Millisecond)
	assert.Contains(t, alpnMir.CertPEM, "BEGIN CERTIFICATE")

	fakeCli.syncMu.Lock()
	require.Len(t, fakeCli.challengeCalls, 2)
	assert.Equal(t, proto.ACMEChallengeActionSet, fakeCli.challengeCalls[0].Action)
	assert.Equal(t, "alpn01.example.com", fakeCli.challengeCalls[0].Domain)
	assert.Equal(t, proto.ACMEChallengeActionClear, fakeCli.challengeCalls[1].Action)
	fakeCli.syncMu.Unlock()

	// 3. Manual RenewMirror re-issues cert and increments ACME call count.
	fakeACME.mu.Lock()
	callsBefore := fakeACME.calls
	fakeACME.mu.Unlock()
	renewed, err := mgr.RenewMirror(ctx, dnsMir.ID)
	require.NoError(t, err)
	fakeACME.mu.Lock()
	assert.Greater(t, fakeACME.calls, callsBefore)
	fakeACME.mu.Unlock()
	assert.Empty(t, renewed.ACMELastError)

	// 4. Scheduled 30-day renewal + exponential backoff on transient error.
	// Advance clock by 65 days (90 - 65 = 25 days left <= 30d window).
	nowMu.Lock()
	now = now.Add(65 * 24 * time.Hour)
	nowMu.Unlock()

	fakeACME.mu.Lock()
	fakeACME.err = errors.New("rate limit 429 temporary error")
	fakeACME.mu.Unlock()

	mgr.runRenewalPass(ctx)
	failedMir, err := mgr.GetMirror(ctx, dnsMir.ID)
	require.NoError(t, err)
	assert.Contains(t, failedMir.ACMELastError, "rate limit 429")
	assert.Contains(t, failedMir.CertPEM, "BEGIN CERTIFICATE", "existing valid cert must be preserved on transient renewal error")

	// Immediate second pass within backoff window must skip.
	fakeACME.mu.Lock()
	fakeACME.err = nil
	callsDuringBackoff := fakeACME.calls
	fakeACME.mu.Unlock()
	mgr.runRenewalPass(ctx)
	assert.Equal(t, callsDuringBackoff, fakeACME.calls, "mirror inside backoff window should be skipped")

	// Advance past 5m backoff and run renewal pass -> recovers cleanly.
	nowMu.Lock()
	now = now.Add(6 * time.Minute)
	nowMu.Unlock()
	mgr.runRenewalPass(ctx)
	assert.Greater(t, fakeACME.calls, callsDuringBackoff)
	recovered, err := mgr.GetMirror(ctx, dnsMir.ID)
	require.NoError(t, err)
	assert.Empty(t, recovered.ACMELastError)

	// 5. DeleteMirror with cleanupDNS=true deletes auto_dns A record.
	require.NoError(t, mgr.DeleteMirror(ctx, dnsMir.ID, true))
	cfDNS.mu.Lock()
	_, stillExists := cfDNS.records["A|dns01.example.com"]
	assert.False(t, stillExists, "auto_dns A record must be removed when cleanupDNS=true")
	cfDNS.mu.Unlock()

	// Delete alpn01 without cleanupDNS leaves any unrelated DNS untouched.
	require.NoError(t, mgr.DeleteMirror(ctx, alpnMir.ID, false))
}

func TestMirrorMultiZonePropagationPreflightAndCloudflareProxyOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-multizone-1", store.NodeConnectionModeReverse)
	revNode.CoreType = core.CoreTypeNone
	require.NoError(t, st.UpdateNode(ctx, revNode))

	cfProv := &store.Provider{Name: "cf-multi", Kind: "cloudflare", Category: "dns", ConfigEnc: "enc"}
	require.NoError(t, st.CreateProvider(ctx, cfProv))
	otherProv := &store.Provider{Name: "pdns-ext", Kind: "powerdns", Category: "dns", ConfigEnc: "enc"}
	require.NoError(t, st.CreateProvider(ctx, otherProv))

	cfDNS := &fakeMirrorDNSProvider{kind: "cloudflare", canTXT: true}
	otherDNS := &fakeMirrorDNSProvider{kind: "powerdns", canTXT: true}
	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	clock := func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }
	fakeACME := &fakeACMEIssuer{t: t, clockFn: clock, validFor: 90 * 24 * time.Hour}
	factory := &mirrorTestClientFactory{byNode: map[int64]AgentClient{revNode.ID: fakeCli}, offline: map[int64]bool{}}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		Providers:        &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{cfProv.ID: cfDNS, otherProv.ID: otherDNS}},
		ACME:             fakeACME,
		HasTunnelSession: func(int64) bool { return true },
		Clock:            clock,
		ResolveIPs: func(context.Context, string) ([]netip.Addr, error) {
			return nil, errors.New("no such host")
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	// 1. Mismatched domain vs dns_zone_name rejected fail-closed.
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        revNode.ID,
		Domain:        "amber-brook.other.example.net",
		ListenMode:    store.MirrorListenModeDedicatedPort,
		ListenPort:    443,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &cfProv.ID,
		DNSZoneID:     "zone-edge-2",
		DNSZoneName:   "edge.example.com",
		AutoDNS:       true,
	})
	require.ErrorIs(t, err, ErrMirrorInvalid)

	// 2. AutoDNS=true suppresses false "DNS lookup did not resolve yet" warning in preflight.
	pfCreate, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:        revNode.ID,
		Domain:        "amber-brook.edge.example.com",
		ListenMode:    store.MirrorListenModeDedicatedPort,
		ListenPort:    443,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &cfProv.ID,
		DNSZoneID:     "zone-edge-2",
		DNSZoneName:   "edge.example.com",
		AutoDNS:       true,
	})
	require.NoError(t, err)
	assert.True(t, pfCreate.OK)
	assert.Empty(t, pfCreate.Warnings)
	assert.Empty(t, pfCreate.Errors)

	// 3. Create mirror in zone-edge-2 -> forwards ZoneID to ACME DNS-01 and Auto-DNS asynchronously.
	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        revNode.ID,
		Domain:        "amber-brook.edge.example.com",
		ListenMode:    store.MirrorListenModeDedicatedPort,
		ListenPort:    443,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &cfProv.ID,
		DNSZoneID:     "zone-edge-2",
		DNSZoneName:   "edge.example.com",
		AutoDNS:       true,
		DNSProxied:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)
	assert.Equal(t, "zone-edge-2", created.DNSZoneID)
	assert.Equal(t, "edge.example.com", created.DNSZoneName)
	assert.True(t, created.DNSProxied)

	require.Eventually(t, func() bool {
		fakeACME.mu.Lock()
		z := fakeACME.lastReq.DNSZoneID
		fakeACME.mu.Unlock()
		cfDNS.mu.Lock()
		nCalls := len(cfDNS.updateCalls)
		cfDNS.mu.Unlock()
		return z == "zone-edge-2" && nCalls > 0 && !mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)

	fakeACME.mu.Lock()
	assert.Equal(t, "zone-edge-2", fakeACME.lastReq.DNSZoneID)
	fakeACME.mu.Unlock()

	cfDNS.mu.Lock()
	require.NotEmpty(t, cfDNS.updateCalls)
	assert.Equal(t, "zone-edge-2", cfDNS.updateCalls[0].ZoneID)
	cfDNS.mu.Unlock()

	// 4. Preflight with ExcludeMirrorID skips self-conflict when editing the same mirror.
	pfEditSelf, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:          revNode.ID,
		Domain:          "amber-brook.edge.example.com",
		ListenMode:      store.MirrorListenModeDedicatedPort,
		ListenPort:      443,
		TLSMode:         store.MirrorTLSModeACMEDNS01,
		ExcludeMirrorID: created.ID,
		DNSProviderID:   &cfProv.ID,
		DNSZoneID:       "zone-edge-2",
		DNSZoneName:     "edge.example.com",
		AutoDNS:         true,
	})
	require.NoError(t, err)
	assert.True(t, pfEditSelf.OK)
	assert.False(t, pfEditSelf.PortConflict)

	// 5. Non-Cloudflare provider forces dns_proxied=false even when requested true.
	nonCfMir, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        revNode.ID,
		Domain:        "pine-cove.alt.example.com",
		ListenMode:    store.MirrorListenModeDedicatedPort,
		ListenPort:    443,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &otherProv.ID,
		DNSZoneID:     "pdns-zone-7",
		DNSZoneName:   "alt.example.com",
		AutoDNS:       true,
		DNSProxied:    true,
	})
	require.NoError(t, err)
	assert.False(t, nonCfMir.DNSProxied, "dns_proxied must be disabled for non-Cloudflare providers")

	// 6. Delete with cleanupDNS forwards ZoneID to DeleteRecords.
	require.NoError(t, mgr.DeleteMirror(ctx, created.ID, true))
	cfDNS.mu.Lock()
	lastCall := cfDNS.updateCalls[len(cfDNS.updateCalls)-1]
	assert.Equal(t, "zone-edge-2", lastCall.ZoneID)
	cfDNS.mu.Unlock()
}

func TestMirrorManager_PreservesReadableACMEAuthorizationAndEmailURLErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-acme-err-1", store.NodeConnectionModeReverse)

	cfProvRow := &store.Provider{Name: "cf-dns-err", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "v1:cipher"}
	require.NoError(t, st.CreateProvider(ctx, cfProvRow))
	cfDNS := &fakeMirrorDNSProvider{kind: ipmgmt.ProviderKindCloudflare, canTXT: true}

	clock := func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) }
	fakeACME := &fakeACMEIssuer{
		t:        t,
		clockFn:  clock,
		validFor: 90 * 24 * time.Hour,
		err:      errors.New("acme wait dns-01 authorization: status 400: DNS problem: NXDOMAIN looking up TXT for _acme-challenge.sub.example.com"),
	}
	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          &mirrorTestClientFactory{byNode: map[int64]AgentClient{revNode.ID: fakeCli}, offline: map[int64]bool{}},
		Providers:        &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{cfProvRow.ID: cfDNS}},
		ACME:             fakeACME,
		HasTunnelSession: func(int64) bool { return true },
		Clock:            clock,
	})
	require.NoError(t, err)
	defer mgr.Close()

	// Initial create fails ACME DNS-01 authorization wait asynchronously: readable error must be stored, never [redacted].
	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        revNode.ID,
		Domain:        "sub.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		ACMEProvider:  certs.ProviderLetsEncrypt,
		ACMEEmail:     "admin@example.com",
		DNSProviderID: &cfProvRow.ID,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)

	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		if gerr != nil || cur.Status != store.MirrorStatusError {
			return false
		}
		created = cur
		return !mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)
	assert.Equal(t, store.MirrorStatusError, created.Status)
	assert.Equal(t, "acme wait dns-01 authorization: status 400: DNS problem: NXDOMAIN looking up TXT for _acme-challenge.sub.example.com", created.ACMELastError)
	assert.Equal(t, created.ACMELastError, created.LastError)

	// Register account error containing both Let's Encrypt URL and admin email remains readable.
	fakeACME.mu.Lock()
	fakeACME.err = errors.New("acme register account: status 400: invalid contact mailto:admin@example.com for https://acme-v02.api.letsencrypt.org/acme/new-acct")
	fakeACME.mu.Unlock()
	_, err = mgr.RenewMirror(ctx, created.ID)
	require.Error(t, err)
	afterEmailErr, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "acme register account: status 400: invalid contact mailto:admin@example.com for https://acme-v02.api.letsencrypt.org/acme/new-acct", afterEmailErr.ACMELastError)

	// Real Authorization header secret in error must still be strictly redacted.
	fakeACME.mu.Lock()
	fakeACME.err = errors.New("Authorization: my-secret-header-token")
	fakeACME.mu.Unlock()
	_, err = mgr.RenewMirror(ctx, created.ID)
	require.Error(t, err)
	afterSecretErr, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "[redacted]", afterSecretErr.ACMELastError)
	assert.Equal(t, "[redacted]", afterSecretErr.LastError)
}

func TestMirrorManager_ACMEIssueContextDeadlineAndTimeoutPersistence(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-acme-timeout", store.NodeConnectionModeReverse)

	cfProv := &store.Provider{Name: "cf-timeout", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "enc"}
	require.NoError(t, st.CreateProvider(ctx, cfProv))
	cfDNS := &fakeMirrorDNSProvider{kind: ipmgmt.ProviderKindCloudflare, canTXT: true}

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	factory := &mirrorTestClientFactory{byNode: map[int64]AgentClient{revNode.ID: fakeCli}, offline: map[int64]bool{}}
	clock := func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) }

	var (
		issueMu      sync.Mutex
		gotDeadline  time.Time
		hasDeadline  bool
		propErr      = errors.Join(certs.ErrDNSPropagationTimeout, errors.New("for _acme-challenge.prop.example.com after 1m30s: expected TXT record not observed in DNS"))
		fakeACME     *fakeACMEIssuer
		shortTimeout bool
		shortEntered bool
	)
	fakeACME = &fakeACMEIssuer{
		t:        t,
		clockFn:  clock,
		validFor: 90 * 24 * time.Hour,
		onIssue: func(issueCtx context.Context, _ certs.IssueRequest) error {
			dl, ok := issueCtx.Deadline()
			issueMu.Lock()
			gotDeadline, hasDeadline = dl, ok
			useShort := shortTimeout
			if useShort {
				shortEntered = true
			}
			issueMu.Unlock()
			if useShort {
				<-issueCtx.Done()
				return issueCtx.Err()
			}
			return propErr
		},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		Providers:        &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{cfProv.ID: cfDNS}},
		ACME:             fakeACME,
		HasTunnelSession: func(int64) bool { return true },
		Clock:            clock,
	})
	require.NoError(t, err)
	defer mgr.Close()

	// 1. Default ACME issue context has generous deadline (~150s) and preserves propagation timeout message unsanitized.
	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        revNode.ID,
		Domain:        "prop.example.com",
		ListenMode:    store.MirrorListenModeDedicatedPort,
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)

	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		if gerr != nil || cur.Status != store.MirrorStatusError {
			return false
		}
		created = cur
		return !mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)

	issueMu.Lock()
	dl, okDL := gotDeadline, hasDeadline
	issueMu.Unlock()
	require.True(t, okDL, "ACME issuance must receive a bounded context deadline")
	remaining := time.Until(dl)
	assert.Greater(t, remaining, 2*time.Minute, "ACME issue timeout must exceed DNS-01 propagation window")
	assert.LessOrEqual(t, remaining, defaultMirrorACMEIssueTimeout+time.Second)

	assert.Equal(t, store.MirrorStatusError, created.Status)
	assert.Contains(t, created.ACMELastError, "dns-01 TXT propagation timed out")
	assert.NotEqual(t, "[redacted]", created.ACMELastError)
	assert.Equal(t, created.ACMELastError, created.LastError)

	// 2. Even when caller context expires during RenewMirror, recordACMEFailure still persists the error via detached context.
	issueMu.Lock()
	shortTimeout = true
	issueMu.Unlock()
	renewCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	_, err = mgr.RenewMirror(renewCtx, created.ID)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	issueMu.Lock()
	entered := shortEntered
	issueMu.Unlock()
	require.True(t, entered, "RenewMirror must reach ACME Issue before renewCtx deadline expires")

	persisted, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, persisted.Status)
	assert.Contains(t, persisted.ACMELastError, "context deadline exceeded")
}

func TestMirrorManager_HealthLoopIndependentFromSlowRenewalLoopAndNodeDeleteEvictsMaps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-split-loops", store.NodeConnectionModeReverse)

	cfProv := &store.Provider{Name: "cf-split", Category: "dns", Kind: "cloudflare", ConfigEnc: "enc"}
	require.NoError(t, st.CreateProvider(ctx, cfProv))
	dnsFake := &fakeMirrorDNSProvider{kind: "cloudflare", canTXT: true}

	now := time.Now().UTC()
	renewStarted := make(chan struct{}, 1)
	releaseRenew := make(chan struct{})
	var probeHits int64
	var probeMu sync.Mutex

	certHealthy, keyHealthy, pairHealthy, _ := generateSyncTestCertPEM(t, "healthy.example.com", now.Add(-time.Hour), now.Add(90*24*time.Hour))
	certExpiring, keyExpiring, pairExpiring, _ := generateSyncTestCertPEM(t, "renewing.example.com", now.Add(-60*24*time.Hour), now.Add(5*24*time.Hour))
	roots := x509.NewCertPool()
	roots.AddCert(pairHealthy.Leaf)
	roots.AddCert(pairExpiring.Leaf)

	recordHit := func() int {
		probeMu.Lock()
		probeHits++
		probeMu.Unlock()
		return http.StatusOK
	}
	healthyAddr := startFakeMirrorHealthServer(t, pairHealthy, recordHit)
	renewingAddr := startFakeMirrorHealthServer(t, pairExpiring, recordHit)
	dialFn := func(dialCtx context.Context, network, addr string) (net.Conn, error) {
		target := healthyAddr
		if strings.HasSuffix(addr, ":8444") {
			target = renewingAddr
		}
		var d net.Dialer
		return d.DialContext(dialCtx, network, target)
	}

	fakeAgent := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.6.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	fakeACME := &fakeACMEIssuer{
		t:        t,
		clockFn:  func() time.Time { return now },
		validFor: 90 * 24 * time.Hour,
		onIssue: func(issueCtx context.Context, _ certs.IssueRequest) error {
			select {
			case renewStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseRenew:
				return errors.New("simulated renewal failure to populate backoff")
			case <-issueCtx.Done():
				return issueCtx.Err()
			}
		},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:                   st,
		Box:                     box,
		Clients:                 &mirrorTestClientFactory{byNode: map[int64]AgentClient{revNode.ID: fakeAgent}},
		Providers:               &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{cfProv.ID: dnsFake}},
		ACME:                    fakeACME,
		HasTunnelSession:        func(int64) bool { return true },
		CheckInterval:           15 * time.Millisecond,
		RenewCheckInterval:      15 * time.Millisecond,
		AllowPrivateHealthcheck: true,
		ProbeDialFn:             dialFn,
		SystemRoots:             roots,
		ResolveIPs: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("192.0.2.50")}, nil
		},
		Clock: func() time.Time { return now },
	})
	require.NoError(t, err)
	defer mgr.Close()

	// Seed one healthy custom-PEM mirror and one expiring ACME mirror directly in DB.
	encHealthy, err := certs.SealPrivateKey(box, []byte(keyHealthy), certs.MirrorKeyAAD)
	require.NoError(t, err)
	healthyExp := now.Add(90 * 24 * time.Hour)
	mHealthy, err := st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID:       revNode.ID,
		Domain:       "healthy.example.com",
		ListenMode:   store.MirrorListenModeDedicatedPort,
		ListenPort:   8443,
		TLSMode:      store.MirrorTLSModeCustomPEM,
		CertPEM:      certHealthy,
		KeyPEMEnc:    encHealthy,
		CertNotAfter: &healthyExp,
		Enabled:      true,
		Status:       store.MirrorStatusProvisioning,
	})
	require.NoError(t, err)

	encExpiring, err := certs.SealPrivateKey(box, []byte(keyExpiring), certs.MirrorKeyAAD)
	require.NoError(t, err)
	expSoon := now.Add(5 * 24 * time.Hour)
	_, err = st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID:        revNode.ID,
		Domain:        "renewing.example.com",
		ListenMode:    store.MirrorListenModeDedicatedPort,
		ListenPort:    8444,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		ACMEProvider:  certs.ProviderLetsEncrypt,
		DNSProviderID: &cfProv.ID,
		CertPEM:       certExpiring,
		KeyPEMEnc:     encExpiring,
		CertNotAfter:  &expSoon,
		Enabled:       true,
		Status:        store.MirrorStatusActive,
	})
	require.NoError(t, err)

	loopCtx, stopLoops := context.WithCancel(ctx)
	var loopsWG sync.WaitGroup
	loopsWG.Add(2)
	go func() {
		defer loopsWG.Done()
		mgr.RunRenewalLoop(loopCtx)
	}()
	go func() {
		defer loopsWG.Done()
		mgr.RunHealthLoop(loopCtx)
	}()

	// Wait for the renewal worker to block inside slow ACME issuance.
	select {
	case <-renewStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for RunRenewalLoop to enter ACME Issue")
	}

	// While RunRenewalLoop is blocked, RunHealthLoop must keep probing and promote mHealthy -> active!
	require.Eventually(t, func() bool {
		cur, gerr := st.GetMirror(ctx, mHealthy.ID)
		if gerr != nil || cur.Status != store.MirrorStatusActive {
			return false
		}
		probeMu.Lock()
		hits := probeHits
		probeMu.Unlock()
		return hits >= 2
	}, 3*time.Second, 15*time.Millisecond, "RunHealthLoop must not be blocked by slow ACME renewal")

	// Release renewal failure so renewBackoff records an entry, then stop loops.
	close(releaseRenew)
	require.Eventually(t, func() bool {
		_, _, backoffs := mgr.TrackedStateCounts()
		return backoffs == 1
	}, 3*time.Second, 15*time.Millisecond)

	stopLoops()
	loopsWG.Wait()

	// Deleting the node cascades mirrors in PG; OnNodeChanged must evict all in-memory maps cleanly!
	require.NoError(t, st.DeleteNode(ctx, revNode.ID))
	mgr.OnNodeChanged(ctx, revNode.ID)
	slots, jobs, backoffs := mgr.TrackedStateCounts()
	assert.Equal(t, 0, slots, "provSlots must be empty after node deletion")
	assert.Equal(t, 0, jobs, "provJobs must be empty after node deletion")
	assert.Equal(t, 0, backoffs, "renewBackoff must be empty after node deletion")
}
