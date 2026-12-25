package sync

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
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

type asyncMirrorTestFixture struct {
	st          *store.Store
	revNode     *store.Node
	cfProv      *store.Provider
	cfDNS       *fakeMirrorDNSProvider
	fakeCli     *fakeMirrorAgentClient
	fakeACME    *fakeACMEIssuer
	mgr         *MirrorManager
	updatedCnt  atomic.Int32
	effMu       sync.Mutex
	lastEffURLs []string
}

func newAsyncMirrorTestFixture(
	t *testing.T,
	domains []string,
	onIssue func(ctx context.Context, req certs.IssueRequest) error,
) *asyncMirrorTestFixture {
	t.Helper()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-async-1", store.NodeConnectionModeReverse)

	cfProv := &store.Provider{Name: "cf-async", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "v1:cipher"}
	require.NoError(t, st.CreateProvider(ctx, cfProv))
	cfDNS := &fakeMirrorDNSProvider{kind: ipmgmt.ProviderKindCloudflare, canTXT: true}

	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	// Build a health server whose cert pool trusts each requested domain via a shared multi-SAN cert.
	roots := x509.NewCertPool()
	probeAddrs := make(map[string]string, len(domains))
	for _, dom := range domains {
		_, _, pair, _ := generateSyncTestCertPEM(t, dom, now.Add(-time.Hour), now.Add(90*24*time.Hour))
		roots.AddCert(pair.Leaf)
		probeAddrs[dom] = startFakeMirrorHealthServer(t, pair, func() int { return http.StatusOK })
	}

	fakeACME := &fakeACMEIssuer{
		t:        t,
		clockFn:  clock,
		validFor: 90 * 24 * time.Hour,
		onIssue:  onIssue,
	}
	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}

	fix := &asyncMirrorTestFixture{
		st:       st,
		revNode:  revNode,
		cfProv:   cfProv,
		cfDNS:    cfDNS,
		fakeCli:  fakeCli,
		fakeACME: fakeACME,
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          &mirrorTestClientFactory{byNode: map[int64]AgentClient{revNode.ID: fakeCli}, offline: map[int64]bool{}},
		Providers:        &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{cfProv.ID: cfDNS}},
		ACME:             fakeACME,
		HasTunnelSession: func(int64) bool { return true },
		Clock:            clock,
		SystemRoots:      roots,
		OnEffectiveMirrorsChanged: func(urls []string) {
			fix.effMu.Lock()
			fix.lastEffURLs = append([]string(nil), urls...)
			fix.effMu.Unlock()
		},
		OnMirrorsUpdated: func() {
			fix.updatedCnt.Add(1)
		},
		ProbeDialFn: func(dCtx context.Context, network, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			target, ok := probeAddrs[host]
			if !ok {
				for _, v := range probeAddrs {
					target = v
					break
				}
			}
			var d net.Dialer
			return d.DialContext(dCtx, network, target)
		},
	})
	require.NoError(t, err)
	t.Cleanup(mgr.Close)
	fix.mgr = mgr
	return fix
}

func TestMirrorManager_AsyncCreateAndPatchReturnImmediatelyAndNotifyTransitions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	createEntered := make(chan struct{}, 1)
	createRelease := make(chan struct{})
	patchEntered := make(chan struct{}, 1)
	patchRelease := make(chan struct{})

	fix := newAsyncMirrorTestFixture(t, []string{"v1.example.com", "v2.example.com"}, func(issueCtx context.Context, req certs.IssueRequest) error {
		switch req.Domain {
		case "v1.example.com":
			select {
			case createEntered <- struct{}{}:
			default:
			}
			select {
			case <-createRelease:
				return nil
			case <-issueCtx.Done():
				return issueCtx.Err()
			}
		case "v2.example.com":
			select {
			case patchEntered <- struct{}{}:
			default:
			}
			select {
			case <-patchRelease:
				return nil
			case <-issueCtx.Done():
				return issueCtx.Err()
			}
		}
		return nil
	})

	// 1. CreateMirror returns immediately in provisioning while ACME is blocked.
	started := time.Now()
	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "v1.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		ACMEProvider:  certs.ProviderLetsEncrypt,
		ACMEEmail:     "ops@example.com",
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)
	assert.Less(t, time.Since(started), time.Second, "CreateMirror must not block on Auto-DNS/ACME/probe")
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)
	assert.Empty(t, created.CertPEM)
	assert.GreaterOrEqual(t, fix.updatedCnt.Load(), int32(1))

	select {
	case <-createEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for background ACME issuance to start")
	}

	// Periodic health/renewal loops and manual CheckMirror must NOT clobber an in-flight provisioning mirror.
	fix.mgr.runHealthPass(ctx)
	fix.mgr.runRenewalPass(ctx)
	checkedDuringProv, err := fix.mgr.CheckMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, checkedDuringProv.Status)
	assert.Empty(t, checkedDuringProv.LastError)
	fix.fakeACME.mu.Lock()
	assert.Equal(t, 1, fix.fakeACME.calls, "scheduled renewal must skip mirror currently provisioning")
	fix.fakeACME.mu.Unlock()

	// Release ACME -> mirror transitions provisioning -> active and fires notifications.
	beforeDoneUpdates := fix.updatedCnt.Load()
	close(createRelease)
	require.Eventually(t, func() bool {
		cur, gerr := fix.mgr.GetMirror(ctx, created.ID)
		return gerr == nil && cur.Status == store.MirrorStatusActive && cur.CertPEM != "" && !fix.mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)
	assert.Greater(t, fix.updatedCnt.Load(), beforeDoneUpdates)
	fix.effMu.Lock()
	assert.Equal(t, []string{"https://v1.example.com:2096"}, fix.lastEffURLs)
	fix.effMu.Unlock()

	// 2. Non-provisioning PATCH (acme_email only on an already active mirror) stays active immediately.
	newEmail := "sec@example.com"
	unchangedStatus, err := fix.mgr.UpdateMirror(ctx, created.ID, UpdateMirrorInput{ACMEEmail: &newEmail})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, unchangedStatus.Status)
	assert.Equal(t, newEmail, unchangedStatus.ACMEEmail)

	// 3. Provisioning PATCH (domain change) transitions to provisioning and returns immediately.
	newDomain := "v2.example.com"
	patchStart := time.Now()
	patched, err := fix.mgr.UpdateMirror(ctx, created.ID, UpdateMirrorInput{Domain: &newDomain})
	require.NoError(t, err)
	assert.Less(t, time.Since(patchStart), time.Second, "UpdateMirror must not block on ACME re-issuance")
	assert.Equal(t, store.MirrorStatusProvisioning, patched.Status)
	assert.Equal(t, "v2.example.com", patched.Domain)
	assert.Empty(t, patched.CertPEM)

	select {
	case <-patchEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for background PATCH ACME issuance to start")
	}

	close(patchRelease)
	require.Eventually(t, func() bool {
		cur, gerr := fix.mgr.GetMirror(ctx, created.ID)
		return gerr == nil && cur.Status == store.MirrorStatusActive && cur.Domain == "v2.example.com" && cur.CertPEM != ""
	}, 3*time.Second, 15*time.Millisecond)

	fix.cfDNS.mu.Lock()
	_, hasV2DNS := fix.cfDNS.records["A|v2.example.com"]
	fix.cfDNS.mu.Unlock()
	assert.True(t, hasV2DNS)
}

func TestMirrorManager_ConcurrentPatchCancelsSupersededProvisioning(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	firstEntered := make(chan struct{}, 1)
	firstCanceled := make(chan struct{}, 1)
	var concurrent atomic.Int32
	var maxConcurrent atomic.Int32

	fix := newAsyncMirrorTestFixture(t, []string{"old.example.com", "new.example.com"}, func(issueCtx context.Context, req certs.IssueRequest) error {
		cur := concurrent.Add(1)
		defer concurrent.Add(-1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		if req.Domain == "old.example.com" {
			select {
			case firstEntered <- struct{}{}:
			default:
			}
			<-issueCtx.Done()
			select {
			case firstCanceled <- struct{}{}:
			default:
			}
			return issueCtx.Err()
		}
		return nil
	})

	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "old.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)

	select {
	case <-firstEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("first provisioning did not start")
	}

	nextDomain := "new.example.com"
	patched, err := fix.mgr.UpdateMirror(ctx, created.ID, UpdateMirrorInput{Domain: &nextDomain})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, patched.Status)

	select {
	case <-firstCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("superseded provisioning was not canceled on PATCH")
	}

	require.Eventually(t, func() bool {
		cur, gerr := fix.mgr.GetMirror(ctx, created.ID)
		return gerr == nil && cur.Status == store.MirrorStatusActive && cur.Domain == "new.example.com" && cur.CertPEM != ""
	}, 3*time.Second, 15*time.Millisecond)

	finalMir, err := fix.mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "new.example.com", finalMir.Domain)
	assert.Empty(t, finalMir.ACMELastError)
	assert.Empty(t, finalMir.LastError)
	assert.Equal(t, int32(1), maxConcurrent.Load(), "per-mirror provisioning must be serialized")
}

func TestMirrorManager_ConcurrentDeleteCancelsProvisioningAndPreventsStaleWrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	entered := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)

	fix := newAsyncMirrorTestFixture(t, []string{"del.example.com"}, func(issueCtx context.Context, _ certs.IssueRequest) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-issueCtx.Done()
		select {
		case canceled <- struct{}{}:
		default:
		}
		return issueCtx.Err()
	})

	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "del.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("provisioning did not start")
	}

	require.NoError(t, fix.mgr.DeleteMirror(ctx, created.ID, true))

	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight provisioning was not canceled on DELETE")
	}

	_, err = fix.mgr.GetMirror(ctx, created.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	fix.cfDNS.mu.Lock()
	_, exists := fix.cfDNS.records["A|del.example.com"]
	fix.cfDNS.mu.Unlock()
	assert.False(t, exists, "Auto-DNS A record must be cleaned up on DELETE")
}

func TestMirrorManager_ConcurrentRenewCancelsProvisioningAndSerializes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	firstEntered := make(chan struct{}, 1)
	firstCanceled := make(chan struct{}, 1)
	var attempt atomic.Int32
	var concurrent atomic.Int32
	var maxConcurrent atomic.Int32

	fix := newAsyncMirrorTestFixture(t, []string{"ren.example.com"}, func(issueCtx context.Context, _ certs.IssueRequest) error {
		cur := concurrent.Add(1)
		defer concurrent.Add(-1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		if attempt.Add(1) == 1 {
			select {
			case firstEntered <- struct{}{}:
			default:
			}
			<-issueCtx.Done()
			select {
			case firstCanceled <- struct{}{}:
			default:
			}
			return issueCtx.Err()
		}
		return nil
	})

	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "ren.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)

	select {
	case <-firstEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("provisioning did not start")
	}

	renewed, err := fix.mgr.RenewMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, renewed.Status)
	assert.Contains(t, renewed.CertPEM, "BEGIN CERTIFICATE")
	assert.Empty(t, renewed.ACMELastError)

	select {
	case <-firstCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight provisioning was not canceled by RenewMirror")
	}
	assert.Equal(t, int32(1), maxConcurrent.Load(), "RenewMirror and provisioning must serialize per mirror")
}

func TestMirrorManager_PatchDisableCancelsProvisioningAndKeepsDisabled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	entered := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)

	fix := newAsyncMirrorTestFixture(t, []string{"dis.example.com"}, func(issueCtx context.Context, _ certs.IssueRequest) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-issueCtx.Done()
		select {
		case canceled <- struct{}{}:
		default:
		}
		return issueCtx.Err()
	})

	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "dis.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("provisioning did not start")
	}

	disabled := false
	updated, err := fix.mgr.UpdateMirror(ctx, created.ID, UpdateMirrorInput{Enabled: &disabled})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDisabled, updated.Status)
	assert.False(t, updated.Enabled)

	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight provisioning was not canceled when disabling mirror")
	}

	require.Eventually(t, func() bool {
		return !fix.mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)

	finalMir, err := fix.mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDisabled, finalMir.Status)
	assert.Empty(t, finalMir.LastError)
	assert.Empty(t, finalMir.ACMELastError)
}

func TestMirrorManager_CloseCancelsInFlightProvisioningCleanly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	entered := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)

	fix := newAsyncMirrorTestFixture(t, []string{"close.example.com"}, func(issueCtx context.Context, _ certs.IssueRequest) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-issueCtx.Done()
		select {
		case canceled <- struct{}{}:
		default:
		}
		return issueCtx.Err()
	})

	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "close.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("provisioning did not start")
	}

	closeDone := make(chan struct{})
	go func() {
		fix.mgr.Close()
		close(closeDone)
	}()

	select {
	case <-closeDone:
	case <-time.After(3 * time.Second):
		t.Fatal("MirrorManager.Close did not finish promptly")
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("in-flight provisioning was not canceled on Close")
	}

	// Shutdown cancellation must not mark mirror as error.
	persisted, err := fix.st.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, persisted.Status)
	assert.Empty(t, persisted.ACMELastError)

	// Background hooks after Close must be safe no-ops.
	fix.mgr.OnNodeTunnelChange(fix.revNode.ID, false)
}

func TestMirrorManager_AutoDNSFailureWithValidCertTransitionsToErrorAndNotifies(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	fix := newAsyncMirrorTestFixture(t, []string{"autodns-err.example.com", "autodns-dis.example.com"}, nil)
	fix.cfDNS.mu.Lock()
	fix.cfDNS.updateErr = errors.New("cloudflare API 500: zone update failed")
	fix.cfDNS.mu.Unlock()

	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	certPEM, keyPEM, _, _ := generateSyncTestCertPEM(t, "autodns-err.example.com", now.Add(-time.Hour), now.Add(90*24*time.Hour))

	beforeUpdates := fix.updatedCnt.Load()
	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "autodns-err.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeCustomPEM,
		CertPEM:       certPEM,
		KeyPEM:        keyPEM,
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)

	require.Eventually(t, func() bool {
		cur, gerr := fix.mgr.GetMirror(ctx, created.ID)
		return gerr == nil && cur.Status == store.MirrorStatusError && !fix.mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)

	failed, err := fix.mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, failed.Status)
	assert.Contains(t, failed.LastError, "zone update failed")
	assert.Contains(t, failed.ACMELastError, "zone update failed")
	assert.GreaterOrEqual(t, fix.updatedCnt.Load(), beforeUpdates+2, "must emit notifications on create and provisioning->error transition")

	// Disabled mirror with valid cert failing Auto-DNS must stay disabled (never flipped to error).
	disCertPEM, disKeyPEM, _, _ := generateSyncTestCertPEM(t, "autodns-dis.example.com", now.Add(-time.Hour), now.Add(90*24*time.Hour))
	disabled := false
	createdDis, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "autodns-dis.example.com",
		ListenPort:    2097,
		TLSMode:       store.MirrorTLSModeCustomPEM,
		CertPEM:       disCertPEM,
		KeyPEM:        disKeyPEM,
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
		Enabled:       &disabled,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDisabled, createdDis.Status)

	require.Eventually(t, func() bool {
		cur, gerr := fix.mgr.GetMirror(ctx, createdDis.ID)
		return gerr == nil && cur.ACMELastError != "" && !fix.mgr.isProvisioningInFlight(createdDis.ID)
	}, 3*time.Second, 15*time.Millisecond)

	persistedDis, err := fix.mgr.GetMirror(ctx, createdDis.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDisabled, persistedDis.Status)
}

func TestMirrorManager_HealthHelpersSkipInFlightAndDisabledMirrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	entered := make(chan struct{}, 1)
	release := make(chan struct{})

	fix := newAsyncMirrorTestFixture(t, []string{"guard-inflight.example.com"}, func(issueCtx context.Context, _ certs.IssueRequest) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
			return nil
		case <-issueCtx.Done():
			return issueCtx.Err()
		}
	})

	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "guard-inflight.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		ACMEEmail:     "ops@example.com",
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)
	require.Equal(t, store.MirrorStatusProvisioning, created.Status)
	<-entered

	// Even if agent Health fails while provisioning is in-flight, health loop & runtime helpers must not clobber provisioning.
	fix.fakeCli.syncMu.Lock()
	fix.fakeCli.healthErr = errors.New("transient rpc timeout")
	fix.fakeCli.syncMu.Unlock()

	now := time.Date(2026, 12, 9, 12, 5, 0, 0, time.UTC)
	fix.mgr.runHealthPass(ctx)
	fix.mgr.recordMirrorPreconditionFailure(ctx, *created, now, 3, "should be ignored")
	fix.mgr.ensureMirrorNotRunningError(ctx, *created, now, proto.MirrorRuntimeStatus{LastError: "should be ignored"})
	fix.mgr.recordAgentVerifyFailure(ctx, *created, now, errors.New("should be ignored"))

	during, err := fix.mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, during.Status)
	assert.Empty(t, during.LastError)
	assert.Equal(t, 0, during.ConsecutiveFailures)

	// Restore agent Health and let provisioning complete to active.
	fix.fakeCli.syncMu.Lock()
	fix.fakeCli.healthErr = nil
	fix.fakeCli.syncMu.Unlock()
	close(release)

	require.Eventually(t, func() bool {
		cur, gerr := fix.mgr.GetMirror(ctx, created.ID)
		return gerr == nil && !fix.mgr.isProvisioningInFlight(created.ID) && cur.Status == store.MirrorStatusActive
	}, 3*time.Second, 15*time.Millisecond)

	// Disable mirror and confirm runtime failure helpers cannot resurrect or flip disabled status.
	disabled := false
	_, err = fix.mgr.UpdateMirror(ctx, created.ID, UpdateMirrorInput{Enabled: &disabled})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return !fix.mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)

	staleEnabled := *created
	staleEnabled.Enabled = true
	fix.mgr.recordMirrorPreconditionFailure(ctx, staleEnabled, now, 3, "stale precondition")
	fix.mgr.ensureMirrorNotRunningError(ctx, staleEnabled, now, proto.MirrorRuntimeStatus{LastError: "stale not running"})
	fix.mgr.recordAgentVerifyFailure(ctx, staleEnabled, now, errors.New("stale rpc error"))

	afterDisable, err := fix.mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDisabled, afterDisable.Status)
	assert.Empty(t, afterDisable.LastError)
}

func TestDeleteMirrorOrderErrorPropagationAndMapCleanup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	fix := newAsyncMirrorTestFixture(t, []string{"del-order.example.com"}, nil)

	created, err := fix.mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:        fix.revNode.ID,
		Domain:        "del-order.example.com",
		ListenPort:    2096,
		TLSMode:       store.MirrorTLSModeACMEDNS01,
		ACMEEmail:     "ops@example.com",
		DNSProviderID: &fix.cfProv.ID,
		AutoDNS:       true,
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		cur, gerr := fix.mgr.GetMirror(ctx, created.ID)
		return gerr == nil && !fix.mgr.isProvisioningInFlight(created.ID) && cur.Status == store.MirrorStatusActive
	}, 3*time.Second, 15*time.Millisecond)

	// Configure syncNodeCore and agent SyncMirrors to fail AND DNS cleanup to verify DB row is ALREADY deleted.
	fix.mgr.syncNodeCore = func(_ context.Context, _ int64) error {
		return errors.New("simulated core resync failure")
	}
	fix.fakeCli.syncMu.Lock()
	fix.fakeCli.syncErr = errors.New("simulated mirror reconcile failure")
	fix.fakeCli.syncMu.Unlock()

	var dnsSawDeletedInDB atomic.Bool
	fix.cfDNS.mu.Lock()
	fix.cfDNS.onUpdate = func(dctx context.Context, req ipmgmt.DNSUpdateRequest) error {
		for _, rec := range req.Records {
			if rec.Delete {
				_, gerr := fix.st.GetMirror(dctx, created.ID)
				if errors.Is(gerr, store.ErrNotFound) {
					dnsSawDeletedInDB.Store(true)
				}
				return errors.New("simulated dns delete failure")
			}
		}
		return nil
	}
	fix.cfDNS.mu.Unlock()

	delErr := fix.mgr.DeleteMirror(ctx, created.ID, true)
	require.Error(t, delErr, "DeleteMirror must propagate ReconcileNode and DNS cleanup errors")
	require.ErrorIs(t, delErr, ErrMirrorPostDeleteCleanup)
	assert.Contains(t, delErr.Error(), "simulated mirror reconcile failure")
	assert.Contains(t, delErr.Error(), "simulated dns delete failure")
	assert.True(t, dnsSawDeletedInDB.Load(), "DB delete must occur BEFORE DNS cleanup")

	// Mirror row remains deleted in DB even when post-delete cleanup/reconcile returns errors.
	_, err = fix.st.GetMirror(ctx, created.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	// Also verify SNI-mode mirror deletion propagates syncNodeCore errors (never silently swallowed).
	sniMirror, err := fix.st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID:     fix.revNode.ID,
		Domain:     "del-sni.example.com",
		ListenMode: store.MirrorListenModeHAProxySNI,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeACMEDNS01,
		Status:     store.MirrorStatusActive,
		Enabled:    true,
	})
	require.NoError(t, err)
	sniDelErr := fix.mgr.DeleteMirror(ctx, sniMirror.ID, false)
	require.Error(t, sniDelErr)
	require.ErrorIs(t, sniDelErr, ErrMirrorPostDeleteCleanup)
	assert.Contains(t, sniDelErr.Error(), "simulated core resync failure")
	assert.Contains(t, sniDelErr.Error(), "simulated mirror reconcile failure")

	// Verify provJobs, provSlots, and nodeLocks have no leaked entries for the deleted mirror/node.
	fix.mgr.provMu.Lock()
	_, hasSlot := fix.mgr.provSlots[created.ID]
	_, hasJob := fix.mgr.provJobs[created.ID]
	fix.mgr.provMu.Unlock()
	assert.False(t, hasSlot, "provSlots must not leak deleted mirror entries")
	assert.False(t, hasJob, "provJobs must not leak deleted mirror entries")

	assert.Equal(t, 0, fix.mgr.nodeLocks.Len(), "ref-counted nodeLocks must clean up idle entries after release")
}
