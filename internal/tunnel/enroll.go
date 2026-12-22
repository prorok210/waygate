package tunnel

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
)

// EnrollRequest is submitted by `waygate-agent join` to POST /agent/enroll on the
// isolated tunnel listener. The agent's private key never leaves the node.
type EnrollRequest struct {
	Token        string `json:"token"`
	CSRPEM       string `json:"csr_pem"`
	NodeName     string `json:"node_name,omitempty"`
	AgentVersion string `json:"agent_version,omitempty"`
	DetectedIPv4 string `json:"detected_ipv4,omitempty"`
	DetectedIPv6 string `json:"detected_ipv6,omitempty"`
}

// EnrollResponse is returned (201 Created) by POST /agent/enroll after atomically
// consuming the join token, creating the reverse node, and signing the CSR.
type EnrollResponse struct {
	NodeID      int64  `json:"node_id"`
	NodeName    string `json:"node_name"`
	AgentID     string `json:"agent_id"`
	CACertPEM   string `json:"ca_cert_pem"`
	NodeCertPEM string `json:"node_cert_pem"`
}

// EnrollClientConfig configures client-side one-command node enrollment.
type EnrollClientConfig struct {
	ServerAddr   string
	Token        string
	CASHA256     string
	NodeName     string
	AgentVersion string
	DetectedIPv4 string
	DetectedIPv6 string
	OuterRootCAs *x509.CertPool
	Timeout      time.Duration
}

// EnrollResult contains the verified certificate bundle and locally generated private key.
type EnrollResult struct {
	NodeID      int64
	NodeName    string
	AgentID     string
	CACertPEM   []byte
	NodeCertPEM []byte
	NodeKeyPEM  []byte
}

// Enroll generates an ECDSA P-256 keypair and CSR locally, posts the CSR with the
// one-time join token over CA-fingerprint-pinned TLS 1.3, and verifies the returned
// CA and leaf certificates before returning them.
func Enroll(ctx context.Context, cfg EnrollClientConfig) (*EnrollResult, error) {
	ep, normFP, err := validateEnrollClientConfig(cfg)
	if err != nil {
		return nil, err
	}

	// SignNodeClientCSR ignores the CSR Subject CN and assigns an authoritative agent_id,
	// so use a fixed valid CSR CN rather than raw NodeName / OS hostname (which may contain spaces or Unicode).
	csrPEM, keyPEM, err := pki.GenerateCSR("waygate-node-enroll")
	if err != nil {
		return nil, fmt.Errorf("tunnel: generate local CSR: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			crypto.SecureZero(keyPEM)
		}
	}()

	payload, err := json.Marshal(EnrollRequest{
		Token:        strings.TrimSpace(cfg.Token),
		CSRPEM:       string(csrPEM),
		NodeName:     strings.TrimSpace(cfg.NodeName),
		AgentVersion: strings.TrimSpace(cfg.AgentVersion),
		DetectedIPv4: strings.TrimSpace(cfg.DetectedIPv4),
		DetectedIPv6: strings.TrimSpace(cfg.DetectedIPv6),
	})
	if err != nil {
		return nil, fmt.Errorf("tunnel: encode enroll request: %w", err)
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	enrollResp, err := postEnrollRequest(ctx, ep, normFP, cfg.OuterRootCAs, payload, timeout)
	if err != nil {
		return nil, err
	}

	caPEM := []byte(enrollResp.CACertPEM)
	nodeCertPEM := []byte(enrollResp.NodeCertPEM)
	if _, err := pki.VerifyEnrolledBundle(caPEM, nodeCertPEM, keyPEM, normFP, time.Now().UTC()); err != nil {
		return nil, fmt.Errorf("tunnel: verify enrolled certificate bundle: %w", err)
	}

	ok = true
	return &EnrollResult{
		NodeID:      enrollResp.NodeID,
		NodeName:    enrollResp.NodeName,
		AgentID:     enrollResp.AgentID,
		CACertPEM:   caPEM,
		NodeCertPEM: nodeCertPEM,
		NodeKeyPEM:  keyPEM,
	}, nil
}

func validateEnrollClientConfig(cfg EnrollClientConfig) (ServerEndpoint, string, error) {
	ep, err := ParseServerEndpoint(cfg.ServerAddr)
	if err != nil {
		return ServerEndpoint{}, "", err
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" || containsControlChars(token) {
		return ServerEndpoint{}, "", fmt.Errorf("%w: join token is required", ErrInvalidConfig)
	}
	normFP, err := pki.NormalizeSHA256Fingerprint(cfg.CASHA256)
	if err != nil {
		return ServerEndpoint{}, "", err
	}
	return ep, normFP, nil
}

func postEnrollRequest(
	ctx context.Context,
	ep ServerEndpoint,
	expectedCASHA256 string,
	outerRootCAs *x509.CertPool,
	payload []byte,
	timeout time.Duration,
) (*EnrollResponse, error) {
	tlsCfg := buildEnrollTLSConfig(ep, expectedCASHA256, outerRootCAs)

	transport := &http.Transport{
		Proxy:               nil,
		TLSClientConfig:     tlsCfg,
		TLSHandshakeTimeout: min(timeout, DefaultHandshakeTimeout),
		DialContext: (&net.Dialer{
			Timeout: min(timeout, DefaultHandshakeTimeout),
		}).DialContext,
	}
	defer transport.CloseIdleConnections()

	httpClient := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not allowed during agent enrollment")
		},
	}

	wireBody := payload
	if ep.Scheme == "wss" {
		// Behind an L7 TLS proxy (wss://), authenticate waygated's pinned internal CA and
		// tunnel server certificate via GET /agent/enroll first, then encrypt the join token
		// payload end-to-end before sending POST /agent/enroll so neither a rogue proxy nor
		// an honest-but-curious TLS terminator can ever see WAYGATE_JOIN_TOKEN.
		sealedBody, err := prepareEncryptedWSSEnrollBody(ctx, httpClient, ep.EnrollURL, expectedCASHA256, payload)
		if err != nil {
			return nil, err
		}
		wireBody = sealedBody
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.EnrollURL, bytes.NewReader(wireBody))
	if err != nil {
		return nil, fmt.Errorf("tunnel: build enroll request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tunnel: enrollment request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return nil, fmt.Errorf("tunnel: read enrollment response: %w", err)
	}
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return nil, parseEnrollError(resp.StatusCode, body)
	}

	var out EnrollResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("tunnel: decode enrollment response: %w", err)
	}
	if out.NodeID <= 0 || strings.TrimSpace(out.AgentID) == "" || strings.TrimSpace(out.CACertPEM) == "" || strings.TrimSpace(out.NodeCertPEM) == "" {
		return nil, errors.New("tunnel: incomplete enrollment response from server")
	}
	return &out, nil
}

func buildEnrollTLSConfig(ep ServerEndpoint, expectedCASHA256 string, outerRootCAs *x509.CertPool) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		ServerName:             ep.ServerName,
		SessionTicketsDisabled: true,
		//nolint:gosec // G402: VerifyConnection enforces strict X.509 verification (strict CA pin for tls://; outer CA + E2E CA-pinned encryption for wss://).
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			rawCerts := make([][]byte, len(cs.PeerCertificates))
			for i, c := range cs.PeerCertificates {
				rawCerts[i] = c.Raw
			}
			if ep.Scheme == "tls" {
				// Direct tls:// enrollment MUST match the pinned --ca-sha256 strictly (zero SystemCertPool fallback).
				return pki.VerifyStrictPinnedEnrollmentChain(rawCerts, ep.ServerName, expectedCASHA256, time.Now().UTC())
			}
			_, err := pki.VerifyPinnedEnrollmentChainWithRoots(rawCerts, ep.ServerName, expectedCASHA256, outerRootCAs, time.Now().UTC())
			return err
		},
	}
}

func prepareEncryptedWSSEnrollBody(
	ctx context.Context,
	httpClient *http.Client,
	enrollURL, expectedCASHA256 string,
	plaintextPayload []byte,
) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, enrollURL, nil)
	if err != nil {
		return nil, fmt.Errorf("tunnel: build enroll key-discovery request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tunnel: enroll key-discovery failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if err != nil {
		return nil, fmt.Errorf("tunnel: read enroll key-discovery response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, parseEnrollError(resp.StatusCode, body)
	}
	var info EnrollInfoResponse
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("tunnel: decode enroll key-discovery response: %w", err)
	}
	_, serverPub, err := pki.VerifyEnrollmentCertBundle([]byte(info.CACertPEM), []byte(info.EnrollCertPEM), expectedCASHA256, time.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("tunnel: verify server enrollment certificate before sending token: %w", err)
	}
	env, err := SealEnrollRequest(plaintextPayload, serverPub, expectedCASHA256)
	if err != nil {
		return nil, err
	}
	return json.Marshal(encryptedEnrollRequestWire{EncryptedEnvelope: env})
}

func parseEnrollError(statusCode int, body []byte) error {
	var errEnv struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &errEnv) == nil && errEnv.Error != "" {
		return fmt.Errorf("tunnel: enrollment rejected (HTTP %d %s): %s", statusCode, errEnv.Code, errEnv.Error)
	}
	return fmt.Errorf("tunnel: enrollment rejected (HTTP %d)", statusCode)
}
