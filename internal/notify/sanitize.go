package notify

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

const redactedToken = "[REDACTED]"

var botPathRegex = regexp.MustCompile(`/bot[^/\s"'<>]+`)

func validateBotToken(token string) error {
	if token == "" {
		return errors.New("telegram bot token is required")
	}
	for i := 0; i < len(token); i++ {
		ch := token[i]
		if ch <= 0x20 || ch >= 0x7f {
			return errors.New("telegram bot token contains invalid whitespace or control character")
		}
		switch ch {
		case '/', '\\', '?', '#', '@', '%', '&', '"', '\'':
			return errors.New("telegram bot token contains disallowed URL character")
		}
	}
	return nil
}

func validateBaseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("invalid telegram base URL")
	}
	if u.User != nil {
		return "", errors.New("telegram base URL must not contain userinfo")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("telegram base URL must not contain query or fragment")
	}
	host := u.Hostname()
	if host == "" {
		return "", errors.New("telegram base URL must include a host")
	}
	switch u.Scheme {
	case "https":
		// Permitted for production and TLS test servers.
	case "http":
		if !isLoopbackHost(host) {
			return "", errors.New("telegram base URL requires https for non-loopback hosts")
		}
	default:
		return "", fmt.Errorf("unsupported telegram base URL scheme %q", u.Scheme)
	}
	cleaned := strings.TrimRight(u.String(), "/")
	return cleaned, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return addr.IsLoopback()
}

// sanitizeString strips any representation of token and /bot<secret> URL paths from s.
func sanitizeString(s, token string) string {
	if s == "" {
		return ""
	}
	if token != "" {
		s = strings.ReplaceAll(s, token, redactedToken)
		if pe := url.PathEscape(token); pe != "" && pe != token {
			s = strings.ReplaceAll(s, pe, redactedToken)
		}
		if qe := url.QueryEscape(token); qe != "" && qe != token {
			s = strings.ReplaceAll(s, qe, redactedToken)
		}
	}
	s = botPathRegex.ReplaceAllString(s, "/bot"+redactedToken)
	return s
}

// sanitizeError converts err into a fresh error guaranteed not to contain the bot token
// or wrap a *url.Error holding the full secret-bearing URL.
func sanitizeError(op string, err error, token string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("telegram %s: %w", op, context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("telegram %s: %w", op, context.DeadlineExceeded)
	}

	var msg string
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		msg = sanitizeString(urlErr.Err.Error(), token)
	} else {
		msg = sanitizeString(err.Error(), token)
	}
	if msg == "" {
		msg = "request failed"
	}
	return fmt.Errorf("telegram %s: %s", op, msg)
}
