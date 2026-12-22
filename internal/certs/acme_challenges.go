package certs

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	xacme "golang.org/x/crypto/acme"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
)

func (m *Manager) satisfyAuthorization(
	ctx context.Context,
	client *xacme.Client,
	authzURL string,
	req IssueRequest,
) error {
	authz, err := client.GetAuthorization(ctx, authzURL)
	if err != nil {
		return formatACMEError("get authorization", err)
	}
	if authz == nil {
		return errors.New("acme: CA returned nil authorization")
	}
	if authz.Status == xacme.StatusValid {
		return nil
	}

	chall, err := findChallenge(authz.Challenges, req.Mode)
	if err != nil {
		return err
	}

	switch req.Mode {
	case ModeDNS01:
		return m.solveDNS01(ctx, client, authz.URI, chall, req)
	case ModeTLSALPN01:
		return m.solveTLSALPN01(ctx, client, authz.URI, chall, req)
	default:
		return fmt.Errorf("%w: unsupported challenge mode %q", ErrInvalidConfig, req.Mode)
	}
}

func findChallenge(challs []*xacme.Challenge, challengeType string) (*xacme.Challenge, error) {
	for _, c := range challs {
		if c != nil && c.Type == challengeType {
			return c, nil
		}
	}
	return nil, fmt.Errorf("acme: CA did not offer %s challenge", challengeType)
}

func (m *Manager) solveDNS01(
	ctx context.Context,
	client *xacme.Client,
	authzURI string,
	chall *xacme.Challenge,
	req IssueRequest,
) error {
	digest, err := client.DNS01ChallengeRecord(chall.Token)
	if err != nil {
		return formatACMEError("compute dns-01 record", err)
	}

	txtName := "_acme-challenge." + req.Domain
	zoneID := strings.TrimSpace(req.DNSZoneID)
	if _, err := req.DNSProvider.UpsertTXTRecord(ctx, ipmgmt.TXTUpsertRequest{
		ZoneID:  zoneID,
		Name:    txtName,
		Content: digest,
		TTL:     120,
	}); err != nil {
		return fmt.Errorf("acme dns-01 upsert TXT %s: %w", txtName, err)
	}

	// Always remove the temporary challenge TXT record even on validation error or cancellation.
	defer func() {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultCleanupTimeout)
		defer cancel()
		_ = req.DNSProvider.DeleteTXTRecord(cleanCtx, ipmgmt.TXTDeleteRequest{
			ZoneID:  zoneID,
			Name:    txtName,
			Content: digest,
		})
	}()

	if err := m.waitDNS01Propagation(ctx, txtName, digest); err != nil {
		return err
	}

	if _, err := client.Accept(ctx, chall); err != nil {
		return formatACMEError("accept dns-01 challenge", err)
	}
	if _, err := client.WaitAuthorization(ctx, authzURI); err != nil {
		return formatACMEError("wait dns-01 authorization", err)
	}
	return nil
}

func (m *Manager) waitDNS01Propagation(ctx context.Context, fqdn, digest string) error {
	if m.dnsWaitHook != nil {
		if err := m.dnsWaitHook(ctx, fqdn, digest); err != nil {
			return fmt.Errorf("acme dns-01 propagation check: %w", err)
		}
		return nil
	}
	if m.dnsChecker != nil || m.dnsLookupTXT != nil {
		return m.pollDNS01Propagation(ctx, fqdn, digest)
	}
	if m.dnsPropWait > 0 {
		return sleepWithContext(ctx, m.dnsPropWait)
	}
	return nil
}

func (m *Manager) effectiveDNSPropParams() (timeout, interval, fallbackWait time.Duration) {
	timeout = m.dnsPropTimeout
	if timeout <= 0 {
		timeout = defaultDNSPropTimeout
	}
	interval = m.dnsPropInterval
	if interval <= 0 {
		interval = defaultDNSPropInterval
	}
	fallbackWait = m.dnsPropFallbackWait
	if fallbackWait <= 0 || fallbackWait > timeout {
		fallbackWait = min(defaultDNSPropFallbackWait, timeout)
	}
	return timeout, interval, fallbackWait
}

func (m *Manager) pollDNS01Propagation(ctx context.Context, fqdn, digest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timeout, interval, fallbackWait := m.effectiveDNSPropParams()
	started := m.clock()
	deadline := started.Add(timeout)

	// Brief initial pause so fast DNS providers can publish before the first authoritative poll.
	if err := sleepWithContext(ctx, min(interval, timeout/2)); err != nil {
		return err
	}

	resolverReachable := false
	for {
		found, reachable, err := m.probeDNSTXT(ctx, fqdn, digest, deadline)
		if err != nil {
			return err
		}
		if found {
			return sleepWithContext(ctx, m.dnsPropWait)
		}
		resolverReachable = resolverReachable || reachable

		waitFor, fallback, timedOut := nextDNSPropWait(
			m.clock(), started, deadline, interval, fallbackWait, resolverReachable,
		)
		if fallback {
			return nil
		}
		if timedOut {
			return fmt.Errorf(
				"%w for %s after %s: expected TXT record not observed on authoritative DNS",
				ErrDNSPropagationTimeout,
				fqdn,
				timeout.Round(time.Millisecond),
			)
		}
		if err := sleepWithContext(ctx, waitFor); err != nil {
			return err
		}
	}
}

func (m *Manager) probeDNSTXT(
	ctx context.Context,
	fqdn, digest string,
	deadline time.Time,
) (found bool, reachable bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	remaining := deadline.Sub(m.clock())
	if remaining <= 0 {
		return false, false, nil
	}
	lookupTimeout := m.dnsLookupTimeout
	if lookupTimeout <= 0 {
		lookupTimeout = defaultDNSLookupTimeout
	}
	lookupCtx, cancel := context.WithTimeout(ctx, min(lookupTimeout, remaining))
	defer cancel()

	if m.dnsLookupTXT != nil {
		txts, lookupErr := m.dnsLookupTXT(lookupCtx, fqdn)
		if ctx.Err() != nil {
			return false, false, ctx.Err()
		}
		if lookupErr == nil {
			return containsTXTDigest(txts, digest), true, nil
		}
		if isDNSNotFound(lookupErr) {
			return false, true, nil
		}
		return false, false, nil
	}

	if m.dnsChecker != nil {
		propagated, nsReachable, checkErr := m.dnsChecker.CheckTXTPropagation(lookupCtx, fqdn, digest)
		if ctx.Err() != nil {
			return false, false, ctx.Err()
		}
		if checkErr != nil {
			if lookupCtx.Err() != nil || errors.Is(checkErr, context.DeadlineExceeded) {
				return false, nsReachable, nil
			}
			return false, nsReachable, checkErr
		}
		return propagated, nsReachable, nil
	}
	return false, false, nil
}

func nextDNSPropWait(
	now, started, deadline time.Time,
	interval, fallbackWait time.Duration,
	resolverReachable bool,
) (waitFor time.Duration, fallback bool, timedOut bool) {
	elapsed := now.Sub(started)
	if !resolverReachable && elapsed >= fallbackWait {
		return 0, true, false
	}
	remaining := deadline.Sub(now)
	if remaining <= 0 {
		if !resolverReachable {
			return 0, true, false
		}
		return 0, false, true
	}
	waitFor = min(interval, remaining)
	if !resolverReachable {
		if untilFallback := fallbackWait - elapsed; untilFallback > 0 && untilFallback < waitFor {
			waitFor = untilFallback
		}
	}
	return waitFor, false, false
}

func containsTXTDigest(records []string, digest string) bool {
	for _, rec := range records {
		if strings.TrimSpace(rec) == digest {
			return true
		}
	}
	return false
}

func isDNSNotFound(err error) bool {
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (m *Manager) solveTLSALPN01(
	ctx context.Context,
	client *xacme.Client,
	authzURI string,
	chall *xacme.Challenge,
	req IssueRequest,
) error {
	tlsCert, err := client.TLSALPN01ChallengeCert(chall.Token, req.Domain)
	if err != nil {
		return formatACMEError("generate tls-alpn-01 cert", err)
	}

	certPEM, keyPEM, err := encodeChallengeCertPEM(tlsCert)
	if err != nil {
		return err
	}

	if err := req.InstallALPNChallenge(ctx, req.Domain, certPEM, keyPEM, m.challengeTTLSec); err != nil {
		return fmt.Errorf("acme tls-alpn-01 install challenge cert: %w", err)
	}

	defer func() {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultCleanupTimeout)
		defer cancel()
		_ = req.ClearALPNChallenge(cleanCtx, req.Domain)
	}()

	if _, err := client.Accept(ctx, chall); err != nil {
		return formatACMEError("accept tls-alpn-01 challenge", err)
	}
	if _, err := client.WaitAuthorization(ctx, authzURI); err != nil {
		return formatACMEError("wait tls-alpn-01 authorization", err)
	}
	return nil
}

func encodeChallengeCertPEM(cert tls.Certificate) (string, string, error) {
	if len(cert.Certificate) == 0 || cert.PrivateKey == nil {
		return "", "", errors.New("acme: incomplete TLS-ALPN-01 challenge certificate")
	}

	var certBuf bytes.Buffer
	for _, der := range cert.Certificate {
		if err := pem.Encode(&certBuf, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
			return "", "", fmt.Errorf("acme: encode challenge cert PEM: %w", err)
		}
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return "", "", fmt.Errorf("acme: marshal challenge private key: %w", err)
	}
	defer crypto.SecureZero(keyDER)

	var keyBuf bytes.Buffer
	if err := pem.Encode(&keyBuf, &pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}); err != nil {
		return "", "", fmt.Errorf("acme: encode challenge private key PEM: %w", err)
	}
	return certBuf.String(), keyBuf.String(), nil
}
