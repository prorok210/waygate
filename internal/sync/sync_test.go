package sync

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func testUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func testSubToken(t *testing.T) string {
	t.Helper()
	tok, err := crypto.RandomToken(16)
	require.NoError(t, err)
	return tok
}

func testRealityKeyPair(t *testing.T) (privB64, pubB64, shortID string) {
	t.Helper()
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	var sid [4]byte
	_, err = rand.Read(sid[:])
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(priv.Bytes()),
		base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		hex.EncodeToString(sid[:])
}

func testCryptoBox(t *testing.T) *crypto.Box {
	t.Helper()
	key := make([]byte, crypto.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	return box
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	return storetest.Open(t)
}

// recordingXrayRunner implements agent.XrayRunner while recording cross-node apply ordering.
type recordingXrayRunner struct {
	nodeName         string
	orderMu          *sync.Mutex
	applyOrder       *[]string
	mu               sync.Mutex
	running          bool
	recoverOnRestart bool
	version          string
	testErr          error
	restartErr       error
	restarts         int
	lastRawCfg       []byte
}

func (r *recordingXrayRunner) TestConfig(_ context.Context, configPath string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.lastRawCfg = append([]byte(nil), data...)
	testErr := r.testErr
	r.mu.Unlock()

	if r.orderMu != nil && r.applyOrder != nil {
		r.orderMu.Lock()
		*r.applyOrder = append(*r.applyOrder, r.nodeName)
		r.orderMu.Unlock()
	}
	return testErr
}

func (r *recordingXrayRunner) Restart(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.restarts++
	if r.restartErr == nil && r.recoverOnRestart {
		r.running = true
	}
	return r.restartErr
}

func (r *recordingXrayRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *recordingXrayRunner) Version(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version, nil
}

func (r *recordingXrayRunner) lastConfig() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.lastRawCfg...)
}

func (r *recordingXrayRunner) restartCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.restarts
}

func (r *recordingXrayRunner) setRunning(running bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = running
}

type grpcCall struct {
	op    string
	tag   string
	email string
	uuid  string
	flow  string
}

type mockAgentGRPC struct {
	mu         sync.Mutex
	calls      []grpcCall
	traffic    []proto.UserTrafficDelta
	trafficErr error
}

func (m *mockAgentGRPC) AddUser(_ context.Context, tag string, user proto.XrayUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, grpcCall{op: "add", tag: tag, email: user.Email, uuid: user.UUID, flow: user.Flow})
	return nil
}

func (m *mockAgentGRPC) RemoveUser(_ context.Context, tag, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, grpcCall{op: "remove", tag: tag, email: email})
	return nil
}

func (m *mockAgentGRPC) QueryUserTraffic(_ context.Context, reset bool) ([]proto.UserTrafficDelta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.trafficErr != nil {
		return nil, m.trafficErr
	}
	out := append([]proto.UserTrafficDelta(nil), m.traffic...)
	if reset {
		m.traffic = nil
	}
	return out, nil
}

func (m *mockAgentGRPC) setTrafficErr(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trafficErr = err
}

func (m *mockAgentGRPC) snapshotCalls() []grpcCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]grpcCall(nil), m.calls...)
}

func (m *mockAgentGRPC) setTraffic(deltas []proto.UserTrafficDelta) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.traffic = append([]proto.UserTrafficDelta(nil), deltas...)
}

// localSOCKSProbeLauncher runs a minimal RFC 1928 no-auth SOCKS5 proxy in-process
// for testing real agent.Prober end-to-end without invoking an external xray binary.
type localSOCKSProbeLauncher struct{}

type localSOCKSProbeProc struct {
	ln   net.Listener
	done chan struct{}
	once sync.Once
}

func (p *localSOCKSProbeProc) Kill() error {
	p.once.Do(func() {
		_ = p.ln.Close()
	})
	return nil
}

func (p *localSOCKSProbeProc) Wait() error {
	<-p.done
	return nil
}

func (l *localSOCKSProbeLauncher) Start(_ context.Context, _ string, socksAddr string) (agent.ProbeProcess, error) {
	ln, err := net.Listen("tcp", socksAddr)
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serveMinimalSOCKS5(c)
		}
	}()
	return &localSOCKSProbeProc{ln: ln, done: done}, nil
}

func serveMinimalSOCKS5(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	var hdr [2]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	if _, err := conn.Write([]byte{0x05, 0x00}); err != nil {
		return
	}
	var reqHdr [4]byte
	if _, err := io.ReadFull(conn, reqHdr[:]); err != nil || reqHdr[0] != 0x05 || reqHdr[1] != 0x01 {
		return
	}
	var host string
	switch reqHdr[3] {
	case 0x01:
		var ip [4]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x04:
		var ip [16]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err != nil {
			return
		}
		buf := make([]byte, l[0])
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		host = string(buf)
	default:
		return
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(conn, portBuf[:]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBuf[:])
	target, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)), 2*time.Second)
	if err != nil {
		_, _ = conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer func() { _ = target.Close() }()
	if _, err := conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0}); err != nil {
		return
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(target, conn)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(conn, target)
	}()
	wg.Wait()
}

func writeProcFixtures(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		"stat":    "cpu  100 0 50 850 0 0 0 0\n",
		"meminfo": "MemTotal: 4096000 kB\nMemAvailable: 2048000 kB\n",
		"loadavg": "0.42 0.30 0.20 1/90 123\n",
		"uptime":  "7200.0 14000.0\n",
	}
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	netDir := filepath.Join(dir, "net")
	require.NoError(t, os.MkdirAll(netDir, 0o700))
	netDev := "h1\nh2\neth0: 8192 20 0 0 0 0 0 0 16384 20 0 0 0 0 0 0\n"
	require.NoError(t, os.WriteFile(filepath.Join(netDir, "dev"), []byte(netDev), 0o600))
}

type liveAgentInstance struct {
	addr   string
	runner *recordingXrayRunner
	grpc   *mockAgentGRPC
	syncer *agent.UserSyncer
}

func startRealMTLSAgent(
	t *testing.T,
	ca *pki.CA,
	nodeName string,
	orderMu *sync.Mutex,
	applyOrder *[]string,
	probeTargetURL string,
	clock func() time.Time,
) *liveAgentInstance {
	t.Helper()

	nodeCert, err := pki.IssueNodeCert(
		ca,
		nodeName,
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{nodeName + ".example.com"},
	)
	require.NoError(t, err)
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)

	runner := &recordingXrayRunner{
		nodeName:   nodeName,
		orderMu:    orderMu,
		applyOrder: applyOrder,
		running:    true,
		version:    "25.1.1",
	}
	stateDir := filepath.Join(t.TempDir(), nodeName+"-state")
	xrayMgr, err := agent.NewXrayManager(agent.XrayManagerConfig{
		ConfigPath:          filepath.Join(stateDir, "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	mockGRPC := &mockAgentGRPC{}
	userSyncer, err := agent.NewUserSyncer(mockGRPC)
	require.NoError(t, err)

	procDir := t.TempDir()
	writeProcFixtures(t, procDir)
	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    clock,
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 12 << 30, 60 << 30, nil
		},
	})

	var prober *agent.Prober
	if probeTargetURL != "" {
		prober, err = agent.NewProber(agent.ProberConfig{
			Launcher:            &localSOCKSProbeLauncher{},
			DefaultProbeURL:     probeTargetURL,
			TempBaseDir:         t.TempDir(),
			AllowPrivateTargets: true,
		})
		require.NoError(t, err)
	}

	srv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:   "127.0.0.1:9223",
		Role:         "node",
		AgentVersion: "0.3.0-test",
		TLSConfig:    srvTLS,
		XrayManager:  xrayMgr,
		GRPCClient:   mockGRPC,
		UserSyncer:   userSyncer,
		SysMetrics:   sysMetrics,
		Prober:       prober,
		Clock:        clock,
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		assert.NoErrorf(t, <-done, "agent server %s exited with error", nodeName)
	})

	return &liveAgentInstance{
		addr:   ln.Addr().String(),
		runner: runner,
		grpc:   mockGRPC,
		syncer: userSyncer,
	}
}

func TestNormalizeAgentAddrAndMTLSFactoryFromFiles(t *testing.T) {
	t.Parallel()
	allowed := map[string][2]string{
		"127.0.0.1:9223":                       {"https://127.0.0.1:9223", "127.0.0.1"},
		"[::1]:9223":                           {"https://[::1]:9223", "::1"},
		"10.250.0.2:9223":                      {"https://10.250.0.2:9223", "10.250.0.2"},
		"172.28.240.3:9223":                    {"https://172.28.240.3:9223", "172.28.240.3"},
		"[fd00:db8::2]:9223":                   {"https://[fd00:db8::2]:9223", "fd00:db8::2"},
		"100.64.0.1:9223":                      {"https://100.64.0.1:9223", "100.64.0.1"},
		"198.51.100.10:9223":                   {"https://198.51.100.10:9223", "198.51.100.10"},
		"203.0.113.10:9223":                    {"https://203.0.113.10:9223", "203.0.113.10"},
		"[2001:db8::1]:9223":                   {"https://[2001:db8::1]:9223", "2001:db8::1"},
		"exit.example.com:9223":                {"https://exit.example.com:9223", "exit.example.com"},
		"Exit.Example.COM:9223":                {"https://exit.example.com:9223", "exit.example.com"},
		"agent-1.waygate.svc.cluster.local:92": {"https://agent-1.waygate.svc.cluster.local:92", "agent-1.waygate.svc.cluster.local"},
		"agent-eu:9223":                        {"https://agent-eu:9223", "agent-eu"},
		"localhost:9223":                       {"https://localhost:9223", "localhost"},
	}
	for input, want := range allowed {
		base, sni, err := normalizeAgentAddr(input)
		require.NoErrorf(t, err, "input=%q", input)
		require.Equalf(t, want[0], base, "input=%q", input)
		require.Equalf(t, want[1], sni, "input=%q", input)
	}

	rejected := []string{
		"",
		":9223",
		"http://127.0.0.1:9223",
		"https://127.0.0.1:9223",
		"https://[::1]:9223",
		"0.0.0.0:9223",
		"[::]:9223",
		"169.254.169.254:9223",
		"[fe80::1]:9223",
		"224.0.0.1:9223",
		"[ff02::1]:9223",
		"[::1%lo0]:9223",
		"[::ffff:127.0.0.1]:9223",
		"[::ffff:10.250.0.1]:9223",
		"[::ffff:7f00:1]:9223",
		"[2001:db8::192.0.2.1]:9223",
		"[127.0.0.1]:9223",
		"[exit.example.com]:9223",
		"exit.example.com.:9223",
		".exit.example.com:9223",
		"-bad.example.com:9223",
		"bad-.example.com:9223",
		"bad..example.com:9223",
		"bad_host.example.com:9223",
		"exit.\u212A.example.com:9223",
		"127.1:9223",
		"0177.0.0.1:9223",
		"0x7f000001:9223",
		"0x7f0000000000000001:9223",
		"2130706433:9223",
		"https://user:pass@127.0.0.1:9223",
		"https://127.0.0.1:9223/extra",
		"https://127.0.0.1:9223?x=1",
		"127.0.0.1:0",
		"127.0.0.1:09223",
		"127.0.0.1:+9223",
		"127.0.0.1:-9223",
		"127.0.0.1:70000",
		"127.0.0.1:9223\n",
	}
	for _, input := range rejected {
		_, _, err := normalizeAgentAddr(input)
		require.Errorf(t, err, "input=%q", input)
	}

	// Verify NewMTLSClientFactoryFromFiles enforces PKI key permissions and symlinks.
	dir := filepath.Join(t.TempDir(), "pki")
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	caCertPath := filepath.Join(dir, "ca.crt")
	caKeyPath := filepath.Join(dir, "ca.key")
	cliCertPath := filepath.Join(dir, "waygated.crt")
	cliKeyPath := filepath.Join(dir, "waygated.key")
	require.NoError(t, pki.SaveCA(caCertPath, caKeyPath, ca))
	require.NoError(t, pki.SaveCertKey(cliCertPath, cliKeyPath, cliCert))

	factory, err := NewMTLSClientFactoryFromFiles(caCertPath, cliCertPath, cliKeyPath, 5*time.Second)
	require.NoError(t, err)
	defer factory.Close()

	// Loose permissions on client key rejected.
	require.NoError(t, os.Chmod(cliKeyPath, 0o644))
	_, err = NewMTLSClientFactoryFromFiles(caCertPath, cliCertPath, cliKeyPath, 5*time.Second)
	require.ErrorIs(t, err, pki.ErrInsecurePermissions)
}

func TestMTLSClientFactoryDNSSANVerification(t *testing.T) {
	t.Parallel()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	defer factory.Close()

	startDNSAgent := func(dnsSAN string) string {
		t.Helper()
		nodeCert, issueErr := pki.IssueNodeCert(ca, "dns-node", nil, []string{dnsSAN})
		require.NoError(t, issueErr)
		srvTLS, tlsErr := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
		require.NoError(t, tlsErr)

		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == proto.PathHealth {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"role":"node","xray_running":true,"xray_version":"25.1.1"}`))
				return
			}
			http.NotFound(w, r)
		}))
		srv.TLS = srvTLS
		srv.StartTLS()
		t.Cleanup(srv.Close)

		_, port, splitErr := net.SplitHostPort(srv.Listener.Addr().String())
		require.NoError(t, splitErr)
		return net.JoinHostPort("localhost", port)
	}

	// Matching DNS SAN ("localhost") succeeds over strict TLS 1.3 mTLS.
	okAddr := startDNSAgent("localhost")
	okClient, err := factory.ClientForNode(store.Node{Name: "dns-ok", AgentAddr: okAddr})
	require.NoError(t, err)
	health, err := okClient.Health(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "node", health.Role)
	assert.True(t, health.XrayRunning)

	// Mismatched DNS SAN ("other.example.com") fails closed during TLS handshake.
	badAddr := startDNSAgent("other.example.com")
	badClient, err := factory.ClientForNode(store.Node{Name: "dns-bad", AgentAddr: badAddr})
	require.NoError(t, err)
	_, err = badClient.Health(context.Background())
	require.Error(t, err, "expected TLS SAN verification failure for mismatched DNS SAN")
}

func TestClusterSyncerEndToEndMTLS(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	nowMu := sync.Mutex{}
	nowVal := time.Date(2026, 11, 25, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return nowVal
	}
	setClock := func(ts time.Time) {
		nowMu.Lock()
		nowVal = ts
		nowMu.Unlock()
	}

	// Real ECDSA P-256 PKI for mTLS between ClusterSyncer and real agent.Server instances.
	ca, err := pki.InitCA()
	require.NoError(t, err)
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	probeTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("198.51.100.88\n"))
	}))
	t.Cleanup(probeTarget.Close)

	var orderMu sync.Mutex
	var applyOrder []string

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, probeTarget.URL, clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", &orderMu, &applyOrder, "", clock)

	// Seed nodes with encrypted REALITY private keys (dynamically generated).
	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)
	disabledPriv, disabledPub, disabledSID := testRealityKeyPair(t)
	disabledPrivEnc, err := box.EncryptString(disabledPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		PublicIPv6:           "2001:db8::10",
		PublishIPv6:          true,
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		HostLabelBase:        "Exit",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))

	relayNode := &store.Node{
		Name:                 "relay-1",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		HostLabelBase:        "Relay",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))

	disabledNode := &store.Node{
		Name:                 "relay-disabled",
		AgentAddr:            "127.0.0.1:19999",
		PublicIPv4:           "192.0.2.99",
		RealityMode:          "self_steal",
		RealitySNI:           "disabled.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: disabledPrivEnc,
		RealityPublicKey:     disabledPub,
		RealityShortID:       disabledSID,
		Enabled:              false,
	}
	require.NoError(t, st.CreateNode(ctx, disabledNode))

	// Seed encrypted external gateway (using RFC 5737 public IP).
	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@203.0.113.55:1080#TestGateway", upstream.ValidateOptions{})
	require.NoError(t, err)
	upEnc, err := box.EncryptString(parsedUp.NormalizedConfig)
	require.NoError(t, err)
	gwRecord := &store.ExternalGateway{
		Name:      "TestGateway",
		Protocol:  parsedUp.Protocol,
		ConfigEnc: upEnc,
	}
	require.NoError(t, st.CreateExternalGateway(ctx, gwRecord))

	// Seed chains:
	// - chainRelayDirect: 2-hop relay-1 -> exit-1 direct on :443
	// - chainExitDirect:  1-hop exit-1 direct on :443
	// - chainGateway:     1-hop exit-1 gateway on :8445
	// - chainBlackhole:   1-hop relay-1 blackhole on :8446
	chainRelayDirect := &store.Chain{
		Name:       "relay-direct",
		Label:      "Relay Direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainRelayDirect))

	chainExitDirect := &store.Chain{
		Name:       "exit-direct",
		Label:      "Exit Direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainExitDirect))

	gwID := gwRecord.ID
	chainGateway := &store.Chain{
		Name:       "exit-gateway",
		Label:      "External",
		EntryPort:  8445,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gwID,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainGateway))

	chainBlackhole := &store.Chain{
		Name:       "relay-blackhole",
		Label:      "Blackhole",
		EntryPort:  8446,
		EgressMode: topology.ChainModeBlackhole,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainBlackhole))

	// Seed users + subscriptions + chain bindings covering active direct, gateway, blackhole, disabled, and expiring.
	createdAt := clock()
	eveExpire := createdAt.Add(2 * time.Hour)
	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "alice",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     0,
		TrafficResetStrategy: "day",
		CreatedAt:            createdAt,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: chainRelayDirect.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: chainExitDirect.ID, ClientUUID: alice.VLESSUUID},
	}))

	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "bob",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    0,
		TrafficResetStrategy: "none",
		CreatedAt:            createdAt,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: chainGateway.ID, ClientUUID: bob.VLESSUUID},
	}))

	charlie := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "charlie",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		CreatedAt:            createdAt,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, charlie.ID, []store.SubscriptionChain{
		{ChainID: chainBlackhole.ID, ClientUUID: charlie.VLESSUUID},
	}))

	dave := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "dave",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "disabled",
		TrafficResetStrategy: "day",
		CreatedAt:            createdAt,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, dave.ID, []store.SubscriptionChain{
		{ChainID: chainRelayDirect.ID, ClientUUID: dave.VLESSUUID},
	}))

	eve := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "eve",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		ExpireAt:             &eveExpire,
		CreatedAt:            createdAt,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, eve.ID, []store.SubscriptionChain{
		{ChainID: chainRelayDirect.ID, ClientUUID: eve.VLESSUUID},
	}))

	// Construct real MTLSClientFactory + ClusterSyncer.
	factory, err := NewMTLSClientFactory(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: probeTarget.URL,
		AgentTimeout:    5 * time.Second,
		Clock:           clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// === 1. ReconcileCluster: exit-1 pushed strictly BEFORE relay-1, hashes persisted ===
	require.NoError(t, syncer.ReconcileCluster(ctx))

	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	require.Equal(t, []string{"exit-1", "relay-1"}, gotOrder)

	// Verify rendered exit-1 config contains decrypted socks5 gateway outbound, client-v4/client-v6
	// (entry_port 443 routes via sni_mux on direct_port 8443 with acceptProxyProtocol), client-p8445, and transit-v4.
	exitCfgRaw := exitAgent.runner.lastConfig()
	assert.Contains(t, string(exitCfgRaw), fmt.Sprintf(`"egress-c%d"`, chainGateway.ID))
	assert.Contains(t, string(exitCfgRaw), `"203.0.113.55"`)
	assert.Contains(t, string(exitCfgRaw), `"client-v4"`)
	assert.Contains(t, string(exitCfgRaw), `"client-v6"`)
	assert.Contains(t, string(exitCfgRaw), `"acceptProxyProtocol":true`)
	assert.Contains(t, string(exitCfgRaw), `"client-p8445"`)
	assert.NotContains(t, string(exitCfgRaw), `"client-p443"`)
	assert.NotContains(t, string(exitCfgRaw), `"client-p443-v4"`)
	assert.NotContains(t, string(exitCfgRaw), `"client-p443-v6"`)
	assert.Contains(t, string(exitCfgRaw), `"transit-v4"`)

	// Verify rendered relay-1 config has client-v4 (:443), and NO client-p443-v4 or client-p8446 (blackhole).
	relayCfgRaw := relayAgent.runner.lastConfig()
	assert.Contains(t, string(relayCfgRaw), `"client-v4"`)
	assert.NotContains(t, string(relayCfgRaw), `"client-p443`)
	assert.NotContains(t, string(relayCfgRaw), `"client-p8446`)

	// Verify persisted PostgreSQL node status fields.
	gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, driverxray.ConfigHash(exitCfgRaw), gotExit.LastConfigHash)
	assert.Equal(t, "25.1.1", gotExit.LastXrayVersion)
	assert.NotNil(t, gotExit.LastSeenAt)
	assert.Empty(t, gotExit.LastError)

	gotRelay, err := st.GetNodeByID(ctx, relayNode.ID)
	require.NoError(t, err)
	assert.Equal(t, driverxray.ConfigHash(relayCfgRaw), gotRelay.LastConfigHash)
	assert.Equal(t, "25.1.1", gotRelay.LastXrayVersion)
	assert.NotNil(t, gotRelay.LastSeenAt)
	assert.Empty(t, gotRelay.LastError)

	// === 2. SyncNode: single enabled node succeeds, disabled node fails closed ===
	singleHash, err := syncer.SyncNode(ctx, relayNode.ID)
	require.NoError(t, err)
	require.Equal(t, gotRelay.LastConfigHash, singleHash)

	_, err = syncer.SyncNode(ctx, disabledNode.ID)
	require.ErrorIs(t, err, ErrNodeDisabled)

	// === 3. SyncUsersLive: adds new user across client-* inbounds, NEVER touches transit-* ===
	frank := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "frank",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		CreatedAt:            createdAt,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, frank.ID, []store.SubscriptionChain{
		{ChainID: chainRelayDirect.ID, ClientUUID: frank.VLESSUUID},
		{ChainID: chainExitDirect.ID, ClientUUID: frank.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))

	exitCalls := exitAgent.grpc.snapshotCalls()
	relayCalls := relayAgent.grpc.snapshotCalls()
	frankExitEmail := topology.FormatChainUserEmail("frank", chainExitDirect.ID)
	frankRelayEmail := topology.FormatChainUserEmail("frank", chainRelayDirect.ID)

	addedOnExitV4 := false
	addedOnExitV6 := false
	for _, c := range exitCalls {
		require.Falsef(t, strings.HasPrefix(c.tag, "transit") || c.tag == "api" || strings.HasPrefix(c.email, "egress-") || strings.HasPrefix(c.email, "chain-"),
			"SyncUsersLive illegally touched protected inbound/user on exit: %+v", c)
		if c.op == "add" && c.email == frankExitEmail && c.tag == "client-v4" {
			addedOnExitV4 = true
		}
		if c.op == "add" && c.email == frankExitEmail && c.tag == "client-v6" {
			addedOnExitV6 = true
		}
	}
	require.True(t, addedOnExitV4, "expected frank added on exit-1 client-v4")
	require.True(t, addedOnExitV6, "expected frank added on exit-1 client-v6")

	addedOnRelayV4 := false
	for _, c := range relayCalls {
		if c.op == "add" && c.email == frankRelayEmail && c.tag == "client-v4" {
			addedOnRelayV4 = true
		}
	}
	require.True(t, addedOnRelayV4, "expected frank added on relay-1 client-v4")

	// === 4. RestartNode ===
	beforeRestarts := exitAgent.runner.restartCount()
	ver, err := syncer.RestartNode(ctx, exitNode.ID)
	require.NoError(t, err)
	require.Equal(t, "25.1.1", ver)
	require.Equal(t, beforeRestarts+1, exitAgent.runner.restartCount())

	// === 5. ProbeUpstreamOnNode ===
	probeOutbound := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`)
	probeResp, err := syncer.ProbeUpstreamOnNode(ctx, exitNode.ID, probeOutbound, probeTarget.URL, 5*time.Second)
	require.NoError(t, err)
	assert.True(t, probeResp.OK)
	assert.Equal(t, "198.51.100.88", probeResp.EgressIP)
	assert.Equal(t, http.StatusOK, probeResp.StatusCode)

	// === 6. FetchNodeSnapshot: queries /health + /metrics and filters out egress-* transit stats ===
	aliceExitEmail := topology.FormatChainUserEmail("alice", chainExitDirect.ID)
	aliceRelayEmail := topology.FormatChainUserEmail("alice", chainRelayDirect.ID)
	eveRelayEmail := topology.FormatChainUserEmail("eve", chainRelayDirect.ID)
	exitAgent.grpc.setTraffic([]proto.UserTrafficDelta{
		{Email: aliceExitEmail, UplinkBytes: 600, DownlinkBytes: 500},
		{Email: "egress-0", UplinkBytes: 999999, DownlinkBytes: 999999},
	})
	targets, err := syncer.ListNodes(ctx)
	require.NoError(t, err)
	require.Len(t, targets, 3)

	snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap.Reachable)
	assert.True(t, snap.XrayUp)
	assert.True(t, snap.TransitOK)
	assert.True(t, snap.IPHealthy)
	assert.Positive(t, snap.MemTotalBytes)
	assert.Equal(t, 1, snap.ActiveUsers)
	require.Len(t, snap.UserTraffic, 1)
	assert.Equal(t, aliceExitEmail, snap.UserTraffic[0].Username)
	assert.Equal(t, int64(600), snap.UserTraffic[0].UploadBytes)
	assert.Equal(t, int64(500), snap.UserTraffic[0].DownloadBytes)

	// === 7. ApplyNodeTraffic: auto-limits alice & live-removes from agents, expires eve, resets next day ===
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, clock().Unix(), []metrics.NodeTrafficSnapshot{{
		Mode:     metrics.TrafficAccountingModeLegacy,
		Counters: snap.UserTraffic,
	}}))

	aliceAfterLimit, err := st.GetSubscriptionByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1100), aliceAfterLimit.TrafficUsedBytes)
	assert.Equal(t, "limited", aliceAfterLimit.Status)
	// Verify alice was live-removed from BOTH exit-1 (client-v4/client-v6) and relay-1 (client-v4).
	assert.NotContains(t, exitAgent.syncer.Snapshot()["client-v4"], aliceExitEmail)
	assert.NotContains(t, exitAgent.syncer.Snapshot()["client-v6"], aliceExitEmail)
	assert.NotContains(t, relayAgent.syncer.Snapshot()["client-v4"], aliceRelayEmail)

	// Advance clock past eve's expiry -> eve auto-marked expired & live-removed.
	setClock(eveExpire.Add(time.Minute))
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, clock().Unix(), nil))
	eveExpired, err := st.GetSubscriptionByID(ctx, eve.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", eveExpired.Status)
	assert.NotContains(t, relayAgent.syncer.Snapshot()["client-v4"], eveRelayEmail)

	// Advance clock to next UTC day -> alice's daily quota resets to 0 & restores active status + live-re-added!
	// Manually disabled dave and expired eve MUST remain disabled/expired.
	nextDay := time.Date(2026, 11, 26, 0, 5, 0, 0, time.UTC)
	setClock(nextDay)
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, nextDay.Unix(), nil))
	aliceReset, err := st.GetSubscriptionByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Zero(t, aliceReset.TrafficUsedBytes)
	assert.Equal(t, "active", aliceReset.Status)
	assert.NotNil(t, aliceReset.LastResetAt)
	assert.Contains(t, exitAgent.syncer.Snapshot()["client-v4"], aliceExitEmail)
	assert.Contains(t, exitAgent.syncer.Snapshot()["client-v6"], aliceExitEmail)
	assert.Contains(t, relayAgent.syncer.Snapshot()["client-v4"], aliceRelayEmail)

	daveAfterReset, err := st.GetSubscriptionByID(ctx, dave.ID)
	require.NoError(t, err)
	assert.Equal(t, "disabled", daveAfterReset.Status)
	eveAfterReset, err := st.GetSubscriptionByID(ctx, eve.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", eveAfterReset.Status)

	// === 8. SubProvider + internal/sub.Handler end-to-end ===
	subProv, err := NewSubProvider(SubProviderConfig{
		Store:              st,
		SubBaseURL:         "https://sub.example.com/",
		SubPrefix:          "/sub-secret",
		ProfileTitle:       "Waygate Test",
		ProfileUpdateHours: 12,
		Clock:              clock,
	})
	require.NoError(t, err)

	// Active alice: gets relay-1 (:443) + exit-1 (IPv4 & IPv6 on public :443), excludes relay-disabled.
	aliceProf, err := subProv.GetProfileByToken(ctx, alice.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusActive, aliceProf.Status)
	wantURL := "https://sub.example.com/sub-secret/" + alice.SubToken
	assert.Equal(t, wantURL, aliceProf.SubscriptionURL)
	require.Len(t, aliceProf.Endpoints, 3)
	for _, ep := range aliceProf.Endpoints {
		assert.NotEqual(t, "192.0.2.99", ep.Host, "disabled node leaked into subscription endpoints")
		assert.Equal(t, 443, ep.Port, "endpoint must advertise public port 443")
	}

	// Active bob (gateway chain on port 8445): gets exit-1 IPv4 & IPv6 on port 8445.
	bobProf, err := subProv.GetProfileByToken(ctx, bob.SubToken)
	require.NoError(t, err)
	require.Len(t, bobProf.Endpoints, 2)
	assert.Equal(t, 8445, bobProf.Endpoints[0].Port)

	// Active charlie (blackhole chain): MUST have 0 endpoints!
	charlieProf, err := subProv.GetProfileByToken(ctx, charlie.SubToken)
	require.NoError(t, err)
	assert.Empty(t, charlieProf.Endpoints)

	// Disabled dave and expired eve: mapped statuses and 0 endpoints!
	daveProf, err := subProv.GetProfileByToken(ctx, dave.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusDisabled, daveProf.Status)
	assert.Empty(t, daveProf.Endpoints)

	eveProf, err := subProv.GetProfileByToken(ctx, eve.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusExpired, eveProf.Status)
	assert.Empty(t, eveProf.Endpoints)

	// Unknown token returns sub.ErrNotFound.
	_, err = subProv.GetProfileByToken(ctx, testSubToken(t))
	require.ErrorIs(t, err, sub.ErrNotFound)

	// Wire SubProvider directly into internal/sub.NewHandler and serve a VLESS subscription.
	subHandler, err := sub.NewHandler("sub-secret", subProv, sub.WithClock(clock), sub.WithBaseURL("https://sub.example.com"))
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sub-secret/"+alice.SubToken+"?format=vless", nil)
	subHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	decodedSub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rec.Body.String()))
	require.NoError(t, err)
	assert.Contains(t, string(decodedSub), "192.0.2.10:443")
	assert.Contains(t, string(decodedSub), "198.51.100.10:443")

	// Inactive user via subHandler receives 403 for non-HTML format.
	recDisabled := httptest.NewRecorder()
	reqDisabled := httptest.NewRequest(http.MethodGet, "/sub-secret/"+dave.SubToken+"?format=vless", nil)
	subHandler.ServeHTTP(recDisabled, reqDisabled)
	require.Equal(t, http.StatusForbidden, recDisabled.Code)
}

func TestReconcileClusterFailClosedOnExitFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 25, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", &orderMu, &applyOrder, "", clock)

	// Force exit agent's xray -test to reject config!
	exitAgent.runner.mu.Lock()
	exitAgent.runner.testErr = errors.New("simulated xray config test failure")
	exitAgent.runner.mu.Unlock()

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.20",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	relayNode := &store.Node{
		Name:                 "relay-1",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.20",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "relay-exit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	err = syncer.ReconcileCluster(ctx)
	require.ErrorIs(t, err, ErrConfigApplyFailed)

	// Relay MUST NOT have been pushed when exit failed!
	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	require.Equal(t, []string{"exit-1"}, gotOrder)

	gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, gotExit.LastError)
}

func TestQuotaResetStrategiesWeekMonthAndNone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	// No enabled nodes -> SyncUsersLive is a clean no-op when status changes.
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Wednesday 2026-11-25 12:00 UTC.
	base := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	uWeek := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "weekly-user",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    500,
		TrafficUsedBytes:     600,
		TrafficResetStrategy: "week",
		LastResetAt:          &base,
		CreatedAt:            base,
	})
	uMonth := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "monthly-user",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    500,
		TrafficUsedBytes:     600,
		TrafficResetStrategy: "month",
		LastResetAt:          &base,
		CreatedAt:            base,
	})
	uNone := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "none-user",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    500,
		TrafficUsedBytes:     600,
		TrafficResetStrategy: "none",
		LastResetAt:          &base,
		CreatedAt:            base,
	})

	// Sunday 2026-11-29 23:00 UTC: still same ISO week and same month -> none should reset.
	sameWeek := time.Date(2026, 11, 29, 23, 0, 0, 0, time.UTC)
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, sameWeek.Unix(), nil))
	for _, id := range []int64{uWeek.ID, uMonth.ID, uNone.ID} {
		u, err := st.GetSubscriptionByID(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, "limited", u.Status)
		assert.Equal(t, int64(600), u.TrafficUsedBytes)
	}

	// Monday 2026-11-30 00:01 UTC: new ISO week, still November -> only weekly-user resets!
	nextMonday := time.Date(2026, 11, 30, 0, 1, 0, 0, time.UTC)
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, nextMonday.Unix(), nil))
	gotWeek, err := st.GetSubscriptionByID(ctx, uWeek.ID)
	require.NoError(t, err)
	gotMonth, err := st.GetSubscriptionByID(ctx, uMonth.ID)
	require.NoError(t, err)
	gotNone, err := st.GetSubscriptionByID(ctx, uNone.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", gotWeek.Status)
	assert.Zero(t, gotWeek.TrafficUsedBytes)
	assert.Equal(t, "limited", gotMonth.Status)
	assert.Equal(t, int64(600), gotMonth.TrafficUsedBytes)
	assert.Equal(t, "limited", gotNone.Status)
	assert.Equal(t, int64(600), gotNone.TrafficUsedBytes)

	// Tuesday 2026-12-01 00:01 UTC: new month -> monthly-user resets, none-user stays limited!
	nextMonth := time.Date(2026, 12, 1, 0, 1, 0, 0, time.UTC)
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, nextMonth.Unix(), nil))
	gotMonth, err = st.GetSubscriptionByID(ctx, uMonth.ID)
	require.NoError(t, err)
	gotNone, err = st.GetSubscriptionByID(ctx, uNone.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", gotMonth.Status)
	assert.Zero(t, gotMonth.TrafficUsedBytes)
	assert.Equal(t, "limited", gotNone.Status)
	assert.Equal(t, int64(600), gotNone.TrafficUsedBytes)

	// Negative/unknown deltas and ApplyTrafficDeltas adapter behave safely.
	require.NoError(t, syncer.ApplyTrafficDeltas(ctx, 1, nextMonth.Unix(), []metrics.TrafficDelta{
		{Username: "nonexistent-user", UploadBytes: 500, DownloadBytes: 500},
		{Username: "egress-0", UploadBytes: 9999, DownloadBytes: 9999},
		{Username: "weekly-user", UploadBytes: -100, DownloadBytes: 250},
	}))
	gotWeekAfter, err := st.GetSubscriptionByID(ctx, uWeek.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(250), gotWeekAfter.TrafficUsedBytes)
	assert.Equal(t, "active", gotWeekAfter.Status)
}

func TestFailClosedSecretErrorsAndSubProviderStatuses(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// ProbeUpstreamOnNode with no enabled nodes returns ErrNoEnabledNode.
	_, err = syncer.ProbeUpstreamOnNode(ctx, 0, json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`), "", 5*time.Second)
	require.ErrorIs(t, err, ErrNoEnabledNode)

	// Corrupted encrypted REALITY private key fails closed before any RPC and does not echo ciphertext.
	badCiphertext := "v1:CORRUPTED_SECRET_CIPHERTEXT_PAYLOAD"
	badNode := &store.Node{
		Name:                 "exit-bad",
		AgentAddr:            "127.0.0.1:19998",
		PublicIPv4:           "198.51.100.30",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: badCiphertext,
		RealityPublicKey:     "pub",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, badNode))
	ch := &store.Chain{
		Name:       "bad-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &badNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, ch))
	err = syncer.ReconcileCluster(ctx)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), badCiphertext)

	// SubProvider fail-closed checks: over-limit active user -> limited (0 endpoints), past-expire active user -> expired (0 endpoints).
	now := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	uOverLimit := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:         "overlimit",
		VLESSUUID:         testUUID(t),
		SubToken:          testSubToken(t),
		Status:            "active",
		TrafficLimitBytes: 100,
		TrafficUsedBytes:  100,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, uOverLimit.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: uOverLimit.VLESSUUID},
	}))
	uPastExpire := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "pastexpire",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		ExpireAt:  &past,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, uPastExpire.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: uPastExpire.VLESSUUID},
	}))

	subProv, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "s-prefix",
		Clock:      func() time.Time { return now },
	})
	require.NoError(t, err)

	pLim, err := subProv.GetProfileByToken(ctx, uOverLimit.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusLimited, pLim.Status)
	assert.Empty(t, pLim.Endpoints)

	pExp, err := subProv.GetProfileByToken(ctx, uPastExpire.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusExpired, pExp.Status)
	assert.Empty(t, pExp.Endpoints)

	// SubProvider rejects invalid prefix containing "api" or malformed base URL.
	_, err = NewSubProvider(SubProviderConfig{Store: st, SubPrefix: "foo/api"})
	require.Error(t, err)
	_, err = NewSubProvider(SubProviderConfig{Store: st, SubBaseURL: "https://sub.example.com/extra"})
	require.Error(t, err)
}

func TestEvaluateIPHealthyIgnoresRetiredIPsAfterRotation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)
	node := &store.Node{
		Name:                 "relay-rot",
		AgentAddr:            "127.0.0.1:19991",
		PublicIPv4:           "192.0.2.10",
		PublicIPv6:           "2001:db8::10",
		RealityMode:          "self_steal",
		RealitySNI:           "rot.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "rot-entry-443",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))

	t0 := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	// Active IPv4 fails check -> node is unhealthy.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID:    node.ID,
		IP:        "192.0.2.10",
		Family:    "ipv4",
		Port:      443,
		OK:        false,
		Detail:    "tcp timeout",
		CheckedAt: t0,
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, node))

	// Rotate node to new active IPv4 (192.0.2.20); retired 192.0.2.10 keeps its old ok=false row!
	node.PublicIPv4 = "192.0.2.20"
	require.NoError(t, st.UpdateNode(ctx, node))
	// Even before a check runs for 192.0.2.20, retired bad IP must not hold ip_unhealthy forever.
	require.True(t, syncer.evaluateIPHealthy(ctx, node))
	// Record passing check for new active IPv4 and expanded IPv6 form.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID:    node.ID,
		IP:        "192.0.2.20",
		Family:    "ipv4",
		Port:      443,
		OK:        true,
		CheckedAt: t0.Add(time.Minute),
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, node))

	// Active IPv6 fails check (stored in non-compressed canonical equivalent) -> must return false.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID:    node.ID,
		IP:        "2001:0db8::0010",
		Family:    "ipv6",
		Port:      443,
		OK:        false,
		Detail:    "ipv6 unreachable",
		CheckedAt: t0.Add(2 * time.Minute),
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, node))

	// Clearing node's PublicIPv6 retires the old IPv6 -> node becomes healthy again.
	node.PublicIPv6 = ""
	require.NoError(t, st.UpdateNode(ctx, node))
	require.True(t, syncer.evaluateIPHealthy(ctx, node))
}

func seedSyncIPTestNode(t *testing.T, st *store.Store, box *crypto.Box, name, agentAddr, pubV4, pubV6, sni string, exitSNIMux bool) *store.Node {
	t.Helper()
	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)
	node := &store.Node{
		Name:                 name,
		AgentAddr:            agentAddr,
		PublicIPv4:           pubV4,
		PublicIPv6:           pubV6,
		RealityMode:          "self_steal",
		RealitySNI:           sni,
		CoverTLSPort:         9443,
		ExitSNIMux:           exitSNIMux,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(context.Background(), node))
	return node
}

func TestEvaluateIPHealthyMultiPortAndTransitions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	factory := NewMockAgentClientFactory(t)
	entryClient := NewMockAgentClient(t)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	entryNode := seedSyncIPTestNode(t, st, box, "mp-entry", "127.0.0.1:19992", "198.51.100.10", "2001:db8::10", "entry.example.com", false)
	transitNode := seedSyncIPTestNode(t, st, box, "mp-transit", "127.0.0.1:19993", "198.51.100.11", "", "transit.example.com", true)
	idleNode := seedSyncIPTestNode(t, st, box, "mp-idle", "127.0.0.1:19994", "198.51.100.12", "", "idle.example.com", false)

	ch443 := &store.Chain{
		Name:       "mp-entry-443",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &transitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch443))

	ch4443 := &store.Chain{
		Name:       "mp-entry-4443",
		EntryPort:  4443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch4443))

	// Idle and transit-only (even with exit_sni_mux=true) nodes ignore stale failing ip_checks.
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: transitNode.ID, IP: transitNode.PublicIPv4, Family: "ipv4", Port: 443,
		OK: false, Detail: "port closed", CheckedAt: t0,
	}))
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: idleNode.ID, IP: idleNode.PublicIPv4, Family: "ipv4", Port: 443,
		OK: false, Detail: "port closed", CheckedAt: t0,
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, transitNode))
	require.True(t, syncer.evaluateIPHealthy(ctx, idleNode))

	// Multi-port entry node: :443 fails, then :4443 passes immediately after -> MUST be unhealthy!
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv4, Family: "ipv4", Port: 443,
		OK: false, Detail: "443 timeout", CheckedAt: t0,
	}))
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv4, Family: "ipv4", Port: 4443,
		OK: true, CheckedAt: t0.Add(time.Second),
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, entryNode))

	// Verify FetchNodeSnapshot propagates IPHealthy=false when :443 fails and :4443 passes.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
		return n.ID == entryNode.ID
	})).Return(entryClient, nil).Times(2)
	entryClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning: true,
		XrayVersion: "26.11.9",
		ConfigHash:  "hash-mp",
	}, nil).Times(2)
	entryClient.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: t0.Unix(),
	}, nil).Times(2)

	snapFail, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entryNode.ID, Name: entryNode.Name, Enabled: true})
	require.NoError(t, err)
	assert.False(t, snapFail.IPHealthy, "FetchNodeSnapshot must surface :443 failure despite passing :4443")

	// Reverse case: :443 passes, :4443 fails -> MUST still be unhealthy.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv4, Family: "ipv4", Port: 443,
		OK: true, CheckedAt: t0.Add(2 * time.Second),
	}))
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv4, Family: "ipv4", Port: 4443,
		OK: false, Detail: "4443 refused", CheckedAt: t0.Add(3 * time.Second),
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, entryNode))

	// Both :443 and :4443 passing -> healthy.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv4, Family: "ipv4", Port: 4443,
		OK: true, CheckedAt: t0.Add(4 * time.Second),
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, entryNode))

	// Dual-stack IPv6 failure on :4443 while IPv4 passes on both ports -> unhealthy, then recovers.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv6, Family: "ipv6", Port: 4443,
		OK: false, Detail: "ipv6 4443 down", CheckedAt: t0.Add(4500 * time.Millisecond),
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, entryNode))
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv6, Family: "ipv6", Port: 4443,
		OK: true, CheckedAt: t0.Add(4800 * time.Millisecond),
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, entryNode))

	// Active -> idle/transit-only transition after a failure:
	// Fail :4443, disable :443 chain, delete :4443 chain -> entryNode has 0 active entry chains -> MUST be healthy.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: entryNode.ID, IP: entryNode.PublicIPv4, Family: "ipv4", Port: 4443,
		OK: false, Detail: "4443 down", CheckedAt: t0.Add(5 * time.Second),
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, entryNode))

	ch443.Enabled = false
	require.NoError(t, st.UpdateChain(ctx, ch443))
	require.NoError(t, st.DeleteChain(ctx, ch4443.ID))
	require.True(t, syncer.evaluateIPHealthy(ctx, entryNode), "disabled remaining chain leaves 0 active entry ports -> healthy")

	snapRecovered, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entryNode.ID, Name: entryNode.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snapRecovered.IPHealthy, "FetchNodeSnapshot must clear IPHealthy once node becomes idle")

	// Blackhole-only entry chain must also yield IPHealthy=true even with stale failure.
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "mp-blackhole",
		EntryPort:  0,
		EgressMode: topology.ChainModeBlackhole,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, entryNode))

	// Active -> transit-only transition after a failure must also yield IPHealthy=true.
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "mp-entry-now-transit",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &idleNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, entryNode), "transit-only node (hop_order > 0) with stale failure must be healthy")
}

func TestEvaluateIPHealthyCustomEntryPortAndExitSNIMux(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	customNode := seedSyncIPTestNode(t, st, box, "custom-entry", "127.0.0.1:19995", "203.0.113.10", "", "custom.example.com", false)
	muxNode := seedSyncIPTestNode(t, st, box, "mux-entry", "127.0.0.1:19996", "203.0.113.11", "", "mux.example.com", true)

	// Custom entry_port 4443 only.
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "custom-4443",
		EntryPort:  4443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &customNode.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))
	// ExitSNIMux entry node with entry_port=0 maps to :443.
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "mux-default-443",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &muxNode.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))

	t0 := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	// Stale failure on :443 must not fail customNode when only :4443 is active and passing.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: customNode.ID, IP: customNode.PublicIPv4, Family: "ipv4", Port: 443,
		OK: false, Detail: "stale 443 failure", CheckedAt: t0,
	}))
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: customNode.ID, IP: customNode.PublicIPv4, Family: "ipv4", Port: 4443,
		OK: true, CheckedAt: t0.Add(time.Second),
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, customNode))

	// Failing on active custom :4443 -> unhealthy.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: customNode.ID, IP: customNode.PublicIPv4, Family: "ipv4", Port: 4443,
		OK: false, Detail: "4443 timeout", CheckedAt: t0.Add(2 * time.Second),
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, customNode))

	// ExitSNIMux node fails on :443 -> unhealthy; recovers on :443 -> healthy.
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: muxNode.ID, IP: muxNode.PublicIPv4, Family: "ipv4", Port: 443,
		OK: false, Detail: "mux 443 fail", CheckedAt: t0,
	}))
	require.False(t, syncer.evaluateIPHealthy(ctx, muxNode))
	require.NoError(t, st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID: muxNode.ID, IP: muxNode.PublicIPv4, Family: "ipv4", Port: 443,
		OK: true, CheckedAt: t0.Add(time.Second),
	}))
	require.True(t, syncer.evaluateIPHealthy(ctx, muxNode))
}

type stubIPHealthStore struct {
	chains    []store.Chain
	chainsErr error
	checks    []store.IPCheck
	checksErr error
}

func (s *stubIPHealthStore) ListChainsUsingNode(context.Context, int64, bool) ([]store.Chain, error) {
	if s.chainsErr != nil {
		return nil, s.chainsErr
	}
	return s.chains, nil
}

func (s *stubIPHealthStore) ListIPChecks(context.Context, int64, int) ([]store.IPCheck, error) {
	if s.checksErr != nil {
		return nil, s.checksErr
	}
	return s.checks, nil
}

func TestEvaluateIPHealthyStoreErrorsAndTieBreaking(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	node := &store.Node{
		ID:         7,
		PublicIPv4: "198.51.100.77",
		PublicIPv6: "2001:db8::77",
	}
	t0 := time.Date(2026, 11, 28, 14, 0, 0, 0, time.UTC)

	// 1. ListChainsUsingNode error fails closed across active IPs (does not suppress failing IP check).
	assert.False(t, evaluateIPHealthyWithStore(ctx, &stubIPHealthStore{
		chainsErr: errors.New("sqlite busy"),
		checks: []store.IPCheck{
			{ID: 1, NodeID: node.ID, IP: "198.51.100.77", Family: "ipv4", Port: 443, OK: false, CheckedAt: t0},
			{ID: 2, NodeID: node.ID, IP: "198.51.100.77", Family: "ipv4", Port: 4443, OK: true, CheckedAt: t0.Add(time.Second)},
		},
	}, node))
	assert.True(t, evaluateIPHealthyWithStore(ctx, &stubIPHealthStore{
		chainsErr: errors.New("sqlite busy"),
		checks: []store.IPCheck{
			{ID: 1, NodeID: node.ID, IP: "198.51.100.77", Family: "ipv4", Port: 443, OK: true, CheckedAt: t0},
		},
	}, node))

	// 2. ListIPChecks error returns true (no check data available).
	assert.True(t, evaluateIPHealthyWithStore(ctx, &stubIPHealthStore{
		chains: []store.Chain{{
			ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect, EntryPort: 443,
			Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
		}},
		checksErr: errors.New("db read error"),
	}, node))

	// 3. Unsorted rows & equal CheckedAt tie-breaking by higher ID.
	activeChains := []store.Chain{{
		ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect, EntryPort: 443,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
	}}
	// Older ID=10 failed, newer ID=11 at exact same CheckedAt passed (given out-of-order) -> healthy.
	assert.True(t, evaluateIPHealthyWithStore(ctx, &stubIPHealthStore{
		chains: activeChains,
		checks: []store.IPCheck{
			{ID: 10, NodeID: node.ID, IP: "198.51.100.77", Family: "ipv4", Port: 443, OK: false, CheckedAt: t0},
			{ID: 11, NodeID: node.ID, IP: "198.51.100.77", Family: "ipv4", Port: 443, OK: true, CheckedAt: t0},
		},
	}, node))
	// Older ID=10 passed, newer ID=12 at exact same CheckedAt failed -> unhealthy.
	assert.False(t, evaluateIPHealthyWithStore(ctx, &stubIPHealthStore{
		chains: activeChains,
		checks: []store.IPCheck{
			{ID: 12, NodeID: node.ID, IP: "2001:0db8::0077", Family: "ipv6", Port: 443, OK: false, CheckedAt: t0},
			{ID: 10, NodeID: node.ID, IP: "2001:db8::77", Family: "ipv6", Port: 443, OK: true, CheckedAt: t0},
		},
	}, node))
}

type staticSnapshotFetcher struct {
	nodes []metrics.NodeTarget
	snaps map[int64]metrics.NodeSnapshot
}

func (f *staticSnapshotFetcher) ListNodes(context.Context) ([]metrics.NodeTarget, error) {
	return f.nodes, nil
}

func (f *staticSnapshotFetcher) FetchSnapshot(_ context.Context, node metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	return f.snaps[node.ID], nil
}

type noopSampleStore struct{}

func (noopSampleStore) InsertSample(context.Context, metrics.Sample) error { return nil }
func (noopSampleStore) ListSamples(context.Context, int64, int64, int64) ([]metrics.Sample, error) {
	return nil, nil
}
func (noopSampleStore) DeleteSamplesBefore(context.Context, int64) (int64, error) { return 0, nil }

func TestCollectorWithClusterSyncerResetsLimitedAndExpiresIdleOnZeroTraffic(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	day1 := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 11, 26, 0, 5, 0, 0, time.UTC)
	expireAt := day1.Add(6 * time.Hour)

	limitedUser := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "limited-idle",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     1200,
		TrafficResetStrategy: "day",
		LastResetAt:          &day1,
		CreatedAt:            day1,
	})
	idleExpiringUser := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "expiring-idle",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		ExpireAt:             &expireAt,
		CreatedAt:            day1,
	})

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return day2 },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	fetcher := &staticSnapshotFetcher{
		nodes: []metrics.NodeTarget{{ID: 1, Name: "exit-1", Enabled: true}},
		snaps: map[int64]metrics.NodeSnapshot{
			1: {
				NodeID:      1,
				NodeName:    "exit-1",
				Timestamp:   day2.Unix(),
				Reachable:   true,
				XrayUp:      true,
				TransitOK:   true,
				IPHealthy:   true,
				UserTraffic: nil, // 0 traffic deltas!
			},
		},
	}

	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{
			PollInterval: 15 * time.Second,
			NodeTimeout:  5 * time.Second,
			Clock:        func() time.Time { return day2 },
		},
		fetcher,
		noopSampleStore{},
		syncer,
		nil,
	)
	require.NoError(t, err)

	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)

	gotLimited, err := st.GetSubscriptionByID(ctx, limitedUser.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", gotLimited.Status)
	assert.Zero(t, gotLimited.TrafficUsedBytes)

	gotExpired, err := st.GetSubscriptionByID(ctx, idleExpiringUser.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", gotExpired.Status)
}

func TestRestartNodeSerializesAndResyncsLiveUsers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	ch := &store.Chain{
		Name:       "direct-exit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: alice.VLESSUUID},
	}))
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: bob.VLESSUUID},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Initial ReconcileCluster writes {alice, bob} to disk config.json.
	require.NoError(t, syncer.ReconcileCluster(ctx))

	// Live-only user mutations: add charlie and disable bob (config.json on disk stays stale!).
	charlie := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "charlie",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, charlie.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: charlie.VLESSUUID},
	}))
	bob.Status = "disabled"
	require.NoError(t, st.UpdateSubscription(ctx, bob))
	require.NoError(t, syncer.SyncUsersLive(ctx))

	// RestartNode must serialize under syncMu, restart Xray ONCE, and immediately re-sync live users
	// so charlie is preserved and disabled bob is NOT resurrected from stale config.json!
	restartsBefore := exitAgent.runner.restartCount()
	ver, err := syncer.RestartNode(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "25.1.1", ver)
	assert.Equal(t, restartsBefore+1, exitAgent.runner.restartCount())
	liveDirect := exitAgent.syncer.Snapshot()["client-v4"]
	assert.Contains(t, liveDirect, topology.FormatChainUserEmail("alice", ch.ID))
	assert.Contains(t, liveDirect, topology.FormatChainUserEmail("charlie", ch.ID))
	assert.NotContains(t, liveDirect, topology.FormatChainUserEmail("bob", ch.ID))

	// Concurrent RestartNode + SyncUsersLive + SyncNode must serialize cleanly under -race.
	var wg sync.WaitGroup
	errCh := make(chan error, 3)
	wg.Add(3)
	go func() {
		defer wg.Done()
		_, err := syncer.RestartNode(ctx, exitNode.ID)
		errCh <- err
	}()
	go func() {
		defer wg.Done()
		errCh <- syncer.SyncUsersLive(ctx)
	}()
	go func() {
		defer wg.Done()
		_, err := syncer.SyncNode(ctx, exitNode.ID)
		errCh <- err
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}
}

func TestReconcileDriftDetectsConfigHashAndRuntimeDrift(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 11, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	relayNode := &store.Node{
		Name:                 "relay-1",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	require.NoError(t, st.CreateNode(ctx, relayNode))

	chainDirect := &store.Chain{
		Name:       "relay-exit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainDirect))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: chainDirect.ID, ClientUUID: alice.VLESSUUID},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Initial ReconcileCluster converges both nodes.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	exitRestarts := exitAgent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	// 1. Steady-state ReconcileDrift: matching config_hash & running Xray must NOT restart Xray.
	// Simulate in-memory live user drift while config_hash matches -> must heal live users without restart!
	relayAgent.syncer.ResetFromConfig(nil)
	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, relayAgent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("alice", chainDirect.ID))

	// 2. Config hash drift (new user added in DB): must push updated config to exit BEFORE relay.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()

	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: chainDirect.ID, ClientUUID: bob.VLESSUUID},
	}))
	require.NoError(t, syncer.ReconcileDrift(ctx))

	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	require.Equal(t, []string{"relay-1"}, gotOrder)
	assert.Contains(t, string(relayAgent.runner.lastConfig()), topology.FormatChainUserEmail("bob", chainDirect.ID))

	// 3. Fail-closed: if downstream exit-1 fails config push during drift, upstream relay-1 MUST NOT be pushed.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()
	exitAgent.runner.mu.Lock()
	exitAgent.runner.testErr = errors.New("simulated exit config test error")
	exitAgent.runner.mu.Unlock()

	exitNode.CoverTLSPort = 9444
	require.NoError(t, st.UpdateNode(ctx, exitNode))

	charlie := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "charlie",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, charlie.ID, []store.SubscriptionChain{
		{ChainID: chainDirect.ID, ClientUUID: charlie.VLESSUUID},
	}))
	// Background ReconcileDrift never silently pushes/restarts running nodes with structural drift
	// (relay-1 gets user-only NoRestart config update for charlie; exit-1 is left pending).
	require.NoError(t, syncer.ReconcileDrift(ctx))
	orderMu.Lock()
	assert.Equal(t, []string{"relay-1"}, applyOrder)
	applyOrder = nil
	orderMu.Unlock()
	// Explicit ApplyPendingChanges attempts exit-1 first, fails closed, and does NOT push relay-1.
	_, err = syncer.ApplyPendingChanges(ctx)
	require.Error(t, err)

	orderMu.Lock()
	gotOrder = append([]string(nil), applyOrder...)
	orderMu.Unlock()
	require.Equal(t, []string{"exit-1"}, gotOrder)
}

func TestSyncerResolveIPsDNSValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	relayNode := &store.Node{
		Name:                 "relay-1",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "external",
		RealitySNI:           "decoy.example.com",
		RealityDest:          "decoy.example.com:443",
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	require.NoError(t, st.CreateNode(ctx, relayNode))

	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@upstream.example.com:1080#HostGW", upstream.ValidateOptions{})
	require.NoError(t, err)
	upEnc, err := box.EncryptString(parsedUp.NormalizedConfig)
	require.NoError(t, err)
	gwRec := &store.ExternalGateway{Name: "HostGW", Protocol: parsedUp.Protocol, ConfigEnc: upEnc}
	require.NoError(t, st.CreateExternalGateway(ctx, gwRec))
	gwID := gwRec.ID
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "relay-gw",
		EntryPort:  8445,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gwID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	var dnsMu sync.Mutex
	dnsTable := map[string][]netip.Addr{}
	resolver := func(_ context.Context, host string) ([]netip.Addr, error) {
		dnsMu.Lock()
		defer dnsMu.Unlock()
		ips, ok := dnsTable[host]
		if !ok {
			return nil, errors.New("simulated nxdomain")
		}
		return ips, nil
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
		ResolveIPs:    resolver,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	setDNS := func(decoyIP, upIP string) {
		dnsMu.Lock()
		defer dnsMu.Unlock()
		dnsTable = map[string][]netip.Addr{}
		if decoyIP != "" {
			dnsTable["decoy.example.com"] = []netip.Addr{netip.MustParseAddr(decoyIP)}
		}
		if upIP != "" {
			dnsTable["upstream.example.com"] = []netip.Addr{netip.MustParseAddr(upIP)}
		}
	}

	// 1. Upstream hostname resolving to loopback fails closed.
	setDNS("203.0.113.70", "127.0.0.1")
	require.Error(t, syncer.ReconcileCluster(ctx))

	// 2. Upstream hostname resolving to cluster exit IP fails closed.
	setDNS("203.0.113.70", "198.51.100.10")
	require.Error(t, syncer.ReconcileCluster(ctx))

	// 3. External REALITY dest resolving to IMDS 169.254.169.254 fails closed.
	setDNS("169.254.169.254", "203.0.113.71")
	require.ErrorIs(t, syncer.ReconcileCluster(ctx), topology.ErrInvalidExternalDest)
	_, err = syncer.SyncNode(ctx, relayNode.ID)
	require.ErrorIs(t, err, topology.ErrInvalidExternalDest)

	// 4. External REALITY dest resolving to cluster relay IP fails closed.
	setDNS("192.0.2.10", "203.0.113.71")
	require.ErrorIs(t, syncer.ReconcileCluster(ctx), topology.ErrInvalidExternalDest)

	// 5. Missing DNS entry (NXDOMAIN) fails closed.
	setDNS("", "203.0.113.71")
	require.ErrorIs(t, syncer.ReconcileCluster(ctx), topology.ErrInvalidExternalDest)

	// 6. Both resolving to clean RFC 5737 public IPs succeeds end-to-end!
	setDNS("203.0.113.70", "203.0.113.71")
	require.NoError(t, syncer.ReconcileCluster(ctx))
}

func TestQuotaReloadPreservesConcurrentAdminDisabled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	day1 := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 11, 26, 0, 5, 0, 0, time.UTC)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return day2 },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "alice-reset-race",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     1200,
		TrafficResetStrategy: "day",
		LastResetAt:          &day1,
		CreatedAt:            day1,
	})
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "bob-limit-race",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     200,
		TrafficResetStrategy: "none",
		CreatedAt:            day1,
	})
	charlie := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "charlie-raise-limit-race",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     200,
		TrafficResetStrategy: "none",
		CreatedAt:            day1,
	})

	// Hold row-level locks via an uncommitted admin transaction so ApplyNodeTraffic blocks
	// on SELECT ... FOR UPDATE and observes the committed disabled/raised-limit edits atomically.
	adminTx, err := st.Pool().Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = adminTx.Rollback(ctx) }()
	var adminPID int32
	require.NoError(t, adminTx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&adminPID))
	_, err = adminTx.Exec(ctx, `UPDATE subscriptions SET status = $1 WHERE id = ANY($2::bigint[])`,
		topology.UserStatusDisabled, []int64{alice.ID, bob.ID})
	require.NoError(t, err)
	_, err = adminTx.Exec(ctx, `UPDATE subscriptions SET traffic_limit_bytes = $1 WHERE id = $2`,
		int64(5000), charlie.ID)
	require.NoError(t, err)

	errCh := make(chan error, 1)
	go func() {
		errCh <- syncer.ApplyNodeTraffic(ctx, day2.Unix(), []metrics.NodeTrafficSnapshot{{
			Mode: metrics.TrafficAccountingModeLegacy,
			Counters: []metrics.TrafficDelta{
				{Username: bob.XrayEmail, UploadBytes: 900},
				{Username: charlie.XrayEmail, UploadBytes: 900},
			},
		}})
	}()

	require.Eventually(t, func() bool {
		var blocked int
		qErr := st.Pool().QueryRow(ctx, `
			SELECT count(*) FROM pg_stat_activity
			WHERE $1 = ANY(pg_blocking_pids(pid))`, adminPID).Scan(&blocked)
		return qErr == nil && blocked > 0
	}, 2*time.Second, 10*time.Millisecond)

	require.NoError(t, adminTx.Commit(ctx))
	require.NoError(t, <-errCh)

	gotAlice, err := st.GetSubscriptionByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, topology.UserStatusDisabled, gotAlice.Status)

	gotBob, err := st.GetSubscriptionByID(ctx, bob.ID)
	require.NoError(t, err)
	assert.Equal(t, topology.UserStatusDisabled, gotBob.Status)

	gotCharlie, err := st.GetSubscriptionByID(ctx, charlie.ID)
	require.NoError(t, err)
	assert.Equal(t, topology.UserStatusActive, gotCharlie.Status)
	assert.Equal(t, int64(5000), gotCharlie.TrafficLimitBytes)
}

func TestNodeStatusTargetedUpdatesAndLiveSyncErrorRecovery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 13, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		HostLabelBase:        "OriginalLabel",
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "direct-1",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. recordNodeTransportError must ONLY touch last_error and NOT overwrite concurrent admin edits!
	staleCopy := *exitNode
	exitNode.HostLabelBase = "AdminUpdatedLabel"
	require.NoError(t, st.UpdateNode(ctx, exitNode))
	require.NoError(t, syncer.recordNodeTransportError(ctx, staleCopy, errors.New("temporary dial timeout")))
	got, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "AdminUpdatedLabel", got.HostLabelBase)
	assert.Equal(t, "temporary dial timeout", got.LastError)

	// 2. FetchNodeSnapshot must update runtime status WITHOUT touching/clobbering last_error.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	// Seed a live-sync error, then verify FetchNodeSnapshot preserves it and clean SyncUsersLive clears it.
	require.NoError(t, st.UpdateNodeLastError(ctx, exitNode.ID, "transient live sync failure"))
	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name, Enabled: true})
	require.NoError(t, err)
	afterSnap, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "transient live sync failure", afterSnap.LastError)

	// 3. Clean SyncUsersLive clears last_error on recovery while keeping runtime version/hash intact!
	require.NoError(t, syncer.SyncUsersLive(ctx))
	afterRecovery, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Empty(t, afterRecovery.LastError)
	assert.Equal(t, "25.1.1", afterRecovery.LastXrayVersion)
	assert.NotEmpty(t, afterRecovery.LastConfigHash)
}

func TestMTLSClientFactoryParsedCertEvictResetAndReload(t *testing.T) {
	t.Parallel()
	dir1 := filepath.Join(t.TempDir(), "pki1")
	dir2 := filepath.Join(t.TempDir(), "pki2")

	ca1, err := pki.InitCA()
	require.NoError(t, err)
	cli1, err := pki.IssueClientCert(ca1)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(dir1, "ca.crt"), filepath.Join(dir1, "ca.key"), ca1))
	require.NoError(t, pki.SaveCertKey(filepath.Join(dir1, "waygated.crt"), filepath.Join(dir1, "waygated.key"), cli1))

	ca2, err := pki.InitCA()
	require.NoError(t, err)
	cli2, err := pki.IssueClientCert(ca2)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(dir2, "ca.crt"), filepath.Join(dir2, "ca.key"), ca2))
	require.NoError(t, pki.SaveCertKey(filepath.Join(dir2, "waygated.crt"), filepath.Join(dir2, "waygated.key"), cli2))

	clock := func() time.Time { return time.Date(2026, 11, 26, 14, 0, 0, 0, time.UTC) }
	agent1 := startRealMTLSAgent(t, ca1, "exit-ca1", nil, nil, "", clock)
	agent2 := startRealMTLSAgent(t, ca2, "exit-ca2", nil, nil, "", clock)

	factory, err := NewMTLSClientFactoryFromFiles(
		filepath.Join(dir1, "ca.crt"),
		filepath.Join(dir1, "waygated.crt"),
		filepath.Join(dir1, "waygated.key"),
		5*time.Second,
	)
	require.NoError(t, err)
	defer factory.Close()

	node1 := store.Node{Name: "exit-ca1", AgentAddr: agent1.addr}
	node2 := store.Node{Name: "exit-ca2", AgentAddr: agent2.addr}

	// Client caching + Evict + Reset.
	c1a, err := factory.ClientForNode(node1)
	require.NoError(t, err)
	c1b, err := factory.ClientForNode(node1)
	require.NoError(t, err)
	require.Same(t, c1a, c1b)
	_, err = c1a.Health(context.Background())
	require.NoError(t, err)

	factory.Evict(agent1.addr)
	c1c, err := factory.ClientForNode(node1)
	require.NoError(t, err)
	require.NotSame(t, c1a, c1c)

	factory.Reset()
	c1d, err := factory.ClientForNode(node1)
	require.NoError(t, err)
	require.NotSame(t, c1c, c1d)

	// Invalid Reload fails closed without clobbering working credentials.
	require.Error(t, factory.Reload([]byte("bad"), []byte("bad"), []byte("bad")))
	_, err = c1d.Health(context.Background())
	require.NoError(t, err)

	// Valid ReloadFromFiles rotates to CA2, evicting cached CA1 clients.
	require.NoError(t, factory.ReloadFromFiles(
		filepath.Join(dir2, "ca.crt"),
		filepath.Join(dir2, "waygated.crt"),
		filepath.Join(dir2, "waygated.key"),
	))

	c2, err := factory.ClientForNode(node2)
	require.NoError(t, err)
	_, err = c2.Health(context.Background())
	require.NoError(t, err)
	// Old CA1 agent should now fail mTLS verification after rotation to CA2.
	c1After, err := factory.ClientForNode(node1)
	require.NoError(t, err)
	_, err = c1After.Health(context.Background())
	require.Error(t, err)
}

type alertCaptureStore struct {
	mu     sync.Mutex
	rules  []metrics.AlertRule
	events []metrics.AlertEvent
	nextID int64
}

func (s *alertCaptureStore) ListAlertRules(context.Context) ([]metrics.AlertRule, error) {
	return append([]metrics.AlertRule(nil), s.rules...), nil
}

func (s *alertCaptureStore) ListActiveAlertEvents(context.Context) ([]metrics.AlertEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var active []metrics.AlertEvent
	for _, ev := range s.events {
		if ev.State == metrics.AlertStateFiring {
			active = append(active, ev)
		}
	}
	return active, nil
}

func (s *alertCaptureStore) CreateAlertEvent(_ context.Context, event metrics.AlertEvent) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	event.ID = s.nextID
	s.events = append(s.events, event)
	return event.ID, nil
}

func (s *alertCaptureStore) ResolveAlertEvent(_ context.Context, eventID int64, resolvedAt time.Time, _ float64, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.events {
		if s.events[i].ID == eventID {
			s.events[i].State = metrics.AlertStateResolved
			ts := resolvedAt
			s.events[i].ResolvedAt = &ts
		}
	}
	return nil
}

func TestFetchNodeSnapshotStoppedXrayKeepsHostTelemetryAndOnlyFiresXrayDown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	exitAgent := startRealMTLSAgent(t, ca, "exit-crashed", nil, nil, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-crashed",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Simulate an Xray crash: systemd reports not running and loopback gRPC refuses connections.
	exitAgent.runner.setRunning(false)
	exitAgent.grpc.setTrafficErr(errors.New("dial tcp 127.0.0.1:10085: connection refused"))

	snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{
		ID:      exitNode.ID,
		Name:    exitNode.Name,
		Enabled: true,
	})
	require.NoError(t, err)
	assert.True(t, snap.Reachable)
	assert.False(t, snap.XrayUp)
	assert.False(t, snap.TransitOK)
	assert.True(t, snap.IPHealthy)
	assert.Positive(t, snap.MemTotalBytes)
	assert.Positive(t, snap.MemUsedBytes)
	assert.Positive(t, snap.DiskUsedPct)
	assert.Positive(t, snap.Load1)
	assert.Empty(t, snap.UserTraffic)

	// Verify Collector + AlertEngine fires ONLY xray_down (NOT false node_down or ip_unhealthy).
	alertStore := &alertCaptureStore{
		rules: []metrics.AlertRule{
			{ID: 1, Name: "Node Down", Metric: metrics.MetricNodeDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 2, Name: "Xray Down", Metric: metrics.MetricXrayDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 3, Name: "IP Unhealthy", Metric: metrics.MetricIPUnhealthy, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "warning", Enabled: true},
		},
	}
	alertEngine, err := metrics.NewAlertEngine(alertStore, nil, metrics.WithClock(clock))
	require.NoError(t, err)
	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{PollInterval: 15 * time.Second, NodeTimeout: 5 * time.Second, Clock: clock},
		syncer,
		noopSampleStore{},
		syncer,
		alertEngine,
	)
	require.NoError(t, err)
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)

	activeAlerts, err := alertStore.ListActiveAlertEvents(ctx)
	require.NoError(t, err)
	require.Len(t, activeAlerts, 1)
	assert.Equal(t, int64(2), activeAlerts[0].RuleID)

	// When Xray IS running and gRPC fails, FetchNodeSnapshot MUST still succeed (HTTP 200 with
	// TrafficError, Issue #176) so host telemetry is preserved and no false node_down alert fires.
	exitAgent.runner.setRunning(true)
	snapGRPCFail, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{
		ID:      exitNode.ID,
		Name:    exitNode.Name,
		Enabled: true,
	})
	require.NoError(t, err)
	assert.True(t, snapGRPCFail.Reachable)
	assert.True(t, snapGRPCFail.XrayUp)
	assert.Positive(t, snapGRPCFail.MemTotalBytes)
	assert.Positive(t, snapGRPCFail.MemUsedBytes)
	assert.Positive(t, snapGRPCFail.DiskUsedPct)
	assert.Positive(t, snapGRPCFail.Load1)
	assert.Empty(t, snapGRPCFail.UserTraffic)
}

func TestReconcileDriftNoRestartOnUserOnlyChangesAndFullRestartOnStructuralOrDown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", nil, nil, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	relayNode := &store.Node{
		Name:                 "relay-1",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	require.NoError(t, st.CreateNode(ctx, relayNode))

	chainRelay := &store.Chain{
		Name:       "relay-exit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainRelay))
	chainExit := &store.Chain{
		Name:       "exit-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainExit))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: chainRelay.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: chainExit.ID, ClientUUID: alice.VLESSUUID},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Initial full ReconcileCluster establishes baseline (1 restart per node).
	require.NoError(t, syncer.ReconcileCluster(ctx))
	exitRestarts := exitAgent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	// 1. User create + disable + ReconcileDrift MUST update on-disk config.json & live users with 0 Xray restarts!
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: chainRelay.ID, ClientUUID: bob.VLESSUUID},
		{ChainID: chainExit.ID, ClientUUID: bob.VLESSUUID},
	}))
	alice.Status = "disabled"
	require.NoError(t, st.UpdateSubscription(ctx, alice))
	require.NoError(t, syncer.SyncUsersLive(ctx))

	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, string(exitAgent.runner.lastConfig()), topology.FormatChainUserEmail("bob", chainExit.ID))
	assert.NotContains(t, string(exitAgent.runner.lastConfig()), topology.FormatChainUserEmail("alice", chainExit.ID))
	assert.Contains(t, string(relayAgent.runner.lastConfig()), topology.FormatChainUserEmail("bob", chainRelay.ID))
	assert.NotContains(t, string(relayAgent.runner.lastConfig()), topology.FormatChainUserEmail("alice", chainRelay.ID))
	assert.Contains(t, exitAgent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("bob", chainExit.ID))
	assert.NotContains(t, exitAgent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("alice", chainExit.ID))

	// 2. Cold-boot syncer (empty in-memory structural hash cache):
	//    - First ReconcileDrift sees matching config_hash -> seeds baseline with 0 restarts!
	//    - Subsequent user addition + ReconcileDrift ALSO triggers 0 restarts!
	coldSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	require.NoError(t, coldSyncer.ReconcileDrift(ctx))
	carol := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "carol",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, carol.ID, []store.SubscriptionChain{
		{ChainID: chainRelay.ID, ClientUUID: carol.VLESSUUID},
		{ChainID: chainExit.ID, ClientUUID: carol.VLESSUUID},
	}))
	require.NoError(t, coldSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, string(exitAgent.runner.lastConfig()), topology.FormatChainUserEmail("carol", chainExit.ID))
	assert.Contains(t, string(relayAgent.runner.lastConfig()), topology.FormatChainUserEmail("carol", chainRelay.ID))

	// 3. Structural change (relay CoverTLSPort changed) must NOT silently restart during ReconcileDrift;
	//    instead PendingChanges surfaces relay-1 and explicit ApplyPendingChanges restarts relay ONLY!
	relayNode.CoverTLSPort = 9444
	require.NoError(t, st.UpdateNode(ctx, relayNode))
	require.NoError(t, coldSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	pending, err := coldSyncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pending.HasPending)
	require.Len(t, pending.Nodes, 1)
	assert.Equal(t, relayNode.ID, pending.Nodes[0].NodeID)
	_, err = coldSyncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
	relayRestarts = relayAgent.runner.restartCount()

	// 4. Stopped Xray MUST trigger recovery restart on existing on-disk config during ReconcileDrift!
	exitAgent.runner.mu.Lock()
	exitAgent.runner.running = false
	exitAgent.runner.recoverOnRestart = true
	exitAgent.runner.mu.Unlock()
	require.NoError(t, coldSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	exitRestarts = exitAgent.runner.restartCount()

	// 5. Cold boot with user-only drifted disk hash uses persisted last_structural_hash -> 0 restarts!
	dave := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "dave",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, dave.ID, []store.SubscriptionChain{
		{ChainID: chainRelay.ID, ClientUUID: dave.VLESSUUID},
		{ChainID: chainExit.ID, ClientUUID: dave.VLESSUUID},
	}))
	coldDriftedSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	pendingCold, err := coldDriftedSyncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.False(t, pendingCold.HasPending, "user-only drift after cold boot must not require restart")
	require.NoError(t, coldDriftedSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, string(exitAgent.runner.lastConfig()), topology.FormatChainUserEmail("dave", chainExit.ID))
	assert.Contains(t, string(relayAgent.runner.lastConfig()), topology.FormatChainUserEmail("dave", chainRelay.ID))
}

type realMTLSAgentOptions struct {
	transitProber agent.TransitProber
	certExpiryFn  func() *float64
}

func startRealMTLSAgentWithOptions(
	t *testing.T,
	ca *pki.CA,
	nodeName string,
	clock func() time.Time,
	opts realMTLSAgentOptions,
) *liveAgentInstance {
	t.Helper()

	nodeCert, err := pki.IssueNodeCert(
		ca,
		nodeName,
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{nodeName + ".example.com"},
	)
	require.NoError(t, err)
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)

	runner := &recordingXrayRunner{
		nodeName: nodeName,
		running:  true,
		version:  "25.1.1",
	}
	stateDir := filepath.Join(t.TempDir(), nodeName+"-state")
	xrayMgr, err := agent.NewXrayManager(agent.XrayManagerConfig{
		ConfigPath:          filepath.Join(stateDir, "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	mockGRPC := &mockAgentGRPC{}
	userSyncer, err := agent.NewUserSyncer(mockGRPC)
	require.NoError(t, err)

	procDir := t.TempDir()
	writeProcFixtures(t, procDir)
	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    clock,
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 12 << 30, 60 << 30, nil
		},
	})

	srv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "node",
		AgentVersion:  "0.3.0-test",
		TLSConfig:     srvTLS,
		XrayManager:   xrayMgr,
		GRPCClient:    mockGRPC,
		UserSyncer:    userSyncer,
		SysMetrics:    sysMetrics,
		TransitProber: opts.transitProber,
		CertExpiryFn:  opts.certExpiryFn,
		Clock:         clock,
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		assert.NoErrorf(t, <-done, "agent server %s exited with error", nodeName)
	})

	return &liveAgentInstance{
		addr:   ln.Addr().String(),
		runner: runner,
		grpc:   mockGRPC,
		syncer: userSyncer,
	}
}

func startLocalTLS13Listener(t *testing.T, ca *pki.CA, sni string) string {
	t.Helper()

	leaf, err := pki.IssueNodeCert(
		ca,
		sni,
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{sni},
	)
	require.NoError(t, err)
	cert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	require.NoError(t, err)
	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", tlsCfg)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				if tc, ok := c.(*tls.Conn); ok {
					_ = tc.Handshake()
				}
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return ln.Addr().String()
}

func TestStructuralHashChainRoutingAndVisionPropagation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 17, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	exit1Agent := startRealMTLSAgent(t, ca, "exit-1", nil, nil, "", clock)
	exit2Agent := startRealMTLSAgent(t, ca, "exit-2", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-vision", nil, nil, "", clock)

	e1Priv, e1Pub, e1SID := testRealityKeyPair(t)
	e1PrivEnc, err := box.EncryptString(e1Priv)
	require.NoError(t, err)
	e2Priv, e2Pub, e2SID := testRealityKeyPair(t)
	e2PrivEnc, err := box.EncryptString(e2Priv)
	require.NoError(t, err)
	rPriv, rPub, rSID := testRealityKeyPair(t)
	rPrivEnc, err := box.EncryptString(rPriv)
	require.NoError(t, err)

	exit1 := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exit1Agent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit1.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		ClientTransport:      "xhttp",
		RealityPrivateKeyEnc: e1PrivEnc,
		RealityPublicKey:     e1Pub,
		RealityShortID:       e1SID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exit1))

	exit2 := &store.Node{
		Name:                 "exit-2",
		AgentAddr:            exit2Agent.addr,
		PublicIPv4:           "198.51.100.20",
		RealityMode:          "self_steal",
		RealitySNI:           "exit2.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8445,
		ClientTransport:      "vision",
		RealityPrivateKeyEnc: e2PrivEnc,
		RealityPublicKey:     e2Pub,
		RealityShortID:       e2SID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exit2))

	relayNode := &store.Node{
		Name:                 "relay-vision",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      "vision",
		RealityPrivateKeyEnc: rPrivEnc,
		RealityPublicKey:     rPub,
		RealityShortID:       rSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))

	chainRelayExit2 := &store.Chain{
		Name:       "relay-exit2",
		EntryPort:  8446,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exit2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainRelayExit2))

	chainRelayExit1 := &store.Chain{
		Name:       "relay-exit1-secondary",
		EntryPort:  8446,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exit1.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainRelayExit1))

	chainExit1 := &store.Chain{
		Name:       "exit1-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exit1.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainExit1))

	chainExit2 := &store.Chain{
		Name:       "exit2-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exit2.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainExit2))

	chainBlackhole := &store.Chain{
		Name:       "relay-blackhole",
		EntryPort:  8447,
		EgressMode: topology.ChainModeBlackhole,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainBlackhole))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: chainRelayExit2.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: chainExit1.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: chainExit2.ID, ClientUUID: alice.VLESSUUID},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Initial reconcile verifies Vision transport and chain hop outbound propagation.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	relayCfg := string(relayAgent.runner.lastConfig())
	assert.Contains(t, relayCfg, `"network":"tcp"`)
	assert.Contains(t, relayCfg, `"flow":"xtls-rprx-vision"`)
	assert.Contains(t, relayCfg, `"198.51.100.20"`)
	assert.Contains(t, relayCfg, `"exit2.example.com"`)
	exit2Cfg := string(exit2Agent.runner.lastConfig())
	assert.Contains(t, exit2Cfg, `"network":"tcp"`)
	assert.Contains(t, exit2Cfg, `"flow":"xtls-rprx-vision"`)

	exit1Restarts := exit1Agent.runner.restartCount()
	exit2Restarts := exit2Agent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	// 2. Adding users bound only to primary chains MUST keep structuralHash IDENTICAL -> 0 restarts!
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: chainRelayExit2.ID, ClientUUID: bob.VLESSUUID},
		{ChainID: chainExit1.ID, ClientUUID: bob.VLESSUUID},
		{ChainID: chainExit2.ID, ClientUUID: bob.VLESSUUID},
	}))
	relayOnly := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "relayonly",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, relayOnly.ID, []store.SubscriptionChain{
		{ChainID: chainRelayExit2.ID, ClientUUID: relayOnly.VLESSUUID},
	}))

	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exit1Restarts, exit1Agent.runner.restartCount())
	assert.Equal(t, exit2Restarts, exit2Agent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	// Verify Vision live user sync passes xtls-rprx-vision flow to relay.
	foundVisionLiveFlow := false
	bobRelayEmail := topology.FormatChainUserEmail("bob", chainRelayExit2.ID)
	for _, call := range relayAgent.grpc.snapshotCalls() {
		if call.op == "add" && call.email == bobRelayEmail && call.flow == topology.VLESSFlowVision {
			foundVisionLiveFlow = true
			break
		}
	}
	require.Truef(t, foundVisionLiveFlow, "expected SyncUsersLive to pass flow=%q on vision relay", topology.VLESSFlowVision)

	// 3. Binding a user to secondary chain sharing (relay-vision, 8446) MUST change structuralHash
	//    on relay-vision ONLY (adds routing.rules entry) -> restarts relay-vision, 0 restarts on exits!
	carol := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "carol",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, carol.ID, []store.SubscriptionChain{
		{ChainID: chainRelayExit1.ID, ClientUUID: carol.VLESSUUID},
		{ChainID: chainExit1.ID, ClientUUID: carol.VLESSUUID},
		{ChainID: chainExit2.ID, ClientUUID: carol.VLESSUUID},
	}))

	loadedBefore, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	_, _, exit1StructWithCarol, err := renderNodeConfig(loadedBefore.state, "exit-1")
	require.NoError(t, err)
	_, _, relayStructWithCarol, err := renderNodeConfig(loadedBefore.state, "relay-vision")
	require.NoError(t, err)

	stateWithoutCarolSec := loadedBefore.state
	carolSecEmail := topology.FormatChainUserEmail("carol", chainRelayExit1.ID)
	stateWithoutCarolSec.Bindings = slices.DeleteFunc(append([]topology.SubscriptionBinding(nil), loadedBefore.state.Bindings...), func(b topology.SubscriptionBinding) bool {
		return b.ChainID == chainRelayExit1.ID && b.XrayEmail == "carol"
	})
	_, _, exit1StructWithoutCarol, err := renderNodeConfig(stateWithoutCarolSec, "exit-1")
	require.NoError(t, err)
	_, _, relayStructWithoutCarol, err := renderNodeConfig(stateWithoutCarolSec, "relay-vision")
	require.NoError(t, err)
	require.NotEqual(t, relayStructWithoutCarol, relayStructWithCarol)
	require.Equal(t, exit1StructWithoutCarol, exit1StructWithCarol)

	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exit1Restarts, exit1Agent.runner.restartCount())
	assert.Equal(t, exit2Restarts, exit2Agent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount(), "ReconcileDrift must not silently restart on secondary chain routing change")
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, exit1Restarts, exit1Agent.runner.restartCount())
	assert.Equal(t, exit2Restarts, exit2Agent.runner.restartCount())
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
	assert.Contains(t, string(relayAgent.runner.lastConfig()), carolSecEmail)
	relayRestarts = relayAgent.runner.restartCount()

	// Unbinding carol from secondary chain removes the routing rule -> pending on relay, applied explicitly with 0 exit restarts!
	require.NoError(t, st.SetSubscriptionChains(ctx, carol.ID, []store.SubscriptionChain{
		{ChainID: chainExit1.ID, ClientUUID: carol.VLESSUUID},
		{ChainID: chainExit2.ID, ClientUUID: carol.VLESSUUID},
	}))
	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, exit1Restarts, exit1Agent.runner.restartCount())
	assert.Equal(t, exit2Restarts, exit2Agent.runner.restartCount())
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())

	// Bind carol to primary chainRelayExit2 + exit chains and create a blackhole-chain user to verify SubProvider!
	require.NoError(t, st.SetSubscriptionChains(ctx, carol.ID, []store.SubscriptionChain{
		{ChainID: chainRelayExit2.ID, ClientUUID: carol.VLESSUUID},
		{ChainID: chainExit1.ID, ClientUUID: carol.VLESSUUID},
		{ChainID: chainExit2.ID, ClientUUID: carol.VLESSUUID},
	}))
	blackholeUser := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "blackholed",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, blackholeUser.ID, []store.SubscriptionChain{
		{ChainID: chainBlackhole.ID, ClientUUID: blackholeUser.VLESSUUID},
	}))

	subProv, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		Clock:      clock,
	})
	require.NoError(t, err)

	// Carol: gets relay-vision (tcp/vision on :8446), exit-1 (xhttp on :443), exit-2 (tcp/vision on :443)!
	carolProf, err := subProv.GetProfileByToken(ctx, carol.SubToken)
	require.NoError(t, err)
	require.Len(t, carolProf.Endpoints, 3)
	byHost := make(map[string]sub.Endpoint, len(carolProf.Endpoints))
	for _, ep := range carolProf.Endpoints {
		byHost[ep.Host] = ep
	}
	epRelay := byHost["192.0.2.10"]
	assert.Equal(t, "tcp", epRelay.Transport)
	assert.Equal(t, topology.VLESSFlowVision, epRelay.Flow)
	assert.Equal(t, 8446, epRelay.Port)

	epExit1 := byHost["198.51.100.10"]
	assert.Equal(t, "xhttp", epExit1.Transport)
	assert.Empty(t, epExit1.Flow)
	assert.Equal(t, 443, epExit1.Port)

	epExit2 := byHost["198.51.100.20"]
	assert.Equal(t, "tcp", epExit2.Transport)
	assert.Equal(t, topology.VLESSFlowVision, epExit2.Flow)
	assert.Equal(t, 443, epExit2.Port)

	// Verify VLESS subscription output actually emits type=tcp and flow=xtls-rprx-vision for vision endpoints.
	subHandler, err := sub.NewHandler("sub-vision", subProv, sub.WithClock(clock), sub.WithBaseURL("https://sub.example.com"))
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	subHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub-vision/"+carol.SubToken+"?format=vless", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	rawVLESS, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rec.Body.String()))
	require.NoError(t, err)
	assert.Contains(t, string(rawVLESS), "type=tcp")
	assert.Contains(t, string(rawVLESS), "flow=xtls-rprx-vision")

	// Blackhole chain user MUST get 0 endpoints (fail closed).
	bhProf, err := subProv.GetProfileByToken(ctx, blackholeUser.SubToken)
	require.NoError(t, err)
	assert.Empty(t, bhProf.Endpoints)

	// Disabling exit-2 must omit chainRelayExit2 & chainExit2 from subscriptions
	// while still publishing enabled exit-1.
	exit2.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, exit2))
	subProv.Invalidate()
	carolAfterDisable, err := subProv.GetProfileByToken(ctx, carol.SubToken)
	require.NoError(t, err)
	require.Len(t, carolAfterDisable.Endpoints, 1)
	assert.Equal(t, "198.51.100.10", carolAfterDisable.Endpoints[0].Host)

	relayOnlyProf, err := subProv.GetProfileByToken(ctx, relayOnly.SubToken)
	require.NoError(t, err)
	assert.Empty(t, relayOnlyProf.Endpoints)
}

func TestActiveChainTransitProbeAndAlertEngine(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	// Start a real in-memory TLS 1.3 listener representing exit-b's transit port.
	exitBListenAddr := startLocalTLS13Listener(t, ca, "exit-b.example.com")

	var exitBReachable atomic.Bool
	exitBReachable.Store(false)

	var (
		probedMu    sync.Mutex
		probedAddrs []string
	)
	transitProber := agent.NewTransitProber(agent.TransitProberConfig{
		DefaultTimeout: 2 * time.Second,
		DialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			probedMu.Lock()
			probedAddrs = append(probedAddrs, addr)
			probedMu.Unlock()

			if addr == "198.51.100.20:9444" && exitBReachable.Load() {
				return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(dialCtx, network, exitBListenAddr)
			}
			return nil, errors.New("connection refused")
		},
	})

	exitAAgent := startRealMTLSAgent(t, ca, "exit-a", nil, nil, "", clock)
	exitBAgent := startRealMTLSAgent(t, ca, "exit-b", nil, nil, "", clock)
	relayAgent := startRealMTLSAgentWithOptions(t, ca, "relay-1", clock, realMTLSAgentOptions{
		transitProber: transitProber,
	})

	eaPriv, eaPub, eaSID := testRealityKeyPair(t)
	eaPrivEnc, err := box.EncryptString(eaPriv)
	require.NoError(t, err)
	ebPriv, ebPub, ebSID := testRealityKeyPair(t)
	ebPrivEnc, err := box.EncryptString(ebPriv)
	require.NoError(t, err)
	rPriv, rPub, rSID := testRealityKeyPair(t)
	rPrivEnc, err := box.EncryptString(rPriv)
	require.NoError(t, err)

	exitA := &store.Node{
		Name:                 "exit-a",
		AgentAddr:            exitAAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit-a.example.com",
		CoverTLSPort:         9443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: eaPrivEnc,
		RealityPublicKey:     eaPub,
		RealityShortID:       eaSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitA))
	exitB := &store.Node{
		Name:                 "exit-b",
		AgentAddr:            exitBAgent.addr,
		PublicIPv4:           "198.51.100.20",
		RealityMode:          "self_steal",
		RealitySNI:           "exit-b.example.com",
		CoverTLSPort:         9443,
		TransitPort:          9444,
		RealityPrivateKeyEnc: ebPrivEnc,
		RealityPublicKey:     ebPub,
		RealityShortID:       ebSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitB))
	relayNode := &store.Node{
		Name:                 "relay-1",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: rPrivEnc,
		RealityPublicKey:     rPub,
		RealityShortID:       rSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "relay-to-exit-b",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		AgentTimeout:  5 * time.Second,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Reconcile so relay-1 has active client-v4 inbound (passive inbound check passes).
	require.NoError(t, syncer.ReconcileCluster(ctx))

	alertStore := &alertCaptureStore{
		rules: []metrics.AlertRule{
			{ID: 1, Name: "Node Down", Metric: metrics.MetricNodeDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 2, Name: "Xray Down", Metric: metrics.MetricXrayDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 3, Name: "Transit Down", Metric: metrics.MetricTransitDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
		},
	}
	alertEngine, err := metrics.NewAlertEngine(alertStore, nil, metrics.WithClock(clock))
	require.NoError(t, err)

	target := metrics.NodeTarget{ID: relayNode.ID, Name: relayNode.Name, Enabled: true}

	// 1. Exit-b transit port is unreachable -> TransitOK=false and AlertEngine fires transit_down!
	snapDown, err := syncer.FetchNodeSnapshot(ctx, target)
	require.NoError(t, err)
	assert.True(t, snapDown.Reachable)
	assert.True(t, snapDown.XrayUp)
	assert.False(t, snapDown.TransitOK)
	probedMu.Lock()
	gotAddrs := append([]string(nil), probedAddrs...)
	probedAddrs = nil
	probedMu.Unlock()
	require.Equal(t, []string{"198.51.100.20:9444"}, gotAddrs)

	transitions, err := alertEngine.Evaluate(ctx, []metrics.NodeSnapshot{snapDown})
	require.NoError(t, err)
	require.Len(t, transitions, 1)
	assert.Equal(t, int64(3), transitions[0].RuleID)
	assert.Equal(t, metrics.AlertStateFiring, transitions[0].State)

	// 2. Exit-b transit port becomes reachable -> TransitOK=true and AlertEngine resolves transit_down!
	exitBReachable.Store(true)
	snapUp, err := syncer.FetchNodeSnapshot(ctx, target)
	require.NoError(t, err)
	assert.True(t, snapUp.Reachable)
	assert.True(t, snapUp.XrayUp)
	assert.True(t, snapUp.TransitOK)
	transitions, err = alertEngine.Evaluate(ctx, []metrics.NodeSnapshot{snapUp})
	require.NoError(t, err)
	require.Len(t, transitions, 1)
	assert.Equal(t, int64(3), transitions[0].RuleID)
	assert.Equal(t, metrics.AlertStateResolved, transitions[0].State)

	// 3. Disabling the chain's downstream hop (exit-b) MUST fail closed (TransitOK=false)
	//    even though exit-a is still enabled!
	exitB.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, exitB))
	snapDisabledTarget, err := syncer.FetchNodeSnapshot(ctx, target)
	require.NoError(t, err)
	assert.False(t, snapDisabledTarget.TransitOK)

	// 4. Verify address family & wg0 probe target collection across multi-hop chains.
	allNodes := []store.Node{
		{ID: 1, Name: "entry", Enabled: true, PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10", WGIP: "10.250.0.1"},
		{ID: 2, Name: "next-v6", Enabled: true, PublicIPv6: "2001:db8::20", RealitySNI: "next-v6.example.com", TransitPort: 9444},
		{ID: 3, Name: "next-wg", Enabled: true, WGIP: "10.250.0.3"},
		{ID: 4, Name: "next-disabled", Enabled: false, PublicIPv4: "198.51.100.40", RealitySNI: "disabled.example.com", TransitPort: 9444},
	}
	tgts, ok := collectGraphOutgoingProbeTargets(1, []store.Chain{
		{
			ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []store.ChainHop{{HopOrder: 0, NodeID: int64Ptr(1)}, {HopOrder: 1, NodeID: int64Ptr(2), TransitFamily: topology.TransitFamilyIPv6}},
		},
		{
			ID: 2, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []store.ChainHop{{HopOrder: 0, NodeID: int64Ptr(1)}, {HopOrder: 1, NodeID: int64Ptr(3), TransitFamily: topology.TransitFamilyWG0}},
		},
	}, allNodes)
	require.True(t, ok)
	assert.Equal(t, []transitProbeTarget{
		{FromNodeID: 1, IP: "2001:db8::20", Port: 9444, SNI: "next-v6.example.com", TargetNodeName: "next-v6"},
		{FromNodeID: 1, IP: "10.250.0.3", Port: 8444, Mode: proto.TransitProbeModeTCP, TargetNodeName: "next-wg"},
	}, tgts)

	_, okDisabled := collectGraphOutgoingProbeTargets(1, []store.Chain{
		{
			ID: 3, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []store.ChainHop{{HopOrder: 0, NodeID: int64Ptr(1)}, {HopOrder: 1, NodeID: int64Ptr(4), TransitFamily: topology.TransitFamilyIPv4}},
		},
	}, allNodes)
	assert.False(t, okDisabled)
}

func TestMTLSClientFactoryReloaderGenerationRefreshAndCertExpiryDays(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	// Fail closed on nil or uninitialized ClientTLSReloader.
	_, err := NewMTLSClientFactoryFromReloader(nil, 5*time.Second)
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = NewMTLSClientFactoryFromReloader(&pki.ClientTLSReloader{}, 5*time.Second)
	require.ErrorIs(t, err, ErrInvalidConfig)

	pkiDir := filepath.Join(t.TempDir(), "pki")
	caPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	certPath := filepath.Join(pkiDir, "waygated.crt")
	keyPath := filepath.Join(pkiDir, "waygated.key")

	ca1, err := pki.InitCA()
	require.NoError(t, err)
	cli1, err := pki.IssueClientCert(ca1)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(caPath, caKeyPath, ca1))
	require.NoError(t, pki.SaveCertKey(certPath, keyPath, cli1))

	ca2, err := pki.InitCA()
	require.NoError(t, err)
	cli2, err := pki.IssueClientCert(ca2)
	require.NoError(t, err)

	var nowMu sync.Mutex
	curNow := time.Now().UTC()
	clock := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curNow
	}

	var agentCertExpiry atomic.Pointer[float64]
	setAgentExpiry := func(v *float64) {
		agentCertExpiry.Store(v)
	}
	initAgentDays := 12.5
	setAgentExpiry(&initAgentDays)

	agent1 := startRealMTLSAgentWithOptions(t, ca1, "exit-ca1", clock, realMTLSAgentOptions{
		certExpiryFn: agentCertExpiry.Load,
	})
	agent2 := startRealMTLSAgentWithOptions(t, ca2, "exit-ca2", clock, realMTLSAgentOptions{
		certExpiryFn: agentCertExpiry.Load,
	})

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactoryFromReloader(reloader, 5*time.Second)
	require.NoError(t, err)
	defer factory.Close()

	node1 := &store.Node{
		Name:                 "exit-ca1",
		AgentAddr:            agent1.addr,
		PublicIPv4:           "198.51.100.11",
		RealityMode:          "self_steal",
		RealitySNI:           "exit1.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: "unused",
		RealityPublicKey:     "unused",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node1))
	node2 := store.Node{Name: "exit-ca2", AgentAddr: agent2.addr}

	// 1. Initial client works against agent1 and is cached across calls.
	c1a, err := factory.ClientForNode(*node1)
	require.NoError(t, err)
	c1b, err := factory.ClientForNode(*node1)
	require.NoError(t, err)
	require.Same(t, c1a, c1b)
	_, err = c1a.Health(ctx)
	require.NoError(t, err)

	// 2. FetchNodeSnapshot propagates minimum CertExpiryDays between agent health & client/CA cert!
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	target1 := metrics.NodeTarget{ID: node1.ID, Name: node1.Name, Enabled: true}
	snap1, err := syncer.FetchNodeSnapshot(ctx, target1)
	require.NoError(t, err)
	require.NotNil(t, snap1.CertExpiryDays)
	assert.InDelta(t, 12.5, *snap1.CertExpiryDays, 0.01)

	// When agent reports nil CertExpiryDays, fall back to factory.MinExpiryDays(now).
	setAgentExpiry(nil)
	snapFallback, err := syncer.FetchNodeSnapshot(ctx, target1)
	require.NoError(t, err)
	factoryDays := factory.MinExpiryDays(clock())
	require.NotNil(t, factoryDays)
	require.NotNil(t, snapFallback.CertExpiryDays)
	assert.InDelta(t, *factoryDays, *snapFallback.CertExpiryDays, 0.01)

	// When client cert is closer to expiry than agent cert, use client cert expiry and verify AlertEngine fires cert_expiry_days!
	highAgentDays := 25.0
	setAgentExpiry(&highAgentDays)
	nowMu.Lock()
	// Advance clock so client cert (DefaultLeafValidity) has ~5 days remaining (< 14d threshold and < 25d agent cert).
	curNow = curNow.Add(pki.DefaultLeafValidity - 5*24*time.Hour)
	nowMu.Unlock()

	snapClientExpiring, err := syncer.FetchNodeSnapshot(ctx, target1)
	require.NoError(t, err)
	require.NotNil(t, snapClientExpiring.CertExpiryDays)
	assert.Positive(t, *snapClientExpiring.CertExpiryDays)
	assert.Less(t, *snapClientExpiring.CertExpiryDays, 14.0)

	alertStore := &alertCaptureStore{
		rules: []metrics.AlertRule{
			{ID: 10, Name: "Cert Expiring", Metric: metrics.MetricCertExpiryDays, Operator: metrics.OpLT, Threshold: 14, DurationSec: 0, Severity: "warning", Enabled: true},
		},
	}
	alertEngine, err := metrics.NewAlertEngine(alertStore, nil, metrics.WithClock(clock))
	require.NoError(t, err)
	transitions, err := alertEngine.Evaluate(ctx, []metrics.NodeSnapshot{snapClientExpiring})
	require.NoError(t, err)
	require.Len(t, transitions, 1)
	assert.Equal(t, int64(10), transitions[0].RuleID)
	assert.Equal(t, metrics.AlertStateFiring, transitions[0].State)

	// Reset clock to current time before rotating certs.
	nowMu.Lock()
	curNow = time.Now().UTC()
	nowMu.Unlock()

	// 3. Rotate PEM files on disk to CA2 and call reloader.Reload() directly -> ClientForNode detects
	//    generation bump automatically, evicts cached CA1 clients, connects to agent2, and rejects agent1!
	require.NoError(t, pki.SaveCA(caPath, caKeyPath, ca2))
	require.NoError(t, pki.SaveCertKey(certPath, keyPath, cli2))
	require.NoError(t, reloader.Reload())

	c1AfterGenBump, err := factory.ClientForNode(*node1)
	require.NoError(t, err)
	require.NotSame(t, c1a, c1AfterGenBump)
	_, err = c1AfterGenBump.Health(ctx)
	require.Error(t, err)

	c2, err := factory.ClientForNode(node2)
	require.NoError(t, err)
	_, err = c2.Health(ctx)
	require.NoError(t, err)

	// 4. ReloadReloader() fails closed on corrupt PEM while keeping active CA2 credentials working,
	//    then cleanly rotates back to CA1.
	require.NoError(t, os.WriteFile(certPath, []byte("not-a-pem"), 0o600))
	require.Error(t, factory.ReloadReloader())
	_, err = c2.Health(ctx)
	require.NoError(t, err)

	require.NoError(t, pki.SaveCA(caPath, caKeyPath, ca1))
	require.NoError(t, pki.SaveCertKey(certPath, keyPath, cli1))
	require.NoError(t, factory.ReloadReloader())
	c1Restored, err := factory.ClientForNode(*node1)
	require.NoError(t, err)
	_, err = c1Restored.Health(ctx)
	require.NoError(t, err)

	// Also verify static NewMTLSClientFactory MinExpiryDays returns a positive finite value.
	staticFactory, err := NewMTLSClientFactory(ca1.CertPEM, cli1.CertPEM, cli1.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	defer staticFactory.Close()
	require.NoError(t, staticFactory.ReloadReloader())
	staticDays := staticFactory.MinExpiryDays(clock())
	wantStaticDays := pki.DefaultLeafValidity.Hours() / 24.0
	require.NotNil(t, staticDays)
	assert.InDelta(t, wantStaticDays, *staticDays, 1.0)
}

func TestSyncUsersLive_MultiChainRoutingAndRestartFreePrimary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	var nowMu sync.Mutex
	curNow := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curNow
	}

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", nil, nil, "", clock)

	ePriv, ePub, eSID := testRealityKeyPair(t)
	ePrivEnc, err := box.EncryptString(ePriv)
	require.NoError(t, err)
	rPriv, rPub, rSID := testRealityKeyPair(t)
	rPrivEnc, err := box.EncryptString(rPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: ePrivEnc,
		RealityPublicKey:     ePub,
		RealityShortID:       eSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	relayNode := &store.Node{
		Name:                 "relay-1",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: rPrivEnc,
		RealityPublicKey:     rPub,
		RealityShortID:       rSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))

	cPrimary := &store.Chain{
		Name:       "primary-port443",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	cSecondary := &store.Chain{
		Name:       "secondary-port443",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	cOtherPort := &store.Chain{
		Name:       "dedicated-8446",
		EntryPort:  8446,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, cPrimary))
	require.NoError(t, st.CreateChain(ctx, cSecondary))
	require.NoError(t, st.CreateChain(ctx, cOtherPort))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: clock(),
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: alice.VLESSUUID},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Initial ReconcileCluster establishes baseline.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	exitRestarts := exitAgent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	assertRelayChainRule := func(t *testing.T, email, wantOutbound string) {
		t.Helper()
		var cfg struct {
			Routing struct {
				Rules []driverxray.RoutingRule `json:"rules"`
			} `json:"routing"`
		}
		require.NoError(t, json.Unmarshal(relayAgent.runner.lastConfig(), &cfg))
		found := ""
		for _, r := range cfg.Routing.Rules {
			if slices.Contains(r.User, email) {
				found = r.OutboundTag
				break
			}
		}
		require.Equalf(t, wantOutbound, found, "relay routing rule for %q", email)
	}

	// 1. Primary chain user add stays 100% restart-free (gRPC only).
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: clock(),
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: bob.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, relayAgent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("bob", cPrimary.ID))

	// 2. Adding a user on secondary chain sharing port 443 marks relay-1 pending without silent restart;
	//    explicit ApplyPendingChanges applies relay-1 while keeping exit-1 restart-free!
	carol := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "carol",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: clock(),
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, carol.ID, []store.SubscriptionChain{
		{ChainID: cSecondary.ID, ClientUUID: carol.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	pendingRelay, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pendingRelay.HasPending)
	require.Len(t, pendingRelay.Nodes, 1)
	assert.Equal(t, relayNode.ID, pendingRelay.Nodes[0].NodeID)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assertRelayChainRule(t, topology.FormatChainUserEmail("carol", cSecondary.ID), fmt.Sprintf("egress-c%d", cSecondary.ID))
	relayRestarts = relayAgent.runner.restartCount()

	// 3. Subsequent primary-chain user change while carol remains on secondary chain stays 100% restart-free!
	dave := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "dave",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: clock(),
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, dave.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: dave.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, relayAgent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("dave", cPrimary.ID))

	// 4. Moving carol from cSecondary -> dedicated port cOtherPort marks relay-1 pending without silent restart;
	//    explicit ApplyPendingChanges removes the secondary routing rule!
	require.NoError(t, st.SetSubscriptionChains(ctx, carol.ID, []store.SubscriptionChain{
		{ChainID: cOtherPort.ID, ClientUUID: carol.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assertRelayChainRule(t, topology.FormatChainUserEmail("carol", cSecondary.ID), "")
	relayRestarts = relayAgent.runner.restartCount()

	// 5. Quota re-activation of a limited user on cSecondary via ApplyNodeTraffic queues relay pending (no silent restart),
	//    and explicit ApplyPendingChanges applies the rule!
	quotaUser := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "quotasecondary",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     1000,
		TrafficResetStrategy: "day",
		CreatedAt:            clock().Add(-24 * time.Hour),
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, quotaUser.ID, []store.SubscriptionChain{
		{ChainID: cSecondary.ID, ClientUUID: quotaUser.VLESSUUID},
	}))
	nextDay := clock().Add(24 * time.Hour)
	nowMu.Lock()
	curNow = nextDay
	nowMu.Unlock()
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, nextDay.Unix(), nil))
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assertRelayChainRule(t, topology.FormatChainUserEmail("quotasecondary", cSecondary.ID), fmt.Sprintf("egress-c%d", cSecondary.ID))
	relayRestarts = relayAgent.runner.restartCount()

	// 6. Cold-boot syncer uses persisted last_structural_hash: unchanged secondary user stays restart-free;
	//    disabling the cSecondary user surfaces in PendingChanges without silent restart.
	coldWithSecondary, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	require.NoError(t, coldWithSecondary.SyncUsersLive(ctx))
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())

	quotaUser.Status = "disabled"
	require.NoError(t, st.UpdateSubscription(ctx, quotaUser))
	coldPrimaryOnly, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	require.NoError(t, coldPrimaryOnly.SyncUsersLive(ctx))
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	pendingAfterDisable, err := coldPrimaryOnly.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pendingAfterDisable.HasPending)
	_, err = coldPrimaryOnly.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
}

type mockTransitProbeClient struct {
	fn func(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error)
}

func (m *mockTransitProbeClient) ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	return m.fn(ctx, req)
}

func TestTransitTargetProbes_ConcurrentDualStackCancelAndBudget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 10*time.Second)
	require.NoError(t, err)
	defer factory.Close()

	targets := []transitProbeTarget{
		{IP: "198.51.100.20", Port: 9444, SNI: "exit-dual.example.com"},
		{IP: "2001:db8::20", Port: 9444, SNI: "exit-dual.example.com"},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		AgentTimeout:  10 * time.Second,
	})
	require.NoError(t, err)

	// 1. Budget reserves 2s RPC headroom and clamps to [1, MaxProbeTimeoutSec].
	sec, rpc := syncer.transitProbeBudget(ctx)
	assert.Equal(t, 8, sec)
	assert.Equal(t, 10*time.Second, rpc)

	dlCtx, dlCancel := context.WithTimeout(ctx, 6*time.Second+500*time.Millisecond)
	secDL, rpcDL := syncer.transitProbeBudget(dlCtx)
	dlCancel()
	assert.Equal(t, 4, secDL)
	assert.Equal(t, 6*time.Second, rpcDL)

	shortCtx, shortCancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	secShort, rpcShort := syncer.transitProbeBudget(shortCtx)
	shortCancel()
	assert.Equal(t, 1, secShort)
	assert.Positive(t, rpcShort)
	assert.LessOrEqual(t, rpcShort, 1500*time.Millisecond)

	bigSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		AgentTimeout:  30 * time.Second,
	})
	require.NoError(t, err)
	secBig, rpcBig := bigSyncer.transitProbeBudget(ctx)
	assert.Equal(t, proto.MaxProbeTimeoutSec, secBig)
	assert.Equal(t, time.Duration(proto.MaxProbeTimeoutSec)*time.Second+transitProbeRPCHeadroom, rpcBig)

	// 2. Concurrent dual-stack success: both IPv4 & IPv6 probes MUST run in parallel (~1x wall time, not 2x).
	started := make(chan string, 2)
	release := make(chan struct{})
	var seenTimeoutSec atomic.Int32
	proberConcurrent := &mockTransitProbeClient{
		fn: func(pctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			seenTimeoutSec.Store(int32(req.TimeoutSec))
			started <- req.TargetIP
			select {
			case <-release:
			case <-pctx.Done():
				return nil, pctx.Err()
			}
			time.Sleep(150 * time.Millisecond)
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 150}, nil
		},
	}

	go func() {
		// Release only once BOTH goroutines have entered ProbeTransit simultaneously;
		// sequential execution would deadlock here until the test deadline.
		<-started
		<-started
		close(release)
	}()

	start := time.Now()
	probeCtx, probeCancel := context.WithTimeout(ctx, 2*time.Second)
	ok := syncer.runTransitTargetProbes(probeCtx, proberConcurrent, targets)
	probeCancel()
	elapsed := time.Since(start)
	require.Truef(t, ok, "expected concurrent dual-stack runTransitTargetProbes to succeed (elapsed=%v)", elapsed)
	assert.Less(t, elapsed, 280*time.Millisecond)
	assert.Equal(t, int32(1), seenTimeoutSec.Load())

	// 3. Cancel-on-first-failure: when one family fails immediately, the sibling goroutine's context is canceled immediately.
	ipv6Started := make(chan struct{})
	siblingCanceled := make(chan struct{}, 1)
	proberFailFast := &mockTransitProbeClient{
		fn: func(pctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			if req.TargetIP == "198.51.100.20" {
				// Wait until the sibling IPv6 probe is actually in-flight so this subtest
				// deterministically exercises in-flight sibling cancellation rather than
				// short-circuiting before the second goroutine enters ProbeTransit.
				select {
				case <-ipv6Started:
				case <-pctx.Done():
					return nil, pctx.Err()
				}
				return &proto.ProbeTransitResponse{OK: false, Error: "connection refused"}, nil
			}
			close(ipv6Started)
			select {
			case <-pctx.Done():
				siblingCanceled <- struct{}{}
				return nil, pctx.Err()
			case <-time.After(3 * time.Second):
				return &proto.ProbeTransitResponse{OK: true}, nil
			}
		},
	}
	failStart := time.Now()
	require.False(t, syncer.runTransitTargetProbes(ctx, proberFailFast, targets))
	assert.Less(t, time.Since(failStart), 500*time.Millisecond)
	select {
	case <-siblingCanceled:
	default:
		require.Fail(t, "expected sibling IPv6 probe context to be canceled immediately on IPv4 failure")
	}
}

type transitStubAgent struct {
	*MockAgentClient
	probeFn func(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error)
}

func (a *transitStubAgent) ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	return a.probeFn(ctx, req)
}

type transitStubFactory struct {
	client AgentClient
}

func (f *transitStubFactory) ClientForNode(store.Node) (AgentClient, error) {
	return f.client, nil
}

func TestProbeTransitEdgeWithModeAndOldAgentCompat(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	var seenReq proto.ProbeTransitRequest
	stub := &transitStubAgent{
		MockAgentClient: &MockAgentClient{},
		probeFn: func(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			seenReq = req
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 6}, nil
		},
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: &transitStubFactory{client: stub},
	})
	require.NoError(t, err)

	fromNode := store.Node{ID: 1, Name: "relay-1", AgentAddr: "127.0.0.1:19223", Enabled: true}

	// 1. TCP mode forwards Mode="tcp" and allows empty SNI.
	resp, err := syncer.ProbeTransitEdgeWithMode(ctx, fromNode, "10.250.0.3", 8444, "", proto.TransitProbeModeTCP, nil)
	require.NoError(t, err)
	assert.True(t, resp.OK)
	assert.Equal(t, proto.TransitProbeModeTCP, seenReq.Mode)
	assert.Equal(t, "10.250.0.3", seenReq.TargetIP)
	assert.Equal(t, 8444, seenReq.Port)
	assert.Empty(t, seenReq.SNI)

	// 2. Dialers in TCP mode and unknown modes fail closed.
	_, err = syncer.ProbeTransitEdgeWithMode(ctx, fromNode, "10.250.0.3", 8444, "", proto.TransitProbeModeTCP, []json.RawMessage{json.RawMessage(`{"protocol":"socks"}`)})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = syncer.ProbeTransitEdgeWithMode(ctx, fromNode, "10.250.0.3", 8444, "", "invalid-mode", nil)
	require.ErrorIs(t, err, ErrInvalidConfig)

	// 3. Old agent returning HTTP 400 *proto.APIError propagates cleanly without panic.
	stub.probeFn = func(_ context.Context, _ proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
		return nil, &proto.APIError{StatusCode: http.StatusBadRequest, Code: "invalid_json", Message: "unknown field \"mode\""}
	}
	_, err = syncer.ProbeTransitEdgeWithMode(ctx, fromNode, "10.250.0.3", 8444, "", proto.TransitProbeModeTCP, nil)
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
}

func seedMockClusterNodes(t *testing.T, st *store.Store, box *crypto.Box) (*store.Node, *store.Node) {
	t.Helper()
	ctx := t.Context()
	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-mock",
		AgentAddr:            "127.0.0.1:19223",
		PublicIPv4:           "198.51.100.10",
		PublicIPv6:           "2001:db8::10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit-mock.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	relayNode := &store.Node{
		Name:                 "relay-mock",
		AgentAddr:            "127.0.0.1:19224",
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay-mock.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	require.NoError(t, st.CreateNode(ctx, relayNode))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "mock-relay-exit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	return exitNode, relayNode
}

func TestClusterSyncerMock_ReconcileClusterOrderingAndFailClosed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 20, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	t.Run("exit pushed before relay and persists status", func(t *testing.T) {
		ctx := context.Background()
		st := openTestStore(t)
		box := testCryptoBox(t)
		exitNode, relayNode := seedMockClusterNodes(t, st, box)

		factory := NewMockAgentClientFactory(t)
		exitClient := NewMockAgentClient(t)
		relayClient := NewMockAgentClient(t)

		var (
			callOrder   []string
			exitReqHash string
			relayHash   string
		)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(exitClient, nil).Once()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == relayNode.ID
		})).Return(relayClient, nil).Once()

		exitClient.EXPECT().ApplyConfig(mock.Anything, mock.AnythingOfType("*proto.ApplyConfigRequest")).
			RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
				callOrder = append(callOrder, "exit-mock")
				exitReqHash = req.ExpectedHash
				assert.False(t, req.NoRestart)
				assert.Equal(t, driverxray.ConfigHash(req.ConfigJSON), req.ExpectedHash)
				return &proto.ApplyConfigResponse{
					Applied:     true,
					ConfigHash:  req.ExpectedHash,
					XrayVersion: "25.2.0",
				}, nil
			}).Once()
		relayClient.EXPECT().ApplyConfig(mock.Anything, mock.AnythingOfType("*proto.ApplyConfigRequest")).
			RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
				callOrder = append(callOrder, "relay-mock")
				relayHash = req.ExpectedHash
				assert.False(t, req.NoRestart)
				assert.Equal(t, driverxray.ConfigHash(req.ConfigJSON), req.ExpectedHash)
				return &proto.ApplyConfigResponse{
					Applied:     true,
					ConfigHash:  req.ExpectedHash,
					XrayVersion: "25.2.0",
				}, nil
			}).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)

		require.NoError(t, syncer.ReconcileCluster(ctx))
		require.Equal(t, []string{"exit-mock", "relay-mock"}, callOrder)

		gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, exitReqHash, gotExit.LastConfigHash)
		assert.Equal(t, "25.2.0", gotExit.LastXrayVersion)
		assert.NotNil(t, gotExit.LastSeenAt)
		assert.Empty(t, gotExit.LastError)

		gotRelay, err := st.GetNodeByID(ctx, relayNode.ID)
		require.NoError(t, err)
		assert.Equal(t, relayHash, gotRelay.LastConfigHash)
		assert.Equal(t, "25.2.0", gotRelay.LastXrayVersion)
		assert.NotNil(t, gotRelay.LastSeenAt)
		assert.Empty(t, gotRelay.LastError)
	})

	t.Run("exit ApplyConfig rejection aborts before relay", func(t *testing.T) {
		ctx := context.Background()
		st := openTestStore(t)
		box := testCryptoBox(t)
		exitNode, _ := seedMockClusterNodes(t, st, box)

		factory := NewMockAgentClientFactory(t)
		exitClient := NewMockAgentClient(t)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(exitClient, nil).Once()
		exitClient.EXPECT().ApplyConfig(mock.Anything, mock.AnythingOfType("*proto.ApplyConfigRequest")).
			Return(&proto.ApplyConfigResponse{
				Applied:     false,
				RolledBack:  true,
				XrayVersion: "25.2.0",
				Error:       "xray -test rejected config",
			}, nil).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)

		err = syncer.ReconcileCluster(ctx)
		require.ErrorIs(t, err, ErrConfigApplyFailed)

		gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "xray -test rejected config", gotExit.LastError)
	})

	t.Run("exit hash mismatch fails closed before relay and clears baseline", func(t *testing.T) {
		ctx := context.Background()
		st := openTestStore(t)
		box := testCryptoBox(t)
		exitNode, _ := seedMockClusterNodes(t, st, box)

		factory := NewMockAgentClientFactory(t)
		exitClient := NewMockAgentClient(t)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(exitClient, nil).Once()
		exitClient.EXPECT().ApplyConfig(mock.Anything, mock.AnythingOfType("*proto.ApplyConfigRequest")).
			Return(&proto.ApplyConfigResponse{
				Applied:     true,
				ConfigHash:  "deadbeef",
				XrayVersion: "25.2.0",
			}, nil).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)
		syncer.recordAppliedConfigWithChains(exitNode.ID, exitNode.AgentAddr, "prevfull", "prevstruct", "", "")

		err = syncer.ReconcileCluster(ctx)
		require.ErrorIs(t, err, ErrConfigApplyFailed)
		_, stillTracked := syncer.getAppliedConfig(exitNode.ID)
		assert.False(t, stillTracked)

		gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Contains(t, gotExit.LastError, "mismatch")
	})
}

func TestClusterSyncerMock_FetchNodeSnapshotAndProbeUpstream(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 20, 30, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	exitNode, _ := seedMockClusterNodes(t, st, box)
	require.NoError(t, st.UpdateNodeLastError(ctx, exitNode.ID, "keep existing last_error"))

	factory := NewMockAgentClientFactory(t)
	exitClient := NewMockAgentClient(t)

	certDays := 19.25
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
		return n.ID == exitNode.ID
	})).Return(exitClient, nil).Times(4)

	// 1. FetchNodeSnapshot filters egress-* & empty emails, clamps negative deltas, and preserves last_error.
	exitClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning:    true,
		XrayVersion:    "25.2.1",
		ConfigHash:     "cafebabe",
		ActiveInbounds: []string{"transit-v4", "direct-v4"},
		CertExpiryDays: &certDays,
	}, nil).Once()
	exitClient.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: now.Unix(),
		System: proto.SystemMetrics{
			CPUPct:        18.5,
			MemUsedBytes:  512 << 20,
			MemTotalBytes: 2048 << 20,
			NetRxBps:      1024,
			NetTxBps:      2048,
			DiskUsedPct:   42.0,
			Load1:         0.35,
		},
		UserTraffic: []proto.UserTrafficDelta{
			{Email: "alice", UplinkBytes: -50, DownlinkBytes: 400},
			{Email: "idle", UplinkBytes: 0, DownlinkBytes: 0},
			{Email: "egress-0", UplinkBytes: 9999, DownlinkBytes: 9999},
			{Email: "   ", UplinkBytes: 123, DownlinkBytes: 456},
		},
	}, nil).Once()

	// 2. FetchNodeSnapshot propagates Health RPC errors.
	healthErr := errors.New("dial timeout")
	exitClient.EXPECT().Health(mock.Anything).Return(nil, healthErr).Once()

	// 3. ProbeUpstreamOnNode passes default URL, clamps timeout, and maps response.
	probeOutbound := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`)
	var capturedReqs []*proto.ProbeUpstreamRequest
	exitClient.EXPECT().ProbeUpstream(mock.Anything, mock.AnythingOfType("*proto.ProbeUpstreamRequest")).
		RunAndReturn(func(_ context.Context, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
			capturedReqs = append(capturedReqs, req)
			return &proto.ProbeUpstreamResponse{
				OK:         true,
				RTTMs:      42,
				EgressIP:   "198.51.100.77",
				StatusCode: http.StatusOK,
			}, nil
		}).Twice()

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "https://probe.example.com/ip",
		Clock:           clock,
	})
	require.NoError(t, err)

	snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{Name: exitNode.Name})
	require.NoError(t, err)
	assert.Equal(t, exitNode.ID, snap.NodeID)
	assert.True(t, snap.Reachable)
	assert.True(t, snap.XrayUp)
	assert.True(t, snap.TransitOK)
	assert.Equal(t, 1, snap.ActiveUsers)
	assert.InDelta(t, 18.5, snap.CPUPct, 0.001)
	require.NotNil(t, snap.CertExpiryDays)
	assert.InDelta(t, 19.25, *snap.CertExpiryDays, 0.001)
	require.Len(t, snap.UserTraffic, 2)
	assert.Equal(t, metrics.TrafficDelta{Username: "alice", UploadBytes: 0, DownloadBytes: 400}, snap.UserTraffic[0])
	assert.Equal(t, metrics.TrafficDelta{Username: "idle", UploadBytes: 0, DownloadBytes: 0}, snap.UserTraffic[1])

	gotNode, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "keep existing last_error", gotNode.LastError)
	assert.Equal(t, "25.2.1", gotNode.LastXrayVersion)
	assert.Equal(t, "cafebabe", gotNode.ObservedConfigHash)
	assert.Empty(t, gotNode.LastConfigHash)

	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID})
	require.ErrorIs(t, err, healthErr)

	probeResp, err := syncer.ProbeUpstreamOnNode(ctx, 0, probeOutbound, "", 500*time.Millisecond)
	require.NoError(t, err)
	assert.True(t, probeResp.OK)
	assert.Equal(t, "198.51.100.77", probeResp.EgressIP)
	assert.Equal(t, http.StatusOK, probeResp.StatusCode)

	probeRespCustom, err := syncer.ProbeUpstreamOnNode(ctx, exitNode.ID, probeOutbound, "https://custom.example.com/ip", 5*time.Minute)
	require.NoError(t, err)
	assert.True(t, probeRespCustom.OK)
	assert.Equal(t, int64(42), probeRespCustom.RTTMs)
	assert.Equal(t, "198.51.100.77", probeRespCustom.EgressIP)

	require.Len(t, capturedReqs, 2)
	assert.Equal(t, "https://probe.example.com/ip", capturedReqs[0].ProbeURL)
	assert.Equal(t, 1, capturedReqs[0].TimeoutSec)
	assert.Equal(t, "https://custom.example.com/ip", capturedReqs[1].ProbeURL)
	assert.Equal(t, proto.MaxProbeTimeoutSec, capturedReqs[1].TimeoutSec)
}

func TestClusterSyncerMock_RestartNodeAndSyncUsersLive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 21, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	exitNode, relayNode := seedMockClusterNodes(t, st, box)
	exitChain := &store.Chain{
		Name:       "mock-exit-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, exitChain))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: exitChain.ID, ClientUUID: alice.VLESSUUID},
	}))

	factory := NewMockAgentClientFactory(t)
	exitClient := NewMockAgentClient(t)
	relayClient := NewMockAgentClient(t)

	// 1. RestartNode failure records sanitized error and does NOT call SyncUsers.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
		return n.ID == exitNode.ID
	})).Return(exitClient, nil).Once()
	exitClient.EXPECT().RestartXray(mock.Anything).Return(&proto.RestartResponse{
		Restarted:   false,
		XrayVersion: "25.2.0",
		Error:       "systemd unit failed",
	}, nil).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)

	_, err = syncer.RestartNode(ctx, exitNode.ID)
	require.ErrorIs(t, err, ErrRestartFailed)
	gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "systemd unit failed", gotExit.LastError)

	// 2. RestartNode success clears LastError and immediately syncs only non-protected inbounds/users.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
		return n.ID == exitNode.ID
	})).Return(exitClient, nil).Twice()
	exitClient.EXPECT().RestartXray(mock.Anything).Return(&proto.RestartResponse{
		Restarted:   true,
		XrayVersion: "25.2.2",
	}, nil).Once()
	var resyncReq *proto.SyncUsersRequest
	exitClient.EXPECT().SyncUsers(mock.Anything, mock.AnythingOfType("*proto.SyncUsersRequest")).
		RunAndReturn(func(_ context.Context, req *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
			resyncReq = req
			return &proto.SyncUsersResponse{Added: 1}, nil
		}).Once()

	ver, err := syncer.RestartNode(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "25.2.2", ver)
	require.NotNil(t, resyncReq)
	require.NotEmpty(t, resyncReq.Inbounds)
	for _, inb := range resyncReq.Inbounds {
		assert.False(t, isProtectedInboundTag(inb.Tag))
		for _, u := range inb.Users {
			assert.False(t, isProtectedTransitUser(u.Email))
		}
	}
	gotExit, err = st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Empty(t, gotExit.LastError)
	assert.Equal(t, "25.2.2", gotExit.LastXrayVersion)

	// 3. SyncUsersLive records partial SyncUsersResponse.Errors on the failing node.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
		return n.ID == exitNode.ID
	})).Return(exitClient, nil).Once()
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
		return n.ID == relayNode.ID
	})).Return(relayClient, nil).Once()
	exitClient.EXPECT().SyncUsers(mock.Anything, mock.AnythingOfType("*proto.SyncUsersRequest")).
		Return(&proto.SyncUsersResponse{}, nil).Once()
	relayClient.EXPECT().SyncUsers(mock.Anything, mock.AnythingOfType("*proto.SyncUsersRequest")).
		Return(&proto.SyncUsersResponse{Errors: []string{"client-v4: grpc unavailable"}}, nil).Once()

	err = syncer.SyncUsersLive(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client-v4: grpc unavailable")
	gotRelay, err := st.GetNodeByID(ctx, relayNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "client-v4: grpc unavailable", gotRelay.LastError)
}

func createTestUserSub(t *testing.T, st *store.Store, subSpec *store.Subscription) *store.Subscription {
	t.Helper()
	ctx := context.Background()
	if subSpec.Name == "" {
		subSpec.Name = "default"
	}
	u := &store.User{
		Username:    subSpec.XrayEmail,
		DisplayName: subSpec.XrayEmail + " Owner",
		Status:      "active",
		CreatedAt:   subSpec.CreatedAt,
	}
	require.NoError(t, st.CreateUserWithSubscription(ctx, u, subSpec))
	return subSpec
}

func TestThreeEntityModelAndDynamicSubProvider(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	// 1. XrayEmail formatting + deterministic collision handling + reserved prefix safety.
	assert.Equal(t, "alice/Phone", FormatSubscriptionXrayEmail("alice", "Phone! "))
	assert.Equal(t, "u-transit-box/default", FormatSubscriptionXrayEmail("transit-box", "default"))
	assert.Equal(t, "u-egress-box/default", FormatSubscriptionXrayEmail("egress-box", "default"))

	owner := &store.User{
		Username:    "alice",
		DisplayName: "Alice Owner",
		Status:      "active",
		CreatedAt:   now,
	}
	require.NoError(t, st.CreateUser(ctx, owner))

	firstEmail, err := NextSubscriptionXrayEmail(ctx, st, owner.Username, "phone")
	require.NoError(t, err)
	assert.Equal(t, "alice/phone", firstEmail)

	subPhone := &store.Subscription{
		UserID:               owner.ID,
		Name:                 "phone",
		XrayEmail:            firstEmail,
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    1000,
		TrafficResetStrategy: "none",
		CreatedAt:            now,
	}
	require.NoError(t, st.CreateSubscription(ctx, subPhone))

	// Simulated collision with existing subPhone.XrayEmail picks suffix -2.
	collidingEmail, err := NextSubscriptionXrayEmail(ctx, st, owner.Username, "phone")
	require.NoError(t, err)
	assert.Equal(t, "alice/phone-2", collidingEmail)

	subLaptop := &store.Subscription{
		UserID:               owner.ID,
		Name:                 "laptop",
		XrayEmail:            "alice/laptop",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    2000,
		TrafficResetStrategy: "none",
		CreatedAt:            now,
	}
	require.NoError(t, st.CreateSubscription(ctx, subLaptop))

	// 2. Live cluster sync includes both subscriptions, then parent disable drops BOTH fail-closed!
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)
	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-1",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		HostLabelBase:        "Exit Node",
		RealityPrivateKeyEnc: exitPrivEnc,
		RealityPublicKey:     exitPub,
		RealityShortID:       exitSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	ch := &store.Chain{
		Name:       "direct-1",
		Label:      "Exit Node",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, ch))
	require.NoError(t, st.SetSubscriptionChains(ctx, subPhone.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: subPhone.VLESSUUID},
	}))
	require.NoError(t, st.SetSubscriptionChains(ctx, subLaptop.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: subLaptop.VLESSUUID},
	}))

	var muSettings sync.Mutex
	dynGeneral := GeneralSettings{
		SubBaseURL:         "https://sub1.example.com",
		SubPrefix:          "/s1",
		ProfileTitle:       "Title V1",
		ProfileUpdateHours: 12,
	}
	dynPageCfg := &sub.PageConfig{Title: "Custom V1", Subtitle: "Sub V1"}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)
	require.NoError(t, syncer.ReconcileCluster(ctx))

	phoneEmail := topology.FormatChainUserEmail("alice/phone", ch.ID)
	laptopEmail := topology.FormatChainUserEmail("alice/laptop", ch.ID)
	assert.Contains(t, exitAgent.syncer.Snapshot()["client-v4"], phoneEmail)
	assert.Contains(t, exitAgent.syncer.Snapshot()["client-v4"], laptopEmail)

	// Per-subscription traffic only hits alice/phone, leaving alice/laptop untouched.
	require.NoError(t, syncer.ApplyNodeTraffic(ctx, now.Unix(), []metrics.NodeTrafficSnapshot{{
		Mode: metrics.TrafficAccountingModeLegacy,
		Counters: []metrics.TrafficDelta{
			{Username: phoneEmail, UploadBytes: 1200},
		},
	}}))
	gotPhone, err := st.GetSubscriptionByID(ctx, subPhone.ID)
	require.NoError(t, err)
	gotLaptop, err := st.GetSubscriptionByID(ctx, subLaptop.ID)
	require.NoError(t, err)
	assert.Equal(t, "limited", gotPhone.Status)
	assert.Equal(t, "active", gotLaptop.Status)
	assert.NotContains(t, exitAgent.syncer.Snapshot()["client-v4"], phoneEmail)
	assert.Contains(t, exitAgent.syncer.Snapshot()["client-v4"], laptopEmail)

	// SubProvider exposes dynamic GeneralSettingsFunc + PageConfigFunc + parent fields.
	subProv, err := NewSubProvider(SubProviderConfig{
		Store: st,
		Clock: clock,
		GeneralSettingsFunc: func() GeneralSettings {
			muSettings.Lock()
			defer muSettings.Unlock()
			return dynGeneral
		},
		PageConfigFunc: func() *sub.PageConfig {
			muSettings.Lock()
			defer muSettings.Unlock()
			return dynPageCfg
		},
	})
	require.NoError(t, err)

	prof1, err := subProv.GetProfileByToken(ctx, subLaptop.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusActive, prof1.Status)
	assert.Equal(t, "alice", prof1.Username)
	assert.Equal(t, "Alice Owner", prof1.OwnerDisplayName)
	assert.Equal(t, "laptop", prof1.SubscriptionName)
	assert.Equal(t, "https://sub1.example.com/s1/"+subLaptop.SubToken, prof1.SubscriptionURL)
	assert.Equal(t, "Title V1", prof1.ProfileTitle)
	assert.Equal(t, 12, prof1.UpdateIntervalHours)
	require.NotNil(t, prof1.PageConfig)
	assert.Equal(t, "Custom V1", prof1.PageConfig.Title)
	require.NotEmpty(t, prof1.Endpoints)
	assert.Contains(t, prof1.Endpoints[0].Label, "Exit Node")

	// Mutate live settings without recreating SubProvider.
	muSettings.Lock()
	dynGeneral = GeneralSettings{
		SubBaseURL:         "https://sub2.example.com",
		SubPrefix:          "/s2",
		ProfileTitle:       "Title V2",
		ProfileUpdateHours: 24,
	}
	dynPageCfg = &sub.PageConfig{Title: "Custom V2"}
	muSettings.Unlock()

	prof2, err := subProv.GetProfileByToken(ctx, subLaptop.SubToken)
	require.NoError(t, err)
	assert.Equal(t, "https://sub2.example.com/s2/"+subLaptop.SubToken, prof2.SubscriptionURL)
	assert.Equal(t, "Title V2", prof2.ProfileTitle)
	assert.Equal(t, 24, prof2.UpdateIntervalHours)
	assert.Equal(t, "Custom V2", prof2.PageConfig.Title)

	// Disabling parent User fails closed: removes alice/laptop from Xray AND forces sub.StatusDisabled in SubProvider!
	owner.Status = "disabled"
	require.NoError(t, st.UpdateUser(ctx, owner))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.NotContains(t, exitAgent.syncer.Snapshot()["client-v4"], laptopEmail)

	profDisabled, err := subProv.GetProfileByToken(ctx, subLaptop.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusDisabled, profDisabled.Status)
	assert.Empty(t, profDisabled.Endpoints)

	// Empty dynamic SubPrefix preserves static fallback prefix instead of emitting prefix-less URLs.
	subProvFallback, err := NewSubProvider(SubProviderConfig{
		Store:         st,
		SubBaseURL:    "https://sub-static.example.com",
		SubMirrorURLs: []string{"https://sub-ru-static.example.com/"},
		SubPrefix:     "/sub",
		Clock:         clock,
		GeneralSettingsFunc: func() GeneralSettings {
			return GeneralSettings{
				SubBaseURL:    "https://sub-dyn.example.com",
				SubMirrorURLs: []string{"https://sub-ru.example.com/", "https://sub-backup.example.com"},
				SubPrefix:     "",
			}
		},
	})
	require.NoError(t, err)
	profFallback, err := subProvFallback.GetProfileByToken(ctx, subPhone.SubToken)
	require.NoError(t, err)
	assert.Equal(t, "https://sub-dyn.example.com/sub/"+subPhone.SubToken, profFallback.SubscriptionURL)
	assert.Equal(t, []string{
		"https://sub-ru.example.com/sub/" + subPhone.SubToken,
		"https://sub-backup.example.com/sub/" + subPhone.SubToken,
	}, profFallback.MirrorURLs)

	// Duplicate mirror URL or duplicate of SubBaseURL rejected fail-closed.
	_, err = NormalizeSubMirrorURLs([]string{"https://sub.example.com"}, "https://sub.example.com")
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = NormalizeSubMirrorURLs([]string{"https://m.example.com", "https://M.example.com/"}, "https://sub.example.com")
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestIsLiveClientInboundTag(t *testing.T) {
	t.Parallel()
	for _, liveTag := range []string{
		"client",
		"client-v4",
		"client-v6",
		"client-p443",
		"client-p4443",
		"client-p4443-v4",
		"client-p4443-v6",
		"CLIENT-P2053-V4",
	} {
		assert.Truef(t, isLiveClientInboundTag(liveTag), "expected %q to be live client inbound tag", liveTag)
	}

	for _, protectedOrOther := range []string{
		"transit",
		"transit-v4",
		"transit-v6",
		"transit-wg",
		"transit-c1-h1",
		"slot-0-v4",
		"direct-v4",
		"direct-v6",
		"api",
		"other",
		"",
	} {
		assert.Falsef(t, isLiveClientInboundTag(protectedOrOther), "expected %q NOT to be live client inbound tag", protectedOrOther)
	}
}

func TestClusterSyncerGetNodeHostInfo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	// Nil/unconfigured syncer and invalid nodeID fail closed.
	var nilSyncer *ClusterSyncer
	_, err := nilSyncer.GetNodeHostInfo(ctx, 1)
	require.ErrorIs(t, err, ErrInvalidConfig)

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	liveAgent := startRealMTLSAgent(t, ca, "hostinfo-node", &orderMu, &applyOrder, "", clock)

	node := &store.Node{
		Name:       "hostinfo-node",
		AgentAddr:  liveAgent.addr,
		PublicIPv4: "198.51.100.31",
		LastError:  "preserve-this-error",
		Enabled:    true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Invalid nodeID & missing node.
	_, err = syncer.GetNodeHostInfo(ctx, 0)
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = syncer.GetNodeHostInfo(ctx, 999999)
	require.ErrorIs(t, err, store.ErrNotFound)

	// Real mTLS GET /agent/v1/hostinfo succeeds.
	info, err := syncer.GetNodeHostInfo(ctx, node.ID)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.NotEmpty(t, info.OS)

	// Agent error must NOT overwrite node.LastError.
	mockFactory := NewMockAgentClientFactory(t)
	mockClient := NewMockAgentClient(t)
	mockFactory.EXPECT().ClientForNode(mock.Anything).Return(mockClient, nil).Once()
	mockClient.EXPECT().GetHostInfo(mock.Anything).Return(nil, errors.New("dial tcp 10.250.0.99:9223: connection refused")).Once()

	mockSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: mockFactory,
		Clock:         clock,
	})
	require.NoError(t, err)
	_, err = mockSyncer.GetNodeHostInfo(ctx, node.ID)
	require.Error(t, err)

	gotNode, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "preserve-this-error", gotNode.LastError)
}

func TestClusterSyncerGetNodeHostInfoDoesNotBlockOnSyncMu(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)

	node := &store.Node{
		Name:                 "concurrent-hostinfo-node",
		AgentAddr:            "10.250.0.41:9223",
		PublicIPv4:           "198.51.100.41",
		RealityMode:          "self_steal",
		RealitySNI:           "concurrent.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	mockFactory := NewMockAgentClientFactory(t)
	mockClient := NewMockAgentClient(t)
	mockFactory.EXPECT().ClientForNode(mock.Anything).Return(mockClient, nil).Twice()

	syncStarted := make(chan struct{})
	releaseSync := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-releaseSync:
		default:
			close(releaseSync)
		}
	})

	mockClient.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(
		func(callCtx context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			close(syncStarted)
			select {
			case <-releaseSync:
			case <-callCtx.Done():
				return nil, callCtx.Err()
			}
			return &proto.ApplyConfigResponse{
				Applied:     true,
				ConfigHash:  req.ExpectedHash,
				XrayVersion: "25.1.1",
			}, nil
		},
	).Once()

	mockClient.EXPECT().GetHostInfo(mock.Anything).Return(&proto.HostInfoResponse{
		Timestamp: 1700000100,
		Hostname:  "concurrent-host",
		OS:        "linux",
	}, nil).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: mockFactory,
		AgentTimeout:  5 * time.Second,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	syncDone := make(chan error, 1)
	go func() {
		_, sErr := syncer.SyncNode(ctx, node.ID)
		syncDone <- sErr
	}()

	select {
	case <-syncStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for SyncNode to hold syncMu inside ApplyConfig")
	}

	// GetNodeHostInfo must complete while SyncNode is still blocked holding syncMu.
	hostInfoDone := make(chan struct{})
	var info *proto.HostInfoResponse
	var infoErr error
	go func() {
		info, infoErr = syncer.GetNodeHostInfo(ctx, node.ID)
		close(hostInfoDone)
	}()

	select {
	case <-hostInfoDone:
	case <-time.After(3 * time.Second):
		t.Fatal("GetNodeHostInfo blocked while ClusterSyncer.syncMu was held by SyncNode")
	}
	require.NoError(t, infoErr)
	require.NotNil(t, info)
	assert.Equal(t, "concurrent-host", info.Hostname)

	close(releaseSync)
	select {
	case sErr := <-syncDone:
		require.NoError(t, sErr)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for SyncNode to finish")
	}
}

func TestClientTransportFlipRestartNodeAndSyncUsersLiveApplyFullConfig(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	nodeAgent := startRealMTLSAgent(t, ca, "edge-1", &orderMu, &applyOrder, "", clock)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)

	node := &store.Node{
		Name:                 "edge-1",
		AgentAddr:            nodeAgent.addr,
		PublicIPv4:           "198.51.100.40",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "edge.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	chain := &store.Chain{
		Name:       "edge-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chain))

	sub1 := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "test/default",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, sub1.ID, []store.SubscriptionChain{
		{ChainID: chain.ID, ClientUUID: sub1.VLESSUUID},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Baseline sync applies xhttp config cleanly.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	assert.Contains(t, string(nodeAgent.runner.lastConfig()), `"network":"xhttp"`)
	assert.NotContains(t, string(nodeAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)
	assert.Empty(t, nodeAgent.grpc.snapshotCalls())

	// 2. Flip client_transport xhttp -> vision and call RestartNode:
	// MUST push full updated config via ApplyConfig (not bare RestartXray + mismatched SyncUsers).
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()
	restartsBefore := nodeAgent.runner.restartCount()

	node.ClientTransport = topology.ClientTransportVision
	require.NoError(t, st.UpdateNode(ctx, node))

	ver, err := syncer.RestartNode(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "25.1.1", ver)
	assert.Equal(t, restartsBefore+1, nodeAgent.runner.restartCount())
	orderMu.Lock()
	assert.Equal(t, []string{"edge-1"}, applyOrder, "RestartNode must apply full config on client_transport drift")
	orderMu.Unlock()
	assert.Contains(t, string(nodeAgent.runner.lastConfig()), `"network":"tcp"`)
	assert.Contains(t, string(nodeAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)
	assert.Empty(t, nodeAgent.grpc.snapshotCalls(), "full config apply must not trigger live rotate-remove gRPC calls")

	gotNode, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Empty(t, gotNode.LastError)

	// 3. Flip client_transport vision -> xhttp and call SyncUsersLive:
	// Must NOT silently restart Xray or push mismatched Flow over gRPC; instead surfaces in PendingChanges
	// until explicit ApplyPendingChanges.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()
	restartsBefore = nodeAgent.runner.restartCount()

	node.ClientTransport = topology.ClientTransportXHTTP
	require.NoError(t, st.UpdateNode(ctx, node))

	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, restartsBefore, nodeAgent.runner.restartCount())
	assert.Empty(t, nodeAgent.grpc.snapshotCalls())
	pendingEdge, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pendingEdge.HasPending)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, restartsBefore+1, nodeAgent.runner.restartCount())
	orderMu.Lock()
	assert.Equal(t, []string{"edge-1"}, applyOrder, "ApplyPendingChanges must apply full config on client_transport drift")
	orderMu.Unlock()
	assert.Contains(t, string(nodeAgent.runner.lastConfig()), `"network":"xhttp"`)
	assert.NotContains(t, string(nodeAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)
	assert.Empty(t, nodeAgent.grpc.snapshotCalls())

	gotNode, err = st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Empty(t, gotNode.LastError)

	// 4. Structural drift does NOT silently push on ReconcileDrift; explicit ApplyPendingChanges pushes without redundant SyncUsers.
	node.CoverTLSPort = 9445
	require.NoError(t, st.UpdateNode(ctx, node))
	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, restartsBefore+1, nodeAgent.runner.restartCount())
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, restartsBefore+2, nodeAgent.runner.restartCount())
	assert.Empty(t, nodeAgent.grpc.snapshotCalls(), "ApplyPendingChanges full ApplyConfig must not issue redundant post-restart SyncUsers calls")
}

func TestTransitTransportFlipStructuralDriftUpdatesTargetAndSender(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 29, 13, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	var orderMu sync.Mutex
	var applyOrder []string
	relayAgent := startRealMTLSAgent(t, ca, "relay-stand", &orderMu, &applyOrder, "", clock)
	exitAgent := startRealMTLSAgent(t, ca, "exit-stand", &orderMu, &applyOrder, "", clock)

	privR, pubR, sidR := testRealityKeyPair(t)
	privREnc, err := box.EncryptString(privR)
	require.NoError(t, err)
	privE, pubE, sidE := testRealityKeyPair(t)
	privEEnc, err := box.EncryptString(privE)
	require.NoError(t, err)

	relay := &store.Node{
		Name:                 "relay-stand",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.41",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: privREnc,
		RealityPublicKey:     pubR,
		RealityShortID:       sidR,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relay))

	exit := &store.Node{
		Name:                 "exit-stand",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.42",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: privEEnc,
		RealityPublicKey:     pubE,
		RealityShortID:       sidE,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exit))

	chain := &store.Chain{
		Name:       "relay-to-exit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chain))

	sub1 := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice/default",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, sub1.ID, []store.SubscriptionChain{
		{ChainID: chain.ID, ClientUUID: sub1.VLESSUUID},
	}))

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Baseline reconcile applies xhttp transit on both exit-stand and relay-stand (target first).
	require.NoError(t, syncer.ReconcileCluster(ctx))
	orderMu.Lock()
	assert.Equal(t, []string{"exit-stand", "relay-stand"}, applyOrder)
	orderMu.Unlock()
	assert.NotContains(t, string(exitAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)
	assert.NotContains(t, string(relayAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)

	// 2. Flip target node exit-stand transit_transport xhttp -> vision and run SyncUsersLive:
	// SyncUsersLive must NOT silently restart; PendingChanges lists both nodes in topo order,
	// and explicit ApplyPendingChanges updates BOTH exit-stand AND upstream relay-stand.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()

	exit.TransitTransport = topology.TransitTransportVision
	require.NoError(t, st.UpdateNode(ctx, exit))

	require.NoError(t, syncer.SyncUsersLive(ctx))
	orderMu.Lock()
	assert.Empty(t, applyOrder, "SyncUsersLive must not silently restart on transit_transport drift")
	orderMu.Unlock()

	pendingFlip, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pendingFlip.HasPending)
	require.Len(t, pendingFlip.Nodes, 2)
	assert.Equal(t, "exit-stand", pendingFlip.Nodes[0].NodeName)
	assert.Equal(t, "relay-stand", pendingFlip.Nodes[1].NodeName)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	orderMu.Lock()
	assert.Equal(t, []string{"exit-stand", "relay-stand"}, applyOrder, "ApplyPendingChanges must update target before upstream sender")
	orderMu.Unlock()

	assert.Contains(t, string(exitAgent.runner.lastConfig()), `"network":"tcp"`)
	assert.Contains(t, string(exitAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)
	// Relay client inbound stays xhttp while its outbound hop to exit-stand uses tcp + vision flow.
	assert.Contains(t, string(relayAgent.runner.lastConfig()), `"network":"xhttp"`)
	assert.Contains(t, string(relayAgent.runner.lastConfig()), `"network":"tcp"`)
	assert.Contains(t, string(relayAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)

	// 3. Flip target node exit-stand transit_transport vision -> xhttp and run ReconcileCluster:
	// Target node must apply before upstream sender; both configs drop vision flow.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()

	exit.TransitTransport = topology.TransitTransportXHTTP
	require.NoError(t, st.UpdateNode(ctx, exit))

	require.NoError(t, syncer.ReconcileCluster(ctx))
	orderMu.Lock()
	assert.Equal(t, []string{"exit-stand", "relay-stand"}, applyOrder)
	orderMu.Unlock()
	assert.NotContains(t, string(exitAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)
	assert.NotContains(t, string(relayAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)

	// 4. Flip exit-stand transit_transport -> vision again and call RestartNode on upstream relay-stand:
	// RestartNode MUST detect downstream peer transit_transport drift and apply full config on relay-stand.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()

	exit.TransitTransport = topology.TransitTransportVision
	require.NoError(t, st.UpdateNode(ctx, exit))

	_, err = syncer.RestartNode(ctx, relay.ID)
	require.NoError(t, err)
	orderMu.Lock()
	assert.Equal(t, []string{"relay-stand"}, applyOrder, "RestartNode on upstream sender must apply full config on downstream transit_transport drift")
	orderMu.Unlock()
	assert.Contains(t, string(relayAgent.runner.lastConfig()), `"flow":"xtls-rprx-vision"`)
}

type probeConcurrencyFakeAgent struct {
	*fakeCoreAgentClient
	inFlight    atomic.Int32
	maxInFlight atomic.Int32
	calls       atomic.Int32
}

func (a *probeConcurrencyFakeAgent) ProbeTransit(ctx context.Context, _ proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	a.calls.Add(1)
	cur := a.inFlight.Add(1)
	for {
		prev := a.maxInFlight.Load()
		if cur <= prev || a.maxInFlight.CompareAndSwap(prev, cur) {
			break
		}
	}
	defer a.inFlight.Add(-1)

	select {
	case <-time.After(15 * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &proto.ProbeTransitResponse{OK: true, RTTMs: 5}, nil
}

func TestRunTransitTargetProbesDetailedBoundsConcurrency(t *testing.T) {
	t.Parallel()

	agentCli := &probeConcurrencyFakeAgent{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
	}
	targets := make([]transitProbeTarget, 24)
	for i := range targets {
		targets[i] = transitProbeTarget{
			IP:   "198.51.100.20",
			Port: 10000 + i,
			SNI:  "probe.example.com",
		}
	}

	syncer := &ClusterSyncer{agentTimeout: 5 * time.Second}
	eval := syncer.runTransitTargetProbesDetailed(context.Background(), agentCli, targets)
	require.True(t, eval.ok)
	assert.False(t, eval.degraded)
	assert.Equal(t, int32(len(targets)), agentCli.calls.Load())
	assert.LessOrEqual(t, int(agentCli.maxInFlight.Load()), maxConcurrentTransitProbes,
		"runTransitTargetProbesDetailed must bound goroutine fan-out")
	assert.Greater(t, int(agentCli.maxInFlight.Load()), 1, "probes should still execute concurrently within semaphore bound")
}

type evictingReverseFactory struct {
	mu             sync.Mutex
	evictedNodeIDs []int64
	evictedAddrs   []string
}

func (f *evictingReverseFactory) ClientForNode(_ store.Node) (AgentClient, error) {
	return nil, errors.New("unused")
}

func (f *evictingReverseFactory) Evict(addr string) {
	f.mu.Lock()
	f.evictedAddrs = append(f.evictedAddrs, addr)
	f.mu.Unlock()
}

func (f *evictingReverseFactory) EvictNode(nodeID int64) {
	f.mu.Lock()
	f.evictedNodeIDs = append(f.evictedNodeIDs, nodeID)
	f.mu.Unlock()
}

func TestEvictNodeClearsReverseNodeStateAndClientCache(t *testing.T) {
	t.Parallel()

	st := openTestStore(t)
	factory := &evictingReverseFactory{}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           testCryptoBox(t),
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	const reverseNodeID int64 = 77
	syncer.nodeState.mu.Lock()
	syncer.nodeState.applied = map[int64]nodeAppliedConfig{
		reverseNodeID: {fullHash: "abc", agentAddr: ""},
	}
	syncer.nodeState.tlsCertsDirs = map[int64]string{
		reverseNodeID: "/var/lib/waygate-agent/tls-certs",
	}
	syncer.nodeState.mu.Unlock()

	// Reverse nodes have empty AgentAddr; EvictNode must still evict all caches keyed by nodeID.
	syncer.EvictNode(reverseNodeID, "")

	syncer.nodeState.mu.Lock()
	_, hasApplied := syncer.nodeState.applied[reverseNodeID]
	_, hasCertsDir := syncer.nodeState.tlsCertsDirs[reverseNodeID]
	syncer.nodeState.mu.Unlock()

	assert.False(t, hasApplied, "appliedNodes entry must be evicted for reverse node")
	assert.False(t, hasCertsDir, "agentTLSCertsDirs entry must be evicted for reverse node")

	factory.mu.Lock()
	assert.Equal(t, []int64{reverseNodeID}, factory.evictedNodeIDs)
	assert.Empty(t, factory.evictedAddrs)
	factory.mu.Unlock()
}

func TestResolveNodeProbeTargetsWithCustomRegistry(t *testing.T) {
	t.Parallel()

	reg := core.NewRegistry()
	require.NoError(t, reg.Register(driverxray.New()))
	node := store.Node{
		ID:             5,
		Name:           "custom-reg-node",
		CoreType:       core.CoreTypeXray,
		PublicIPv4:     "198.51.100.5",
		RealitySNI:     "primary.example.com",
		CoreConfigJSON: `{"client_inbounds":[{"tag":"alt-ws","port":8448,"transport":"ws","security_mode":"tls","tls_sni":"alt.example.com","tls_cert_file":"/etc/xray/cert.pem","tls_key_file":"/etc/xray/key.pem"}]}`,
		Enabled:        true,
	}
	nodeID := node.ID
	chains := []store.Chain{{
		ID:               1,
		Name:             "alt-chain",
		EntryPort:        8448,
		ClientInboundTag: "alt-ws",
		EgressMode:       topology.ChainModeDirect,
		Enabled:          true,
		Hops:             []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nodeID}},
	}}

	targets := ResolveNodeProbeTargetsWithRegistry(reg, node, chains, []store.Node{node})
	require.Equal(t, []NodeProbeTarget{{Port: 8448, SNI: "alt.example.com"}}, targets)

	// An empty registry (no xray driver registered) must NOT fall back to DefaultRegistry and therefore
	// resolves only the node's top-level RealitySNI, proving reg is actually honored.
	emptyReg := core.NewRegistry()
	fallbackTargets := ResolveNodeProbeTargetsWithRegistry(emptyReg, node, chains, []store.Node{node})
	require.Equal(t, []NodeProbeTarget{{Port: 8448, SNI: "primary.example.com"}}, fallbackTargets)
}

func TestMTLSClientFactoryProbeZeroIDDoesNotPreventPeerCertObservation(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "pki")
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cli, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "ca.key"), ca))
	require.NoError(t, pki.SaveCertKey(filepath.Join(dir, "waygated.crt"), filepath.Join(dir, "waygated.key"), cli))

	clock := func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	agent := startRealMTLSAgent(t, ca, "probe-then-sync", nil, nil, "", clock)

	factory, err := NewMTLSClientFactoryFromFiles(
		filepath.Join(dir, "ca.crt"),
		filepath.Join(dir, "waygated.crt"),
		filepath.Join(dir, "waygated.key"),
		5*time.Second,
	)
	require.NoError(t, err)
	defer factory.Close()

	type observedCert struct {
		nodeID    int64
		serialHex string
		expiresAt time.Time
	}
	var obsMu sync.Mutex
	var observed []observedCert
	factory.SetOnPeerCertObserved(func(nodeID int64, serialHex string, expiresAt time.Time) {
		obsMu.Lock()
		observed = append(observed, observedCert{nodeID: nodeID, serialHex: serialHex, expiresAt: expiresAt})
		obsMu.Unlock()
	})

	ctx := context.Background()

	// 1. ProbeAgent calls ClientForNode with node.ID == 0 before the node exists in DB.
	probeClient, err := factory.ClientForNode(store.Node{Name: "probe", AgentAddr: agent.addr})
	require.NoError(t, err)
	_, err = probeClient.Health(ctx)
	require.NoError(t, err)

	obsMu.Lock()
	assert.Empty(t, observed, "probe call with node.ID=0 must not emit peer cert observation")
	obsMu.Unlock()

	// 2. First sync/metrics call for the persisted node (ID > 0) MUST replace the ID=0 entry
	//    and observe the peer certificate serial + expiry for nodeID=42.
	realNode := store.Node{ID: 42, Name: "probe-then-sync", AgentAddr: agent.addr}
	realClient, err := factory.ClientForNode(realNode)
	require.NoError(t, err)
	require.NotSame(t, probeClient, realClient, "ID > 0 lookup must replace cached ID == 0 client")
	_, err = realClient.Health(ctx)
	require.NoError(t, err)

	obsMu.Lock()
	require.Len(t, observed, 1)
	assert.Equal(t, int64(42), observed[0].nodeID)
	assert.NotEmpty(t, observed[0].serialHex)
	assert.False(t, observed[0].expiresAt.IsZero())
	obsMu.Unlock()

	// 3. Subsequent ProbeAgent (ID == 0) must NOT overwrite the cached nodeID=42 client.
	probeAgain, err := factory.ClientForNode(store.Node{Name: "probe-2", AgentAddr: agent.addr})
	require.NoError(t, err)
	require.Same(t, realClient, probeAgain)
	realAgain, err := factory.ClientForNode(realNode)
	require.NoError(t, err)
	require.Same(t, realClient, realAgain)

	// 4. Lookup for a different nodeID (99) on the same address replaces the cached entry cleanly.
	otherNode := store.Node{ID: 99, Name: "probe-then-sync-recreated", AgentAddr: agent.addr}
	otherClient, err := factory.ClientForNode(otherNode)
	require.NoError(t, err)
	require.NotSame(t, realClient, otherClient)
	_, err = otherClient.Health(ctx)
	require.NoError(t, err)

	obsMu.Lock()
	require.Len(t, observed, 2)
	assert.Equal(t, int64(99), observed[1].nodeID)
	assert.NotEmpty(t, observed[1].serialHex)
	obsMu.Unlock()
}

func TestIsHealthTransportErrorText(t *testing.T) {
	cases := []struct {
		name string
		msg  string
		want bool
	}{
		{
			name: "health reverse tunnel offline",
			msg:  "proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline",
			want: true,
		},
		{
			name: "health timed out",
			msg:  "proto: agent request GET /agent/v1/health timed out",
			want: true,
		},
		{
			name: "health deadline exceeded",
			msg:  "proto: agent request GET /agent/v1/health: context deadline exceeded",
			want: true,
		},
		{
			name: "health canceled",
			msg:  "proto: agent request GET /agent/v1/health: context canceled",
			want: true,
		},
		{
			name: "health decode error",
			msg:  "proto: decode GET /agent/v1/health response: unexpected EOF",
			want: true,
		},
		{
			name: "apply config transport error is not health error",
			msg:  "proto: agent request POST /agent/v1/core/apply failed: tunnel: node reverse tunnel is offline",
			want: false,
		},
		{
			name: "rejected config apply error",
			msg:  "agent rejected xray config",
			want: false,
		},
		{
			name: "empty",
			msg:  "",
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isHealthTransportErrorText(tc.msg))
		})
	}
}

func TestClusterSyncer_ClearStaleTransportErrorOnHealthRecovery(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	exitNode, _ := seedMockClusterNodes(t, st, box)

	healthyResp := &proto.HealthResponse{
		XrayRunning: true,
		XrayVersion: "25.2.1",
		CoreRunning: true,
		CoreVersion: "25.2.1",
		ConfigHash:  "cafebabe",
	}
	metricsResp := &proto.MetricsResponse{
		Timestamp: now.Unix(),
	}

	t.Run("FetchNodeSnapshot clears error recorded by recordNodeHealthTransportError", func(t *testing.T) {
		factory := NewMockAgentClientFactory(t)
		client := NewMockAgentClient(t)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(client, nil).Once()
		client.EXPECT().Health(mock.Anything).Return(healthyResp, nil).Once()
		client.EXPECT().Metrics(mock.Anything).Return(metricsResp, nil).Once()

		var statusUpdates []NodeStatusUpdate
		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
			OnNodeStatus: func(_ context.Context, update NodeStatusUpdate) {
				statusUpdates = append(statusUpdates, update)
			},
		})
		require.NoError(t, err)

		require.NoError(t, syncer.recordNodeHealthTransportError(ctx, *exitNode, errors.New("proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline")))
		got, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline", got.LastError)

		snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name})
		require.NoError(t, err)
		assert.True(t, snap.Reachable)
		assert.True(t, snap.CoreRunning)

		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Empty(t, got.LastError)
		require.Len(t, statusUpdates, 2)
		assert.NotEmpty(t, statusUpdates[0].LastError)
		assert.False(t, statusUpdates[0].XrayUp)
		assert.Empty(t, statusUpdates[1].LastError)
		assert.True(t, statusUpdates[1].XrayUp)
	})

	t.Run("FetchNodeSnapshot clears persisted health transport error after control-plane restart", func(t *testing.T) {
		require.NoError(t, st.UpdateNodeLastError(ctx, exitNode.ID, "proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline"))

		factory := NewMockAgentClientFactory(t)
		client := NewMockAgentClient(t)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(client, nil).Once()
		client.EXPECT().Health(mock.Anything).Return(healthyResp, nil).Once()
		client.EXPECT().Metrics(mock.Anything).Return(metricsResp, nil).Once()

		// Fresh ClusterSyncer with empty in-memory nodeState simulates a control-plane restart.
		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)

		_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name})
		require.NoError(t, err)

		got, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Empty(t, got.LastError)
	})

	t.Run("fetchNodeHealth clears its own transport error on subsequent success", func(t *testing.T) {
		factory := NewMockAgentClientFactory(t)
		client := NewMockAgentClient(t)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(client, nil).Twice()
		client.EXPECT().Health(mock.Anything).Return(nil, errors.New("tunnel: node reverse tunnel is offline")).Once()
		client.EXPECT().Health(mock.Anything).Return(healthyResp, nil).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)

		_, _, err = syncer.getTelemetry().fetchNodeHealth(ctx, *exitNode, healthFetchOpDrift)
		require.Error(t, err)
		got, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "tunnel: node reverse tunnel is offline", got.LastError)

		_, health, err := syncer.getTelemetry().fetchNodeHealth(ctx, *got, healthFetchOpDrift)
		require.NoError(t, err)
		require.NotNil(t, health)

		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Empty(t, got.LastError)
	})

	t.Run("real sync/apply error is NOT clobbered even after prior transport error", func(t *testing.T) {
		factory := NewMockAgentClientFactory(t)
		client := NewMockAgentClient(t)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(client, nil).Times(3)
		client.EXPECT().Health(mock.Anything).Return(healthyResp, nil).Twice()
		client.EXPECT().Metrics(mock.Anything).Return(metricsResp, nil).Once()
		client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(nil, errors.New("proto: agent request POST /agent/v1/config/apply failed: tunnel: node reverse tunnel is offline")).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)

		// 1. Real failing SyncNode (hits recordNodeTransportError inside reconciler) must NOT be cleared on health recovery.
		require.NoError(t, syncer.recordNodeHealthTransportError(ctx, *exitNode, errors.New("proto: agent request GET /agent/v1/health failed: temporary timeout")))
		_, err = syncer.SyncNode(ctx, exitNode.ID)
		require.Error(t, err)
		got, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Contains(t, got.LastError, "POST /agent/v1/config/apply")

		_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name})
		require.NoError(t, err)
		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Contains(t, got.LastError, "POST /agent/v1/config/apply", "health tick must not wipe real SyncNode apply transport error")

		// 2. Reconcile- and runtime_info-scoped fetchNodeHealth failures must NOT be cleared,
		// even after a simulated control-plane restart (empty in-memory nodeState).
		reconcileFactory := NewMockAgentClientFactory(t)
		reconcileClient := NewMockAgentClient(t)
		reconcileFactory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(reconcileClient, nil).Times(3)
		reconcileClient.EXPECT().Health(mock.Anything).Return(nil, errors.New("proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline")).Twice()
		reconcileClient.EXPECT().Health(mock.Anything).Return(healthyResp, nil).Once()
		reconcileClient.EXPECT().Metrics(mock.Anything).Return(metricsResp, nil).Once()

		reconcileSyncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: reconcileFactory,
			Clock:         clock,
		})
		require.NoError(t, err)

		_, _, err = reconcileSyncer.getTelemetry().fetchNodeHealth(ctx, *exitNode, healthFetchOpRuntimeInfo)
		require.Error(t, err)
		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "sync: runtime_info: proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline", got.LastError)

		_, _, err = reconcileSyncer.getTelemetry().fetchNodeHealth(ctx, *exitNode, healthFetchOpReconcile)
		require.Error(t, err)
		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "sync: reconcile: proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline", got.LastError)

		// Fresh ClusterSyncer (empty nodeState, simulating CP restart) must still NOT clear the reconcile error.
		restartedSyncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: reconcileFactory,
			Clock:         clock,
		})
		require.NoError(t, err)
		_, err = restartedSyncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name})
		require.NoError(t, err)
		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "sync: reconcile: proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline", got.LastError)

		_, _, err = syncer.getTelemetry().fetchNodeHealth(ctx, *got, healthFetchOpDrift)
		require.NoError(t, err)
		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "sync: reconcile: proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline", got.LastError)
	})

	t.Run("FetchNodeSnapshot does not clear newer error recorded while Health RPC is in flight", func(t *testing.T) {
		require.NoError(t, st.UpdateNodeLastError(ctx, exitNode.ID, ""))

		factory := NewMockAgentClientFactory(t)
		client := NewMockAgentClient(t)
		var syncer *ClusterSyncer

		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(client, nil).Once()
		client.EXPECT().Health(mock.Anything).RunAndReturn(func(hctx context.Context) (*proto.HealthResponse, error) {
			// Concurrent health error recorded while this Health RPC is in flight must not be cleared by this snapshot.
			require.NoError(t, syncer.recordNodeHealthTransportError(hctx, *exitNode, errors.New("concurrent tunnel drop")))
			return healthyResp, nil
		}).Once()
		client.EXPECT().Metrics(mock.Anything).Return(metricsResp, nil).Once()

		var err error
		syncer, err = NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)

		_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name})
		require.NoError(t, err)

		got, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "concurrent tunnel drop", got.LastError)
	})

	t.Run("background drift health failure does NOT overwrite active sync/apply error", func(t *testing.T) {
		require.NoError(t, st.UpdateNodeLastError(ctx, exitNode.ID, "agent rejected xray config"))

		factory := NewMockAgentClientFactory(t)
		client := NewMockAgentClient(t)
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool {
			return n.ID == exitNode.ID
		})).Return(client, nil).Twice()
		client.EXPECT().Health(mock.Anything).Return(nil, errors.New("proto: agent request GET /agent/v1/health failed: tunnel: node reverse tunnel is offline")).Once()
		client.EXPECT().Health(mock.Anything).Return(healthyResp, nil).Once()
		client.EXPECT().Metrics(mock.Anything).Return(metricsResp, nil).Once()

		// Fresh syncer simulates even post-restart state where only DB holds the sync/apply error.
		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
			Clock:         clock,
		})
		require.NoError(t, err)

		// Transient tunnel blip during ReconcileDrift must NOT overwrite the persisted sync error.
		_, _, err = syncer.getTelemetry().fetchNodeHealth(ctx, *exitNode, healthFetchOpDrift)
		require.Error(t, err)
		got, err := st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "agent rejected xray config", got.LastError)

		// Subsequent health recovery must STILL preserve the real sync/apply error.
		_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name})
		require.NoError(t, err)
		got, err = st.GetNodeByID(ctx, exitNode.ID)
		require.NoError(t, err)
		assert.Equal(t, "agent rejected xray config", got.LastError)
	})
}
