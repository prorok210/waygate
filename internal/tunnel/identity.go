package tunnel

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/pki"
)

const (
	// ALPNTunnel is negotiated on direct mTLS 1.3 reverse-tunnel connections.
	ALPNTunnel = "waygate-tunnel-v1"
	// ALPNTunnelProbe is negotiated for lightweight mTLS credential verification handshakes
	// that validate cert/revocation/node identity without displacing an active tunnel session.
	ALPNTunnelProbe = "waygate-tunnel-probe-v1"
	// PathTunnelWS is the WebSocket upgrade path on the tunnel listener.
	PathTunnelWS = "/agent/tunnel"
	// PathEnroll is the one-command enrollment path on the tunnel listener.
	PathEnroll = "/agent/enroll"

	// TransportMTLS identifies a direct mTLS 1.3 + yamux reverse tunnel.
	TransportMTLS = "mtls"
	// TransportWSS identifies an end-to-end mTLS 1.3 + yamux tunnel over WebSocket (wss://).
	TransportWSS = "wss"
)

// ServerEndpoint is a parsed, validated control-plane reverse-tunnel endpoint.
type ServerEndpoint struct {
	Scheme     string // "tls" or "wss"
	Host       string // hostname or IP literal (no brackets)
	Port       string // numeric TCP port
	DialAddr   string // net.JoinHostPort(Host, Port)
	ServerName string // TLS SNI host
	WSPath     string // WebSocket path when Scheme == "wss" (default PathTunnelWS)
	WSURL      string // Canonical wss://host[:port]/path URL (omits default :443)
	EnrollURL  string // Canonical https://.../agent/enroll URL
}

// ParseServerEndpoint validates and parses a control-plane reverse-tunnel endpoint.
// Accepted formats:
//   - tls://host:port (or bare host:port, normalized to tls://)
//   - wss://host[:port][/path] (default port 443, default path /agent/tunnel)
//   - https://host[:port][/path] (normalized to wss:// for tunnel dial; enroll uses https://)
func ParseServerEndpoint(raw string) (ServerEndpoint, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s != raw || containsControlChars(s) {
		return ServerEndpoint{}, fmt.Errorf("%w: server address must be non-empty without whitespace or control characters", ErrInvalidConfig)
	}
	if !strings.Contains(s, "://") {
		s = "tls://" + s
	}

	u, err := url.Parse(s)
	if err != nil {
		return ServerEndpoint{}, fmt.Errorf("%w: malformed server URL", ErrInvalidConfig)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ServerEndpoint{}, fmt.Errorf("%w: server URL must not contain credentials, query, or fragment", ErrInvalidConfig)
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "tls":
		return parseTLSEndpoint(u)
	case "wss", "https":
		return parseWSSEndpoint(u)
	default:
		return ServerEndpoint{}, fmt.Errorf("%w: server URL scheme must be tls:// or wss://", ErrInvalidConfig)
	}
}

func parseTLSEndpoint(u *url.URL) (ServerEndpoint, error) {
	if u.Path != "" && u.Path != "/" {
		return ServerEndpoint{}, fmt.Errorf("%w: tls:// endpoint must not include a path", ErrInvalidConfig)
	}
	host := u.Hostname()
	port := u.Port()
	if host == "" || port == "" {
		return ServerEndpoint{}, fmt.Errorf("%w: tls:// endpoint requires host:port", ErrInvalidConfig)
	}
	if err := validatePortString(port); err != nil {
		return ServerEndpoint{}, err
	}
	dialAddr := net.JoinHostPort(host, port)
	return ServerEndpoint{
		Scheme:     "tls",
		Host:       host,
		Port:       port,
		DialAddr:   dialAddr,
		ServerName: host,
		EnrollURL:  "https://" + dialAddr + PathEnroll,
	}, nil
}

func parseWSSEndpoint(u *url.URL) (ServerEndpoint, error) {
	host := u.Hostname()
	if host == "" {
		return ServerEndpoint{}, fmt.Errorf("%w: wss:// endpoint requires host", ErrInvalidConfig)
	}
	port := u.Port()
	if port == "" {
		port = "443"
	} else if err := validatePortString(port); err != nil {
		return ServerEndpoint{}, err
	}
	wsPath := u.Path
	if wsPath == "" || wsPath == "/" {
		wsPath = PathTunnelWS
	}
	if strings.Contains(wsPath, "..") || strings.Contains(wsPath, "\\") {
		return ServerEndpoint{}, fmt.Errorf("%w: invalid path in server URL", ErrInvalidConfig)
	}
	dialAddr := net.JoinHostPort(host, port)
	enrollPath := deriveEnrollPath(wsPath)
	hostPort := dialAddr
	if port == "443" {
		hostPort = host
		if strings.Contains(host, ":") {
			hostPort = "[" + host + "]"
		}
	}
	return ServerEndpoint{
		Scheme:     "wss",
		Host:       host,
		Port:       port,
		DialAddr:   dialAddr,
		ServerName: host,
		WSPath:     wsPath,
		WSURL:      "wss://" + hostPort + wsPath,
		EnrollURL:  "https://" + hostPort + enrollPath,
	}, nil
}

func deriveEnrollPath(wsPath string) string {
	trimmed := strings.TrimRight(wsPath, "/")
	if strings.HasSuffix(trimmed, "/tunnel") {
		return strings.TrimSuffix(trimmed, "/tunnel") + "/enroll"
	}
	return PathEnroll
}

func validatePortString(port string) error {
	if port == "" || len(port) > 5 || port[0] == '0' {
		return fmt.Errorf("%w: port must be 1..65535", ErrInvalidConfig)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("%w: port must be 1..65535", ErrInvalidConfig)
	}
	return nil
}

func containsControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// ExtractVerifiedAgentIdentity extracts the authoritative agent identity strictly from
// a verified TLS 1.3 mTLS client certificate chain. It rejects:
//   - TLS versions below 1.3
//   - missing verified certificate chains
//   - certificates lacking ExtKeyUsageClientAuth
//   - control-plane certificates (CN == "waygated" or "waygated-tunnel")
//   - missing CN or mismatched DNS SANs (preventing identity spoofing)
func ExtractVerifiedAgentIdentity(cs tls.ConnectionState) (string, error) {
	if cs.Version < tls.VersionTLS13 {
		return "", fmt.Errorf("%w: TLS version 0x%04x below TLS 1.3", pki.ErrUnauthorizedPeer, cs.Version)
	}
	if len(cs.VerifiedChains) == 0 || len(cs.VerifiedChains[0]) == 0 {
		return "", fmt.Errorf("%w: missing verified client certificate chain", pki.ErrUnauthorizedPeer)
	}
	leaf := cs.VerifiedChains[0][0]
	if leaf == nil {
		return "", fmt.Errorf("%w: empty client leaf certificate", pki.ErrUnauthorizedPeer)
	}
	if !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageClientAuth) {
		return "", fmt.Errorf("%w: client certificate lacks ClientAuth EKU", pki.ErrUnauthorizedPeer)
	}
	cn := strings.TrimSpace(leaf.Subject.CommonName)
	if cn == "" || cn != leaf.Subject.CommonName || len(cn) > 128 || containsControlChars(cn) {
		return "", fmt.Errorf("%w: invalid client certificate CN", pki.ErrUnauthorizedPeer)
	}
	if cn == pki.DefaultClientCN || cn == pki.DefaultTunnelServerCN {
		return "", fmt.Errorf("%w: control-plane certificate cannot open an agent reverse tunnel", pki.ErrUnauthorizedPeer)
	}
	if len(leaf.DNSNames) > 0 {
		if len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != cn {
			return "", fmt.Errorf("%w: client certificate SAN does not match CN", pki.ErrUnauthorizedPeer)
		}
	}
	return cn, nil
}
