package sync

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

// AgentClient is the minimal mTLS RPC interface satisfied by *proto.AgentClient.
type AgentClient interface {
	Health(ctx context.Context) (*proto.HealthResponse, error)
	Metrics(ctx context.Context) (*proto.MetricsResponse, error)
	ApplyConfig(ctx context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error)
	SyncUsers(ctx context.Context, req *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error)
	ProbeUpstream(ctx context.Context, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error)
	RestartXray(ctx context.Context) (*proto.RestartResponse, error)
	CloseIdleConnections()
}

// AgentClientFactory constructs or retrieves an AgentClient for a cluster node.
type AgentClientFactory interface {
	ClientForNode(node store.Node) (AgentClient, error)
}

var (
	_ AgentClient        = (*proto.AgentClient)(nil)
	_ AgentClientFactory = (*MTLSClientFactory)(nil)
)

// MTLSClientFactory builds and caches strict TLS 1.3 mTLS proto.AgentClient instances
// backed by internal/pki client certificates.
type MTLSClientFactory struct {
	caCertPEM     []byte
	clientCertPEM []byte
	clientKeyPEM  []byte
	timeout       time.Duration

	mu      sync.Mutex
	clients map[string]*proto.AgentClient
}

// NewMTLSClientFactory validates PEM material by constructing a test ClientTLSConfig
// and returns a factory that connects strictly to loopback or private management node addresses.
func NewMTLSClientFactory(caCertPEM, clientCertPEM, clientKeyPEM []byte, timeout time.Duration) (*MTLSClientFactory, error) {
	if _, err := pki.ClientTLSConfig(caCertPEM, clientCertPEM, clientKeyPEM, ""); err != nil {
		return nil, fmt.Errorf("sync: invalid mTLS client credentials: %w", err)
	}
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	return &MTLSClientFactory{
		caCertPEM:     append([]byte(nil), caCertPEM...),
		clientCertPEM: append([]byte(nil), clientCertPEM...),
		clientKeyPEM:  append([]byte(nil), clientKeyPEM...),
		timeout:       timeout,
		clients:       make(map[string]*proto.AgentClient),
	}, nil
}

// NewMTLSClientFactoryFromFiles loads CA and client cert/key PEM files safely via
// internal/pki (refusing symlinks and private key permissions > 0600).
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
	return NewMTLSClientFactory(caPEM, certPEM, keyPEM, timeout)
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

	if existing, ok := f.clients[baseURL]; ok {
		return existing, nil
	}

	tlsCfg, err := pki.ClientTLSConfig(f.caCertPEM, f.clientCertPEM, f.clientKeyPEM, serverName)
	if err != nil {
		return nil, fmt.Errorf("sync: build mTLS config for node %q: %w", node.Name, err)
	}
	client, err := proto.NewAgentClient(baseURL, tlsCfg, f.timeout)
	if err != nil {
		return nil, fmt.Errorf("sync: create agent client for node %q: %w", node.Name, err)
	}
	f.clients[baseURL] = client
	return client, nil
}

// Close releases idle keep-alive connections across all cached agent clients.
func (f *MTLSClientFactory) Close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, c := range f.clients {
		c.CloseIdleConnections()
		delete(f.clients, k)
	}
}

// normalizeAgentAddr validates a node's agent_addr fail-closed.
// Accepted inputs are canonical literal loopback (127.0.0.0/8, ::1) or RFC 1918 / ULA (fc00::/7)
// ip:port strings without any URL scheme. Schemes (http://, https://), wildcards,
// public/link-local/CGNAT IPs, hostnames, userinfo, paths, queries, fragments,
// and non-canonical ports (leading '+' or '0') are rejected.
func normalizeAgentAddr(raw string) (baseURL string, serverName string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw {
		return "", "", errors.New("agent_addr must be non-empty without surrounding whitespace")
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", "", errors.New("agent_addr contains control characters")
		}
	}
	if strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, "/\\?#@") {
		return "", "", errors.New("agent_addr must be canonical ip:port without scheme or URL components")
	}

	host, portStr, splitErr := net.SplitHostPort(trimmed)
	if splitErr != nil {
		return "", "", errors.New("agent_addr must be ip:port")
	}
	if host == "" {
		return "", "", errors.New("agent_addr host is required")
	}
	port, portErr := parseStrictPort(portStr)
	if portErr != nil {
		return "", "", errors.New("agent_addr port must be 1..65535")
	}

	ip, ipErr := netip.ParseAddr(host)
	if ipErr != nil {
		return "", "", errors.New("agent_addr host must be a literal management IP")
	}
	if ip.Zone() != "" {
		return "", "", errors.New("agent_addr zoned IP is forbidden")
	}
	if ip.Is4In6() {
		return "", "", errors.New("agent_addr IPv4-mapped IPv6 is forbidden")
	}
	if strings.HasPrefix(trimmed, "[") && ip.Is4() {
		return "", "", errors.New("agent_addr IPv4 must not be bracketed")
	}
	if ip.IsUnspecified() || (!ip.IsLoopback() && !ip.IsPrivate()) {
		return "", "", errors.New("agent_addr IP must be loopback or RFC 1918 / ULA private address")
	}

	canonHost := ip.String()
	return "https://" + net.JoinHostPort(canonHost, strconv.Itoa(int(port))), canonHost, nil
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
