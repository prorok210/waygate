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
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	vmProv := &store.Provider{Name: "vm-manual", Kind: "manual", Category: "vm"}
	dnsProv := &store.Provider{Name: "dns-cf", Kind: "cloudflare", Category: "dns"}
	require.NoError(t, env.st.CreateProvider(t.Context(), vmProv))
	require.NoError(t, env.st.CreateProvider(t.Context(), dnsProv))

	// 1. Validation failures on create.
	badCreates := []struct {
		name    string
		payload map[string]any
	}{
		{
			name: "unknown ip_provider_id",
			payload: map[string]any{
				"name":           "bad-node-1",
				"agent_addr":     "10.250.0.10:9223",
				"ip_provider_id": 999999,
			},
		},
		{
			name: "dns provider in ip_provider_id",
			payload: map[string]any{
				"name":           "bad-node-2",
				"agent_addr":     "10.250.0.10:9223",
				"ip_provider_id": dnsProv.ID,
			},
		},
		{
			name: "vm provider in dns_provider_id",
			payload: map[string]any{
				"name":            "bad-node-3",
				"agent_addr":      "10.250.0.10:9223",
				"dns_provider_id": vmProv.ID,
			},
		},
		{
			name: "secret key in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-4",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"api_token": "secret-val"},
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
				"name":             "bad-node-6",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": "Bearer secret-abc"},
			},
		},
		{
			name: "control char in meta value",
			payload: map[string]any{
				"name":             "bad-node-7",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"server_id": "123\n456"},
			},
		},
		{
			name: "value exceeds 512 runes",
			payload: map[string]any{
				"name":             "bad-node-8",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": strings.Repeat("a", 513)},
			},
		},
		{
			name: "camelCase privateKey in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-9",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"privateKey": "tok"},
			},
		},
		{
			name: "camelCase accessKey in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-10",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"accessKey": "tok"},
			},
		},
		{
			name: "hyphenated api-key in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-11",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"api-key": "tok"},
			},
		},
		{
			name: "hyphenated private-key in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-12",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"private-key": "tok"},
			},
		},
		{
			name: "hyphenated priv-key in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-13",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"priv-key": "tok"},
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
			name: "uppercase API_TOKEN in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-15",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"API_TOKEN": "tok"},
			},
		},
		{
			name: "non-prefix Authorization Bearer value",
			payload: map[string]any{
				"name":             "bad-node-16",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": "Authorization: Bearer xyz"},
			},
		},
		{
			name: "non-prefix Basic auth value",
			payload: map[string]any{
				"name":             "bad-node-17",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": "Header: Basic dXNlcjpwYXNz"},
			},
		},
		{
			name: "inline api_key= credential value",
			payload: map[string]any{
				"name":             "bad-node-18",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": "api_key=xyz"},
			},
		},
		{
			name: "url-encoded bearer%20xyz credential value",
			payload: map[string]any{
				"name":             "bad-node-19",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": "bearer%20xyz"},
			},
		},
		{
			name: "null map value in ip_provider_meta",
			payload: map[string]any{
				"name":             "bad-node-20",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"k": nil},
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
			name: "null ip_provider_meta on create",
			payload: map[string]any{
				"name":             "bad-node-22",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": nil,
			},
		},
	}

	for _, tc := range badCreates {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", tc.payload, sess)
		assert.Equalf(t, http.StatusBadRequest, rec.Code, "case=%s body=%s", tc.name, rec.Body.String())
	}

	// 2. Valid create with provider bindings & benign metadata keys.
	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":           "bound-node",
		"agent_addr":     "10.250.0.21:9223",
		"public_ipv4":    "198.51.100.21",
		"public_domain":  "bound.example.com",
		"ip_provider_id": vmProv.ID,
		"ip_provider_meta": map[string]any{
			"server_id":     "101",
			"location":      "fsn1",
			"datacenter":    "fsn1-dc14",
			"primary_ip_id": "500",
		},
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
	require.NotNil(t, created.IPProviderID)
	assert.Equal(t, vmProv.ID, *created.IPProviderID)
	assert.Equal(t, map[string]string{
		"server_id":     "101",
		"location":      "fsn1",
		"datacenter":    "fsn1-dc14",
		"primary_ip_id": "500",
	}, created.IPProviderMeta)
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
	require.NotNil(t, kept.IPProviderID)
	assert.Equal(t, vmProv.ID, *kept.IPProviderID)
	assert.Equal(t, map[string]string{
		"server_id":     "101",
		"location":      "fsn1",
		"datacenter":    "fsn1-dc14",
		"primary_ip_id": "500",
	}, kept.IPProviderMeta)

	// 4. Patch with null ip_provider_meta or null map values is rejected (400), while explicit null on *_provider_id clears bindings.
	badNullMeta := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"ip_provider_meta": nil,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badNullMeta.Code)
	badNullMetaVal := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"ip_provider_meta": map[string]any{"k": nil},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badNullMetaVal.Code)
	badNullDNSMetaVal := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"dns_provider_meta": map[string]any{"k": nil},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badNullDNSMetaVal.Code)

	patchClear := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"ip_provider_id":    nil,
		"ip_provider_meta":  map[string]any{},
		"dns_provider_id":   nil,
		"dns_provider_meta": map[string]any{},
	}, sess)
	require.Equal(t, http.StatusOK, patchClear.Code, patchClear.Body.String())
	var cleared NodeDTO
	require.NoError(t, json.Unmarshal(patchClear.Body.Bytes(), &cleared))
	assert.Nil(t, cleared.IPProviderID)
	assert.Nil(t, cleared.DNSProviderID)
	assert.Equal(t, map[string]string{}, cleared.IPProviderMeta)
	assert.Equal(t, map[string]string{}, cleared.DNSProviderMeta)
}

func TestNodeHostInfoEndpoint(t *testing.T) {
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

	// Valid hostinfo normalizes nil slices to [].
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
		TCPCongestion: "bbr",
		Connections:   proto.HostConnectionsInfo{TCP: 3, UDP: 1, Total: 4},
	}, nil).Once()
	rec200 := env.doReq(http.MethodGet, nodePath, nil, sess)
	require.Equal(t, http.StatusOK, rec200.Code, rec200.Body.String())
	assert.Contains(t, rec200.Body.String(), `"disks":[]`)
	assert.Contains(t, rec200.Body.String(), `"ipv4":[]`)
	assert.Contains(t, rec200.Body.String(), `"ipv6":[]`)
}

func TestNodeDetailEndpointLiveCapabilitiesCertsAndContext(t *testing.T) {
	pkiDir := filepath.Join(t.TempDir(), "pki")
	pluginDir := sharedServerPluginsDir(t)
	reg := ipmgmt.NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(t.Context(), pluginDir))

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
	// Expired relative to env.now (issued 2 days before env.now, valid 1 day).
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

	// Encrypt Hetzner primary vs floating and Cloudflare configs.
	encCfg := func(m map[string]string) string {
		raw, mErr := json.Marshal(m)
		require.NoError(t, mErr)
		enc, eErr := env.box.EncryptString(string(raw))
		require.NoError(t, eErr)
		return enc
	}
	hetznerPrimary := &store.Provider{
		Name:      "hz-primary",
		Kind:      "hetzner",
		Category:  "vm",
		ConfigEnc: encCfg(map[string]string{"api_token": "tok-primary"}),
	}
	hetznerFloating := &store.Provider{
		Name:      "hz-floating",
		Kind:      "hetzner",
		Category:  "vm",
		ConfigEnc: encCfg(map[string]string{"api_token": "tok-floating", "ip_type": "floating", "server_id": "102"}),
	}
	cfDNS := &store.Provider{
		Name:      "cf-main",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: encCfg(map[string]string{"api_token": "tok-cf", "zone_id": "zone-1"}),
	}
	pluginVM := &store.Provider{
		Name:      "plugin-vm",
		Kind:      "example-vm",
		Category:  "vm",
		ConfigEnc: encCfg(map[string]string{"api_token": "tok-plugin", "region": "eu-central"}),
	}
	for _, p := range []*store.Provider{hetznerPrimary, hetznerFloating, cfDNS, pluginVM} {
		require.NoError(t, env.st.CreateProvider(t.Context(), p))
	}

	seenAt := baseNow.Add(-2 * time.Minute)
	nValid := &store.Node{
		Name:                "node-valid",
		AgentAddr:           "10.250.0.10:9223",
		PublicIPv4:          "198.51.100.10",
		PublicDomain:        "valid.example.com",
		IPProviderID:        &hetznerPrimary.ID,
		IPProviderMetaJSON:  `{"server_id":"101"}`,
		DNSProviderID:       &cfDNS.ID,
		DNSProviderMetaJSON: `{"record_name":"valid.example.com"}`,
		LastSeenAt:          &seenAt,
		LastXrayVersion:     "25.3.6",
		LastConfigHash:      "cfg-hash-1",
		Enabled:             true,
	}
	nSoon := &store.Node{
		Name:               "node-soon",
		AgentAddr:          "10.250.0.11:9223",
		PublicIPv4:         "198.51.100.11",
		IPProviderID:       &hetznerFloating.ID,
		IPProviderMetaJSON: `{"server_id":"102"}`,
		Enabled:            true,
	}
	nExpired := &store.Node{
		Name:         "node-expired",
		AgentAddr:    "10.250.0.12:9223",
		PublicIPv4:   "198.51.100.12",
		IPProviderID: &pluginVM.ID,
		Enabled:      true,
	}
	nNoCert := &store.Node{
		Name:               "node-nocert",
		AgentAddr:          "10.250.0.13:9223",
		PublicIPv4:         "198.51.100.13",
		IPProviderID:       &hetznerPrimary.ID,
		IPProviderMetaJSON: `{"server_id":"103","ip_type":"floating"}`,
		Enabled:            true,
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

	// 1. Valid node with Hetzner primary + Cloudflare + chain + metric + IP check.
	rec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nValid.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assertNoSecretLeak(t, "node detail", rec.Body.String(), "tok-primary", "tok-cf")

	var detail NodeDetailDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	require.NotNil(t, detail.IPProvider)
	assert.True(t, detail.IPProvider.Capabilities.CanRotateIP)
	assert.True(t, detail.IPProvider.Capabilities.CanRebootServer)
	assert.NotEmpty(t, detail.IPProvider.Capabilities.RotationFlow)
	assert.Equal(t, map[string]string{"server_id": "101"}, detail.IPProvider.Meta)
	require.NotNil(t, detail.DNSProvider)
	assert.True(t, detail.DNSProvider.Capabilities.CanManageDNS)
	assert.Equal(t, pki.CertStatusValid, detail.MTLSCert.Status)
	assert.Equal(t, "node-valid", detail.MTLSCert.SubjectCN)
	assert.True(t, detail.XrayStatus.XrayUp)
	assert.Equal(t, 4, detail.XrayStatus.ActiveUsers)
	require.Len(t, detail.Chains, 1)
	assert.Equal(t, "valid-chain", detail.Chains[0].Name)
	require.NotNil(t, detail.LatestMetrics)
	assert.InDelta(t, 22.5, detail.LatestMetrics.CPUPct, 1e-6)
	require.Len(t, detail.LatestIPChecks, 1)

	// 2. Hetzner floating node reports can_rotate_ip == false & expiring_soon cert.
	recSoon := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nSoon.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, recSoon.Code)
	var detailSoon NodeDetailDTO
	require.NoError(t, json.Unmarshal(recSoon.Body.Bytes(), &detailSoon))
	require.NotNil(t, detailSoon.IPProvider)
	assert.False(t, detailSoon.IPProvider.Capabilities.CanRotateIP)
	assert.True(t, detailSoon.IPProvider.Capabilities.CanRebootServer)
	assert.Equal(t, pki.CertStatusExpiringSoon, detailSoon.MTLSCert.Status)

	// 3. Plugin node uses catalog descriptor capabilities & expired cert.
	recExp := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nExpired.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, recExp.Code)
	var detailExp NodeDetailDTO
	require.NoError(t, json.Unmarshal(recExp.Body.Bytes(), &detailExp))
	require.NotNil(t, detailExp.IPProvider)
	assert.Equal(t, "example-vm", detailExp.IPProvider.Kind)
	assert.Equal(t, pki.CertStatusExpired, detailExp.MTLSCert.Status)

	// 4. Node with Hetzner account + meta ip_type=floating disables CanRotateIP; missing cert degrades cleanly.
	recNoCert := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nNoCert.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, recNoCert.Code)
	var detailNoCert NodeDetailDTO
	require.NoError(t, json.Unmarshal(recNoCert.Body.Bytes(), &detailNoCert))
	assert.Equal(t, pki.CertStatusUnavailable, detailNoCert.MTLSCert.Status)
	require.NotNil(t, detailNoCert.IPProvider)
	assert.False(t, detailNoCert.IPProvider.Capabilities.CanRotateIP)
	assert.Empty(t, detailNoCert.IPProvider.Capabilities.RotationFlow)
	assert.Equal(t, map[string]string{"server_id": "103", "ip_type": "floating"}, detailNoCert.IPProvider.Meta)
	assert.Nil(t, detailNoCert.DNSProvider)
	assert.Nil(t, detailNoCert.LatestMetrics)
}

func TestNodeRotateIPAndRebootEndpointsValidationAndErrors(t *testing.T) {
	// Unwired IPService -> 503.
	envUnwired := newTestEnv(t)
	sessUnwired := envUnwired.fastLogin(t)
	node := &store.Node{Name: "ops-node", AgentAddr: "10.250.0.19:9223", PublicIPv4: "198.51.100.19", Enabled: true}
	require.NoError(t, envUnwired.st.CreateNode(t.Context(), node))
	idStr := strconv.FormatInt(node.ID, 10)
	assert.Equal(t, http.StatusServiceUnavailable, envUnwired.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/rotate-ip", nil, sessUnwired).Code)
	assert.Equal(t, http.StatusServiceUnavailable, envUnwired.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/reboot", nil, sessUnwired).Code)

	ipSvc := NewMockIPService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.IP = ipSvc
	})
	sess := env.fastLogin(t)
	require.NoError(t, env.st.CreateNode(t.Context(), node))
	idStr = strconv.FormatInt(node.ID, 10)

	// Input validation & 404.
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/rotate-ip", map[string]any{"family": "ipv5"}, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/rotate-ip", map[string]any{"unknown": true}, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/reboot", map[string]any{"unknown": true}, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/rotate-ip", "null", sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/reboot", "null", sess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/nodes/999999/rotate-ip", nil, sess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/nodes/999999/reboot", nil, sess).Code)

	// Error mapping: ErrUnsupported -> 400, ErrRotationBusy -> 409.
	ipSvc.EXPECT().RotateNodeIP(mock.Anything, mock.Anything, node.ID, "ipv4").Return(nil, ipmgmt.ErrUnsupported).Once()
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/rotate-ip", nil, sess).Code)

	ipSvc.EXPECT().RotateNodeIP(mock.Anything, mock.Anything, node.ID, "ipv6").Return(nil, ipmgmt.ErrRotationBusy).Once()
	assert.Equal(t, http.StatusConflict, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/rotate-ip", map[string]any{"family": "ipv6"}, sess).Code)

	ipSvc.EXPECT().RebootNode(mock.Anything, mock.Anything, node.ID).Return(nil, ipmgmt.ErrUnsupported).Once()
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/reboot", map[string]any{}, sess).Code)
}
