package sync

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

type fakeCoreInstallerAgentClient struct {
	*fakeLifecycleAgentClient

	installCalls   []proto.InstallCoreRequest
	uploadParams   []proto.InstallCoreUploadParams
	uploadedBodies [][]byte
	installResp    *proto.InstallCoreResponse
	installErr     error
	uploadResp     *proto.InstallCoreResponse
	uploadErr      error
	statusResp     *proto.InstallCoreStatusResponse
	statusErr      error
	hostInfoErr    error
	healthCalls    int
}

var _ CoreInstallerAgentClient = (*fakeCoreInstallerAgentClient)(nil)

func (f *fakeCoreInstallerAgentClient) GetHostInfo(ctx context.Context) (*proto.HostInfoResponse, error) {
	f.mu.Lock()
	err := f.hostInfoErr
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return f.fakeLifecycleAgentClient.GetHostInfo(ctx)
}

func (f *fakeCoreInstallerAgentClient) Health(ctx context.Context) (*proto.HealthResponse, error) {
	f.mu.Lock()
	f.healthCalls++
	f.mu.Unlock()
	return f.fakeLifecycleAgentClient.Health(ctx)
}

func (f *fakeCoreInstallerAgentClient) InstallCore(_ context.Context, req *proto.InstallCoreRequest) (*proto.InstallCoreResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installCalls = append(f.installCalls, *req)
	if f.installErr != nil {
		return nil, f.installErr
	}
	if f.installResp != nil {
		cp := *f.installResp
		return &cp, nil
	}
	return &proto.InstallCoreResponse{
		JobID:    "inst-direct-01",
		CoreType: req.CoreType,
		Version:  req.Version,
		State:    proto.CoreInstallStateDownloading,
	}, nil
}

func (f *fakeCoreInstallerAgentClient) InstallCoreUpload(_ context.Context, params proto.InstallCoreUploadParams, body io.Reader) (*proto.InstallCoreResponse, error) {
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploadParams = append(f.uploadParams, params)
	f.uploadedBodies = append(f.uploadedBodies, raw)
	if f.uploadErr != nil {
		return nil, f.uploadErr
	}
	if f.uploadResp != nil {
		cp := *f.uploadResp
		return &cp, nil
	}
	return &proto.InstallCoreResponse{
		JobID:    "inst-upload-01",
		CoreType: params.CoreType,
		Version:  params.Version,
		State:    proto.CoreInstallStateVerifying,
	}, nil
}

func (f *fakeCoreInstallerAgentClient) GetCoreInstallStatus(_ context.Context) (*proto.InstallCoreStatusResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statusErr != nil {
		return nil, f.statusErr
	}
	if f.statusResp != nil {
		cp := *f.statusResp
		return &cp, nil
	}
	return &proto.InstallCoreStatusResponse{State: proto.CoreInstallStateIdle}, nil
}

func newTestCoreInstallerSyncer(t *testing.T, onStatus func(context.Context, NodeStatusUpdate)) (*ClusterSyncer, *store.Store, *fakeCoreInstallerAgentClient, *store.Node) {
	t.Helper()
	st, box := openAgentFirstTestStoreAndBox(t)

	node := &store.Node{
		Name:             "installer-node",
		AgentAddr:        "10.250.0.42:9223",
		CoreType:         core.CoreTypeNone,
		CoreConfigJSON:   "{}",
		ConfigMode:       core.ConfigModeManaged,
		Enabled:          true,
		ClientTransport:  "xhttp",
		TransitTransport: "xhttp",
		RealityMode:      "self_steal",
	}
	require.NoError(t, st.CreateNode(context.Background(), node))

	fakeClient := &fakeCoreInstallerAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
			agentVersion:        "0.6.0",
			hostInfo: &proto.HostInfoResponse{
				Hostname: "installer-node.example.com",
				OS:       "linux",
				Arch:     "amd64",
			},
		},
	}

	factory := &addrAgentFactory{
		byAddr: map[string]AgentClient{
			node.AgentAddr: fakeClient,
		},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		AgentTimeout:  5 * time.Second,
		OnNodeStatus:  onStatus,
	})
	require.NoError(t, err)
	return syncer, st, fakeClient, node
}

func buildTestXrayZip(t *testing.T, scriptContent string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{
		Name:   "xray",
		Method: zip.Deflate,
	}
	hdr.SetMode(0o755)
	w, err := zw.CreateHeader(hdr)
	require.NoError(t, err)
	_, err = w.Write([]byte(scriptContent))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestValidateCoreInstallRequestFailClosed(t *testing.T) {
	t.Parallel()
	validSHA := strings.Repeat("a", 64)
	validURL := "https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"

	cases := []struct {
		name    string
		req     CoreInstallRequest
		wantErr error
	}{
		{
			name: "valid direct default delivery",
			req:  CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: strings.ToUpper(validSHA)},
		},
		{
			name: "valid proxy_via_cp with canonical source_url",
			req: CoreInstallRequest{
				CoreType:  "xray",
				Version:   "25.5.1-rc1",
				SHA256:    validSHA,
				Delivery:  "proxy_via_cp",
				SourceURL: validURL,
				Reinstall: true,
			},
		},
		{
			name:    "reject haproxy core_type",
			req:     CoreInstallRequest{CoreType: "haproxy", Version: "v25.5.1", SHA256: validSHA},
			wantErr: ErrCoreInstallUnsupported,
		},
		{
			name:    "reject none core_type",
			req:     CoreInstallRequest{CoreType: "none", Version: "v25.5.1", SHA256: validSHA},
			wantErr: ErrCoreInstallUnsupported,
		},
		{
			name:    "reject unknown core_type",
			req:     CoreInstallRequest{CoreType: "caddy", Version: "v25.5.1", SHA256: validSHA},
			wantErr: ErrCoreInstallUnsupported,
		},
		{
			name: "accept singbox core_type with canonical URL",
			req:  CoreInstallRequest{CoreType: "singbox", Version: "v1.11.4", SHA256: validSHA},
		},
		{
			name:    "reject invalid semver",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5", SHA256: validSHA},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject path traversal version",
			req:     CoreInstallRequest{CoreType: "xray", Version: "../v25.5.1", SHA256: validSHA},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject overlong version",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v1.0.0-" + strings.Repeat("a", 64), SHA256: validSHA},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject short sha256",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: "deadbeef"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject non-hex sha256",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: strings.Repeat("z", 64)},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject invalid delivery",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, Delivery: "ssh"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject non-https source_url",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, SourceURL: "http://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject non-github source_url host",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, SourceURL: "https://example.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject non-443 source_url port",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, SourceURL: "https://github.com:8443/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject wrong repo path",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, SourceURL: "https://github.com/evil/repo/releases/download/v25.5.1/Xray-linux-64.zip"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject encoded traversal in source_url",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, SourceURL: "https://github.com/XTLS/Xray-core/releases/download/%2e%2e/evil.zip"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject credentials in source_url",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, SourceURL: "https://user:pass@github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"},
			wantErr: ErrCoreInstallInvalid,
		},
		{
			name:    "reject fragment in source_url",
			req:     CoreInstallRequest{CoreType: "xray", Version: "v25.5.1", SHA256: validSHA, SourceURL: validURL + "#frag"},
			wantErr: ErrCoreInstallInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			norm, err := ValidateCoreInstallRequest(tc.req)
			if tc.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			expectedCore := strings.ToLower(strings.TrimSpace(tc.req.CoreType))
			assert.Equal(t, expectedCore, norm.CoreType)
			assert.Equal(t, strings.ToLower(tc.req.SHA256), norm.SHA256)
			if tc.req.Delivery == "" {
				assert.Equal(t, CoreInstallDeliveryDirect, norm.Delivery)
			} else {
				assert.Equal(t, tc.req.Delivery, norm.Delivery)
			}
		})
	}
}

func TestInstallNodeCoreDirectArchDerivationAndAgentErrors(t *testing.T) {
	t.Parallel()
	var (
		mu      sync.Mutex
		updates []NodeStatusUpdate
	)
	syncer, _, fakeClient, node := newTestCoreInstallerSyncer(t, func(_ context.Context, u NodeStatusUpdate) {
		mu.Lock()
		updates = append(updates, u)
		mu.Unlock()
	})
	validSHA := strings.Repeat("b", 64)

	// 1. amd64 arch derivation + default direct delivery.
	res, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType: "xray",
		Version:  "25.5.1",
		SHA256:   validSHA,
	})
	require.NoError(t, err)
	assert.Equal(t, "inst-direct-01", res.JobID)
	assert.Equal(t, CoreInstallDeliveryDirect, res.Delivery)
	require.Len(t, fakeClient.installCalls, 1)
	assert.Equal(t, "https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip", fakeClient.installCalls[0].SourceURL)
	assert.Equal(t, proto.CoreInstallFormatZip, fakeClient.installCalls[0].Format)
	assert.False(t, fakeClient.installCalls[0].Reinstall)

	// 2. arm64 arch derivation + reinstall=true.
	fakeClient.hostInfo.Arch = "arm64"
	res2, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.6.0",
		SHA256:    validSHA,
		Delivery:  "direct",
		Reinstall: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "v25.6.0", res2.Version)
	require.Len(t, fakeClient.installCalls, 2)
	assert.Equal(t, "https://github.com/XTLS/Xray-core/releases/download/v25.6.0/Xray-linux-arm64-v8a.zip", fakeClient.installCalls[1].SourceURL)
	assert.True(t, fakeClient.installCalls[1].Reinstall)

	// 3. Unsupported arch fails closed when source_url omitted.
	fakeClient.hostInfo.Arch = "mips64"
	_, err = syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType: "xray",
		Version:  "v25.6.0",
		SHA256:   validSHA,
	})
	require.ErrorIs(t, err, ErrCoreInstallInvalid)

	// 4. Agent 409 / 400 error mapping.
	fakeClient.hostInfo.Arch = "amd64"
	errCases := []struct {
		apiErr  *proto.APIError
		wantErr error
	}{
		{&proto.APIError{StatusCode: http.StatusConflict, Code: "install_in_progress", Message: "busy"}, ErrCoreInstallInProgress},
		{&proto.APIError{StatusCode: http.StatusConflict, Code: "version_already_installed", Message: "already active"}, ErrCoreVersionAlreadyInstalled},
		{&proto.APIError{StatusCode: http.StatusConflict, Code: "unsupported_core_type", Message: "nope"}, ErrCoreInstallUnsupported},
		{&proto.APIError{StatusCode: http.StatusConflict, Code: "unsupported_operation", Message: "disabled"}, ErrCoreUnavailable},
		{&proto.APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "legacy"}, ErrCoreUnavailable},
		{&proto.APIError{StatusCode: http.StatusBadRequest, Code: "sha256_mismatch", Message: "bad hash"}, ErrCoreInstallSHA256Mismatch},
		{&proto.APIError{StatusCode: http.StatusRequestEntityTooLarge, Code: "payload_too_large", Message: "too big"}, ErrCoreInstallArtifactTooLarge},
	}
	for _, tc := range errCases {
		fakeClient.installErr = tc.apiErr
		_, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
			CoreType: "xray",
			Version:  "v25.6.0",
			SHA256:   validSHA,
		})
		require.ErrorIs(t, err, tc.wantErr, "apiErr=%+v", tc.apiErr)
	}

	mu.Lock()
	assert.Len(t, updates, 2)
	mu.Unlock()
}

func TestInstallNodeCoreProxyViaCPVerificationCleanupAndMagicBytes(t *testing.T) {
	t.Parallel()
	zipPayload := buildTestXrayZip(t, "#!/bin/sh\necho Xray 25.5.1\n")
	zipSHA := sha256HexBytes(zipPayload)

	elfPayload := append([]byte{0x7f, 'E', 'L', 'F'}, []byte("fake-elf-binary-payload")...)
	elfSHA := sha256HexBytes(elfPayload)

	releaseSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(zipPayload)
		case "/XTLS/Xray-core/releases/download/v25.5.1/xray-raw":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(elfPayload)
		case "/XTLS/Xray-core/releases/download/v25.5.1/huge.zip":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", maxCPCoreArtifactBytes+1))
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer releaseSrv.Close()

	syncer, _, fakeClient, node := newTestCoreInstallerSyncer(t, nil)
	stagingBase := t.TempDir()
	tr, ok := releaseSrv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	syncer.coreInstaller.download = coreDownloadHooks{
		allowPrivate: true,
		tlsConfig:    tr.TLSClientConfig.Clone(),
		urlValidator: func(*url.URL) error { return nil },
		tempDir:      stagingBase,
		timeout:      15 * time.Second,
	}

	// 1. SHA-256 mismatch fails closed BEFORE calling agent upload and cleans up staging dir.
	_, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    strings.Repeat("0", 64),
		Delivery:  CoreInstallDeliveryProxyViaCP,
		SourceURL: releaseSrv.URL + "/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip",
	})
	require.ErrorIs(t, err, ErrCoreInstallSHA256Mismatch)
	assert.Empty(t, fakeClient.uploadParams, "agent upload must never be called on SHA-256 mismatch")
	entries, err := os.ReadDir(stagingBase)
	require.NoError(t, err)
	assert.Empty(t, entries, "staging temp directory must be cleaned up on SHA-256 mismatch")

	// 2. Oversized artifact (> 64 MiB) rejected fail-closed.
	_, err = syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    zipSHA,
		Delivery:  CoreInstallDeliveryProxyViaCP,
		SourceURL: releaseSrv.URL + "/XTLS/Xray-core/releases/download/v25.5.1/huge.zip",
	})
	require.ErrorIs(t, err, ErrCoreInstallArtifactTooLarge)
	assert.Empty(t, fakeClient.uploadParams)

	// 3. Valid ZIP downloaded, SHA-256 verified, streamed as format=zip, temp dir cleaned up.
	res, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    zipSHA,
		Delivery:  CoreInstallDeliveryProxyViaCP,
		SourceURL: releaseSrv.URL + "/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip",
		Reinstall: true,
	})
	require.NoError(t, err)
	assert.Equal(t, CoreInstallDeliveryProxyViaCP, res.Delivery)
	require.Len(t, fakeClient.uploadParams, 1)
	assert.Equal(t, proto.CoreInstallFormatZip, fakeClient.uploadParams[0].Format)
	assert.Equal(t, zipSHA, fakeClient.uploadParams[0].SHA256)
	assert.True(t, fakeClient.uploadParams[0].Reinstall)
	assert.Equal(t, zipPayload, fakeClient.uploadedBodies[0])
	entries, err = os.ReadDir(stagingBase)
	require.NoError(t, err)
	assert.Empty(t, entries, "staging temp directory must be cleaned up after upload")

	// 4. Valid raw ELF binary inferred as format=binary.
	_, err = syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    elfSHA,
		Delivery:  CoreInstallDeliveryProxyViaCP,
		SourceURL: releaseSrv.URL + "/XTLS/Xray-core/releases/download/v25.5.1/xray-raw",
	})
	require.NoError(t, err)
	require.Len(t, fakeClient.uploadParams, 2)
	assert.Equal(t, proto.CoreInstallFormatBinary, fakeClient.uploadParams[1].Format)
	assert.Equal(t, elfPayload, fakeClient.uploadedBodies[1])
}

func TestCPDownloadSSRFAndRedirectProtection(t *testing.T) {
	t.Parallel()
	syncer, _, _, _ := newTestCoreInstallerSyncer(t, nil)

	// SSRF dialer blocks loopback, private, link-local, CGNAT, multicast, ULA, NAT64, non-443 port, and private DNS resolutions.
	blockedDialTargets := []string{
		"127.0.0.1:443",
		"[::1]:443",
		"10.0.0.5:443",
		"172.16.0.1:443",
		"192.168.1.10:443",
		"169.254.169.254:443",
		"100.64.0.1:443",
		"224.0.0.1:443",
		"[fd00:db8::1]:443",
		"[fe80::1]:443",
		"[64:ff9b::198.51.100.1]:443",
		"github.com:8443",
		"localhost:443",
		"metadata.internal:443",
	}
	for _, target := range blockedDialTargets {
		_, err := syncer.safeCPDownloadDialContext(context.Background(), "tcp", target)
		require.Error(t, err, "expected SSRF dialer to block %s", target)
	}

	// DNS returning a private IP alongside a public IP must still fail closed.
	syncer.coreInstaller.download.lookupIP = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{
			netip.MustParseAddr("198.51.100.20"),
			netip.MustParseAddr("10.250.0.1"),
		}, nil
	}
	_, err := syncer.safeCPDownloadDialContext(context.Background(), "tcp", "github.com:443")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ssrf blocked")

	// Redirect policy checks.
	makeVia := func(n int) []*http.Request {
		out := make([]*http.Request, n)
		for i := range out {
			out[i], _ = http.NewRequest(http.MethodGet, "https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip", nil)
		}
		return out
	}

	okRedirect, _ := url.Parse("https://objects.githubusercontent.com/github-production-release-asset/xray.zip")
	require.NoError(t, validateCPDownloadRedirect(okRedirect, makeVia(5), false, false))
	require.Error(t, validateCPDownloadRedirect(okRedirect, makeVia(6), false, false), "6th redirect must fail")

	badRedirects := []string{
		"http://objects.githubusercontent.com/xray.zip",
		"https://evil.example.com/xray.zip",
		"https://objects.githubusercontent.com:8443/xray.zip",
		"https://user:pass@objects.githubusercontent.com/xray.zip",
		"https://127.0.0.1/xray.zip",
		"https://githubusercontent.com/xray.zip",
	}
	for _, raw := range badRedirects {
		u, perr := url.Parse(raw)
		require.NoError(t, perr)
		require.Error(t, validateCPDownloadRedirect(u, makeVia(1), false, false), "expected redirect %s to be blocked", raw)
	}
}

func TestGetNodeCoreInstallStatusRefreshesRuntimeAndDeduplicatesSSE(t *testing.T) {
	t.Parallel()
	var (
		mu      sync.Mutex
		updates []NodeStatusUpdate
	)
	syncer, st, fakeClient, node := newTestCoreInstallerSyncer(t, func(_ context.Context, u NodeStatusUpdate) {
		mu.Lock()
		updates = append(updates, u)
		mu.Unlock()
	})

	// Configure node as xray so last_core_version + core_running update too.
	node.CoreType = core.CoreTypeXray
	require.NoError(t, st.UpdateNode(context.Background(), node))

	fakeClient.coreType = core.CoreTypeXray
	fakeClient.coreVersion = "25.5.1"
	fakeClient.running = true
	fakeClient.installedCores = []proto.InstalledCoreInfo{
		{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1", ServiceActive: true, Managed: true},
	}
	fakeClient.statusResp = &proto.InstallCoreStatusResponse{
		JobID:       "inst-done-42",
		CoreType:    proto.CoreTypeXray,
		State:       proto.CoreInstallStateSucceeded,
		Version:     "v25.5.1",
		ProgressPct: 100,
	}

	got, err := syncer.GetNodeCoreInstallStatus(context.Background(), node.ID)
	require.NoError(t, err)
	assert.Equal(t, proto.CoreInstallStateSucceeded, got.State)

	refreshed, err := st.GetNodeByID(context.Background(), node.ID)
	require.NoError(t, err)
	assert.Equal(t, "25.5.1", refreshed.LastCoreVersion)
	assert.Equal(t, "25.5.1", refreshed.LastXrayVersion)
	assert.True(t, refreshed.CoreRunning)
	assert.Equal(t, "0.6.0", refreshed.AgentVersion)
	var installed []proto.InstalledCoreInfo
	require.NoError(t, json.Unmarshal([]byte(refreshed.InstalledCoresJSON), &installed))
	require.Len(t, installed, 1)
	assert.True(t, installed[0].Managed)
	assert.Equal(t, "25.5.1", installed[0].Version)

	// Polling the same completed job_id a second time must not spam duplicate SSE events.
	_, err = syncer.GetNodeCoreInstallStatus(context.Background(), node.ID)
	require.NoError(t, err)

	mu.Lock()
	assert.Len(t, updates, 1)
	assert.Equal(t, "25.5.1", updates[0].LastXrayVersion)
	assert.True(t, updates[0].XrayUp)
	mu.Unlock()
}

type e2eStubHostInfo struct {
	resp proto.HostInfoResponse
}

func (s e2eStubHostInfo) Collect(context.Context) (proto.HostInfoResponse, error) {
	return s.resp, nil
}

func TestClusterSyncerCoreInstallProxyViaCPAndDirectEndToEndMTLS(t *testing.T) {
	t.Parallel()
	rawTmp := t.TempDir()
	tmp, err := filepath.EvalSymlinks(rawTmp)
	require.NoError(t, err)

	// 1. Build a valid ZIP containing an executable fake xray binary.
	fakeXrayScript := "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then\n  echo \"Xray 25.5.1 (Xray, Penetrates Everything.)\"\n  exit 0\nfi\nexit 0\n"
	zipBytes := buildTestXrayZip(t, fakeXrayScript)
	zipSHA := sha256HexBytes(zipBytes)

	releaseSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(zipBytes)
			return
		}
		http.NotFound(w, r)
	}))
	defer releaseSrv.Close()
	tr, ok := releaseSrv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	releaseTLS := tr.TLSClientConfig.Clone()
	releaseTLS.MinVersion = tls.VersionTLS12

	// 2. Initialize real mTLS PKI.
	caBundle, err := pki.InitCA()
	require.NoError(t, err)
	clientBundle, err := pki.IssueClientCert(caBundle, pki.WithCommonName("waygated-control-plane"))
	require.NoError(t, err)
	nodeBundle, err := pki.IssueNodeCert(caBundle, "e2e-installer", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)

	// 3. Configure real agent.CoreController + real agent.CoreInstaller + real mTLS agent.Server.
	agentDir := filepath.Join(tmp, "agent")
	coresDir := filepath.Join(agentDir, "cores")
	require.NoError(t, os.MkdirAll(agentDir, 0o700))
	require.NoError(t, os.Chmod(agentDir, 0o700))

	xrayRunner, err := agent.NewExecXrayRunner(agent.ExecXrayRunnerConfig{
		CoresDir: coresDir,
	})
	require.NoError(t, err)

	ctrl, err := agent.NewCoreController(agent.CoreControllerConfig{
		InitialCoreType:  proto.CoreTypeNone,
		StatePath:        filepath.Join(agentDir, "core-state.json"),
		CoresDir:         coresDir,
		XrayRunner:       xrayRunner,
		XrayConfigPath:   filepath.Join(agentDir, "xray.json"),
		XrayLastGoodPath: filepath.Join(agentDir, "xray.lastgood.json"),
		XrayTempBaseDir:  agentDir,
	})
	require.NoError(t, err)

	installer, err := agent.NewCoreInstaller(agent.CoreInstallerConfig{
		CoresDir:             coresDir,
		XrayConfigPath:       filepath.Join(agentDir, "xray.json"),
		SwapHooks:            ctrl,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    releaseTLS,
		DownloadURLValidator: func(*url.URL) error { return nil },
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	serverTLS, err := pki.ServerTLSConfig(caBundle.CertPEM, nodeBundle.CertPEM, nodeBundle.KeyPEM, "waygated-control-plane")
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	agentSrv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:    ln.Addr().String(),
		Role:          "node",
		AgentVersion:  "0.9.0-e2e",
		TLSConfig:     serverTLS,
		CoreManager:   ctrl,
		CoreInstaller: installer,
		HostInfo: e2eStubHostInfo{
			resp: proto.HostInfoResponse{
				Hostname: "e2e-node.example.com",
				OS:       "linux",
				Arch:     "amd64",
			},
		},
	})
	require.NoError(t, err)

	agentCtx, cancelAgent := context.WithCancel(context.Background())
	agentDone := make(chan struct{})
	go func() {
		defer close(agentDone)
		_ = agentSrv.Serve(agentCtx, ln)
	}()
	t.Cleanup(func() {
		cancelAgent()
		<-agentDone
	})

	// 4. Wire real ClusterSyncer + MTLSClientFactory + PostgreSQL Store.
	st, box := openAgentFirstTestStoreAndBox(t)

	factory, err := NewMTLSClientFactory(caBundle.CertPEM, clientBundle.CertPEM, clientBundle.KeyPEM, 10*time.Second)
	require.NoError(t, err)
	t.Cleanup(factory.Close)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		AgentTimeout:  10 * time.Second,
	})
	require.NoError(t, err)
	syncer.coreInstaller.download = coreDownloadHooks{
		allowPrivate: true,
		tlsConfig:    releaseTLS,
		urlValidator: func(*url.URL) error { return nil },
		tempDir:      filepath.Join(tmp, "cp-staging"),
		timeout:      15 * time.Second,
	}
	require.NoError(t, os.MkdirAll(syncer.coreInstaller.download.tempDir, 0o700))

	node := &store.Node{
		Name:             "e2e-installer",
		AgentAddr:        ln.Addr().String(),
		CoreType:         core.CoreTypeNone,
		CoreConfigJSON:   "{}",
		ConfigMode:       core.ConfigModeManaged,
		Enabled:          true,
		ClientTransport:  "xhttp",
		TransitTransport: "xhttp",
		RealityMode:      "self_steal",
	}
	require.NoError(t, st.CreateNode(context.Background(), node))

	releaseURL := releaseSrv.URL + "/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"

	// 5. Execute proxy_via_cp E2E: waygated downloads -> verifies SHA-256 -> streams over mTLS -> real agent installs.
	res, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    zipSHA,
		Delivery:  CoreInstallDeliveryProxyViaCP,
		SourceURL: releaseURL,
	})
	require.NoError(t, err)
	assert.Equal(t, CoreInstallDeliveryProxyViaCP, res.Delivery)
	assert.NotEmpty(t, res.JobID)

	require.Eventually(t, func() bool {
		stResp, serr := syncer.GetNodeCoreInstallStatus(context.Background(), node.ID)
		return serr == nil && stResp.State == proto.CoreInstallStateSucceeded
	}, 10*time.Second, 25*time.Millisecond)

	// Verify managed binary symlink on disk and refreshed DB installed_cores.
	currentPath, ok := agent.ResolveManagedXrayBinary(coresDir)
	require.True(t, ok, "managed xray current symlink should resolve")
	target, err := os.Readlink(currentPath)
	require.NoError(t, err)
	assert.Equal(t, "versions/v25.5.1/xray", target)

	dbNode, err := st.GetNodeByID(context.Background(), node.ID)
	require.NoError(t, err)
	var installed []proto.InstalledCoreInfo
	require.NoError(t, json.Unmarshal([]byte(dbNode.InstalledCoresJSON), &installed))
	var foundXray *proto.InstalledCoreInfo
	for i := range installed {
		if installed[i].Type == proto.CoreTypeXray {
			foundXray = &installed[i]
			break
		}
	}
	require.NotNil(t, foundXray, "installed_cores should include newly installed xray")
	assert.True(t, foundXray.Available)
	assert.True(t, foundXray.Managed)
	assert.Equal(t, "25.5.1", foundXray.Version)

	// 6. Installing same version with reinstall=false returns 409 version_already_installed.
	_, err = syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    zipSHA,
		Delivery:  CoreInstallDeliveryDirect,
		SourceURL: releaseURL,
		Reinstall: false,
	})
	require.ErrorIs(t, err, ErrCoreVersionAlreadyInstalled)

	// 7. Reinstalling same version in direct mode with reinstall=true succeeds E2E.
	resDirect, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    zipSHA,
		Delivery:  CoreInstallDeliveryDirect,
		SourceURL: releaseURL,
		Reinstall: true,
	})
	require.NoError(t, err)
	assert.Equal(t, CoreInstallDeliveryDirect, resDirect.Delivery)
	assert.NotEqual(t, res.JobID, resDirect.JobID)

	require.Eventually(t, func() bool {
		stResp, serr := syncer.GetNodeCoreInstallStatus(context.Background(), node.ID)
		return serr == nil && stResp.JobID == resDirect.JobID && stResp.State == proto.CoreInstallStateSucceeded
	}, 10*time.Second, 25*time.Millisecond)
}
