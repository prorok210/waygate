package sync

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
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
// Accepted inputs are literal loopback (127.0.0.0/8, ::1) or RFC 1918 / ULA (fc00::/7)
// IP:port strings with optional "https://" prefix. Plaintext http://, wildcards,
// public/link-local/CGNAT IPs, hostnames, userinfo, paths, queries, and fragments are rejected.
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

	hostPort := trimmed
	if strings.Contains(trimmed, "://") {
		u, perr := url.Parse(trimmed)
		if perr != nil {
			return "", "", errors.New("malformed agent_addr URL")
		}
		if !strings.EqualFold(u.Scheme, "https") {
			return "", "", errors.New("agent_addr scheme must be https")
		}
		if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return "", "", errors.New("agent_addr must contain only https://host:port")
		}
		hostPort = u.Host
	}

	host, portStr, splitErr := net.SplitHostPort(hostPort)
	if splitErr != nil {
		return "", "", errors.New("agent_addr must be host:port")
	}
	if host == "" {
		return "", "", errors.New("agent_addr host is required")
	}
	port, portErr := strconv.Atoi(portStr)
	if portErr != nil || port < 1 || port > 65535 || portStr[0] == '0' {
		return "", "", errors.New("agent_addr port must be 1..65535")
	}

	ip, ipErr := netip.ParseAddr(host)
	if ipErr != nil {
		return "", "", errors.New("agent_addr host must be a literal management IP")
	}
	if ip.Zone() != "" {
		return "", "", errors.New("agent_addr zoned IP is forbidden")
	}
	unmapped := ip.Unmap()
	if unmapped.IsUnspecified() || (!unmapped.IsLoopback() && !unmapped.IsPrivate()) {
		return "", "", errors.New("agent_addr IP must be loopback or RFC 1918 / ULA private address")
	}

	canonHost := unmapped.String()
	return "https://" + net.JoinHostPort(canonHost, strconv.Itoa(port)), canonHost, nil
}
