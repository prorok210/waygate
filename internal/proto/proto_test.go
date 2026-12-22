package proto

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
)

func TestDecodeStrict(t *testing.T) {
	t.Run("valid_payload", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0","xray_version":"25.1.1","xray_running":true,"config_hash":"abc","uptime_sec":42,"active_inbounds":["direct-v4"],"role":"exit"}`
		require.NoError(t, DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes))
		assert.Equal(t, "1.0.0", dst.AgentVersion)
		assert.True(t, dst.XrayRunning)
		assert.Equal(t, int64(42), dst.UptimeSec)
		assert.Equal(t, "exit", dst.Role)
	})

	t.Run("reject_unknown_field", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0","unexpected_extra":true}`
		require.ErrorIs(t, DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes), ErrInvalidJSON)
	})

	t.Run("reject_trailing_json_object", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0"}{"agent_version":"2.0.0"}`
		require.ErrorIs(t, DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes), ErrTrailingData)
	})

	t.Run("reject_trailing_garbage", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"1.0.0"} trailing`
		require.ErrorIs(t, DecodeStrict(strings.NewReader(in), &dst, DefaultMaxBodyBytes), ErrTrailingData)
	})

	t.Run("reject_oversize_body", func(t *testing.T) {
		var dst HealthResponse
		in := `{"agent_version":"` + strings.Repeat("a", 128) + `"}`
		require.ErrorIs(t, DecodeStrict(strings.NewReader(in), &dst, 64), ErrBodyTooLarge)
	})

	t.Run("reject_empty_and_null", func(t *testing.T) {
		var dst HealthResponse
		require.ErrorIs(t, DecodeStrict(strings.NewReader("   \n\t "), &dst, 64), ErrEmptyBody)
		require.ErrorIs(t, DecodeStrict(strings.NewReader("null"), &dst, 64), ErrInvalidJSON)
	})

	t.Run("reject_invalid_args", func(t *testing.T) {
		var dst HealthResponse
		require.ErrorIs(t, DecodeStrict(strings.NewReader(`{}`), &dst, 0), ErrInvalidJSON)
		require.ErrorIs(t, DecodeStrict(nil, &dst, 64), ErrInvalidJSON)
	})
}

func TestWriteJSONHeadersAndFallback(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, ErrorResponse{Code: "ok", Error: "created"})
	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Truef(t, strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json"), "Content-Type = %q", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))

	// Unmarshalable value must fail safely with 500 JSON envelope.
	recBad := httptest.NewRecorder()
	WriteJSON(recBad, http.StatusOK, map[string]any{"bad": make(chan int)})
	assert.Equal(t, http.StatusInternalServerError, recBad.Code)
	var env ErrorResponse
	require.NoError(t, DecodeStrict(bytes.NewReader(recBad.Body.Bytes()), &env, 1024))
	assert.Equal(t, "internal_error", env.Code)
}

func setupMTLSAgentServer(t *testing.T, handler http.Handler) (*httptest.Server, *tls.Config, *pki.CA) {
	t.Helper()
	ca, err := pki.InitCA()
	require.NoError(t, err, "InitCA")
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"exit-1.example.com"},
	)
	require.NoError(t, err, "IssueNodeCert")
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert")

	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err, "ServerTLSConfig")
	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err, "ClientTLSConfig")

	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = srvTLS
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, cliTLS, ca
}

func TestNewAgentClientValidation(t *testing.T) {
	ca, err := pki.InitCA()
	require.NoError(t, err, "InitCA")
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert")
	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err, "ClientTLSConfig")

	_, err = NewAgentClient("https://127.0.0.1:9223", nil, time.Second)
	require.ErrorIs(t, err, ErrInvalidClientConfig, "nil tlsCfg")
	_, err = NewAgentClient("http://127.0.0.1:9223", cliTLS, time.Second)
	require.ErrorIs(t, err, ErrInvalidClientConfig, "http scheme")
	_, err = NewAgentClient("https://user:pass@127.0.0.1:9223", cliTLS, time.Second)
	require.ErrorIs(t, err, ErrInvalidClientConfig, "credentials in URL")
	_, err = NewAgentClient("https://127.0.0.1:9223?foo=bar", cliTLS, time.Second)
	require.ErrorIs(t, err, ErrInvalidClientConfig, "query in URL")

	insecureTLS := cliTLS.Clone()
	insecureTLS.InsecureSkipVerify = true
	_, err = NewAgentClient("https://127.0.0.1:9223", insecureTLS, time.Second)
	require.ErrorIs(t, err, ErrInvalidClientConfig, "InsecureSkipVerify")

	tls12Cfg := cliTLS.Clone()
	tls12Cfg.MinVersion = tls.VersionTLS12
	_, err = NewAgentClient("https://127.0.0.1:9223", tls12Cfg, time.Second)
	require.ErrorIs(t, err, ErrInvalidClientConfig, "TLS 1.2 MinVersion")
}

func TestAgentClientAllEndpointsOverMTLS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PathHealth, func(w http.ResponseWriter, _ *http.Request) {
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
	mux.HandleFunc("GET "+PathMetrics, func(w http.ResponseWriter, _ *http.Request) {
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
	mux.HandleFunc("GET "+PathHostInfo, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, HostInfoResponse{
			Timestamp: 1764000000,
			Hostname:  "node-1.example.com",
			OS:        "linux",
			Distro:    "Debian GNU/Linux 12 (bookworm)",
			DistroID:  "debian",
			Kernel:    "6.1.0-28-amd64",
			Arch:      "amd64",
			UptimeSec: 86400,
			CPU: HostCPUInfo{
				Model: "Example Xeon E5-2680",
				Cores: 4,
			},
			Memory: HostMemoryInfo{
				RAMTotalBytes:  4 << 30,
				RAMUsedBytes:   1 << 30,
				RAMAvailBytes:  3 << 30,
				SwapTotalBytes: 1 << 30,
				SwapAvailBytes: 768 << 20,
				SwapUsedBytes:  256 << 20,
			},
			Disks: []HostDiskInfo{
				{
					Mountpoint: "/",
					Device:     "/dev/vda1",
					FSType:     "ext4",
					TotalBytes: 40 << 30,
					UsedBytes:  10 << 30,
					AvailBytes: 30 << 30,
					UsedPct:    25.0,
				},
			},
			Interfaces: []HostInterfaceInfo{
				{
					Name:  "eth0",
					IPv4:  []string{"198.51.100.10/24"},
					IPv6:  []string{"2001:db8::10/64"},
					MTU:   1500,
					State: "up",
					MAC:   "02:00:00:00:00:01",
				},
				{
					Name:  "wg0",
					IPv4:  []string{"10.250.0.2/24"},
					IPv6:  []string{"fd00:db8::2/64"},
					MTU:   1420,
					State: "unknown",
				},
			},
			TCPCongestion: "bbr",
			Connections: HostConnectionsInfo{
				TCP:         42,
				UDP:         11,
				TCPTimeWait: 5,
				Total:       53,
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
		if len(bytes.TrimSpace(req.DialerOutboundJSON)) > 0 && len(req.DialerChainJSON) > 0 {
			WriteError(w, http.StatusBadRequest, "invalid_request", "dialer_outbound_json and dialer_chain_json cannot both be set")
			return
		}
		WriteJSON(w, http.StatusOK, ProbeTransitResponse{
			OK:    true,
			RTTMs: 17,
		})
	})
	mux.HandleFunc("POST "+PathXrayRestart, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, RestartResponse{
			Restarted:   true,
			XrayVersion: "25.1.1",
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err, "NewAgentClient")
	defer client.CloseIdleConnections()

	ctx := context.Background()

	health, err := client.Health(ctx)
	require.NoError(t, err, "Health")
	assert.True(t, health.XrayRunning)
	assert.Equal(t, "exit", health.Role)
	assert.Len(t, health.ActiveInbounds, 2)
	require.NotNil(t, health.CertExpiryDays)
	assert.InDelta(t, 89.5, *health.CertExpiryDays, 1e-9)

	metrics, err := client.Metrics(ctx)
	require.NoError(t, err, "Metrics")
	assert.Equal(t, int64(1764000000), metrics.Timestamp)
	assert.InDelta(t, 12.5, metrics.System.CPUPct, 1e-9)
	assert.Len(t, metrics.UserTraffic, 1)

	hostInfo, err := client.GetHostInfo(ctx)
	require.NoError(t, err, "GetHostInfo")
	assert.Equal(t, int64(1764000000), hostInfo.Timestamp)
	assert.Equal(t, "node-1.example.com", hostInfo.Hostname)
	assert.Equal(t, "linux", hostInfo.OS)
	assert.Equal(t, "Debian GNU/Linux 12 (bookworm)", hostInfo.Distro)
	assert.Equal(t, "debian", hostInfo.DistroID)
	assert.Equal(t, "6.1.0-28-amd64", hostInfo.Kernel)
	assert.Equal(t, "amd64", hostInfo.Arch)
	assert.Equal(t, uint64(86400), hostInfo.UptimeSec)
	assert.Equal(t, "Example Xeon E5-2680", hostInfo.CPU.Model)
	assert.Equal(t, 4, hostInfo.CPU.Cores)
	assert.Equal(t, uint64(4<<30), hostInfo.Memory.RAMTotalBytes)
	assert.Equal(t, uint64(256<<20), hostInfo.Memory.SwapUsedBytes)
	require.Len(t, hostInfo.Disks, 1)
	assert.Equal(t, "/", hostInfo.Disks[0].Mountpoint)
	assert.InDelta(t, 25.0, hostInfo.Disks[0].UsedPct, 1e-9)
	require.Len(t, hostInfo.Interfaces, 2)
	assert.Equal(t, "eth0", hostInfo.Interfaces[0].Name)
	assert.Equal(t, []string{"198.51.100.10/24"}, hostInfo.Interfaces[0].IPv4)
	assert.Equal(t, []string{"2001:db8::10/64"}, hostInfo.Interfaces[0].IPv6)
	assert.Equal(t, "wg0", hostInfo.Interfaces[1].Name)
	assert.Empty(t, hostInfo.Interfaces[1].MAC)
	assert.Equal(t, "bbr", hostInfo.TCPCongestion)
	assert.Equal(t, 42, hostInfo.Connections.TCP)
	assert.Equal(t, 11, hostInfo.Connections.UDP)
	assert.Equal(t, 5, hostInfo.Connections.TCPTimeWait)
	assert.Equal(t, 53, hostInfo.Connections.Total)

	applyResp, err := client.ApplyConfig(ctx, &ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(`{"inbounds":[],"outbounds":[]}`),
		ExpectedHash: "sha256-1234",
	})
	require.NoError(t, err, "ApplyConfig")
	assert.True(t, applyResp.Applied)
	assert.Equal(t, "sha256-1234", applyResp.ConfigHash)

	syncResp, err := client.SyncUsers(ctx, &SyncUsersRequest{
		Inbounds: []InboundUsers{{
			Tag: "direct-v4",
			Users: []XrayUser{{
				UUID:  "00000000-0000-4000-8000-000000000001",
				Email: "alice@example.com",
			}},
		}},
	})
	require.NoError(t, err, "SyncUsers")
	assert.Equal(t, 1, syncResp.Added)
	assert.Equal(t, 2, syncResp.Unchanged)

	probeResp, err := client.ProbeUpstream(ctx, &ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"tag":"egress-1","protocol":"freedom"}`),
		ProbeURL:     "https://example.com/generate_204",
		TimeoutSec:   5,
	})
	require.NoError(t, err, "ProbeUpstream")
	assert.True(t, probeResp.OK)
	assert.Equal(t, "203.0.113.10", probeResp.EgressIP)
	assert.Equal(t, int64(48), probeResp.RTTMs)

	transitResp, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP:   "198.51.100.20",
		Port:       443,
		SNI:        "transit.example.com",
		TimeoutSec: 5,
	})
	require.NoError(t, err, "ProbeTransit")
	assert.True(t, transitResp.OK)
	assert.Equal(t, int64(17), transitResp.RTTMs)
	assert.Empty(t, transitResp.Error)

	restartResp, err := client.RestartXray(ctx)
	require.NoError(t, err, "RestartXray")
	assert.True(t, restartResp.Restarted)
	assert.Equal(t, "25.1.1", restartResp.XrayVersion)

	// Client-side fail-closed request validation.
	_, err = client.ApplyConfig(ctx, &ApplyConfigRequest{ConfigJSON: json.RawMessage(`{invalid`)})
	require.ErrorIs(t, err, ErrInvalidRequest, "invalid config_json")
	_, err = client.ProbeUpstream(ctx, &ProbeUpstreamRequest{OutboundJSON: json.RawMessage(`{}`), TimeoutSec: 11})
	require.ErrorIs(t, err, ErrInvalidRequest, "timeout_sec > 10")
	for _, badTransit := range []ProbeTransitRequest{
		{TargetIP: "", Port: 443, SNI: "transit.example.com"},
		{TargetIP: "198.51.100.20", Port: 0, SNI: "transit.example.com"},
		{TargetIP: "198.51.100.20", Port: 65536, SNI: "transit.example.com"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: ""},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", TimeoutSec: -1},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", TimeoutSec: 11},
	} {
		_, err = client.ProbeTransit(ctx, badTransit)
		require.ErrorIsf(t, err, ErrInvalidRequest, "ProbeTransit(%+v)", badTransit)
	}

	// Strict JSON round-trip & omitempty checks for ProbeTransit and HealthResponse.CertExpiryDays.
	rawHealthNoExpiry, err := json.Marshal(HealthResponse{AgentVersion: "0.1.0", Role: "exit"})
	require.NoError(t, err, "marshal HealthResponse")
	assert.NotContains(t, string(rawHealthNoExpiry), "cert_expiry_days")

	var badTransitReq ProbeTransitRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com","extra":1}`), &badTransitReq, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badTransitResp ProbeTransitResponse
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"ok":true,"rtt_ms":10,"unknown":true}`), &badTransitResp, DefaultMaxBodyBytes), ErrInvalidJSON)

	// ApplyConfigRequest.NoRestart round-trips strictly and omits false via omitempty.
	rawDefault, err := json.Marshal(ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(`{"inbounds":[]}`),
		ExpectedHash: "sha256-default",
	})
	require.NoError(t, err, "marshal default ApplyConfigRequest")
	assert.NotContains(t, string(rawDefault), "no_restart")

	rawNoRestart, err := json.Marshal(ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(`{"inbounds":[]}`),
		ExpectedHash: "sha256-norestart",
		NoRestart:    true,
	})
	require.NoError(t, err, "marshal no_restart ApplyConfigRequest")
	assert.Contains(t, string(rawNoRestart), `"no_restart":true`)

	var decodedNoRestart ApplyConfigRequest
	require.NoError(t, DecodeStrict(bytes.NewReader(rawNoRestart), &decodedNoRestart, DefaultMaxBodyBytes))
	assert.True(t, decodedNoRestart.NoRestart)
	assert.Equal(t, "sha256-norestart", decodedNoRestart.ExpectedHash)

	// HostInfoResponse omitempty, empty slices ([] not null), and nested unknown field rejection.
	rawMinimalHost, err := json.Marshal(HostInfoResponse{
		Timestamp: 1764000000,
		Hostname:  "node-2.example.com",
		OS:        "darwin",
		Distro:    "darwin",
		Kernel:    "darwin",
		Arch:      "arm64",
		Disks:     []HostDiskInfo{},
		Interfaces: []HostInterfaceInfo{
			{Name: "en0", IPv4: []string{}, IPv6: []string{}, MTU: 1500, State: "up"},
		},
	})
	require.NoError(t, err, "marshal minimal HostInfoResponse")
	assert.NotContains(t, string(rawMinimalHost), "distro_id")
	assert.NotContains(t, string(rawMinimalHost), `"mac"`)
	assert.NotContains(t, string(rawMinimalHost), "tcp_time_wait")
	assert.Contains(t, string(rawMinimalHost), `"disks":[]`)
	assert.Contains(t, string(rawMinimalHost), `"ipv4":[]`)
	assert.Contains(t, string(rawMinimalHost), `"ipv6":[]`)

	for _, badJSON := range []string{
		`{"timestamp":1,"extra":true}`,
		`{"cpu":{"model":"x","cores":1,"extra":true}}`,
		`{"memory":{"ram_total_bytes":1,"extra":true}}`,
		`{"disks":[{"mountpoint":"/","extra":true}]}`,
		`{"interfaces":[{"name":"eth0","ipv4":[],"ipv6":[],"mtu":1500,"state":"up","extra":true}]}`,
		`{"connections":{"tcp":1,"udp":2,"total":3,"extra":true}}`,
	} {
		var dst HostInfoResponse
		require.ErrorIs(t, DecodeStrict(strings.NewReader(badJSON), &dst, DefaultMaxBodyBytes), ErrInvalidJSON)
	}
}

func TestAgentClientErrorSanitizationAndStrictness(t *testing.T) {
	stopSlow := make(chan struct{})
	defer close(stopSlow)

	mux := http.NewServeMux()
	// 1. Structured API error containing a simulated PEM marker must be redacted.
	mux.HandleFunc("GET "+PathHealth, func(w http.ResponseWriter, _ *http.Request) {
		simulatedMarker := "-----BEGIN " + "PRIVATE KEY-----"
		WriteJSON(w, http.StatusInternalServerError, ErrorResponse{
			Code:  "internal_error",
			Error: "failed reading " + simulatedMarker + " sensitive",
		})
	})
	// 2. Non-JSON raw response must NEVER be echoed into error text.
	mux.HandleFunc("GET "+PathMetrics, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("raw secret body payload that must never leak"))
	})
	// 3. Unknown field in 200 response must be rejected by strict decoding.
	mux.HandleFunc("POST "+PathXrayRestart, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"restarted":true,"unknown_field":"boom"}`))
	})
	// 4. Redirects must be refused.
	mux.HandleFunc("POST "+PathXrayUsersSync, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/elsewhere", http.StatusFound)
	})
	// 5. Oversize response must be rejected cleanly by bounded read.
	mux.HandleFunc("PUT "+PathXrayConfig, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"applied":true,"config_hash":"` + strings.Repeat("x", 512) + `"}`))
	})
	// 6. Slow endpoint for context cancellation test.
	mux.HandleFunc("POST "+PathProbeUpstream, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stopSlow:
		}
	})

	srv, cliTLS, ca := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err, "NewAgentClient")
	defer client.CloseIdleConnections()

	ctx := context.Background()

	_, err = client.Health(ctx)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	assert.NotContains(t, err.Error(), "PRIVATE KEY", "error leaked sensitive PEM marker")
	assert.NotContains(t, err.Error(), "sensitive", "error leaked sensitive PEM marker")

	_, err = client.Metrics(ctx)
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
	assert.NotContains(t, err.Error(), "raw secret body", "error leaked raw non-JSON body")

	_, err = client.RestartXray(ctx)
	require.ErrorIs(t, err, ErrInvalidJSON, "unknown response field")

	_, err = client.SyncUsers(ctx, &SyncUsersRequest{})
	require.Error(t, err, "expected redirect to be rejected")

	// Bounded response read rejects oversize responses.
	client.maxResponseBytes = 128
	_, err = client.ApplyConfig(ctx, &ApplyConfigRequest{ConfigJSON: json.RawMessage(`{}`)})
	require.ErrorIs(t, err, ErrBodyTooLarge, "oversize response")
	client.maxResponseBytes = DefaultMaxBodyBytes

	// Context cancellation is preserved cleanly.
	cancelCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	_, err = client.ProbeUpstream(cancelCtx, &ProbeUpstreamRequest{OutboundJSON: json.RawMessage(`{}`)})
	require.ErrorIs(t, err, context.DeadlineExceeded)

	// Wrong client CN must be rejected by mTLS server.
	wrongClient, err := pki.IssueClientCert(ca, pki.WithCommonName("wrong-caller"))
	require.NoError(t, err, "IssueClientCert wrong")
	wrongTLS, err := pki.ClientTLSConfig(ca.CertPEM, wrongClient.CertPEM, wrongClient.KeyPEM, "127.0.0.1")
	require.NoError(t, err, "ClientTLSConfig wrong")
	badClient, err := NewAgentClient(srv.URL, wrongTLS, 5*time.Second)
	require.NoError(t, err, "NewAgentClient wrong")
	defer badClient.CloseIdleConnections()
	_, err = badClient.Health(ctx)
	require.Error(t, err, "expected mTLS server to reject wrong client CN")
}

func TestAgentClientGetHostInfoErrorsAndStrictness(t *testing.T) {
	stopSlow := make(chan struct{})
	defer close(stopSlow)

	var mode string
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PathHostInfo, func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "pem_error":
			marker := "-----BEGIN " + "PRIVATE KEY-----"
			WriteJSON(w, http.StatusInternalServerError, ErrorResponse{
				Code:  "hostinfo_error",
				Error: "failed with " + marker + " secret",
			})
		case "non_json_502":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("raw upstream gateway secret body"))
		case "unknown_field":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"timestamp":1,"unknown_field":"boom"}`))
		case "empty_body":
			w.WriteHeader(http.StatusOK)
		case "null_body":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("null"))
		case "oversize":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"hostname":"` + strings.Repeat("a", 512) + `"}`))
		case "slow":
			select {
			case <-r.Context().Done():
			case <-stopSlow:
			}
		}
	})

	srv, cliTLS, ca := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	var nilClient *AgentClient
	_, err = nilClient.GetHostInfo(ctx)
	require.ErrorIs(t, err, ErrInvalidClientConfig)

	var nilCtx context.Context
	_, err = client.GetHostInfo(nilCtx) //nolint:staticcheck // SA1012: intentionally testing nil context fail-closed guard
	require.ErrorIs(t, err, ErrInvalidRequest)

	mode = "pem_error"
	_, err = client.GetHostInfo(ctx)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	assert.NotContains(t, err.Error(), "PRIVATE KEY")
	assert.NotContains(t, err.Error(), "secret")

	mode = "non_json_502"
	_, err = client.GetHostInfo(ctx)
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
	assert.NotContains(t, err.Error(), "raw upstream gateway")

	mode = "unknown_field"
	_, err = client.GetHostInfo(ctx)
	require.ErrorIs(t, err, ErrInvalidJSON)

	mode = "empty_body"
	_, err = client.GetHostInfo(ctx)
	require.ErrorIs(t, err, ErrEmptyBody)

	mode = "null_body"
	_, err = client.GetHostInfo(ctx)
	require.ErrorIs(t, err, ErrInvalidJSON)

	mode = "oversize"
	client.maxResponseBytes = 128
	_, err = client.GetHostInfo(ctx)
	require.ErrorIs(t, err, ErrBodyTooLarge)
	client.maxResponseBytes = DefaultMaxBodyBytes

	mode = "slow"
	cancelCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	_, err = client.GetHostInfo(cancelCtx)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	wrongClient, err := pki.IssueClientCert(ca, pki.WithCommonName("wrong-caller"))
	require.NoError(t, err)
	wrongTLS, err := pki.ClientTLSConfig(ca.CertPEM, wrongClient.CertPEM, wrongClient.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	badClient, err := NewAgentClient(srv.URL, wrongTLS, 5*time.Second)
	require.NoError(t, err)
	defer badClient.CloseIdleConnections()
	_, err = badClient.GetHostInfo(ctx)
	require.Error(t, err)
}

func TestAgentClientDialerProbeRoundTripAndValidation(t *testing.T) {
	var (
		gotTransit  ProbeTransitRequest
		gotUpstream ProbeUpstreamRequest
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+PathProbeTransit, func(w http.ResponseWriter, r *http.Request) {
		var req ProbeTransitRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid transit probe request")
			return
		}
		gotTransit = req
		WriteJSON(w, http.StatusOK, ProbeTransitResponse{OK: true, RTTMs: 22})
	})
	mux.HandleFunc("POST "+PathProbeUpstream, func(w http.ResponseWriter, r *http.Request) {
		var req ProbeUpstreamRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid upstream probe request")
			return
		}
		gotUpstream = req
		WriteJSON(w, http.StatusOK, ProbeUpstreamResponse{OK: true, RTTMs: 31, StatusCode: http.StatusOK})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()
	dialer1 := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`)
	dialer2 := json.RawMessage(`{"protocol":"vless","settings":{"vnext":[{"address":"198.51.100.30","port":443}]}}`)

	// 1. ProbeTransit with DialerOutboundJSON (and empty DialerChainJSON slice) round-trips cleanly.
	respSingle, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP:           "198.51.100.20",
		Port:               443,
		SNI:                "transit.example.com",
		DialerOutboundJSON: dialer1,
		DialerChainJSON:    []json.RawMessage{},
	})
	require.NoError(t, err)
	assert.True(t, respSingle.OK)
	assert.JSONEq(t, string(dialer1), string(gotTransit.DialerOutboundJSON))
	assert.Empty(t, gotTransit.DialerChainJSON)

	// 2. ProbeTransit with DialerChainJSON round-trips ordered entries.
	respChain, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP:        "198.51.100.20",
		Port:            443,
		SNI:             "transit.example.com",
		DialerChainJSON: []json.RawMessage{dialer1, dialer2},
	})
	require.NoError(t, err)
	assert.True(t, respChain.OK)
	assert.Empty(t, gotTransit.DialerOutboundJSON)
	require.Len(t, gotTransit.DialerChainJSON, 2)
	assert.JSONEq(t, string(dialer1), string(gotTransit.DialerChainJSON[0]))
	assert.JSONEq(t, string(dialer2), string(gotTransit.DialerChainJSON[1]))

	// 3. ProbeUpstream with DialerChainJSON round-trips cleanly.
	upResp, err := client.ProbeUpstream(ctx, &ProbeUpstreamRequest{
		OutboundJSON:    dialer2,
		DialerChainJSON: []json.RawMessage{dialer1},
		ProbeURL:        "https://example.com/ip",
		TimeoutSec:      5,
	})
	require.NoError(t, err)
	assert.True(t, upResp.OK)
	require.Len(t, gotUpstream.DialerChainJSON, 1)
	assert.JSONEq(t, string(dialer1), string(gotUpstream.DialerChainJSON[0]))

	// 4. omitempty omits unset/empty dialer fields on wire.
	rawTransitDirect, err := json.Marshal(ProbeTransitRequest{
		TargetIP:        "198.51.100.20",
		Port:            443,
		SNI:             "transit.example.com",
		DialerChainJSON: []json.RawMessage{},
	})
	require.NoError(t, err)
	assert.NotContains(t, string(rawTransitDirect), "dialer_outbound_json")
	assert.NotContains(t, string(rawTransitDirect), "dialer_chain_json")

	rawUpstreamDirect, err := json.Marshal(ProbeUpstreamRequest{
		OutboundJSON:    dialer2,
		DialerChainJSON: []json.RawMessage{},
	})
	require.NoError(t, err)
	assert.NotContains(t, string(rawUpstreamDirect), "dialer_chain_json")

	// 5. DecodeStrict rejects unknown fields alongside new fields.
	var strictTransit ProbeTransitRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com","dialer_outbound_json":{},"extra":1}`), &strictTransit, DefaultMaxBodyBytes), ErrInvalidJSON)
	var strictUpstream ProbeUpstreamRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"outbound_json":{},"dialer_chain_json":[{}],"extra":1}`), &strictUpstream, DefaultMaxBodyBytes), ErrInvalidJSON)

	// 6. Client-side fail-closed validation rejects mutual exclusion and invalid/whitespace JSON.
	for _, badReq := range []ProbeTransitRequest{
		{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: dialer1,
			DialerChainJSON:    []json.RawMessage{dialer2},
		},
		{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: json.RawMessage("   "),
		},
		{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: json.RawMessage("{invalid"),
		},
		{
			TargetIP:        "198.51.100.20",
			Port:            443,
			SNI:             "transit.example.com",
			DialerChainJSON: []json.RawMessage{nil},
		},
		{
			TargetIP:        "198.51.100.20",
			Port:            443,
			SNI:             "transit.example.com",
			DialerChainJSON: []json.RawMessage{json.RawMessage(" \t ")},
		},
		{
			TargetIP:        "198.51.100.20",
			Port:            443,
			SNI:             "transit.example.com",
			DialerChainJSON: []json.RawMessage{dialer1, json.RawMessage("{bad")},
		},
	} {
		_, err = client.ProbeTransit(ctx, badReq)
		require.ErrorIsf(t, err, ErrInvalidRequest, "ProbeTransit(%+v)", badReq)
	}

	for _, badChain := range [][]json.RawMessage{
		{nil},
		{json.RawMessage("   ")},
		{dialer1, json.RawMessage("{invalid")},
	} {
		_, err = client.ProbeUpstream(ctx, &ProbeUpstreamRequest{
			OutboundJSON:    dialer2,
			DialerChainJSON: badChain,
		})
		require.ErrorIsf(t, err, ErrInvalidRequest, "ProbeUpstream(DialerChainJSON=%+v)", badChain)
	}
}

func TestAgentClientProbeTransitModesAndValidation(t *testing.T) {
	var (
		mu        sync.Mutex
		rawBodies []string
		ret400    bool
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+PathProbeTransit, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "read_error", "read failed")
			return
		}
		mu.Lock()
		rawBodies = append(rawBodies, string(raw))
		reject400 := ret400
		mu.Unlock()

		if reject400 {
			WriteError(w, http.StatusBadRequest, "invalid_json", "unknown field \"mode\"")
			return
		}
		var req ProbeTransitRequest
		if err := DecodeStrict(bytes.NewReader(raw), &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid transit probe request")
			return
		}
		WriteJSON(w, http.StatusOK, ProbeTransitResponse{OK: true, RTTMs: 11})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	// 1. Default Mode=="" omits "mode" on wire for old-agent TLS compatibility.
	respDefault, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP: "198.51.100.20",
		Port:     443,
		SNI:      "transit.example.com",
	})
	require.NoError(t, err)
	assert.True(t, respDefault.OK)

	// 2. Explicit Mode=="tls" sends "mode":"tls".
	respTLS, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP: "198.51.100.20",
		Port:     443,
		SNI:      "transit.example.com",
		Mode:     TransitProbeModeTLS,
	})
	require.NoError(t, err)
	assert.True(t, respTLS.OK)

	// 3. Mode=="tcp" allows empty SNI and empty DialerChainJSON slice, sends "mode":"tcp".
	respTCP, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP:        "10.250.0.2",
		Port:            8444,
		Mode:            TransitProbeModeTCP,
		DialerChainJSON: []json.RawMessage{},
	})
	require.NoError(t, err)
	assert.True(t, respTCP.OK)

	mu.Lock()
	require.Len(t, rawBodies, 3)
	assert.NotContains(t, rawBodies[0], `"mode"`)
	assert.Contains(t, rawBodies[1], `"mode":"tls"`)
	assert.Contains(t, rawBodies[2], `"mode":"tcp"`)
	mu.Unlock()

	// 4. Fail-closed client validation: unknown/non-canonical modes, missing SNI in TLS, dialers in TCP.
	for _, bad := range []ProbeTransitRequest{
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", Mode: "TCP"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", Mode: " tls"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", Mode: "tcp "},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", Mode: "http"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "", Mode: TransitProbeModeTLS},
		{TargetIP: "10.250.0.2", Port: 8444, Mode: TransitProbeModeTCP, DialerOutboundJSON: json.RawMessage(`{"protocol":"socks"}`)},
		{TargetIP: "10.250.0.2", Port: 8444, Mode: TransitProbeModeTCP, DialerOutboundJSON: json.RawMessage(`   `)},
		{TargetIP: "10.250.0.2", Port: 8444, Mode: TransitProbeModeTCP, DialerChainJSON: []json.RawMessage{json.RawMessage(`{"protocol":"socks"}`)}},
	} {
		_, err = client.ProbeTransit(ctx, bad)
		require.ErrorIsf(t, err, ErrInvalidRequest, "ProbeTransit(%+v)", bad)
	}

	// 5. Simulated older agent returning HTTP 400 for unknown "mode" yields sanitized *APIError.
	mu.Lock()
	ret400 = true
	mu.Unlock()
	_, err = client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP: "10.250.0.2",
		Port:     8444,
		Mode:     TransitProbeModeTCP,
	})
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, "invalid_json", apiErr.Code)
}

func TestAgentClientMultiCoreEndpointsAndStrictDTOs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PathHealth, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, HealthResponse{
			AgentVersion:   "0.3.0",
			XrayVersion:    "",
			XrayRunning:    false,
			CoreType:       "haproxy",
			CoreVersion:    "2.8.10",
			CoreRunning:    true,
			ConfigHash:     strings.Repeat("a", 64),
			UptimeSec:      120,
			ActiveInbounds: []string{"sni_443"},
			Role:           "node",
			Capabilities: &CoreCapabilities{
				SupportsL4Passthrough:  true,
				SupportsGracefulReload: true,
				SupportsRawConfig:      true,
				SupportsTemplateMode:   true,
			},
		})
	})
	mux.HandleFunc("GET "+PathCoreConfig, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, GetCoreConfigResponse{
			CoreType:       "haproxy",
			CoreVersion:    "2.8.10",
			CoreRunning:    true,
			Config:         "global\n  daemon\n",
			ConfigHash:     strings.Repeat("b", 64),
			ActiveInbounds: []string{"sni_443"},
			LastGoodHash:   strings.Repeat("c", 64),
		})
	})
	mux.HandleFunc("PUT "+PathCoreConfig, func(w http.ResponseWriter, r *http.Request) {
		var req ApplyCoreConfigRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid apply core config request")
			return
		}
		WriteJSON(w, http.StatusOK, ApplyCoreConfigResponse{
			Applied:     true,
			CoreType:    "haproxy",
			CoreVersion: "2.8.10",
			ConfigHash:  req.ExpectedHash,
		})
	})
	mux.HandleFunc("POST "+PathCoreValidate, func(w http.ResponseWriter, r *http.Request) {
		var req ValidateCoreConfigRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid validate core config request")
			return
		}
		WriteJSON(w, http.StatusOK, ValidateCoreConfigResponse{
			Valid:       true,
			CoreType:    "haproxy",
			CoreVersion: "2.8.10",
			ConfigHash:  strings.Repeat("d", 64),
		})
	})
	mux.HandleFunc("POST "+PathCoreRestart, func(w http.ResponseWriter, r *http.Request) {
		var req RestartCoreRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid restart core request")
			return
		}
		WriteJSON(w, http.StatusOK, RestartCoreResponse{
			Restarted:   true,
			CoreType:    "haproxy",
			CoreVersion: "2.8.10",
			Reloaded:    req.GracefulReload,
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	health, err := client.Health(ctx)
	require.NoError(t, err)
	assert.Equal(t, "haproxy", health.CoreType)
	assert.Equal(t, "2.8.10", health.CoreVersion)
	assert.True(t, health.CoreRunning)
	assert.False(t, health.XrayRunning)
	require.NotNil(t, health.Capabilities)
	assert.True(t, health.Capabilities.SupportsL4Passthrough)
	assert.True(t, health.Capabilities.SupportsGracefulReload)
	assert.False(t, health.Capabilities.SupportsLiveUserSync)

	getResp, err := client.GetCoreConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, "haproxy", getResp.CoreType)
	assert.Equal(t, "global\n  daemon\n", getResp.Config)
	assert.Equal(t, strings.Repeat("b", 64), getResp.ConfigHash)
	assert.Equal(t, strings.Repeat("c", 64), getResp.LastGoodHash)

	applyResp, err := client.ApplyCoreConfig(ctx, &ApplyCoreConfigRequest{
		CoreType:       "haproxy",
		Config:         "global\n  daemon\n",
		ExpectedHash:   strings.Repeat("e", 64),
		GracefulReload: true,
	})
	require.NoError(t, err)
	assert.True(t, applyResp.Applied)
	assert.Equal(t, "haproxy", applyResp.CoreType)
	assert.Equal(t, strings.Repeat("e", 64), applyResp.ConfigHash)

	valResp, err := client.ValidateCoreConfig(ctx, &ValidateCoreConfigRequest{
		CoreType: "haproxy",
		Config:   "global\n  daemon\n",
	})
	require.NoError(t, err)
	assert.True(t, valResp.Valid)
	assert.Equal(t, "haproxy", valResp.CoreType)

	restartResp, err := client.RestartCore(ctx, &RestartCoreRequest{GracefulReload: true})
	require.NoError(t, err)
	assert.True(t, restartResp.Restarted)
	assert.True(t, restartResp.Reloaded)
	assert.Equal(t, "haproxy", restartResp.CoreType)

	// nil RestartCoreRequest sends empty RestartCoreRequest{} cleanly.
	restartNilResp, err := client.RestartCore(ctx, nil)
	require.NoError(t, err)
	assert.True(t, restartNilResp.Restarted)
	assert.False(t, restartNilResp.Reloaded)

	// Fail-closed client validation.
	_, err = client.ApplyCoreConfig(ctx, nil)
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.ApplyCoreConfig(ctx, &ApplyCoreConfigRequest{Config: "   ", ExpectedHash: strings.Repeat("a", 64)})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.ApplyCoreConfig(ctx, &ApplyCoreConfigRequest{Config: "global\n", ExpectedHash: ""})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.ValidateCoreConfig(ctx, nil)
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.ValidateCoreConfig(ctx, &ValidateCoreConfigRequest{Config: " \t "})
	require.ErrorIs(t, err, ErrInvalidRequest)

	// Strict JSON unknown-field checks on new DTOs.
	var badApply ApplyCoreConfigRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"config":"a","expected_hash":"b","extra":true}`), &badApply, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badValidate ValidateCoreConfigRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"config":"a","extra":true}`), &badValidate, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badRestart RestartCoreRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"graceful_reload":true,"extra":true}`), &badRestart, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badStatus CoreStatus
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"core_type":"haproxy","extra":true}`), &badStatus, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badGet GetCoreConfigResponse
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"core_type":"haproxy","config":"","config_hash":"","extra":true}`), &badGet, DefaultMaxBodyBytes), ErrInvalidJSON)
}

func TestAgentClientAgentFirstCoreLifecycleAndMetricsDTOs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PathHealth, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, HealthResponse{
			AgentVersion:   "0.4.0",
			CoreType:       CoreTypeNone,
			CoreRunning:    false,
			CoreConfigured: false,
			UptimeSec:      15,
			ActiveInbounds: []string{},
			Role:           "node",
			Capabilities: &CoreCapabilities{
				SupportsUpstreamProbe: false,
				SupportsTransitProbe:  true,
				SupportsCoreSwitch:    true,
			},
			InstalledCores: []InstalledCoreInfo{
				{
					Type:          CoreTypeXray,
					Available:     true,
					Version:       "25.4.0",
					ServiceActive: false,
					BinaryPath:    "/usr/local/bin/xray",
					Managed:       false,
				},
				{
					Type:          CoreTypeHAProxy,
					Available:     false,
					ServiceActive: false,
					Managed:       false,
				},
			},
		})
	})
	mux.HandleFunc("GET "+PathMetrics, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, MetricsResponse{
			Timestamp: 1764000100,
			System: SystemMetrics{
				CPUPct:        5.5,
				MemTotalBytes: 2 << 30,
				MemUsedBytes:  512 << 20,
			},
			UserTraffic:  []UserTrafficDelta{},
			TrafficError: "agent: failed to query live user traffic stats",
		})
	})
	mux.HandleFunc("POST "+PathCoreActivate, func(w http.ResponseWriter, r *http.Request) {
		var req ActivateCoreRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "invalid activate core request")
			return
		}
		WriteJSON(w, http.StatusOK, ActivateCoreResponse{
			CoreType:         req.CoreType,
			PreviousCoreType: CoreTypeNone,
			StoppedPrevious:  false,
			Active:           true,
			CoreVersion:      "25.4.0",
			Capabilities: &CoreCapabilities{
				SupportsClientTermination: true,
				SupportsLiveUserSync:      true,
				SupportsTrafficStats:      true,
				SupportsUpstreamProbe:     true,
				SupportsTransitProbe:      true,
				SupportsCoreSwitch:        true,
			},
			InstalledCores: []InstalledCoreInfo{
				{
					Type:          CoreTypeXray,
					Available:     true,
					Version:       "25.4.0",
					ServiceActive: false,
					BinaryPath:    "/usr/local/bin/xray",
					Managed:       true,
				},
			},
		})
	})
	mux.HandleFunc("POST "+PathCoreStop, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, StopCoreResponse{
			Stopped:  true,
			CoreType: CoreTypeXray,
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	health, err := client.Health(ctx)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeNone, health.CoreType)
	assert.False(t, health.CoreConfigured)
	assert.False(t, health.CoreRunning)
	require.NotNil(t, health.Capabilities)
	assert.False(t, health.Capabilities.SupportsUpstreamProbe)
	assert.True(t, health.Capabilities.SupportsTransitProbe)
	assert.True(t, health.Capabilities.SupportsCoreSwitch)
	require.Len(t, health.InstalledCores, 2)
	assert.Equal(t, CoreTypeXray, health.InstalledCores[0].Type)
	assert.True(t, health.InstalledCores[0].Available)
	assert.Equal(t, "/usr/local/bin/xray", health.InstalledCores[0].BinaryPath)

	metrics, err := client.Metrics(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint64(2<<30), metrics.System.MemTotalBytes)
	assert.Empty(t, metrics.UserTraffic)
	assert.Equal(t, "agent: failed to query live user traffic stats", metrics.TrafficError)

	actResp, err := client.ActivateCore(ctx, &ActivateCoreRequest{CoreType: " XRAY "})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeXray, actResp.CoreType)
	assert.Equal(t, CoreTypeNone, actResp.PreviousCoreType)
	assert.False(t, actResp.StoppedPrevious)
	assert.True(t, actResp.Active)
	assert.Equal(t, "25.4.0", actResp.CoreVersion)
	require.NotNil(t, actResp.Capabilities)
	assert.True(t, actResp.Capabilities.SupportsCoreSwitch)
	require.Len(t, actResp.InstalledCores, 1)
	assert.True(t, actResp.InstalledCores[0].Managed)

	stopResp, err := client.StopCore(ctx)
	require.NoError(t, err)
	assert.True(t, stopResp.Stopped)
	assert.Equal(t, CoreTypeXray, stopResp.CoreType)
	assert.Empty(t, stopResp.Error)

	// Fail-closed client validation on ActivateCore.
	_, err = client.ActivateCore(ctx, nil)
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.ActivateCore(ctx, &ActivateCoreRequest{CoreType: ""})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.ActivateCore(ctx, &ActivateCoreRequest{CoreType: "nginx"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	actSingbox, err := client.ActivateCore(ctx, &ActivateCoreRequest{CoreType: " SINGBOX "})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeSingbox, actSingbox.CoreType)

	// omitempty checks & strict unknown field rejection.
	rawMetricsOK, err := json.Marshal(MetricsResponse{Timestamp: 1, UserTraffic: []UserTrafficDelta{}})
	require.NoError(t, err)
	assert.NotContains(t, string(rawMetricsOK), "traffic_error")

	var badActivateReq ActivateCoreRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"core_type":"xray","extra":1}`), &badActivateReq, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badActivateResp ActivateCoreResponse
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"core_type":"xray","extra":1}`), &badActivateResp, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badStopResp StopCoreResponse
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"stopped":true,"core_type":"xray","extra":1}`), &badStopResp, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badInstalled InstalledCoreInfo
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"type":"xray","available":true,"extra":1}`), &badInstalled, DefaultMaxBodyBytes), ErrInvalidJSON)
}

func TestAgentClientCoreInstallAndUploadContracts(t *testing.T) {
	validSHA := strings.Repeat("ab", 32)
	var (
		gotURLReq      InstallCoreRequest
		gotUploadBytes []byte
		gotHeaders     http.Header
	)

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+PathCoreInstall, func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, DecodeStrict(r.Body, &gotURLReq, DefaultMaxBodyBytes))
		WriteJSON(w, http.StatusAccepted, InstallCoreResponse{
			JobID:    "inst-url-1",
			CoreType: gotURLReq.CoreType,
			Version:  gotURLReq.Version,
			State:    CoreInstallStateDownloading,
		})
	})
	mux.HandleFunc("POST "+PathCoreInstallUpload, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "application/octet-stream", r.Header.Get("Content-Type"))
		gotHeaders = r.Header.Clone()
		var err error
		gotUploadBytes, err = io.ReadAll(r.Body)
		assert.NoError(t, err)
		WriteJSON(w, http.StatusAccepted, InstallCoreResponse{
			JobID:    "inst-upload-1",
			CoreType: r.Header.Get(HeaderCoreType),
			Version:  r.Header.Get(HeaderCoreVersion),
			State:    CoreInstallStateVerifying,
		})
	})
	mux.HandleFunc("GET "+PathCoreInstallStatus, func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, InstallCoreStatusResponse{
			JobID:           "inst-upload-1",
			CoreType:        CoreTypeXray,
			State:           CoreInstallStateSucceeded,
			Version:         "v25.4.0",
			PreviousVersion: "v25.3.0",
			Reinstall:       true,
			ProgressPct:     100,
			StartedAt:       "2026-12-04T20:00:00Z",
			FinishedAt:      "2026-12-04T20:00:05Z",
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	// 1. Direct URL install RPC.
	urlResp, err := client.InstallCore(ctx, &InstallCoreRequest{
		CoreType:  " XRAY ",
		Version:   "v25.4.0",
		SHA256:    strings.ToUpper(validSHA),
		SourceURL: "https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
		Format:    "ZIP",
		Reinstall: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "inst-url-1", urlResp.JobID)
	assert.Equal(t, CoreTypeXray, urlResp.CoreType)
	assert.Equal(t, "v25.4.0", urlResp.Version)
	assert.Equal(t, CoreInstallStateDownloading, urlResp.State)
	assert.Equal(t, CoreTypeXray, gotURLReq.CoreType)
	assert.Equal(t, validSHA, gotURLReq.SHA256)
	assert.Equal(t, CoreInstallFormatZip, gotURLReq.Format)
	assert.True(t, gotURLReq.Reinstall)

	// 2. Streaming upload RPC over dedicated transfer client.
	payload := []byte("fake-xray-binary-bytes")
	upResp, err := client.InstallCoreUpload(ctx, InstallCoreUploadParams{
		CoreType:  "xray",
		Version:   "v25.4.0",
		SHA256:    validSHA,
		Format:    CoreInstallFormatBinary,
		Reinstall: true,
	}, bytes.NewReader(payload))
	require.NoError(t, err)
	assert.Equal(t, "inst-upload-1", upResp.JobID)
	assert.Equal(t, CoreInstallStateVerifying, upResp.State)
	assert.Equal(t, payload, gotUploadBytes)
	assert.Equal(t, CoreTypeXray, gotHeaders.Get(HeaderCoreType))
	assert.Equal(t, "v25.4.0", gotHeaders.Get(HeaderCoreVersion))
	assert.Equal(t, validSHA, gotHeaders.Get(HeaderCoreSHA256))
	assert.Equal(t, CoreInstallFormatBinary, gotHeaders.Get(HeaderCoreFormat))
	assert.Equal(t, "true", gotHeaders.Get(HeaderCoreReinstall))

	// 3. Status polling RPC.
	st, err := client.GetCoreInstallStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, "inst-upload-1", st.JobID)
	assert.Equal(t, CoreTypeXray, st.CoreType)
	assert.Equal(t, CoreInstallStateSucceeded, st.State)
	assert.Equal(t, "v25.4.0", st.Version)
	assert.Equal(t, "v25.3.0", st.PreviousVersion)
	assert.True(t, st.Reinstall)
	assert.Equal(t, 100, st.ProgressPct)

	// 4. Client-side fail-closed validation.
	_, err = client.InstallCore(ctx, nil)
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeHAProxy, Version: "v1.0.0", SHA256: validSHA, SourceURL: "https://example.com/a"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeXray, Version: "", SHA256: validSHA, SourceURL: "https://example.com/a"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeXray, Version: "v1.0.0", SHA256: "not-hex", SourceURL: "https://example.com/a"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeXray, Version: "v1.0.0", SHA256: strings.Repeat("zz", 32), SourceURL: "https://example.com/a"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeXray, Version: "v1.0.0", SHA256: validSHA, SourceURL: ""})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeXray, Version: "v1.0.0", SHA256: validSHA, SourceURL: "https://example.com/a", Format: "tar.gz"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeSingbox, Version: "v1.11.4", SHA256: validSHA, SourceURL: "https://github.com/SagerNet/sing-box/releases/download/v1.11.4/sing-box-1.11.4-linux-amd64.tar.gz", Format: CoreInstallFormatTarGz})
	require.NoError(t, err)
	_, err = client.InstallCore(ctx, &InstallCoreRequest{CoreType: CoreTypeSingbox, Version: "v1.11.4", SHA256: validSHA, SourceURL: "https://example.com/a", Format: CoreInstallFormatZip})
	require.ErrorIs(t, err, ErrInvalidRequest)

	_, err = client.InstallCoreUpload(ctx, InstallCoreUploadParams{CoreType: CoreTypeXray, Version: "v1.0.0", SHA256: validSHA}, nil)
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCoreUpload(ctx, InstallCoreUploadParams{CoreType: CoreTypeHAProxy, Version: "v1.0.0", SHA256: validSHA}, bytes.NewReader(payload))
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCoreUpload(ctx, InstallCoreUploadParams{CoreType: CoreTypeXray, Version: "v1.0.0", SHA256: validSHA, Format: "tar"}, bytes.NewReader(payload))
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InstallCoreUpload(ctx, InstallCoreUploadParams{CoreType: CoreTypeSingbox, Version: "v1.11.4", SHA256: validSHA, Format: CoreInstallFormatTarGz}, bytes.NewReader(payload))
	require.NoError(t, err)

	// 5. Strict JSON unknown field rejection & SupportsCoreInstall serialization.
	var badInstallReq InstallCoreRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"core_type":"xray","extra":1}`), &badInstallReq, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badInstallResp InstallCoreResponse
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"job_id":"1","extra":1}`), &badInstallResp, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badStatusResp InstallCoreStatusResponse
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"state":"idle","extra":1}`), &badStatusResp, DefaultMaxBodyBytes), ErrInvalidJSON)

	rawCaps, err := json.Marshal(CoreCapabilities{SupportsCoreInstall: true})
	require.NoError(t, err)
	assert.Contains(t, string(rawCaps), `"supports_core_install":true`)
}

func TestAgentClientSyncMirrorsAndHealthExtensions(t *testing.T) {
	var (
		mu          sync.Mutex
		gotRequests []SyncMirrorsRequest
		gotRawBody  []byte
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PathHealth, func(w http.ResponseWriter, _ *http.Request) {
		expiry := "2027-01-01T00:00:00Z"
		WriteJSON(w, http.StatusOK, HealthResponse{
			AgentVersion:          "0.2.0",
			Role:                  "entry",
			MirrorSupported:       true,
			CanBindPrivilegedPort: true,
			Mirrors: []MirrorRuntimeStatus{
				{
					ID:           11,
					Domain:       "sub.example.com",
					ListenPort:   2096,
					Running:      true,
					CertNotAfter: &expiry,
				},
			},
		})
	})
	mux.HandleFunc("PUT "+PathMirrorsSync, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req SyncMirrorsRequest
		if err := DecodeStrict(bytes.NewReader(raw), &req, DefaultMaxBodyBytes); err != nil {
			WriteJSON(w, http.StatusBadRequest, ErrorResponse{Code: "invalid_json", Error: err.Error()})
			return
		}
		mu.Lock()
		gotRequests = append(gotRequests, req)
		gotRawBody = raw
		mu.Unlock()

		resp := SyncMirrorsResponse{
			Mirrors: make([]MirrorRuntimeStatus, len(req.Mirrors)),
		}
		for i, m := range req.Mirrors {
			resp.Mirrors[i] = MirrorRuntimeStatus{
				ID:         m.ID,
				Domain:     m.Domain,
				ListenPort: m.ListenPort,
				Running:    true,
			}
		}
		WriteJSON(w, http.StatusOK, resp)
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()
	health, err := client.Health(ctx)
	require.NoError(t, err)
	assert.True(t, health.MirrorSupported)
	assert.True(t, health.CanBindPrivilegedPort)
	require.Len(t, health.Mirrors, 1)
	assert.Equal(t, "sub.example.com", health.Mirrors[0].Domain)
	assert.True(t, health.Mirrors[0].Running)
	require.NotNil(t, health.Mirrors[0].CertNotAfter)

	syncResp, err := client.SyncMirrors(ctx, &SyncMirrorsRequest{
		Mirrors: []MirrorSyncItem{
			{
				ID:         11,
				Domain:     " sub.example.com ",
				ListenPort: 2096,
				CertPEM:    "CERT",
				KeyPEM:     "KEY",
				SubPrefix:  "s",
			},
		},
	})
	require.NoError(t, err)
	require.Len(t, syncResp.Mirrors, 1)
	assert.Equal(t, int64(11), syncResp.Mirrors[0].ID)
	assert.Equal(t, "sub.example.com", syncResp.Mirrors[0].Domain)
	assert.True(t, syncResp.Mirrors[0].Running)

	// Empty slice sync disables/removes all mirrors cleanly (JSON array, never null).
	emptyResp, err := client.SyncMirrors(ctx, &SyncMirrorsRequest{})
	require.NoError(t, err)
	assert.Empty(t, emptyResp.Mirrors)
	mu.Lock()
	assert.Contains(t, string(gotRawBody), `"mirrors":[]`)
	require.Len(t, gotRequests, 2)
	assert.Equal(t, MirrorListenModeDedicatedPort, gotRequests[0].Mirrors[0].ListenMode)
	mu.Unlock()

	// Client-side validation rejects malformed items fail-closed.
	validItem := MirrorSyncItem{
		ID:         1,
		Domain:     "sub.example.com",
		ListenMode: MirrorListenModeDedicatedPort,
		ListenPort: 2096,
		CertPEM:    "CERT",
		KeyPEM:     "KEY",
		SubPrefix:  "s",
	}
	_, err = client.SyncMirrors(ctx, nil)
	require.ErrorIs(t, err, ErrInvalidRequest)

	badDomain := validItem
	badDomain.Domain = " "
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{badDomain}})
	require.ErrorIs(t, err, ErrInvalidRequest)

	badMode := validItem
	badMode.ListenMode = "nginx"
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{badMode}})
	require.ErrorIs(t, err, ErrInvalidRequest)

	badPort := validItem
	badPort.ListenPort = 70000
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{badPort}})
	require.ErrorIs(t, err, ErrInvalidRequest)

	badKey := validItem
	badKey.KeyPEM = ""
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{badKey}})
	require.ErrorIs(t, err, ErrInvalidRequest)

	badPrefix := validItem
	badPrefix.SubPrefix = " "
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{badPrefix}})
	require.ErrorIs(t, err, ErrInvalidRequest)

	badMuxMode := validItem
	badMuxMode.ListenMode = "agent_sni_mux"
	badMuxMode.ListenPort = 443
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{badMuxMode}})
	require.ErrorIs(t, err, ErrInvalidRequest)

	badHAPort := validItem
	badHAPort.ListenMode = MirrorListenModeHAProxySNI
	badHAPort.ListenPort = 2096
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{badHAPort}})
	require.ErrorIs(t, err, ErrInvalidRequest)

	haItem := validItem
	haItem.ListenMode = MirrorListenModeHAProxySNI
	haItem.ListenPort = 443
	haResp, err := client.SyncMirrors(ctx, &SyncMirrorsRequest{
		Mirrors:           []MirrorSyncItem{haItem},
		HAProxyMirrorPort: 19443,
	})
	require.NoError(t, err)
	require.Len(t, haResp.Mirrors, 1)

	mu.Lock()
	require.Len(t, gotRequests, 3)
	assert.Equal(t, 19443, gotRequests[2].HAProxyMirrorPort)
	mu.Unlock()

	// Strict JSON unknown-field checks.
	var badReq SyncMirrorsRequest
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"mirrors":[],"extra":1}`), &badReq, DefaultMaxBodyBytes), ErrInvalidJSON)
	var badResp SyncMirrorsResponse
	require.ErrorIs(t, DecodeStrict(strings.NewReader(`{"mirrors":[],"extra":1}`), &badResp, DefaultMaxBodyBytes), ErrInvalidJSON)
}

func TestAgentClientMirrorACMEChallenge(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		reqs []MirrorACMEChallengeRequest
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+PathMirrorsACMEChallenge, func(w http.ResponseWriter, r *http.Request) {
		var req MirrorACMEChallengeRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
			return
		}
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		if req.Action == ACMEChallengeActionSet {
			exp := "2026-12-06T12:05:00Z"
			WriteJSON(w, http.StatusOK, MirrorACMEChallengeResponse{
				Active:    true,
				Domain:    req.Domain,
				ExpiresAt: &exp,
			})
			return
		}
		WriteJSON(w, http.StatusOK, MirrorACMEChallengeResponse{
			Active: false,
			Domain: req.Domain,
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()
	setResp, err := client.SetMirrorACMEChallenge(ctx, &MirrorACMEChallengeRequest{
		Domain:  "SUB.Example.COM",
		Action:  ACMEChallengeActionSet,
		CertPEM: "CERT",
		KeyPEM:  "KEY",
	})
	require.NoError(t, err)
	assert.True(t, setResp.Active)
	assert.Equal(t, "sub.example.com", setResp.Domain)
	require.NotNil(t, setResp.ExpiresAt)

	clearResp, err := client.SetMirrorACMEChallenge(ctx, &MirrorACMEChallengeRequest{
		Domain: "sub.example.com",
		Action: ACMEChallengeActionClear,
	})
	require.NoError(t, err)
	assert.False(t, clearResp.Active)

	mu.Lock()
	require.Len(t, reqs, 2)
	assert.Equal(t, 443, reqs[0].ListenPort)
	assert.Equal(t, MaxACMEChallengeTTLSec, reqs[0].TTLSec)
	mu.Unlock()

	// Invalid request inputs fail closed before HTTP calls.
	for _, bad := range []*MirrorACMEChallengeRequest{
		nil,
		{Domain: "", Action: ACMEChallengeActionSet, CertPEM: "C", KeyPEM: "K"},
		{Domain: "a.example.com", Action: "unknown"},
		{Domain: "a.example.com", Action: ACMEChallengeActionSet, CertPEM: "", KeyPEM: "K"},
		{Domain: "a.example.com", Action: ACMEChallengeActionSet, CertPEM: "C", KeyPEM: "K", TTLSec: 999},
		{Domain: "a.example.com", Action: ACMEChallengeActionSet, CertPEM: "C", KeyPEM: "K", ListenPort: 70000},
	} {
		_, err = client.SetMirrorACMEChallenge(ctx, bad)
		require.ErrorIs(t, err, ErrInvalidRequest)
	}
}

func TestAgentClientMetricsNegotiatesCumulativeHeaderAndLegacyCompatibility(t *testing.T) {
	var (
		mu             sync.Mutex
		legacyMode     bool
		receivedHeader string
	)

	mux := http.NewServeMux()
	mux.HandleFunc(PathMetrics, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedHeader = r.Header.Get(HeaderTrafficMode)
		isLegacy := legacyMode
		mu.Unlock()

		if isLegacy {
			WriteJSON(w, http.StatusOK, MetricsResponse{
				Timestamp:   1732500100,
				UserTraffic: []UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 100, DownlinkBytes: 200}},
			})
			return
		}
		WriteJSON(w, http.StatusOK, MetricsResponse{
			Timestamp:             1732500200,
			UserTraffic:           []UserTrafficDelta{},
			UserOnlineIPs:         []UserOnlineIP{{Email: "alice/main#c1", IP: "198.51.100.12", LastSeen: 1732500200}},
			TrafficAccountingMode: TrafficAccountingModeCumulative,
			CoreInstanceID:        "inv-abc:42:999",
			UserTrafficTotals: []UserTrafficDelta{
				{Email: "alice/main#c1", UplinkBytes: 5000, DownlinkBytes: 9000},
			},
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	// 1. New waygated + new agent: sends X-Waygate-Traffic-Mode: cumulative and receives raw totals.
	cumResp, err := client.Metrics(ctx)
	require.NoError(t, err)
	mu.Lock()
	assert.Equal(t, TrafficAccountingModeCumulative, receivedHeader)
	mu.Unlock()
	assert.Equal(t, TrafficAccountingModeCumulative, cumResp.TrafficAccountingMode)
	assert.Equal(t, "inv-abc:42:999", cumResp.CoreInstanceID)
	assert.Empty(t, cumResp.UserTraffic)
	require.Len(t, cumResp.UserTrafficTotals, 1)
	assert.Equal(t, int64(5000), cumResp.UserTrafficTotals[0].UplinkBytes)
	require.Len(t, cumResp.UserOnlineIPs, 1)

	// 2. New waygated + old agent: ignores header and decodes legacy deltas cleanly.
	mu.Lock()
	legacyMode = true
	mu.Unlock()

	legResp, err := client.Metrics(ctx)
	require.NoError(t, err)
	assert.Empty(t, legResp.TrafficAccountingMode)
	assert.Empty(t, legResp.CoreInstanceID)
	assert.Empty(t, legResp.UserTrafficTotals)
	require.Len(t, legResp.UserTraffic, 1)
	assert.Equal(t, int64(100), legResp.UserTraffic[0].UplinkBytes)

	// 3. Omitting new fields on legacy response keeps JSON strictly compatible with older DecodeStrict.
	encoded, err := json.Marshal(MetricsResponse{
		Timestamp:   1732500100,
		UserTraffic: []UserTrafficDelta{{Email: "alice/main", UplinkBytes: 10}},
	})
	require.NoError(t, err)
	var keys map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(encoded, &keys))
	assert.NotContains(t, keys, "traffic_accounting_mode")
	assert.NotContains(t, keys, "core_instance_id")
	assert.NotContains(t, keys, "user_traffic_totals")
}

func TestHeaderIncludeBuildTagsRollingUpgradeCompatibility(t *testing.T) {
	t.Parallel()

	var (
		mu             sync.Mutex
		healthHeader   string
		activateHeader string
		legacyAgent    bool
	)

	mux := http.NewServeMux()
	mux.HandleFunc(PathHealth, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		healthHeader = r.Header.Get(HeaderIncludeBuildTags)
		isLegacy := legacyAgent
		mu.Unlock()
		info := InstalledCoreInfo{Type: CoreTypeSingbox, Available: true, Version: "1.12.0"}
		if !isLegacy && healthHeader == "1" {
			info.BuildTags = &CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}
		}
		WriteJSON(w, http.StatusOK, HealthResponse{
			AgentVersion:   "2.0.0",
			CoreType:       CoreTypeSingbox,
			InstalledCores: []InstalledCoreInfo{info},
			ActiveInbounds: []string{},
		})
	})
	mux.HandleFunc(PathCoreActivate, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		activateHeader = r.Header.Get(HeaderIncludeBuildTags)
		isLegacy := legacyAgent
		mu.Unlock()
		info := InstalledCoreInfo{Type: CoreTypeSingbox, Available: true, Version: "1.12.0"}
		if !isLegacy && activateHeader == "1" {
			info.BuildTags = &CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}
		}
		WriteJSON(w, http.StatusOK, ActivateCoreResponse{
			CoreType:       CoreTypeSingbox,
			Active:         true,
			InstalledCores: []InstalledCoreInfo{info},
		})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()
	health, err := client.Health(ctx)
	require.NoError(t, err)
	require.Len(t, health.InstalledCores, 1)
	require.NotNil(t, health.InstalledCores[0].BuildTags)
	assert.Equal(t, CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}, *health.InstalledCores[0].BuildTags)

	act, err := client.ActivateCore(ctx, &ActivateCoreRequest{CoreType: CoreTypeSingbox})
	require.NoError(t, err)
	require.Len(t, act.InstalledCores, 1)
	require.NotNil(t, act.InstalledCores[0].BuildTags)

	mu.Lock()
	assert.Equal(t, "1", healthHeader)
	assert.Equal(t, "1", activateHeader)
	legacyAgent = true
	mu.Unlock()

	legHealth, err := client.Health(ctx)
	require.NoError(t, err)
	require.Len(t, legHealth.InstalledCores, 1)
	assert.Nil(t, legHealth.InstalledCores[0].BuildTags)

	// Omitting BuildTags keeps JSON strictly compatible with older DecodeStrict(DisallowUnknownFields).
	encoded, err := json.Marshal(InstalledCoreInfo{Type: CoreTypeSingbox, Available: true, Version: "1.12.0"})
	require.NoError(t, err)
	var keys map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(encoded, &keys))
	assert.NotContains(t, keys, "build_tags")
}

func TestAgentClientProbeTransitPayloadValidationAndResponse(t *testing.T) {
	var (
		mu       sync.Mutex
		lastBody string
		reply    ProbeTransitResponse
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+PathProbeTransit, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "read_error", "failed to read body")
			return
		}
		var req ProbeTransitRequest
		if err := DecodeStrict(bytes.NewReader(raw), &req, 4096); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		mu.Lock()
		lastBody = string(raw)
		out := reply
		mu.Unlock()
		WriteJSON(w, http.StatusOK, out)
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()
	ctx := context.Background()

	// 1. Omitted payload fields are absent on the wire (backwards-compatible with older agents).
	mu.Lock()
	reply = ProbeTransitResponse{OK: true, RTTMs: 9}
	mu.Unlock()
	respPlain, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP: "198.51.100.20",
		Port:     443,
		SNI:      "transit.example.com",
	})
	require.NoError(t, err)
	assert.True(t, respPlain.OK)
	mu.Lock()
	assert.NotContains(t, lastBody, "payload_bytes")
	assert.NotContains(t, lastBody, "payload_url")
	mu.Unlock()

	// 2. Payload request & stall response fields round-trip strictly.
	mu.Lock()
	reply = ProbeTransitResponse{
		OK:           false,
		RTTMs:        2010,
		Error:        "payload transfer stalled after 16384/65536 bytes: context deadline exceeded",
		FailureStage: TransitProbeStagePayload,
		BytesRead:    16384,
		PayloadStall: true,
	}
	mu.Unlock()
	respStall, err := client.ProbeTransit(ctx, ProbeTransitRequest{
		TargetIP:     "198.51.100.20",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: DefaultTransitPayloadBytes,
		PayloadURL:   "https://transit.example.com/probe.bin",
	})
	require.NoError(t, err)
	assert.False(t, respStall.OK)
	assert.Equal(t, TransitProbeStagePayload, respStall.FailureStage)
	assert.Equal(t, int64(16384), respStall.BytesRead)
	assert.True(t, respStall.PayloadStall)

	// 3. Invalid payload parameters fail closed on the client before making any RPC.
	for _, bad := range []ProbeTransitRequest{
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadBytes: -1},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadBytes: MinTransitPayloadBytes - 1},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadBytes: MaxTransitPayloadBytes + 1},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: " https://transit.example.com/p"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "https://transit.example.com/" + strings.Repeat("a", 2048)},
		{TargetIP: "10.250.0.2", Port: 8444, Mode: TransitProbeModeTCP, PayloadBytes: MinTransitPayloadBytes},
		{TargetIP: "10.250.0.2", Port: 8444, Mode: TransitProbeModeTCP, PayloadURL: "https://transit.example.com/p"},
	} {
		_, err = client.ProbeTransit(ctx, bad)
		require.ErrorIsf(t, err, ErrInvalidRequest, "ProbeTransit(%+v)", bad)
	}
}

func TestAgentClientInvalidateMirrorCache(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		reqs []InvalidateMirrorCacheRequest
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+PathMirrorsCacheInvalidate, func(w http.ResponseWriter, r *http.Request) {
		var req InvalidateMirrorCacheRequest
		if err := DecodeStrict(r.Body, &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
			return
		}
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		WriteJSON(w, http.StatusOK, InvalidateMirrorCacheResponse{OK: true})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()
	validUpper := strings.Repeat("AB", 32)
	resp, err := client.InvalidateMirrorCache(ctx, &InvalidateMirrorCacheRequest{TokenHash: validUpper})
	require.NoError(t, err)
	assert.True(t, resp.OK)

	mu.Lock()
	require.Len(t, reqs, 1)
	assert.Equal(t, strings.ToLower(validUpper), reqs[0].TokenHash)
	mu.Unlock()

	_, err = client.InvalidateMirrorCache(ctx, nil)
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InvalidateMirrorCache(ctx, &InvalidateMirrorCacheRequest{TokenHash: "short"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.InvalidateMirrorCache(ctx, &InvalidateMirrorCacheRequest{TokenHash: strings.Repeat("zz", 32)})
	require.ErrorIs(t, err, ErrInvalidRequest)
}

func TestAgentClientSyncMirrorsCacheEpochAndFlushHeaders(t *testing.T) {
	t.Parallel()

	var (
		mu          sync.Mutex
		gotEpoch    []string
		gotFlush    []string
		gotRawBody  []string
		decodedReqs []SyncMirrorsRequest
	)
	mux := http.NewServeMux()
	mux.HandleFunc("PUT "+PathMirrorsSync, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "read_error", err.Error())
			return
		}
		var req SyncMirrorsRequest
		if err := DecodeStrict(bytes.NewReader(raw), &req, DefaultMaxBodyBytes); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
			return
		}
		mu.Lock()
		gotEpoch = append(gotEpoch, r.Header.Get(HeaderMirrorCacheEpoch))
		gotFlush = append(gotFlush, r.Header.Get(HeaderMirrorCacheFlush))
		gotRawBody = append(gotRawBody, string(raw))
		decodedReqs = append(decodedReqs, req)
		mu.Unlock()
		WriteJSON(w, http.StatusOK, SyncMirrorsResponse{Mirrors: []MirrorRuntimeStatus{}})
	})

	srv, cliTLS, _ := setupMTLSAgentServer(t, mux)
	client, err := NewAgentClient(srv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	// 1. Default request sends no cache epoch/flush headers.
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{Mirrors: []MirrorSyncItem{}})
	require.NoError(t, err)

	// 2. Request with CacheEpoch and FlushCache transmits them via optional headers without adding JSON fields.
	_, err = client.SyncMirrors(ctx, &SyncMirrorsRequest{
		Mirrors:    []MirrorSyncItem{},
		CacheEpoch: 42,
		FlushCache: true,
	})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, decodedReqs, 2)
	assert.Empty(t, gotEpoch[0])
	assert.Empty(t, gotFlush[0])
	assert.Equal(t, "42", gotEpoch[1])
	assert.Equal(t, "1", gotFlush[1])
	assert.NotContains(t, gotRawBody[1], "cache_epoch")
	assert.NotContains(t, gotRawBody[1], "flush_cache")
}
