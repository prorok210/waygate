package ipmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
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
	if err != nil {
		t.Fatalf("NewProvider(cloudflare): %v", err)
	}
	if prov.Kind() != ProviderKindCloudflare || !prov.Capabilities().CanManageDNS || prov.Capabilities().CanAllocateIP {
		t.Fatalf("unexpected cloudflare capabilities: %+v", prov.Capabilities())
	}
	if strings.Contains(prov.(*CloudflareProvider).String(), testToken) {
		t.Fatal("CloudflareProvider.String() leaked api_token")
	}

	dnsProv := prov.(DNSProvider)
	proxiedFalse := false

	// Update existing A record AND create new AAAA record in one call.
	changes, err := dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.20", TTL: 120, Proxied: &proxiedFalse},
			{Type: "AAAA", Name: "relay.example.com", Content: "2001:db8::20"},
		},
	})
	if err != nil {
		t.Fatalf("UpdateRecords: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d: %+v", len(changes), changes)
	}

	// Verify exact prior values captured on existing A record.
	aChange := changes[0]
	if aChange.Created || aChange.RecordID != "rec-a-1" ||
		aChange.PreviousContent != "192.0.2.10" || aChange.PreviousTTL != 300 || !aChange.PreviousProxied ||
		aChange.NewContent != "198.51.100.20" || aChange.NewTTL != 120 || aChange.NewProxied {
		t.Fatalf("unexpected A record change snapshot: %+v", aChange)
	}

	// Verify created AAAA record snapshot.
	aaaaChange := changes[1]
	if !aaaaChange.Created || aaaaChange.RecordID != "rec-aaaa-2" || aaaaChange.NewContent != "2001:db8::20" || aaaaChange.NewTTL != 1 {
		t.Fatalf("unexpected AAAA record change snapshot: %+v", aaaaChange)
	}

	// Now roll back using captured DNSRecordChange values!
	prevProxied := aChange.PreviousProxied
	_, err = dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: aChange.Name, Content: aChange.PreviousContent, TTL: aChange.PreviousTTL, Proxied: &prevProxied},
			{Type: "AAAA", Name: aaaaChange.Name, Delete: true},
		},
	})
	if err != nil {
		t.Fatalf("rollback UpdateRecords: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	restoredA, ok := records["A|relay.example.com"]
	if !ok || restoredA.Content != "192.0.2.10" || restoredA.TTL != 300 || !restoredA.Proxied {
		t.Fatalf("A record not restored to exact prior state: %+v", restoredA)
	}
	if _, exists := records["AAAA|relay.example.com"]; exists {
		t.Fatal("newly created AAAA record was not deleted during rollback")
	}
}

func TestCloudflareProvider_FailClosedValidationAndNoTokenLeak(t *testing.T) {
	t.Parallel()

	const testToken = "test-token-cf"

	apiCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiCalls++
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":9109,"message":"denied for ` + testToken + `"}]}`))
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   "zone-example-02",
	}, WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	dnsProv := prov.(DNSProvider)

	// Invalid 2nd record (private IP) must fail BEFORE any HTTP call is made!
	_, err = dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.10"},
			{Type: "A", Name: "exit.example.com", Content: "10.250.0.1"},
		},
	})
	if !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("expected ErrInvalidIP, got %v", err)
	}
	if apiCalls != 0 {
		t.Fatalf("expected 0 API calls on pre-validation failure, got %d", apiCalls)
	}

	// Token leak test on API error.
	_, err = dnsProv.UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.10"},
		},
	})
	if err == nil {
		t.Fatal("expected HTTP 403 error")
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatalf("cloudflare error leaked API token: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "[REDACTED]") {
		t.Errorf("expected redacted marker in error, got %q", err.Error())
	}

	// Ambiguous multiple matching records rejected fail-closed.
	dupSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":[
			{"id":"r1","type":"A","name":"relay.example.com","content":"192.0.2.1","ttl":120,"proxied":false},
			{"id":"r2","type":"A","name":"relay.example.com","content":"192.0.2.2","ttl":120,"proxied":false}
		]}`))
	}))
	defer dupSrv.Close()
	dupProv, _ := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   "zone-example-02",
	}, WithBaseURL(dupSrv.URL))
	if _, err := dupProv.(DNSProvider).UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{{Type: "A", Name: "relay.example.com", Content: "198.51.100.10"}},
	}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous record rejection, got %v", err)
	}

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
	partialProv, _ := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": testToken,
		"zone_id":   "zone-example-02",
	}, WithBaseURL(partialSrv.URL))
	partialChanges, err := partialProv.(DNSProvider).UpdateRecords(context.Background(), DNSUpdateRequest{
		Records: []DNSRecord{
			{Type: "A", Name: "relay.example.com", Content: "198.51.100.1"},
			{Type: "AAAA", Name: "relay.example.com", Content: "2001:db8::1"},
		},
	})
	if err == nil {
		t.Fatal("expected partial failure error on second DNS record")
	}
	if len(partialChanges) != 1 || partialChanges[0].PreviousContent != "192.0.2.1" {
		t.Fatalf("expected first applied DNS change returned for rollback, got %+v", partialChanges)
	}
}
