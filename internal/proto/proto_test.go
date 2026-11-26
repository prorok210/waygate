package proto

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/pki"
)

func TestDecodeStrict(t *testing.T) {
	t.Run("valid_payload", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0","xray_version":"25.1.1","xray_running":true,"config_hash":"abc","uptime_sec":42,"active_inbounds":["direct-v4"],"role":"exit"}`
		if err := DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes); err != nil {
			t.Fatalf("DecodeStrict valid: %v", err)
		}
		if dst.AgentVersion != "1.0.0" || !dst.XrayRunning || dst.UptimeSec != 42 || dst.Role != "exit" {
			t.Fatalf("unexpected decoded response: %+v", dst)
		}
	})

	t.Run("reject_unknown_field", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0","unexpected_extra":true}`
		if err := DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes); !errors.Is(err, ErrInvalidJSON) {
			t.Fatalf("expected ErrInvalidJSON for unknown field, got %v", err)
		}
	})

	t.Run("reject_trailing_json_object", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0"}{"agent_version":"2.0.0"}`
		if err := DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes); !errors.Is(err, ErrTrailingData) {
			t.Fatalf("expected ErrTrailingData for second JSON object, got %v", err)
		}
	})

	t.Run("reject_trailing_garbage", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0"} trailing`
		if err := DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes); !errors.Is(err, ErrTrailingData) {
			t.Fatalf("expected ErrTrailingData for trailing garbage, got %v", err)
		}
	})

	t.Run("reject_oversize_body", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"` + strings.Repeat("a", 128) + `"}`
		if err := DecodeStrict(strings.NewReader(in), &dst, 64); !errors.Is(err, ErrBodyTooLarge) {
			t.Fatalf("expected ErrBodyTooLarge, got %v", err)
		}
	})

	t.Run("reject_empty_and_null", func(t *testing.T) {
		var dst HealthResponse
		if err := DecodeStrict(strings.NewReader("   \n\t "), &dst, 64); !errors.Is(err, ErrEmptyBody) {
			t.Fatalf("expected ErrEmptyBody, got %v", err)
		}
		if err := DecodeStrict(strings.NewReader("null"), &dst, 64); !errors.Is(err, ErrInvalidJSON) {
			t.Fatalf("expected ErrInvalidJSON for null, got %v", err)
		}
	})

	t.Run("reject_invalid_args", func(t *testing.T) {
		var dst HealthResponse
		if err := DecodeStrict(strings.NewReader(`{}`), &dst, 0); !errors.Is(err, ErrInvalidJSON) {
			t.Fatalf("expected ErrInvalidJSON for maxBytes=0, got %v", err)
		}
		if err := DecodeStrict(nil, &dst, 64); !errors.Is(err, ErrInvalidJSON) {
			t.Fatalf("expected ErrInvalidJSON for nil reader, got %v", err)
		}
	})
}

func TestWriteJSONHeadersAndFallback(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, ErrorResponse{Code: "ok", Error: "created"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	if xcto := rec.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", xcto)
	}

	// Unmarshalable value must fail safely with 500 JSON envelope.
	recBad := httptest.NewRecorder()
	WriteJSON(recBad, http.StatusOK, map[string]any{"bad": make(chan int)})
	if recBad.Code != http.StatusInternalServerError {
		t.Fatalf("marshal error status = %d, want 500", recBad.Code)
	}
	var env ErrorResponse
	if err := DecodeStrict(bytes.NewReader(recBad.Body.Bytes()), &env, 1024); err != nil {
		t.Fatalf("fallback response not valid ErrorResponse: %v", err)
	}
	if env.Code != "internal_error" {
		t.Fatalf("fallback code = %q, want internal_error", env.Code)
	}
}

func setupMTLSAgentServer(t *testing.T, handler http.Handler) (*httptest.Server, *tls.Config, *pki.CA) {
	t.Helper()
	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"exit-1.example.com"},
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	clientCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	if err != nil {
		t.Fatalf("ServerTLSConfig: %v", err)
	}
	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}

	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = srvTLS
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, cliTLS, ca
}

func TestNewAgentClientValidation(t *testing.T) {
	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	clientCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}
	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}

	if _, err := NewAgentClient("https://127.0.0.1:9223", nil, time.Second); !errors.Is(err, ErrInvalidClientConfig) {
		t.Fatalf("nil tlsCfg should fail, got %v", err)
	}
	if _, err := NewAgentClient("http://127.0.0.1:9223", cliTLS, time.Second); !errors.Is(err, ErrInvalidClientConfig) {
		t.Fatalf("http scheme should fail, got %v", err)
	}
	if _, err := NewAgentClient("https://user:pass@127.0.0.1:9223", cliTLS, time.Second); !errors.Is(err, ErrInvalidClientConfig) {
		t.Fatalf("credentials in URL should fail, got %v", err)
	}
	if _, err := NewAgentClient("https://127.0.0.1:9223?foo=bar", cliTLS, time.Second); !errors.Is(err, ErrInvalidClientConfig) {
		t.Fatalf("query in URL should fail, got %v", err)
	}

	insecureTLS := cliTLS.Clone()
	insecureTLS.InsecureSkipVerify = true
	if _, err := NewAgentClient("https://127.0.0.1:9223", insecureTLS, time.Second); !errors.Is(err, ErrInvalidClientConfig) {
		t.Fatalf("InsecureSkipVerify should fail, got %v", err)
	}

	tls12Cfg := cliTLS.Clone()
	tls12Cfg.MinVersion = tls.VersionTLS12
	if _, err := NewAgentClient("https://127.0.0.1:9223", tls12Cfg, time.Second); !errors.Is(err, ErrInvalidClientConfig) {
		t.Fatalf("TLS 1.2 MinVersion should fail, got %v", err)
	}
}

func TestAgentClientAllEndpointsOverMTLS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PathHealth, func(w http.ResponseWriter, r *http.Request) {
		certExpiry := 89.5
		WriteJSON(w, http.StatusOK, HealthResponse{
			AgentVersion:   "0.1.0",
			XrayVersion:    "25.1.1",
			XrayRunning:    true,
			ConfigHash:     "sha256-deadbeef",
			UptimeSec:      3600,
			ActiveInbounds: []string{"direct-v4", "transit-v4"},
			Role:           "exit",
			CertExpiryDays: &certExpiry,
		})
	})
	mux.HandleFunc("GET "+PathMetrics, func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, MetricsResponse{
			Timestamp: 1764000000,
			System: SystemMetrics{
				CPUPct:         12.5,
				MemUsedBytes:   256 << 20,
				MemTotalBytes:  1024 << 20,
				MemAvailBytes:  768 << 20,
				NetRxBytes:     10000,
				NetTxBytes:     20000,
				NetRxBps:       500,
				NetTxBps:       1000,
				DiskUsedBytes:  4 << 30,
				DiskTotalBytes: 20 << 30,
				DiskUsedPct:    20.0,
				Load1:          0.15,
				Load5:          0.10,
				Load15:         0.08,
				UptimeSec:      86400,
			},
			UserTraffic: []UserTrafficDelta{
				{Email: "alice@example.com", UplinkBytes: 1024, DownlinkBytes: 4096},
			},
		})
	})
	mux.HandleFunc("PUT "+PathXrayConfig, func(w http.ResponseWriter, r *http.Request) {
		var req ApplyConfigRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid config request")
			return
		}
		WriteJSON(w, http.StatusOK, ApplyConfigResponse{
			Applied:     true,
			ConfigHash:  req.ExpectedHash,
			XrayVersion: "25.1.1",
		})
	})
	mux.HandleFunc("POST "+PathXrayUsersSync, func(w http.ResponseWriter, r *http.Request) {
		var req SyncUsersRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid sync request")
			return
		}
		WriteJSON(w, http.StatusOK, SyncUsersResponse{
			Added:     len(req.Inbounds),
			Removed:   0,
			Unchanged: 2,
		})
	})
	mux.HandleFunc("POST "+PathProbeUpstream, func(w http.ResponseWriter, r *http.Request) {
		var req ProbeUpstreamRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid probe request")
			return
		}
		WriteJSON(w, http.StatusOK, ProbeUpstreamResponse{
			OK:         true,
			RTTMs:      48,
			EgressIP:   "203.0.113.10",
			StatusCode: http.StatusOK,
		})
	})
	mux.HandleFunc("POST "+PathProbeTransit, func(w http.ResponseWriter, r *http.Request) {
		var req ProbeTransitRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid transit probe request")
			return
		}
		if req.TargetIP != "198.51.100.20" || req.Port != 443 || req.SNI != "transit.example.com" {
			WriteError(w, http.StatusBadRequest, "bad_request", "unexpected transit probe parameters")
			return
		}
		WriteJSON(w, http.StatusOK, ProbeTransitResponse{
			OK:    true,
			RTTMs: 17,
		})
	})
	mux.HandleFunc("POST "+PathXrayRestart, func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, RestartResponse{
			Restarted:   true,
			XrayVersion: "25.1.1",
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	if err != nil {
		t.Fatalf("NewAgentClient: %v", err)
	}
	defer client.CloseIdleConnections()

	ctx := context.Background()

	health, err := client.Health(ctx)
	if err != nil {
		t.Fatalf("Health: %v", err)
	}
	if !health.XrayRunning || health.Role != "exit" || len(health.ActiveInbounds) != 2 || health.CertExpiryDays == nil || *health.CertExpiryDays != 89.5 {
		t.Fatalf("unexpected HealthResponse: %+v", health)
	}

	metrics, err := client.Metrics(ctx)
	if err != nil {
		t.Fatalf("Metrics: %v", err)
	}
	if metrics.Timestamp != 1764000000 || metrics.System.CPUPct != 12.5 || len(metrics.UserTraffic) != 1 {
		t.Fatalf("unexpected MetricsResponse: %+v", metrics)
	}

	applyResp, err := client.ApplyConfig(ctx, &ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(`{"inbounds":[],"outbounds":[]}`),
		ExpectedHash: "sha256-1234",
	})
	if err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if !applyResp.Applied || applyResp.ConfigHash != "sha256-1234" {
		t.Fatalf("unexpected ApplyConfigResponse: %+v", applyResp)
	}

	syncResp, err := client.SyncUsers(ctx, &SyncUsersRequest{
		Inbounds: []InboundUsers{{
			Tag: "direct-v4",
			Users: []XrayUser{{
				UUID:  "00000000-0000-4000-8000-000000000001",
				Email: "alice@example.com",
			}},
		}},
	})
	if err != nil {
		t.Fatalf("SyncUsers: %v", err)
	}
	if syncResp.Added != 1 || syncResp.Unchanged != 2 {
		t.Fatalf("unexpected SyncUsersResponse: %+v", syncResp)
	}

	probeResp, err := client.ProbeUpstream(ctx, &ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"tag":"egress-1","protocol":"freedom"}`),
		ProbeURL:     "https://example.com/generate_204",
		TimeoutSec:   5,
	})
	if err != nil {
		t.Fatalf("ProbeUpstream: %v", err)
	}
	if !probeResp.OK || probeResp.EgressIP != "203.0.113.10" || probeResp.RTTMs != 48 {
		t.Fatalf("unexpected ProbeUpstreamResponse: %+v", probeResp)
	}

	transitResp, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP:   "198.51.100.20",
		Port:       443,
		SNI:        "transit.example.com",
		TimeoutSec: 5,
	})
	if err != nil {
		t.Fatalf("ProbeTransit: %v", err)
	}
	if !transitResp.OK || transitResp.RTTMs != 17 || transitResp.Error != "" {
		t.Fatalf("unexpected ProbeTransitResponse: %+v", transitResp)
	}

	restartResp, err := client.RestartXray(ctx)
	if err != nil {
		t.Fatalf("RestartXray: %v", err)
	}
	if !restartResp.Restarted || restartResp.XrayVersion != "25.1.1" {
		t.Fatalf("unexpected RestartResponse: %+v", restartResp)
	}

	// Client-side fail-closed request validation.
	if _, err := client.ApplyConfig(ctx, &ApplyConfigRequest{ConfigJSON: json.RawMessage(`{invalid`)}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("invalid config_json should fail, got %v", err)
	}
	if _, err := client.ProbeUpstream(ctx, &ProbeUpstreamRequest{OutboundJSON: json.RawMessage(`{}`), TimeoutSec: 11}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("timeout_sec > 10 should fail, got %v", err)
	}
	for _, badTransit := range []ProbeTransitRequest{
		{TargetIP: "", Port: 443, SNI: "transit.example.com"},
		{TargetIP: "198.51.100.20", Port: 0, SNI: "transit.example.com"},
		{TargetIP: "198.51.100.20", Port: 65536, SNI: "transit.example.com"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: ""},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", TimeoutSec: -1},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", TimeoutSec: 11},
	} {
		if _, err := client.ProbeTransit(ctx, badTransit); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("ProbeTransit(%+v) expected ErrInvalidRequest, got %v", badTransit, err)
		}
	}

	// Strict JSON round-trip & omitempty checks for ProbeTransit and HealthResponse.CertExpiryDays.
	rawHealthNoExpiry, err := json.Marshal(HealthResponse{AgentVersion: "0.1.0", Role: "exit"})
	if err != nil {
		t.Fatalf("marshal HealthResponse: %v", err)
	}
	if strings.Contains(string(rawHealthNoExpiry), "cert_expiry_days") {
		t.Fatalf("expected cert_expiry_days omitted when nil, got %s", string(rawHealthNoExpiry))
	}
	var badTransitReq ProbeTransitRequest
	if err := DecodeStrict(strings.NewReader(`{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com","extra":1}`), &badTransitReq, DefaultMaxBodyBytes); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("expected ErrInvalidJSON on unknown ProbeTransitRequest field, got %v", err)
	}
	var badTransitResp ProbeTransitResponse
	if err := DecodeStrict(strings.NewReader(`{"ok":true,"rtt_ms":10,"unknown":true}`), &badTransitResp, DefaultMaxBodyBytes); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("expected ErrInvalidJSON on unknown ProbeTransitResponse field, got %v", err)
	}

	// ApplyConfigRequest.NoRestart round-trips strictly and omits false via omitempty.
	rawDefault, err := json.Marshal(ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(`{"inbounds":[]}`),
		ExpectedHash: "sha256-default",
	})
	if err != nil {
		t.Fatalf("marshal default ApplyConfigRequest: %v", err)
	}
	if strings.Contains(string(rawDefault), "no_restart") {
		t.Fatalf("expected no_restart omitted when false, got %s", string(rawDefault))
	}
	rawNoRestart, err := json.Marshal(ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(`{"inbounds":[]}`),
		ExpectedHash: "sha256-norestart",
		NoRestart:    true,
	})
	if err != nil {
		t.Fatalf("marshal no_restart ApplyConfigRequest: %v", err)
	}
	if !strings.Contains(string(rawNoRestart), `"no_restart":true`) {
		t.Fatalf("expected no_restart:true in payload, got %s", string(rawNoRestart))
	}
	var decodedNoRestart ApplyConfigRequest
	if err := DecodeStrict(bytes.NewReader(rawNoRestart), &decodedNoRestart, DefaultMaxBodyBytes); err != nil {
		t.Fatalf("DecodeStrict ApplyConfigRequest(NoRestart): %v", err)
	}
	if !decodedNoRestart.NoRestart || decodedNoRestart.ExpectedHash != "sha256-norestart" {
		t.Fatalf("unexpected decoded ApplyConfigRequest: %+v", decodedNoRestart)
	}
}

func TestAgentClientErrorSanitizationAndStrictness(t *testing.T) {
	stopSlow := make(chan struct{})
	defer close(stopSlow)

	mux := http.NewServeMux()
	// 1. Structured API error containing a simulated PEM marker must be redacted.
	mux.HandleFunc("GET "+PathHealth, func(w http.ResponseWriter, r *http.Request) {
		simulatedMarker := "-----BEGIN " + "PRIVATE KEY-----"
		WriteJSON(w, http.StatusInternalServerError, ErrorResponse{
			Code:  "internal_error",
			Error: "failed reading " + simulatedMarker + " sensitive",
		})
	})
	// 2. Non-JSON raw response must NEVER be echoed into error text.
	mux.HandleFunc("GET "+PathMetrics, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("raw secret body payload that must never leak"))
	})
	// 3. Unknown field in 200 response must be rejected by strict decoding.
	mux.HandleFunc("POST "+PathXrayRestart, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"restarted":true,"unknown_field":"boom"}`))
	})
	// 4. Redirects must be refused.
	mux.HandleFunc("POST "+PathXrayUsersSync, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/elsewhere", http.StatusFound)
	})
	// 5. Oversize response must be rejected cleanly by bounded read.
	mux.HandleFunc("PUT "+PathXrayConfig, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"applied":true,"config_hash":"` + strings.Repeat("x", 512) + `"}`))
	})
	// 6. Slow endpoint for context cancellation test.
	mux.HandleFunc("POST "+PathProbeUpstream, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stopSlow:
		}
	})

	srv, cliTLS, ca := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	if err != nil {
		t.Fatalf("NewAgentClient: %v", err)
	}
	defer client.CloseIdleConnections()

	ctx := context.Background()

	_, err = client.Health(ctx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 APIError, got %v", err)
	}
	if strings.Contains(err.Error(), "PRIVATE KEY") || strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("error leaked sensitive PEM marker: %v", err)
	}

	_, err = client.Metrics(ctx)
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502 APIError, got %v", err)
	}
	if strings.Contains(err.Error(), "raw secret body") {
		t.Fatalf("error leaked raw non-JSON body: %v", err)
	}

	if _, err := client.RestartXray(ctx); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("expected ErrInvalidJSON on unknown response field, got %v", err)
	}

	if _, err := client.SyncUsers(ctx, &SyncUsersRequest{}); err == nil {
		t.Fatalf("expected redirect to be rejected")
	}

	// Bounded response read rejects oversize responses.
	client.maxResponseBytes = 128
	if _, err := client.ApplyConfig(ctx, &ApplyConfigRequest{ConfigJSON: json.RawMessage(`{}`)}); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge on oversize response, got %v", err)
	}
	client.maxResponseBytes = DefaultMaxBodyBytes

	// Context cancellation is preserved cleanly.
	cancelCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := client.ProbeUpstream(cancelCtx, &ProbeUpstreamRequest{OutboundJSON: json.RawMessage(`{}`)}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}

	// Wrong client CN must be rejected by mTLS server.
	wrongClient, err := pki.IssueClientCert(ca, pki.WithCommonName("wrong-caller"))
	if err != nil {
		t.Fatalf("IssueClientCert wrong: %v", err)
	}
	wrongTLS, err := pki.ClientTLSConfig(ca.CertPEM, wrongClient.CertPEM, wrongClient.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig wrong: %v", err)
	}
	badClient, err := NewAgentClient(srv.URL, wrongTLS, 5*time.Second)
	if err != nil {
		t.Fatalf("NewAgentClient wrong: %v", err)
	}
	defer badClient.CloseIdleConnections()
	if _, err := badClient.Health(ctx); err == nil {
		t.Fatalf("expected mTLS server to reject wrong client CN")
	}
}
