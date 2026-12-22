package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
)

func TestAppNodeDNSSyncEndToEnd(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	const (
		cfToken = "cf-dns-sync-secret-token-316"
		zoneID  = "zone-example-316"
	)

	type cfRec struct {
		ID      string `json:"id,omitempty"`
		Type    string `json:"type"`
		Name    string `json:"name"`
		Content string `json:"content"`
		TTL     int    `json:"ttl"`
		Proxied bool   `json:"proxied"`
	}

	var (
		mu       sync.Mutex
		records  = make(map[string]cfRec)
		putCalls int
		failAAAA bool
	)

	mockCF := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+cfToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"bad token ` + cfToken + `"}]}`))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			key := r.URL.Query().Get("type") + "|" + r.URL.Query().Get("name")
			var list []cfRec
			if rec, ok := records[key]; ok {
				list = append(list, rec)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": list})
		case r.Method == http.MethodPost && r.URL.Path == prefix:
			var body cfRec
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body.Type == "AAAA" && failAAAA {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"aaaa boom ` + cfToken + `"}]}`))
				return
			}
			body.ID = "rec-" + strings.ToLower(body.Type) + "-1"
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, prefix+"/"):
			putCalls++
			var body cfRec
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body.ID = strings.TrimPrefix(r.URL.Path, prefix+"/")
			if body.Type == "AAAA" && failAAAA {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"aaaa put boom ` + cfToken + `"}]}`))
				return
			}
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix+"/"):
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			for k, rec := range records {
				if rec.ID == id {
					delete(records, k)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": map[string]string{"id": id}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(mockCF.Close)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":     dataDir,
		"sub_base_url": "https://sub.example.com",
		"sub_prefix":   "sub",
		"probe_url":    "http://198.51.100.99/ip",
	})
	noEnv := func(string) (string, bool) { return "", false }
	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv))

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err)
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	now := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	app, err := NewApp(
		cfg,
		WithClock(func() time.Time { return now }),
		WithListeners(adminLn, subLn),
		WithProviderOptions(
			ipmgmt.WithBaseURL(mockCF.URL),
			ipmgmt.WithHTTPClient(mockCF.Client()),
		),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	require.NoError(t, err)
	admin, adminPwd := seedCachedTestAdmin(t, app.Store(), now)
	appCtx, appCancel := context.WithCancel(context.Background())
	require.NoError(t, app.Start(appCtx))
	t.Cleanup(func() {
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx))
	})

	api := seedFastAPISession(t, app, admin.ID, now)
	api.mustJSON(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": adminPwd}, http.StatusOK, nil)

	var cfProv server.ProviderDTO
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-sync",
		"kind":   "cloudflare",
		"config": map[string]any{"api_token": cfToken, "zone_id": zoneID},
	}, http.StatusCreated, &cfProv)

	// 1. Node with publish_ipv6=false omits AAAA and creates A with ttl/proxied honored.
	var node server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":              "sync-node",
		"agent_addr":        "10.250.0.120:9223",
		"public_ipv4":       "198.51.100.120",
		"public_ipv6":       "2001:db8::120",
		"publish_ipv6":      false,
		"public_domain":     "sync.example.com",
		"dns_provider_id":   cfProv.ID,
		"dns_provider_meta": map[string]any{"zone_id": zoneID, "ttl": "120", "proxied": "true"},
		"enabled":           false,
	}, http.StatusCreated, &node)

	nodeSyncPath := "/api/v1/nodes/" + strconv.FormatInt(node.ID, 10) + "/dns/sync"
	var resp1 server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, nodeSyncPath, nil, http.StatusOK, &resp1)
	assert.True(t, resp1.OK)
	assert.Equal(t, cfProv.ID, resp1.ProviderID)
	assert.Equal(t, "cf-sync", resp1.ProviderName)
	assert.Equal(t, "cloudflare", resp1.ProviderKind)
	assert.Equal(t, "sync.example.com", resp1.Domain)
	assert.Equal(t, zoneID, resp1.ZoneID)
	require.Len(t, resp1.Changes, 1)
	assert.Equal(t, "A", resp1.Changes[0].Type)
	assert.Equal(t, "created", resp1.Changes[0].Action)
	assert.Equal(t, "198.51.100.120", resp1.Changes[0].Content)
	assert.Equal(t, 120, resp1.Changes[0].TTL)
	assert.True(t, resp1.Changes[0].Proxied)

	// 2. Re-syncing identical state returns unchanged and issues zero PUTs.
	var resp2 server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, nodeSyncPath, map[string]any{}, http.StatusOK, &resp2)
	require.Len(t, resp2.Changes, 1)
	assert.Equal(t, "unchanged", resp2.Changes[0].Action)
	mu.Lock()
	assert.Equal(t, 0, putCalls)
	mu.Unlock()

	// 3. Enable publish_ipv6 -> A unchanged, AAAA created.
	api.mustJSON(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"publish_ipv6": true,
	}, http.StatusOK, &node)
	var resp3 server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, nodeSyncPath, nil, http.StatusOK, &resp3)
	require.Len(t, resp3.Changes, 2)
	assert.Equal(t, "unchanged", resp3.Changes[0].Action)
	assert.Equal(t, "created", resp3.Changes[1].Action)
	assert.Equal(t, "AAAA", resp3.Changes[1].Type)
	assert.Equal(t, "2001:db8::120", resp3.Changes[1].Content)

	// 4. Partial failure updating AAAA rolls back A and scrubs token.
	api.mustJSON(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"public_ipv4": "203.0.113.121",
		"public_ipv6": "2001:db8::121",
	}, http.StatusOK, &node)
	mu.Lock()
	failAAAA = true
	mu.Unlock()
	failRec, failBody := api.do(http.MethodPost, nodeSyncPath, nil, true)
	assert.Equal(t, http.StatusBadGateway, failRec.StatusCode)
	assert.NotContains(t, string(failBody), cfToken)
	mu.Lock()
	assert.Equal(t, "198.51.100.120", records["A|sync.example.com"].Content, "partial failure must roll back A record")
	mu.Unlock()

	// 5. Missing publishable IP (IPv6 set, publish_ipv6=false) -> 400.
	var noIPv4Node server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "v6-hidden-node",
		"agent_addr":      "10.250.0.122:9223",
		"public_ipv6":     "2001:db8::122",
		"publish_ipv6":    false,
		"public_domain":   "v6.example.com",
		"dns_provider_id": cfProv.ID,
		"enabled":         false,
	}, http.StatusCreated, &noIPv4Node)
	recNoIP, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(noIPv4Node.ID, 10)+"/dns/sync", nil, true)
	assert.Equal(t, http.StatusBadRequest, recNoIP.StatusCode)

	// 6. Audit logs contain node.dns.sync & node.dns.sync.failed without secrets.
	audits, err := app.Store().ListAuditLogs(t.Context(), store.AuditLogFilter{
		TargetKind: "node",
		TargetID:   strconv.FormatInt(node.ID, 10),
		Limit:      20,
	})
	require.NoError(t, err)
	var sawSyncOK, sawSyncFail bool
	for _, a := range audits {
		assert.NotContains(t, a.MetaJSON, cfToken)
		if a.Action == "node.dns.sync" {
			sawSyncOK = true
		}
		if a.Action == "node.dns.sync.failed" {
			sawSyncFail = true
			assert.Contains(t, a.MetaJSON, `"rolled_back":true`)
		}
	}
	assert.True(t, sawSyncOK, "expected node.dns.sync audit entry")
	assert.True(t, sawSyncFail, "expected node.dns.sync.failed audit entry")

	// 7. Omitting dns_provider_meta.proxied on Cloudflare explicitly un-proxies an existing proxied record.
	var unproxyNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":              "unproxy-node",
		"agent_addr":        "10.250.0.123:9223",
		"public_ipv4":       "198.51.100.123",
		"publish_ipv6":      false,
		"public_domain":     "unproxy.example.com",
		"dns_provider_id":   cfProv.ID,
		"dns_provider_meta": map[string]any{"zone_id": zoneID, "ttl": "120"},
		"enabled":           false,
	}, http.StatusCreated, &unproxyNode)
	mu.Lock()
	failAAAA = false
	records["A|unproxy.example.com"] = cfRec{
		ID:      "rec-a-unproxy",
		Type:    "A",
		Name:    "unproxy.example.com",
		Content: "198.51.100.123",
		TTL:     1,
		Proxied: true,
	}
	mu.Unlock()
	var unproxyResp server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(unproxyNode.ID, 10)+"/dns/sync", nil, http.StatusOK, &unproxyResp)
	require.Len(t, unproxyResp.Changes, 1)
	assert.Equal(t, "updated", unproxyResp.Changes[0].Action)
	assert.False(t, unproxyResp.Changes[0].Proxied)
	assert.Equal(t, 120, unproxyResp.Changes[0].TTL)
	mu.Lock()
	assert.False(t, records["A|unproxy.example.com"].Proxied)
	assert.Equal(t, 120, records["A|unproxy.example.com"].TTL)
	mu.Unlock()
}
