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
	"math"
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
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func testSubToken(t *testing.T) string {
	t.Helper()
	tok, err := crypto.RandomToken(16)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	return tok
}

func testRealityKeyPair(t *testing.T) (privB64, pubB64, shortID string) {
	t.Helper()
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate x25519 key: %v", err)
	}
	var sid [4]byte
	if _, err := rand.Read(sid[:]); err != nil {
		t.Fatalf("rand shortID: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.Bytes()),
		base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		hex.EncodeToString(sid[:])
}

func testCryptoBox(t *testing.T) *crypto.Box {
	t.Helper()
	key := make([]byte, crypto.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	box, err := crypto.NewBox(key)
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}
	return box
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "data", "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open(%q): %v", dbPath, err)
	}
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
	defer conn.Close()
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
	defer target.Close()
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
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	netDir := filepath.Join(dir, "net")
	if err := os.MkdirAll(netDir, 0o700); err != nil {
		t.Fatalf("mkdir net: %v", err)
	}
	netDev := "h1\nh2\neth0: 8192 20 0 0 0 0 0 0 16384 20 0 0 0 0 0 0\n"
	if err := os.WriteFile(filepath.Join(netDir, "dev"), []byte(netDev), 0o600); err != nil {
		t.Fatalf("write net/dev: %v", err)
	}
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
	if err != nil {
		t.Fatalf("IssueNodeCert(%s): %v", nodeName, err)
	}
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	if err != nil {
		t.Fatalf("ServerTLSConfig(%s): %v", nodeName, err)
	}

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
	if err != nil {
		t.Fatalf("NewXrayManager(%s): %v", nodeName, err)
	}

	mockGRPC := &mockAgentGRPC{}
	userSyncer, err := agent.NewUserSyncer(mockGRPC)
	if err != nil {
		t.Fatalf("NewUserSyncer(%s): %v", nodeName, err)
	}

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
		if err != nil {
			t.Fatalf("NewProber(%s): %v", nodeName, err)
		}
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
	if err != nil {
		t.Fatalf("agent.NewServer(%s): %v", nodeName, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen(%s): %v", nodeName, err)
	}
	srvCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		if serr := <-done; serr != nil {
			t.Errorf("agent server %s exited with error: %v", nodeName, serr)
		}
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
		if err != nil {
			t.Fatalf("normalizeAgentAddr(%q) failed: %v", input, err)
		}
		if base != want[0] || sni != want[1] {
			t.Fatalf("normalizeAgentAddr(%q) = (%q, %q), want (%q, %q)", input, base, sni, want[0], want[1])
		}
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
		if _, _, err := normalizeAgentAddr(input); err == nil {
			t.Fatalf("normalizeAgentAddr(%q) succeeded, expected error", input)
		}
	}

	// Verify NewMTLSClientFactoryFromFiles enforces PKI key permissions and symlinks.
	dir := filepath.Join(t.TempDir(), "pki")
	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}
	caCertPath := filepath.Join(dir, "ca.crt")
	caKeyPath := filepath.Join(dir, "ca.key")
	cliCertPath := filepath.Join(dir, "waygated.crt")
	cliKeyPath := filepath.Join(dir, "waygated.key")
	if err := pki.SaveCA(caCertPath, caKeyPath, ca); err != nil {
		t.Fatalf("SaveCA: %v", err)
	}
	if err := pki.SaveCertKey(cliCertPath, cliKeyPath, cliCert); err != nil {
		t.Fatalf("SaveCertKey: %v", err)
	}

	factory, err := NewMTLSClientFactoryFromFiles(caCertPath, cliCertPath, cliKeyPath, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactoryFromFiles: %v", err)
	}
	defer factory.Close()

	// Loose permissions on client key rejected.
	if err := os.Chmod(cliKeyPath, 0o644); err != nil {
		t.Fatalf("chmod 0644: %v", err)
	}
	if _, err := NewMTLSClientFactoryFromFiles(caCertPath, cliCertPath, cliKeyPath, 5*time.Second); !errors.Is(err, pki.ErrInsecurePermissions) {
		t.Fatalf("expected pki.ErrInsecurePermissions, got %v", err)
	}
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
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	clientCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	probeTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	if err != nil {
		t.Fatalf("encrypt exit privkey: %v", err)
	}
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, err := box.EncryptString(relayPriv)
	if err != nil {
		t.Fatalf("encrypt relay privkey: %v", err)
	}
	disabledPriv, disabledPub, disabledSID := testRealityKeyPair(t)
	disabledPrivEnc, err := box.EncryptString(disabledPriv)
	if err != nil {
		t.Fatalf("encrypt disabled privkey: %v", err)
	}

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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode exit-1: %v", err)
	}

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
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode relay-1: %v", err)
	}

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
	if err := st.CreateNode(ctx, disabledNode); err != nil {
		t.Fatalf("CreateNode relay-disabled: %v", err)
	}

	// Seed encrypted active upstream for slot 1 (using RFC 5737 public IP).
	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@203.0.113.55:1080#TestUpstream", upstream.ValidateOptions{})
	if err != nil {
		t.Fatalf("ParseAndValidate upstream: %v", err)
	}
	upEnc, err := box.EncryptString(parsedUp.NormalizedConfig)
	if err != nil {
		t.Fatalf("encrypt upstream config: %v", err)
	}
	upRecord := &store.Upstream{
		Slot:      1,
		Name:      "TestUpstream",
		Protocol:  parsedUp.Protocol,
		ConfigEnc: upEnc,
	}
	if err := st.CreateUpstream(ctx, upRecord); err != nil {
		t.Fatalf("CreateUpstream: %v", err)
	}

	// Seed egress slots: 0=direct, 1=upstream, 2=blackhole.
	upID := upRecord.ID
	for _, sl := range []*store.EgressSlot{
		{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"},
		{Slot: 1, Mode: "upstream", ActiveUpstreamID: &upID, TransitUUID: testUUID(t), Label: "External"},
		{Slot: 2, Mode: "blackhole", TransitUUID: testUUID(t), Label: "Blackhole"},
	} {
		if err := st.UpsertEgressSlot(ctx, sl); err != nil {
			t.Fatalf("UpsertEgressSlot(%d): %v", sl.Slot, err)
		}
	}

	// Seed users covering active, slot-1 upstream, blackhole slot, disabled, and expiring.
	createdAt := clock()
	eveExpire := createdAt.Add(2 * time.Hour)
	alice := &store.User{
		Username:             "alice",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     0,
		TrafficResetStrategy: "day",
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	}
	bob := &store.User{
		Username:             "bob",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    0,
		TrafficResetStrategy: "none",
		AssignedSlot:         1,
		AllowDirect:          false,
		CreatedAt:            createdAt,
	}
	charlie := &store.User{
		Username:             "charlie",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		AssignedSlot:         2, // blackhole slot
		AllowDirect:          false,
		CreatedAt:            createdAt,
	}
	dave := &store.User{
		Username:             "dave",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "disabled",
		TrafficResetStrategy: "day",
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	}
	eve := &store.User{
		Username:             "eve",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		ExpireAt:             &eveExpire,
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	}
	for _, u := range []*store.User{alice, bob, charlie, dave, eve} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser(%s): %v", u.Username, err)
		}
	}

	// Construct real MTLSClientFactory + ClusterSyncer.
	factory, err := NewMTLSClientFactory(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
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
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// === 1. ReconcileCluster: exit pushed strictly BEFORE relay, hashes persisted ===
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}

	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	if !slices.Equal(gotOrder, []string{"exit-1", "relay-1"}) {
		t.Fatalf("expected push order [exit-1 relay-1], got %v", gotOrder)
	}

	// Verify rendered exit config contains decrypted socks5 upstream egress-1 and transit clients.
	exitCfgRaw := exitAgent.runner.lastConfig()
	if !strings.Contains(string(exitCfgRaw), `"egress-1"`) || !strings.Contains(string(exitCfgRaw), `"203.0.113.55"`) {
		t.Fatalf("exit config missing decrypted egress-1 upstream: %s", string(exitCfgRaw))
	}
	if !strings.Contains(string(exitCfgRaw), `"transit-v4"`) || !strings.Contains(string(exitCfgRaw), `"acceptProxyProtocol":true`) {
		t.Fatalf("exit config missing transit-v4 or acceptProxyProtocol: %s", string(exitCfgRaw))
	}

	// Verify rendered relay config has slot-0-v4 (:443) and slot-1-v4 (:8445), and NO slot-2 (blackhole).
	relayCfgRaw := relayAgent.runner.lastConfig()
	if !strings.Contains(string(relayCfgRaw), `"slot-0-v4"`) || !strings.Contains(string(relayCfgRaw), `"slot-1-v4"`) {
		t.Fatalf("relay config missing slot-0-v4 or slot-1-v4")
	}
	if strings.Contains(string(relayCfgRaw), `"slot-2`) {
		t.Fatalf("relay config must not expose blackhole slot-2")
	}

	// Verify persisted SQLite node status fields.
	gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
	if err != nil {
		t.Fatalf("GetNodeByID exit: %v", err)
	}
	if gotExit.LastConfigHash != xray.ConfigHash(exitCfgRaw) || gotExit.LastXrayVersion != "25.1.1" || gotExit.LastSeenAt == nil || gotExit.LastError != "" {
		t.Fatalf("unexpected persisted exit status: %+v", gotExit)
	}
	gotRelay, err := st.GetNodeByID(ctx, relayNode.ID)
	if err != nil {
		t.Fatalf("GetNodeByID relay: %v", err)
	}
	if gotRelay.LastConfigHash != xray.ConfigHash(relayCfgRaw) || gotRelay.LastXrayVersion != "25.1.1" || gotRelay.LastSeenAt == nil || gotRelay.LastError != "" {
		t.Fatalf("unexpected persisted relay status: %+v", gotRelay)
	}

	// === 2. SyncNode: single enabled node succeeds, disabled node fails closed ===
	singleHash, err := syncer.SyncNode(ctx, relayNode.ID)
	if err != nil {
		t.Fatalf("SyncNode(relay): %v", err)
	}
	if singleHash != gotRelay.LastConfigHash {
		t.Fatalf("SyncNode hash = %q, want %q", singleHash, gotRelay.LastConfigHash)
	}
	if _, err := syncer.SyncNode(ctx, disabledNode.ID); !errors.Is(err, ErrNodeDisabled) {
		t.Fatalf("SyncNode(disabled) err = %v, want ErrNodeDisabled", err)
	}

	// === 3. SyncUsersLive: adds new user across slot-* and direct-*, NEVER touches transit-* ===
	frank := &store.User{
		Username:             "frank",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		AssignedSlot:         0,
		AllowDirect:          true,
		CreatedAt:            createdAt,
	}
	if err := st.CreateUser(ctx, frank); err != nil {
		t.Fatalf("CreateUser(frank): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive: %v", err)
	}

	exitCalls := exitAgent.grpc.snapshotCalls()
	relayCalls := relayAgent.grpc.snapshotCalls()

	addedOnDirectV4 := false
	addedOnDirectV6 := false
	for _, c := range exitCalls {
		if strings.HasPrefix(c.tag, "transit") || c.tag == "api" || strings.HasPrefix(c.email, "egress-") {
			t.Fatalf("SyncUsersLive illegally touched protected inbound/user on exit: %+v", c)
		}
		if c.op == "add" && c.email == "frank" && c.tag == "direct-v4" {
			addedOnDirectV4 = true
		}
		if c.op == "add" && c.email == "frank" && c.tag == "direct-v6" {
			addedOnDirectV6 = true
		}
	}
	if !addedOnDirectV4 || !addedOnDirectV6 {
		t.Fatalf("expected frank added on direct-v4 and direct-v6, exit calls=%+v", exitCalls)
	}

	addedOnSlot0 := false
	for _, c := range relayCalls {
		if c.op == "add" && c.email == "frank" && c.tag == "slot-0-v4" {
			addedOnSlot0 = true
		}
	}
	if !addedOnSlot0 {
		t.Fatalf("expected frank added on slot-0-v4, relay calls=%+v", relayCalls)
	}

	// === 4. RestartNode ===
	beforeRestarts := exitAgent.runner.restartCount()
	ver, err := syncer.RestartNode(ctx, exitNode.ID)
	if err != nil {
		t.Fatalf("RestartNode(exit): %v", err)
	}
	if ver != "25.1.1" || exitAgent.runner.restartCount() != beforeRestarts+1 {
		t.Fatalf("unexpected restart result: ver=%q count=%d", ver, exitAgent.runner.restartCount())
	}

	// === 5. ProbeUpstreamOnExit & ProbeOutbound (upstream.ExitProber) ===
	probeOutbound := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`)
	probeResp, err := syncer.ProbeUpstreamOnExit(ctx, probeOutbound, probeTarget.URL, 5*time.Second)
	if err != nil {
		t.Fatalf("ProbeUpstreamOnExit: %v", err)
	}
	if !probeResp.OK || probeResp.EgressIP != "198.51.100.88" || probeResp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected ProbeUpstreamResponse: %+v", probeResp)
	}
	upProbeRes, err := syncer.ProbeOutbound(ctx, probeOutbound, probeTarget.URL, 5*time.Second)
	if err != nil || !upProbeRes.OK || upProbeRes.EgressIP != "198.51.100.88" {
		t.Fatalf("unexpected ProbeOutbound result: (%+v, %v)", upProbeRes, err)
	}

	// === 6. FetchNodeSnapshot: queries /health + /metrics and filters out egress-* transit stats ===
	exitAgent.grpc.setTraffic([]proto.UserTrafficDelta{
		{Email: "alice", UplinkBytes: 600, DownlinkBytes: 500},
		{Email: "egress-0", UplinkBytes: 999999, DownlinkBytes: 999999},
	})
	targets, err := syncer.ListNodes(ctx)
	if err != nil || len(targets) != 3 {
		t.Fatalf("ListNodes = (%d, %v), want 3", len(targets), err)
	}
	snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name, Role: exitNode.Role, Enabled: true})
	if err != nil {
		t.Fatalf("FetchNodeSnapshot: %v", err)
	}
	if !snap.Reachable || !snap.XrayUp || !snap.TransitOK || !snap.IPHealthy {
		t.Fatalf("unexpected snapshot health flags: %+v", snap)
	}
	if snap.MemTotalBytes == 0 || snap.ActiveUsers != 1 || len(snap.UserTraffic) != 1 {
		t.Fatalf("unexpected snapshot telemetry/traffic: %+v", snap)
	}
	if snap.UserTraffic[0].Username != "alice" || snap.UserTraffic[0].UploadBytes != 600 || snap.UserTraffic[0].DownloadBytes != 500 {
		t.Fatalf("unexpected user traffic delta: %+v", snap.UserTraffic[0])
	}

	// === 7. ApplyTrafficAndQuotas: auto-limits alice & live-removes from agents, expires eve, resets next day ===
	if err := syncer.ApplyTrafficAndQuotas(ctx, snap.UserTraffic, clock()); err != nil {
		t.Fatalf("ApplyTrafficAndQuotas (limit alice): %v", err)
	}
	aliceAfterLimit, err := st.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatalf("GetUserByID(alice): %v", err)
	}
	if aliceAfterLimit.TrafficUsedBytes != 1100 || aliceAfterLimit.Status != "limited" {
		t.Fatalf("expected alice limited with 1100 bytes, got used=%d status=%q", aliceAfterLimit.TrafficUsedBytes, aliceAfterLimit.Status)
	}
	// Verify alice was live-removed from BOTH exit (direct-v4/v6) and relay (slot-0-v4).
	if _, stillOnExit := exitAgent.syncer.Snapshot()["direct-v4"]["alice"]; stillOnExit {
		t.Fatalf("expected limited user alice to be live-removed from exit direct-v4")
	}
	if _, stillOnRelay := relayAgent.syncer.Snapshot()["slot-0-v4"]["alice"]; stillOnRelay {
		t.Fatalf("expected limited user alice to be live-removed from relay slot-0-v4")
	}

	// Advance clock past eve's expiry -> eve auto-marked expired & live-removed.
	setClock(eveExpire.Add(time.Minute))
	if err := syncer.ApplyTrafficAndQuotas(ctx, nil, clock()); err != nil {
		t.Fatalf("ApplyTrafficAndQuotas (expire eve): %v", err)
	}
	eveExpired, err := st.GetUserByID(ctx, eve.ID)
	if err != nil {
		t.Fatalf("GetUserByID(eve): %v", err)
	}
	if eveExpired.Status != "expired" {
		t.Fatalf("expected eve expired, got %q", eveExpired.Status)
	}
	if _, stillOnRelay := relayAgent.syncer.Snapshot()["slot-0-v4"]["eve"]; stillOnRelay {
		t.Fatalf("expected expired user eve to be live-removed from relay slot-0-v4")
	}

	// Advance clock to next UTC day -> alice's daily quota resets to 0 & restores active status + live-re-added!
	// Manually disabled dave and expired eve MUST remain disabled/expired.
	nextDay := time.Date(2026, 11, 26, 0, 5, 0, 0, time.UTC)
	setClock(nextDay)
	if err := syncer.ApplyTrafficAndQuotas(ctx, nil, nextDay); err != nil {
		t.Fatalf("ApplyTrafficAndQuotas (daily reset): %v", err)
	}
	aliceReset, err := st.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatalf("GetUserByID(alice after reset): %v", err)
	}
	if aliceReset.TrafficUsedBytes != 0 || aliceReset.Status != "active" || aliceReset.LastResetAt == nil {
		t.Fatalf("expected alice reset & restored active, got used=%d status=%q resetAt=%v",
			aliceReset.TrafficUsedBytes, aliceReset.Status, aliceReset.LastResetAt)
	}
	if _, backOnExit := exitAgent.syncer.Snapshot()["direct-v4"]["alice"]; !backOnExit {
		t.Fatalf("expected reset user alice to be live-re-added to exit direct-v4")
	}
	if _, backOnRelay := relayAgent.syncer.Snapshot()["slot-0-v4"]["alice"]; !backOnRelay {
		t.Fatalf("expected reset user alice to be live-re-added to relay slot-0-v4")
	}
	daveAfterReset, _ := st.GetUserByID(ctx, dave.ID)
	if daveAfterReset.Status != "disabled" {
		t.Fatalf("manually disabled user must stay disabled after reset, got %q", daveAfterReset.Status)
	}
	eveAfterReset, _ := st.GetUserByID(ctx, eve.ID)
	if eveAfterReset.Status != "expired" {
		t.Fatalf("expired user must stay expired after reset, got %q", eveAfterReset.Status)
	}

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
	if err != nil {
		t.Fatalf("NewSubProvider: %v", err)
	}

	// Active alice (slot 0 + direct): gets relay-1 (slot 0 :443) + exit-1 (IPv4 & IPv6 on public :443), excludes relay-disabled.
	aliceProf, err := subProv.GetProfileByToken(ctx, alice.SubToken)
	if err != nil {
		t.Fatalf("GetProfileByToken(alice): %v", err)
	}
	if aliceProf.Status != sub.StatusActive {
		t.Fatalf("alice status = %q, want active", aliceProf.Status)
	}
	wantURL := "https://sub.example.com/sub-secret/" + alice.SubToken
	if aliceProf.SubscriptionURL != wantURL {
		t.Fatalf("SubscriptionURL = %q, want %q", aliceProf.SubscriptionURL, wantURL)
	}
	if len(aliceProf.Endpoints) != 3 {
		t.Fatalf("expected 3 endpoints for alice (relay v4 + exit v4 + exit v6), got %d: %+v", len(aliceProf.Endpoints), aliceProf.Endpoints)
	}
	for _, ep := range aliceProf.Endpoints {
		if ep.Host == "192.0.2.99" {
			t.Fatalf("disabled node leaked into subscription endpoints")
		}
		if ep.Role == "exit" && ep.Port != 443 {
			t.Fatalf("exit_sni_mux endpoint must advertise public port 443, got %d", ep.Port)
		}
	}

	// Active bob (slot 1 upstream, allow_direct=false): gets only relay-1 on port 8445.
	bobProf, err := subProv.GetProfileByToken(ctx, bob.SubToken)
	if err != nil {
		t.Fatalf("GetProfileByToken(bob): %v", err)
	}
	if len(bobProf.Endpoints) != 1 || bobProf.Endpoints[0].Port != 8445 || bobProf.Endpoints[0].Slot != 1 {
		t.Fatalf("unexpected bob endpoints: %+v", bobProf.Endpoints)
	}

	// Active charlie (slot 2 blackhole, allow_direct=false): MUST have 0 endpoints!
	charlieProf, err := subProv.GetProfileByToken(ctx, charlie.SubToken)
	if err != nil {
		t.Fatalf("GetProfileByToken(charlie): %v", err)
	}
	if len(charlieProf.Endpoints) != 0 {
		t.Fatalf("blackhole slot user must receive 0 endpoints, got %+v", charlieProf.Endpoints)
	}

	// Disabled dave and expired eve: mapped statuses and 0 endpoints!
	daveProf, err := subProv.GetProfileByToken(ctx, dave.SubToken)
	if err != nil || daveProf.Status != sub.StatusDisabled || len(daveProf.Endpoints) != 0 {
		t.Fatalf("unexpected dave profile: (%+v, %v)", daveProf, err)
	}
	eveProf, err := subProv.GetProfileByToken(ctx, eve.SubToken)
	if err != nil || eveProf.Status != sub.StatusExpired || len(eveProf.Endpoints) != 0 {
		t.Fatalf("unexpected eve profile: (%+v, %v)", eveProf, err)
	}

	// Unknown token returns sub.ErrNotFound.
	if _, err := subProv.GetProfileByToken(ctx, testSubToken(t)); !errors.Is(err, sub.ErrNotFound) {
		t.Fatalf("unknown token err = %v, want sub.ErrNotFound", err)
	}

	// Wire SubProvider directly into internal/sub.NewHandler and serve a VLESS subscription.
	subHandler, err := sub.NewHandler("sub-secret", subProv, sub.WithClock(clock), sub.WithBaseURL("https://sub.example.com"))
	if err != nil {
		t.Fatalf("sub.NewHandler: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sub-secret/"+alice.SubToken+"?format=vless", nil)
	subHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("subHandler GET active vless status = %d, want 200", rec.Code)
	}
	decodedSub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rec.Body.String()))
	if err != nil {
		t.Fatalf("decode base64 VLESS subscription: %v", err)
	}
	if !strings.Contains(string(decodedSub), "192.0.2.10:443") || !strings.Contains(string(decodedSub), "198.51.100.10:443") {
		t.Fatalf("decoded VLESS subscription missing expected endpoints: %s", string(decodedSub))
	}

	// Inactive user via subHandler receives 403 for non-HTML format.
	recDisabled := httptest.NewRecorder()
	reqDisabled := httptest.NewRequest(http.MethodGet, "/sub-secret/"+dave.SubToken+"?format=vless", nil)
	subHandler.ServeHTTP(recDisabled, reqDisabled)
	if recDisabled.Code != http.StatusForbidden {
		t.Fatalf("subHandler GET disabled status = %d, want 403", recDisabled.Code)
	}
}

func TestReconcileClusterFailClosedOnExitFailure(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 25, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", &orderMu, &applyOrder, "", clock)

	// Force exit agent's xray -test to reject config!
	exitAgent.runner.mu.Lock()
	exitAgent.runner.testErr = errors.New("simulated xray config test failure")
	exitAgent.runner.mu.Unlock()

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, _ := box.EncryptString(exitPriv)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, _ := box.EncryptString(relayPriv)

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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode exit: %v", err)
	}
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
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode relay: %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}); err != nil {
		t.Fatalf("UpsertEgressSlot: %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	err = syncer.ReconcileCluster(ctx)
	if !errors.Is(err, ErrConfigApplyFailed) {
		t.Fatalf("expected ErrConfigApplyFailed, got %v", err)
	}

	// Relay MUST NOT have been pushed when exit failed!
	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	if !slices.Equal(gotOrder, []string{"exit-1"}) {
		t.Fatalf("expected only exit-1 attempted before aborting, got %v", gotOrder)
	}

	gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
	if err != nil {
		t.Fatalf("GetNodeByID(exit): %v", err)
	}
	if gotExit.LastError == "" {
		t.Fatalf("expected exit last_error to be recorded in SQLite")
	}
}

func TestQuotaResetStrategiesWeekMonthAndNone(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	// No enabled nodes -> SyncUsersLive is a clean no-op when status changes.
	ca, _ := pki.InitCA()
	cliCert, _ := pki.IssueClientCert(ca)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// Wednesday 2026-11-25 12:00 UTC.
	base := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	uWeek := &store.User{
		Username:             "weekly-user",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    500,
		TrafficUsedBytes:     600,
		TrafficResetStrategy: "week",
		LastResetAt:          &base,
		CreatedAt:            base,
	}
	uMonth := &store.User{
		Username:             "monthly-user",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    500,
		TrafficUsedBytes:     600,
		TrafficResetStrategy: "month",
		LastResetAt:          &base,
		CreatedAt:            base,
	}
	uNone := &store.User{
		Username:             "none-user",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    500,
		TrafficUsedBytes:     600,
		TrafficResetStrategy: "none",
		LastResetAt:          &base,
		CreatedAt:            base,
	}
	for _, u := range []*store.User{uWeek, uMonth, uNone} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser(%s): %v", u.Username, err)
		}
	}

	// Sunday 2026-11-29 23:00 UTC: still same ISO week and same month -> none should reset.
	sameWeek := time.Date(2026, 11, 29, 23, 0, 0, 0, time.UTC)
	if err := syncer.ApplyTrafficAndQuotas(ctx, nil, sameWeek); err != nil {
		t.Fatalf("ApplyTrafficAndQuotas sameWeek: %v", err)
	}
	for _, id := range []int64{uWeek.ID, uMonth.ID, uNone.ID} {
		u, _ := st.GetUserByID(ctx, id)
		if u.Status != "limited" || u.TrafficUsedBytes != 600 {
			t.Fatalf("user %s should not reset before boundary: %+v", u.Username, u)
		}
	}

	// Monday 2026-11-30 00:01 UTC: new ISO week, still November -> only weekly-user resets!
	nextMonday := time.Date(2026, 11, 30, 0, 1, 0, 0, time.UTC)
	if err := syncer.ApplyTrafficAndQuotas(ctx, nil, nextMonday); err != nil {
		t.Fatalf("ApplyTrafficAndQuotas nextMonday: %v", err)
	}
	gotWeek, _ := st.GetUserByID(ctx, uWeek.ID)
	gotMonth, _ := st.GetUserByID(ctx, uMonth.ID)
	gotNone, _ := st.GetUserByID(ctx, uNone.ID)
	if gotWeek.Status != "active" || gotWeek.TrafficUsedBytes != 0 {
		t.Fatalf("weekly-user should reset on Monday UTC: %+v", gotWeek)
	}
	if gotMonth.Status != "limited" || gotMonth.TrafficUsedBytes != 600 {
		t.Fatalf("monthly-user should not reset in November: %+v", gotMonth)
	}
	if gotNone.Status != "limited" || gotNone.TrafficUsedBytes != 600 {
		t.Fatalf("none-user should never reset: %+v", gotNone)
	}

	// Tuesday 2026-12-01 00:01 UTC: new month -> monthly-user resets, none-user stays limited!
	nextMonth := time.Date(2026, 12, 1, 0, 1, 0, 0, time.UTC)
	if err := syncer.ApplyTrafficAndQuotas(ctx, nil, nextMonth); err != nil {
		t.Fatalf("ApplyTrafficAndQuotas nextMonth: %v", err)
	}
	gotMonth, _ = st.GetUserByID(ctx, uMonth.ID)
	gotNone, _ = st.GetUserByID(ctx, uNone.ID)
	if gotMonth.Status != "active" || gotMonth.TrafficUsedBytes != 0 {
		t.Fatalf("monthly-user should reset on 1st of month UTC: %+v", gotMonth)
	}
	if gotNone.Status != "limited" || gotNone.TrafficUsedBytes != 600 {
		t.Fatalf("none-user must never reset: %+v", gotNone)
	}

	// Negative/unknown deltas and ApplyTrafficDeltas adapter behave safely.
	if err := syncer.ApplyTrafficDeltas(ctx, 1, nextMonth.Unix(), []metrics.TrafficDelta{
		{Username: "nonexistent-user", UploadBytes: 500, DownloadBytes: 500},
		{Username: "egress-0", UploadBytes: 9999, DownloadBytes: 9999},
		{Username: "weekly-user", UploadBytes: -100, DownloadBytes: 250},
	}); err != nil {
		t.Fatalf("ApplyTrafficDeltas: %v", err)
	}
	gotWeekAfter, _ := st.GetUserByID(ctx, uWeek.ID)
	if gotWeekAfter.TrafficUsedBytes != 250 || gotWeekAfter.Status != "active" {
		t.Fatalf("expected weekly-user traffic=250 active, got %+v", gotWeekAfter)
	}
}

func TestFailClosedSecretErrorsAndSubProviderStatuses(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, _ := pki.InitCA()
	cliCert, _ := pki.IssueClientCert(ca)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// ProbeUpstreamOnExit with no enabled exit nodes returns ErrNoEnabledExitNode.
	if _, err := syncer.ProbeUpstreamOnExit(ctx, json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`), "", 5*time.Second); !errors.Is(err, ErrNoEnabledExitNode) {
		t.Fatalf("expected ErrNoEnabledExitNode, got %v", err)
	}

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
	if err := st.CreateNode(ctx, badNode); err != nil {
		t.Fatalf("CreateNode bad: %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}); err != nil {
		t.Fatalf("UpsertEgressSlot: %v", err)
	}
	err = syncer.ReconcileCluster(ctx)
	if err == nil {
		t.Fatalf("expected ReconcileCluster to fail on corrupted private key")
	}
	if strings.Contains(err.Error(), badCiphertext) {
		t.Fatalf("error leaked encrypted ciphertext: %v", err)
	}

	// SubProvider fail-closed checks: over-limit active user -> limited (0 endpoints), past-expire active user -> expired (0 endpoints).
	now := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	uOverLimit := &store.User{
		Username:          "overlimit",
		VLESSUUID:         testUUID(t),
		SubToken:          testSubToken(t),
		Status:            "active",
		TrafficLimitBytes: 100,
		TrafficUsedBytes:  100,
		AllowDirect:       true,
	}
	uPastExpire := &store.User{
		Username:    "pastexpire",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		ExpireAt:    &past,
		AllowDirect: true,
	}
	if err := st.CreateUser(ctx, uOverLimit); err != nil {
		t.Fatalf("CreateUser overlimit: %v", err)
	}
	if err := st.CreateUser(ctx, uPastExpire); err != nil {
		t.Fatalf("CreateUser pastexpire: %v", err)
	}

	subProv, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "s-prefix",
		Clock:      func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewSubProvider: %v", err)
	}
	pLim, err := subProv.GetProfileByToken(ctx, uOverLimit.SubToken)
	if err != nil || pLim.Status != sub.StatusLimited || len(pLim.Endpoints) != 0 {
		t.Fatalf("expected limited profile with 0 endpoints, got (%+v, %v)", pLim, err)
	}
	pExp, err := subProv.GetProfileByToken(ctx, uPastExpire.SubToken)
	if err != nil || pExp.Status != sub.StatusExpired || len(pExp.Endpoints) != 0 {
		t.Fatalf("expected expired profile with 0 endpoints, got (%+v, %v)", pExp, err)
	}

	// SubProvider rejects invalid prefix containing "api" or malformed base URL.
	if _, err := NewSubProvider(SubProviderConfig{Store: st, SubPrefix: "foo/api"}); err == nil {
		t.Fatalf("expected error for prefix containing api")
	}
	if _, err := NewSubProvider(SubProviderConfig{Store: st, SubBaseURL: "https://sub.example.com/extra"}); err == nil {
		t.Fatalf("expected error for SubBaseURL with path")
	}
}

func TestEvaluateIPHealthyIgnoresRetiredIPsAfterRotation(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, _ := pki.InitCA()
	cliCert, _ := pki.IssueClientCert(ca)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, _ := box.EncryptString(priv)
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
	if err := st.CreateNode(ctx, node); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	t0 := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	// Active IPv4 fails check -> node is unhealthy.
	if err := st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID:    node.ID,
		IP:        "192.0.2.10",
		Family:    "ipv4",
		Port:      443,
		OK:        false,
		Detail:    "tcp timeout",
		CheckedAt: t0,
	}); err != nil {
		t.Fatalf("InsertIPCheck old v4: %v", err)
	}
	if syncer.evaluateIPHealthy(ctx, node) {
		t.Fatal("expected evaluateIPHealthy=false while active IPv4 check is failed")
	}

	// Rotate node to new active IPv4 (192.0.2.20); retired 192.0.2.10 keeps its old ok=false row!
	node.PublicIPv4 = "192.0.2.20"
	if err := st.UpdateNode(ctx, node); err != nil {
		t.Fatalf("UpdateNode rotate v4: %v", err)
	}
	// Even before a check runs for 192.0.2.20, retired bad IP must not hold ip_unhealthy forever.
	if !syncer.evaluateIPHealthy(ctx, node) {
		t.Fatal("retired IPv4 failed check should not keep evaluateIPHealthy=false after rotation")
	}
	// Record passing check for new active IPv4 and expanded IPv6 form.
	if err := st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID:    node.ID,
		IP:        "192.0.2.20",
		Family:    "ipv4",
		Port:      443,
		OK:        true,
		CheckedAt: t0.Add(time.Minute),
	}); err != nil {
		t.Fatalf("InsertIPCheck new v4: %v", err)
	}
	if !syncer.evaluateIPHealthy(ctx, node) {
		t.Fatal("expected evaluateIPHealthy=true when active IPv4 is healthy and only retired IP failed")
	}

	// Active IPv6 fails check (stored in non-compressed canonical equivalent) -> must return false.
	if err := st.InsertIPCheck(ctx, &store.IPCheck{
		NodeID:    node.ID,
		IP:        "2001:0db8::0010",
		Family:    "ipv6",
		Port:      443,
		OK:        false,
		Detail:    "ipv6 unreachable",
		CheckedAt: t0.Add(2 * time.Minute),
	}); err != nil {
		t.Fatalf("InsertIPCheck active v6 fail: %v", err)
	}
	if syncer.evaluateIPHealthy(ctx, node) {
		t.Fatal("expected evaluateIPHealthy=false when active IPv6 check fails")
	}

	// Clearing node's PublicIPv6 retires the old IPv6 -> node becomes healthy again.
	node.PublicIPv6 = ""
	if err := st.UpdateNode(ctx, node); err != nil {
		t.Fatalf("UpdateNode clear v6: %v", err)
	}
	if !syncer.evaluateIPHealthy(ctx, node) {
		t.Fatal("retired IPv6 failed check should not keep evaluateIPHealthy=false after clearing PublicIPv6")
	}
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

	ca, _ := pki.InitCA()
	cliCert, _ := pki.IssueClientCert(ca)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}

	day1 := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 11, 26, 0, 5, 0, 0, time.UTC)
	expireAt := day1.Add(6 * time.Hour)

	limitedUser := &store.User{
		Username:             "limited-idle",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     1200,
		TrafficResetStrategy: "day",
		LastResetAt:          &day1,
		CreatedAt:            day1,
	}
	idleExpiringUser := &store.User{
		Username:             "expiring-idle",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficResetStrategy: "none",
		ExpireAt:             &expireAt,
		CreatedAt:            day1,
	}
	for _, u := range []*store.User{limitedUser, idleExpiringUser} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser(%s): %v", u.Username, err)
		}
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return day2 },
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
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
	if err != nil {
		t.Fatalf("metrics.NewCollector: %v", err)
	}

	if _, err := collector.CollectOnce(ctx); err != nil {
		t.Fatalf("CollectOnce: %v", err)
	}

	gotLimited, err := st.GetUserByID(ctx, limitedUser.ID)
	if err != nil {
		t.Fatalf("GetUserByID(limited-idle): %v", err)
	}
	if gotLimited.Status != "active" || gotLimited.TrafficUsedBytes != 0 {
		t.Fatalf("limited user must auto-reset to active with 0 bytes even on 0-traffic poll, got %+v", gotLimited)
	}

	gotExpired, err := st.GetUserByID(ctx, idleExpiringUser.ID)
	if err != nil {
		t.Fatalf("GetUserByID(expiring-idle): %v", err)
	}
	if gotExpired.Status != "expired" {
		t.Fatalf("idle user past expire_at must transition to expired even on 0-traffic poll, got %+v", gotExpired)
	}
}

func TestRestartNodeSerializesAndResyncsLiveUsers(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, _ := box.EncryptString(exitPriv)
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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode exit-1: %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}); err != nil {
		t.Fatalf("UpsertEgressSlot: %v", err)
	}

	alice := &store.User{
		Username:    "alice",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	bob := &store.User{
		Username:    "bob",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	for _, u := range []*store.User{alice, bob} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser(%s): %v", u.Username, err)
		}
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// Initial ReconcileCluster writes {alice, bob} to disk config.json.
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}

	// Live-only user mutations: add charlie and disable bob (config.json on disk stays stale!).
	charlie := &store.User{
		Username:    "charlie",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, charlie); err != nil {
		t.Fatalf("CreateUser(charlie): %v", err)
	}
	bob.Status = "disabled"
	if err := st.UpdateUser(ctx, bob); err != nil {
		t.Fatalf("UpdateUser(bob): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive: %v", err)
	}

	// RestartNode must serialize under syncMu, restart Xray ONCE, and immediately re-sync live users
	// so charlie is preserved and disabled bob is NOT resurrected from stale config.json!
	restartsBefore := exitAgent.runner.restartCount()
	ver, err := syncer.RestartNode(ctx, exitNode.ID)
	if err != nil {
		t.Fatalf("RestartNode: %v", err)
	}
	if ver != "25.1.1" || exitAgent.runner.restartCount() != restartsBefore+1 {
		t.Fatalf("unexpected restart result: ver=%q count=%d (want %d)", ver, exitAgent.runner.restartCount(), restartsBefore+1)
	}
	liveDirect := exitAgent.syncer.Snapshot()["direct-v4"]
	if _, ok := liveDirect["alice"]; !ok {
		t.Fatalf("expected active alice present after RestartNode, got %+v", liveDirect)
	}
	if _, ok := liveDirect["charlie"]; !ok {
		t.Fatalf("expected newly added active charlie preserved after RestartNode, got %+v", liveDirect)
	}
	if _, resurrected := liveDirect["bob"]; resurrected {
		t.Fatalf("disabled user bob must NOT be resurrected after RestartNode, got %+v", liveDirect)
	}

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
		if err != nil {
			t.Fatalf("concurrent sync operation failed: %v", err)
		}
	}
}

func TestReconcileDriftDetectsConfigHashAndRuntimeDrift(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 11, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, _ := box.EncryptString(exitPriv)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, _ := box.EncryptString(relayPriv)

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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode exit: %v", err)
	}
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode relay: %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}); err != nil {
		t.Fatalf("UpsertEgressSlot: %v", err)
	}

	alice := &store.User{
		Username:    "alice",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, alice); err != nil {
		t.Fatalf("CreateUser(alice): %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// Initial ReconcileCluster converges both nodes.
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}
	exitRestarts := exitAgent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	// 1. Steady-state ReconcileDrift: matching config_hash & running Xray must NOT restart Xray.
	// Simulate in-memory live user drift while config_hash matches -> must heal live users without restart!
	exitAgent.syncer.ResetFromConfig(nil)
	if err := syncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("ReconcileDrift (steady): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("steady-state ReconcileDrift must not restart Xray: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts, relayAgent.runner.restartCount(), relayRestarts)
	}
	if _, ok := exitAgent.syncer.Snapshot()["direct-v4"]["alice"]; !ok {
		t.Fatalf("expected steady-state ReconcileDrift to heal live user drift for alice")
	}

	// 2. Config hash drift (new user added in DB): must push updated config to exit BEFORE relay.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()

	bob := &store.User{
		Username:    "bob",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, bob); err != nil {
		t.Fatalf("CreateUser(bob): %v", err)
	}
	if err := syncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("ReconcileDrift (drifted): %v", err)
	}
	orderMu.Lock()
	gotOrder := append([]string(nil), applyOrder...)
	orderMu.Unlock()
	if !slices.Equal(gotOrder, []string{"exit-1", "relay-1"}) {
		t.Fatalf("expected drifted config push order [exit-1 relay-1], got %v", gotOrder)
	}
	if !strings.Contains(string(exitAgent.runner.lastConfig()), `"bob"`) || !strings.Contains(string(relayAgent.runner.lastConfig()), `"bob"`) {
		t.Fatalf("expected bob persisted in on-disk config after ReconcileDrift")
	}

	// 3. Fail-closed: if exit fails config push during drift, relay MUST NOT be pushed.
	orderMu.Lock()
	applyOrder = nil
	orderMu.Unlock()
	exitAgent.runner.mu.Lock()
	exitAgent.runner.testErr = errors.New("simulated exit config test error")
	exitAgent.runner.mu.Unlock()

	charlie := &store.User{
		Username:    "charlie",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, charlie); err != nil {
		t.Fatalf("CreateUser(charlie): %v", err)
	}
	if err := syncer.ReconcileDrift(ctx); !errors.Is(err, ErrConfigApplyFailed) {
		t.Fatalf("expected ErrConfigApplyFailed when exit drift push fails, got %v", err)
	}
	orderMu.Lock()
	gotOrder = append([]string(nil), applyOrder...)
	orderMu.Unlock()
	if !slices.Equal(gotOrder, []string{"exit-1"}) {
		t.Fatalf("expected relay skipped when exit drift push fails, got %v", gotOrder)
	}
}

func TestSyncerResolveIPsDNSValidation(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, _ := box.EncryptString(exitPriv)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, _ := box.EncryptString(relayPriv)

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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode exit: %v", err)
	}
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode relay: %v", err)
	}

	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@upstream.example.com:1080#HostUp", upstream.ValidateOptions{})
	if err != nil {
		t.Fatalf("ParseAndValidate: %v", err)
	}
	upEnc, _ := box.EncryptString(parsedUp.NormalizedConfig)
	upRec := &store.Upstream{Slot: 1, Name: "HostUp", Protocol: parsedUp.Protocol, ConfigEnc: upEnc}
	if err := st.CreateUpstream(ctx, upRec); err != nil {
		t.Fatalf("CreateUpstream: %v", err)
	}
	upID := upRec.ID
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}); err != nil {
		t.Fatalf("UpsertEgressSlot 0: %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 1, Mode: "upstream", ActiveUpstreamID: &upID, TransitUUID: testUUID(t)}); err != nil {
		t.Fatalf("UpsertEgressSlot 1: %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}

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
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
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
	if err := syncer.ReconcileCluster(ctx); err == nil {
		t.Fatal("expected ReconcileCluster to reject upstream resolving to 127.0.0.1")
	}

	// 2. Upstream hostname resolving to cluster exit IP fails closed.
	setDNS("203.0.113.70", "198.51.100.10")
	if err := syncer.ReconcileCluster(ctx); err == nil {
		t.Fatal("expected ReconcileCluster to reject upstream resolving to cluster IP")
	}

	// 3. External REALITY dest resolving to IMDS 169.254.169.254 fails closed.
	setDNS("169.254.169.254", "203.0.113.71")
	if err := syncer.ReconcileCluster(ctx); !errors.Is(err, xray.ErrInvalidExternalDest) {
		t.Fatalf("expected ErrInvalidExternalDest for IMDS decoy, got %v", err)
	}
	if _, err := syncer.SyncNode(ctx, relayNode.ID); !errors.Is(err, xray.ErrInvalidExternalDest) {
		t.Fatalf("expected SyncNode ErrInvalidExternalDest for IMDS decoy, got %v", err)
	}

	// 4. External REALITY dest resolving to cluster relay IP fails closed.
	setDNS("192.0.2.10", "203.0.113.71")
	if err := syncer.ReconcileCluster(ctx); !errors.Is(err, xray.ErrInvalidExternalDest) {
		t.Fatalf("expected ErrInvalidExternalDest for cluster-IP decoy, got %v", err)
	}

	// 5. Missing DNS entry (NXDOMAIN) fails closed.
	setDNS("", "203.0.113.71")
	if err := syncer.ReconcileCluster(ctx); !errors.Is(err, xray.ErrInvalidExternalDest) {
		t.Fatalf("expected ErrInvalidExternalDest on DNS failure, got %v", err)
	}

	// 6. Both resolving to clean RFC 5737 public IPs succeeds end-to-end!
	setDNS("203.0.113.70", "203.0.113.71")
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("expected ReconcileCluster to succeed with public resolved IPs, got %v", err)
	}
}

func TestQuotaReloadPreservesConcurrentAdminDisabled(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	ca, _ := pki.InitCA()
	cliCert, _ := pki.IssueClientCert(ca)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}

	day1 := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 11, 26, 0, 5, 0, 0, time.UTC)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return day2 },
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	alice := &store.User{
		Username:             "alice-reset-race",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     1200,
		TrafficResetStrategy: "day",
		LastResetAt:          &day1,
		CreatedAt:            day1,
	}
	bob := &store.User{
		Username:             "bob-limit-race",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     200,
		TrafficResetStrategy: "none",
		CreatedAt:            day1,
	}
	charlie := &store.User{
		Username:             "charlie-raise-limit-race",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "active",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     200,
		TrafficResetStrategy: "none",
		CreatedAt:            day1,
	}
	for _, u := range []*store.User{alice, bob, charlie} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser(%s): %v", u.Username, err)
		}
	}

	// Simulate concurrent admin edits happening right before status reload in applyTrafficAndQuotasLocked.
	syncer.beforeStatusReloadHook = func(userID int64) {
		fresh, err := st.GetUserByID(ctx, userID)
		if err != nil {
			return
		}
		switch userID {
		case alice.ID, bob.ID:
			fresh.Status = xray.UserStatusDisabled
			_ = st.UpdateUser(ctx, fresh)
		case charlie.ID:
			fresh.TrafficLimitBytes = 5000
			_ = st.UpdateUser(ctx, fresh)
		}
	}

	err = syncer.ApplyTrafficAndQuotas(ctx, []metrics.TrafficDelta{
		{Username: bob.Username, UploadBytes: 900},
		{Username: charlie.Username, UploadBytes: 900},
	}, day2)
	if err != nil {
		t.Fatalf("ApplyTrafficAndQuotas: %v", err)
	}

	gotAlice, _ := st.GetUserByID(ctx, alice.ID)
	if gotAlice.Status != xray.UserStatusDisabled {
		t.Fatalf("alice concurrent admin disabled status was overwritten to %q", gotAlice.Status)
	}
	gotBob, _ := st.GetUserByID(ctx, bob.ID)
	if gotBob.Status != xray.UserStatusDisabled {
		t.Fatalf("bob concurrent admin disabled status was overwritten to %q", gotBob.Status)
	}
	gotCharlie, _ := st.GetUserByID(ctx, charlie.ID)
	if gotCharlie.Status != xray.UserStatusActive || gotCharlie.TrafficLimitBytes != 5000 {
		t.Fatalf("charlie should stay active after concurrent limit increase, got %+v", gotCharlie)
	}
}

func TestNodeStatusTargetedUpdatesAndLiveSyncErrorRecovery(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 13, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	var orderMu sync.Mutex
	var applyOrder []string
	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", &orderMu, &applyOrder, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, _ := box.EncryptString(exitPriv)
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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}); err != nil {
		t.Fatalf("UpsertEgressSlot: %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// 1. recordNodeTransportError must ONLY touch last_error and NOT overwrite concurrent admin edits!
	staleCopy := *exitNode
	exitNode.HostLabelBase = "AdminUpdatedLabel"
	if err := st.UpdateNode(ctx, exitNode); err != nil {
		t.Fatalf("UpdateNode admin edit: %v", err)
	}
	if err := syncer.recordNodeTransportError(ctx, staleCopy, errors.New("temporary dial timeout")); err != nil {
		t.Fatalf("recordNodeTransportError: %v", err)
	}
	got, _ := st.GetNodeByID(ctx, exitNode.ID)
	if got.HostLabelBase != "AdminUpdatedLabel" || got.LastError != "temporary dial timeout" {
		t.Fatalf("expected targeted error update preserving admin label, got label=%q err=%q", got.HostLabelBase, got.LastError)
	}

	// 2. FetchNodeSnapshot must update runtime status WITHOUT touching/clobbering last_error.
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}
	// Seed a live-sync error, then verify FetchNodeSnapshot preserves it and clean SyncUsersLive clears it.
	if err := st.UpdateNodeLastError(ctx, exitNode.ID, "transient live sync failure"); err != nil {
		t.Fatalf("UpdateNodeLastError: %v", err)
	}
	if _, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name, Role: exitNode.Role, Enabled: true}); err != nil {
		t.Fatalf("FetchNodeSnapshot: %v", err)
	}
	afterSnap, _ := st.GetNodeByID(ctx, exitNode.ID)
	if afterSnap.LastError != "transient live sync failure" {
		t.Fatalf("FetchNodeSnapshot should not touch last_error, got %q", afterSnap.LastError)
	}

	// 3. Clean SyncUsersLive clears last_error on recovery while keeping runtime version/hash intact!
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive recovery: %v", err)
	}
	afterRecovery, _ := st.GetNodeByID(ctx, exitNode.ID)
	if afterRecovery.LastError != "" {
		t.Fatalf("expected clean SyncUsersLive to clear last_error, got %q", afterRecovery.LastError)
	}
	if afterRecovery.LastXrayVersion != "25.1.1" || afterRecovery.LastConfigHash == "" {
		t.Fatalf("expected runtime version/hash preserved after SyncUsersLive, got ver=%q hash=%q",
			afterRecovery.LastXrayVersion, afterRecovery.LastConfigHash)
	}
}

func TestMTLSClientFactoryParsedCertEvictResetAndReload(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "pki1")
	dir2 := filepath.Join(t.TempDir(), "pki2")

	ca1, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA 1: %v", err)
	}
	cli1, err := pki.IssueClientCert(ca1)
	if err != nil {
		t.Fatalf("IssueClientCert 1: %v", err)
	}
	if err := pki.SaveCA(filepath.Join(dir1, "ca.crt"), filepath.Join(dir1, "ca.key"), ca1); err != nil {
		t.Fatalf("SaveCA 1: %v", err)
	}
	if err := pki.SaveCertKey(filepath.Join(dir1, "waygated.crt"), filepath.Join(dir1, "waygated.key"), cli1); err != nil {
		t.Fatalf("SaveCertKey 1: %v", err)
	}

	ca2, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA 2: %v", err)
	}
	cli2, err := pki.IssueClientCert(ca2)
	if err != nil {
		t.Fatalf("IssueClientCert 2: %v", err)
	}
	if err := pki.SaveCA(filepath.Join(dir2, "ca.crt"), filepath.Join(dir2, "ca.key"), ca2); err != nil {
		t.Fatalf("SaveCA 2: %v", err)
	}
	if err := pki.SaveCertKey(filepath.Join(dir2, "waygated.crt"), filepath.Join(dir2, "waygated.key"), cli2); err != nil {
		t.Fatalf("SaveCertKey 2: %v", err)
	}

	clock := func() time.Time { return time.Date(2026, 11, 26, 14, 0, 0, 0, time.UTC) }
	agent1 := startRealMTLSAgent(t, ca1, "exit-ca1", "exit", nil, nil, "", clock)
	agent2 := startRealMTLSAgent(t, ca2, "exit-ca2", "exit", nil, nil, "", clock)

	factory, err := NewMTLSClientFactoryFromFiles(
		filepath.Join(dir1, "ca.crt"),
		filepath.Join(dir1, "waygated.crt"),
		filepath.Join(dir1, "waygated.key"),
		5*time.Second,
	)
	if err != nil {
		t.Fatalf("NewMTLSClientFactoryFromFiles: %v", err)
	}
	defer factory.Close()

	node1 := store.Node{Name: "exit-ca1", AgentAddr: agent1.addr}
	node2 := store.Node{Name: "exit-ca2", AgentAddr: agent2.addr}

	// Client caching + Evict + Reset.
	c1a, err := factory.ClientForNode(node1)
	if err != nil {
		t.Fatalf("ClientForNode 1a: %v", err)
	}
	c1b, err := factory.ClientForNode(node1)
	if err != nil {
		t.Fatalf("ClientForNode 1b: %v", err)
	}
	if c1a != c1b {
		t.Fatal("expected ClientForNode to reuse cached client")
	}
	if _, err := c1a.Health(context.Background()); err != nil {
		t.Fatalf("agent1 Health with CA1 failed: %v", err)
	}

	factory.Evict(agent1.addr)
	c1c, err := factory.ClientForNode(node1)
	if err != nil {
		t.Fatalf("ClientForNode 1c after Evict: %v", err)
	}
	if c1c == c1a {
		t.Fatal("expected Evict to remove cached client")
	}

	factory.Reset()
	c1d, err := factory.ClientForNode(node1)
	if err != nil {
		t.Fatalf("ClientForNode 1d after Reset: %v", err)
	}
	if c1d == c1c {
		t.Fatal("expected Reset to clear cached clients")
	}

	// Invalid Reload fails closed without clobbering working credentials.
	if err := factory.Reload([]byte("bad"), []byte("bad"), []byte("bad")); err == nil {
		t.Fatal("expected Reload with invalid PEM to fail")
	}
	if _, err := c1d.Health(context.Background()); err != nil {
		t.Fatalf("existing credentials must stay intact after failed Reload: %v", err)
	}

	// Valid ReloadFromFiles rotates to CA2, evicting cached CA1 clients.
	if err := factory.ReloadFromFiles(
		filepath.Join(dir2, "ca.crt"),
		filepath.Join(dir2, "waygated.crt"),
		filepath.Join(dir2, "waygated.key"),
	); err != nil {
		t.Fatalf("ReloadFromFiles(CA2): %v", err)
	}

	c2, err := factory.ClientForNode(node2)
	if err != nil {
		t.Fatalf("ClientForNode(node2) after reload: %v", err)
	}
	if _, err := c2.Health(context.Background()); err != nil {
		t.Fatalf("agent2 Health after ReloadFromFiles(CA2) failed: %v", err)
	}
	// Old CA1 agent should now fail mTLS verification after rotation to CA2.
	c1After, err := factory.ClientForNode(node1)
	if err != nil {
		t.Fatalf("ClientForNode(node1) after reload: %v", err)
	}
	if _, err := c1After.Health(context.Background()); err == nil {
		t.Fatal("expected agent1 Health to fail after factory rotated to CA2")
	}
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
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	exitAgent := startRealMTLSAgent(t, ca, "exit-crashed", "exit", nil, nil, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, _ := box.EncryptString(exitPriv)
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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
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
	if err != nil {
		t.Fatalf("FetchNodeSnapshot with stopped Xray failed: %v", err)
	}
	if !snap.Reachable {
		t.Fatalf("expected Reachable=true when agent is up and only Xray is stopped, got %+v", snap)
	}
	if snap.XrayUp {
		t.Fatalf("expected XrayUp=false when Xray is stopped, got %+v", snap)
	}
	if snap.TransitOK {
		t.Fatalf("expected TransitOK=false when Xray is stopped, got %+v", snap)
	}
	if !snap.IPHealthy {
		t.Fatalf("expected IPHealthy=true when active IP has no failed checks, got %+v", snap)
	}
	if snap.MemTotalBytes == 0 || snap.MemUsedBytes == 0 || snap.DiskUsedPct <= 0 || snap.Load1 <= 0 {
		t.Fatalf("expected real host CPU/RAM/Disk/Load metrics preserved during Xray crash, got %+v", snap)
	}
	if len(snap.UserTraffic) != 0 {
		t.Fatalf("expected empty UserTraffic when Xray is stopped, got %+v", snap.UserTraffic)
	}

	// Verify Collector + AlertEngine fires ONLY xray_down (NOT false node_down or ip_unhealthy).
	alertStore := &alertCaptureStore{
		rules: []metrics.AlertRule{
			{ID: 1, Name: "Node Down", Metric: metrics.MetricNodeDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 2, Name: "Xray Down", Metric: metrics.MetricXrayDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 3, Name: "IP Unhealthy", Metric: metrics.MetricIPUnhealthy, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "warning", Enabled: true},
		},
	}
	alertEngine, err := metrics.NewAlertEngine(alertStore, nil, metrics.WithClock(clock))
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}
	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{PollInterval: 15 * time.Second, NodeTimeout: 5 * time.Second, Clock: clock},
		syncer,
		noopSampleStore{},
		syncer,
		alertEngine,
	)
	if err != nil {
		t.Fatalf("NewCollector: %v", err)
	}
	if _, err := collector.CollectOnce(ctx); err != nil {
		t.Fatalf("CollectOnce: %v", err)
	}

	activeAlerts, _ := alertStore.ListActiveAlertEvents(ctx)
	if len(activeAlerts) != 1 || activeAlerts[0].RuleID != 2 {
		t.Fatalf("expected ONLY xray_down (rule 2) to fire during Xray crash, got %+v", activeAlerts)
	}

	// When Xray IS running and gRPC fails, FetchNodeSnapshot MUST fail (502 preserved).
	exitAgent.runner.setRunning(true)
	if _, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{
		ID:      exitNode.ID,
		Name:    exitNode.Name,
		Role:    exitNode.Role,
		Enabled: true,
	}); err == nil {
		t.Fatal("expected FetchNodeSnapshot error when Xray is running but gRPC QueryUserTraffic fails")
	}
}

func TestReconcileDriftNoRestartOnUserOnlyChangesAndFullRestartOnStructuralOrDown(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", nil, nil, "", clock)

	exitPriv, exitPub, exitSID := testRealityKeyPair(t)
	exitPrivEnc, _ := box.EncryptString(exitPriv)
	relayPriv, relayPub, relaySID := testRealityKeyPair(t)
	relayPrivEnc, _ := box.EncryptString(relayPriv)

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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode exit: %v", err)
	}
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode relay: %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}); err != nil {
		t.Fatalf("UpsertEgressSlot: %v", err)
	}

	alice := &store.User{
		Username:    "alice",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, alice); err != nil {
		t.Fatalf("CreateUser(alice): %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// Initial full ReconcileCluster establishes baseline (1 restart per node).
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}
	exitRestarts := exitAgent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	// 1. User create + disable + ReconcileDrift MUST update on-disk config.json & live users with 0 Xray restarts!
	bob := &store.User{
		Username:    "bob",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, bob); err != nil {
		t.Fatalf("CreateUser(bob): %v", err)
	}
	alice.Status = "disabled"
	if err := st.UpdateUser(ctx, alice); err != nil {
		t.Fatalf("UpdateUser(alice disabled): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive: %v", err)
	}

	if err := syncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("ReconcileDrift (user CRUD): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("user-only ReconcileDrift must trigger 0 restarts: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts, relayAgent.runner.restartCount(), relayRestarts)
	}
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"exit", string(exitAgent.runner.lastConfig())},
		{"relay", string(relayAgent.runner.lastConfig())},
	} {
		if !strings.Contains(tc.raw, `"bob"`) || strings.Contains(tc.raw, `"alice"`) {
			t.Fatalf("%s on-disk config not updated for user-only drift: %s", tc.name, tc.raw)
		}
	}
	if _, ok := exitAgent.syncer.Snapshot()["direct-v4"]["bob"]; !ok {
		t.Fatalf("expected bob active in exit live user syncer")
	}
	if _, ok := exitAgent.syncer.Snapshot()["direct-v4"]["alice"]; ok {
		t.Fatalf("expected disabled alice absent in exit live user syncer")
	}

	// 2. Cold-boot syncer (empty in-memory structural hash cache):
	//    - First ReconcileDrift sees matching config_hash -> seeds baseline with 0 restarts!
	//    - Subsequent user addition + ReconcileDrift ALSO triggers 0 restarts!
	coldSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer(cold): %v", err)
	}
	if err := coldSyncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("coldSyncer.ReconcileDrift(steady): %v", err)
	}
	carol := &store.User{
		Username:    "carol",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, carol); err != nil {
		t.Fatalf("CreateUser(carol): %v", err)
	}
	if err := coldSyncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("coldSyncer.ReconcileDrift(user add): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("cold-boot seeded user-only ReconcileDrift must trigger 0 restarts: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts, relayAgent.runner.restartCount(), relayRestarts)
	}
	if !strings.Contains(string(exitAgent.runner.lastConfig()), `"carol"`) || !strings.Contains(string(relayAgent.runner.lastConfig()), `"carol"`) {
		t.Fatalf("expected carol persisted on disk without restart")
	}

	// 3. Structural change (relay CoverTLSPort changed) MUST trigger full ApplyConfig with restart on relay ONLY!
	relayNode.CoverTLSPort = 9444
	if err := st.UpdateNode(ctx, relayNode); err != nil {
		t.Fatalf("UpdateNode relay CoverTLSPort: %v", err)
	}
	if err := coldSyncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("coldSyncer.ReconcileDrift(structural): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts {
		t.Fatalf("exit must not restart when only relay structural config changed: %d vs %d", exitAgent.runner.restartCount(), exitRestarts)
	}
	if relayAgent.runner.restartCount() != relayRestarts+1 {
		t.Fatalf("relay must restart once on structural config change: got %d want %d", relayAgent.runner.restartCount(), relayRestarts+1)
	}
	relayRestarts = relayAgent.runner.restartCount()

	// 4. Stopped Xray MUST trigger full ApplyConfig with restart even when structural & full config match!
	exitAgent.runner.mu.Lock()
	exitAgent.runner.running = false
	exitAgent.runner.recoverOnRestart = true
	exitAgent.runner.mu.Unlock()
	if err := coldSyncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("coldSyncer.ReconcileDrift(stopped xray): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 {
		t.Fatalf("stopped Xray must trigger full restart: got %d want %d", exitAgent.runner.restartCount(), exitRestarts+1)
	}
	if relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("healthy relay must not restart when only exit Xray was stopped: got %d want %d", relayAgent.runner.restartCount(), relayRestarts)
	}
	exitRestarts = exitAgent.runner.restartCount()

	// 5. Cold boot with drifted disk hash (unknown structural baseline) must fail closed with full restart!
	dave := &store.User{
		Username:    "dave",
		VLESSUUID:   testUUID(t),
		SubToken:    testSubToken(t),
		Status:      "active",
		AllowDirect: true,
		CreatedAt:   now,
	}
	if err := st.CreateUser(ctx, dave); err != nil {
		t.Fatalf("CreateUser(dave): %v", err)
	}
	coldDriftedSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer(coldDrifted): %v", err)
	}
	if err := coldDriftedSyncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("coldDriftedSyncer.ReconcileDrift: %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 || relayAgent.runner.restartCount() != relayRestarts+1 {
		t.Fatalf("cold-boot unknown drifted baseline must fail closed with full restart: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts+1, relayAgent.runner.restartCount(), relayRestarts+1)
	}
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
	if err != nil {
		t.Fatalf("IssueNodeCert(%s): %v", nodeName, err)
	}
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	if err != nil {
		t.Fatalf("ServerTLSConfig(%s): %v", nodeName, err)
	}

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
	if err != nil {
		t.Fatalf("NewXrayManager(%s): %v", nodeName, err)
	}

	mockGRPC := &mockAgentGRPC{}
	userSyncer, err := agent.NewUserSyncer(mockGRPC)
	if err != nil {
		t.Fatalf("NewUserSyncer(%s): %v", nodeName, err)
	}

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
	if err != nil {
		t.Fatalf("agent.NewServer(%s): %v", nodeName, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen(%s): %v", nodeName, err)
	}
	srvCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		if serr := <-done; serr != nil {
			t.Errorf("agent server %s exited with error: %v", nodeName, serr)
		}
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
	if err != nil {
		t.Fatalf("IssueNodeCert(%s): %v", sni, err)
	}
	cert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	if err != nil {
		t.Fatalf("X509KeyPair: %v", err)
	}
	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", tlsCfg)
	if err != nil {
		t.Fatalf("tls.Listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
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
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	exit1Agent := startRealMTLSAgent(t, ca, "exit-1", "exit", nil, nil, "", clock)
	exit2Agent := startRealMTLSAgent(t, ca, "exit-2", "exit", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-vision", "relay", nil, nil, "", clock)

	e1Priv, e1Pub, e1SID := testRealityKeyPair(t)
	e1PrivEnc, _ := box.EncryptString(e1Priv)
	e2Priv, e2Pub, e2SID := testRealityKeyPair(t)
	e2PrivEnc, _ := box.EncryptString(e2Priv)
	rPriv, rPub, rSID := testRealityKeyPair(t)
	rPrivEnc, _ := box.EncryptString(rPriv)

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
	if err := st.CreateNode(ctx, exit1); err != nil {
		t.Fatalf("CreateNode(exit-1): %v", err)
	}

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
	if err := st.CreateNode(ctx, exit2); err != nil {
		t.Fatalf("CreateNode(exit-2): %v", err)
	}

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
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode(relay-vision): %v", err)
	}

	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}); err != nil {
		t.Fatalf("UpsertEgressSlot(0): %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 1, Mode: "direct", TransitUUID: testUUID(t), Label: "Slot1"}); err != nil {
		t.Fatalf("UpsertEgressSlot(1): %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 2, Mode: "blackhole", TransitUUID: testUUID(t), Label: "Blocked"}); err != nil {
		t.Fatalf("UpsertEgressSlot(2): %v", err)
	}

	alice := &store.User{
		Username:     "alice",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    now,
	}
	if err := st.CreateUser(ctx, alice); err != nil {
		t.Fatalf("CreateUser(alice): %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// 1. Initial reconcile verifies Vision transport and explicit TargetExitNodeID propagation.
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}
	relayCfg := string(relayAgent.runner.lastConfig())
	if !strings.Contains(relayCfg, `"network":"tcp"`) || !strings.Contains(relayCfg, `"flow":"xtls-rprx-vision"`) {
		t.Fatalf("relay vision config missing tcp/vision flow: %s", relayCfg)
	}
	if !strings.Contains(relayCfg, `"198.51.100.20"`) || !strings.Contains(relayCfg, `"exit2.example.com"`) || strings.Contains(relayCfg, `"198.51.100.10"`) {
		t.Fatalf("relay did not honor TargetExitNodeID=exit-2: %s", relayCfg)
	}
	exit2Cfg := string(exit2Agent.runner.lastConfig())
	if !strings.Contains(exit2Cfg, `"network":"tcp"`) || !strings.Contains(exit2Cfg, `"flow":"xtls-rprx-vision"`) {
		t.Fatalf("exit-2 vision config missing tcp/vision flow: %s", exit2Cfg)
	}

	exit1Restarts := exit1Agent.runner.restartCount()
	exit2Restarts := exit2Agent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	// 2. Adding a slot==0 direct user AND a slot==1 relay-only (AllowDirect=false) user MUST keep
	//    structuralHash IDENTICAL across all nodes -> 0 restarts!
	bob := &store.User{
		Username:     "bob",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    now,
	}
	relayOnlySlot1 := &store.User{
		Username:     "relayonly",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  false,
		CreatedAt:    now,
	}
	if err := st.CreateUser(ctx, bob); err != nil {
		t.Fatalf("CreateUser(bob): %v", err)
	}
	if err := st.CreateUser(ctx, relayOnlySlot1); err != nil {
		t.Fatalf("CreateUser(relayonly): %v", err)
	}

	if err := syncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("ReconcileDrift(slot0 + relayonly): %v", err)
	}
	if exit1Agent.runner.restartCount() != exit1Restarts ||
		exit2Agent.runner.restartCount() != exit2Restarts ||
		relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("slot==0 direct & relay-only user changes must trigger 0 restarts: exit1=%d/%d exit2=%d/%d relay=%d/%d",
			exit1Agent.runner.restartCount(), exit1Restarts,
			exit2Agent.runner.restartCount(), exit2Restarts,
			relayAgent.runner.restartCount(), relayRestarts)
	}
	// Verify Vision live user sync passes xtls-rprx-vision flow to relay & exit-2.
	foundVisionLiveFlow := false
	for _, call := range relayAgent.grpc.snapshotCalls() {
		if call.op == "add" && call.email == "bob" && call.flow == xray.VLESSFlowVision {
			foundVisionLiveFlow = true
			break
		}
	}
	if !foundVisionLiveFlow {
		t.Fatalf("expected SyncUsersLive to pass flow=%q on vision relay, calls=%+v", xray.VLESSFlowVision, relayAgent.grpc.snapshotCalls())
	}

	// 3. Adding a direct user with AssignedSlot >= 1 MUST change structuralHash on exit nodes
	//    (because routing.rules gained a per-slot user rule -> requires restart) while keeping
	//    relay structuralHash identical (0 restarts on relay)!
	carol := &store.User{
		Username:     "carol",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  true,
		CreatedAt:    now,
	}
	if err := st.CreateUser(ctx, carol); err != nil {
		t.Fatalf("CreateUser(carol): %v", err)
	}

	loadedBefore, err := syncer.loadClusterState(ctx, true, 0)
	if err != nil {
		t.Fatalf("loadClusterState: %v", err)
	}
	_, _, exitStructWithCarol, err := renderNodeConfig(loadedBefore.state, "exit-1")
	if err != nil {
		t.Fatalf("renderNodeConfig(exit-1 with carol): %v", err)
	}
	_, _, relayStructWithCarol, err := renderNodeConfig(loadedBefore.state, "relay-vision")
	if err != nil {
		t.Fatalf("renderNodeConfig(relay with carol): %v", err)
	}

	// Directly compare structuralHash with vs without carol.
	stateWithoutCarol := loadedBefore.state
	stateWithoutCarol.Users = slices.DeleteFunc(append([]xray.UserEntry(nil), loadedBefore.state.Users...), func(u xray.UserEntry) bool {
		return u.Username == "carol"
	})
	_, _, exitStructWithoutCarol, err := renderNodeConfig(stateWithoutCarol, "exit-1")
	if err != nil {
		t.Fatalf("renderNodeConfig(exit-1 without carol): %v", err)
	}
	_, _, relayStructWithoutCarol, err := renderNodeConfig(stateWithoutCarol, "relay-vision")
	if err != nil {
		t.Fatalf("renderNodeConfig(relay without carol): %v", err)
	}
	if exitStructWithCarol == exitStructWithoutCarol {
		t.Fatalf("exit structuralHash MUST change when adding direct user on AssignedSlot>=1")
	}
	if relayStructWithCarol != relayStructWithoutCarol {
		t.Fatalf("relay structuralHash MUST stay identical on user changes: %s vs %s", relayStructWithCarol, relayStructWithoutCarol)
	}

	if err := syncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("ReconcileDrift(direct slot>=1 add): %v", err)
	}
	if exit1Agent.runner.restartCount() != exit1Restarts+1 || exit2Agent.runner.restartCount() != exit2Restarts+1 {
		t.Fatalf("adding direct user on AssignedSlot>=1 must restart exit nodes: exit1=%d/%d exit2=%d/%d",
			exit1Agent.runner.restartCount(), exit1Restarts+1,
			exit2Agent.runner.restartCount(), exit2Restarts+1)
	}
	if relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("relay must NOT restart when adding user on AssignedSlot>=1: got %d want %d",
			relayAgent.runner.restartCount(), relayRestarts)
	}
	if !strings.Contains(string(exit1Agent.runner.lastConfig()), `"carol"`) ||
		!strings.Contains(string(exit1Agent.runner.lastConfig()), `"outboundTag":"egress-1"`) {
		t.Fatalf("exit-1 config missing per-slot routing rule for carol: %s", string(exit1Agent.runner.lastConfig()))
	}
	exit1Restarts = exit1Agent.runner.restartCount()
	exit2Restarts = exit2Agent.runner.restartCount()

	// Reassigning carol from slot 1 back to slot 0 also removes the routing rule -> triggers exit restart, 0 relay restarts!
	carol.AssignedSlot = 0
	if err := st.UpdateUser(ctx, carol); err != nil {
		t.Fatalf("UpdateUser(carol->slot0): %v", err)
	}
	if err := syncer.ReconcileDrift(ctx); err != nil {
		t.Fatalf("ReconcileDrift(carol slot1->slot0): %v", err)
	}
	if exit1Agent.runner.restartCount() != exit1Restarts+1 || exit2Agent.runner.restartCount() != exit2Restarts+1 {
		t.Fatalf("reassigning direct user out of AssignedSlot>=1 must restart exit nodes: exit1=%d/%d exit2=%d/%d",
			exit1Agent.runner.restartCount(), exit1Restarts+1,
			exit2Agent.runner.restartCount(), exit2Restarts+1)
	}
	if relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("relay must NOT restart on user slot reassignment: got %d want %d",
			relayAgent.runner.restartCount(), relayRestarts)
	}

	// Restore carol to slot 1 and create a blackhole-slot direct user to verify SubProvider!
	carol.AssignedSlot = 1
	if err := st.UpdateUser(ctx, carol); err != nil {
		t.Fatalf("UpdateUser(carol->slot1): %v", err)
	}
	blackholeUser := &store.User{
		Username:     "blackholed",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 2,
		AllowDirect:  true,
		CreatedAt:    now,
	}
	if err := st.CreateUser(ctx, blackholeUser); err != nil {
		t.Fatalf("CreateUser(blackholed): %v", err)
	}

	subProv, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		Clock:      clock,
	})
	if err != nil {
		t.Fatalf("NewSubProvider: %v", err)
	}

	// Carol (AssignedSlot=1, AllowDirect=true): gets relay-vision (tcp/vision on :8446), exit-1 (xhttp on :443), exit-2 (tcp/vision on :443)!
	carolProf, err := subProv.GetProfileByToken(ctx, carol.SubToken)
	if err != nil {
		t.Fatalf("GetProfileByToken(carol): %v", err)
	}
	if len(carolProf.Endpoints) != 3 {
		t.Fatalf("expected 3 endpoints for carol (slot-1 relay + 2 direct exits), got %d: %+v", len(carolProf.Endpoints), carolProf.Endpoints)
	}
	byHost := make(map[string]sub.Endpoint, len(carolProf.Endpoints))
	for _, ep := range carolProf.Endpoints {
		byHost[ep.Host] = ep
	}
	if ep := byHost["192.0.2.10"]; ep.Transport != "tcp" || ep.Flow != xray.VLESSFlowVision || ep.Port != 8446 || ep.Slot != 1 {
		t.Fatalf("vision relay endpoint mismatch: %+v", ep)
	}
	if ep := byHost["198.51.100.10"]; ep.Transport != "xhttp" || ep.Flow != "" || ep.Port != 443 || ep.Slot != 1 {
		t.Fatalf("xhttp exit-1 endpoint mismatch: %+v", ep)
	}
	if ep := byHost["198.51.100.20"]; ep.Transport != "tcp" || ep.Flow != xray.VLESSFlowVision || ep.Port != 443 || ep.Slot != 1 {
		t.Fatalf("vision exit-2 endpoint mismatch: %+v", ep)
	}

	// Verify VLESS subscription output actually emits type=tcp and flow=xtls-rprx-vision for vision endpoints.
	subHandler, err := sub.NewHandler("sub-vision", subProv, sub.WithClock(clock), sub.WithBaseURL("https://sub.example.com"))
	if err != nil {
		t.Fatalf("sub.NewHandler: %v", err)
	}
	rec := httptest.NewRecorder()
	subHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub-vision/"+carol.SubToken+"?format=vless", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("subHandler status = %d, want 200", rec.Code)
	}
	rawVLESS, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rec.Body.String()))
	if err != nil {
		t.Fatalf("decode vless sub: %v", err)
	}
	if !strings.Contains(string(rawVLESS), "type=tcp") || !strings.Contains(string(rawVLESS), "flow=xtls-rprx-vision") {
		t.Fatalf("VLESS subscription missing Vision params: %s", string(rawVLESS))
	}

	// Blackhole slot direct user MUST get 0 endpoints (fail closed).
	bhProf, err := subProv.GetProfileByToken(ctx, blackholeUser.SubToken)
	if err != nil {
		t.Fatalf("GetProfileByToken(blackholed): %v", err)
	}
	if len(bhProf.Endpoints) != 0 {
		t.Fatalf("blackhole slot direct user must get 0 endpoints, got %+v", bhProf.Endpoints)
	}

	// Disabling relay-vision's explicit target exit (exit-2) must omit relay-vision from subscriptions
	// while still publishing enabled exit-1 for direct users.
	exit2.Enabled = false
	if err := st.UpdateNode(ctx, exit2); err != nil {
		t.Fatalf("UpdateNode(disable exit-2): %v", err)
	}
	carolAfterDisable, err := subProv.GetProfileByToken(ctx, carol.SubToken)
	if err != nil {
		t.Fatalf("GetProfileByToken(carol after disabling exit-2): %v", err)
	}
	if len(carolAfterDisable.Endpoints) != 1 || carolAfterDisable.Endpoints[0].Role != xray.RoleExit || carolAfterDisable.Endpoints[0].Host != "198.51.100.10" {
		t.Fatalf("expected only enabled exit-1 endpoint after disabling relay target exit-2, got %+v", carolAfterDisable.Endpoints)
	}
	relayOnlyProf, err := subProv.GetProfileByToken(ctx, relayOnlySlot1.SubToken)
	if err != nil {
		t.Fatalf("GetProfileByToken(relayonly after disabling exit-2): %v", err)
	}
	if len(relayOnlyProf.Endpoints) != 0 {
		t.Fatalf("expected 0 endpoints for relay-only user when relay target exit-2 is disabled, got %+v", relayOnlyProf.Endpoints)
	}
}

func TestActiveRelayTransitProbeAndAlertEngine(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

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
	eaPrivEnc, _ := box.EncryptString(eaPriv)
	ebPriv, ebPub, ebSID := testRealityKeyPair(t)
	ebPrivEnc, _ := box.EncryptString(ebPriv)
	rPriv, rPub, rSID := testRealityKeyPair(t)
	rPrivEnc, _ := box.EncryptString(rPriv)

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
	if err := st.CreateNode(ctx, exitA); err != nil {
		t.Fatalf("CreateNode(exit-a): %v", err)
	}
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
	if err := st.CreateNode(ctx, exitB); err != nil {
		t.Fatalf("CreateNode(exit-b): %v", err)
	}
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
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode(relay-1): %v", err)
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t)}); err != nil {
		t.Fatalf("UpsertEgressSlot(0): %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		AgentTimeout:  5 * time.Second,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// Reconcile so relay has active slot-0-v4 inbound (passive transit check is true).
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}

	alertStore := &alertCaptureStore{
		rules: []metrics.AlertRule{
			{ID: 1, Name: "Node Down", Metric: metrics.MetricNodeDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 2, Name: "Xray Down", Metric: metrics.MetricXrayDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
			{ID: 3, Name: "Transit Down", Metric: metrics.MetricTransitDown, Operator: metrics.OpEQ, Threshold: 1, DurationSec: 0, Severity: "critical", Enabled: true},
		},
	}
	alertEngine, err := metrics.NewAlertEngine(alertStore, nil, metrics.WithClock(clock))
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}

	target := metrics.NodeTarget{ID: relayNode.ID, Name: relayNode.Name, Role: relayNode.Role, Enabled: true}

	// 1. Exit-b transit port is unreachable -> TransitOK=false and AlertEngine fires transit_down!
	snapDown, err := syncer.FetchNodeSnapshot(ctx, target)
	if err != nil {
		t.Fatalf("FetchNodeSnapshot(unreachable transit): %v", err)
	}
	if !snapDown.Reachable || !snapDown.XrayUp || snapDown.TransitOK {
		t.Fatalf("expected Reachable=true XrayUp=true TransitOK=false, got %+v", snapDown)
	}
	probedMu.Lock()
	gotAddrs := append([]string(nil), probedAddrs...)
	probedAddrs = nil
	probedMu.Unlock()
	if !slices.Equal(gotAddrs, []string{"198.51.100.20:9444"}) {
		t.Fatalf("expected relay to probe target exit-b (198.51.100.20:9444), got %v", gotAddrs)
	}

	transitions, err := alertEngine.Evaluate(ctx, []metrics.NodeSnapshot{snapDown})
	if err != nil {
		t.Fatalf("AlertEngine.Evaluate(down): %v", err)
	}
	if len(transitions) != 1 || transitions[0].RuleID != 3 || transitions[0].State != metrics.AlertStateFiring {
		t.Fatalf("expected ONLY transit_down firing transition, got %+v", transitions)
	}

	// 2. Exit-b transit port becomes reachable -> TransitOK=true and AlertEngine resolves transit_down!
	exitBReachable.Store(true)
	snapUp, err := syncer.FetchNodeSnapshot(ctx, target)
	if err != nil {
		t.Fatalf("FetchNodeSnapshot(reachable transit): %v", err)
	}
	if !snapUp.Reachable || !snapUp.XrayUp || !snapUp.TransitOK {
		t.Fatalf("expected Reachable=true XrayUp=true TransitOK=true, got %+v", snapUp)
	}
	transitions, err = alertEngine.Evaluate(ctx, []metrics.NodeSnapshot{snapUp})
	if err != nil {
		t.Fatalf("AlertEngine.Evaluate(recovered): %v", err)
	}
	if len(transitions) != 1 || transitions[0].RuleID != 3 || transitions[0].State != metrics.AlertStateResolved {
		t.Fatalf("expected transit_down resolved transition, got %+v", transitions)
	}

	// 3. Disabling the relay's explicit TargetExitNodeID (exit-b) MUST fail closed (TransitOK=false)
	//    even though primary exit-a is still enabled!
	exitB.Enabled = false
	if err := st.UpdateNode(ctx, exitB); err != nil {
		t.Fatalf("UpdateNode(disable exit-b): %v", err)
	}
	snapDisabledTarget, err := syncer.FetchNodeSnapshot(ctx, target)
	if err != nil {
		t.Fatalf("FetchNodeSnapshot(disabled target exit): %v", err)
	}
	if snapDisabledTarget.TransitOK {
		t.Fatalf("expected fail-closed TransitOK=false when relay TargetExitNodeID is disabled")
	}

	// 4. Verify address family selection & cross-family fallback (matching BuildRelayConfig).
	if got := selectTransitProbeTargets(
		&store.Node{PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10"},
		&store.Node{PublicIPv4: "198.51.100.10", PublicIPv6: "2001:db8::20"},
	); !slices.Equal(got, []string{"198.51.100.10", "2001:db8::20"}) {
		t.Fatalf("dual-stack targets = %v, want [198.51.100.10 2001:db8::20]", got)
	}
	if got := selectTransitProbeTargets(
		&store.Node{PublicIPv4: "192.0.2.10"},
		&store.Node{PublicIPv6: "2001:db8::20"},
	); !slices.Equal(got, []string{"2001:db8::20"}) {
		t.Fatalf("v4->v6 cross-family fallback = %v, want [2001:db8::20]", got)
	}
	if got := selectTransitProbeTargets(
		&store.Node{PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10"},
		&store.Node{PublicIPv4: "198.51.100.10"},
	); !slices.Equal(got, []string{"198.51.100.10"}) {
		t.Fatalf("dual-stack relay -> v4-only exit should deduplicate: %v", got)
	}
	if got := selectTransitProbeTargets(
		&store.Node{PublicIPv4: "not-an-ip", PublicIPv6: "2001:db8::10"},
		&store.Node{PublicIPv4: "198.51.100.10", PublicIPv6: "2001:db8::20"},
	); len(got) != 0 {
		t.Fatalf("malformed configured IP must fail closed, got %v", got)
	}
}

func TestMTLSClientFactoryReloaderGenerationRefreshAndCertExpiryDays(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	// Fail closed on nil or uninitialized ClientTLSReloader.
	if _, err := NewMTLSClientFactoryFromReloader(nil, 5*time.Second); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewMTLSClientFactoryFromReloader(nil) = %v, want ErrInvalidConfig", err)
	}
	if _, err := NewMTLSClientFactoryFromReloader(&pki.ClientTLSReloader{}, 5*time.Second); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewMTLSClientFactoryFromReloader(zero) = %v, want ErrInvalidConfig", err)
	}

	pkiDir := filepath.Join(t.TempDir(), "pki")
	caPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	certPath := filepath.Join(pkiDir, "waygated.crt")
	keyPath := filepath.Join(pkiDir, "waygated.key")

	ca1, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA 1: %v", err)
	}
	cli1, err := pki.IssueClientCert(ca1)
	if err != nil {
		t.Fatalf("IssueClientCert 1: %v", err)
	}
	if err := pki.SaveCA(caPath, caKeyPath, ca1); err != nil {
		t.Fatalf("SaveCA 1: %v", err)
	}
	if err := pki.SaveCertKey(certPath, keyPath, cli1); err != nil {
		t.Fatalf("SaveCertKey 1: %v", err)
	}

	ca2, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA 2: %v", err)
	}
	cli2, err := pki.IssueClientCert(ca2)
	if err != nil {
		t.Fatalf("IssueClientCert 2: %v", err)
	}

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
		certExpiryFn: func() *float64 { return agentCertExpiry.Load() },
	})
	agent2 := startRealMTLSAgentWithOptions(t, ca2, "exit-ca2", "exit", clock, realMTLSAgentOptions{
		certExpiryFn: func() *float64 { return agentCertExpiry.Load() },
	})

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	if err != nil {
		t.Fatalf("NewClientTLSReloader: %v", err)
	}
	factory, err := NewMTLSClientFactoryFromReloader(reloader, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactoryFromReloader: %v", err)
	}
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
	if err := st.CreateNode(ctx, node1); err != nil {
		t.Fatalf("CreateNode(node1): %v", err)
	}
	node2 := store.Node{Name: "exit-ca2", AgentAddr: agent2.addr}

	// 1. Initial client works against agent1 and is cached across calls.
	c1a, err := factory.ClientForNode(*node1)
	if err != nil {
		t.Fatalf("ClientForNode(node1) initial: %v", err)
	}
	c1b, err := factory.ClientForNode(*node1)
	if err != nil {
		t.Fatalf("ClientForNode(node1) cached: %v", err)
	}
	if c1a != c1b {
		t.Fatal("expected ClientForNode to reuse cached client while reloader generation is unchanged")
	}
	if _, err := c1a.Health(ctx); err != nil {
		t.Fatalf("agent1 Health with CA1 failed: %v", err)
	}

	// 2. FetchNodeSnapshot propagates minimum CertExpiryDays between agent health & client/CA cert!
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	target1 := metrics.NodeTarget{ID: node1.ID, Name: node1.Name, Role: node1.Role, Enabled: true}
	snap1, err := syncer.FetchNodeSnapshot(ctx, target1)
	if err != nil {
		t.Fatalf("FetchNodeSnapshot(agent expiry < client expiry): %v", err)
	}
	if snap1.CertExpiryDays == nil || math.Abs(*snap1.CertExpiryDays-12.5) > 0.01 {
		t.Fatalf("expected CertExpiryDays=12.5 from agent health, got %v", snap1.CertExpiryDays)
	}

	// When agent reports nil CertExpiryDays, fall back to factory.MinExpiryDays(now).
	setAgentExpiry(nil)
	snapFallback, err := syncer.FetchNodeSnapshot(ctx, target1)
	if err != nil {
		t.Fatalf("FetchNodeSnapshot(nil agent expiry): %v", err)
	}
	factoryDays := factory.MinExpiryDays(clock())
	if factoryDays == nil || snapFallback.CertExpiryDays == nil || math.Abs(*snapFallback.CertExpiryDays-*factoryDays) > 0.01 {
		t.Fatalf("expected CertExpiryDays fallback to client/CA expiry %v, got %v", factoryDays, snapFallback.CertExpiryDays)
	}

	// When client cert is closer to expiry than agent cert, use client cert expiry and verify AlertEngine fires cert_expiry_days!
	highAgentDays := 25.0
	setAgentExpiry(&highAgentDays)
	nowMu.Lock()
	// Advance clock so client cert (DefaultLeafValidity) has ~5 days remaining (< 14d threshold and < 25d agent cert).
	curNow = curNow.Add(pki.DefaultLeafValidity - 5*24*time.Hour)
	nowMu.Unlock()

	snapClientExpiring, err := syncer.FetchNodeSnapshot(ctx, target1)
	if err != nil {
		t.Fatalf("FetchNodeSnapshot(client expiring sooner): %v", err)
	}
	if snapClientExpiring.CertExpiryDays == nil {
		t.Fatalf("expected non-nil CertExpiryDays when client cert is expiring")
	}
	if *snapClientExpiring.CertExpiryDays >= 14.0 || *snapClientExpiring.CertExpiryDays <= 0 {
		t.Fatalf("expected client cert expiry (~5d) in (0, 14), got %.2f", *snapClientExpiring.CertExpiryDays)
	}
	alertStore := &alertCaptureStore{
		rules: []metrics.AlertRule{
			{ID: 10, Name: "Cert Expiring", Metric: metrics.MetricCertExpiryDays, Operator: metrics.OpLT, Threshold: 14, DurationSec: 0, Severity: "warning", Enabled: true},
		},
	}
	alertEngine, err := metrics.NewAlertEngine(alertStore, nil, metrics.WithClock(clock))
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}
	transitions, err := alertEngine.Evaluate(ctx, []metrics.NodeSnapshot{snapClientExpiring})
	if err != nil {
		t.Fatalf("AlertEngine.Evaluate(cert_expiry_days): %v", err)
	}
	if len(transitions) != 1 || transitions[0].RuleID != 10 || transitions[0].State != metrics.AlertStateFiring {
		t.Fatalf("expected cert_expiry_days alert to fire, got %+v", transitions)
	}

	// Reset clock to current time before rotating certs.
	nowMu.Lock()
	curNow = time.Now().UTC()
	nowMu.Unlock()

	// 3. Rotate PEM files on disk to CA2 and call reloader.Reload() directly -> ClientForNode detects
	//    generation bump automatically, evicts cached CA1 clients, connects to agent2, and rejects agent1!
	if err := pki.SaveCA(caPath, caKeyPath, ca2); err != nil {
		t.Fatalf("SaveCA 2: %v", err)
	}
	if err := pki.SaveCertKey(certPath, keyPath, cli2); err != nil {
		t.Fatalf("SaveCertKey 2: %v", err)
	}
	if err := reloader.Reload(); err != nil {
		t.Fatalf("reloader.Reload(CA2): %v", err)
	}

	c1AfterGenBump, err := factory.ClientForNode(*node1)
	if err != nil {
		t.Fatalf("ClientForNode(node1) after generation bump: %v", err)
	}
	if c1AfterGenBump == c1a {
		t.Fatal("expected ClientForNode to evict and rebuild cached client after reloader generation increment")
	}
	if _, err := c1AfterGenBump.Health(ctx); err == nil {
		t.Fatal("expected agent1 (CA1) Health to fail after reloader rotated to CA2")
	}

	c2, err := factory.ClientForNode(node2)
	if err != nil {
		t.Fatalf("ClientForNode(node2) after CA2 reload: %v", err)
	}
	if _, err := c2.Health(ctx); err != nil {
		t.Fatalf("agent2 (CA2) Health failed after reloader rotation: %v", err)
	}

	// 4. ReloadReloader() fails closed on corrupt PEM while keeping active CA2 credentials working,
	//    then cleanly rotates back to CA1.
	if err := os.WriteFile(certPath, []byte("not-a-pem"), 0o600); err != nil {
		t.Fatalf("write corrupt cert: %v", err)
	}
	if err := factory.ReloadReloader(); err == nil {
		t.Fatal("expected ReloadReloader with corrupt cert to fail closed")
	}
	if _, err := c2.Health(ctx); err != nil {
		t.Fatalf("working CA2 client must stay intact after failed ReloadReloader: %v", err)
	}

	if err := pki.SaveCA(caPath, caKeyPath, ca1); err != nil {
		t.Fatalf("SaveCA 1 restore: %v", err)
	}
	if err := pki.SaveCertKey(certPath, keyPath, cli1); err != nil {
		t.Fatalf("SaveCertKey 1 restore: %v", err)
	}
	if err := factory.ReloadReloader(); err != nil {
		t.Fatalf("ReloadReloader(CA1 restore): %v", err)
	}
	c1Restored, err := factory.ClientForNode(*node1)
	if err != nil {
		t.Fatalf("ClientForNode(node1) restored: %v", err)
	}
	if _, err := c1Restored.Health(ctx); err != nil {
		t.Fatalf("agent1 (CA1) Health after ReloadReloader restore failed: %v", err)
	}

	// Also verify static NewMTLSClientFactory MinExpiryDays returns a positive finite value.
	staticFactory, err := NewMTLSClientFactory(ca1.CertPEM, cli1.CertPEM, cli1.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	defer staticFactory.Close()
	if err := staticFactory.ReloadReloader(); err != nil {
		t.Fatalf("staticFactory.ReloadReloader() should be a safe no-op, got %v", err)
	}
	staticDays := staticFactory.MinExpiryDays(clock())
	wantStaticDays := pki.DefaultLeafValidity.Hours() / 24.0
	if staticDays == nil || math.Abs(*staticDays-wantStaticDays) > 1.0 {
		t.Fatalf("expected staticFactory.MinExpiryDays ~%.1fd, got %v", wantStaticDays, staticDays)
	}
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
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", "exit", nil, nil, "", clock)
	relayAgent := startRealMTLSAgent(t, ca, "relay-1", "relay", nil, nil, "", clock)

	ePriv, ePub, eSID := testRealityKeyPair(t)
	ePrivEnc, _ := box.EncryptString(ePriv)
	rPriv, rPub, rSID := testRealityKeyPair(t)
	rPrivEnc, _ := box.EncryptString(rPriv)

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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode(exit): %v", err)
	}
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
	if err := st.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode(relay): %v", err)
	}

	for _, sl := range []*store.EgressSlot{
		{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"},
		{Slot: 1, Mode: "direct", TransitUUID: testUUID(t), Label: "Slot1"},
		{Slot: 2, Mode: "blackhole", TransitUUID: testUUID(t), Label: "Blackhole"},
		{Slot: 3, Mode: "direct", TransitUUID: testUUID(t), Label: "Slot3"},
	} {
		if err := st.UpsertEgressSlot(ctx, sl); err != nil {
			t.Fatalf("UpsertEgressSlot(%d): %v", sl.Slot, err)
		}
	}

	alice := &store.User{
		Username:     "alice",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    clock(),
	}
	if err := st.CreateUser(ctx, alice); err != nil {
		t.Fatalf("CreateUser(alice): %v", err)
	}

	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}
	t.Cleanup(syncer.Close)

	// Initial ReconcileCluster establishes baseline.
	if err := syncer.ReconcileCluster(ctx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}
	exitRestarts := exitAgent.runner.restartCount()
	relayRestarts := relayAgent.runner.restartCount()

	assertExitDirectRule := func(t *testing.T, username, wantOutbound string) {
		t.Helper()
		var cfg struct {
			Routing struct {
				Rules []xray.RoutingRule `json:"rules"`
			} `json:"routing"`
		}
		if err := json.Unmarshal(exitAgent.runner.lastConfig(), &cfg); err != nil {
			t.Fatalf("unmarshal exit config: %v", err)
		}
		found := ""
		for _, r := range cfg.Routing.Rules {
			if slices.Contains(r.User, username) {
				found = r.OutboundTag
				break
			}
		}
		if found != wantOutbound {
			t.Fatalf("exit routing rule for %q = %q, want %q", username, found, wantOutbound)
		}
	}

	// 1. Slot 0 direct user & slot 1 relay-only user changes stay 100% restart-free (gRPC only).
	bob := &store.User{
		Username:     "bob",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    clock(),
	}
	relayOnly := &store.User{
		Username:     "relayonly",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  false,
		CreatedAt:    clock(),
	}
	if err := st.CreateUser(ctx, bob); err != nil {
		t.Fatalf("CreateUser(bob): %v", err)
	}
	if err := st.CreateUser(ctx, relayOnly); err != nil {
		t.Fatalf("CreateUser(relayonly): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive(slot0 + relayonly): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("slot 0 / non-direct SyncUsersLive must stay restart-free: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts, relayAgent.runner.restartCount(), relayRestarts)
	}
	if _, ok := exitAgent.syncer.Snapshot()["direct-v4"]["bob"]; !ok {
		t.Fatalf("expected bob added via live gRPC sync on exit")
	}

	// 2. Adding a direct user on slot 1 MUST push full config (ApplyConfig NoRestart=false) on exit
	//    while keeping relay restart-free!
	carol := &store.User{
		Username:     "carol",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 1,
		AllowDirect:  true,
		CreatedAt:    clock(),
	}
	if err := st.CreateUser(ctx, carol); err != nil {
		t.Fatalf("CreateUser(carol): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive(add carol slot 1): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 {
		t.Fatalf("adding direct slot-1 user must trigger exit ApplyConfig restart: got %d want %d",
			exitAgent.runner.restartCount(), exitRestarts+1)
	}
	if relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("relay must stay restart-free: got %d want %d", relayAgent.runner.restartCount(), relayRestarts)
	}
	assertExitDirectRule(t, "carol", "egress-1")
	exitRestarts = exitAgent.runner.restartCount()

	// 3. Subsequent slot-0 user change while carol remains on slot 1 stays 100% restart-free!
	dave := &store.User{
		Username:     "dave",
		VLESSUUID:    testUUID(t),
		SubToken:     testSubToken(t),
		Status:       "active",
		AssignedSlot: 0,
		AllowDirect:  true,
		CreatedAt:    clock(),
	}
	if err := st.CreateUser(ctx, dave); err != nil {
		t.Fatalf("CreateUser(dave): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive(add dave slot 0 while carol on slot 1): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("unchanged direct slot>=1 signature must stay restart-free: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts, relayAgent.runner.restartCount(), relayRestarts)
	}
	if _, ok := exitAgent.syncer.Snapshot()["direct-v4"]["dave"]; !ok {
		t.Fatalf("expected dave synced via live gRPC on exit")
	}

	// 4. Moving carol from slot 1 -> slot 3 triggers exit ApplyConfig restart with egress-3 rule!
	carol.AssignedSlot = 3
	if err := st.UpdateUser(ctx, carol); err != nil {
		t.Fatalf("UpdateUser(carol->slot3): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive(carol slot1->slot3): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("moving direct user slot 1->3 must restart exit only: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts+1, relayAgent.runner.restartCount(), relayRestarts)
	}
	assertExitDirectRule(t, "carol", "egress-3")
	exitRestarts = exitAgent.runner.restartCount()

	// 5. Moving carol from slot 3 -> blackhole slot 2 triggers exit ApplyConfig restart with block rule!
	carol.AssignedSlot = 2
	if err := st.UpdateUser(ctx, carol); err != nil {
		t.Fatalf("UpdateUser(carol->slot2 blackhole): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive(carol slot3->slot2): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("moving direct user slot 3->blackhole must restart exit only: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts+1, relayAgent.runner.restartCount(), relayRestarts)
	}
	assertExitDirectRule(t, "carol", "block")
	exitRestarts = exitAgent.runner.restartCount()

	// 6. Moving carol from blackhole slot 2 -> slot 0 triggers exit ApplyConfig restart removing per-slot rule!
	carol.AssignedSlot = 0
	if err := st.UpdateUser(ctx, carol); err != nil {
		t.Fatalf("UpdateUser(carol->slot0): %v", err)
	}
	if err := syncer.SyncUsersLive(ctx); err != nil {
		t.Fatalf("SyncUsersLive(carol slot2->slot0): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("moving direct user back to slot 0 must restart exit only: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts+1, relayAgent.runner.restartCount(), relayRestarts)
	}
	assertExitDirectRule(t, "carol", "")
	exitRestarts = exitAgent.runner.restartCount()

	// 7. Quota re-activation of a limited direct user on slot 1 via ApplyTrafficAndQuotas triggers exit ApplyConfig restart!
	quotaUser := &store.User{
		Username:             "quotaslot1",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               "limited",
		TrafficLimitBytes:    1000,
		TrafficUsedBytes:     1000,
		TrafficResetStrategy: "day",
		AssignedSlot:         1,
		AllowDirect:          true,
		CreatedAt:            clock().Add(-24 * time.Hour),
	}
	if err := st.CreateUser(ctx, quotaUser); err != nil {
		t.Fatalf("CreateUser(quotaslot1): %v", err)
	}
	nextDay := clock().Add(24 * time.Hour)
	nowMu.Lock()
	curNow = nextDay
	nowMu.Unlock()
	if err := syncer.ApplyTrafficAndQuotas(ctx, nil, nextDay); err != nil {
		t.Fatalf("ApplyTrafficAndQuotas(reactivate slot1 direct user): %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("quota reactivation of direct slot-1 user must restart exit only: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts+1, relayAgent.runner.restartCount(), relayRestarts)
	}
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
	if err != nil {
		t.Fatalf("NewClusterSyncer(coldWithSlot1): %v", err)
	}
	if err := coldWithSlot1.SyncUsersLive(ctx); err != nil {
		t.Fatalf("coldWithSlot1.SyncUsersLive: %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts+1 || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("cold-boot SyncUsersLive with direct slot>=1 user must restart exit only: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts+1, relayAgent.runner.restartCount(), relayRestarts)
	}
	exitRestarts = exitAgent.runner.restartCount()

	quotaUser.Status = "disabled"
	if err := st.UpdateUser(ctx, quotaUser); err != nil {
		t.Fatalf("UpdateUser(disable quotaslot1): %v", err)
	}
	coldSlot0Only, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer(coldSlot0Only): %v", err)
	}
	if err := coldSlot0Only.SyncUsersLive(ctx); err != nil {
		t.Fatalf("coldSlot0Only.SyncUsersLive: %v", err)
	}
	if exitAgent.runner.restartCount() != exitRestarts || relayAgent.runner.restartCount() != relayRestarts {
		t.Fatalf("cold-boot SyncUsersLive with only slot-0 users must stay restart-free: exit=%d/%d relay=%d/%d",
			exitAgent.runner.restartCount(), exitRestarts, relayAgent.runner.restartCount(), relayRestarts)
	}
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
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	cliCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 10*time.Second)
	if err != nil {
		t.Fatalf("NewMTLSClientFactory: %v", err)
	}
	defer factory.Close()

	ePriv, ePub, eSID := testRealityKeyPair(t)
	ePrivEnc, _ := box.EncryptString(ePriv)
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
	if err := st.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode(exit-dual): %v", err)
	}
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
	if err != nil {
		t.Fatalf("NewClusterSyncer: %v", err)
	}

	// 1. Budget reserves 2s RPC headroom and clamps to [1, MaxProbeTimeoutSec].
	if sec, rpc := syncer.transitProbeBudget(ctx); sec != 8 || rpc != 10*time.Second {
		t.Fatalf("no-deadline 10s agentTimeout budget = (%d, %v), want (8, 10s)", sec, rpc)
	}
	dlCtx, dlCancel := context.WithTimeout(ctx, 6*time.Second+500*time.Millisecond)
	secDL, rpcDL := syncer.transitProbeBudget(dlCtx)
	dlCancel()
	if secDL != 4 || rpcDL != 6*time.Second {
		t.Fatalf("6.5s deadline budget = (%d, %v), want (4, 6s)", secDL, rpcDL)
	}
	shortCtx, shortCancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	secShort, rpcShort := syncer.transitProbeBudget(shortCtx)
	shortCancel()
	if secShort != 1 || rpcShort <= 0 || rpcShort > 1500*time.Millisecond {
		t.Fatalf("1.5s deadline budget = (%d, %v), want (1, <=1.5s)", secShort, rpcShort)
	}
	bigSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		AgentTimeout:  30 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClusterSyncer(big): %v", err)
	}
	if sec, rpc := bigSyncer.transitProbeBudget(ctx); sec != proto.MaxProbeTimeoutSec || rpc != time.Duration(proto.MaxProbeTimeoutSec)*time.Second+transitProbeRPCHeadroom {
		t.Fatalf("30s agentTimeout budget = (%d, %v), want (%d, %v)", sec, rpc, proto.MaxProbeTimeoutSec, time.Duration(proto.MaxProbeTimeoutSec)*time.Second+transitProbeRPCHeadroom)
	}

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
	if !ok {
		t.Fatalf("expected concurrent dual-stack probeRelayTransit to succeed (elapsed=%v)", elapsed)
	}
	if elapsed >= 280*time.Millisecond {
		t.Fatalf("dual-stack probe took %v, expected concurrent ~150ms (< 280ms, not 2x sequential)", elapsed)
	}
	if got := seenTimeoutSec.Load(); got != 1 {
		t.Fatalf("expected 2s deadline to pass TimeoutSec=1 (reserving headroom), got %d", got)
	}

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
	if ok := syncer.probeRelayTransit(ctx, relayNode, proberFailFast); ok {
		t.Fatalf("expected probeRelayTransit to return false when IPv4 probe fails")
	}
	if failElapsed := time.Since(failStart); failElapsed >= 500*time.Millisecond {
		t.Fatalf("cancel-on-first-failure took %v, expected immediate sibling cancellation", failElapsed)
	}
	select {
	case <-siblingCanceled:
	default:
		t.Fatal("expected sibling IPv6 probe context to be canceled immediately on IPv4 failure")
	}
}
