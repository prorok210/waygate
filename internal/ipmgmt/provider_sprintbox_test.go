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

func TestSprintboxProvider_FullLifecycleAndCustomEndpoints(t *testing.T) {
	t.Parallel()

	const testToken = "test-token-sprintbox"

	var (
		mu       sync.Mutex
		requests []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"token ` + testToken + ` rejected"}}`))
			return
		}
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/vds/vds-42/ips":
			_, _ = w.Write([]byte(`{"ips":[{"id":"ip-1","ip":"192.0.2.10","family":"ipv4","attached":true,"primary":true,"server_id":"vds-42"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/vds/vds-42/ips":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["family"] != "ipv4" || body["server_id"] != "vds-42" {
				t.Errorf("unexpected allocate payload: %+v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"ip":{"id":77,"ip":"198.51.100.77","family":"ipv4","attached":false}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/vds/vds-42/ips/77/attach":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/vds/vds-42/ips/77/detach":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/vds/vds-42/ips/77":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/vds/vds-42/ips/88/detach":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"already_detached","message":"already detached"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/vds/vds-42/ips/88":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/custom/servers/vds-42/addresses":
			_, _ = w.Write([]byte(`{"data":[{"id":"ip-9","address":"2001:db8::9","type":"ipv6","assigned":true,"vds_id":"vds-42"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"not_found","message":"unknown path ` + testToken + `"}`))
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"api_token": testToken,
		"vds_id":    "vds-42",
	}, WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewProvider(sprintbox): %v", err)
	}
	if prov.Kind() != ProviderKindSprintbox || !prov.Capabilities().CanAllocateIP || prov.Capabilities().CanManageDNS {
		t.Fatalf("unexpected sprintbox capabilities: %+v", prov.Capabilities())
	}

	sb := prov.(*SprintboxProvider)
	if strings.Contains(sb.String(), testToken) {
		t.Fatal("SprintboxProvider.String() leaked api_token")
	}

	listed, err := sb.ListIPs(context.Background(), "")
	if err != nil || len(listed) != 1 || listed[0].IP != "192.0.2.10" || !listed[0].Attached {
		t.Fatalf("ListIPs unexpected: (%+v, %v)", listed, err)
	}

	alloc, err := sb.AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4, Name: "relay-new"})
	if err != nil {
		t.Fatalf("AllocateIP: %v", err)
	}
	if alloc.ID != "77" || alloc.IP != "198.51.100.77" || alloc.Assigned {
		t.Fatalf("unexpected Sprintbox allocation: %+v", alloc)
	}

	if err := sb.AssignIP(context.Background(), AssignRequest{IPID: alloc.ID}); err != nil {
		t.Fatalf("AssignIP: %v", err)
	}
	if err := sb.DetachIP(context.Background(), "", alloc.ID); err != nil {
		t.Fatalf("DetachIP: %v", err)
	}
	if err := sb.ReleaseIP(context.Background(), alloc.ID); err != nil {
		t.Fatalf("ReleaseIP: %v", err)
	}
	if err := sb.ReleaseIP(context.Background(), "88"); err != nil {
		t.Fatalf("ReleaseIP already_detached: %v", err)
	}

	// Custom endpoint template override test.
	customProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"api_token": testToken,
		"server_id": "vds-42",
	}, WithBaseURL(srv.URL), WithSprintboxEndpoints(SprintboxEndpoints{
		ListIPs: "/custom/servers/{server_id}/addresses",
	}))
	if err != nil {
		t.Fatalf("NewProvider(sprintbox custom): %v", err)
	}
	customIPs, err := customProv.(*SprintboxProvider).ListIPs(context.Background(), "")
	if err != nil || len(customIPs) != 1 || customIPs[0].IP != "2001:db8::9" || customIPs[0].Family != FamilyIPv6 {
		t.Fatalf("custom endpoint ListIPs unexpected: (%+v, %v)", customIPs, err)
	}

	// Token leak protection on 404/error body echoing token.
	err = sb.ReleaseIP(context.Background(), "missing-ip")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatalf("sprintbox error leaked API token: %q", err.Error())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requests) < 7 {
		t.Errorf("expected at least 7 requests recorded, got %v", requests)
	}
}

func TestSprintboxProvider_ConfigValidation(t *testing.T) {
	t.Parallel()

	badConfigs := []map[string]string{
		{},
		{"api_token": "test-token-sprintbox"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "vds_id": "vds-2"},
		{"api_token": "test-token-sprintbox", "server_id": "../escape"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "auth_scheme": "Basic"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "base_url": "http://cp.sprintbox.ru/api/v1"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "base_url": "https://127.0.0.1/api/v1"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "base_url": "https://169.254.169.254/latest"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "base_url": "https://admin.internal/api/v1"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/../admin"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/./ips"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/%2e%2e/admin"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/%2f/admin"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/%5c/admin"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/%00/ips"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds\\admin"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "//vds/ips"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds//ips"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/{unknown}/ips"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/{server_id/ips"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "/vds/server_id}/ips"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "endpoint_list_ips": "relative/path"},
		{"api_token": "test-token-sprintbox", "server_id": "vds-1", "unknown_field": "x"},
	}
	for _, cfg := range badConfigs {
		if _, err := NewProvider(ProviderKindSprintbox, cfg); err == nil {
			t.Errorf("expected invalid sprintbox config %v to be rejected", cfg)
		}
	}
}
