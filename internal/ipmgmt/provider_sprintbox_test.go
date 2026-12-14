package ipmgmt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSprintboxProvider_DiscoverAndGetServer(t *testing.T) {
	t.Parallel()

	const (
		testLogin   = "a123456"
		testKey     = "sb-secret-auth-key-01"
		testVNCPass = "sb-vnc-secret-pass"
	)

	var (
		listCalls atomic.Int32
		showCalls atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Empty(t, r.Header.Get("Authorization"))
		if r.Header.Get("AUTH-LOGIN") != testLogin || r.Header.Get("AUTH-KEY") != testKey {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"data":null,"error":{"code":40003,"description":"Access denies"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/boxes/list":
			listCalls.Add(1)
			_, _ = w.Write([]byte(`{
				"data": {
					"box-5467": {
						"name": "box-5467",
						"description": "",
						"distributive": "debian12",
						"arch": "x64",
						"cpu_count": 2,
						"memory": 4096,
						"hdd_quota": 32768,
						"hdd_used": 1504,
						"state_id": 0,
						"state_description": "stopped",
						"ipv4": ["10.250.0.5", "203.0.113.90"],
						"ipv6": [],
						"vnc_ip": "192.0.2.10",
						"vnc_port": "5919",
						"vnc_password": "` + testVNCPass + `",
						"use_vlan": true,
						"services": [],
						"backups": []
					},
					"box-4869": {
						"name": "box-4869",
						"description": "edge-spb-01",
						"distributive": "debian12",
						"arch": "x64",
						"cpu_count": 1,
						"memory": 2048,
						"hdd_quota": 32768,
						"hdd_used": 1517,
						"state_id": 1,
						"state_description": "running",
						"ipv4": ["198.51.100.117", "198.51.100.118"],
						"ipv6": ["fd00:db8::1", "2001:db8::4:30"],
						"vnc_ip": "192.0.2.10",
						"vnc_port": "5926",
						"vnc_password": "` + testVNCPass + `",
						"use_vlan": true,
						"services": [{"name": "box32_2gb_1core", "count": 1}],
						"backups": []
					}
				},
				"error": null
			}`))
		case "/box/show":
			showCalls.Add(1)
			assert.Contains(t, r.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
			assert.NoError(t, r.ParseForm())
			boxName := r.FormValue("box_name")
			switch boxName {
			case "box-4869":
				_, _ = w.Write([]byte(`{
					"data": {
						"name": "box-4869",
						"description": "edge-spb-01",
						"cpu_count": 1,
						"memory": 2048,
						"state_id": 1,
						"state_description": "running",
						"ipv4": ["10.250.0.10", "198.51.100.117"],
						"ipv6": ["2001:db8::4:30"],
						"vnc_password": "` + testVNCPass + `",
						"services": [{"name": "box32_2gb_1core", "count": 1}]
					},
					"error": null
				}`))
			case "box-missing":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"data":null,"error":{"code":41006,"description":"Box not found"}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"auth_login": testLogin,
		"auth_key":   testKey,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	assert.Equal(t, ProviderKindSprintbox, prov.Kind())
	caps := prov.Capabilities()
	assert.True(t, caps.CanDiscoverServers)
	assert.True(t, caps.CanRebootServer)
	assert.True(t, caps.RequiresManualIP)
	assert.False(t, caps.CanAllocateIP)
	assert.False(t, caps.CanRotateIP)
	assert.False(t, caps.CanManageDNS)
	assert.Empty(t, caps.RotationFlow)

	_, isIPProvider := prov.(IPProvider)
	assert.False(t, isIPProvider, "sprintbox must not implement IPProvider")
	_, isPrimaryRotator := prov.(PrimaryIPRotator)
	assert.False(t, isPrimaryRotator, "sprintbox must not implement PrimaryIPRotator")

	sbProv, ok := prov.(*SprintboxProvider)
	require.True(t, ok)
	assert.NotContains(t, sbProv.String(), testKey)
	assert.NotContains(t, sbProv.String(), testLogin)

	disc, ok := prov.(ServerDiscoverer)
	require.True(t, ok)

	servers, err := disc.ListServers(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int32(1), listCalls.Load())
	require.Len(t, servers, 2)

	// Deterministically sorted by box ID.
	assert.Equal(t, CloudServer{
		ID:         "box-4869",
		Name:       "edge-spb-01",
		Status:     "running",
		ServerType: "box32_2gb_1core",
		PublicIPv4: "198.51.100.117",
		PublicIPv6: "2001:db8::4:30",
	}, servers[0])
	assert.Equal(t, CloudServer{
		ID:         "box-5467",
		Name:       "box-5467",
		Status:     "stopped",
		ServerType: "2 vCPU / 4096 MB",
		PublicIPv4: "203.0.113.90",
	}, servers[1])

	serialized, err := json.Marshal(servers)
	require.NoError(t, err)
	assert.NotContains(t, string(serialized), testVNCPass)
	assert.NotContains(t, string(serialized), testKey)

	one, err := disc.GetServer(context.Background(), "box-4869")
	require.NoError(t, err)
	assert.Equal(t, int32(1), showCalls.Load())
	assert.Equal(t, "box-4869", one.ID)
	assert.Equal(t, "edge-spb-01", one.Name)
	assert.Equal(t, "running", one.Status)
	assert.Equal(t, "198.51.100.117", one.PublicIPv4)
	assert.Equal(t, "2001:db8::4:30", one.PublicIPv6)

	_, err = disc.GetServer(context.Background(), "box-missing")
	require.ErrorIs(t, err, ErrNotFound)

	_, err = disc.GetServer(context.Background(), "../escape")
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestSprintboxProvider_ListServersEmptyFormats(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty_object", `{"data":{},"error":null}`},
		{"empty_array", `{"data":[],"error":null}`},
		{"null_data", `{"data":null,"error":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			prov, err := NewProvider(ProviderKindSprintbox, map[string]string{
				"auth_login": "a123456",
				"auth_key":   "sb-key-empty",
			}, WithBaseURL(srv.URL))
			require.NoError(t, err)

			disc, ok := prov.(ServerDiscoverer)
			require.True(t, ok)
			servers, err := disc.ListServers(context.Background())
			require.NoError(t, err)
			assert.Empty(t, servers)

			tester, ok := prov.(ConnectionTester)
			require.True(t, ok)
			res, err := tester.TestConnection(context.Background())
			require.NoError(t, err)
			assert.True(t, res.OK)
			assert.Equal(t, "0 servers", res.AccountHint)
		})
	}
}

func TestSprintboxProvider_RebootServerAndPolling(t *testing.T) {
	t.Parallel()

	const (
		testLogin   = "a123456"
		testKey     = "sb-reboot-secret-key"
		testVNCPass = "sb-vnc-pass-leak-check"
		taskID      = "a7890c4b-7a75-480f-b7fd-014272728ac0"
	)

	var statusPolls atomic.Int32
	var mode atomic.Value
	mode.Store("ok")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, testLogin, r.Header.Get("AUTH-LOGIN"))
		assert.Equal(t, testKey, r.Header.Get("AUTH-KEY"))
		assert.NoError(t, r.ParseForm())
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/box/restart":
			boxName := r.FormValue("box_name")
			if boxName == "box-missing" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"data":null,"error":{"code":41006,"description":"Box not found"}}`))
				return
			}
			assert.Equal(t, "box-4869", boxName)
			_, _ = w.Write([]byte(`{"data":{"id":"` + taskID + `"},"error":null}`))
		case "/status/show":
			assert.Equal(t, taskID, r.FormValue("id"))
			n := statusPolls.Add(1)
			curMode, _ := mode.Load().(string)
			switch curMode {
			case "ok":
				if n < 2 {
					_, _ = w.Write([]byte(`{"data":{"id":"` + taskID + `","status":"started"},"error":null}`))
					return
				}
				_, _ = w.Write([]byte(`{"data":{"id":"` + taskID + `","status":"finished"},"error":null}`))
			case "task_error":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{
					"data":{"id":"` + taskID + `","status":"error","vnc_password":"` + testVNCPass + `"},
					"error":{"code":35001,"description":"Critical error with ` + testKey + ` and ` + testVNCPass + `"}
				}`))
			case "task_not_found":
				_, _ = w.Write([]byte(`{
					"data":{"id":"` + taskID + `","status":"error"},
					"error":{"code":35003,"message":"Task '` + taskID + `' does not exist"}
				}`))
			case "forever_started":
				_, _ = w.Write([]byte(`{"data":{"id":"` + taskID + `","status":"started"},"error":null}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"auth_login": testLogin,
		"auth_key":   testKey,
	}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(80*time.Millisecond))
	require.NoError(t, err)

	rebooter, ok := prov.(ServerRebooter)
	require.True(t, ok)

	// 1. Success after polling started -> finished.
	res, err := rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "box-4869"})
	require.NoError(t, err)
	assert.True(t, res.Rebooted)
	assert.Equal(t, "box-4869", res.ServerID)
	assert.Equal(t, taskID, res.ActionID)
	assert.Equal(t, "finished", res.Status)
	assert.Equal(t, int32(2), statusPolls.Load())

	// 2. Missing server_id rejected fail-closed.
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{})
	require.ErrorIs(t, err, ErrInvalidConfig)

	// 3. Unknown box returns ErrNotFound.
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "box-missing"})
	require.ErrorIs(t, err, ErrNotFound)

	// 4. Async task error scrubs both auth_key and vnc_password.
	mode.Store("task_error")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "box-4869"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "35001")
	assert.NotContains(t, err.Error(), testKey)
	assert.NotContains(t, err.Error(), testVNCPass)

	// 5. Async task 35003 (HTTP 200 with error.message) maps to ErrNotFound.
	mode.Store("task_not_found")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "box-4869"})
	require.ErrorIs(t, err, ErrNotFound)

	// 6. Timeout bounds polling when task stays started.
	mode.Store("forever_started")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "box-4869"})
	require.ErrorIs(t, err, context.DeadlineExceeded)

	// 7. Caller context cancellation stops polling promptly.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = rebooter.RebootServer(cancelCtx, RebootServerRequest{ServerID: "box-4869"})
	require.ErrorIs(t, err, context.Canceled)
}

func TestSprintboxProvider_TestConnectionAndSecretScrubbing(t *testing.T) {
	t.Parallel()

	const (
		goodLogin = "a123456"
		goodKey   = "sb-valid-secret-key"
		badKey    = "sb-bad-secret-key"
		leakedVNC = "vnc-super-secret-99"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/boxes/list", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("AUTH-LOGIN") != goodLogin || r.Header.Get("AUTH-KEY") != goodKey {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{
				"data": {"vnc_password": "` + leakedVNC + `"},
				"error": {"code": 40003, "description": "Access denies for key ` + badKey + ` vnc ` + leakedVNC + `"}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"data": {
				"box-4869": {
					"name": "box-4869",
					"description": "edge-1",
					"state_description": "running",
					"ipv4": ["198.51.100.10"],
					"ipv6": [],
					"vnc_password": "` + leakedVNC + `"
				}
			},
			"error": null
		}`))
	}))
	defer srv.Close()

	goodProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"auth_login": goodLogin,
		"auth_key":   goodKey,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	goodTester, ok := goodProv.(ConnectionTester)
	require.True(t, ok)
	res, err := goodTester.TestConnection(context.Background())
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.Equal(t, "Sprintbox API reachable", res.Detail)
	assert.Equal(t, "1 server", res.AccountHint)
	assert.NotContains(t, res.Detail, leakedVNC)
	assert.NotContains(t, res.AccountHint, leakedVNC)

	badProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"auth_login": goodLogin,
		"auth_key":   badKey,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	badTester, ok := badProv.(ConnectionTester)
	require.True(t, ok)
	failRes, err := badTester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, failRes.OK)
	assert.Contains(t, failRes.Detail, "40003")
	assert.NotContains(t, failRes.Detail, badKey)
	assert.NotContains(t, failRes.Detail, leakedVNC)
	assert.NotContains(t, err.Error(), badKey)
	assert.NotContains(t, err.Error(), leakedVNC)
}

func TestSprintboxProvider_ConfigValidation(t *testing.T) {
	t.Parallel()

	invalidConfigs := []struct {
		name       string
		cfg        map[string]string
		wantSubstr string
	}{
		{"empty", map[string]string{}, "auth_login is required"},
		{"missing_key", map[string]string{"auth_login": "a123456"}, "auth_key is required"},
		{"missing_login", map[string]string{"auth_key": "sb-key"}, "auth_login is required"},
		{"login_whitespace", map[string]string{"auth_login": "a123 456", "auth_key": "sb-key"}, "auth_login"},
		{"login_crlf", map[string]string{"auth_login": "a123\r\nX-Inject: 1", "auth_key": "sb-key"}, "auth_login"},
		{"key_crlf", map[string]string{"auth_login": "a123456", "auth_key": "sb-key\nfoo"}, "auth_key"},
		{"legacy_api_token", map[string]string{"api_token": "legacy-secret-tok"}, "auth_login and auth_key"},
		{"bad_server_id", map[string]string{"auth_login": "a123456", "auth_key": "sb-key", "server_id": "../escape"}, "server_id"},
		{"http_base_url", map[string]string{"auth_login": "a123456", "auth_key": "sb-key", "base_url": "http://api.from.sh/sprintbox"}, "https"},
		{"loopback_base_url", map[string]string{"auth_login": "a123456", "auth_key": "sb-key", "base_url": "https://127.0.0.1/sprintbox"}, "forbidden"},
		{"metadata_base_url", map[string]string{"auth_login": "a123456", "auth_key": "sb-key", "base_url": "https://169.254.169.254/latest"}, "forbidden"},
		{"internal_base_url", map[string]string{"auth_login": "a123456", "auth_key": "sb-key", "base_url": "https://admin.internal/sprintbox"}, "forbidden"},
		{"unknown_key", map[string]string{"auth_login": "a123456", "auth_key": "sb-key", "unknown_field": "x"}, "unknown config key"},
	}

	for _, tc := range invalidConfigs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewProvider(ProviderKindSprintbox, tc.cfg)
			require.ErrorIs(t, err, ErrInvalidConfig)
			assert.Contains(t, strings.ToLower(err.Error()), strings.ToLower(tc.wantSubstr))
			if tok := tc.cfg["api_token"]; tok != "" {
				assert.NotContains(t, err.Error(), tok)
			}
		})
	}

	// Valid email-like login and custom HTTPS base_url pass validation.
	prov, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"auth_login": "ops+sb@example.com",
		"auth_key":   "test-sb-key-00000",
		"base_url":   "https://proxy.example.com/sprintbox",
		"server_id":  "box-4869",
	})
	require.NoError(t, err)
	assert.Equal(t, ProviderKindSprintbox, prov.Kind())
}

func TestSprintboxProvider_IPv6CIDRPreservesHostAddress(t *testing.T) {
	t.Parallel()

	const (
		testLogin = "a123456"
		testKey   = "sb-secret-ipv6-cidr"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, testLogin, r.Header.Get("AUTH-LOGIN"))
		assert.Equal(t, testKey, r.Header.Get("AUTH-KEY"))
		assert.NoError(t, r.ParseForm())
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/boxes/list":
			_, _ = w.Write([]byte(`{
				"data": {
					"box-100": {
						"name": "box-100",
						"description": "edge-v6-prefix-host",
						"state_description": "running",
						"ipv4": ["198.51.100.10/24"],
						"ipv6": ["fd00:db8::/64", "::/64", "2001:db8:a:1ffd::/64"]
					},
					"box-200": {
						"name": "box-200",
						"description": "edge-v6-explicit-64",
						"state_description": "running",
						"ipv4": ["198.51.100.20"],
						"ipv6": ["2001:db8::4:30/64"]
					},
					"box-300": {
						"name": "box-300",
						"description": "edge-v6-zero-last-byte-host",
						"state_description": "running",
						"ipv4": ["198.51.100.30"],
						"ipv6": ["2001:db8:a:1ffd::100/64"]
					},
					"box-400": {
						"name": "box-400",
						"description": "edge-v6-128",
						"state_description": "running",
						"ipv4": ["198.51.100.40"],
						"ipv6": ["2001:db8::4:30/128"]
					}
				},
				"error": null
			}`))
		case "/box/show":
			switch r.FormValue("box_name") {
			case "box-100":
				_, _ = w.Write([]byte(`{
					"data": {
						"name": "box-100",
						"description": "edge-v6-prefix-host",
						"state_description": "running",
						"ipv4": ["198.51.100.10/24"],
						"ipv6": ["2001:db8:a:1ffd::/64"]
					},
					"error": null
				}`))
			case "box-200":
				_, _ = w.Write([]byte(`{
					"data": {
						"name": "box-200",
						"description": "edge-v6-explicit-64",
						"state_description": "running",
						"ipv4": ["198.51.100.20"],
						"ipv6": ["2001:db8::4:30/64"]
					},
					"error": null
				}`))
			case "box-400":
				_, _ = w.Write([]byte(`{
					"data": {
						"name": "box-400",
						"description": "edge-v6-128",
						"state_description": "running",
						"ipv4": ["198.51.100.40"],
						"ipv6": ["2001:db8::4:30/128"]
					},
					"error": null
				}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"auth_login": testLogin,
		"auth_key":   testKey,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	disc, ok := prov.(ServerDiscoverer)
	require.True(t, ok)

	servers, err := disc.ListServers(context.Background())
	require.NoError(t, err)
	require.Len(t, servers, 4)

	assert.Equal(t, "box-100", servers[0].ID)
	assert.Equal(t, "198.51.100.10", servers[0].PublicIPv4)
	assert.Equal(t, "2001:db8:a:1ffd::", servers[0].PublicIPv6)

	assert.Equal(t, "box-200", servers[1].ID)
	assert.Equal(t, "2001:db8::4:30", servers[1].PublicIPv6)

	assert.Equal(t, "box-300", servers[2].ID)
	assert.Equal(t, "2001:db8:a:1ffd::100", servers[2].PublicIPv6)

	assert.Equal(t, "box-400", servers[3].ID)
	assert.Equal(t, "2001:db8::4:30", servers[3].PublicIPv6)

	for _, tc := range []struct {
		boxID    string
		wantIPv4 string
		wantIPv6 string
	}{
		{"box-100", "198.51.100.10", "2001:db8:a:1ffd::"},
		{"box-200", "198.51.100.20", "2001:db8::4:30"},
		{"box-400", "198.51.100.40", "2001:db8::4:30"},
	} {
		one, err := disc.GetServer(context.Background(), tc.boxID)
		require.NoError(t, err)
		assert.Equal(t, tc.wantIPv4, one.PublicIPv4)
		assert.Equal(t, tc.wantIPv6, one.PublicIPv6)
	}
}
