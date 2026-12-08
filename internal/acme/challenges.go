package acme

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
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

	if m.dnsWaitHook != nil {
		if err := m.dnsWaitHook(ctx, txtName, digest); err != nil {
			return fmt.Errorf("acme dns-01 propagation check: %w", err)
		}
	} else if m.dnsPropWait > 0 {
		timer := time.NewTimer(m.dnsPropWait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}

	if _, err := client.Accept(ctx, chall); err != nil {
		return formatACMEError("accept dns-01 challenge", err)
	}
	if _, err := client.WaitAuthorization(ctx, authzURI); err != nil {
		return formatACMEError("wait dns-01 authorization", err)
	}
	return nil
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
