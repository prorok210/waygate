package certs

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

// MirrorKeyAAD is the authenticated encryption AAD for subscription_mirrors.key_pem_enc.
const MirrorKeyAAD = "subscription_mirrors.key_pem"

// MirrorIssueInput carries all resolved prerequisites to issue or renew a subscription mirror certificate.
type MirrorIssueInput struct {
	Mirror            store.SubscriptionMirror
	TXTProvider       ipmgmt.TXTRecordProvider
	ALPNClient        ALPNChallengeAgent
	HAProxyMirrorPort int
	IssueTimeout      time.Duration
}

// SealedMirrorCert holds a freshly issued mirror certificate chain, encrypted private key, and metadata.
type SealedMirrorCert struct {
	CertPEM     string
	KeyPEMEnc   []byte
	NotAfter    time.Time
	Issuer      string
	Fingerprint string
}

// IsMirrorACMETLSMode reports whether tlsMode uses centralized automated ACME certificates.
func IsMirrorACMETLSMode(tlsMode string) bool {
	return tlsMode == store.MirrorTLSModeACMEDNS01 || tlsMode == store.MirrorTLSModeACMEALPN01
}

// BuildMirrorIssueRequest constructs an ACME IssueRequest for a subscription mirror using
// either DNS-01 (via TXTProvider) or TLS-ALPN-01 (via ALPNClient on :443).
func BuildMirrorIssueRequest(in MirrorIssueInput) (IssueRequest, error) {
	mir := in.Mirror
	req := IssueRequest{
		Domain:   mir.Domain,
		Provider: mir.ACMEProvider,
		Email:    mir.ACMEEmail,
	}
	switch mir.TLSMode {
	case store.MirrorTLSModeACMEDNS01:
		if in.TXTProvider == nil {
			return IssueRequest{}, fmt.Errorf("%w: TXT DNS provider is required for acme_dns01", ErrInvalidConfig)
		}
		req.Mode = ModeDNS01
		req.DNSProvider = in.TXTProvider
		req.DNSZoneID = strings.TrimSpace(mir.DNSZoneID)
		return req, nil

	case store.MirrorTLSModeACMEALPN01:
		if mir.ListenPort != defaultPublicHTTPSPort {
			return IssueRequest{}, fmt.Errorf("%w: tls_mode %q requires listen_port 443", ErrInvalidConfig, mir.TLSMode)
		}
		if in.ALPNClient == nil {
			return IssueRequest{}, fmt.Errorf("%w: agent ALPN client is required for acme_alpn01", ErrInvalidConfig)
		}
		haPort := in.HAProxyMirrorPort
		if haPort <= 0 {
			haPort = proto.DefaultHAProxyMirrorLoopbackPort
		}
		req.Mode = ModeTLSALPN01
		req.InstallALPNChallenge = func(callCtx context.Context, domain, certPEM, keyPEM string, ttlSec int) error {
			_, cerr := in.ALPNClient.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
				Domain:            domain,
				Action:            proto.ACMEChallengeActionSet,
				ListenMode:        mir.ListenMode,
				ListenPort:        mir.ListenPort,
				CertPEM:           certPEM,
				KeyPEM:            keyPEM,
				TTLSec:            ttlSec,
				HAProxyMirrorPort: haPort,
			})
			return cerr
		}
		req.ClearALPNChallenge = func(callCtx context.Context, domain string) error {
			_, cerr := in.ALPNClient.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
				Domain:            domain,
				Action:            proto.ACMEChallengeActionClear,
				ListenMode:        mir.ListenMode,
				ListenPort:        mir.ListenPort,
				HAProxyMirrorPort: haPort,
			})
			return cerr
		}
		return req, nil

	default:
		return IssueRequest{}, fmt.Errorf("%w: mirror %d does not use ACME TLS", ErrInvalidConfig, mir.ID)
	}
}

// IssueAndSealMirrorCert runs ACME issuance under IssueTimeout, seals the leaf private key
// with MirrorKeyAAD, and zeroes plaintext key bytes in place.
func IssueAndSealMirrorCert(
	ctx context.Context,
	issuer Issuer,
	box *crypto.Box,
	in MirrorIssueInput,
) (*SealedMirrorCert, error) {
	if issuer == nil {
		return nil, fmt.Errorf("%w: ACME manager is not configured", ErrInvalidConfig)
	}
	req, err := BuildMirrorIssueRequest(in)
	if err != nil {
		return nil, err
	}

	issueCtx := ctx
	var cancel context.CancelFunc
	if in.IssueTimeout > 0 {
		issueCtx, cancel = context.WithTimeout(ctx, in.IssueTimeout)
		defer cancel()
	}

	issued, err := issuer.Issue(issueCtx, req)
	if err != nil {
		return nil, err
	}
	defer issued.ZeroKey()

	var encKey []byte
	if in.Mirror.ID > 0 {
		encKey, err = SealPrivateKeyV2(box, issued.KeyPEM, store.AADMirrorKeyPEM(in.Mirror.ID))
	} else {
		encKey, err = SealPrivateKey(box, issued.KeyPEM, MirrorKeyAAD)
	}
	issued.ZeroKey()
	if err != nil {
		return nil, fmt.Errorf("encrypt renewed mirror key: %w", err)
	}
	return &SealedMirrorCert{
		CertPEM:     issued.CertPEM,
		KeyPEMEnc:   encKey,
		NotAfter:    issued.NotAfter,
		Issuer:      issued.Issuer,
		Fingerprint: issued.Fingerprint,
	}, nil
}
