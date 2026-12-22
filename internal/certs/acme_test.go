package certs

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	xacme "golang.org/x/crypto/acme"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

type memTXTProvider struct {
	mu               sync.Mutex
	records          map[string]string
	upsertCalls      int
	deleteCalls      int
	lastUpsertZoneID string
	lastDeleteZoneID string
}

func newMemTXTProvider() *memTXTProvider {
	return &memTXTProvider{records: make(map[string]string)}
}

func (m *memTXTProvider) Kind() string                             { return "mem-txt" }
func (m *memTXTProvider) ValidateConfig(_ map[string]string) error { return nil }
func (m *memTXTProvider) Capabilities() ipmgmt.Capabilities {
	return ipmgmt.Capabilities{CanManageDNS: true, CanManageTXT: true}
}

func (m *memTXTProvider) UpdateRecords(_ context.Context, _ ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error) {
	return nil, nil
}

func (m *memTXTProvider) UpsertTXTRecord(_ context.Context, req ipmgmt.TXTUpsertRequest) (ipmgmt.TXTRecordChange, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.upsertCalls++
	m.lastUpsertZoneID = req.ZoneID
	m.records[req.Name] = req.Content
	return ipmgmt.TXTRecordChange{ZoneID: req.ZoneID, RecordID: "txt-1", Name: req.Name, Content: req.Content, TTL: 120, Created: true}, nil
}

func (m *memTXTProvider) DeleteTXTRecord(_ context.Context, req ipmgmt.TXTDeleteRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteCalls++
	m.lastDeleteZoneID = req.ZoneID
	if req.Content == "" || m.records[req.Name] == req.Content {
		delete(m.records, req.Name)
	}
	return nil
}

type mockACMEServer struct {
	t          *testing.T
	srv        *httptest.Server
	caCert     *x509.Certificate
	caKey      *ecdsa.PrivateKey
	nonceSeq   atomic.Int64
	newAcctCnt atomic.Int64

	mu            sync.Mutex
	orderStatus   string
	authzStatus   string
	dnsStatus     string
	alpnStatus    string
	failChallenge bool
	lastCertPEM   string
	onAcceptDNS   func(domain, token string) error
	onAcceptALPN  func(domain, token string) error
	domain        string
	dnsToken      string
	alpnToken     string
}

func newMockACMEServer(t *testing.T) *mockACMEServer {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Mock ACME Test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	require.NoError(t, err)
	caCert, err := x509.ParseCertificate(caDER)
	require.NoError(t, err)

	m := &mockACMEServer{
		t:           t,
		caCert:      caCert,
		caKey:       caKey,
		orderStatus: xacme.StatusPending,
		authzStatus: xacme.StatusPending,
		dnsStatus:   xacme.StatusPending,
		alpnStatus:  xacme.StatusPending,
		dnsToken:    "tok-dns-01-sample",
		alpnToken:   "tok-alpn-01-sample",
	}
	m.srv = httptest.NewTLSServer(http.HandlerFunc(m.handle))
	t.Cleanup(m.srv.Close)
	return m
}

func decodeJWSBody(r *http.Request, dst any) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if len(raw) == 0 || dst == nil {
		return nil
	}
	var env struct {
		Payload string `json:"payload"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Payload == "" {
		return nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(env.Payload)
	if err != nil {
		return err
	}
	return json.Unmarshal(decoded, dst)
}

func (m *mockACMEServer) nextNonce() string {
	return fmt.Sprintf("nonce-%d", m.nonceSeq.Add(1))
}

func (m *mockACMEServer) writeJSON(w http.ResponseWriter, code int, v any, extraHeaders ...string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Replay-Nonce", m.nextNonce())
	for i := 0; i+1 < len(extraHeaders); i += 2 {
		w.Header().Set(extraHeaders[i], extraHeaders[i+1])
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (m *mockACMEServer) handle(w http.ResponseWriter, r *http.Request) {
	base := m.srv.URL
	switch r.URL.Path {
	case "/directory":
		m.writeJSON(w, http.StatusOK, map[string]any{
			"newNonce":   base + "/new-nonce",
			"newAccount": base + "/new-account",
			"newOrder":   base + "/new-order",
			"revokeCert": base + "/revoke",
			"keyChange":  base + "/key-change",
			"meta":       map[string]any{"termsOfService": base + "/tos"},
		})
	case "/new-nonce":
		w.Header().Set("Replay-Nonce", m.nextNonce())
		w.WriteHeader(http.StatusNoContent)
	case "/new-account":
		m.newAcctCnt.Add(1)
		m.writeJSON(w, http.StatusCreated, map[string]any{
			"status": "valid",
			"orders": base + "/acct/1/orders",
		}, "Location", base+"/acct/1")
	case "/new-order":
		var req struct {
			Identifiers []xacme.AuthzID `json:"identifiers"`
		}
		if err := decodeJWSBody(r, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		m.mu.Lock()
		if len(req.Identifiers) > 0 {
			m.domain = req.Identifiers[0].Value
		}
		m.orderStatus = xacme.StatusPending
		m.authzStatus = xacme.StatusPending
		m.dnsStatus = xacme.StatusPending
		m.alpnStatus = xacme.StatusPending
		m.mu.Unlock()

		m.writeJSON(w, http.StatusCreated, map[string]any{
			"status":         xacme.StatusPending,
			"identifiers":    req.Identifiers,
			"authorizations": []string{base + "/authz/1"},
			"finalize":       base + "/order/1/finalize",
		}, "Location", base+"/order/1")
	case "/authz/1":
		m.mu.Lock()
		st, dom, dnsSt, alpnSt, failCh := m.authzStatus, m.domain, m.dnsStatus, m.alpnStatus, m.failChallenge
		m.mu.Unlock()
		challs := []map[string]any{
			{"type": "dns-01", "url": base + "/chall/dns", "token": m.dnsToken, "status": dnsSt},
			{"type": "tls-alpn-01", "url": base + "/chall/alpn", "token": m.alpnToken, "status": alpnSt},
		}
		if failCh && st == xacme.StatusInvalid {
			challs[0]["error"] = map[string]any{"type": "urn:ietf:params:acme:error:unauthorized", "status": 403, "detail": "simulated verification failure"}
		}
		m.writeJSON(w, http.StatusOK, map[string]any{
			"status":     st,
			"identifier": map[string]any{"type": "dns", "value": dom},
			"challenges": challs,
		})
	case "/chall/dns":
		m.handleChallengeAccept(w, true)
	case "/chall/alpn":
		m.handleChallengeAccept(w, false)
	case "/order/1":
		m.mu.Lock()
		st, certURL := m.orderStatus, ""
		if st == xacme.StatusValid {
			certURL = base + "/cert/1"
		}
		m.mu.Unlock()
		payload := map[string]any{
			"status":         st,
			"identifiers":    []map[string]any{{"type": "dns", "value": m.domain}},
			"authorizations": []string{base + "/authz/1"},
			"finalize":       base + "/order/1/finalize",
		}
		if certURL != "" {
			payload["certificate"] = certURL
		}
		m.writeJSON(w, http.StatusOK, payload)
	case "/order/1/finalize":
		m.handleFinalize(w, r, base)
	case "/cert/1":
		w.Header().Set("Content-Type", "application/pem-certificate-chain")
		w.Header().Set("Replay-Nonce", m.nextNonce())
		w.WriteHeader(http.StatusOK)
		m.mu.Lock()
		pemData := m.lastCertPEM
		m.mu.Unlock()
		_, _ = io.WriteString(w, pemData)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (m *mockACMEServer) handleChallengeAccept(w http.ResponseWriter, isDNS bool) {
	m.mu.Lock()
	dom := m.domain
	fail := m.failChallenge
	onDNS := m.onAcceptDNS
	onALPN := m.onAcceptALPN
	tok := m.alpnToken
	if isDNS {
		tok = m.dnsToken
	}
	m.mu.Unlock()

	var verifyErr error
	switch {
	case fail:
		verifyErr = errors.New("forced challenge failure")
	case isDNS && onDNS != nil:
		verifyErr = onDNS(dom, tok)
	case !isDNS && onALPN != nil:
		verifyErr = onALPN(dom, tok)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if verifyErr != nil {
		m.authzStatus = xacme.StatusInvalid
		m.orderStatus = xacme.StatusInvalid
		if isDNS {
			m.dnsStatus = xacme.StatusInvalid
		} else {
			m.alpnStatus = xacme.StatusInvalid
		}
		m.writeJSON(w, http.StatusOK, map[string]any{
			"type":   challType(isDNS),
			"url":    m.srv.URL + challPath(isDNS),
			"token":  tok,
			"status": xacme.StatusInvalid,
			"error":  map[string]any{"type": "urn:ietf:params:acme:error:unauthorized", "status": 403, "detail": verifyErr.Error()},
		})
		return
	}
	m.authzStatus = xacme.StatusValid
	m.orderStatus = xacme.StatusReady
	if isDNS {
		m.dnsStatus = xacme.StatusValid
	} else {
		m.alpnStatus = xacme.StatusValid
	}
	m.writeJSON(w, http.StatusOK, map[string]any{
		"type":   challType(isDNS),
		"url":    m.srv.URL + challPath(isDNS),
		"token":  tok,
		"status": xacme.StatusValid,
	})
}

func (m *mockACMEServer) handleFinalize(w http.ResponseWriter, r *http.Request, base string) {
	var body struct {
		CSR string `json:"csr"`
	}
	require.NoError(m.t, decodeJWSBody(r, &body))
	csrDER, err := base64.RawURLEncoding.DecodeString(body.CSR)
	require.NoError(m.t, err)
	csr, err := x509.ParseCertificateRequest(csrDER)
	require.NoError(m.t, err)
	require.NoError(m.t, csr.CheckSignature())

	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(100),
		Subject:      csr.Subject,
		DNSNames:     csr.DNSNames,
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(90 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, m.caCert, csr.PublicKey, m.caKey)
	require.NoError(m.t, err)

	var pemStr strings.Builder
	require.NoError(m.t, pem.Encode(&pemStr, &pem.Block{Type: "CERTIFICATE", Bytes: leafDER}))
	require.NoError(m.t, pem.Encode(&pemStr, &pem.Block{Type: "CERTIFICATE", Bytes: m.caCert.Raw}))

	m.mu.Lock()
	m.lastCertPEM = pemStr.String()
	m.orderStatus = xacme.StatusValid
	m.mu.Unlock()

	m.writeJSON(w, http.StatusOK, map[string]any{
		"status":         xacme.StatusValid,
		"identifiers":    []map[string]any{{"type": "dns", "value": m.domain}},
		"authorizations": []string{base + "/authz/1"},
		"finalize":       base + "/order/1/finalize",
		"certificate":    base + "/cert/1",
	})
}

func challType(isDNS bool) string {
	if isDNS {
		return "dns-01"
	}
	return "tls-alpn-01"
}

func challPath(isDNS bool) string {
	if isDNS {
		return "/chall/dns"
	}
	return "/chall/alpn"
}

func openTestBoxAndStore(t *testing.T) (*store.Store, *crypto.Box) {
	t.Helper()
	st := storetest.Open(t)

	keyBytes := make([]byte, crypto.KeySize)
	_, err := rand.Read(keyBytes)
	require.NoError(t, err)
	box, err := crypto.NewBox(keyBytes)
	require.NoError(t, err)
	return st, box
}

func TestManager_DNS01IssueAccountPersistenceZeroKeyAndCleanupOnFailure(t *testing.T) {
	st, box := openTestBoxAndStore(t)
	srv := newMockACMEServer(t)
	txtProv := newMemTXTProvider()

	srv.onAcceptDNS = func(domain, _ string) error {
		txtProv.mu.Lock()
		defer txtProv.mu.Unlock()
		if txtProv.records["_acme-challenge."+domain] == "" {
			return errors.New("missing TXT record during verification")
		}
		return nil
	}

	mgr, err := NewManager(Config{
		Store:        st,
		Box:          box,
		DirectoryURL: srv.srv.URL + "/directory",
		HTTPClient:   srv.srv.Client(),
	})
	require.NoError(t, err)

	ctx := context.Background()
	res1, err := mgr.Issue(ctx, IssueRequest{
		Domain:      "sub1.example.com",
		Provider:    ProviderLetsEncrypt,
		Email:       "ops@example.com",
		Mode:        ModeDNS01,
		DNSProvider: txtProv,
		DNSZoneID:   "zone-edge-002",
	})
	require.NoError(t, err)
	assert.Contains(t, res1.CertPEM, "BEGIN CERTIFICATE")
	assert.Contains(t, string(res1.KeyPEM), "BEGIN PRIVATE KEY")
	assert.Equal(t, "Mock ACME Test CA", res1.Issuer)
	assert.Len(t, res1.Fingerprint, 64)
	assert.Equal(t, int64(1), srv.newAcctCnt.Load())

	// ZeroKey must overwrite the underlying backing byte slice in place.
	backing := res1.KeyPEM
	res1.ZeroKey()
	for _, b := range backing {
		assert.Equal(t, byte(0), b, "ZeroKey must zero private key bytes in place")
	}
	assert.Nil(t, res1.KeyPEM)

	txtProv.mu.Lock()
	assert.Empty(t, txtProv.records)
	assert.Equal(t, 1, txtProv.upsertCalls)
	assert.Equal(t, 1, txtProv.deleteCalls)
	assert.Equal(t, "zone-edge-002", txtProv.lastUpsertZoneID)
	assert.Equal(t, "zone-edge-002", txtProv.lastDeleteZoneID)
	txtProv.mu.Unlock()

	acct, err := st.GetACMEAccount(ctx, ProviderLetsEncrypt, "ops@example.com")
	require.NoError(t, err)
	assert.Equal(t, res1.AccountURL, acct.AccountURL)
	assert.NotContains(t, string(acct.AccountKeyEnc), "BEGIN")

	res2, err := mgr.Issue(ctx, IssueRequest{
		Domain:      "sub2.example.com",
		Provider:    ProviderLetsEncrypt,
		Email:       "ops@example.com",
		Mode:        ModeDNS01,
		DNSProvider: txtProv,
	})
	require.NoError(t, err)
	res2.ZeroKey()
	assert.Equal(t, acct.AccountURL, res2.AccountURL)
	assert.Equal(t, int64(1), srv.newAcctCnt.Load(), "persisted ACME account should be reused")

	srv.mu.Lock()
	srv.failChallenge = true
	srv.mu.Unlock()

	_, err = mgr.Issue(ctx, IssueRequest{
		Domain:      "fail.example.com",
		Provider:    ProviderLetsEncrypt,
		Email:       "ops@example.com",
		Mode:        ModeDNS01,
		DNSProvider: txtProv,
	})
	require.Error(t, err)
	txtProv.mu.Lock()
	assert.Empty(t, txtProv.records)
	assert.Equal(t, 3, txtProv.deleteCalls)
	txtProv.mu.Unlock()
}

func TestManager_TLSALPN01IssueRealHandshakeAndCleanup(t *testing.T) {
	st, box := openTestBoxAndStore(t)
	srv := newMockACMEServer(t)

	var (
		challMu sync.Mutex
		active  = make(map[string]tls.Certificate)
		cleared []string
		gotTTL  int
	)
	alpnLn := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {}))
	alpnLn.TLS = &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{ALPNProto, "h2", "http/1.1"},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			for _, proto := range hello.SupportedProtos {
				if proto == ALPNProto {
					challMu.Lock()
					cert, ok := active[hello.ServerName]
					challMu.Unlock()
					if ok {
						return &cert, nil
					}
				}
			}
			return nil, errors.New("no alpn cert")
		},
	}
	alpnLn.StartTLS()
	defer alpnLn.Close()

	alpnAddr := strings.TrimPrefix(alpnLn.URL, "https://")
	oidACMEIdentifier := asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 1, 31}

	srv.onAcceptALPN = func(domain, token string) error {
		conn, err := tls.Dial("tcp", alpnAddr, &tls.Config{
			ServerName:         domain,
			NextProtos:         []string{ALPNProto},
			InsecureSkipVerify: true, //nolint:gosec // self-signed ephemeral RFC 8737 challenge cert
		})
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close() }()
		state := conn.ConnectionState()
		if state.NegotiatedProtocol != ALPNProto || len(state.PeerCertificates) == 0 {
			return errors.New("acme-tls/1 protocol not negotiated")
		}
		leaf := state.PeerCertificates[0]
		foundExt := false
		for _, ext := range leaf.Extensions {
			if ext.Id.Equal(oidACMEIdentifier) && ext.Critical {
				var digest []byte
				if _, err := asn1.Unmarshal(ext.Value, &digest); err == nil && len(digest) == sha256.Size {
					foundExt = true
				}
			}
		}
		if !foundExt || token == "" {
			return errors.New("missing critical id-pe-acmeIdentifier extension")
		}
		return nil
	}

	mgr, err := NewManager(Config{
		Store:        st,
		Box:          box,
		DirectoryURL: srv.srv.URL + "/directory",
		HTTPClient:   srv.srv.Client(),
	})
	require.NoError(t, err)

	res, err := mgr.Issue(context.Background(), IssueRequest{
		Domain:   "alpn.example.com",
		Provider: ProviderLetsEncryptStaging,
		Email:    "alpn@example.com",
		Mode:     ModeTLSALPN01,
		InstallALPNChallenge: func(_ context.Context, domain, certPEM, keyPEM string, ttlSec int) error {
			pair, pairErr := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
			if pairErr != nil {
				return pairErr
			}
			challMu.Lock()
			gotTTL = ttlSec
			active[domain] = pair
			challMu.Unlock()
			return nil
		},
		ClearALPNChallenge: func(_ context.Context, domain string) error {
			challMu.Lock()
			delete(active, domain)
			cleared = append(cleared, domain)
			challMu.Unlock()
			return nil
		},
	})
	require.NoError(t, err)
	assert.Contains(t, res.CertPEM, "BEGIN CERTIFICATE")
	assert.Contains(t, string(res.KeyPEM), "BEGIN PRIVATE KEY")
	res.ZeroKey()
	assert.Equal(t, DefaultChallengeTTLSec, gotTTL)
	assert.Equal(t, []string{"alpn.example.com"}, cleared)

	challMu.Lock()
	assert.Empty(t, active, "ephemeral TLS-ALPN-01 cert must be cleared")
	challMu.Unlock()
}

func TestManager_DNS01PropagationDefaultsUseAuthoritativeNSInProduction(t *testing.T) {
	st, box := openTestBoxAndStore(t)

	prodMgr, err := NewManager(Config{
		Store: st,
		Box:   box,
	})
	require.NoError(t, err)
	assert.NotNil(t, prodMgr.dnsChecker, "production manager must enable authoritative NS DNS-01 checker")
	assert.Nil(t, prodMgr.dnsLookupTXT, "production manager must not use net.DefaultResolver.LookupTXT")
	assert.Equal(t, defaultDNSPropSettle, prodMgr.dnsPropWait)
	assert.Equal(t, defaultDNSPropTimeout, prodMgr.dnsPropTimeout)
	assert.Equal(t, defaultDNSPropInterval, prodMgr.dnsPropInterval)
	assert.Equal(t, defaultDNSPropFallbackWait, prodMgr.dnsPropFallbackWait)

	localMgr, err := NewManager(Config{
		Store:        st,
		Box:          box,
		DirectoryURL: "https://acme-local.example.com/directory",
	})
	require.NoError(t, err)
	assert.Nil(t, localMgr.dnsChecker, "local DirectoryURL without DNSChecker must stay offline")
	assert.Nil(t, localMgr.dnsLookupTXT)
	assert.Zero(t, localMgr.dnsPropWait)
}

func TestManager_DNS01PropagationDelayedTXTAppearanceAndClockInjection(t *testing.T) {
	st, box := openTestBoxAndStore(t)
	srv := newMockACMEServer(t)
	txtProv := newMemTXTProvider()

	var (
		polls      atomic.Int32
		foundAt    atomic.Int64
		acceptedAt atomic.Int64
	)
	settle := 15 * time.Millisecond

	srv.onAcceptDNS = func(domain, _ string) error {
		acceptedAt.Store(time.Now().UnixNano())
		if polls.Load() < 3 {
			return fmt.Errorf("CA called before TXT propagated (polls=%d)", polls.Load())
		}
		txtProv.mu.Lock()
		defer txtProv.mu.Unlock()
		if txtProv.records["_acme-challenge."+domain] == "" {
			return errors.New("missing TXT record during verification")
		}
		return nil
	}

	mgr, err := NewManager(Config{
		Store:                  st,
		Box:                    box,
		DirectoryURL:           srv.srv.URL + "/directory",
		HTTPClient:             srv.srv.Client(),
		DNSPropagationTimeout:  500 * time.Millisecond,
		DNSPropagationInterval: 5 * time.Millisecond,
		DNSPropagationWait:     settle,
		DNSLookupTXT: func(_ context.Context, fqdn string) ([]string, error) {
			n := polls.Add(1)
			switch n {
			case 1:
				return nil, &net.DNSError{Err: "no such host", Name: fqdn, IsNotFound: true}
			case 2:
				return []string{"stale-previous-challenge-value"}, nil
			default:
				txtProv.mu.Lock()
				val := txtProv.records[fqdn]
				txtProv.mu.Unlock()
				foundAt.CompareAndSwap(0, time.Now().UnixNano())
				return []string{"unrelated-txt", val}, nil
			}
		},
	})
	require.NoError(t, err)

	res, err := mgr.Issue(context.Background(), IssueRequest{
		Domain:      "delayed.example.com",
		Provider:    ProviderLetsEncrypt,
		Email:       "ops@example.com",
		Mode:        ModeDNS01,
		DNSProvider: txtProv,
	})
	require.NoError(t, err)
	assert.Contains(t, res.CertPEM, "BEGIN CERTIFICATE")
	res.ZeroKey()
	assert.Equal(t, int32(3), polls.Load())
	require.NotZero(t, foundAt.Load())
	require.NotZero(t, acceptedAt.Load())
	assert.GreaterOrEqual(t, time.Duration(acceptedAt.Load()-foundAt.Load()), settle-2*time.Millisecond)

	txtProv.mu.Lock()
	assert.Empty(t, txtProv.records)
	assert.Equal(t, 1, txtProv.deleteCalls)
	txtProv.mu.Unlock()
}

func TestManager_DNS01PropagationTimeoutAndCleanup(t *testing.T) {
	cases := []struct {
		name   string
		lookup DNSLookupTXTFunc
	}{
		{
			name: "nxdomain_not_found",
			lookup: func(_ context.Context, fqdn string) ([]string, error) {
				return nil, &net.DNSError{Err: "no such host", Name: fqdn, IsNotFound: true}
			},
		},
		{
			name: "stale_non_matching_txt",
			lookup: func(_ context.Context, _ string) ([]string, error) {
				return []string{"some-other-txt-value"}, nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, box := openTestBoxAndStore(t)
			srv := newMockACMEServer(t)
			txtProv := newMemTXTProvider()

			var acceptCalled atomic.Bool
			srv.onAcceptDNS = func(_, _ string) error {
				acceptCalled.Store(true)
				return nil
			}

			mgr, err := NewManager(Config{
				Store:                  st,
				Box:                    box,
				DirectoryURL:           srv.srv.URL + "/directory",
				HTTPClient:             srv.srv.Client(),
				DNSPropagationTimeout:  35 * time.Millisecond,
				DNSPropagationInterval: 5 * time.Millisecond,
				DNSLookupTXT:           tc.lookup,
			})
			require.NoError(t, err)

			_, err = mgr.Issue(context.Background(), IssueRequest{
				Domain:      "timeout.example.com",
				Provider:    ProviderLetsEncrypt,
				Email:       "ops@example.com",
				Mode:        ModeDNS01,
				DNSProvider: txtProv,
			})
			require.Error(t, err)
			require.ErrorIs(t, err, ErrDNSPropagationTimeout)
			assert.Contains(t, err.Error(), "_acme-challenge.timeout.example.com")
			assert.False(t, acceptCalled.Load(), "CA Accept must not be called after propagation timeout")

			txtProv.mu.Lock()
			assert.Empty(t, txtProv.records, "temporary TXT record must still be cleaned up on timeout")
			assert.Equal(t, 1, txtProv.deleteCalls)
			txtProv.mu.Unlock()
		})
	}
}

func TestManager_DNS01PropagationTransientAndFallbackAndCancel(t *testing.T) {
	t.Run("transient_errors_recover", func(t *testing.T) {
		st, box := openTestBoxAndStore(t)
		srv := newMockACMEServer(t)
		txtProv := newMemTXTProvider()

		var polls atomic.Int32
		mgr, err := NewManager(Config{
			Store:                  st,
			Box:                    box,
			DirectoryURL:           srv.srv.URL + "/directory",
			HTTPClient:             srv.srv.Client(),
			DNSPropagationTimeout:  300 * time.Millisecond,
			DNSPropagationInterval: 5 * time.Millisecond,
			DNSLookupTXT: func(_ context.Context, fqdn string) ([]string, error) {
				switch polls.Add(1) {
				case 1:
					return nil, &net.DNSError{Err: "i/o timeout", Name: fqdn, IsTimeout: true, IsTemporary: true}
				case 2:
					return nil, errors.New("temporary SERVFAIL")
				case 3:
					return nil, &net.DNSError{Err: "no such host", Name: fqdn, IsNotFound: true}
				default:
					txtProv.mu.Lock()
					val := txtProv.records[fqdn]
					txtProv.mu.Unlock()
					return []string{val}, nil
				}
			},
		})
		require.NoError(t, err)

		res, err := mgr.Issue(context.Background(), IssueRequest{
			Domain:      "transient.example.com",
			Provider:    ProviderLetsEncrypt,
			Email:       "ops@example.com",
			Mode:        ModeDNS01,
			DNSProvider: txtProv,
		})
		require.NoError(t, err)
		res.ZeroKey()
		assert.Equal(t, int32(4), polls.Load())
	})

	t.Run("context_cancellation_aborts_and_cleans_up", func(t *testing.T) {
		st, box := openTestBoxAndStore(t)
		srv := newMockACMEServer(t)
		txtProv := newMemTXTProvider()

		var acceptCalled atomic.Bool
		srv.onAcceptDNS = func(_, _ string) error {
			acceptCalled.Store(true)
			return nil
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		mgr, err := NewManager(Config{
			Store:                  st,
			Box:                    box,
			DirectoryURL:           srv.srv.URL + "/directory",
			HTTPClient:             srv.srv.Client(),
			DNSPropagationTimeout:  5 * time.Second,
			DNSPropagationInterval: 5 * time.Millisecond,
			DNSLookupTXT: func(_ context.Context, _ string) ([]string, error) {
				cancel()
				return nil, errors.New("resolver error after cancel")
			},
		})
		require.NoError(t, err)

		_, err = mgr.Issue(ctx, IssueRequest{
			Domain:      "cancel.example.com",
			Provider:    ProviderLetsEncrypt,
			Email:       "ops@example.com",
			Mode:        ModeDNS01,
			DNSProvider: txtProv,
		})
		require.ErrorIs(t, err, context.Canceled)
		assert.False(t, acceptCalled.Load())

		txtProv.mu.Lock()
		assert.Empty(t, txtProv.records)
		assert.Equal(t, 1, txtProv.deleteCalls)
		txtProv.mu.Unlock()
	})
}

func TestManager_DNS01PropagationResolverUnavailableFallsBackToCA(t *testing.T) {
	t.Run("dns_lookup_txt_unavailable", func(t *testing.T) {
		st, box := openTestBoxAndStore(t)
		srv := newMockACMEServer(t)
		txtProv := newMemTXTProvider()

		var (
			polls        atomic.Int32
			acceptCalled atomic.Bool
		)
		srv.onAcceptDNS = func(domain, _ string) error {
			acceptCalled.Store(true)
			txtProv.mu.Lock()
			defer txtProv.mu.Unlock()
			if txtProv.records["_acme-challenge."+domain] == "" {
				return errors.New("missing TXT record")
			}
			return nil
		}

		mgr, err := NewManager(Config{
			Store:                  st,
			Box:                    box,
			DirectoryURL:           srv.srv.URL + "/directory",
			HTTPClient:             srv.srv.Client(),
			DNSPropagationTimeout:  500 * time.Millisecond,
			DNSPropagationInterval: 5 * time.Millisecond,
			DNSLookupTXT: func(_ context.Context, _ string) ([]string, error) {
				polls.Add(1)
				return nil, errors.New("dial udp 192.0.2.53:53: connect: connection refused")
			},
		})
		require.NoError(t, err)
		mgr.dnsPropFallbackWait = 25 * time.Millisecond

		started := time.Now()
		res, err := mgr.Issue(context.Background(), IssueRequest{
			Domain:      "fallback.example.com",
			Provider:    ProviderLetsEncrypt,
			Email:       "ops@example.com",
			Mode:        ModeDNS01,
			DNSProvider: txtProv,
		})
		elapsed := time.Since(started)

		require.NoError(t, err)
		assert.Contains(t, res.CertPEM, "BEGIN CERTIFICATE")
		res.ZeroKey()
		assert.True(t, acceptCalled.Load(), "should fall back to CA validation when resolver is unavailable")
		assert.GreaterOrEqual(t, polls.Load(), int32(2))
		assert.GreaterOrEqual(t, elapsed, 20*time.Millisecond)
		assert.Less(t, elapsed, 300*time.Millisecond, "fallback should trigger before full propagation timeout")

		txtProv.mu.Lock()
		assert.Empty(t, txtProv.records)
		assert.Equal(t, 1, txtProv.deleteCalls)
		txtProv.mu.Unlock()
	})

	t.Run("blackholed_authoritative_resolver_falls_back_to_ca", func(t *testing.T) {
		st, box := openTestBoxAndStore(t)
		srv := newMockACMEServer(t)
		txtProv := newMemTXTProvider()

		var (
			dials        atomic.Int32
			acceptCalled atomic.Bool
		)
		srv.onAcceptDNS = func(domain, _ string) error {
			acceptCalled.Store(true)
			txtProv.mu.Lock()
			defer txtProv.mu.Unlock()
			if txtProv.records["_acme-challenge."+domain] == "" {
				return errors.New("missing TXT record")
			}
			return nil
		}

		blackholeResolver := &AuthoritativeDNS01Resolver{
			Port:         53,
			QueryTimeout: 500 * time.Millisecond,
			LookupNS: func(_ context.Context, zone string) ([]string, error) {
				if zone == "example.com." {
					return []string{"ns1.example.com."}, nil
				}
				return nil, errors.New("no NS")
			},
			LookupIP: func(_ context.Context, _ string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr("192.0.2.53")}, nil
			},
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				dials.Add(1)
				<-ctx.Done()
				return nil, ctx.Err()
			},
		}

		mgr, err := NewManager(Config{
			Store:                  st,
			Box:                    box,
			DirectoryURL:           srv.srv.URL + "/directory",
			HTTPClient:             srv.srv.Client(),
			DNSChecker:             blackholeResolver,
			DNSPropagationTimeout:  800 * time.Millisecond,
			DNSPropagationInterval: 5 * time.Millisecond,
		})
		require.NoError(t, err)
		mgr.dnsLookupTimeout = 20 * time.Millisecond
		mgr.dnsPropFallbackWait = 45 * time.Millisecond

		started := time.Now()
		res, err := mgr.Issue(context.Background(), IssueRequest{
			Domain:      "blackhole.example.com",
			Provider:    ProviderLetsEncrypt,
			Email:       "ops@example.com",
			Mode:        ModeDNS01,
			DNSProvider: txtProv,
		})
		elapsed := time.Since(started)

		require.NoError(t, err, "per-probe lookupCtx expiration must not abort DNS-01 polling or CA fallback")
		assert.Contains(t, res.CertPEM, "BEGIN CERTIFICATE")
		res.ZeroKey()
		assert.True(t, acceptCalled.Load(), "blackholed authoritative NS must fall back to CA validation")
		assert.GreaterOrEqual(t, dials.Load(), int32(2))
		assert.Less(t, elapsed, 500*time.Millisecond)

		txtProv.mu.Lock()
		assert.Empty(t, txtProv.records)
		assert.Equal(t, 1, txtProv.deleteCalls)
		txtProv.mu.Unlock()
	})
}

func TestManager_DNS01WaitHookOverridesPropagation(t *testing.T) {
	st, box := openTestBoxAndStore(t)
	srv := newMockACMEServer(t)
	txtProv := newMemTXTProvider()

	var (
		hookFQDN   string
		hookDigest string
		hookCalls  atomic.Int32
	)
	mgr, err := NewManager(Config{
		Store:        st,
		Box:          box,
		DirectoryURL: srv.srv.URL + "/directory",
		HTTPClient:   srv.srv.Client(),
		DNSLookupTXT: func(_ context.Context, _ string) ([]string, error) {
			t.Error("DNSLookupTXT must not be called when DNSWaitHook is configured")
			return nil, errors.New("unexpected lookup")
		},
		DNSWaitHook: func(_ context.Context, fqdn, digest string) error {
			hookCalls.Add(1)
			hookFQDN = fqdn
			hookDigest = digest
			return nil
		},
	})
	require.NoError(t, err)

	res, err := mgr.Issue(context.Background(), IssueRequest{
		Domain:      "hook.example.com",
		Provider:    ProviderLetsEncrypt,
		Email:       "ops@example.com",
		Mode:        ModeDNS01,
		DNSProvider: txtProv,
	})
	require.NoError(t, err)
	res.ZeroKey()
	assert.Equal(t, int32(1), hookCalls.Load())
	assert.Equal(t, "_acme-challenge.hook.example.com", hookFQDN)
	assert.NotEmpty(t, hookDigest)

	// Hook error must propagate cleanly and still clean up TXT record.
	hookErr := errors.New("custom propagation hook rejected")
	errMgr, err := NewManager(Config{
		Store:        st,
		Box:          box,
		DirectoryURL: srv.srv.URL + "/directory",
		HTTPClient:   srv.srv.Client(),
		DNSWaitHook: func(_ context.Context, _, _ string) error {
			return hookErr
		},
	})
	require.NoError(t, err)

	_, err = errMgr.Issue(context.Background(), IssueRequest{
		Domain:      "hookerr.example.com",
		Provider:    ProviderLetsEncrypt,
		Email:       "ops@example.com",
		Mode:        ModeDNS01,
		DNSProvider: txtProv,
	})
	require.Error(t, err)
	require.ErrorIs(t, err, hookErr)
	txtProv.mu.Lock()
	assert.Empty(t, txtProv.records)
	assert.Equal(t, 2, txtProv.deleteCalls)
	txtProv.mu.Unlock()
}
