package sync

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

// AgentClient is the minimal mTLS RPC interface satisfied by *proto.AgentClient.
type AgentClient interface {
	Health(ctx context.Context) (*proto.HealthResponse, error)
	Metrics(ctx context.Context) (*proto.MetricsResponse, error)
	GetHostInfo(ctx context.Context) (*proto.HostInfoResponse, error)
	ApplyConfig(ctx context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error)
	SyncUsers(ctx context.Context, req *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error)
	ProbeUpstream(ctx context.Context, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error)
	RestartXray(ctx context.Context) (*proto.RestartResponse, error)
	CloseIdleConnections()
}

// TransitProbeClient is an optional AgentClient extension satisfied by *proto.AgentClient
// for executing active Relay -> Exit transit reachability probes.
type TransitProbeClient interface {
	ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error)
}

// CoreAgentClient is an optional AgentClient extension satisfied by *proto.AgentClient
// for multi-core config management, dry-run validation, and core restart.
type CoreAgentClient interface {
	GetCoreConfig(ctx context.Context) (*proto.GetCoreConfigResponse, error)
	ApplyCoreConfig(ctx context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error)
	ValidateCoreConfig(ctx context.Context, req *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error)
	RestartCore(ctx context.Context, req *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error)
}

// CoreLifecycleClient is an optional AgentClient extension satisfied by *proto.AgentClient
// for dynamic core activation and stopping in agent-first mode.
type CoreLifecycleClient interface {
	ActivateCore(ctx context.Context, req *proto.ActivateCoreRequest) (*proto.ActivateCoreResponse, error)
	StopCore(ctx context.Context) (*proto.StopCoreResponse, error)
}

// CoreInstallerAgentClient is an optional AgentClient extension satisfied by *proto.AgentClient
// for non-root core binary installation, streaming artifact upload, and install status polling.
type CoreInstallerAgentClient interface {
	InstallCore(ctx context.Context, req *proto.InstallCoreRequest) (*proto.InstallCoreResponse, error)
	InstallCoreUpload(ctx context.Context, params proto.InstallCoreUploadParams, body io.Reader) (*proto.InstallCoreResponse, error)
	GetCoreInstallStatus(ctx context.Context) (*proto.InstallCoreStatusResponse, error)
}

// MirrorAgentClient is an optional AgentClient extension satisfied by *proto.AgentClient
// for reconciling HTTPS subscription mirror listeners and ephemeral ACME challenges on waygate-agent.
type MirrorAgentClient interface {
	SyncMirrors(ctx context.Context, req *proto.SyncMirrorsRequest) (*proto.SyncMirrorsResponse, error)
	SetMirrorACMEChallenge(ctx context.Context, req *proto.MirrorACMEChallengeRequest) (*proto.MirrorACMEChallengeResponse, error)
}

// MirrorCacheInvalidatorClient is an optional AgentClient extension satisfied by *proto.AgentClient
// for pushing immediate subscription token stale-cache evictions to mirror agents.
type MirrorCacheInvalidatorClient interface {
	InvalidateMirrorCache(ctx context.Context, req *proto.InvalidateMirrorCacheRequest) (*proto.InvalidateMirrorCacheResponse, error)
}

// TLSCertAgentClient is an optional AgentClient extension satisfied by *proto.AgentClient
// for syncing control-plane-managed node TLS certificates onto waygate-agent.
type TLSCertAgentClient interface {
	SyncTLSCerts(ctx context.Context, req *proto.SyncTLSCertsRequest) (*proto.SyncTLSCertsResponse, error)
}

// ConnectionCloserClient is an optional AgentClient extension for terminating active
// client connections by subscription email (e.g. sing-box clash_api DELETE /connections).
type ConnectionCloserClient interface {
	CloseConnections(ctx context.Context, req *proto.CloseConnectionsRequest) (*proto.CloseConnectionsResponse, error)
}

// AgentClientFactory constructs or retrieves an AgentClient for a cluster node.
type AgentClientFactory interface {
	ClientForNode(node store.Node) (AgentClient, error)
}

var (
	_ AgentClient                  = (*proto.AgentClient)(nil)
	_ TLSCertAgentClient           = (*proto.AgentClient)(nil)
	_ TransitProbeClient           = (*proto.AgentClient)(nil)
	_ CoreAgentClient              = (*proto.AgentClient)(nil)
	_ CoreLifecycleClient          = (*proto.AgentClient)(nil)
	_ CoreInstallerAgentClient     = (*proto.AgentClient)(nil)
	_ MirrorCacheInvalidatorClient = (*proto.AgentClient)(nil)
	_ AgentClient                  = (*managedAgentClient)(nil)
	_ TLSCertAgentClient           = (*managedAgentClient)(nil)
	_ TransitProbeClient           = (*managedAgentClient)(nil)
	_ CoreAgentClient              = (*managedAgentClient)(nil)
	_ CoreLifecycleClient          = (*managedAgentClient)(nil)
	_ CoreInstallerAgentClient     = (*managedAgentClient)(nil)
	_ MirrorAgentClient            = (*managedAgentClient)(nil)
	_ MirrorCacheInvalidatorClient = (*managedAgentClient)(nil)
	_ ConnectionCloserClient       = (*managedAgentClient)(nil)
	_ AgentClientFactory           = (*MTLSClientFactory)(nil)
)

// ErrPeerCertRevoked indicates a direct-mode agent presented a revoked mTLS certificate.
var ErrPeerCertRevoked = errors.New("sync: peer mTLS certificate is revoked")

// managedAgentClient wraps *proto.AgentClient to add:
//  1. Per-node cancellable RPC contexts canceled immediately on cert revocation or eviction.
//  2. Optional gzip request/response compression with strict decompressed size bounds.
//  3. Raised 32 MiB response/payload ceilings for core config, metrics, and live user sync.
//  4. POST /agent/v1/core/connections/close support for sing-box session revocation.
type managedAgentClient struct {
	base           *proto.AgentClient
	baseURL        string
	scaleClient    *http.Client
	scaleTransport *http.Transport
	nodeCtx        context.Context
	nodeCancel     context.CancelCauseFunc
}

func newManagedAgentClient(baseURL string, tlsCfg *tls.Config, timeout time.Duration) (*managedAgentClient, error) {
	base, err := proto.NewAgentClient(baseURL, tlsCfg, timeout)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	dialTimeout := min(timeout, 5*time.Second)
	scaleTransport := &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   dialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig:       tlsCfg.Clone(),
		TLSHandshakeTimeout:   dialTimeout,
		ResponseHeaderTimeout: timeout,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
	}
	scaleClient := &http.Client{
		Transport: scaleTransport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not allowed for agent API")
		},
	}
	nodeCtx, nodeCancel := context.WithCancelCause(context.Background())
	return &managedAgentClient{
		base:           base,
		baseURL:        strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		scaleClient:    scaleClient,
		scaleTransport: scaleTransport,
		nodeCtx:        nodeCtx,
		nodeCancel:     nodeCancel,
	}, nil
}

func (c *managedAgentClient) bindContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := context.Cause(c.nodeCtx); err != nil {
		canceled, cancel := context.WithCancelCause(ctx)
		cancel(err)
		return canceled, func() {}
	}
	bound, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(c.nodeCtx, func() {
		cancel(context.Cause(c.nodeCtx))
	})
	return bound, func() {
		stop()
		cancel(nil)
	}
}

func (c *managedAgentClient) revokeAndClose(cause error) {
	if c == nil {
		return
	}
	if cause == nil {
		cause = fmt.Errorf("%w: agent client evicted", context.Canceled)
	}
	c.nodeCancel(cause)
	c.CloseIdleConnections()
}

func (c *managedAgentClient) CloseIdleConnections() {
	if c == nil {
		return
	}
	if c.base != nil {
		c.base.CloseIdleConnections()
	}
	if c.scaleTransport != nil {
		c.scaleTransport.CloseIdleConnections()
	}
}

func (c *managedAgentClient) buildJSONRequest(
	ctx context.Context,
	method, path string,
	reqBody any,
	headers map[string]string,
) (*http.Request, error) {
	var (
		bodyReader io.Reader
		gzippedReq bool
	)
	if reqBody != nil {
		encoded, err := json.Marshal(reqBody)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to encode request", proto.ErrInvalidRequest)
		}
		if len(encoded) >= proto.DefaultGzipThresholdBytes {
			if compressed, cerr := proto.EncodeGzip(encoded); cerr == nil && len(compressed) < len(encoded) {
				encoded = compressed
				gzippedReq = true
			}
		}
		bodyReader = bytes.NewReader(encoded)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("sync: build agent request %s %s failed", method, path)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Accept-Encoding", "gzip")
	if reqBody != nil {
		httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
		if gzippedReq {
			httpReq.Header.Set("Content-Encoding", "gzip")
		}
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}
	return httpReq, nil
}

func decodeAgentHTTPResponse(resp *http.Response, maxRespBytes int64, dst any) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var env proto.ErrorResponse
		if derr := proto.DecodeStrictResponse(resp, &env, 16<<10); derr == nil && (env.Code != "" || env.Error != "") {
			return &proto.APIError{StatusCode: resp.StatusCode, Code: env.Code, Message: env.Error}
		}
		return &proto.APIError{StatusCode: resp.StatusCode, Code: "http_error", Message: http.StatusText(resp.StatusCode)}
	}
	return proto.DecodeStrictResponse(resp, dst, maxRespBytes)
}

func (c *managedAgentClient) doJSON(
	ctx context.Context,
	method, path string,
	reqBody any,
	headers map[string]string,
	maxRespBytes int64,
	dst any,
) error {
	boundCtx, cancel := c.bindContext(ctx)
	defer cancel()
	if err := context.Cause(c.nodeCtx); err != nil {
		return err
	}
	httpReq, err := c.buildJSONRequest(boundCtx, method, path, reqBody, headers)
	if err != nil {
		return err
	}
	resp, err := c.scaleClient.Do(httpReq)
	if err != nil {
		if cause := context.Cause(c.nodeCtx); cause != nil {
			return cause
		}
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
		_ = resp.Body.Close()
	}()
	return decodeAgentHTTPResponse(resp, maxRespBytes, dst)
}

func (c *managedAgentClient) Health(ctx context.Context) (*proto.HealthResponse, error) {
	var resp proto.HealthResponse
	headers := map[string]string{
		proto.HeaderIncludeBuildTags: "1",
		proto.HeaderIncludeHostIPs:   "1",
		proto.HeaderIncludeUsersHash: "1",
	}
	if err := c.doJSON(ctx, http.MethodGet, proto.PathHealth, nil, headers, proto.DefaultMaxBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) Metrics(ctx context.Context) (*proto.MetricsResponse, error) {
	var resp proto.MetricsResponse
	headers := map[string]string{
		proto.HeaderTrafficMode:      proto.TrafficAccountingModeCumulative,
		proto.HeaderIncludeBuildTags: "1",
	}
	if err := c.doJSON(ctx, http.MethodGet, proto.PathMetrics, nil, headers, proto.MaxCoreConfigBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) GetHostInfo(ctx context.Context) (*proto.HostInfoResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.GetHostInfo(bctx)
}

func (c *managedAgentClient) ApplyConfig(ctx context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	if req == nil || len(bytes.TrimSpace(req.ConfigJSON)) == 0 || !json.Valid(req.ConfigJSON) {
		return nil, fmt.Errorf("%w: valid config_json is required", proto.ErrInvalidRequest)
	}
	var resp proto.ApplyConfigResponse
	if err := c.doJSON(ctx, http.MethodPut, proto.PathXrayConfig, req, nil, proto.MaxCoreConfigBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) SyncUsers(ctx context.Context, req *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: sync users request is required", proto.ErrInvalidRequest)
	}
	var resp proto.SyncUsersResponse
	if err := c.doJSON(ctx, http.MethodPost, proto.PathXrayUsersSync, req, nil, proto.MaxCoreConfigBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) CloseConnections(ctx context.Context, req *proto.CloseConnectionsRequest) (*proto.CloseConnectionsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: close connections request is required", proto.ErrInvalidRequest)
	}
	var resp proto.CloseConnectionsResponse
	if err := c.doJSON(ctx, http.MethodPost, proto.PathCoreConnectionsClose, req, nil, proto.DefaultMaxBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) ProbeUpstream(ctx context.Context, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.ProbeUpstream(bctx, req)
}

func (c *managedAgentClient) RestartXray(ctx context.Context) (*proto.RestartResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.RestartXray(bctx)
}

func (c *managedAgentClient) GetCoreConfig(ctx context.Context) (*proto.GetCoreConfigResponse, error) {
	var resp proto.GetCoreConfigResponse
	if err := c.doJSON(ctx, http.MethodGet, proto.PathCoreConfig, nil, nil, proto.MaxCoreConfigBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) ApplyCoreConfig(ctx context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	if req == nil || strings.TrimSpace(req.Config) == "" {
		return nil, fmt.Errorf("%w: non-empty config is required", proto.ErrInvalidRequest)
	}
	if strings.TrimSpace(req.ExpectedHash) == "" {
		return nil, fmt.Errorf("%w: expected_hash is required", proto.ErrInvalidRequest)
	}
	var resp proto.ApplyCoreConfigResponse
	if err := c.doJSON(ctx, http.MethodPut, proto.PathCoreConfig, req, nil, proto.MaxCoreConfigBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) ValidateCoreConfig(ctx context.Context, req *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error) {
	if req == nil || strings.TrimSpace(req.Config) == "" {
		return nil, fmt.Errorf("%w: non-empty config is required", proto.ErrInvalidRequest)
	}
	var resp proto.ValidateCoreConfigResponse
	if err := c.doJSON(ctx, http.MethodPost, proto.PathCoreValidate, req, nil, proto.MaxCoreConfigBodyBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *managedAgentClient) RestartCore(ctx context.Context, req *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.RestartCore(bctx, req)
}

func (c *managedAgentClient) ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.ProbeTransit(bctx, req)
}

func (c *managedAgentClient) ActivateCore(ctx context.Context, req *proto.ActivateCoreRequest) (*proto.ActivateCoreResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.ActivateCore(bctx, req)
}

func (c *managedAgentClient) StopCore(ctx context.Context) (*proto.StopCoreResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.StopCore(bctx)
}

func (c *managedAgentClient) InstallCore(ctx context.Context, req *proto.InstallCoreRequest) (*proto.InstallCoreResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.InstallCore(bctx, req)
}

func (c *managedAgentClient) InstallCoreUpload(ctx context.Context, params proto.InstallCoreUploadParams, body io.Reader) (*proto.InstallCoreResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.InstallCoreUpload(bctx, params, body)
}

func (c *managedAgentClient) GetCoreInstallStatus(ctx context.Context) (*proto.InstallCoreStatusResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.GetCoreInstallStatus(bctx)
}

func (c *managedAgentClient) SyncMirrors(ctx context.Context, req *proto.SyncMirrorsRequest) (*proto.SyncMirrorsResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.SyncMirrors(bctx, req)
}

func (c *managedAgentClient) SetMirrorACMEChallenge(ctx context.Context, req *proto.MirrorACMEChallengeRequest) (*proto.MirrorACMEChallengeResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.SetMirrorACMEChallenge(bctx, req)
}

func (c *managedAgentClient) InvalidateMirrorCache(ctx context.Context, req *proto.InvalidateMirrorCacheRequest) (*proto.InvalidateMirrorCacheResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.InvalidateMirrorCache(bctx, req)
}

func (c *managedAgentClient) SyncTLSCerts(ctx context.Context, req *proto.SyncTLSCertsRequest) (*proto.SyncTLSCertsResponse, error) {
	bctx, cancel := c.bindContext(ctx)
	defer cancel()
	return c.base.SyncTLSCerts(bctx, req)
}

type cachedAgentClient struct {
	nodeID int64
	client *managedAgentClient
}

// MTLSClientFactory builds and caches strict TLS 1.3 mTLS proto.AgentClient instances
// backed by pre-parsed internal/pki client credentials (or a hot-reloadable
// pki.ClientTLSReloader) without retaining raw key PEM bytes.
type MTLSClientFactory struct {
	timeout time.Duration

	mu                 sync.Mutex
	caPool             *x509.CertPool
	caCerts            []*x509.Certificate
	clientCert         tls.Certificate
	reloader           *pki.ClientTLSReloader
	loadedGen          uint64
	isCertRevoked      func(ctx context.Context, serialHex string) (bool, error)
	onPeerCertObserved func(nodeID int64, serialHex string, expiresAt time.Time)
	clients            map[string]cachedAgentClient
}

// SetRevocationChecker configures a live peer certificate revocation check enforced inside
// tls.Config.VerifyConnection on every direct-mode mTLS handshake, and resets cached clients.
func (f *MTLSClientFactory) SetRevocationChecker(fn func(ctx context.Context, serialHex string) (bool, error)) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isCertRevoked = fn
	f.resetClientsLocked()
}

// SetOnPeerCertObserved configures an optional callback invoked after a direct-mode mTLS
// handshake succeeds (and passes revocation checks) with the observed peer certificate's
// normalized lowercase hex serial and UTC expiry timestamp.
func (f *MTLSClientFactory) SetOnPeerCertObserved(fn func(nodeID int64, serialHex string, expiresAt time.Time)) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onPeerCertObserved = fn
	f.resetClientsLocked()
}

func attachPeerCertVerifyConnection(
	tlsCfg *tls.Config,
	nodeID int64,
	checker func(ctx context.Context, serialHex string) (bool, error),
	onObserved func(nodeID int64, serialHex string, expiresAt time.Time),
	timeout time.Duration,
) {
	if tlsCfg == nil || (checker == nil && (onObserved == nil || nodeID <= 0)) {
		return
	}
	checkTimeout := timeout
	if checkTimeout <= 0 || checkTimeout > 5*time.Second {
		checkTimeout = 5 * time.Second
	}
	prevVerify := tlsCfg.VerifyConnection
	if checker != nil {
		tlsCfg.SessionTicketsDisabled = true
	}
	tlsCfg.VerifyConnection = func(cs tls.ConnectionState) error {
		if prevVerify != nil {
			if err := prevVerify(cs); err != nil {
				return err
			}
		}
		leaf, serialHex, err := extractPeerLeafSerial(cs, checker != nil)
		if err != nil || leaf == nil {
			return err
		}
		if err := checkPeerCertRevocation(checker, serialHex, checkTimeout); err != nil {
			return err
		}
		if onObserved != nil && nodeID > 0 {
			onObserved(nodeID, serialHex, leaf.NotAfter.UTC())
		}
		return nil
	}
}

func extractPeerLeafSerial(cs tls.ConnectionState, required bool) (*x509.Certificate, string, error) {
	if len(cs.PeerCertificates) == 0 || cs.PeerCertificates[0].SerialNumber == nil {
		if required {
			return nil, "", fmt.Errorf("%w: missing peer certificate serial", ErrPeerCertRevoked)
		}
		return nil, "", nil
	}
	leaf := cs.PeerCertificates[0]
	serialHex := strings.TrimLeft(strings.ToLower(leaf.SerialNumber.Text(16)), "0")
	if serialHex == "" {
		if required {
			return nil, "", fmt.Errorf("%w: empty peer certificate serial", ErrPeerCertRevoked)
		}
		return nil, "", nil
	}
	return leaf, serialHex, nil
}

func checkPeerCertRevocation(
	checker func(ctx context.Context, serialHex string) (bool, error),
	serialHex string,
	timeout time.Duration,
) error {
	if checker == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	revoked, err := checker(ctx, serialHex)
	cancel()
	if err != nil {
		return fmt.Errorf("sync: certificate revocation check failed: %w", err)
	}
	if revoked {
		return fmt.Errorf("%w: serial %s", ErrPeerCertRevoked, serialHex)
	}
	return nil
}

// NewMTLSClientFactory validates and parses PEM material via pki.ParseClientCertificate
// (zeroing its internal private key PEM copy) and returns a factory that enforces
// strict TLS 1.3 mTLS and server SAN verification for cluster agent addresses.
func NewMTLSClientFactory(caCertPEM, clientCertPEM, clientKeyPEM []byte, timeout time.Duration) (*MTLSClientFactory, error) {
	caPool, clientCert, err := pki.ParseClientCertificate(caCertPEM, clientCertPEM, clientKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("sync: invalid mTLS client credentials: %w", err)
	}
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	return &MTLSClientFactory{
		timeout:    timeout,
		caPool:     caPool,
		caCerts:    parseCACertsBestEffort(caCertPEM),
		clientCert: clientCert,
		clients:    make(map[string]cachedAgentClient),
	}, nil
}

// NewMTLSClientFactoryFromFiles loads CA and client cert/key PEM files safely via
// internal/pki (refusing symlinks and private key permissions > 0600), parses them,
// and securely zeroes the raw key PEM buffer before returning.
func NewMTLSClientFactoryFromFiles(caCertPath, clientCertPath, clientKeyPath string, timeout time.Duration) (*MTLSClientFactory, error) {
	caPEM, err := pki.LoadCertPEM(caCertPath)
	if err != nil {
		return nil, fmt.Errorf("sync: load CA cert: %w", err)
	}
	certPEM, err := pki.LoadCertPEM(clientCertPath)
	if err != nil {
		return nil, fmt.Errorf("sync: load client cert: %w", err)
	}
	keyPEM, err := pki.LoadKeyPEM(clientKeyPath)
	if err != nil {
		return nil, fmt.Errorf("sync: load client key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)
	return NewMTLSClientFactory(caPEM, certPEM, keyPEM, timeout)
}

// NewMTLSClientFactoryFromReloader constructs an MTLSClientFactory backed by a
// hot-reloadable pki.ClientTLSReloader. Whenever the reloader's generation advances,
// cached agent clients are evicted and rebuilt using the rotated TLS credentials.
func NewMTLSClientFactoryFromReloader(reloader *pki.ClientTLSReloader, timeout time.Duration) (*MTLSClientFactory, error) {
	if reloader == nil {
		return nil, fmt.Errorf("%w: client TLS reloader is required", ErrInvalidConfig)
	}
	gen := reloader.Generation()
	if gen == 0 {
		return nil, fmt.Errorf("%w: client TLS reloader has no loaded credentials", ErrInvalidConfig)
	}
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	return &MTLSClientFactory{
		timeout:   timeout,
		reloader:  reloader,
		loadedGen: gen,
		clients:   make(map[string]cachedAgentClient),
	}, nil
}

// ClientForNode returns a cached or newly constructed mTLS *proto.AgentClient for node.
func (f *MTLSClientFactory) ClientForNode(node store.Node) (AgentClient, error) {
	if f == nil {
		return nil, fmt.Errorf("%w: mTLS client factory is nil", ErrInvalidConfig)
	}
	baseURL, serverName, err := normalizeAgentAddr(node.AgentAddr)
	if err != nil {
		return nil, fmt.Errorf("sync: node %q agent_addr: %w", node.Name, err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.reloader != nil {
		gen := f.reloader.Generation()
		if gen != f.loadedGen {
			f.resetClientsLocked()
			f.loadedGen = gen
		}
		if existing, ok := f.lookupOrEvictClientLocked(baseURL, node.ID); ok {
			return existing, nil
		}
		tlsCfg, cfgGen, err := f.reloader.ClientTLSConfig(serverName)
		if err != nil {
			return nil, fmt.Errorf("sync: load client TLS config for node %q: %w", node.Name, err)
		}
		if cfgGen != f.loadedGen {
			f.resetClientsLocked()
			f.loadedGen = cfgGen
		}
		attachPeerCertVerifyConnection(tlsCfg, node.ID, f.isCertRevoked, f.onPeerCertObserved, f.timeout)
		client, err := newManagedAgentClient(baseURL, tlsCfg, f.timeout)
		if err != nil {
			return nil, fmt.Errorf("sync: create agent client for node %q: %w", node.Name, err)
		}
		f.clients[baseURL] = cachedAgentClient{nodeID: node.ID, client: client}
		return client, nil
	}

	if existing, ok := f.lookupOrEvictClientLocked(baseURL, node.ID); ok {
		return existing, nil
	}
	if f.caPool == nil {
		return nil, fmt.Errorf("%w: mTLS client credentials are not loaded", ErrInvalidConfig)
	}

	tlsCfg := pki.ClientTLSConfigFromParsed(f.caPool, f.clientCert, serverName)
	attachPeerCertVerifyConnection(tlsCfg, node.ID, f.isCertRevoked, f.onPeerCertObserved, f.timeout)
	client, err := newManagedAgentClient(baseURL, tlsCfg, f.timeout)
	if err != nil {
		return nil, fmt.Errorf("sync: create agent client for node %q: %w", node.Name, err)
	}
	f.clients[baseURL] = cachedAgentClient{nodeID: node.ID, client: client}
	return client, nil
}

func (f *MTLSClientFactory) lookupOrEvictClientLocked(baseURL string, nodeID int64) (*managedAgentClient, bool) {
	existing, ok := f.clients[baseURL]
	if !ok {
		return nil, false
	}
	if nodeID <= 0 || existing.nodeID == nodeID {
		return existing.client, true
	}
	existing.client.revokeAndClose(fmt.Errorf("%w: node identity changed", context.Canceled))
	delete(f.clients, baseURL)
	return nil, false
}

// Evict cancels active RPC contexts, closes idle connections, and removes any cached
// agent client for addr (accepting either raw node agent_addr or normalized https:// base URL).
func (f *MTLSClientFactory) Evict(addr string) {
	if f == nil {
		return
	}
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return
	}
	var keys []string
	if baseURL, _, err := normalizeAgentAddr(trimmed); err == nil {
		keys = append(keys, baseURL)
	}
	keys = append(keys, trimmed)

	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range keys {
		if entry, ok := f.clients[k]; ok {
			entry.client.revokeAndClose(fmt.Errorf("%w: peer evicted", ErrPeerCertRevoked))
			delete(f.clients, k)
		}
	}
}

// Reset cancels active RPC contexts, closes idle connections, and clears all cached
// agent clients while keeping the currently loaded TLS credentials intact.
func (f *MTLSClientFactory) Reset() {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resetClientsLocked()
}

func (f *MTLSClientFactory) resetClientsLocked() {
	for k, entry := range f.clients {
		entry.client.revokeAndClose(fmt.Errorf("%w: client factory reset", ErrPeerCertRevoked))
		delete(f.clients, k)
	}
}

// Reload validates and parses rotated CA and client cert/key PEM bytes, swaps the
// cached TLS credentials atomically, and resets all cached agent clients so future
// connections present the rotated credentials.
func (f *MTLSClientFactory) Reload(caCertPEM, clientCertPEM, clientKeyPEM []byte) error {
	if f == nil {
		return fmt.Errorf("%w: mTLS client factory is nil", ErrInvalidConfig)
	}
	caPool, clientCert, err := pki.ParseClientCertificate(caCertPEM, clientCertPEM, clientKeyPEM)
	if err != nil {
		return fmt.Errorf("sync: reload mTLS client credentials: %w", err)
	}
	caCerts := parseCACertsBestEffort(caCertPEM)

	f.mu.Lock()
	defer f.mu.Unlock()
	f.caPool = caPool
	f.caCerts = caCerts
	f.clientCert = clientCert
	f.reloader = nil
	f.loadedGen = 0
	f.resetClientsLocked()
	return nil
}

// ReloadFromFiles reloads rotated CA and client cert/key PEM files safely from disk
// (refusing symlinks and key permissions > 0600), securely zeroes the raw key PEM
// bytes, swaps the parsed TLS credentials, and evicts all cached clients.
func (f *MTLSClientFactory) ReloadFromFiles(caCertPath, clientCertPath, clientKeyPath string) error {
	if f == nil {
		return fmt.Errorf("%w: mTLS client factory is nil", ErrInvalidConfig)
	}
	caPEM, err := pki.LoadCertPEM(caCertPath)
	if err != nil {
		return fmt.Errorf("sync: reload CA cert: %w", err)
	}
	certPEM, err := pki.LoadCertPEM(clientCertPath)
	if err != nil {
		return fmt.Errorf("sync: reload client cert: %w", err)
	}
	keyPEM, err := pki.LoadKeyPEM(clientKeyPath)
	if err != nil {
		return fmt.Errorf("sync: reload client key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)
	return f.Reload(caPEM, certPEM, keyPEM)
}

// ReloadReloader reloads the underlying pki.ClientTLSReloader from disk and evicts all
// cached agent clients when a reloader is configured. On reload error, previously valid
// cached credentials remain active.
func (f *MTLSClientFactory) ReloadReloader() error {
	if f == nil {
		return fmt.Errorf("%w: mTLS client factory is nil", ErrInvalidConfig)
	}
	f.mu.Lock()
	reloader := f.reloader
	f.mu.Unlock()
	if reloader == nil {
		return nil
	}
	if err := reloader.Reload(); err != nil {
		return fmt.Errorf("sync: reload mTLS client reloader: %w", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reloader == reloader {
		f.loadedGen = reloader.Generation()
		f.resetClientsLocked()
	}
	return nil
}

// MinExpiryDays returns the minimum remaining validity in days across the loaded
// client certificate and CA certificate(s) relative to now, or nil if unavailable.
func (f *MTLSClientFactory) MinExpiryDays(now time.Time) *float64 {
	if f == nil {
		return nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	f.mu.Lock()
	reloader := f.reloader
	leaf := f.clientCert.Leaf
	caCerts := f.caCerts
	f.mu.Unlock()

	if reloader != nil {
		if reloader.Generation() == 0 {
			return nil
		}
		days := reloader.MinExpiryDays(now)
		if math.IsNaN(days) || math.IsInf(days, 0) {
			return nil
		}
		return &days
	}

	var (
		found   bool
		minDays float64
	)
	consider := func(c *x509.Certificate) {
		if c == nil {
			return
		}
		d := c.NotAfter.Sub(now).Hours() / 24.0
		if math.IsNaN(d) || math.IsInf(d, 0) {
			return
		}
		if !found || d < minDays {
			minDays = d
			found = true
		}
	}
	consider(leaf)
	for _, c := range caCerts {
		consider(c)
	}
	if !found {
		return nil
	}
	return &minDays
}

func parseCACertsBestEffort(caCertPEM []byte) []*x509.Certificate {
	var certs []*x509.Certificate
	rest := caCertPEM
	for len(rest) > 0 {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
			certs = append(certs, cert)
		}
	}
	return certs
}

// Close releases idle keep-alive connections across all cached agent clients.
func (f *MTLSClientFactory) Close() {
	f.Reset()
}

// normalizeAgentAddr validates a node's agent_addr fail-closed.
// Accepted inputs are canonical host:port strings without any URL scheme, where host
// is either a valid literal IPv4/IPv6 address (loopback, RFC 1918, ULA, CGNAT, or
// public — rejecting wildcards, multicast, link-local, zoned, and IPv4-mapped forms)
// or a valid RFC 1123 DNS hostname (normalized to lowercase). Schemes (http://, https://),
// userinfo, paths, queries, fragments, control characters, numeric IP obfuscations,
// and non-canonical ports (leading '+' or '0') are rejected.
func normalizeAgentAddr(raw string) (baseURL string, serverName string, err error) {
	trimmed, err := validateRawAgentAddr(raw)
	if err != nil {
		return "", "", err
	}

	host, portStr, splitErr := net.SplitHostPort(trimmed)
	if splitErr != nil {
		return "", "", errors.New("agent_addr must be host:port")
	}
	if host == "" {
		return "", "", errors.New("agent_addr host is required")
	}
	port, portErr := parseStrictPort(portStr)
	if portErr != nil {
		return "", "", errors.New("agent_addr port must be 1..65535")
	}

	canonHost, err := validateAgentHost(host, trimmed)
	if err != nil {
		return "", "", err
	}

	return "https://" + net.JoinHostPort(canonHost, strconv.Itoa(int(port))), canonHost, nil
}

func validateRawAgentAddr(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw {
		return "", errors.New("agent_addr must be non-empty without surrounding whitespace")
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("agent_addr contains control characters")
		}
	}
	if strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, " \t\r\n/\\?#@%") {
		return "", errors.New("agent_addr must be canonical host:port without scheme, zone, or URL components")
	}
	return trimmed, nil
}

func validateAgentHost(host, raw string) (string, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return "", errors.New("agent_addr zoned IP is forbidden")
		}
		if ip.Is4In6() {
			return "", errors.New("agent_addr IPv4-mapped IPv6 is forbidden")
		}
		if strings.HasPrefix(raw, "[") && ip.Is4() {
			return "", errors.New("agent_addr IPv4 must not be bracketed")
		}
		if ip.Is6() && strings.ContainsRune(host, '.') {
			return "", errors.New("agent_addr IPv6 literal must use canonical hex notation")
		}
		if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
			return "", errors.New("agent_addr cannot be wildcard, link-local, or multicast IP")
		}
		return ip.String(), nil
	}
	if strings.HasPrefix(raw, "[") || strings.ContainsAny(host, ":[]") {
		return "", errors.New("agent_addr host must be a valid literal IP or RFC 1123 DNS hostname")
	}
	return validateAgentDNSName(host)
}

func validateAgentDNSName(host string) (string, error) {
	if len(host) == 0 || len(host) > 253 {
		return "", errors.New("agent_addr hostname length must be 1..253")
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", errors.New("agent_addr hostname must not start or end with '.'")
	}
	// Validate strict ASCII before lowercasing so Unicode case-folding characters
	// such as U+212A (Kelvin sign) cannot normalize into ASCII letters.
	if !allBytesIn(host, isRawAgentDNSHostChar) {
		return "", errors.New("agent_addr hostname contains invalid characters")
	}
	lower := strings.ToLower(host)
	labels := strings.Split(lower, ".")
	allNumeric := true
	for _, lbl := range labels {
		numeric, err := validateAgentDNSLabel(lbl)
		if err != nil {
			return "", err
		}
		if !numeric {
			allNumeric = false
		}
	}
	if allNumeric {
		return "", errors.New("agent_addr numeric IP-like hostnames are forbidden")
	}
	last := labels[len(labels)-1]
	if isNumericAgentDNSLabel(last) || !hasLowerASCIIAlpha(last) {
		return "", errors.New("agent_addr hostname final label must contain an ASCII letter and not be numeric")
	}
	return lower, nil
}

func validateAgentDNSLabel(lbl string) (bool, error) {
	if len(lbl) == 0 || len(lbl) > 63 {
		return false, errors.New("agent_addr hostname label length must be 1..63")
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return false, errors.New("agent_addr hostname label must not start or end with '-'")
	}
	for i := 0; i < len(lbl); i++ {
		if !isAgentDNSLabelChar(lbl[i]) {
			return false, errors.New("agent_addr hostname contains invalid characters")
		}
	}
	return isNumericAgentDNSLabel(lbl), nil
}

func isNumericAgentDNSLabel(lbl string) bool {
	if lbl == "" {
		return false
	}
	if strings.HasPrefix(lbl, "0x") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		})
	}
	if strings.HasPrefix(lbl, "0o") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return c >= '0' && c <= '7'
		})
	}
	if strings.HasPrefix(lbl, "0b") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return c == '0' || c == '1'
		})
	}
	return allBytesIn(lbl, func(c byte) bool {
		return c >= '0' && c <= '9'
	})
}

func allBytesIn(s string, pred func(byte) bool) bool {
	for i := 0; i < len(s); i++ {
		if !pred(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func isAgentDNSLabelChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
}

func isRawAgentDNSHostChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.'
}

func hasLowerASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'a' && s[i] <= 'z' {
			return true
		}
	}
	return false
}

func parseStrictPort(raw string) (uint16, error) {
	if raw == "" || len(raw) > 5 || raw[0] == '0' {
		return 0, errors.New("port must be 1..65535")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, errors.New("port must be numeric")
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 65535 {
		return 0, errors.New("port must be 1..65535")
	}
	return uint16(n), nil
}
