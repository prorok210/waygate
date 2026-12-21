package ipmgmt

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloudflareProvider_UpdateCreateDeleteAndRollbackCapture(t *testing.T) {
	t.Parallel()

	const (
		testToken = "test-token-cf"
		zoneID    = "zone-example-01"
	)

	var mu sync.Mutex
	records := map[string]cfDNSRecordPayload{
		"A|relay.example.com": {
			ID:      "rec-a-1",
			Type:    "A",
			Name:    "relay.example.com",
			Content: "192.0.2.10",
			TTL:     300,
			Proxied: true,
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"invalid token ` + testToken + `"}]}`))
			return
		}

		mu.Lock()
		defer mu.Unlock()

		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			key := r.URL.Query().Get("type") + "|" + r.URL.Query().Get("name")
			var list []cfDNSRecordPayload
			if rec, ok := records[key]; ok {
				list = append(list, rec)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  list,
			})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, prefix+"/"):
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			var body cfDNSRecordPayload
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body.ID = id
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  body,
			})
		case r.Method == http.MethodPost && r.URL.Path == prefix:
			var body cfDNSRecordPayload
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body.ID = "rec-aaaa-2"
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  body,
			})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix+"/"):
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			for k, rec := range records {
				if rec.ID == id {
					delete(records, k)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  map[string]string{"id": id},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   zoneID,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	assert.Equal(t, ProviderKindCloudflare, prov.Kind())
	assert.True(t, prov.Capabilities().CanManageDNS)
	assert.True(t, prov.Capabilities().CanManageTXT)
	assert.False(t, prov.Capabilities().CanAllocateIP)
	assert.False(t, prov.Capabilities().CanRotateIP)
	assert.False(t, prov.Capabilities().CanRebootServer)
	assert.Empty(t, prov.Capabilities().RotationFlow)

	cfProv, ok := prov.(*CloudflareProvider)
	require.True(t, ok)
	assert.NotContains(t, cfProv.String(), testToken)

	dnsProv, ok := prov.(DNSProvider)
	require.True(t, ok)
	proxiedFalse := false

	// Update existing A record AND create new AAAA record in one call.
	changes, err := dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.20", TTL: 120, Proxied: &proxiedFalse},
			{Type: "AAAA", Name: "relay.example.com", Content: "2001:db8::20"},
		},
	})
	require.NoError(t, err)
	require.Len(t, changes, 2)

	// Verify exact prior values captured on existing A record.
	aChange := changes[0]
	assert.False(t, aChange.Created)
	assert.Equal(t, "rec-a-1", aChange.RecordID)
	assert.Equal(t, "192.0.2.10", aChange.PreviousContent)
	assert.Equal(t, 300, aChange.PreviousTTL)
	assert.True(t, aChange.PreviousProxied)
	assert.Equal(t, "198.51.100.20", aChange.NewContent)
	assert.Equal(t, 120, aChange.NewTTL)
	assert.False(t, aChange.NewProxied)

	// Verify created AAAA record snapshot.
	aaaaChange := changes[1]
	assert.True(t, aaaaChange.Created)
	assert.Equal(t, "rec-aaaa-2", aaaaChange.RecordID)
	assert.Equal(t, "2001:db8::20", aaaaChange.NewContent)
	assert.Equal(t, 1, aaaaChange.NewTTL)

	// Now roll back using captured DNSRecordChange values!
	prevProxied := aChange.PreviousProxied
	_, err = dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: aChange.Name, Content: aChange.PreviousContent, TTL: aChange.PreviousTTL, Proxied: &prevProxied},
			{Type: "AAAA", Name: aaaaChange.Name, Delete: true},
		},
	})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	restoredA, existsA := records["A|relay.example.com"]
	require.True(t, existsA)
	assert.Equal(t, "192.0.2.10", restoredA.Content)
	assert.Equal(t, 300, restoredA.TTL)
	assert.True(t, restoredA.Proxied)
	_, existsAAAA := records["AAAA|relay.example.com"]
	assert.False(t, existsAAAA, "newly created AAAA record was not deleted during rollback")
}

func TestCloudflareProvider_FailClosedValidationAndNoTokenLeak(t *testing.T) {
	t.Parallel()

	const testToken = "test-token-cf"

	apiCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apiCalls++
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":9109,"message":"denied for ` + testToken + `"}]}`))
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   "zone-example-02",
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	dnsProv, ok := prov.(DNSProvider)
	require.True(t, ok)

	// Invalid 2nd record (private IP) must fail BEFORE any HTTP call is made!
	_, err = dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.10"},
			{Type: "A", Name: "exit.example.com", Content: "10.250.0.1"},
		},
	})
	require.ErrorIs(t, err, ErrInvalidIP)
	assert.Equal(t, 0, apiCalls, "expected 0 API calls on pre-validation failure")

	// Token leak test on API error.
	_, err = dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.10"},
		},
	})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
	assert.Contains(t, err.Error(), "[REDACTED]")

	// Ambiguous multiple matching records rejected fail-closed.
	dupSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":[
			{"id":"r1","type":"A","name":"relay.example.com","content":"192.0.2.1","ttl":120,"proxied":false},
			{"id":"r2","type":"A","name":"relay.example.com","content":"192.0.2.2","ttl":120,"proxied":false}
		]}`))
	}))
	defer dupSrv.Close()
	dupProv, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   "zone-example-02",
	}, WithBaseURL(dupSrv.URL))
	require.NoError(t, err)
	dupDNS, ok := dupProv.(DNSProvider)
	require.True(t, ok)
	_, err = dupDNS.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{{Type: "A", Name: "relay.example.com", Content: "198.51.100.10"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ambiguous")

	// Partial failure returns already-applied changes alongside the error so callers can roll back.
	partialSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Query().Get("type") == "A":
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":[{"id":"r-a","type":"A","name":"relay.example.com","content":"192.0.2.1","ttl":120,"proxied":false}]}`))
		case r.Method == http.MethodPut:
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":{"id":"r-a","type":"A","name":"relay.example.com","content":"198.51.100.1","ttl":120,"proxied":false}}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"upstream failure"}]}`))
		}
	}))
	defer partialSrv.Close()
	partialProv, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   "zone-example-02",
	}, WithBaseURL(partialSrv.URL))
	require.NoError(t, err)
	partialDNS, ok := partialProv.(DNSProvider)
	require.True(t, ok)
	partialChanges, err := partialDNS.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.1"},
			{Type: "AAAA", Name: "relay.example.com", Content: "2001:db8::1"},
		},
	})
	require.Error(t, err)
	require.Len(t, partialChanges, 1)
	assert.Equal(t, "192.0.2.1", partialChanges[0].PreviousContent)

	// Account-level Cloudflare config without default zone_id is valid; UpdateRecords requires zone_id per call.
	noZoneProv, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(partialSrv.URL))
	require.NoError(t, err)
	noZoneDNS, ok := noZoneProv.(DNSProvider)
	require.True(t, ok)
	_, err = noZoneDNS.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{{Type: "A", Name: "relay.example.com", Content: "198.51.100.1"}},
	})
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestCloudflareProvider_TXTRecordLifecycle(t *testing.T) {
	t.Parallel()

	const (
		testToken = "test-txt-token"
		zoneID    = "zone-txt-01"
	)

	var (
		mu         sync.Mutex
		nextID     = 1
		txtRecords = make(map[string]cfDNSRecordPayload)
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"bad token"}]}`))
			return
		}
		mu.Lock()
		defer mu.Unlock()

		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			recType := r.URL.Query().Get("type")
			name := r.URL.Query().Get("name")
			var matches []cfDNSRecordPayload
			for _, rec := range txtRecords {
				if rec.Type == recType && rec.Name == name {
					matches = append(matches, rec)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  matches,
			})
		case r.Method == http.MethodPost && r.URL.Path == prefix:
			var body cfDNSRecordPayload
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			assert.False(t, body.Proxied, "TXT records must not be proxied")
			body.ID = fmt.Sprintf("rec-txt-%d", nextID)
			nextID++
			txtRecords[body.ID] = body
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  body,
			})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix+"/"):
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			delete(txtRecords, id)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result":  map[string]string{"id": id},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   zoneID,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	txtProv, ok := prov.(TXTRecordProvider)
	require.True(t, ok)

	// Invalid TXT FQDN or empty content fails closed before network I/O.
	_, err = txtProv.UpsertTXTRecord(context.Background(), TXTUpsertRequest{
		Name:    "_acme-challenge.localhost",
		Content: "digest-1",
	})
	require.ErrorIs(t, err, ErrInvalidConfig)

	_, err = txtProv.UpsertTXTRecord(context.Background(), TXTUpsertRequest{
		Name:    "_acme-challenge.sub.example.com",
		Content: "",
	})
	require.ErrorIs(t, err, ErrInvalidConfig)

	// Valid ACME challenge TXT record creation.
	ch1, err := txtProv.UpsertTXTRecord(context.Background(), TXTUpsertRequest{
		Name:    "_acme-challenge.sub.example.com.",
		Content: "digest-alpha",
		TTL:     60,
	})
	require.NoError(t, err)
	assert.True(t, ch1.Created)
	assert.Equal(t, "_acme-challenge.sub.example.com", ch1.Name)
	assert.Equal(t, "digest-alpha", ch1.Content)
	assert.Equal(t, 60, ch1.TTL)

	// Re-upserting identical value is idempotent.
	ch1Reuse, err := txtProv.UpsertTXTRecord(context.Background(), TXTUpsertRequest{
		Name:    "_acme-challenge.sub.example.com",
		Content: "digest-alpha",
	})
	require.NoError(t, err)
	assert.False(t, ch1Reuse.Created)
	assert.Equal(t, ch1.RecordID, ch1Reuse.RecordID)

	// Multiple simultaneous tokens under _acme-challenge do not conflict.
	ch2, err := txtProv.UpsertTXTRecord(context.Background(), TXTUpsertRequest{
		Name:    "_acme-challenge.sub.example.com",
		Content: "digest-beta",
	})
	require.NoError(t, err)
	assert.True(t, ch2.Created)
	assert.NotEqual(t, ch1.RecordID, ch2.RecordID)

	// Delete only matching content leaves digest-beta intact.
	require.NoError(t, txtProv.DeleteTXTRecord(context.Background(), TXTDeleteRequest{
		Name:    "_acme-challenge.sub.example.com",
		Content: "digest-alpha",
	}))
	mu.Lock()
	assert.Len(t, txtRecords, 1)
	mu.Unlock()

	// Delete remaining TXT record cleanly (idempotent if called twice).
	require.NoError(t, txtProv.DeleteTXTRecord(context.Background(), TXTDeleteRequest{
		Name: "_acme-challenge.sub.example.com",
	}))
	require.NoError(t, txtProv.DeleteTXTRecord(context.Background(), TXTDeleteRequest{
		Name: "_acme-challenge.sub.example.com",
	}))
	mu.Lock()
	assert.Empty(t, txtRecords)
	mu.Unlock()
}

func TestCloudflareProvider_TestConnection(t *testing.T) {
	t.Parallel()

	const testToken = "test-cf-conn-secret"
	tokenStatus := "active"
	var failAuth bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer "+testToken, r.Header.Get("Authorization"))
		if failAuth {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":9109,"message":"bad token ` + testToken + `"}]}`))
			return
		}
		switch r.URL.Path {
		case "/zones/zone-example-01":
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":{"id":"zone-example-01","name":"example.com","status":"active"}}`))
		case "/user/tokens/verify":
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":{"id":"tok-1","status":"` + tokenStatus + `"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// 1. With default zone_id -> GET /zones/{zone_id} and returns zone name as account_hint.
	zoneProv, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   "zone-example-01",
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	zoneTester, ok := zoneProv.(ConnectionTester)
	require.True(t, ok)

	resZone, err := zoneTester.TestConnection(context.Background())
	require.NoError(t, err)
	assert.True(t, resZone.OK)
	assert.Equal(t, "example.com", resZone.AccountHint)

	// 2. Without default zone_id -> GET /user/tokens/verify checking status == "active".
	acctProv, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	acctTester, ok := acctProv.(ConnectionTester)
	require.True(t, ok)

	resAcct, err := acctTester.TestConnection(context.Background())
	require.NoError(t, err)
	assert.True(t, resAcct.OK)
	assert.Equal(t, "token active", resAcct.AccountHint)

	// Non-active token fails closed.
	tokenStatus = "disabled"
	disabledRes, err := acctTester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, disabledRes.OK)
	assert.Contains(t, disabledRes.Detail, "disabled")

	// Auth failure scrubs secret token.
	failAuth = true
	authRes, err := zoneTester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, authRes.OK)
	assert.NotContains(t, err.Error(), testToken)
	assert.NotContains(t, authRes.Detail, testToken)
	assert.Contains(t, authRes.Detail, "[REDACTED]")
}

func TestCloudflareProviderListZones(t *testing.T) {
	t.Parallel()

	const testToken = "cf-zones-tok"
	failAuth := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer "+testToken, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		if failAuth {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"invalid token ` + testToken + `"}]}`))
			return
		}
		if r.URL.Path != "/zones" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.URL.Query().Get("page") {
		case "1":
			items := make([]map[string]string, 0, cfZonesPerPage)
			items = append(items, map[string]string{"id": "zone-b", "name": "zeta.example.com", "status": "active"})
			for i := 1; i < cfZonesPerPage; i++ {
				items = append(items, map[string]string{
					"id":     fmt.Sprintf("zone-p1-%02d", i),
					"name":   fmt.Sprintf("m%02d.example.com", i),
					"status": "active",
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":     true,
				"result":      items,
				"result_info": map[string]int{"page": 1, "per_page": cfZonesPerPage, "total_pages": 2},
			})
		case "2":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result": []map[string]string{
					{"id": "zone-a", "name": "alpha.example.com", "status": "active"},
					{"id": "zone-b", "name": "zeta.example.com", "status": "active"}, // duplicate ignored
					{"id": "bad/id", "name": "bad.example.com", "status": "active"},  // invalid id skipped
				},
				"result_info": map[string]int{"page": 2, "per_page": cfZonesPerPage, "total_pages": 2},
			})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	lister, ok := prov.(ZoneLister)
	require.True(t, ok)

	zones, err := lister.ListZones(context.Background())
	require.NoError(t, err)
	require.Len(t, zones, cfZonesPerPage+1)
	assert.Equal(t, DNSZone{ID: "zone-a", Name: "alpha.example.com", Status: "active"}, zones[0])
	assert.Equal(t, DNSZone{ID: "zone-b", Name: "zeta.example.com", Status: "active"}, zones[len(zones)-1])

	failAuth = true
	_, err = lister.ListZones(context.Background())
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
	assert.Contains(t, err.Error(), "[REDACTED]")
}

func TestCloudflareProvider_UnchangedSkipsPutAndRollbackSkipsUnchanged(t *testing.T) {
	t.Parallel()

	const (
		testToken = "cf-unchanged-tok"
		zoneID    = "zone-example-03"
	)

	var (
		mu       sync.Mutex
		putCalls int
		records  = map[string]cfDNSRecordPayload{
			"A|node.example.com": {
				ID:      "rec-a-1",
				Type:    "A",
				Name:    "node.example.com",
				Content: "198.51.100.10",
				TTL:     120,
				Proxied: true,
			},
			"AAAA|node.example.com": {
				ID:      "rec-aaaa-1",
				Type:    "AAAA",
				Name:    "node.example.com",
				Content: "2001:db8::10",
				TTL:     120,
				Proxied: false,
			},
		}
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			key := r.URL.Query().Get("type") + "|" + r.URL.Query().Get("name")
			var list []cfDNSRecordPayload
			if rec, ok := records[key]; ok {
				list = append(list, rec)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": list})
		case r.Method == http.MethodPut:
			putCalls++
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"unexpected PUT"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   zoneID,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	dnsProv, ok := prov.(DNSProvider)
	require.True(t, ok)

	proxiedTrue := true
	proxiedFalse := false
	changes, err := dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "node.example.com", Content: "198.51.100.10", TTL: 120, Proxied: &proxiedTrue},
			{Type: "AAAA", Name: "node.example.com", Content: "2001:0db8:0000:0000::10", TTL: 120, Proxied: &proxiedFalse},
		},
	})
	require.NoError(t, err)
	require.Len(t, changes, 2)
	assert.True(t, changes[0].Unchanged)
	assert.True(t, changes[1].Unchanged)
	assert.Equal(t, "unchanged", DNSRecordChangeAction(changes[0]))
	assert.Equal(t, "unchanged", DNSRecordChangeAction(changes[1]))

	mu.Lock()
	assert.Equal(t, 0, putCalls, "unchanged records must not issue PUT requests")
	mu.Unlock()

	assert.Equal(t, "created", DNSRecordChangeAction(DNSRecordChange{Created: true}))
	assert.Equal(t, "updated", DNSRecordChangeAction(DNSRecordChange{
		PreviousContent: "192.0.2.1",
		NewContent:      "198.51.100.1",
		PreviousTTL:     120,
		NewTTL:          120,
	}))
	assert.Equal(t, "updated", DNSRecordChangeAction(DNSRecordChange{
		PreviousContent: "198.51.100.1",
		NewContent:      "198.51.100.1",
		PreviousTTL:     120,
		NewTTL:          300,
	}))
	assert.Equal(t, "unchanged", DNSRecordChangeAction(DNSRecordChange{
		PreviousContent: "2001:0db8::1",
		NewContent:      "2001:db8::1",
		PreviousTTL:     120,
		NewTTL:          120,
		PreviousProxied: false,
		NewProxied:      false,
	}))

	// Rollback must skip Unchanged entries and issue zero PUTs.
	assert.True(t, rollbackPartialDNSChanges(context.Background(), dnsProv, zoneID, changes))
	mu.Lock()
	assert.Equal(t, 0, putCalls)
	mu.Unlock()
}

func TestCloudflareProvider_ProxiedCustomTTLNormalizedAsUnchanged(t *testing.T) {
	t.Parallel()

	const (
		testToken = "cf-proxied-ttl-tok"
		zoneID    = "zone-example-04"
	)

	var (
		mu       sync.Mutex
		putCalls int
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result": []cfDNSRecordPayload{{
					ID:      "rec-a-proxied",
					Type:    "A",
					Name:    "proxied.example.com",
					Content: "198.51.100.44",
					TTL:     1,
					Proxied: true,
				}},
			})
		case r.Method == http.MethodPut:
			putCalls++
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"unexpected PUT"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   zoneID,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	dnsProv, ok := prov.(DNSProvider)
	require.True(t, ok)

	proxiedTrue := true
	changes, err := dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "proxied.example.com", Content: "198.51.100.44", TTL: 300, Proxied: &proxiedTrue},
		},
	})
	require.NoError(t, err)
	require.Len(t, changes, 1)
	assert.True(t, changes[0].Unchanged)
	assert.Equal(t, 1, changes[0].NewTTL)
	assert.Equal(t, "unchanged", DNSRecordChangeAction(changes[0]))

	mu.Lock()
	assert.Equal(t, 0, putCalls, "proxied record with ttl=1 must match requested proxied ttl=300 without PUT")
	mu.Unlock()
}
