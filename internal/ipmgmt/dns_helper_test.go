package ipmgmt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseProviderMetaJSON(t *testing.T) {
	t.Parallel()

	m, err := ParseProviderMetaJSON("")
	require.NoError(t, err)
	assert.Empty(t, m)

	m, err = ParseProviderMetaJSON(`{"record_name":"edge.example.com","ttl":"120"}`)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"record_name": "edge.example.com", "ttl": "120"}, m)

	for _, bad := range []string{
		"null",
		"[]",
		`"str"`,
		`{"record_name":123}`,
		`{"record_name":"bad\nval"}`,
		`{"a":"b"} trailing`,
	} {
		_, err := ParseProviderMetaJSON(bad)
		require.ErrorIs(t, err, ErrInvalidConfig, "input %q should fail", bad)
	}
}

func TestUpdateNodeDNSRecords_CloudflareAndRollback(t *testing.T) {
	t.Parallel()

	const (
		testToken   = "test-token-cf-helper"
		extraSecret = "extra-node-secret-xyz"
		zoneDefault = "zone-example-01"
		zoneMeta    = "zone-meta-02"
	)

	var (
		mu      sync.Mutex
		records = map[string]cfDNSRecordPayload{
			zoneDefault + "|A|edge.example.com": {
				ID:      "rec-edge-a",
				Type:    "A",
				Name:    "edge.example.com",
				Content: "192.0.2.10",
				TTL:     300,
				Proxied: false,
			},
			zoneMeta + "|A|alt.example.com": {
				ID:      "rec-alt-a",
				Type:    "A",
				Name:    "alt.example.com",
				Content: "198.51.100.10",
				TTL:     120,
				Proxied: true,
			},
		}
		failAAAA bool
		fail404  bool
		apiCalls int
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		apiCalls++

		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/zones/"), "/")
		if len(parts) < 2 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		zid := parts[0]

		if fail404 {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":81044,"message":"zone missing for ` + testToken + ` and ` + extraSecret + `"}]}`))
			return
		}

		switch {
		case r.Method == http.MethodGet:
			key := zid + "|" + r.URL.Query().Get("type") + "|" + r.URL.Query().Get("name")
			var list []cfDNSRecordPayload
			if rec, ok := records[key]; ok {
				list = append(list, rec)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": list})
		case r.Method == http.MethodPut && len(parts) == 3:
			var body cfDNSRecordPayload
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = parts[2]
			records[zid+"|"+body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodPost:
			var body cfDNSRecordPayload
			_ = json.NewDecoder(r.Body).Decode(&body)
			if failAAAA && body.Type == "AAAA" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"upstream err ` + extraSecret + `"}]}`))
				return
			}
			body.ID = "rec-created-" + strings.ToLower(body.Type)
			records[zid+"|"+body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	provAny, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   zoneDefault,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	dnsProv, ok := provAny.(DNSProvider)
	require.True(t, ok)

	ctx := context.Background()

	// 1. Update both A and AAAA using PublicDomain fallback.
	res, err := UpdateNodeDNSRecords(ctx, dnsProv, NodeDNSUpdateRequest{
		PublicDomain: "EDGE.example.com.",
		IPv4:         "203.0.113.200",
		IPv6:         "2001:db8::200",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "edge.example.com", res.Domain)
	require.Len(t, res.Changes, 2)
	assert.Equal(t, "203.0.113.200", res.Changes[0].NewContent)
	assert.Equal(t, "2001:db8::200", res.Changes[1].NewContent)

	// 2. DNSMeta["record_name"], zone_id, ttl, proxied override defaults (IPv4 only).
	resMeta, err := UpdateNodeDNSRecords(ctx, dnsProv, NodeDNSUpdateRequest{
		PublicDomain: "ignored.example.com",
		DNSMeta: map[string]string{
			"record_name": "alt.example.com",
			"zone_id":     zoneMeta,
			"ttl":         "300",
			"proxied":     "false",
		},
		IPv4: "203.0.113.55",
	})
	require.NoError(t, err)
	assert.Equal(t, "alt.example.com", resMeta.Domain)
	assert.Equal(t, zoneMeta, resMeta.ZoneID)
	require.Len(t, resMeta.Changes, 1)
	assert.Equal(t, 300, resMeta.Changes[0].NewTTL)
	assert.False(t, resMeta.Changes[0].NewProxied)

	// 3. Pre-validation errors make ZERO API calls.
	mu.Lock()
	callsBefore := apiCalls
	mu.Unlock()

	for _, tc := range []struct {
		name    string
		prov    DNSProvider
		req     NodeDNSUpdateRequest
		wantErr error
	}{
		{
			name:    "nil provider",
			prov:    nil,
			req:     NodeDNSUpdateRequest{PublicDomain: "edge.example.com", IPv4: "203.0.113.1"},
			wantErr: ErrUnsupported,
		},
		{
			name:    "missing domain and record_name",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{IPv4: "203.0.113.1"},
			wantErr: ErrInvalidConfig,
		},
		{
			name:    "forbidden local domain",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{PublicDomain: "node.local", IPv4: "203.0.113.1"},
			wantErr: ErrInvalidConfig,
		},
		{
			name:    "raw IP as domain",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{PublicDomain: "192.0.2.1", IPv4: "203.0.113.1"},
			wantErr: ErrInvalidConfig,
		},
		{
			name:    "private IPv4 rejected",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{PublicDomain: "edge.example.com", IPv4: "10.250.0.1"},
			wantErr: ErrInvalidIP,
		},
		{
			name:    "ULA IPv6 rejected",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{PublicDomain: "edge.example.com", IPv6: "fd00:db8::1"},
			wantErr: ErrInvalidIP,
		},
		{
			name:    "empty IPs rejected",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{PublicDomain: "edge.example.com"},
			wantErr: ErrInvalidConfig,
		},
		{
			name:    "bad meta ttl",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{PublicDomain: "edge.example.com", IPv4: "203.0.113.1", DNSMeta: map[string]string{"ttl": "15"}},
			wantErr: ErrInvalidConfig,
		},
		{
			name:    "bad meta proxied",
			prov:    dnsProv,
			req:     NodeDNSUpdateRequest{PublicDomain: "edge.example.com", IPv4: "203.0.113.1", DNSMeta: map[string]string{"proxied": "maybe"}},
			wantErr: ErrInvalidConfig,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := UpdateNodeDNSRecords(ctx, tc.prov, tc.req)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}

	mu.Lock()
	assert.Equal(t, callsBefore, apiCalls, "pre-validation failures must make 0 HTTP calls")
	failAAAA = true
	mu.Unlock()

	// 4. Partial failure (A succeeds, AAAA fails 500) rolls back A and scrubs extraSecret.
	partialRes, err := UpdateNodeDNSRecords(ctx, dnsProv, NodeDNSUpdateRequest{
		PublicDomain: "alt.example.com",
		DNSMeta:      map[string]string{"zone_id": zoneMeta},
		IPv4:         "192.0.2.99",
		IPv6:         "2001:db8::99",
		Secrets:      []string{extraSecret},
	})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), extraSecret)
	assert.Contains(t, err.Error(), "[REDACTED]")
	require.NotNil(t, partialRes)
	assert.True(t, partialRes.RolledBack)

	mu.Lock()
	assert.Equal(t, "203.0.113.55", records[zoneMeta+"|A|alt.example.com"].Content, "partial failure rollback must restore previous A record")
	failAAAA = false
	fail404 = true
	mu.Unlock()

	// 5. Sentinel ErrNotFound is preserved even when extraSecret is scrubbed!
	_, err = UpdateNodeDNSRecords(ctx, dnsProv, NodeDNSUpdateRequest{
		PublicDomain: "edge.example.com",
		IPv4:         "203.0.113.88",
		Secrets:      []string{extraSecret},
	})
	require.ErrorIs(t, err, ErrNotFound)
	assert.NotContains(t, err.Error(), testToken)
	assert.NotContains(t, err.Error(), extraSecret)
	assert.Contains(t, err.Error(), "[REDACTED]")
}

func TestUpdateNodeDNSRecords_PluginDNSProvider(t *testing.T) {
	ctx := context.Background()
	pluginDir := sharedExamplePluginsDir(t)

	reg := NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(ctx, pluginDir))

	provAny, err := reg.NewProvider("example-dns", map[string]string{
		"api_token": "tok-example-dns",
		"zone_id":   "zone-example-001",
	})
	require.NoError(t, err)
	dnsProv, ok := provAny.(DNSProvider)
	require.True(t, ok)

	res, err := UpdateNodeDNSRecords(ctx, dnsProv, NodeDNSUpdateRequest{
		PublicDomain: "node1.example.com",
		IPv4:         "203.0.113.200",
		IPv6:         "2001:db8::200",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "node1.example.com", res.Domain)
	require.Len(t, res.Changes, 2)
	assert.Equal(t, "203.0.113.200", res.Changes[0].NewContent)
	assert.Equal(t, "2001:db8::200", res.Changes[1].NewContent)
}
