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
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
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
	dbPath := filepath.Join(t.TempDir(), "data", "test.db")
	st, err := store.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	return st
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
	role string,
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
		Role:         role,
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
	allowed := map[string][2]string{
		"127.0.0.1:9223":     {"https://127.0.0.1:9223", "127.0.0.1"},
		"[::1]:9223":         {"https://[::1]:9223", "::1"},
		"10.250.0.2:9223":    {"https://10.250.0.2:9223", "10.250.0.2"},
		"172.28.240.3:9223":  {"https://172.28.240.3:9223", "172.28.240.3"},
		"[fd00:db8::2]:9223": {"https://[fd00:db8::2]:9223", "fd00:db8::2"},
	}
	for input, want := range allowed {
		base, sni, err := normalizeAgentAddr(input)
		require.NoErrorf(t, err, "input=%q", input)
		require.Equalf(t, want[0], base, "input=%q", input)
		require.Equalf(t, want[1], sni, "input=%q", input)
	}

	rejected := []string{
		"",
		"http://127.0.0.1:9223",
		"https://127.0.0.1:9223",
		"https://[::1]:9223",
		"0.0.0.0:9223",
		"[::]:9223",
		"198.51.100.10:9223",
		"203.0.113.10:9223",
		"[2001:db8::1]:9223",
		"169.254.169.254:9223",
		"100.64.0.1:9223",
		"[fe80::1]:9223",
		"[::1%lo0]:9223",
		"[::ffff:127.0.0.1]:9223",
		"[::ffff:10.250.0.1]:9223",
		"[127.0.0.1]:9223",
		"localhost:9223",
		"exit.example.com:9223",
		"https://user:pass@127.0.0.1:9223",
		"https://127.0.0.1:9223/extra",
		"https://127.0.0.1:9223?x=1",
		"127.0.0.1:0",
		"127.0.0.1:09223",
		"127.0.0.1:+9223",
		"127.0.0.1:-9223",
		"127.0.0.1:70000",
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

func TestClusterSyncerEndToEndMTLS(t *testing.T) {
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

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, probeTarget.URL, clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", &orderMu, &applyOrder, "", clock)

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
		Role:                 "exit",
		AgentAddr:            exitAgent.addr,
		PublicIPv4:           "198.51.100.10",
		PublicIPv6:           "2001:db8::10",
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

	relayNode := &store.Node{
		Name:                 "relay-1",
		Role:                 "relay",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RelaySlotPortsJSON:   `{"1": 8445}`,
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))

	disabledNode := &store.Node{
		Name:                 "relay-disabled",
		Role:                 "relay",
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

	// Seed encrypted active upstream for slot 1 (using RFC 5737 public IP).
	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@203.0.113.55:1080#TestUpstream", upstream.ValidateOptions{})
	require.NoError(t, err)
	upEnc, err := box.EncryptString(parsedUp.NormalizedConfig)
	require.NoError(t, err)
	upRecord := &store.Upstream{
		Slot:      1,
		Name:      "TestUpstream",
		Protocol:  parsedUp.Protocol,
		ConfigEnc: upEnc,
	}
	require.NoError(t, st.CreateUpstream(ctx, upRecord))

	// Seed egress slots: 0=direct, 1=upstream, 2=blackhole.
	upID := upRecord.ID
	for _, sl := range []*store.EgressSlot{
		{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"},
		{Slot: 1, Mode: "upstream", ActiveUpstreamID: &upID, TransitUUID: testUUID(t), Label: "External"},
		{Slot: 2, Mode: "blackhole", TransitUUID: testUUID(t), Label: "Blackhole"},
	} {
		require.NoError(t, st.UpsertEgressSlot(ctx, sl))
	}

	// Seed users + subscriptions covering active, slot-1 upstream, blackhole slot, disabled, and expiring.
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
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	})
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "bob",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    0,
		TrafficResetStrategy: "none",
		AssignedSlot:         1,
		AllowDirect:          false,
		CreatedAt:            createdAt,
	})
	charlie := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "charlie",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		AssignedSlot:         2, // blackhole slot
		AllowDirect:          false,
		CreatedAt:            createdAt,
	})
	dave := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "dave",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "disabled",
		TrafficResetStrategy: "day",
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	})
	eve := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "eve",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		ExpireAt:             &eveExpire,
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	})

	// Construct real MTLSClientFactory + ClusterSyncer.
	factory, err := NewMTLSClientFactory(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:             st,
		Box:               box,
		ClientFactory:     factory,
		DefaultProbeURL:   probeTarget.URL,
		AgentTimeout:      5 * time.Second,
		Clock:             clock,
		DefaultRelayLabel: "Relay",
		DefaultExitLabel:  "Exit",
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// === 1. ReconcileCluster: exit pushed strictly BEFORE relay, hashes persisted ===
	require.NoError(t, syncer.ReconcileCluster(ctx))

	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	require.Equal(t, []string{"exit-1", "relay-1"}, gotOrder)

	// Verify rendered exit config contains decrypted socks5 upstream egress-1 and transit clients.
	exitCfgRaw := exitAgent.runner.lastConfig()
	assert.Contains(t, string(exitCfgRaw), `"egress-1"`)
	assert.Contains(t, string(exitCfgRaw), `"203.0.113.55"`)
	assert.Contains(t, string(exitCfgRaw), `"transit-v4"`)
	assert.Contains(t, string(exitCfgRaw), `"acceptProxyProtocol":true`)

	// Verify rendered relay config has slot-0-v4 (:443) and slot-1-v4 (:8445), and NO slot-2 (blackhole).
	relayCfgRaw := relayAgent.runner.lastConfig()
	assert.Contains(t, string(relayCfgRaw), `"slot-0-v4"`)
	assert.Contains(t, string(relayCfgRaw), `"slot-1-v4"`)
	assert.NotContains(t, string(relayCfgRaw), `"slot-2`)

	// Verify persisted SQLite node status fields.
	gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.ConfigHash(exitCfgRaw), gotExit.LastConfigHash)
	assert.Equal(t, "25.1.1", gotExit.LastXrayVersion)
	assert.NotNil(t, gotExit.LastSeenAt)
	assert.Empty(t, gotExit.LastError)

	gotRelay, err := st.GetNodeByID(ctx, relayNode.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.ConfigHash(relayCfgRaw), gotRelay.LastConfigHash)
	assert.Equal(t, "25.1.1", gotRelay.LastXrayVersion)
	assert.NotNil(t, gotRelay.LastSeenAt)
	assert.Empty(t, gotRelay.LastError)

	// === 2. SyncNode: single enabled node succeeds, disabled node fails closed ===
	singleHash, err := syncer.SyncNode(ctx, relayNode.ID)
	require.NoError(t, err)
	require.Equal(t, gotRelay.LastConfigHash, singleHash)

	_, err = syncer.SyncNode(ctx, disabledNode.ID)
	require.ErrorIs(t, err, ErrNodeDisabled)

	// === 3. SyncUsersLive: adds new user across slot-* and direct-*, NEVER touches transit-* ===
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "frank",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	})
	require.NoError(t, syncer.SyncUsersLive(ctx))

	exitCalls := exitAgent.grpc.snapshotCalls()
	relayCalls := relayAgent.grpc.snapshotCalls()

	addedOnDirectV4 := false
	addedOnDirectV6 := false
	for _, c := range exitCalls {
		require.Falsef(t, strings.HasPrefix(c.tag, "transit") || c.tag == "api" || strings.HasPrefix(c.email, "egress-"),
			"SyncUsersLive illegally touched protected inbound/user on exit: %+v", c)
		if c.op == "add" && c.email == "frank" && c.tag == "direct-v4" {
			addedOnDirectV4 = true
		}
		if c.op == "add" && c.email == "frank" && c.tag == "direct-v6" {
			addedOnDirectV6 = true
		}
	}
	require.True(t, addedOnDirectV4, "expected frank added on direct-v4")
	require.True(t, addedOnDirectV6, "expected frank added on direct-v6")

	addedOnSlot0 := false
	for _, c := range relayCalls {
		if c.op == "add" && c.email == "frank" && c.tag == "slot-0-v4" {
			addedOnSlot0 = true
		}
	}
	require.True(t, addedOnSlot0, "expected frank added on slot-0-v4")

	// === 4. RestartNode ===
	beforeRestarts := exitAgent.runner.restartCount()
	ver, err := syncer.RestartNode(ctx, exitNode.ID)
	require.NoError(t, err)
	require.Equal(t, "25.1.1", ver)
	require.Equal(t, beforeRestarts+1, exitAgent.runner.restartCount())

	// === 5. ProbeUpstreamOnExit & ProbeOutbound (upstream.ExitProber) ===
	probeOutbound := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`)
	probeResp, err := syncer.ProbeUpstreamOnExit(ctx, probeOutbound, probeTarget.URL, 5*time.Second)
	require.NoError(t, err)
	assert.True(t, probeResp.OK)
	assert.Equal(t, "198.51.100.88", probeResp.EgressIP)
	assert.Equal(t, http.StatusOK, probeResp.StatusCode)

	upProbeRes, err := syncer.ProbeOutbound(ctx, probeOutbound, probeTarget.URL, 5*time.Second)
	require.NoError(t, err)
	assert.True(t, upProbeRes.OK)
	assert.Equal(t, "198.51.100.88", upProbeRes.EgressIP)

	// === 6. FetchNodeSnapshot: queries /health + /metrics and filters out egress-* transit stats ===
	exitAgent.grpc.setTraffic([]proto.UserTrafficDelta{
		{Email: "alice", UplinkBytes: 600, DownlinkBytes: 500},
		{Email: "egress-0", UplinkBytes: 999999, DownlinkBytes: 999999},
	})
	targets, err := syncer.ListNodes(ctx)
	require.NoError(t, err)
	require.Len(t, targets, 3)

	snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name, Role: exitNode.Role, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap.Reachable)
	assert.True(t, snap.XrayUp)
	assert.True(t, snap.TransitOK)
	assert.True(t, snap.IPHealthy)
	assert.Positive(t, snap.MemTotalBytes)
	assert.Equal(t, 1, snap.ActiveUsers)
	require.Len(t, snap.UserTraffic, 1)
	assert.Equal(t, "alice", snap.UserTraffic[0].Username)
	assert.Equal(t, int64(600), snap.UserTraffic[0].UploadBytes)
	assert.Equal(t, int64(500), snap.UserTraffic[0].DownloadBytes)

	// === 7. ApplyTrafficAndQuotas: auto-limits alice & live-removes from agents, expires eve, resets next day ===
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, snap.UserTraffic, clock()))

	aliceAfterLimit, err := st.GetSubscriptionByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1100), aliceAfterLimit.TrafficUsedBytes)
	assert.Equal(t, "limited", aliceAfterLimit.Status)
	// Verify alice was live-removed from BOTH exit (direct-v4/v6) and relay (slot-0-v4).
	assert.NotContains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice")
	assert.NotContains(t, relayAgent.syncer.Snapshot()["slot-0-v4"], "alice")

	// Advance clock past eve's expiry -> eve auto-marked expired & live-removed.
	setClock(eveExpire.Add(time.Minute))
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, nil, clock()))
	eveExpired, err := st.GetSubscriptionByID(ctx, eve.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", eveExpired.Status)
	assert.NotContains(t, relayAgent.syncer.Snapshot()["slot-0-v4"], "eve")

	// Advance clock to next UTC day -> alice's daily quota resets to 0 & restores active status + live-re-added!
	// Manually disabled dave and expired eve MUST remain disabled/expired.
	nextDay := time.Date(2026, 11, 26, 0, 5, 0, 0, time.UTC)
	setClock(nextDay)
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, nil, nextDay))
	aliceReset, err := st.GetSubscriptionByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Zero(t, aliceReset.TrafficUsedBytes)
	assert.Equal(t, "active", aliceReset.Status)
	assert.NotNil(t, aliceReset.LastResetAt)
	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice")
	assert.Contains(t, relayAgent.syncer.Snapshot()["slot-0-v4"], "alice")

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
		DefaultRelayLabel:  "Relay",
		DefaultExitLabel:   "Exit",
		Clock:              clock,
	})
	require.NoError(t, err)

	// Active alice (slot 0 + direct): gets relay-1 (slot 0 :443) + exit-1 (IPv4 & IPv6 on public :443), excludes relay-disabled.
	aliceProf, err := subProv.GetProfileByToken(ctx, alice.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusActive, aliceProf.Status)
	wantURL := "https://sub.example.com/sub-secret/" + alice.SubToken
	assert.Equal(t, wantURL, aliceProf.SubscriptionURL)
	require.Len(t, aliceProf.Endpoints, 3)
	for _, ep := range aliceProf.Endpoints {
		assert.NotEqual(t, "192.0.2.99", ep.Host, "disabled node leaked into subscription endpoints")
		if ep.Role == "exit" {
			assert.Equal(t, 443, ep.Port, "exit_sni_mux endpoint must advertise public port 443")
		}
	}

	// Active bob (slot 1 upstream, allow_direct=false): gets only relay-1 on port 8445.
	bobProf, err := subProv.GetProfileByToken(ctx, bob.SubToken)
	require.NoError(t, err)
	require.Len(t, bobProf.Endpoints, 1)
	assert.Equal(t, 8445, bobProf.Endpoints[0].Port)
	assert.Equal(t, 1, bobProf.Endpoints[0].Slot)

	// Active charlie (slot 2 blackhole, allow_direct=false): MUST have 0 endpoints!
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
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", &orderMu, &applyOrder, "", clock)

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
		Role:                 "exit",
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
		Role:                 "relay",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}))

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
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, nil, sameWeek))
	for _, id := range []int64{uWeek.ID, uMonth.ID, uNone.ID} {
		u, err := st.GetSubscriptionByID(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, "limited", u.Status)
		assert.Equal(t, int64(600), u.TrafficUsedBytes)
	}

	// Monday 2026-11-30 00:01 UTC: new ISO week, still November -> only weekly-user resets!
	nextMonday := time.Date(2026, 11, 30, 0, 1, 0, 0, time.UTC)
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, nil, nextMonday))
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
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, nil, nextMonth))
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

	// ProbeUpstreamOnExit with no enabled exit nodes returns ErrNoEnabledExitNode.
	_, err = syncer.ProbeUpstreamOnExit(ctx, json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`), "", 5*time.Second)
	require.ErrorIs(t, err, ErrNoEnabledExitNode)

	// Corrupted encrypted REALITY private key fails closed before any RPC and does not echo ciphertext.
	badCiphertext := "v1:CORRUPTED_SECRET_CIPHERTEXT_PAYLOAD"
	badNode := &store.Node{
		Name:                 "exit-bad",
		Role:                 "exit",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}))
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
		AllowDirect:       true,
	})
	uPastExpire := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "pastexpire",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		ExpireAt:    &past,
		AllowDirect: true,
	})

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
		Role:                 "relay",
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
		nodes: []metrics.NodeTarget{{ID: 1, Name: "exit-1", Role: "exit", Enabled: true}},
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
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-1",
		Role:                 "exit",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}))

	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "alice",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "bob",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})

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
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "charlie",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})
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
	liveDirect := exitAgent.syncer.Snapshot()["direct-v4"]
	assert.Contains(t, liveDirect, "alice")
	assert.Contains(t, liveDirect, "charlie")
	assert.NotContains(t, liveDirect, "bob")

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
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		Role:                 "exit",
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
		Role:                 "relay",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}))

	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "alice",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})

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
	exitAgent.syncer.ResetFromConfig(nil)
	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice")

	// 2. Config hash drift (new user added in DB): must push updated config to exit BEFORE relay.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()

	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "bob",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})
	require.NoError(t, syncer.ReconcileDrift(ctx))

	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	require.Equal(t, []string{"exit-1", "relay-1"}, gotOrder)
	assert.Contains(t, string(exitAgent.runner.lastConfig()), `"bob"`)
	assert.Contains(t, string(relayAgent.runner.lastConfig()), `"bob"`)

	// 3. Fail-closed: if exit fails config push during drift, relay MUST NOT be pushed.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()
	exitAgent.runner.mu.Lock()
	exitAgent.runner.testErr = errors.New("simulated exit config test error")
	exitAgent.runner.mu.Unlock()

	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "charlie",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})
	require.ErrorIs(t, syncer.ReconcileDrift(ctx), ErrConfigApplyFailed)

	orderMu.Lock()
	gotOrder = append([]string(nil), applyOrder...)
	orderMu.Unlock()
	require.Equal(t, []string{"exit-1"}, gotOrder)
}

func TestSyncerResolveIPsDNSValidation(t *testing.T) {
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
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		Role:                 "exit",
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
		Role:                 "relay",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "external",
		RealitySNI:           "decoy.example.com",
		RealityDest:          "decoy.example.com:443",
		RelaySlotPortsJSON:   `{"1": 8445}`,
		RealityPrivateKeyEnc: relayPrivEnc,
		RealityPublicKey:     relayPub,
		RealityShortID:       relaySID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	require.NoError(t, st.CreateNode(ctx, relayNode))

	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@upstream.example.com:1080#HostUp", upstream.ValidateOptions{})
	require.NoError(t, err)
	upEnc, err := box.EncryptString(parsedUp.NormalizedConfig)
	require.NoError(t, err)
	upRec := &store.Upstream{Slot: 1, Name: "HostUp", Protocol: parsedUp.Protocol, ConfigEnc: upEnc}
	require.NoError(t, st.CreateUpstream(ctx, upRec))
	upID := upRec.ID
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}))
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 1, Mode: "upstream", ActiveUpstreamID: &upID, TransitUUID: testUUID(t)}))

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
	require.ErrorIs(t, syncer.ReconcileCluster(ctx), xray.ErrInvalidExternalDest)
	_, err = syncer.SyncNode(ctx, relayNode.ID)
	require.ErrorIs(t, err, xray.ErrInvalidExternalDest)

	// 4. External REALITY dest resolving to cluster relay IP fails closed.
	setDNS("192.0.2.10", "203.0.113.71")
	require.ErrorIs(t, syncer.ReconcileCluster(ctx), xray.ErrInvalidExternalDest)

	// 5. Missing DNS entry (NXDOMAIN) fails closed.
	setDNS("", "203.0.113.71")
	require.ErrorIs(t, syncer.ReconcileCluster(ctx), xray.ErrInvalidExternalDest)

	// 6. Both resolving to clean RFC 5737 public IPs succeeds end-to-end!
	setDNS("203.0.113.70", "203.0.113.71")
	require.NoError(t, syncer.ReconcileCluster(ctx))
}

func TestQuotaReloadPreservesConcurrentAdminDisabled(t *testing.T) {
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

	// Simulate concurrent admin edits happening right before status reload in applyTrafficAndQuotasLocked.
	syncer.beforeStatusReloadHook = func(subID int64) {
		fresh, err := st.GetSubscriptionByID(ctx, subID)
		if err != nil {
			return
		}
		switch subID {
		case alice.ID, bob.ID:
			fresh.Status = xray.UserStatusDisabled
			_ = st.UpdateSubscription(ctx, fresh)
		case charlie.ID:
			fresh.TrafficLimitBytes = 5000
			_ = st.UpdateSubscription(ctx, fresh)
		}
	}

	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, []metrics.TrafficDelta{
		{Username: bob.XrayEmail, UploadBytes: 900},
		{Username: charlie.XrayEmail, UploadBytes: 900},
	}, day2))

	gotAlice, err := st.GetSubscriptionByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusDisabled, gotAlice.Status)

	gotBob, err := st.GetSubscriptionByID(ctx, bob.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusDisabled, gotBob.Status)

	gotCharlie, err := st.GetSubscriptionByID(ctx, charlie.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusActive, gotCharlie.Status)
	assert.Equal(t, int64(5000), gotCharlie.TrafficLimitBytes)
}

func TestNodeStatusTargetedUpdatesAndLiveSyncErrorRecovery(t *testing.T) {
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
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-1",
		Role:                 "exit",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}))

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
	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name, Role: exitNode.Role, Enabled: true})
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
	agent1 := startRealMTLSAgent(t, ca1, "exit-ca1", "exit", nil, nil, "", clock)
	agent2 := startRealMTLSAgent(t, ca2, "exit-ca2", "exit", nil, nil, "", clock)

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
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	exitAgent := startRealMTLSAgent(t, ca, "exit-crashed", "exit", nil, nil, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-crashed",
		Role:                 "exit",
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
		Role:    exitNode.Role,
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

	// When Xray IS running and gRPC fails, FetchNodeSnapshot MUST fail (502 preserved).
	exitAgent.runner.setRunning(true)
	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{
		ID:      exitNode.ID,
		Name:    exitNode.Name,
		Role:    exitNode.Role,
		Enabled: true,
	})
	require.Error(t, err)
}

func TestReconcileDriftNoRestartOnUserOnlyChangesAndFullRestartOnStructuralOrDown(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", nil, nil, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		Role:                 "exit",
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
		Role:                 "relay",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "alice",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})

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
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "bob",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})
	alice.Status = "disabled"
	require.NoError(t, st.UpdateSubscription(ctx, alice))
	require.NoError(t, syncer.SyncUsersLive(ctx))

	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"exit", string(exitAgent.runner.lastConfig())},
		{"relay", string(relayAgent.runner.lastConfig())},
	} {
		assert.Contains(t, tc.raw, `"bob"`, tc.name)
		assert.NotContains(t, tc.raw, `"alice"`, tc.name)
	}
	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "bob")
	assert.NotContains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice")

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
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "carol",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})
	require.NoError(t, coldSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, string(exitAgent.runner.lastConfig()), `"carol"`)
	assert.Contains(t, string(relayAgent.runner.lastConfig()), `"carol"`)

	// 3. Structural change (relay CoverTLSPort changed) MUST trigger full ApplyConfig with restart on relay ONLY!
	relayNode.CoverTLSPort = 9444
	require.NoError(t, st.UpdateNode(ctx, relayNode))
	require.NoError(t, coldSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
	relayRestarts = relayAgent.runner.restartCount()

	// 4. Stopped Xray MUST trigger full ApplyConfig with restart even when structural & full config match!
	exitAgent.runner.mu.Lock()
	exitAgent.runner.running = false
	exitAgent.runner.recoverOnRestart = true
	exitAgent.runner.mu.Unlock()
	require.NoError(t, coldSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	exitRestarts = exitAgent.runner.restartCount()

	// 5. Cold boot with drifted disk hash (unknown structural baseline) must fail closed with full restart!
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:   "dave",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	})
	coldDriftedSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	require.NoError(t, coldDriftedSyncer.ReconcileDrift(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts+1, relayAgent.runner.restartCount())
}

type realMTLSAgentOptions struct {
	transitProber agent.TransitProber
	certExpiryFn  func() *float64
}

func startRealMTLSAgentWithOptions(
	t *testing.T,
	ca *pki.CA,
	nodeName string,
	role string,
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
		Role:          role,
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

func TestStructuralHashDirectSlotRoutingAndVisionTargetExitPropagation(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 17, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	exit1Agent := startRealMTLSAgent(t, ca, "exit-1", "exit", nil, nil, "", clock)
	exit2Agent := startRealMTLSAgent(t, ca, "exit-2", "exit", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-vision", "relay", nil, nil, "", clock)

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
		Role:                 "exit",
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
		Role:                 "exit",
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

	targetExit2 := exit2.ID
	relayNode := &store.Node{
		Name:                 "relay-vision",
		Role:                 "relay",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RelaySlotPortsJSON:   `{"1":8446}`,
		ClientTransport:      "vision",
		TargetExitNodeID:     &targetExit2,
		RealityPrivateKeyEnc: rPrivEnc,
		RealityPublicKey:     rPub,
		RealityShortID:       rSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))

	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}))
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 1, Mode: "direct", TransitUUID: testUUID(t), Label: "Slot1"}))
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 2, Mode: "blackhole", TransitUUID: testUUID(t), Label: "Blocked"}))

	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "alice",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    now,
	})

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

	// 1. Initial reconcile verifies Vision transport and explicit TargetExitNodeID propagation.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	relayCfg := string(relayAgent.runner.lastConfig())
	assert.Contains(t, relayCfg, `"network":"tcp"`)
	assert.Contains(t, relayCfg, `"flow":"xtls-rprx-vision"`)
	assert.Contains(t, relayCfg, `"198.51.100.20"`)
	assert.Contains(t, relayCfg, `"exit2.example.com"`)
	assert.NotContains(t, relayCfg, `"198.51.100.10"`)
	exit2Cfg := string(exit2Agent.runner.lastConfig())
	assert.Contains(t, exit2Cfg, `"network":"tcp"`)
	assert.Contains(t, exit2Cfg, `"flow":"xtls-rprx-vision"`)

	exit1Restarts := exit1Agent.runner.restartCount()
	exit2Restarts := exit2Agent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	// 2. Adding a slot==0 direct user AND a slot==1 relay-only (AllowDirect=false) user MUST keep
	//    structuralHash IDENTICAL across all nodes -> 0 restarts!
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "bob",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    now,
	})
	relayOnlySlot1 := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "relayonly",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  false,
		CreatedAt:    now,
	})

	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exit1Restarts, exit1Agent.runner.restartCount())
	assert.Equal(t, exit2Restarts, exit2Agent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	// Verify Vision live user sync passes xtls-rprx-vision flow to relay & exit-2.
	foundVisionLiveFlow := false
	for _, call := range relayAgent.grpc.snapshotCalls() {
		if call.op == "add" && call.email == "bob" && call.flow == xray.VLESSFlowVision {
			foundVisionLiveFlow = true
			break
		}
	}
	require.Truef(t, foundVisionLiveFlow, "expected SyncUsersLive to pass flow=%q on vision relay", xray.VLESSFlowVision)

	// 3. Adding a direct user with AssignedSlot >= 1 MUST change structuralHash on exit nodes
	//    (because routing.rules gained a per-slot user rule -> requires restart) while keeping
	//    relay structuralHash identical (0 restarts on relay)!
	carol := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "carol",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  true,
		CreatedAt:    now,
	})

	loadedBefore, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	_, _, exitStructWithCarol, err := renderNodeConfig(loadedBefore.state, "exit-1")
	require.NoError(t, err)
	_, _, relayStructWithCarol, err := renderNodeConfig(loadedBefore.state, "relay-vision")
	require.NoError(t, err)

	// Directly compare structuralHash with vs without carol.
	stateWithoutCarol := loadedBefore.state
	stateWithoutCarol.Users = slices.DeleteFunc(append([]xray.UserEntry(nil), loadedBefore.state.Users...), func(u xray.UserEntry) bool {
		return u.Username == "carol"
	})
	_, _, exitStructWithoutCarol, err := renderNodeConfig(stateWithoutCarol, "exit-1")
	require.NoError(t, err)
	_, _, relayStructWithoutCarol, err := renderNodeConfig(stateWithoutCarol, "relay-vision")
	require.NoError(t, err)
	require.NotEqual(t, exitStructWithoutCarol, exitStructWithCarol)
	require.Equal(t, relayStructWithoutCarol, relayStructWithCarol)

	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exit1Restarts+1, exit1Agent.runner.restartCount())
	assert.Equal(t, exit2Restarts+1, exit2Agent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, string(exit1Agent.runner.lastConfig()), `"carol"`)
	assert.Contains(t, string(exit1Agent.runner.lastConfig()), `"outboundTag":"egress-1"`)
	exit1Restarts = exit1Agent.runner.restartCount()
	exit2Restarts = exit2Agent.runner.restartCount()

	// Reassigning carol from slot 1 back to slot 0 also removes the routing rule -> triggers exit restart, 0 relay restarts!
	carol.AssignedSlot = 0
	require.NoError(t, st.UpdateSubscription(ctx, carol))
	require.NoError(t, syncer.ReconcileDrift(ctx))
	assert.Equal(t, exit1Restarts+1, exit1Agent.runner.restartCount())
	assert.Equal(t, exit2Restarts+1, exit2Agent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())

	// Restore carol to slot 1 and create a blackhole-slot direct user to verify SubProvider!
	carol.AssignedSlot = 1
	require.NoError(t, st.UpdateSubscription(ctx, carol))
	blackholeUser := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "blackholed",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 2,
		AllowDirect:  true,
		CreatedAt:    now,
	})

	subProv, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		Clock:      clock,
	})
	require.NoError(t, err)

	// Carol (AssignedSlot=1, AllowDirect=true): gets relay-vision (tcp/vision on :8446), exit-1 (xhttp on :443), exit-2 (tcp/vision on :443)!
	carolProf, err := subProv.GetProfileByToken(ctx, carol.SubToken)
	require.NoError(t, err)
	require.Len(t, carolProf.Endpoints, 3)
	byHost := make(map[string]sub.Endpoint, len(carolProf.Endpoints))
	for _, ep := range carolProf.Endpoints {
		byHost[ep.Host] = ep
	}
	epRelay := byHost["192.0.2.10"]
	assert.Equal(t, "tcp", epRelay.Transport)
	assert.Equal(t, xray.VLESSFlowVision, epRelay.Flow)
	assert.Equal(t, 8446, epRelay.Port)
	assert.Equal(t, 1, epRelay.Slot)

	epExit1 := byHost["198.51.100.10"]
	assert.Equal(t, "xhttp", epExit1.Transport)
	assert.Empty(t, epExit1.Flow)
	assert.Equal(t, 443, epExit1.Port)
	assert.Equal(t, 1, epExit1.Slot)

	epExit2 := byHost["198.51.100.20"]
	assert.Equal(t, "tcp", epExit2.Transport)
	assert.Equal(t, xray.VLESSFlowVision, epExit2.Flow)
	assert.Equal(t, 443, epExit2.Port)
	assert.Equal(t, 1, epExit2.Slot)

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

	// Blackhole slot direct user MUST get 0 endpoints (fail closed).
	bhProf, err := subProv.GetProfileByToken(ctx, blackholeUser.SubToken)
	require.NoError(t, err)
	assert.Empty(t, bhProf.Endpoints)

	// Disabling relay-vision's explicit target exit (exit-2) must omit relay-vision from subscriptions
	// while still publishing enabled exit-1 for direct users.
	exit2.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, exit2))
	carolAfterDisable, err := subProv.GetProfileByToken(ctx, carol.SubToken)
	require.NoError(t, err)
	require.Len(t, carolAfterDisable.Endpoints, 1)
	assert.Equal(t, xray.RoleExit, carolAfterDisable.Endpoints[0].Role)
	assert.Equal(t, "198.51.100.10", carolAfterDisable.Endpoints[0].Host)

	relayOnlyProf, err := subProv.GetProfileByToken(ctx, relayOnlySlot1.SubToken)
	require.NoError(t, err)
	assert.Empty(t, relayOnlyProf.Endpoints)
}

func TestActiveRelayTransitProbeAndAlertEngine(t *testing.T) {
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

	exitAAgent := startRealMTLSAgent(t, ca, "exit-a", "exit", nil, nil, "", clock)
	exitBAgent := startRealMTLSAgent(t, ca, "exit-b", "exit", nil, nil, "", clock)
	relayAgent := startRealMTLSAgentWithOptions(t, ca, "relay-1", "relay", clock, realMTLSAgentOptions{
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
		Role:                 "exit",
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
		Role:                 "exit",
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
	targetExitB := exitB.ID
	relayNode := &store.Node{
		Name:                 "relay-1",
		Role:                 "relay",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		TargetExitNodeID:     &targetExitB,
		RealityPrivateKeyEnc: rPrivEnc,
		RealityPublicKey:     rPub,
		RealityShortID:       rSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}))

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

	// Reconcile so relay has active slot-0-v4 inbound (passive transit check is true).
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

	target := metrics.NodeTarget{ID: relayNode.ID, Name: relayNode.Name, Role: relayNode.Role, Enabled: true}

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

	// 3. Disabling the relay's explicit TargetExitNodeID (exit-b) MUST fail closed (TransitOK=false)
	//    even though primary exit-a is still enabled!
	exitB.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, exitB))
	snapDisabledTarget, err := syncer.FetchNodeSnapshot(ctx, target)
	require.NoError(t, err)
	assert.False(t, snapDisabledTarget.TransitOK)

	// 4. Verify address family selection & cross-family fallback (matching BuildRelayConfig).
	assert.Equal(t, []string{"198.51.100.10", "2001:db8::20"}, selectTransitProbeTargets(
		&store.Node{PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10"},
		&store.Node{PublicIPv4: "198.51.100.10", PublicIPv6: "2001:db8::20"},
	))
	assert.Equal(t, []string{"2001:db8::20"}, selectTransitProbeTargets(
		&store.Node{PublicIPv4: "192.0.2.10"},
		&store.Node{PublicIPv6: "2001:db8::20"},
	))
	assert.Equal(t, []string{"198.51.100.10"}, selectTransitProbeTargets(
		&store.Node{PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10"},
		&store.Node{PublicIPv4: "198.51.100.10"},
	))
	assert.Empty(t, selectTransitProbeTargets(
		&store.Node{PublicIPv4: "not-an-ip", PublicIPv6: "2001:db8::10"},
		&store.Node{PublicIPv4: "198.51.100.10", PublicIPv6: "2001:db8::20"},
	))
}

func TestMTLSClientFactoryReloaderGenerationRefreshAndCertExpiryDays(t *testing.T) {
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

	agent1 := startRealMTLSAgentWithOptions(t, ca1, "exit-ca1", "exit", clock, realMTLSAgentOptions{
		certExpiryFn: agentCertExpiry.Load,
	})
	agent2 := startRealMTLSAgentWithOptions(t, ca2, "exit-ca2", "exit", clock, realMTLSAgentOptions{
		certExpiryFn: agentCertExpiry.Load,
	})

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactoryFromReloader(reloader, 5*time.Second)
	require.NoError(t, err)
	defer factory.Close()

	node1 := &store.Node{
		Name:                 "exit-ca1",
		Role:                 "exit",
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

	target1 := metrics.NodeTarget{ID: node1.ID, Name: node1.Name, Role: node1.Role, Enabled: true}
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

func TestSyncUsersLive_ExitDirectSlotRoutingAndRestartFreeSlot0(t *testing.T) {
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

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", nil, nil, "", clock)

	ePriv, ePub, eSID := testRealityKeyPair(t)
	ePrivEnc, err := box.EncryptString(ePriv)
	require.NoError(t, err)
	rPriv, rPub, rSID := testRealityKeyPair(t)
	rPrivEnc, err := box.EncryptString(rPriv)
	require.NoError(t, err)

	exitNode := &store.Node{
		Name:                 "exit-1",
		Role:                 "exit",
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
		Role:                 "relay",
		AgentAddr:            relayAgent.addr,
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RelaySlotPortsJSON:   `{"1":8446,"3":8448}`,
		RealityPrivateKeyEnc: rPrivEnc,
		RealityPublicKey:     rPub,
		RealityShortID:       rSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, relayNode))

	for _, sl := range []*store.EgressSlot{
		{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"},
		{Slot: 1, Mode: "direct", TransitUUID: testUUID(t), Label: "Slot1"},
		{Slot: 2, Mode: "blackhole", TransitUUID: testUUID(t), Label: "Blackhole"},
		{Slot: 3, Mode: "direct", TransitUUID: testUUID(t), Label: "Slot3"},
	} {
		require.NoError(t, st.UpsertEgressSlot(ctx, sl))
	}

	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "alice",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    clock(),
	})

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

	assertExitDirectRule := func(t *testing.T, username, wantOutbound string) {
		t.Helper()
		var cfg struct {
			Routing struct {
				Rules []xray.RoutingRule `json:"rules"`
			} `json:"routing"`
		}
		require.NoError(t, json.Unmarshal(exitAgent.runner.lastConfig(), &cfg))
		found := ""
		for _, r := range cfg.Routing.Rules {
			if slices.Contains(r.User, username) {
				found = r.OutboundTag
				break
			}
		}
		require.Equalf(t, wantOutbound, found, "exit routing rule for %q", username)
	}

	// 1. Slot 0 direct user & slot 1 relay-only user changes stay 100% restart-free (gRPC only).
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "bob",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    clock(),
	})
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "relayonly",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  false,
		CreatedAt:    clock(),
	})
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "bob")

	// 2. Adding a direct user on slot 1 MUST push full config (ApplyConfig NoRestart=false) on exit
	//    while keeping relay restart-free!
	carol := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "carol",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  true,
		CreatedAt:    clock(),
	})
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assertExitDirectRule(t, "carol", "egress-1")
	exitRestarts = exitAgent.runner.restartCount()

	// 3. Subsequent slot-0 user change while carol remains on slot 1 stays 100% restart-free!
	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "dave",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    clock(),
	})
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "dave")

	// 4. Moving carol from slot 1 -> slot 3 triggers exit ApplyConfig restart with egress-3 rule!
	carol.AssignedSlot = 3
	require.NoError(t, st.UpdateSubscription(ctx, carol))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assertExitDirectRule(t, "carol", "egress-3")
	exitRestarts = exitAgent.runner.restartCount()

	// 5. Moving carol from slot 3 -> blackhole slot 2 triggers exit ApplyConfig restart with block rule!
	carol.AssignedSlot = 2
	require.NoError(t, st.UpdateSubscription(ctx, carol))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assertExitDirectRule(t, "carol", "block")
	exitRestarts = exitAgent.runner.restartCount()

	// 6. Moving carol from blackhole slot 2 -> slot 0 triggers exit ApplyConfig restart removing per-slot rule!
	carol.AssignedSlot = 0
	require.NoError(t, st.UpdateSubscription(ctx, carol))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assertExitDirectRule(t, "carol", "")
	exitRestarts = exitAgent.runner.restartCount()

	// 7. Quota re-activation of a limited direct user on slot 1 via ApplyTrafficAndQuotas triggers exit ApplyConfig restart!
	quotaUser := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "quotaslot1",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     1000,
		TrafficResetStrategy: "day",
		AssignedSlot:         1,
		AllowDirect:          true,
		CreatedAt:            clock().Add(-24 * time.Hour),
	})
	nextDay := clock().Add(24 * time.Hour)
	nowMu.Lock()
	curNow = nextDay
	nowMu.Unlock()
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, nil, nextDay))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	assertExitDirectRule(t, "quotaslot1", "egress-1")
	exitRestarts = exitAgent.runner.restartCount()

	// 8. Cold-boot syncer (unknown baseline) with an active direct slot >= 1 user fails closed with exit ApplyConfig restart;
	//    after removing the slot >= 1 direct user, a cold-boot syncer with only slot 0 users stays restart-free!
	coldWithSlot1, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	require.NoError(t, coldWithSlot1.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts+1, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
	exitRestarts = exitAgent.runner.restartCount()

	quotaUser.Status = "disabled"
	require.NoError(t, st.UpdateSubscription(ctx, quotaUser))
	coldSlot0Only, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	require.NoError(t, coldSlot0Only.SyncUsersLive(ctx))
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayRestarts, relayAgent.runner.restartCount())
}

type mockTransitProbeClient struct {
	fn func(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error)
}

func (m *mockTransitProbeClient) ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	return m.fn(ctx, req)
}

func TestProbeRelayTransit_ConcurrentDualStackCancelAndBudget(t *testing.T) {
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

	ePriv, ePub, eSID := testRealityKeyPair(t)
	ePrivEnc, err := box.EncryptString(ePriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-dual",
		Role:                 "exit",
		AgentAddr:            "127.0.0.1:9223",
		PublicIPv4:           "198.51.100.20",
		PublicIPv6:           "2001:db8::20",
		RealityMode:          "self_steal",
		RealitySNI:           "exit-dual.example.com",
		CoverTLSPort:         9443,
		TransitPort:          9444,
		RealityPrivateKeyEnc: ePrivEnc,
		RealityPublicKey:     ePub,
		RealityShortID:       eSID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))
	relayNode := &store.Node{
		Name:       "relay-dual",
		Role:       "relay",
		AgentAddr:  "127.0.0.1:9224",
		PublicIPv4: "192.0.2.10",
		PublicIPv6: "2001:db8::10",
		Enabled:    true,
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
	ok := syncer.probeRelayTransit(probeCtx, relayNode, proberConcurrent)
	probeCancel()
	elapsed := time.Since(start)
	require.Truef(t, ok, "expected concurrent dual-stack probeRelayTransit to succeed (elapsed=%v)", elapsed)
	assert.Less(t, elapsed, 280*time.Millisecond)
	assert.Equal(t, int32(1), seenTimeoutSec.Load())

	// 3. Cancel-on-first-failure: when one family fails immediately, the sibling goroutine's context is canceled immediately.
	siblingCanceled := make(chan struct{}, 1)
	proberFailFast := &mockTransitProbeClient{
		fn: func(pctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			if req.TargetIP == "198.51.100.20" {
				return &proto.ProbeTransitResponse{OK: false, Error: "connection refused"}, nil
			}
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
	require.False(t, syncer.probeRelayTransit(ctx, relayNode, proberFailFast))
	assert.Less(t, time.Since(failStart), 500*time.Millisecond)
	select {
	case <-siblingCanceled:
	default:
		require.Fail(t, "expected sibling IPv6 probe context to be canceled immediately on IPv4 failure")
	}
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
		Role:                 "exit",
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
		Role:                 "relay",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{
		Slot:        0,
		Mode:        "direct",
		TransitUUID: testUUID(t),
		Label:       "Direct",
	}))
	return exitNode, relayNode
}

func TestClusterSyncerMock_ReconcileClusterOrderingAndFailClosed(t *testing.T) {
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
				assert.Equal(t, xray.ConfigHash(req.ConfigJSON), req.ExpectedHash)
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
				assert.Equal(t, xray.ConfigHash(req.ConfigJSON), req.ExpectedHash)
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
		syncer.recordAppliedConfig(exitNode.ID, exitNode.AgentAddr, "prevfull", "prevstruct", "")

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

	// 3. ProbeUpstreamOnExit and ProbeOutbound pass default URL, clamp timeout, and map response.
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
	assert.Equal(t, "cafebabe", gotNode.LastConfigHash)

	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID})
	require.ErrorIs(t, err, healthErr)

	probeResp, err := syncer.ProbeUpstreamOnExit(ctx, probeOutbound, "", 500*time.Millisecond)
	require.NoError(t, err)
	assert.True(t, probeResp.OK)
	assert.Equal(t, "198.51.100.77", probeResp.EgressIP)
	assert.Equal(t, http.StatusOK, probeResp.StatusCode)

	probeRes, err := syncer.ProbeOutbound(ctx, probeOutbound, "https://custom.example.com/ip", 5*time.Minute)
	require.NoError(t, err)
	assert.True(t, probeRes.OK)
	assert.Equal(t, int64(42), probeRes.RTTMs)
	assert.Equal(t, "198.51.100.77", probeRes.EgressIP)
	assert.Equal(t, now, probeRes.ProbedAt)

	require.Len(t, capturedReqs, 2)
	assert.Equal(t, "https://probe.example.com/ip", capturedReqs[0].ProbeURL)
	assert.Equal(t, 1, capturedReqs[0].TimeoutSec)
	assert.Equal(t, "https://custom.example.com/ip", capturedReqs[1].ProbeURL)
	assert.Equal(t, proto.MaxProbeTimeoutSec, capturedReqs[1].TimeoutSec)
}

func TestClusterSyncerMock_RestartNodeAndSyncUsersLive(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 21, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	exitNode, relayNode := seedMockClusterNodes(t, st, box)

	_ = createTestUserSub(t, st, &store.Subscription{
		XrayEmail:    "alice",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    now,
	})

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
		Return(&proto.SyncUsersResponse{Errors: []string{"slot-0-v4: grpc unavailable"}}, nil).Once()

	err = syncer.SyncUsersLive(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "slot-0-v4: grpc unavailable")
	gotRelay, err := st.GetNodeByID(ctx, relayNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "slot-0-v4: grpc unavailable", gotRelay.LastError)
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
		AssignedSlot:         0,
		AllowDirect:          true,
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
		AssignedSlot:         0,
		AllowDirect:          true,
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
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)
	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, err := box.EncryptString(exitPriv)
	require.NoError(t, err)
	exitNode := &store.Node{
		Name:                 "exit-1",
		Role:                 "exit",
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
	require.NoError(t, st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}))

	var muSettings sync.Mutex
	dynGeneral := GeneralSettings{
		SubBaseURL:         "https://sub1.example.com",
		SubPrefix:          "/s1",
		ProfileTitle:       "Title V1",
		ProfileUpdateHours: 12,
		DefaultRelayLabel:  "Relay V1",
		DefaultExitLabel:   "Exit V1",
	}
	dynPageCfg := &sub.PageConfig{Title: "Custom V1", Subtitle: "Sub V1"}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
		DefaultLabelsFunc: func() (string, string) {
			muSettings.Lock()
			defer muSettings.Unlock()
			return dynGeneral.DefaultRelayLabel, dynGeneral.DefaultExitLabel
		},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)
	require.NoError(t, syncer.ReconcileCluster(ctx))

	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice/phone")
	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice/laptop")

	// Per-subscription traffic only hits alice/phone, leaving alice/laptop untouched.
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, []metrics.TrafficDelta{
		{Username: "alice/phone", UploadBytes: 1200},
	}, now))
	gotPhone, err := st.GetSubscriptionByID(ctx, subPhone.ID)
	require.NoError(t, err)
	gotLaptop, err := st.GetSubscriptionByID(ctx, subLaptop.ID)
	require.NoError(t, err)
	assert.Equal(t, "limited", gotPhone.Status)
	assert.Equal(t, "active", gotLaptop.Status)
	assert.NotContains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice/phone")
	assert.Contains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice/laptop")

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
	assert.Contains(t, prof1.Endpoints[0].Label, "Exit V1")

	// Mutate live settings without recreating SubProvider.
	muSettings.Lock()
	dynGeneral = GeneralSettings{
		SubBaseURL:         "https://sub2.example.com",
		SubPrefix:          "/s2",
		ProfileTitle:       "Title V2",
		ProfileUpdateHours: 24,
		DefaultRelayLabel:  "Relay V2",
		DefaultExitLabel:   "Exit V2",
	}
	dynPageCfg = &sub.PageConfig{Title: "Custom V2"}
	muSettings.Unlock()

	prof2, err := subProv.GetProfileByToken(ctx, subLaptop.SubToken)
	require.NoError(t, err)
	assert.Equal(t, "https://sub2.example.com/s2/"+subLaptop.SubToken, prof2.SubscriptionURL)
	assert.Equal(t, "Title V2", prof2.ProfileTitle)
	assert.Equal(t, 24, prof2.UpdateIntervalHours)
	assert.Equal(t, "Custom V2", prof2.PageConfig.Title)
	assert.Contains(t, prof2.Endpoints[0].Label, "Exit V2")

	// Disabling parent User fails closed: removes alice/laptop from Xray AND forces sub.StatusDisabled in SubProvider!
	owner.Status = "disabled"
	require.NoError(t, st.UpdateUser(ctx, owner))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.NotContains(t, exitAgent.syncer.Snapshot()["direct-v4"], "alice/laptop")

	profDisabled, err := subProv.GetProfileByToken(ctx, subLaptop.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusDisabled, profDisabled.Status)
	assert.Empty(t, profDisabled.Endpoints)

	// Empty dynamic SubPrefix preserves static fallback prefix instead of emitting prefix-less URLs.
	subProvFallback, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub-static.example.com",
		SubPrefix:  "/sub",
		Clock:      clock,
		GeneralSettingsFunc: func() GeneralSettings {
			return GeneralSettings{
				SubBaseURL: "https://sub-dyn.example.com",
				SubPrefix:  "",
			}
		},
	})
	require.NoError(t, err)
	profFallback, err := subProvFallback.GetProfileByToken(ctx, subPhone.SubToken)
	require.NoError(t, err)
	assert.Equal(t, "https://sub-dyn.example.com/sub/"+subPhone.SubToken, profFallback.SubscriptionURL)
}

func TestIsLiveClientInboundTag(t *testing.T) {
	for _, liveTag := range []string{
		"client-v4",
		"client-v6",
		"client-p4443-v4",
		"client-p4443-v6",
		"CLIENT-P2053-V4",
		"slot-0-v4",
		"direct-v4",
		"direct-v6",
	} {
		assert.Truef(t, isLiveClientInboundTag(liveTag), "expected %q to be live client inbound tag", liveTag)
	}

	for _, protectedOrOther := range []string{
		"transit-v4",
		"transit-v6",
		"transit-wg",
		"transit-c1-h1",
		"api",
		"other",
		"",
	} {
		assert.Falsef(t, isLiveClientInboundTag(protectedOrOther), "expected %q NOT to be live client inbound tag", protectedOrOther)
	}
}
