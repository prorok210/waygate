package ipmgmt

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebdockProvider_DiscoverAndGetServer(t *testing.T) {
	t.Parallel()

	const testToken = "wd-secret-bearer-token-01"

	var (
		listCalls atomic.Int32
		getCalls  atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"id":0,"message":"Invalid token","logId":"00000000-0000-0000-0000-000000000001"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/servers" && r.URL.Query().Get("status") == "all":
			listCalls.Add(1)
			_, _ = w.Write([]byte(`[
				{
					"slug": "wd-dk-02",
					"name": "",
					"location": "dk",
					"profile": "",
					"profileData": {"slug": "webdock-g1-nano", "name": "Webdock Nano"},
					"ipv4": "203.0.113.42",
					"ipv6": null,
					"status": "Stopped",
					"virtualization": "kvm"
				},
				{
					"slug": "wd-dk-01",
					"name": "edge-dk-01",
					"location": "dk",
					"profile": "vps-epyc-pro-2025",
					"ipv4": "198.51.100.25",
					"ipv6": "2001:db8::25",
					"status": "running",
					"virtualization": "container"
				}
			]`))
		case r.URL.Path == "/servers/wd-dk-01":
			getCalls.Add(1)
			_, _ = w.Write([]byte(`{
				"slug": "wd-dk-01",
				"name": "edge-dk-01",
				"location": "dk",
				"profile": "vps-epyc-pro-2025",
				"ipv4": "198.51.100.25",
				"ipv6": "2001:db8::25",
				"status": "running"
			}`))
		case r.URL.Path == "/servers/wd-missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"id":0,"message":"Server not found","logId":"00000000-0000-0000-0000-000000000002"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	assert.Equal(t, ProviderKindWebdock, prov.Kind())
	caps := prov.Capabilities()
	assert.True(t, caps.CanDiscoverServers)
	assert.True(t, caps.CanRebootServer)
	assert.True(t, caps.RequiresManualIP)
	assert.False(t, caps.CanAllocateIP)
	assert.False(t, caps.CanRotateIP)
	assert.False(t, caps.CanManageDNS)
	assert.Empty(t, caps.RotationFlow)

	_, isIPProvider := prov.(IPProvider)
	assert.False(t, isIPProvider, "webdock must not implement IPProvider")
	_, isPrimaryRotator := prov.(PrimaryIPRotator)
	assert.False(t, isPrimaryRotator, "webdock must not implement PrimaryIPRotator")

	wdProv, ok := prov.(*WebdockProvider)
	require.True(t, ok)
	assert.NotContains(t, wdProv.String(), testToken)
	wdProv.CloseIdleConnections()

	disc, ok := prov.(ServerDiscoverer)
	require.True(t, ok)

	servers, err := disc.ListServers(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int32(1), listCalls.Load())
	require.Len(t, servers, 2)

	// Deterministically sorted by server slug.
	assert.Equal(t, CloudServer{
		ID:         "wd-dk-01",
		Name:       "edge-dk-01",
		Status:     "running",
		Location:   "dk",
		ServerType: "vps-epyc-pro-2025",
		PublicIPv4: "198.51.100.25",
		PublicIPv6: "2001:db8::25",
	}, servers[0])
	assert.Equal(t, CloudServer{
		ID:         "wd-dk-02",
		Name:       "wd-dk-02",
		Status:     "stopped",
		Location:   "dk",
		ServerType: "Webdock Nano",
		PublicIPv4: "203.0.113.42",
	}, servers[1])

	serialized, err := json.Marshal(servers)
	require.NoError(t, err)
	assert.NotContains(t, string(serialized), testToken)

	one, err := disc.GetServer(context.Background(), "wd-dk-01")
	require.NoError(t, err)
	assert.Equal(t, int32(1), getCalls.Load())
	assert.Equal(t, "wd-dk-01", one.ID)
	assert.Equal(t, "edge-dk-01", one.Name)
	assert.Equal(t, "dk", one.Location)
	assert.Equal(t, "running", one.Status)
	assert.Equal(t, "198.51.100.25", one.PublicIPv4)
	assert.Equal(t, "2001:db8::25", one.PublicIPv6)

	_, err = disc.GetServer(context.Background(), "wd-missing")
	require.ErrorIs(t, err, ErrNotFound)

	_, err = disc.GetServer(context.Background(), "../escape")
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestWebdockProvider_ListServersEmptyCapAndInvalidIP(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty_array", `[]`},
		{"null_body", `null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			prov, err := NewProvider(ProviderKindWebdock, map[string]string{
				"api_token": "wd-empty-token",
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

	t.Run("rejects_private_ip_fail_closed", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"slug":"wd-priv","name":"priv","status":"running","ipv4":"10.250.0.1"}]`))
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindWebdock, map[string]string{
			"api_token": "wd-priv-token",
		}, WithBaseURL(srv.URL))
		require.NoError(t, err)

		disc, ok := prov.(ServerDiscoverer)
		require.True(t, ok)
		_, err = disc.ListServers(context.Background())
		require.ErrorIs(t, err, ErrInvalidIP)
	})

	t.Run("caps_discovery_at_200_servers", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			items := make([]webdockServer, 0, 210)
			for i := range 210 {
				items = append(items, webdockServer{
					Slug:   fmt.Sprintf("wd-%03d", i),
					Name:   fmt.Sprintf("srv-%03d", i),
					Status: "running",
					IPv4:   "198.51.100.10",
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(items)
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindWebdock, map[string]string{
			"api_token": "wd-cap-token",
		}, WithBaseURL(srv.URL))
		require.NoError(t, err)

		disc, ok := prov.(ServerDiscoverer)
		require.True(t, ok)
		servers, err := disc.ListServers(context.Background())
		require.NoError(t, err)
		require.Len(t, servers, maxWebdockDiscoveryServers)
		assert.Equal(t, "wd-000", servers[0].ID)
		assert.Equal(t, "wd-199", servers[199].ID)
	})
}

func TestWebdockProvider_RebootServerAndPolling(t *testing.T) {
	t.Parallel()

	const (
		testToken  = "wd-reboot-secret-token"
		callbackID = "cb-reboot-01"
	)

	var eventPolls atomic.Int32
	var mode atomic.Value
	mode.Store("ok")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer "+testToken, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/servers/wd-dk-01/actions/reboot":
			assert.Equal(t, http.MethodPost, r.Method)
			curMode, _ := mode.Load().(string)
			switch curMode {
			case "missing_callback":
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{}`))
			case "bad_callback":
				w.Header().Set("X-Callback-ID", strings.Repeat("x", maxWebdockCallbackIDLen+5))
				w.WriteHeader(http.StatusAccepted)
			default:
				w.Header().Set("X-Callback-ID", callbackID)
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"slug":"wd-dk-01","status":"rebooting"}`))
			}
		case "/servers/wd-missing/actions/reboot":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"id":0,"message":"Server not found"}`))
		case "/events":
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, callbackID, r.URL.Query().Get("callbackId"))
			n := eventPolls.Add(1)
			curMode, _ := mode.Load().(string)
			switch curMode {
			case "ok":
				switch n {
				case 1:
					_, _ = w.Write([]byte(`[]`))
				case 2:
					_, _ = w.Write([]byte(`[
						{"id":1,"callbackId":"` + callbackID + `","status":"finished","message":"phase 1"},
						{"id":2,"callbackId":"` + callbackID + `","status":"working","message":"rebooting"}
					]`))
				default:
					_, _ = w.Write([]byte(`[
						{"id":1,"callbackId":"` + callbackID + `","status":"finished","message":"phase 1"},
						{"id":2,"callbackId":"` + callbackID + `","status":"finished","message":"rebooted"}
					]`))
				}
			case "event_error":
				_, _ = w.Write([]byte(`[
					{"id":1,"callbackId":"` + callbackID + `","status":"error","message":"Hypervisor failed with ` + testToken + `"}
				]`))
			case "unexpected_status":
				_, _ = w.Write([]byte(`[
					{"id":1,"callbackId":"` + callbackID + `","status":"canceled","message":"aborted"}
				]`))
			case "forever_working":
				_, _ = w.Write([]byte(`[
					{"id":1,"callbackId":"` + callbackID + `","status":"waiting","message":"queued"}
				]`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(80*time.Millisecond))
	require.NoError(t, err)

	rebooter, ok := prov.(ServerRebooter)
	require.True(t, ok)

	res, err := rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "wd-dk-01"})
	require.NoError(t, err)
	assert.True(t, res.Rebooted)
	assert.Equal(t, "wd-dk-01", res.ServerID)
	assert.Equal(t, callbackID, res.ActionID)
	assert.Equal(t, "finished", res.Status)
	assert.GreaterOrEqual(t, eventPolls.Load(), int32(3))

	// Error event scrubs bearer token.
	mode.Store("event_error")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "wd-dk-01"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Hypervisor failed")
	assert.NotContains(t, err.Error(), testToken)
	assert.Contains(t, err.Error(), "[REDACTED]")

	// Unexpected status fails closed.
	mode.Store("unexpected_status")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "wd-dk-01"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status")

	// Missing X-Callback-ID header fails closed.
	mode.Store("missing_callback")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "wd-dk-01"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing X-Callback-ID")

	// Oversized X-Callback-ID fails closed.
	mode.Store("bad_callback")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "wd-dk-01"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid X-Callback-ID")

	// Action timeout returns DeadlineExceeded.
	mode.Store("forever_working")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "wd-dk-01"})
	require.ErrorIs(t, err, context.DeadlineExceeded)

	// Missing server returns ErrNotFound.
	mode.Store("ok")
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "wd-missing"})
	require.ErrorIs(t, err, ErrNotFound)

	// Missing server_id returns ErrInvalidConfig.
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{})
	require.ErrorIs(t, err, ErrInvalidConfig)

	// Provider-level default server_id works when request leaves ServerID empty.
	provWithDefault, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": testToken,
		"server_id": "wd-dk-01",
	}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(80*time.Millisecond))
	require.NoError(t, err)
	eventPolls.Store(0)
	rebooterDefault, ok := provWithDefault.(ServerRebooter)
	require.True(t, ok)
	resDefault, err := rebooterDefault.RebootServer(context.Background(), RebootServerRequest{})
	require.NoError(t, err)
	assert.True(t, resDefault.Rebooted)
	assert.Equal(t, "wd-dk-01", resDefault.ServerID)
}

func TestWebdockProvider_TestConnectionAndSecurity(t *testing.T) {
	t.Parallel()

	const (
		goodToken = "wd-conn-good-token"
		badToken  = "wd-conn-bad-secret-token"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer " + goodToken:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"slug":"wd-1","name":"edge-1","status":"running","ipv4":"198.51.100.1"}]`))
		case "Bearer " + badToken:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"id":0,"message":"Unauthorized token ` + badToken + `"}`))
		case "Bearer redirect-token":
			http.Redirect(w, r, "https://example.com/evil", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"not":"an-array"}`))
		}
	}))
	defer srv.Close()

	goodProv, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": goodToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	goodTester, ok := goodProv.(ConnectionTester)
	require.True(t, ok)
	res, err := goodTester.TestConnection(context.Background())
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.Equal(t, "Webdock API reachable", res.Detail)
	assert.Equal(t, "1 server", res.AccountHint)

	badProv, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": badToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	badTester, ok := badProv.(ConnectionTester)
	require.True(t, ok)
	badRes, err := badTester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, badRes.OK)
	assert.NotContains(t, err.Error(), badToken)
	assert.NotContains(t, badRes.Detail, badToken)
	assert.Contains(t, badRes.Detail, "[REDACTED]")

	// Redirects must be refused fail-closed.
	redirProv, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": "redirect-token",
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	redirTester, ok := redirProv.(ConnectionTester)
	require.True(t, ok)
	redirRes, err := redirTester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, redirRes.OK)
	assert.Contains(t, err.Error(), "redirect")

	// Non-array JSON fails closed.
	badJSONProv, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": "bad-json-token",
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)
	badJSONTester, ok := badJSONProv.(ConnectionTester)
	require.True(t, ok)
	badJSONRes, err := badJSONTester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, badJSONRes.OK)
}

func TestWebdockProvider_ValidateConfig(t *testing.T) {
	t.Parallel()

	invalidCases := []struct {
		name string
		cfg  map[string]string
	}{
		{"missing_token", map[string]string{}},
		{"blank_token", map[string]string{"api_token": "   "}},
		{"token_with_space", map[string]string{"api_token": "bad token"}},
		{"token_with_newline", map[string]string{"api_token": "bad\ntoken"}},
		{"unknown_key", map[string]string{"api_token": "tok", "unknown": "val"}},
		{"http_base_url", map[string]string{"api_token": "tok", "base_url": "http://api.webdock.io/v1"}},
		{"loopback_base_url", map[string]string{"api_token": "tok", "base_url": "https://127.0.0.1/v1"}},
		{"bad_server_id", map[string]string{"api_token": "tok", "server_id": "../escape"}},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewProvider(ProviderKindWebdock, tc.cfg)
			require.ErrorIs(t, err, ErrInvalidConfig)
		})
	}

	validProv, err := NewProvider(ProviderKindWebdock, map[string]string{
		"api_token": "valid-token",
		"base_url":  "https://api.webdock.io/v1",
		"server_id": "my-webdock_vps.01:a",
	})
	require.NoError(t, err)
	assert.Equal(t, ProviderKindWebdock, validProv.Kind())

	for _, badSlug := range []string{".leading", "trailing.", "mid..dots", "a/b", "a?b=1", "a#frag", "has space"} {
		_, err := NewProvider(ProviderKindWebdock, map[string]string{
			"api_token": "valid-token",
			"server_id": badSlug,
		})
		require.ErrorIs(t, err, ErrInvalidConfig, "slug %q must be rejected", badSlug)
	}
}

func TestWebdockProvider_EdgeCasesSlugsPlaceholdersAndPagination(t *testing.T) {
	t.Parallel()

	const (
		testToken  = "wd-edge-secret-token-77"
		callbackID = "cb-paginated-01"
	)

	t.Run("normalizes_ip_placeholders_accepts_dotted_colon_slugs_and_rejects_bad_slugs_in_list", func(t *testing.T) {
		t.Parallel()
		var mode atomic.Value
		mode.Store("valid")

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			curMode, _ := mode.Load().(string)
			switch {
			case r.URL.Path == "/servers" && curMode == "valid":
				_, _ = w.Write([]byte(`[
					{"slug":"vps.eu:01","name":"eu-dot","status":"active","location":"dk","ipv4":"198.51.100.30","ipv6":"None"},
					{"slug":"vps.eu:02","name":"eu-cidr","status":"provisioning","location":"dk","ipv4":"203.0.113.31","ipv6":"2001:db8::/64"},
					{"slug":"vps.eu:03","name":"eu-na","status":"archived","location":"dk","ipv4":"-","ipv6":"N/A"}
				]`))
			case r.URL.Path == "/servers" && curMode == "bad_slug":
				_, _ = w.Write([]byte(`[{"slug":"../evil","name":"evil","status":"running","ipv4":"198.51.100.30"}]`))
			case r.URL.Path == "/servers" && curMode == "bad_ip":
				_, _ = w.Write([]byte(`[{"slug":"vps-bad-ip","name":"bad-ip","status":"running","ipv4":"not-an-ip"}]`))
			case r.URL.Path == "/servers/vps.eu:01":
				_, _ = w.Write([]byte(`{"slug":"vps.eu:01","name":"eu-dot","status":"running","location":"dk","ipv4":"198.51.100.30","ipv6":"null"}`))
			default:
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"Upstream failure with ` + testToken + ` ` + strings.Repeat("z", 400) + `"}`))
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindWebdock, map[string]string{"api_token": testToken}, WithBaseURL(srv.URL))
		require.NoError(t, err)
		disc, ok := prov.(ServerDiscoverer)
		require.True(t, ok)

		servers, err := disc.ListServers(context.Background())
		require.NoError(t, err)
		require.Len(t, servers, 3)
		assert.Equal(t, "vps.eu:01", servers[0].ID)
		assert.Equal(t, "198.51.100.30", servers[0].PublicIPv4)
		assert.Empty(t, servers[0].PublicIPv6)
		assert.Equal(t, "2001:db8::1", servers[1].PublicIPv6)
		assert.Empty(t, servers[2].PublicIPv4)
		assert.Empty(t, servers[2].PublicIPv6)

		one, err := disc.GetServer(context.Background(), "vps.eu:01")
		require.NoError(t, err)
		assert.Equal(t, "vps.eu:01", one.ID)
		assert.Empty(t, one.PublicIPv6)

		// Error field fallback + length truncation + secret scrubbing.
		_, err = disc.GetServer(context.Background(), "vps.error")
		require.Error(t, err)
		assert.NotContains(t, err.Error(), testToken)
		assert.Contains(t, err.Error(), "[REDACTED]")
		assert.Less(t, len(err.Error()), 350)

		// Malicious slug in ListServers fails closed.
		mode.Store("bad_slug")
		_, err = disc.ListServers(context.Background())
		require.ErrorIs(t, err, ErrInvalidConfig)

		// Malformed non-placeholder IP still fails closed.
		mode.Store("bad_ip")
		_, err = disc.ListServers(context.Background())
		require.ErrorIs(t, err, ErrInvalidIP)
	})

	t.Run("filters_mismatched_callbacks_handles_string_event_ids_and_paginates_events", func(t *testing.T) {
		t.Parallel()
		var pollRound atomic.Int32

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/servers/vps.eu:01/actions/reboot":
				w.Header().Set("X-Callback-ID", callbackID)
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"slug":"vps.eu:01","status":"rebooting"}`))
			case "/events":
				page := r.URL.Query().Get("page")
				if page == "1" {
					round := pollRound.Add(1)
					if round == 1 {
						// Unrelated callbackId finished/error events must be ignored.
						_, _ = w.Write([]byte(`[
							{"id":"evt-other-1","callbackId":"cb-unrelated","status":"finished","message":"old"},
							{"id":"evt-other-2","callbackId":"cb-unrelated","status":"error","message":"unrelated failure"}
						]`))
						return
					}
					// Full page of 50 finished events so poller must advance to page 2.
					items := make([]map[string]any, 0, webdockEventsPerPage)
					for i := range webdockEventsPerPage {
						items = append(items, map[string]any{
							"id":         fmt.Sprintf("evt-%d", i),
							"callbackId": callbackID,
							"status":     "finished",
						})
					}
					_ = json.NewEncoder(w).Encode(items)
					return
				}
				// Page 2: still working on round 2, finished on round >= 3.
				status := "working"
				if pollRound.Load() >= 3 {
					status = "finished"
				}
				_, _ = w.Write([]byte(`[{"id":"evt-51","callbackId":"` + callbackID + `","status":"` + status + `"}]`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindWebdock, map[string]string{
			"api_token": testToken,
		}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(200*time.Millisecond))
		require.NoError(t, err)

		rebooter, ok := prov.(ServerRebooter)
		require.True(t, ok)
		res, err := rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "vps.eu:01"})
		require.NoError(t, err)
		assert.True(t, res.Rebooted)
		assert.Equal(t, "vps.eu:01", res.ServerID)
		assert.GreaterOrEqual(t, pollRound.Load(), int32(3))
	})

	t.Run("fails_closed_when_event_pagination_exceeds_page_cap", func(t *testing.T) {
		t.Parallel()
		var pagesFetched atomic.Int32

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/servers/vps.eu:01/actions/reboot":
				w.Header().Set("X-Callback-ID", callbackID)
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"slug":"vps.eu:01","status":"rebooting"}`))
			case "/events":
				pagesFetched.Add(1)
				items := make([]map[string]any, 0, webdockEventsPerPage)
				for i := range webdockEventsPerPage {
					items = append(items, map[string]any{
						"id":         fmt.Sprintf("evt-%d", i),
						"callbackId": callbackID,
						"status":     "finished",
					})
				}
				_ = json.NewEncoder(w).Encode(items)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindWebdock, map[string]string{
			"api_token": testToken,
		}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(200*time.Millisecond))
		require.NoError(t, err)

		rebooter, ok := prov.(ServerRebooter)
		require.True(t, ok)
		_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "vps.eu:01"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exceeded")
		assert.Equal(t, int32(maxWebdockEventPages), pagesFetched.Load())
	})

	t.Run("honors_x_total_count_when_server_clamps_per_page_and_on_exact_page_cap", func(t *testing.T) {
		t.Parallel()
		var mode atomic.Value
		mode.Store("clamped_working_then_done")
		var pollRound atomic.Int32

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/servers/vps.eu:01/actions/reboot":
				w.Header().Set("X-Callback-ID", "123456")
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"slug":"vps.eu:01","status":"rebooting"}`))
			case "/events":
				page := r.URL.Query().Get("page")
				curMode, _ := mode.Load().(string)
				switch curMode {
				case "clamped_working_then_done":
					w.Header().Set("X-Total-Count", "3")
					if page == "1" {
						pollRound.Add(1)
						// Server clamped per_page=50 to 2 items; both page-1 events are finished.
						_, _ = w.Write([]byte(`[
							{"id":1,"callbackId":123456,"status":"finished"},
							{"id":2,"callbackId":999999,"status":"error","message":"unrelated numeric callback"}
						]`))
						return
					}
					status := "working"
					if pollRound.Load() >= 2 {
						status = "finished"
					}
					_, _ = w.Write([]byte(`[{"id":3,"callbackId":123456,"status":"` + status + `"}]`))
				case "clamped_page2_error":
					w.Header().Set("X-Total-Count", "3")
					if page == "1" {
						_, _ = w.Write([]byte(`[
							{"id":1,"callbackId":123456,"status":"finished"},
							{"id":2,"callbackId":123456,"status":"finished"}
						]`))
						return
					}
					_, _ = w.Write([]byte(`[{"id":3,"callbackId":123456,"status":"error","message":"disk busy"}]`))
				case "exact_page_cap":
					w.Header().Set("X-Total-Count", fmt.Sprintf("%d", maxWebdockEventPages*webdockEventsPerPage))
					items := make([]map[string]any, 0, webdockEventsPerPage)
					for i := range webdockEventsPerPage {
						items = append(items, map[string]any{
							"id":         i + 1,
							"callbackId": 123456,
							"status":     "finished",
						})
					}
					_ = json.NewEncoder(w).Encode(items)
				case "incomplete_stream":
					w.Header().Set("X-Total-Count", "10")
					if page == "1" {
						_, _ = w.Write([]byte(`[{"id":1,"callbackId":123456,"status":"finished"}]`))
						return
					}
					_, _ = w.Write([]byte(`[]`))
				}
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindWebdock, map[string]string{
			"api_token": testToken,
		}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(200*time.Millisecond))
		require.NoError(t, err)
		rebooter, ok := prov.(ServerRebooter)
		require.True(t, ok)

		// Clamped per_page=2 with X-Total-Count=3 must fetch page 2 and wait until round 2 (also verifies numeric callbackId).
		res, err := rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "vps.eu:01"})
		require.NoError(t, err)
		assert.True(t, res.Rebooted)
		assert.Equal(t, "123456", res.ActionID)
		assert.GreaterOrEqual(t, pollRound.Load(), int32(2))

		// Clamped per_page=2 with error on page 2 must fail instead of returning false-positive success from page 1.
		mode.Store("clamped_page2_error")
		_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "vps.eu:01"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "disk busy")

		// Exact 5*50 events with matching X-Total-Count=250 must succeed without false truncation error.
		mode.Store("exact_page_cap")
		resExact, err := rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "vps.eu:01"})
		require.NoError(t, err)
		assert.True(t, resExact.Rebooted)

		// Empty subsequent page while X-Total-Count reports missing events must fail closed.
		mode.Store("incomplete_stream")
		_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "vps.eu:01"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "incomplete event stream")
	})

	t.Run("tolerates_php_empty_array_profileData_and_numeric_logId_errors", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/servers":
				_, _ = w.Write([]byte(`[
					{"slug":"wd-php-arr","name":"php-edge","status":"running","location":"dk","profile":"custom-plan","profileData":[],"ipv4":"198.51.100.44","ipv6":null},
					{"slug":"wd-php-empty","name":"php-empty","status":"archived","location":"dk","profile":"","profileData":[],"ipv4":null,"ipv6":null}
				]`))
			default:
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"id":403,"message":"Missing write:servers permission","logId":987654}`))
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindWebdock, map[string]string{
			"api_token": testToken,
		}, WithBaseURL(srv.URL))
		require.NoError(t, err)

		disc, ok := prov.(ServerDiscoverer)
		require.True(t, ok)
		servers, err := disc.ListServers(context.Background())
		require.NoError(t, err)
		require.Len(t, servers, 2)
		assert.Equal(t, "wd-php-arr", servers[0].ID)
		assert.Equal(t, "custom-plan", servers[0].ServerType)
		assert.Equal(t, "wd-php-empty", servers[1].ID)
		assert.Empty(t, servers[1].ServerType)

		_, err = disc.GetServer(context.Background(), "wd-denied")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Missing write:servers permission")
	})
}
