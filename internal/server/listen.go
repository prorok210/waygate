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
	// ErrUnsafeListenAddr indicates a malformed or disallowed Admin/UI bind address.
	ErrUnsafeListenAddr = errors.New("server: unsafe admin listen address")
)

// NormalizeAdminListenAddr defaults an empty address to DefaultAdminListenAddr
// and validates it fail-closed via ValidateAdminListenAddr.
func NormalizeAdminListenAddr(addr string) (string, error) {
	if hasStrictControlChars(addr) {
		return "", fmt.Errorf("%w: listen address must not contain control characters", ErrUnsafeListenAddr)
	}
	trimmed := strings.Trim(addr, " ")
	if trimmed == "" {
		trimmed = DefaultAdminListenAddr
	}
	if err := ValidateAdminListenAddr(trimmed); err != nil {
		return "", err
	}
	return trimmed, nil
}

// ValidateAdminListenAddr validates the Admin/UI HTTP server bind address fail-closed.
// Wildcard binds (:port, 0.0.0.0:port, [::]:port) and any valid literal IPv4/IPv6
// address (loopback, RFC 1918, ULA, CGNAT, or public) with a strict TCP port (1..65535)
// are permitted. Control characters, surrounding whitespace, invalid ports, hostnames,
// scoped IP zones, bracketed IPv4, link-local, and multicast addresses are rejected.
func ValidateAdminListenAddr(addr string) error {
	if addr == "" || strings.TrimSpace(addr) != addr || hasStrictControlChars(addr) {
		return fmt.Errorf("%w: listen address must be non-empty without surrounding whitespace or control characters", ErrUnsafeListenAddr)
	}
	if strings.ContainsAny(addr, " \t\r\n/\\@?#") {
		return fmt.Errorf("%w: invalid characters in listen address", ErrUnsafeListenAddr)
	}

	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%w: must be host:port or :port", ErrUnsafeListenAddr)
	}
	if err := validatePortString(portStr); err != nil {
		return fmt.Errorf("%w: %w", ErrUnsafeListenAddr, err)
	}
	if host == "" {
		if strings.HasPrefix(addr, "[") {
			return fmt.Errorf("%w: empty bracketed host is invalid", ErrUnsafeListenAddr)
		}
		return nil
	}
	if strings.ContainsRune(host, '%') {
		return fmt.Errorf("%w: scoped IP zones are forbidden", ErrUnsafeListenAddr)
	}
	return validateAdminBindIP(addr, host)
}

func validateAdminBindIP(rawAddr, host string) error {
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsValid() {
		return fmt.Errorf("%w: bind host must be a literal IP address or empty wildcard", ErrUnsafeListenAddr)
	}
	if ip.Is4() && strings.HasPrefix(rawAddr, "[") {
		return fmt.Errorf("%w: IPv4 literal must not be bracketed", ErrUnsafeListenAddr)
	}
	unmapped := ip.Unmap()
	if unmapped.IsMulticast() || unmapped.IsLinkLocalUnicast() || unmapped.IsLinkLocalMulticast() || unmapped.IsInterfaceLocalMulticast() {
		return fmt.Errorf("%w: multicast or link-local bind address is forbidden", ErrUnsafeListenAddr)
	}
	return nil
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
