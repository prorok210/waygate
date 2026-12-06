package ipmgmt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			assert.Equal(t, "ipv4", body["family"])
			assert.Equal(t, "vds-42", body["server_id"])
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
	require.NoError(t, err)
	assert.Equal(t, ProviderKindSprintbox, prov.Kind())
	assert.True(t, prov.Capabilities().CanAllocateIP)
	assert.False(t, prov.Capabilities().CanManageDNS)
	assert.False(t, prov.Capabilities().CanRotateIP)
	assert.False(t, prov.Capabilities().CanRebootServer)
	assert.Empty(t, prov.Capabilities().RotationFlow)

	sb, ok := prov.(*SprintboxProvider)
	require.True(t, ok)
	assert.NotContains(t, sb.String(), testToken)

	listed, err := sb.ListIPs(context.Background(), "")
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "192.0.2.10", listed[0].IP)
	assert.True(t, listed[0].Attached)

	alloc, err := sb.AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4, Name: "relay-new"})
	require.NoError(t, err)
	assert.Equal(t, "77", alloc.ID)
	assert.Equal(t, "198.51.100.77", alloc.IP)
	assert.False(t, alloc.Assigned)

	require.NoError(t, sb.AssignIP(context.Background(), AssignRequest{IPID: alloc.ID}))
	require.NoError(t, sb.DetachIP(context.Background(), "", alloc.ID))
	require.NoError(t, sb.ReleaseIP(context.Background(), alloc.ID))
	require.NoError(t, sb.ReleaseIP(context.Background(), "88"))

	// Custom endpoint template override test.
	customProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"api_token": testToken,
		"server_id": "vds-42",
	}, WithBaseURL(srv.URL), WithSprintboxEndpoints(SprintboxEndpoints{
		ListIPs: "/custom/servers/{server_id}/addresses",
	}))
	require.NoError(t, err)
	customSB, ok := customProv.(*SprintboxProvider)
	require.True(t, ok)
	customIPs, err := customSB.ListIPs(context.Background(), "")
	require.NoError(t, err)
	require.Len(t, customIPs, 1)
	assert.Equal(t, "2001:db8::9", customIPs[0].IP)
	assert.Equal(t, FamilyIPv6, customIPs[0].Family)

	// Multi-VDS account without default server_id/vds_id is valid on setup and resolves server_id per operation.
	multiProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	multiSB, ok := multiProv.(*SprintboxProvider)
	require.True(t, ok)
	multiIPs, err := multiSB.ListIPs(context.Background(), "vds-42")
	require.NoError(t, err)
	require.Len(t, multiIPs, 1)
	assert.Equal(t, "192.0.2.10", multiIPs[0].IP)

	// Missing server_id in both provider config and request fails closed.
	_, err = multiSB.ListIPs(context.Background(), "")
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = multiSB.AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4})
	require.ErrorIs(t, err, ErrInvalidConfig)
	require.ErrorIs(t, multiSB.AssignIP(context.Background(), AssignRequest{IPID: "77"}), ErrInvalidConfig)
	require.ErrorIs(t, multiSB.DetachIP(context.Background(), "", "77"), ErrInvalidConfig)
	require.ErrorIs(t, multiSB.ReleaseIP(context.Background(), "77"), ErrInvalidConfig)

	// Token leak protection on 404/error body echoing token.
	err = sb.ReleaseIP(context.Background(), "missing-ip")
	require.ErrorIs(t, err, ErrNotFound)
	assert.NotContains(t, err.Error(), testToken)

	mu.Lock()
	defer mu.Unlock()
	assert.GreaterOrEqual(t, len(requests), 7)
}

func TestSprintboxProvider_ConfigValidation(t *testing.T) {
	t.Parallel()

	badConfigs := []map[string]string{
		{},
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
		_, err := NewProvider(ProviderKindSprintbox, cfg)
		require.Error(t, err, "expected invalid sprintbox config %v to be rejected", cfg)
	}
}

func TestSprintboxProvider_TestConnection(t *testing.T) {
	t.Parallel()

	const testToken = "test-sb-conn-secret"
	var failUnauthorized bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer "+testToken, r.Header.Get("Authorization"))
		if failUnauthorized {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"rejected ` + testToken + `"}}`))
			return
		}
		switch r.URL.Path {
		case "/custom/vds-42/ips":
			_, _ = w.Write([]byte(`{"ips":[{"id":"ip-1","ip":"192.0.2.10"}]}`))
		case "/vds":
			_, _ = w.Write([]byte(`{"vds":[{"id":"vds-42"},{"id":"vds-43"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// 1. With server_id -> queries ListIPs endpoint.
	srvProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"api_token":         testToken,
		"server_id":         "vds-42",
		"endpoint_list_ips": "/custom/{server_id}/ips",
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	srvTester, ok := srvProv.(ConnectionTester)
	require.True(t, ok)

	resSrv, err := srvTester.TestConnection(context.Background())
	require.NoError(t, err)
	assert.True(t, resSrv.OK)
	assert.Equal(t, "server vds-42 (1 IPs)", resSrv.AccountHint)

	// 2. Without server_id -> queries GET /vds at account level.
	acctProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	acctTester, ok := acctProv.(ConnectionTester)
	require.True(t, ok)

	resAcct, err := acctTester.TestConnection(context.Background())
	require.NoError(t, err)
	assert.True(t, resAcct.OK)
	assert.Equal(t, "2 servers", resAcct.AccountHint)

	// 3. Unauthorized scrubs secret token.
	failUnauthorized = true
	failRes, err := acctTester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, failRes.OK)
	assert.NotContains(t, err.Error(), testToken)
	assert.NotContains(t, failRes.Detail, testToken)
	assert.Contains(t, failRes.Detail, "[REDACTED]")
}
