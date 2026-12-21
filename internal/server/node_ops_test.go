package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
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
			name: "socks5h URI value without credentials",
			payload: map[string]any{
				"name":             "bad-node-19a",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": "socks5h://proxy.example.com:1080"},
			},
		},
		{
			name: "socks5h URI value with credentials",
			payload: map[string]any{
				"name":             "bad-node-19b",
				"agent_addr":       "10.250.0.10:9223",
				"ip_provider_meta": map[string]any{"note": "socks5h://user:pass@proxy.example.com:1080"},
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

type fakeDiscoveryResolver struct {
	provider ipmgmt.Provider
}

func (r *fakeDiscoveryResolver) ResolveProvider(_ context.Context, _ store.Provider) (ipmgmt.Provider, error) {
	return r.provider, nil
}

func (r *fakeDiscoveryResolver) ResolveProviderConfig(_ context.Context, _ string, _ map[string]string) (ipmgmt.Provider, error) {
	return r.provider, nil
}

type fakeDiscoverableProvider struct {
	kind      string
	caps      ipmgmt.Capabilities
	listFn    func(ctx context.Context) ([]ipmgmt.CloudServer, error)
	getFn     func(ctx context.Context, serverID string) (*ipmgmt.CloudServer, error)
	listCalls atomic.Int64
	getCalls  atomic.Int64
}

func (p *fakeDiscoverableProvider) Kind() string                             { return p.kind }
func (p *fakeDiscoverableProvider) ValidateConfig(_ map[string]string) error { return nil }
func (p *fakeDiscoverableProvider) Capabilities() ipmgmt.Capabilities        { return p.caps }

func (p *fakeDiscoverableProvider) ListServers(ctx context.Context) ([]ipmgmt.CloudServer, error) {
	p.listCalls.Add(1)
	return p.listFn(ctx)
}

func (p *fakeDiscoverableProvider) GetServer(ctx context.Context, serverID string) (*ipmgmt.CloudServer, error) {
	p.getCalls.Add(1)
	return p.getFn(ctx, serverID)
}

func TestProviderServersAndNodeProviderInfo(t *testing.T) {
	discProv := &fakeDiscoverableProvider{
		kind: ipmgmt.ProviderKindHetzner,
		caps: ipmgmt.Capabilities{
			CanAllocateIP:      true,
			CanRotateIP:        true,
			CanRebootServer:    true,
			CanDiscoverServers: true,
		},
		listFn: func(_ context.Context) ([]ipmgmt.CloudServer, error) {
			return []ipmgmt.CloudServer{
				{
					ID:            "101",
					Name:          "edge-eu-1",
					Status:        "running",
					Datacenter:    "fsn1-dc14",
					Location:      "fsn1",
					ServerType:    "cpx11",
					PublicIPv4:    "198.51.100.10",
					PublicIPv6:    "2001:db8::10",
					PrimaryIPv4ID: "501",
					PrimaryIPv6ID: "502",
				},
			}, nil
		},
		getFn: func(_ context.Context, serverID string) (*ipmgmt.CloudServer, error) {
			switch serverID {
			case "101":
				return &ipmgmt.CloudServer{
					ID:         "101",
					Name:       "edge-eu-1",
					Status:     "running",
					Datacenter: "fsn1-dc14",
					Location:   "fsn1",
					PublicIPv4: "198.51.100.10",
					PublicIPv6: "2001:db8::10",
				}, nil
			case "102":
				return &ipmgmt.CloudServer{
					ID:         "102",
					Name:       "edge-eu-2",
					Status:     "off",
					PublicIPv4: "203.0.113.200",
					PublicIPv6: "2001:db8:2::1",
				}, nil
			case "404":
				return nil, ipmgmt.ErrNotFound
			default:
				return nil, errors.New("upstream error super-secret-token")
			}
		},
	}

	baseReg := ipmgmt.DefaultCatalog()
	catMap := make(map[string]ipmgmt.ProviderDescriptor)
	for _, d := range baseReg.ListDescriptors() {
		catMap[d.Kind] = d
	}
	catMap["nodisc-vm"] = ipmgmt.ProviderDescriptor{
		Kind:        "nodisc-vm",
		Category:    ipmgmt.CategoryVM,
		DisplayName: "No Discovery VM",
		Source:      ipmgmt.SourcePlugin,
		Capabilities: ipmgmt.Capabilities{
			RequiresManualIP:   true,
			CanDiscoverServers: false,
		},
	}

	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = staticDescriptorCatalog{descs: catMap}
		cfg.ProviderResolver = &fakeDiscoveryResolver{provider: discProv}
	})
	sess := env.fastLogin(t)
	ctx := t.Context()

	hzProv := &store.Provider{Name: "hz-main", Kind: ipmgmt.ProviderKindHetzner, Category: "vm"}
	noDiscProv := &store.Provider{Name: "vm-no-disc", Kind: "nodisc-vm", Category: "vm"}
	cfProv := &store.Provider{Name: "cf-dns", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns"}
	require.NoError(t, env.st.CreateProvider(ctx, hzProv))
	require.NoError(t, env.st.CreateProvider(ctx, noDiscProv))
	require.NoError(t, env.st.CreateProvider(ctx, cfProv))

	// Unsupported providers return 400 discovery_unsupported without invoking provider.
	for _, pid := range []int64{noDiscProv.ID, cfProv.ID} {
		rec := env.doReq(http.MethodGet, "/api/v1/providers/"+strconv.FormatInt(pid, 10)+"/servers", nil, sess)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "discovery_unsupported")
	}
	assert.Zero(t, discProv.listCalls.Load())

	// First call populates cache; second uses cache; refresh=true bypasses cache; TTL expiry reloads.
	hzPath := "/api/v1/providers/" + strconv.FormatInt(hzProv.ID, 10) + "/servers"
	rec1 := env.doReq(http.MethodGet, hzPath, nil, sess)
	require.Equal(t, http.StatusOK, rec1.Code)
	var listResp ProviderServersResponse
	require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &listResp))
	require.Len(t, listResp.Items, 1)
	assert.Equal(t, "101", listResp.Items[0].ID)
	assert.Equal(t, int64(1), discProv.listCalls.Load())

	recCached := env.doReq(http.MethodGet, hzPath, nil, sess)
	require.Equal(t, http.StatusOK, recCached.Code)
	assert.Equal(t, int64(1), discProv.listCalls.Load())

	recRefresh := env.doReq(http.MethodGet, hzPath+"?refresh=true", nil, sess)
	require.Equal(t, http.StatusOK, recRefresh.Code)
	assert.Equal(t, int64(2), discProv.listCalls.Load())

	env.advance(providerDiscoveryCacheTTL + time.Second)
	recExpired := env.doReq(http.MethodGet, hzPath, nil, sess)
	require.Equal(t, http.StatusOK, recExpired.Code)
	assert.Equal(t, int64(3), discProv.listCalls.Load())

	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, hzPath+"?refresh=invalid", nil, sess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodGet, "/api/v1/providers/999999/servers", nil, sess).Code)

	// Nodes: unbound, non-discovery VM, empty server_id, matched canonical IPv6, drifted IPv4/IPv6.
	nUnbound := &store.Node{Name: "n-unbound", AgentAddr: "10.250.0.21:9223", PublicIPv4: "198.51.100.21", Enabled: true}
	nNoDisc := &store.Node{Name: "n-nodisc", AgentAddr: "10.250.0.22:9223", PublicIPv4: "198.51.100.22", IPProviderID: &noDiscProv.ID, IPProviderMetaJSON: `{"server_id":"1"}`, Enabled: true}
	nNoSrv := &store.Node{Name: "n-nosrv", AgentAddr: "10.250.0.23:9223", PublicIPv4: "198.51.100.23", IPProviderID: &hzProv.ID, Enabled: true}
	nMatch := &store.Node{
		Name: "n-match", AgentAddr: "10.250.0.24:9223",
		PublicIPv4: "198.51.100.10", PublicIPv6: "2001:0db8:0000:0000::10",
		IPProviderID: &hzProv.ID, IPProviderMetaJSON: `{"server_id":"101"}`, Enabled: true,
	}
	nDrift := &store.Node{
		Name: "n-drift", AgentAddr: "10.250.0.25:9223",
		PublicIPv4: "198.51.100.99", PublicIPv6: "",
		IPProviderID: &hzProv.ID, IPProviderMetaJSON: `{"server_id":"102"}`, Enabled: true,
	}
	nErr := &store.Node{
		Name: "n-err", AgentAddr: "10.250.0.26:9223",
		PublicIPv4:   "198.51.100.26",
		IPProviderID: &hzProv.ID, IPProviderMetaJSON: `{"server_id":"500"}`, Enabled: true,
	}
	for _, n := range []*store.Node{nUnbound, nNoDisc, nNoSrv, nMatch, nDrift, nErr} {
		require.NoError(t, env.st.CreateNode(ctx, n))
	}

	// Regular GET /nodes/{id}/detail must NEVER trigger external server discovery calls.
	beforeGetCalls := discProv.getCalls.Load()
	detailRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nMatch.ID, 10)+"/detail", nil, sess)
	require.Equal(t, http.StatusOK, detailRec.Code)
	assert.Equal(t, beforeGetCalls, discProv.getCalls.Load())

	for _, n := range []*store.Node{nUnbound, nNoDisc, nNoSrv} {
		rec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(n.ID, 10)+"/provider-info", nil, sess)
		require.Equal(t, http.StatusOK, rec.Code)
		var dto NodeProviderInfoDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		assert.False(t, dto.Supported)
		assert.Nil(t, dto.Server)
	}
	assert.Equal(t, beforeGetCalls, discProv.getCalls.Load())

	recMatch := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nMatch.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, recMatch.Code)
	var dtoMatch NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(recMatch.Body.Bytes(), &dtoMatch))
	assert.True(t, dtoMatch.Supported)
	assert.False(t, dtoMatch.IPv4Drift)
	assert.False(t, dtoMatch.IPv6Drift)
	require.NotNil(t, dtoMatch.Server)
	assert.Equal(t, "running", dtoMatch.Server.Status)

	recDrift := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nDrift.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, recDrift.Code)
	var dtoDrift NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(recDrift.Body.Bytes(), &dtoDrift))
	assert.True(t, dtoDrift.Supported)
	assert.True(t, dtoDrift.IPv4Drift)
	assert.True(t, dtoDrift.IPv6Drift)
	assert.Equal(t, "off", dtoDrift.Server.Status)
	assert.Equal(t, "203.0.113.200", dtoDrift.Server.PublicIPv4)

	// Upstream errors degrade gracefully with error_code/error without leaking internal secrets.
	recErr := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nErr.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, recErr.Code)
	var dtoErr NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(recErr.Body.Bytes(), &dtoErr))
	assert.True(t, dtoErr.Supported)
	assert.Nil(t, dtoErr.Server)
	assert.Equal(t, "provider_error", dtoErr.ErrorCode)
	assert.NotContains(t, recErr.Body.String(), "super-secret-token")

	// Missing VM (404 from provider) degrades with server_not_found cleanly.
	nMissing := &store.Node{
		Name: "n-missing", AgentAddr: "10.250.0.27:9223",
		PublicIPv4: "198.51.100.27", IPProviderID: &hzProv.ID, IPProviderMetaJSON: `{"server_id":"404"}`, Enabled: true,
	}
	require.NoError(t, env.st.CreateNode(ctx, nMissing))
	recMissing := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(nMissing.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, recMissing.Code)
	var dtoMissing NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(recMissing.Body.Bytes(), &dtoMissing))
	assert.True(t, dtoMissing.Supported)
	assert.Nil(t, dtoMissing.Server)
	assert.Equal(t, "server_not_found", dtoMissing.ErrorCode)
}

func TestSprintboxHTTPServersProviderInfoTestAndReboot(t *testing.T) {
	const (
		sbLogin   = "a123456"
		sbKey     = "sb-http-secret-key"
		sbVNCPass = "sb-http-vnc-secret"
		taskID    = "a7890c4b-7a75-480f-b7fd-014272728ac0"
	)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.Header.Get("AUTH-LOGIN") != sbLogin || r.Header.Get("AUTH-KEY") != sbKey {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"data":null,"error":{"code":40003,"description":"Access denies"}}`))
			return
		}
		_ = r.ParseForm()
		switch r.URL.Path {
		case "/boxes/list":
			_, _ = w.Write([]byte(`{
				"data": {
					"box-4869": {
						"name": "box-4869",
						"description": "spb-edge-1",
						"cpu_count": 1,
						"memory": 2048,
						"state_description": "running",
						"ipv4": ["198.51.100.117"],
						"ipv6": ["2001:db8::4:30"],
						"vnc_password": "` + sbVNCPass + `",
						"services": [{"name": "box32_2gb_1core", "count": 1}]
					}
				},
				"error": null
			}`))
		case "/box/show":
			if r.FormValue("box_name") == "box-4869" {
				_, _ = w.Write([]byte(`{
					"data": {
						"name": "box-4869",
						"description": "spb-edge-1",
						"state_description": "running",
						"ipv4": ["198.51.100.117"],
						"ipv6": ["2001:db8::4:30"],
						"vnc_password": "` + sbVNCPass + `",
						"services": [{"name": "box32_2gb_1core", "count": 1}]
					},
					"error": null
				}`))
				return
			}
			if r.FormValue("box_name") == "box-4870" {
				_, _ = w.Write([]byte(`{
					"data": {
						"name": "box-4870",
						"description": "spb-edge-v6",
						"state_description": "running",
						"ipv4": ["198.51.100.119"],
						"ipv6": ["2001:db8:a:1ffd::/64"],
						"vnc_password": "` + sbVNCPass + `",
						"services": [{"name": "box32_2gb_1core", "count": 1}]
					},
					"error": null
				}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"data":null,"error":{"code":41006,"description":"Box not found"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	reg := ipmgmt.DefaultCatalog()
	ipSvc := NewMockIPService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.IP = ipSvc
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = testHTTPProviderResolver{
			cipher:  cfg.Cipher,
			catalog: reg,
			baseURL: ts.URL,
			client:  ts.Client(),
		}
	})
	sess := env.fastLogin(t)

	// 1. POST /api/v1/providers/test verifies Sprintbox official API credentials.
	testRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":   "sprintbox",
		"config": map[string]string{"auth_login": sbLogin, "auth_key": sbKey},
	}, sess)
	require.Equal(t, http.StatusOK, testRec.Code)
	var testResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(testRec.Body.Bytes(), &testResp))
	assert.True(t, testResp.OK)
	assert.Equal(t, "1 server", testResp.AccountHint)
	assertNoSecretLeak(t, "POST /providers/test sprintbox", testRec.Body.String(), sbKey, sbVNCPass)

	// 2. Create Sprintbox provider and discover servers via GET /api/v1/providers/{id}/servers.
	createRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "sprintbox-prod",
		"kind":   "sprintbox",
		"config": map[string]string{"auth_login": sbLogin, "auth_key": sbKey},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var sbProv ProviderDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &sbProv))

	serversRec := env.doReq(http.MethodGet, "/api/v1/providers/"+strconv.FormatInt(sbProv.ID, 10)+"/servers", nil, sess)
	require.Equal(t, http.StatusOK, serversRec.Code)
	var srvResp ProviderServersResponse
	require.NoError(t, json.Unmarshal(serversRec.Body.Bytes(), &srvResp))
	require.Len(t, srvResp.Items, 1)
	assert.Equal(t, "box-4869", srvResp.Items[0].ID)
	assert.Equal(t, "spb-edge-1", srvResp.Items[0].Name)
	assert.Equal(t, "box32_2gb_1core", srvResp.Items[0].ServerType)
	assertNoSecretLeak(t, "GET /providers/{id}/servers sprintbox", serversRec.Body.String(), sbKey, sbVNCPass)

	// 3. GET /api/v1/nodes/{id}/provider-info fetches box/show and detects IP drift; missing box returns server_not_found.
	node := &store.Node{
		Name:               "sb-edge-1",
		AgentAddr:          "10.250.0.41:9223",
		PublicIPv4:         "198.51.100.117",
		PublicIPv6:         "2001:db8::4:30",
		IPProviderID:       &sbProv.ID,
		IPProviderMetaJSON: `{"server_id":"box-4869"}`,
		Enabled:            true,
	}
	require.NoError(t, env.st.CreateNode(t.Context(), node))

	infoRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, infoRec.Code)
	var infoDTO NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(infoRec.Body.Bytes(), &infoDTO))
	assert.True(t, infoDTO.Supported)
	assert.False(t, infoDTO.IPv4Drift)
	assert.False(t, infoDTO.IPv6Drift)
	require.NotNil(t, infoDTO.Server)
	assert.Equal(t, "box-4869", infoDTO.Server.ID)
	assertNoSecretLeak(t, "GET /nodes/{id}/provider-info sprintbox", infoRec.Body.String(), sbKey, sbVNCPass)

	missingNode := &store.Node{
		Name:               "sb-missing",
		AgentAddr:          "10.250.0.42:9223",
		PublicIPv4:         "198.51.100.118",
		IPProviderID:       &sbProv.ID,
		IPProviderMetaJSON: `{"server_id":"box-9999"}`,
		Enabled:            true,
	}
	require.NoError(t, env.st.CreateNode(t.Context(), missingNode))
	missRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(missingNode.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, missRec.Code)
	var missDTO NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(missRec.Body.Bytes(), &missDTO))
	assert.True(t, missDTO.Supported)
	assert.Nil(t, missDTO.Server)
	assert.Equal(t, "server_not_found", missDTO.ErrorCode)

	// 3b. Sprintbox /64 prefix ending in :: preserves :: without rewriting to ::1 (no false IPv6 drift).
	v6Node := &store.Node{
		Name:               "sb-edge-v6",
		AgentAddr:          "10.250.0.43:9223",
		PublicIPv4:         "198.51.100.119",
		PublicIPv6:         "2001:db8:a:1ffd::",
		IPProviderID:       &sbProv.ID,
		IPProviderMetaJSON: `{"server_id":"box-4870"}`,
		Enabled:            true,
	}
	require.NoError(t, env.st.CreateNode(t.Context(), v6Node))
	v6Rec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(v6Node.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, v6Rec.Code)
	var v6DTO NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(v6Rec.Body.Bytes(), &v6DTO))
	assert.True(t, v6DTO.Supported)
	assert.False(t, v6DTO.IPv4Drift)
	assert.False(t, v6DTO.IPv6Drift)
	require.NotNil(t, v6DTO.Server)
	assert.Equal(t, "2001:db8:a:1ffd::", v6DTO.Server.PublicIPv6)

	// 4. POST /api/v1/nodes/{id}/reboot triggers Sprintbox reboot cleanly.
	ipSvc.EXPECT().RebootNode(mock.Anything, mock.Anything, node.ID).Return(&NodeRebootResponse{
		OK:       true,
		NodeID:   node.ID,
		ServerID: "box-4869",
		ActionID: taskID,
		Status:   "finished",
		Rebooted: true,
	}, nil).Once()

	rebootRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10)+"/reboot", nil, sess)
	require.Equal(t, http.StatusOK, rebootRec.Code)
	var rebootResp NodeRebootResponse
	require.NoError(t, json.Unmarshal(rebootRec.Body.Bytes(), &rebootResp))
	assert.True(t, rebootResp.OK)
	assert.True(t, rebootResp.Rebooted)
	assert.Equal(t, "box-4869", rebootResp.ServerID)
	assert.Equal(t, taskID, rebootResp.ActionID)
	assert.Equal(t, "finished", rebootResp.Status)
}

func TestProviderServersLiveBindingsAndDuplicateServerConflict(t *testing.T) {
	discProv := &fakeDiscoverableProvider{
		kind: ipmgmt.ProviderKindHetzner,
		caps: ipmgmt.Capabilities{
			CanAllocateIP:      true,
			CanRotateIP:        true,
			CanRebootServer:    true,
			CanDiscoverServers: true,
		},
		listFn: func(_ context.Context) ([]ipmgmt.CloudServer, error) {
			return []ipmgmt.CloudServer{
				{ID: "101", Name: "eu-vm-1", Status: "running", PublicIPv4: "198.51.100.10", PublicIPv6: "2001:db8::10"},
				{ID: "102", Name: "eu-vm-2", Status: "running", PublicIPv4: "198.51.100.11"},
			}, nil
		},
	}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderResolver = &fakeDiscoveryResolver{provider: discProv}
	})
	sess := env.fastLogin(t)
	ctx := t.Context()

	hzProv := &store.Provider{Name: "hz-live", Kind: ipmgmt.ProviderKindHetzner, Category: "vm"}
	require.NoError(t, env.st.CreateProvider(ctx, hzProv))
	serversPath := "/api/v1/providers/" + strconv.FormatInt(hzProv.ID, 10) + "/servers"

	// 1. Prime cache before any node is bound: neither server has bound_node_id.
	rec0 := env.doReq(http.MethodGet, serversPath, nil, sess)
	require.Equal(t, http.StatusOK, rec0.Code)
	var resp0 ProviderServersResponse
	require.NoError(t, json.Unmarshal(rec0.Body.Bytes(), &resp0))
	require.Len(t, resp0.Items, 2)
	assert.Nil(t, resp0.Items[0].BoundNodeID)
	assert.Empty(t, resp0.Items[0].BoundNodeName)
	assert.Equal(t, int64(1), discProv.listCalls.Load())

	// 2. Create node bound to server 101 via POST /api/v1/nodes.
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "edge-101",
		"agent_addr":       "10.250.0.81:9223",
		"core_type":        "none",
		"ip_provider_id":   hzProv.ID,
		"ip_provider_meta": map[string]string{"server_id": "101"},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var node1 NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &node1))

	// 3. Cached GET /servers reflects live bound_node_id/bound_node_name without extra provider call.
	rec1 := env.doReq(http.MethodGet, serversPath, nil, sess)
	require.Equal(t, http.StatusOK, rec1.Code)
	var resp1 ProviderServersResponse
	require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &resp1))
	assert.Equal(t, int64(1), discProv.listCalls.Load(), "should serve server list from cache while overlaying live bindings")
	require.NotNil(t, resp1.Items[0].BoundNodeID)
	assert.Equal(t, node1.ID, *resp1.Items[0].BoundNodeID)
	assert.Equal(t, "edge-101", resp1.Items[0].BoundNodeName)
	assert.Nil(t, resp1.Items[1].BoundNodeID)

	// 4. POST /api/v1/nodes with duplicate (ip_provider_id, server_id) fails with 409 server_already_bound.
	dupRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "edge-dup",
		"agent_addr":       "10.250.0.82:9223",
		"core_type":        "none",
		"ip_provider_id":   hzProv.ID,
		"ip_provider_meta": map[string]string{"server_id": "101"},
	}, sess)
	require.Equal(t, http.StatusConflict, dupRec.Code)
	assert.Contains(t, dupRec.Body.String(), "server_already_bound")

	// 5. Self-PATCH on node1 succeeds; another node PATCHing to claim server 101 fails with 409.
	selfPatch := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node1.ID, 10), map[string]any{
		"host_label_base":  "EU",
		"ip_provider_id":   hzProv.ID,
		"ip_provider_meta": map[string]string{"server_id": "101"},
	}, sess)
	require.Equal(t, http.StatusOK, selfPatch.Code)

	node2Rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "edge-102",
		"agent_addr":       "10.250.0.83:9223",
		"core_type":        "none",
		"ip_provider_id":   hzProv.ID,
		"ip_provider_meta": map[string]string{"server_id": "102"},
	}, sess)
	require.Equal(t, http.StatusCreated, node2Rec.Code)
	var node2 NodeDTO
	require.NoError(t, json.Unmarshal(node2Rec.Body.Bytes(), &node2))

	conflictPatch := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node2.ID, 10), map[string]any{
		"ip_provider_id":   hzProv.ID,
		"ip_provider_meta": map[string]string{"server_id": "101"},
	}, sess)
	require.Equal(t, http.StatusConflict, conflictPatch.Code)
	assert.Contains(t, conflictPatch.Body.String(), "server_already_bound")

	// 6. Deleting node1 clears cached server 101 binding immediately on next GET /servers.
	delRec := env.doReq(http.MethodDelete, "/api/v1/nodes/"+strconv.FormatInt(node1.ID, 10), nil, sess)
	require.Equal(t, http.StatusOK, delRec.Code)

	rec2 := env.doReq(http.MethodGet, serversPath, nil, sess)
	require.Equal(t, http.StatusOK, rec2.Code)
	var resp2 ProviderServersResponse
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &resp2))
	assert.Equal(t, int64(1), discProv.listCalls.Load())
	assert.Nil(t, resp2.Items[0].BoundNodeID)
	assert.Empty(t, resp2.Items[0].BoundNodeName)
	require.NotNil(t, resp2.Items[1].BoundNodeID)
	assert.Equal(t, node2.ID, *resp2.Items[1].BoundNodeID)
}

func TestCreateNodeJoinTokenPresetsValidationAndConflict(t *testing.T) {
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

	vmProv := &store.Provider{Name: "hz-join", Kind: ipmgmt.ProviderKindHetzner, Category: "vm"}
	dnsProv := &store.Provider{Name: "cf-join", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns"}
	require.NoError(t, env.st.CreateProvider(ctx, vmProv))
	require.NoError(t, env.st.CreateProvider(ctx, dnsProv))

	// Valid join token with full presets succeeds and surfaces metadata in GET /api/v1/node-join-tokens.
	rec := env.doReq(http.MethodPost, "/api/v1/node-join-tokens", map[string]any{
		"node_name":         "edge-preset-1",
		"ttl_minutes":       30,
		"host_label_base":   "Finland",
		"public_domain":     "fi1.example.com",
		"public_ipv4":       "198.51.100.55",
		"public_ipv6":       "2001:db8::55",
		"enabled":           false,
		"ip_provider_id":    vmProv.ID,
		"ip_provider_meta":  map[string]string{"server_id": "2001", "datacenter": "hel1-dc2"},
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
	require.NotNil(t, listResp.Items[0].IPProviderID)
	assert.Equal(t, vmProv.ID, *listResp.Items[0].IPProviderID)
	require.NotNil(t, listResp.Items[0].DNSProviderID)
	assert.Equal(t, dnsProv.ID, *listResp.Items[0].DNSProviderID)

	// Invalid presets fail closed with 400.
	badBodies := []map[string]any{
		{"public_ipv4": "not-an-ip"},
		{"public_ipv6": "198.51.100.55"},
		{"public_domain": "https://bad.example.com"},
		{"host_label_base": "bad\x00label"},
		{"ip_provider_id": dnsProv.ID},  // wrong category
		{"dns_provider_id": vmProv.ID},  // wrong category
		{"ip_provider_id": int64(9999)}, // unknown provider
		{"ip_provider_meta": map[string]string{"api_token": "secret"}},
		{"dns_provider_meta": map[string]string{"note": "Bearer leaked"}},
	}
	for _, body := range badBodies {
		badRec := env.doReq(http.MethodPost, "/api/v1/node-join-tokens", body, sess)
		assert.Equal(t, http.StatusBadRequest, badRec.Code, "expected 400 for body %+v", body)
	}

	// Once a node binds (vmProv, 2001), creating another join token for it returns 409 server_already_bound.
	require.NoError(t, env.st.CreateNode(ctx, &store.Node{
		Name:               "existing-2001",
		AgentAddr:          "10.250.0.88:9223",
		IPProviderID:       &vmProv.ID,
		IPProviderMetaJSON: `{"server_id":"2001"}`,
		Enabled:            true,
	}))
	conflictRec := env.doReq(http.MethodPost, "/api/v1/node-join-tokens", map[string]any{
		"node_name":        "edge-conflict",
		"ip_provider_id":   vmProv.ID,
		"ip_provider_meta": map[string]string{"server_id": "2001"},
	}, sess)
	require.Equal(t, http.StatusConflict, conflictRec.Code)
	assert.Contains(t, conflictRec.Body.String(), "server_already_bound")
}

func TestWebdockProviderTestDiscoverAndProviderInfo(t *testing.T) {
	const wdToken = "webdock-secret-token-e2e"

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+wdToken {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"id":0,"message":"Unauthorized token ` + wdToken + `"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/servers":
			_, _ = w.Write([]byte(`[
				{
					"slug": "wd-dk-01",
					"name": "edge-dk-01",
					"location": "dk",
					"profile": "vps-epyc-pro-2025",
					"ipv4": "198.51.100.25",
					"ipv6": "2001:db8::25",
					"status": "running"
				}
			]`))
		case "/servers/wd-dk-01":
			_, _ = w.Write([]byte(`{
				"slug": "wd-dk-01",
				"name": "edge-dk-01",
				"location": "dk",
				"profile": "vps-epyc-pro-2025",
				"ipv4": "198.51.100.25",
				"ipv6": "2001:db8::25",
				"status": "running"
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"id":0,"message":"Server not found"}`))
		}
	}))
	defer ts.Close()

	reg := ipmgmt.DefaultCatalog()
	ipSvc := NewMockIPService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.IP = ipSvc
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = testHTTPProviderResolver{
			cipher:  cfg.Cipher,
			catalog: reg,
			baseURL: ts.URL,
			client:  ts.Client(),
		}
	})
	sess := env.fastLogin(t)

	// 1. POST /api/v1/providers/test verifies Webdock Bearer token without leaking secrets.
	testRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":   "webdock",
		"config": map[string]string{"api_token": wdToken},
	}, sess)
	require.Equal(t, http.StatusOK, testRec.Code)
	var testResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(testRec.Body.Bytes(), &testResp))
	assert.True(t, testResp.OK)
	assert.Equal(t, "1 server", testResp.AccountHint)
	assertNoSecretLeak(t, "POST /providers/test webdock", testRec.Body.String(), wdToken)

	// 2. Create Webdock provider (auto-sequence name webdock-1) and discover servers.
	createRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"kind":   "webdock",
		"config": map[string]string{"api_token": wdToken},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var wdProv ProviderDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &wdProv))
	assert.Equal(t, "webdock-1", wdProv.Name)
	assert.Equal(t, "webdock", wdProv.Kind)
	assert.Equal(t, "vm", wdProv.Category)
	assertNoSecretLeak(t, "POST /providers webdock", createRec.Body.String(), wdToken)

	serversRec := env.doReq(http.MethodGet, "/api/v1/providers/"+strconv.FormatInt(wdProv.ID, 10)+"/servers", nil, sess)
	require.Equal(t, http.StatusOK, serversRec.Code)
	var srvResp ProviderServersResponse
	require.NoError(t, json.Unmarshal(serversRec.Body.Bytes(), &srvResp))
	require.Len(t, srvResp.Items, 1)
	assert.Equal(t, "wd-dk-01", srvResp.Items[0].ID)
	assert.Equal(t, "edge-dk-01", srvResp.Items[0].Name)
	assert.Equal(t, "dk", srvResp.Items[0].Location)
	assert.Equal(t, "vps-epyc-pro-2025", srvResp.Items[0].ServerType)
	assertNoSecretLeak(t, "GET /providers/{id}/servers webdock", serversRec.Body.String(), wdToken)

	// 3. GET /api/v1/nodes/{id}/provider-info fetches live server state and surfaces server_not_found.
	node := &store.Node{
		Name:               "wd-edge-1",
		AgentAddr:          "10.250.0.51:9223",
		PublicIPv4:         "198.51.100.25",
		PublicIPv6:         "2001:db8::25",
		IPProviderID:       &wdProv.ID,
		IPProviderMetaJSON: `{"server_id":"wd-dk-01"}`,
		Enabled:            true,
	}
	require.NoError(t, env.st.CreateNode(t.Context(), node))

	infoRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, infoRec.Code)
	var infoDTO NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(infoRec.Body.Bytes(), &infoDTO))
	assert.True(t, infoDTO.Supported)
	assert.False(t, infoDTO.IPv4Drift)
	assert.False(t, infoDTO.IPv6Drift)
	require.NotNil(t, infoDTO.Server)
	assert.Equal(t, "wd-dk-01", infoDTO.Server.ID)
	assertNoSecretLeak(t, "GET /nodes/{id}/provider-info webdock", infoRec.Body.String(), wdToken)

	missingNode := &store.Node{
		Name:               "wd-missing",
		AgentAddr:          "10.250.0.52:9223",
		PublicIPv4:         "198.51.100.26",
		IPProviderID:       &wdProv.ID,
		IPProviderMetaJSON: `{"server_id":"wd-missing-slug"}`,
		Enabled:            true,
	}
	require.NoError(t, env.st.CreateNode(t.Context(), missingNode))
	missRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(missingNode.ID, 10)+"/provider-info", nil, sess)
	require.Equal(t, http.StatusOK, missRec.Code)
	var missDTO NodeProviderInfoDTO
	require.NoError(t, json.Unmarshal(missRec.Body.Bytes(), &missDTO))
	assert.True(t, missDTO.Supported)
	assert.Nil(t, missDTO.Server)
	assert.Equal(t, "server_not_found", missDTO.ErrorCode)
}

func TestNodeDNSSyncEndpointValidationAndErrors(t *testing.T) {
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

	// Error mapping: ErrInvalidConfig -> 400, ErrUnsupported -> 400, ErrRotationBusy -> 409, generic -> 502.
	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(nil, ipmgmt.ErrInvalidConfig).Once()
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, path, map[string]any{}, sess).Code)

	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(nil, ipmgmt.ErrUnsupported).Once()
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, path, nil, sess).Code)

	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node.ID).Return(nil, ipmgmt.ErrRotationBusy).Once()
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
