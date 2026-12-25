package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

func TestNodeProviderBindingsCreatePatchAndValidation(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	dnsProv := &store.Provider{Name: "dns-cf", Kind: "cloudflare", Category: "dns"}
	require.NoError(t, env.st.CreateProvider(t.Context(), dnsProv))

	// 1. Validation failures on create (unknown provider, secret keys/values, control chars, nulls).
	badCreates := []struct {
		name    string
		payload map[string]any
	}{
		{
			name: "unknown dns_provider_id",
			payload: map[string]any{
				"name":            "bad-node-1",
				"agent_addr":      "10.250.0.10:9223",
				"dns_provider_id": 999999,
			},
		},
		{
			name: "secret key in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-4",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"api_token": "secret-val"},
			},
		},
		{
			name: "password key in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-5",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"admin_password": "pw"},
			},
		},
		{
			name: "secret-like bearer value in meta",
			payload: map[string]any{
				"name":              "bad-node-6",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": "Bearer secret-abc"},
			},
		},
		{
			name: "control char in meta value",
			payload: map[string]any{
				"name":              "bad-node-7",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"zone_id": "123\n456"},
			},
		},
		{
			name: "value exceeds 512 runes",
			payload: map[string]any{
				"name":              "bad-node-8",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": strings.Repeat("a", 513)},
			},
		},
		{
			name: "camelCase privateKey in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-9",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"privateKey": "tok"},
			},
		},
		{
			name: "camelCase accessKey in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-10",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"accessKey": "tok"},
			},
		},
		{
			name: "hyphenated api-key in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-11",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"api-key": "tok"},
			},
		},
		{
			name: "hyphenated private-key in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-12",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"private-key": "tok"},
			},
		},
		{
			name: "hyphenated priv-key in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-13",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"priv-key": "tok"},
			},
		},
		{
			name: "dotted api.key in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-14",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"api.key": "tok"},
			},
		},
		{
			name: "uppercase API_TOKEN in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-15",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"API_TOKEN": "tok"},
			},
		},
		{
			name: "non-prefix Authorization Bearer value",
			payload: map[string]any{
				"name":              "bad-node-16",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": "Authorization: Bearer xyz"},
			},
		},
		{
			name: "non-prefix Basic auth value",
			payload: map[string]any{
				"name":              "bad-node-17",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": "Header: Basic dXNlcjpwYXNz"},
			},
		},
		{
			name: "inline api_key= credential value",
			payload: map[string]any{
				"name":              "bad-node-18",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": "api_key=xyz"},
			},
		},
		{
			name: "url-encoded bearer%20xyz credential value",
			payload: map[string]any{
				"name":              "bad-node-19",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": "bearer%20xyz"},
			},
		},
		{
			name: "socks5h URI value without credentials",
			payload: map[string]any{
				"name":              "bad-node-19a",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": "socks5h://proxy.example.com:1080"},
			},
		},
		{
			name: "socks5h URI value with credentials",
			payload: map[string]any{
				"name":              "bad-node-19b",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"note": "socks5h://user:pass@proxy.example.com:1080"},
			},
		},
		{
			name: "null map value in dns_provider_meta",
			payload: map[string]any{
				"name":              "bad-node-21",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": map[string]any{"k": nil},
			},
		},
		{
			name: "null dns_provider_meta on create",
			payload: map[string]any{
				"name":              "bad-node-22",
				"agent_addr":        "10.250.0.10:9223",
				"dns_provider_meta": nil,
			},
		},
	}

	for _, tc := range badCreates {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", tc.payload, sess)
		assert.Equalf(t, http.StatusBadRequest, rec.Code, "case=%s body=%s", tc.name, rec.Body.String())
	}

	// 2. Valid create with DNS provider binding & benign metadata keys.
	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "bound-node",
		"agent_addr":      "10.250.0.21:9223",
		"public_ipv4":     "198.51.100.21",
		"public_domain":   "bound.example.com",
		"dns_provider_id": dnsProv.ID,
		"dns_provider_meta": map[string]any{
			"zone_id":     "zone-1",
			"record_name": "bound.example.com",
			"ttl":         "120",
			"proxied":     "false",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var created NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.NotNil(t, created.DNSProviderID)
	assert.Equal(t, dnsProv.ID, *created.DNSProviderID)
	assert.Equal(t, map[string]string{
		"zone_id":     "zone-1",
		"record_name": "bound.example.com",
		"ttl":         "120",
		"proxied":     "false",
	}, created.DNSProviderMeta)

	// 3. Patch omitting provider fields preserves them.
	nodePath := "/api/v1/nodes/" + strconv.FormatInt(created.ID, 10)
	patchKeep := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"host_label_base": "Bound",
	}, sess)
	require.Equal(t, http.StatusOK, patchKeep.Code, patchKeep.Body.String())
	var kept NodeDTO
	require.NoError(t, json.Unmarshal(patchKeep.Body.Bytes(), &kept))
	require.NotNil(t, kept.DNSProviderID)
	assert.Equal(t, dnsProv.ID, *kept.DNSProviderID)
	assert.Equal(t, map[string]string{
		"zone_id":     "zone-1",
		"record_name": "bound.example.com",
		"ttl":         "120",
		"proxied":     "false",
	}, kept.DNSProviderMeta)

	// 4. Patch with null dns_provider_meta or null map values is rejected (400), while explicit null on dns_provider_id clears binding.
	badNullMeta := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"dns_provider_meta": nil,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badNullMeta.Code)
	badNullDNSMetaVal := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"dns_provider_meta": map[string]any{"k": nil},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badNullDNSMetaVal.Code)

	patchClear := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"dns_provider_id":   nil,
		"dns_provider_meta": map[string]any{},
	}, sess)
	require.Equal(t, http.StatusOK, patchClear.Code, patchClear.Body.String())
	var cleared NodeDTO
	require.NoError(t, json.Unmarshal(patchClear.Body.Bytes(), &cleared))
	assert.Nil(t, cleared.DNSProviderID)
	assert.Equal(t, map[string]string{}, cleared.DNSProviderMeta)
}

func TestNodeHostInfoEndpoint(t *testing.T) {
	t.Parallel()
	// Unwired NodeController -> 503.
	envUnwired := newTestEnv(t)
	sessUnwired := envUnwired.fastLogin(t)
	node := &store.Node{Name: "hi-node", AgentAddr: "10.250.0.15:9223", PublicIPv4: "198.51.100.15", Enabled: true}
	require.NoError(t, envUnwired.st.CreateNode(t.Context(), node))

	rec503 := envUnwired.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10)+"/hostinfo", nil, sessUnwired)
	assert.Equal(t, http.StatusServiceUnavailable, rec503.Code)

	// Wired NodeController.
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)
	require.NoError(t, env.st.CreateNode(t.Context(), node))
	nodePath := "/api/v1/nodes/" + strconv.FormatInt(node.ID, 10) + "/hostinfo"

	// Unauthenticated -> 401; invalid ID -> 400; missing node -> 404.
	assert.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodGet, nodePath, nil, nil).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/nodes/abc/hostinfo", nil, sess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodGet, "/api/v1/nodes/999999/hostinfo", nil, sess).Code)

	// Agent error -> 502 sanitized (must not leak raw transport/secret text).
	nc.EXPECT().GetNodeHostInfo(mock.Anything, node.ID).Return(nil, errors.New("dial tcp 10.250.0.15:9223: secret-internal-detail")).Once()
	rec502 := env.doReq(http.MethodGet, nodePath, nil, sess)
	assert.Equal(t, http.StatusBadGateway, rec502.Code)
	assert.NotContains(t, rec502.Body.String(), "secret-internal-detail")

	// Valid hostinfo normalizes nil slices to [] and surfaces detected public IPs.
	nc.EXPECT().GetNodeHostInfo(mock.Anything, node.ID).Return(&proto.HostInfoResponse{
		Timestamp:     1700000000,
		Hostname:      "hi-host",
		OS:            "linux",
		Distro:        "Debian 12",
		Kernel:        "6.1.0",
		Arch:          "amd64",
		UptimeSec:     1200,
		CPU:           proto.HostCPUInfo{Model: "EPYC", Cores: 2},
		Memory:        proto.HostMemoryInfo{RAMTotalBytes: 4096},
		Interfaces:    []proto.HostInterfaceInfo{{Name: "eth0", MTU: 1500, State: "up"}},
		DetectedIPv4:  "198.51.100.15",
		DetectedIPv6:  "2001:db8::15",
		TCPCongestion: "bbr",
		Connections:   proto.HostConnectionsInfo{TCP: 3, UDP: 1, Total: 4},
	}, nil).Once()
	rec200 := env.doReq(http.MethodGet, nodePath, nil, sess)
	require.Equal(t, http.StatusOK, rec200.Code, rec200.Body.String())
	assert.Contains(t, rec200.Body.String(), `"disks":[]`)
	assert.Contains(t, rec200.Body.String(), `"ipv4":[]`)
	assert.Contains(t, rec200.Body.String(), `"ipv6":[]`)
	var hiDTO NodeHostInfoDTO
	require.NoError(t, json.Unmarshal(rec200.Body.Bytes(), &hiDTO))
	assert.Equal(t, "198.51.100.15", hiDTO.DetectedIPv4)
	assert.Equal(t, "2001:db8::15", hiDTO.DetectedIPv6)
}

func TestNodeDetailEndpointLiveCapabilitiesCertsAndHostIPDrift(t *testing.T) {
	t.Parallel()
	pkiDir := filepath.Join(t.TempDir(), "pki")
	reg := ipmgmt.NewRegistry()

	env := newTestEnv(t, func(cfg *Config) {
		cfg.PKIDir = pkiDir
		cfg.ProviderCatalog = reg
	})
	sess := env.fastLogin(t)

	// Issue a CA and node certificates covering valid, expiring_soon, expired.
	baseNow := env.now
	ca, err := pki.InitCA(pki.WithClock(func() time.Time { return baseNow.Add(-72 * time.Hour) }), pki.WithValidity(365*24*time.Hour))
	require.NoError(t, err)

	issueAndSave := func(nodeName string, validFor time.Duration) {
		ck, iErr := pki.IssueNodeCert(
			ca,
			nodeName,
			[]netip.Addr{netip.MustParseAddr("198.51.100.10")},
			[]string{nodeName + ".example.com"},
			pki.WithClock(func() time.Time { return baseNow }),
			pki.WithValidity(validFor),
		)
		require.NoError(t, iErr)
		require.NoError(t, pki.SaveCertKey(
			filepath.Join(pkiDir, "nodes", nodeName+".crt"),
			filepath.Join(pkiDir, "nodes", nodeName+".key"),
			ck,
		))
	}
	issueAndSave("node-valid", 60*24*time.Hour)
	issueAndSave("node-soon", 15*24*time.Hour)
	ckExp, err := pki.IssueNodeCert(
		ca,
		"node-expired",
		[]netip.Addr{netip.MustParseAddr("198.51.100.12")},
		[]string{"expired.example.com"},
		pki.WithClock(func() time.Time { return baseNow.Add(-48 * time.Hour) }),
		pki.WithValidity(24*time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCertKey(
		filepath.Join(pkiDir, "nodes", "node-expired.crt"),
		filepath.Join(pkiDir, "nodes", "node-expired.key"),
		ckExp,
	))

	encCfg := func(m map[string]string) string {
		raw, mErr := json.Marshal(m)
		require.NoError(t, mErr)
		enc, eErr := env.box.EncryptString(string(raw))
		require.NoError(t, eErr)
		return enc
	}
	cfDNS := &store.Provider{
		Name:      "cf-main",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: encCfg(map[string]string{"api_token": "tok-cf", "zone_id": "zone-1"}),
	}
	require.NoError(t, env.st.CreateProvider(t.Context(), cfDNS))

	seenAt := baseNow.Add(-2 * time.Minute)
	detectedAt := baseNow.Add(-1 * time.Minute)
	nValid := &store.Node{
		Name:                "node-valid",
		AgentAddr:           "10.250.0.10:9223",
		PublicIPv4:          "198.51.100.10",
		PublicIPv6:          "2001:0db8:0000:0000::10",
		DetectedIPv4:        "198.51.100.10",
		DetectedIPv6:        "2001:db8::10",
		DetectedIPSource:    store.NodeDetectedIPSourceHostInterface,
		DetectedIPAt:        &detectedAt,
		PublicDomain:        "valid.example.com",
		DNSProviderID:       &cfDNS.ID,
		DNSProviderMetaJSON: `{"record_name":"valid.example.com"}`,
		LastSeenAt:          &seenAt,
		LastXrayVersion:     "25.3.6",
		LastConfigHash:      "cfg-hash-1",
		Enabled:             true,
	}
	nSoon := &store.Node{
		Name:             "node-soon",
		AgentAddr:        "10.250.0.11:9223",
		PublicIPv4:       "198.51.100.11",
		DetectedIPv4:     "203.0.113.11",
		DetectedIPv6:     "2001:db8::11",
		DetectedIPSource: store.NodeDetectedIPSourceTunnelPeer,
		DetectedIPAt:     &detectedAt,
		Enabled:          true,
	}
	nExpired := &store.Node{
		Name:       "node-expired",
		AgentAddr:  "10.250.0.12:9223",
		PublicIPv4: "198.51.100.12",
		Enabled:    true,
	}
	nNoCert := &store.Node{
		Name:       "node-nocert",
		AgentAddr:  "10.250.0.13:9223",
		PublicIPv4: "198.51.100.13",
		Enabled:    true,
	}
	for _, n := range []*store.Node{nValid, nSoon, nExpired, nNoCert} {
		require.NoError(t, env.st.CreateNode(t.Context(), n))
	}

	require.NoError(t, env.st.CreateChain(t.Context(), &store.Chain{
		Name:       "valid-chain",
		EntryPort:  443,
		EgressMode: "direct",
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &nValid.ID, TransitFamily: "ipv4"}},
	}))
	require.NoError(t, env.st.InsertMetricSample(t.Context(), &store.MetricSample{
		NodeID:        nValid.ID,
		TS:            baseNow.Unix(),
		CPUPct:        22.5,
		MemUsedBytes:  512 << 20,
		MemTotalBytes: 2048 << 20,
		NetRxBps:      1024,
		NetTxBps:      2048,
		DiskUsedPct:   35.0,
		Load1:         0.45,
		XrayUp:        true,
		ActiveUsers:   4,
	}))
	require.NoError(t, env.st.InsertIPCheck(t.Context(), &store.IPCheck{
		NodeID:    nValid.ID,
		IP:        "198.51.100.10",
		Family:    "ipv4",
		Port:      443,
		OK:        true,
		RTTMs:     12,
		Detail:    "ok",
		CheckedAt: baseNow,
	}))

	// 1. Valid node: canonical IPv6 matches -> zero drift; Cloudflare DNS + cert + chain + metric + IP check.
	rec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nValid.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assertNoSecretLeak(t, "node detail", rec.Body.String(), "tok-cf")

	var detail NodeDetailDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	assert.Equal(t, "198.51.100.10", detail.Node.DetectedIPv4)
	assert.Equal(t, "2001:db8::10", detail.Node.DetectedIPv6)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, detail.Node.DetectedIPSource)
	assert.NotNil(t, detail.Node.DetectedIPAt)
	assert.False(t, detail.Node.IPv4Drift)
	assert.False(t, detail.Node.IPv6Drift)
	require.NotNil(t, detail.DNSProvider)
	assert.True(t, detail.DNSProvider.Capabilities.CanManageDNS)
	assert.True(t, detail.DNSProvider.Capabilities.CanManageTXT)
	assert.Equal(t, pki.CertStatusValid, detail.MTLSCert.Status)
	assert.Equal(t, "node-valid", detail.MTLSCert.SubjectCN)
	assert.True(t, detail.XrayStatus.XrayUp)
	assert.Equal(t, 4, detail.XrayStatus.ActiveUsers)
	require.Len(t, detail.Chains, 1)
	assert.Equal(t, "valid-chain", detail.Chains[0].Name)
	require.NotNil(t, detail.LatestMetrics)
	assert.InDelta(t, 22.5, detail.LatestMetrics.CPUPct, 1e-6)
	require.Len(t, detail.LatestIPChecks, 1)

	// 2. Drifted node reports ipv4_drift & ipv6_drift + expiring_soon cert; applying detected IPs via PATCH clears drift.
	recSoon := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nSoon.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, recSoon.Code)
	var detailSoon NodeDetailDTO
	require.NoError(t, json.Unmarshal(recSoon.Body.Bytes(), &detailSoon))
	assert.True(t, detailSoon.Node.IPv4Drift)
	assert.True(t, detailSoon.Node.IPv6Drift)
	assert.Equal(t, store.NodeDetectedIPSourceTunnelPeer, detailSoon.Node.DetectedIPSource)
	assert.Equal(t, pki.CertStatusExpiringSoon, detailSoon.MTLSCert.Status)

	applyRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(nSoon.ID, 10), map[string]any{
		"public_ipv4": detailSoon.Node.DetectedIPv4,
		"public_ipv6": detailSoon.Node.DetectedIPv6,
	}, sess)
	require.Equal(t, http.StatusOK, applyRec.Code, applyRec.Body.String())
	var applied NodeDTO
	require.NoError(t, json.Unmarshal(applyRec.Body.Bytes(), &applied))
	assert.Equal(t, "203.0.113.11", applied.PublicIPv4)
	assert.Equal(t, "2001:db8::11", applied.PublicIPv6)
	assert.Equal(t, "203.0.113.11", applied.DetectedIPv4)
	assert.Equal(t, "2001:db8::11", applied.DetectedIPv6)
	assert.False(t, applied.IPv4Drift)
	assert.False(t, applied.IPv6Drift)

	// 3. Expired cert.
	recExp := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nExpired.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, recExp.Code)
	var detailExp NodeDetailDTO
	require.NoError(t, json.Unmarshal(recExp.Body.Bytes(), &detailExp))
	assert.Equal(t, pki.CertStatusExpired, detailExp.MTLSCert.Status)
	assert.False(t, detailExp.Node.IPv4Drift)

	// 4. Missing cert degrades cleanly.
	recNoCert := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nNoCert.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, recNoCert.Code)
	var detailNoCert NodeDetailDTO
	require.NoError(t, json.Unmarshal(recNoCert.Body.Bytes(), &detailNoCert))
	assert.Equal(t, pki.CertStatusUnavailable, detailNoCert.MTLSCert.Status)
	assert.Nil(t, detailNoCert.DNSProvider)
	assert.Nil(t, detailNoCert.LatestMetrics)
}

func TestCreateNodeJoinTokenPresetsValidation(t *testing.T) {
	t.Parallel()
	pkiDir := filepath.Join(t.TempDir(), "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))
	ca, err := pki.InitCA()
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"), ca))

	env := newTestEnv(t, func(cfg *Config) {
		cfg.PKIDir = pkiDir
		cfg.AgentTunnelEnabled = true
		cfg.AgentTunnelPublicURL = "tls://tunnel.example.com:9443"
	})
	sess := env.fastLogin(t)
	ctx := t.Context()

	dnsProv := &store.Provider{Name: "cf-join", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns"}
	require.NoError(t, env.st.CreateProvider(ctx, dnsProv))

	// Valid join token with DNS & IP presets succeeds and surfaces metadata in GET /api/v1/node-join-tokens.
	rec := env.doReq(http.MethodPost, "/api/v1/node-join-tokens", map[string]any{
		"node_name":         "edge-preset-1",
		"ttl_minutes":       30,
		"host_label_base":   "Finland",
		"public_domain":     "fi1.example.com",
		"public_ipv4":       "198.51.100.55",
		"public_ipv6":       "2001:db8::55",
		"enabled":           false,
		"dns_provider_id":   dnsProv.ID,
		"dns_provider_meta": map[string]string{"zone_id": "z-9", "record_name": "fi1.example.com"},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code)

	listRec := env.doReq(http.MethodGet, "/api/v1/node-join-tokens", nil, sess)
	require.Equal(t, http.StatusOK, listRec.Code)
	var listResp ListNodeJoinTokensResponse
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &listResp))
	require.Len(t, listResp.Items, 1)
	assert.Equal(t, "Finland", listResp.Items[0].HostLabelBase)
	assert.Equal(t, "fi1.example.com", listResp.Items[0].PublicDomain)
	assert.Equal(t, "198.51.100.55", listResp.Items[0].PublicIPv4)
	assert.Equal(t, "2001:db8::55", listResp.Items[0].PublicIPv6)
	assert.False(t, listResp.Items[0].Enabled)
	require.NotNil(t, listResp.Items[0].DNSProviderID)
	assert.Equal(t, dnsProv.ID, *listResp.Items[0].DNSProviderID)

	// Invalid presets fail closed with 400.
	badBodies := []map[string]any{
		{"public_ipv4": "not-an-ip"},
		{"public_ipv6": "198.51.100.55"},
		{"public_domain": "https://bad.example.com"},
		{"host_label_base": "bad\x00label"},
		{"dns_provider_id": int64(9999)},
		{"dns_provider_meta": map[string]string{"note": "Bearer leaked"}},
	}
	for _, body := range badBodies {
		badRec := env.doReq(http.MethodPost, "/api/v1/node-join-tokens", body, sess)
		assert.Equal(t, http.StatusBadRequest, badRec.Code, "expected 400 for body %+v", body)
	}

	// Omitting ttl_minutes defaults to 15 minutes.
	defaultRec := env.doReq(http.MethodPost, "/api/v1/node-join-tokens", map[string]any{
		"node_name": "edge-default-ttl",
	}, sess)
	require.Equal(t, http.StatusCreated, defaultRec.Code)
	var defaultResp CreateNodeJoinTokenResponse
	require.NoError(t, json.Unmarshal(defaultRec.Body.Bytes(), &defaultResp))
	assert.Equal(t, 15*time.Minute, defaultResp.ExpiresAt.Sub(env.now.UTC()))
}

func TestNodeDNSSyncEndpointValidationAndErrors(t *testing.T) {
	t.Parallel()
	// Unwired IPService -> 503.
	envUnwired := newTestEnv(t)
	sessUnwired := envUnwired.fastLogin(t)
	node := &store.Node{
		Name:         "dns-node",
		AgentAddr:    "10.250.0.41:9223",
		PublicIPv4:   "198.51.100.41",
		PublicDomain: "dns-node.example.com",
		Enabled:      true,
	}
	require.NoError(t, envUnwired.st.CreateNode(t.Context(), node))
	idStr := strconv.FormatInt(node.ID, 10)
	assert.Equal(t, http.StatusServiceUnavailable, envUnwired.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/dns/sync", nil, sessUnwired).Code)

	ipSvc := NewMockIPService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.IP = ipSvc
	})
	sess := env.fastLogin(t)
	require.NoError(t, env.st.CreateNode(t.Context(), node))
	idStr = strconv.FormatInt(node.ID, 10)
	path := "/api/v1/nodes/" + idStr + "/dns/sync"

	// Auth, CSRF, method, validation & 404.
	assert.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodPost, path, nil, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doReqWithHeaders(http.MethodPost, path, nil, sess, map[string]string{"X-Waygate-CSRF": ""}).Code)
	assert.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodGet, path, nil, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/abc/dns/sync", nil, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, path, map[string]any{"extra": true}, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, path, "null", sess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/nodes/999999/dns/sync", nil, sess).Code)

	// Error mapping: ErrInvalidConfig -> 400, ErrUnsupported -> 400, store.ErrConflict -> 409, generic -> 502.
	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(nil, ipmgmt.ErrInvalidConfig).Once()
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, path, map[string]any{}, sess).Code)

	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(nil, ipmgmt.ErrUnsupported).Once()
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, path, nil, sess).Code)

	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(nil, store.ErrConflict).Once()
	assert.Equal(t, http.StatusConflict, env.doReq(http.MethodPost, path, nil, sess).Code)

	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(nil, errors.New("upstream failed")).Once()
	assert.Equal(t, http.StatusBadGateway, env.doReq(http.MethodPost, path, nil, sess).Code)

	// 200 success.
	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(&NodeDNSSyncResponse{
		OK:           true,
		NodeID:       node.ID,
		ProviderID:   2,
		ProviderName: "cf-dns",
		ProviderKind: "cloudflare",
		Domain:       "dns-node.example.com",
		ZoneID:       "zone-1",
		Changes: []NodeDNSRecordChangeDTO{
			{
				Type:            "A",
				Name:            "dns-node.example.com",
				Action:          "updated",
				ZoneID:          "zone-1",
				RecordID:        "rec-a-1",
				PreviousContent: "192.0.2.1",
				Content:         "198.51.100.41",
				TTL:             120,
				Proxied:         false,
			},
		},
	}, nil).Once()
	rec := env.doReq(http.MethodPost, path, map[string]any{}, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var out NodeDNSSyncResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.True(t, out.OK)
	assert.Equal(t, "dns-node.example.com", out.Domain)
	require.Len(t, out.Changes, 1)
	assert.Equal(t, "updated", out.Changes[0].Action)
}

func TestFormatJoinCommandsAndShellSingleQuote(t *testing.T) {
	t.Parallel()
	caFP := strings.Repeat("a", 64)

	assert.Equal(t, "''", shellSingleQuote(""))
	assert.Equal(t, `'plain-value'`, shellSingleQuote("plain-value"))
	assert.Equal(t, `'it'"'"'s a $(test)'`, shellSingleQuote("it's a $(test)"))

	oneLiner := formatJoinCommand("tls://tunnel.example.com:9443", "wgj_tok'1", caFP, "edge-01")
	assert.Equal(
		t,
		"curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_tok'\"'\"'1' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '"+caFP+"' --name 'edge-01'",
		oneLiner,
	)
	assert.NotContains(t, oneLiner, "--token")

	oneLinerNoName := formatJoinCommand("tls://tunnel.example.com:9443", "wgj_tok", caFP, "")
	assert.NotContains(t, oneLinerNoName, "--name")
	assert.NotContains(t, oneLinerNoName, "--token")

	manual := formatManualJoinCommand("tls://tunnel.example.com:9443", "wgj_tok'1", caFP, "edge-01")
	assert.Equal(
		t,
		"WAYGATE_JOIN_TOKEN='wgj_tok'\"'\"'1' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '"+caFP+"' --name 'edge-01'",
		manual,
	)
	assert.NotContains(t, manual, "--token")

	manualNoName := formatManualJoinCommand("tls://tunnel.example.com:9443", "wgj_tok", caFP, "")
	assert.NotContains(t, manualNoName, "--name")
	assert.NotContains(t, manualNoName, "--token")
}

func TestCreateNodeJoinTokenReturnsOneLinerAndManualCommands(t *testing.T) {
	t.Parallel()
	pkiDir := filepath.Join(t.TempDir(), "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))
	ca, err := pki.InitCA()
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"), ca))

	env := newTestEnv(t, func(cfg *Config) {
		cfg.PKIDir = pkiDir
		cfg.AgentTunnelEnabled = true
		cfg.AgentTunnelPublicURL = "tls://tunnel.example.com:9443"
	})
	sess := env.fastLogin(t)

	rec := env.doReq(http.MethodPost, "/api/v1/node-join-tokens", map[string]any{
		"node_name":   "edge-inst-01",
		"ttl_minutes": 15,
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out CreateNodeJoinTokenResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.True(t, out.TunnelEnabled)
	assert.Equal(t, "edge-inst-01", out.NodeName)
	assert.Len(t, out.CASHA256, 64)
	assert.Equal(t, formatJoinCommand(out.ServerURL, out.Token, out.CASHA256, out.NodeName), out.JoinCommand)
	assert.Equal(t, formatManualJoinCommand(out.ServerURL, out.Token, out.CASHA256, out.NodeName), out.ManualJoinCommand)
	assert.Contains(t, out.JoinCommand, defaultAgentInstallerURL)
	assert.NotContains(t, out.JoinCommand, "--token")
	assert.NotContains(t, out.ManualJoinCommand, "--token")
}
