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

func TestHetznerProvider_PrimaryIPFlow(t *testing.T) {
	t.Parallel()

	const testToken = "test-token-hetzner"

	var (
		mu       sync.Mutex
		requests []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bad auth"}}`))
			return
		}
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode allocate payload: %v", err)
			}
			if body["type"] == "ipv6" {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"primary_ip":{"id":102,"ip":"2001:db8:1::/64","type":"ipv6","assignee_id":null}}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"primary_ip":{"id":101,"ip":"198.51.100.42","type":"ipv4","assignee_id":5001}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/102/actions/assign":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["assignee_type"] != "server" || body["assignee_id"] != float64(5001) {
				t.Errorf("unexpected assign payload: %+v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"action":{"id":1,"status":"running"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/101/actions/unassign":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"action":{"id":2,"status":"running"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/primary_ips/101":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected Hetzner request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token":  testToken,
		"ip_type":    "primary",
		"server_id":  "5001",
		"datacenter": "fsn1-dc14",
	}, WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewProvider(hetzner): %v", err)
	}
	if prov.Kind() != ProviderKindHetzner || !prov.Capabilities().CanAllocateIP || prov.Capabilities().CanManageDNS {
		t.Fatalf("unexpected hetzner metadata/capabilities: %+v", prov.Capabilities())
	}
	if strings.Contains(prov.(*HetznerProvider).String(), testToken) {
		t.Fatal("HetznerProvider.String() leaked api_token")
	}

	ipProv := prov.(IPProvider)
	allocV4, err := ipProv.AllocateIP(context.Background(), AllocateRequest{
		Family: FamilyIPv4,
		Name:   "waygate-relay-v4",
	})
	if err != nil {
		t.Fatalf("AllocateIP ipv4: %v", err)
	}
	if allocV4.ID != "101" || allocV4.IP != "198.51.100.42" || !allocV4.Assigned || allocV4.ServerID != "5001" {
		t.Fatalf("unexpected allocV4: %+v", allocV4)
	}

	allocV6, err := ipProv.AllocateIP(context.Background(), AllocateRequest{
		Family: FamilyIPv6,
		Name:   "waygate-relay-v6",
	})
	if err != nil {
		t.Fatalf("AllocateIP ipv6: %v", err)
	}
	if allocV6.ID != "102" || allocV6.IP != "2001:db8:1::1" || allocV6.Assigned {
		t.Fatalf("unexpected allocV6: %+v", allocV6)
	}

	if err := ipProv.AssignIP(context.Background(), AssignRequest{IPID: "102", ServerID: "5001"}); err != nil {
		t.Fatalf("AssignIP: %v", err)
	}
	if err := ipProv.ReleaseIP(context.Background(), "101"); err != nil {
		t.Fatalf("ReleaseIP: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	wantReqs := []string{
		"POST /primary_ips",
		"POST /primary_ips",
		"POST /primary_ips/102/actions/assign",
		"POST /primary_ips/101/actions/unassign",
		"DELETE /primary_ips/101",
	}
	if strings.Join(requests, ",") != strings.Join(wantReqs, ",") {
		t.Errorf("request sequence = %v, want %v", requests, wantReqs)
	}
}

func TestHetznerProvider_FloatingIPAndSecurityGuards(t *testing.T) {
	t.Parallel()

	const testToken = "test-token-hetzner"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/floating_ips":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"floating_ip":{"id":202,"ip":"203.0.113.77","type":"ipv4","server":null}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/floating_ips/202/actions/assign":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"action":{"id":9,"status":"running"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/floating_ips/202/actions/unassign":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"error":{"code":"already_unassigned","message":"not assigned"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/floating_ips/202":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/floating_ips/999/actions/unassign":
			// Simulate upstream mistakenly echoing token in error body!
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"rejected token ` + testToken + `"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/floating_ips/777/actions/assign":
			// Simulate malicious 302 redirect.
			w.Header().Set("Location", "https://evil.example.com/steal")
			w.WriteHeader(http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token":     testToken,
		"ip_type":       "floating",
		"home_location": "fsn1",
	}, WithBaseURL(srv.URL), WithMaxResponseBytes(4096))
	if err != nil {
		t.Fatalf("NewProvider(hetzner floating): %v", err)
	}
	ipProv := prov.(IPProvider)

	alloc, err := ipProv.AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4})
	if err != nil {
		t.Fatalf("AllocateIP floating: %v", err)
	}
	if alloc.ID != "202" || alloc.IP != "203.0.113.77" || alloc.IPType != HetznerIPTypeFloating {
		t.Fatalf("unexpected floating allocation: %+v", alloc)
	}
	if err := ipProv.AssignIP(context.Background(), AssignRequest{IPID: "202", ServerID: "5002"}); err != nil {
		t.Fatalf("AssignIP floating: %v", err)
	}
	if err := ipProv.ReleaseIP(context.Background(), "202"); err != nil {
		t.Fatalf("ReleaseIP already-unassigned floating: %v", err)
	}

	// Token leak protection test.
	err = ipProv.ReleaseIP(context.Background(), "999")
	if err == nil {
		t.Fatal("expected error for HTTP 401")
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatalf("error leaked API token: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "[REDACTED]") {
		t.Errorf("expected redacted marker in error, got %q", err.Error())
	}

	// Redirect refusal test.
	err = ipProv.AssignIP(context.Background(), AssignRequest{IPID: "777", ServerID: "5002"})
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("expected redirect refusal error, got %v", err)
	}

	// Path injection rejected fail-closed.
	if err := ipProv.ReleaseIP(context.Background(), "101/../other"); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for injected ipID, got %v", err)
	}

	// Reject provider response returning RFC 1918 IP.
	badIPSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"primary_ip":{"id":301,"ip":"10.250.0.5","type":"ipv4"}}`))
	}))
	defer badIPSrv.Close()
	badProv, _ := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token":  testToken,
		"datacenter": "fsn1-dc14",
	}, WithBaseURL(badIPSrv.URL))
	if _, err := badProv.(IPProvider).AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4}); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("expected ErrInvalidIP for private IP in response, got %v", err)
	}

	// Oversized response rejected fail-closed.
	bigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(strings.Repeat("a", 5000)))
	}))
	defer bigSrv.Close()
	bigProv, _ := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token":  testToken,
		"datacenter": "fsn1-dc14",
	}, WithBaseURL(bigSrv.URL), WithMaxResponseBytes(1024))
	if _, err := bigProv.(IPProvider).AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("expected response size limit error, got %v", err)
	}

	// Config validation failures.
	for _, cfg := range []map[string]string{
		{},
		{"api_token": "bad\ntoken"},
		{"api_token": testToken, "ip_type": "invalid"},
		{"api_token": testToken, "server_id": "abc"},
		{"api_token": testToken, "base_url": "http://api.hetzner.cloud/v1"},
		{"api_token": testToken, "extra_key": "nope"},
	} {
		if _, err := NewProvider(ProviderKindHetzner, cfg); err == nil {
			t.Errorf("expected invalid hetzner config %v to be rejected", cfg)
		}
	}
}
