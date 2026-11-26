package server

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultAdminListenAddr is the fail-closed default bind address for the Admin/UI HTTP server.
	DefaultAdminListenAddr = "127.0.0.1:8090"

	defaultReadHeaderTimeout = 10 * time.Second
	defaultReadTimeout       = 30 * time.Second
	defaultWriteTimeout      = 60 * time.Second
	defaultIdleTimeout       = 120 * time.Second
	defaultMaxHeaderBytes    = 64 * 1024
)

var (
	// ErrUnsafeListenAddr indicates an Admin/UI bind address outside allowed loopback/overlay ranges.
	ErrUnsafeListenAddr = errors.New("server: unsafe admin listen address")

	allowedAdminPrefixes = []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),    // IPv4 loopback
		netip.MustParsePrefix("::1/128"),        // IPv6 loopback
		netip.MustParsePrefix("10.0.0.0/8"),     // RFC 1918 (WireGuard/private overlay)
		netip.MustParsePrefix("172.16.0.0/12"),  // RFC 1918 (WireGuard/private overlay)
		netip.MustParsePrefix("192.168.0.0/16"), // RFC 1918 (WireGuard/private overlay)
		netip.MustParsePrefix("fc00::/7"),       // IPv6 ULA (WireGuard/private overlay)
	}
)

// NormalizeAdminListenAddr defaults an empty address to DefaultAdminListenAddr
// and validates it fail-closed via ValidateAdminListenAddr.
func NormalizeAdminListenAddr(addr string) (string, error) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		trimmed = DefaultAdminListenAddr
	}
	if err := ValidateAdminListenAddr(trimmed); err != nil {
		return "", err
	}
	return trimmed, nil
}

// ValidateAdminListenAddr strictly enforces that the Admin/UI HTTP server binds ONLY
// to loopback (127.0.0.0/8, ::1) or private/overlay RFC 1918 / ULA (fc00::/7) IP addresses.
// Wildcard binds (0.0.0.0, ::, empty host), hostnames, link-local, CGNAT, multicast,
// and public IPs are rejected fail-closed.
func ValidateAdminListenAddr(addr string) error {
	if addr == "" || strings.TrimSpace(addr) != addr {
		return fmt.Errorf("%w: listen address must be non-empty without surrounding whitespace", ErrUnsafeListenAddr)
	}
	if strings.ContainsAny(addr, " \t\r\n/\\@?#") {
		return fmt.Errorf("%w: invalid characters in listen address", ErrUnsafeListenAddr)
	}

	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%w: must be host:port", ErrUnsafeListenAddr)
	}
	if host == "" {
		return fmt.Errorf("%w: wildcard empty host is forbidden", ErrUnsafeListenAddr)
	}
	if err := validatePortString(portStr); err != nil {
		return fmt.Errorf("%w: %w", ErrUnsafeListenAddr, err)
	}
	if strings.ContainsRune(host, '%') {
		return fmt.Errorf("%w: scoped IP zones are forbidden", ErrUnsafeListenAddr)
	}
	return validateAdminBindIP(host)
}

func validateAdminBindIP(host string) error {
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsValid() {
		return fmt.Errorf("%w: bind host must be an explicit loopback or RFC1918/ULA IP literal", ErrUnsafeListenAddr)
	}
	unmapped := ip.Unmap()
	if unmapped.IsUnspecified() || unmapped.IsMulticast() || unmapped.IsLinkLocalUnicast() || unmapped.IsLinkLocalMulticast() {
		return fmt.Errorf("%w: wildcard, multicast, or link-local bind address is forbidden", ErrUnsafeListenAddr)
	}
	for _, pfx := range allowedAdminPrefixes {
		if pfx.Contains(unmapped) {
			return nil
		}
	}
	return fmt.Errorf("%w: admin listener must bind only to loopback or RFC 1918 / ULA address", ErrUnsafeListenAddr)
}

// NewHTTPServer constructs a hardened *http.Server bound to a validated Admin listen address.
func NewHTTPServer(listenAddr string, handler http.Handler) (*http.Server, error) {
	if handler == nil {
		return nil, errors.New("server: handler is required")
	}
	normalized, err := NormalizeAdminListenAddr(listenAddr)
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Addr:              normalized,
		Handler:           handler,
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		WriteTimeout:      defaultWriteTimeout,
		IdleTimeout:       defaultIdleTimeout,
		MaxHeaderBytes:    defaultMaxHeaderBytes,
	}, nil
}

func validatePortString(portStr string) error {
	if portStr == "" || len(portStr) > 5 {
		return errors.New("invalid port")
	}
	if portStr[0] == '0' {
		return errors.New("port must not have leading zeros")
	}
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return errors.New("port must be numeric")
		}
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("port out of range 1..65535")
	}
	return nil
}
