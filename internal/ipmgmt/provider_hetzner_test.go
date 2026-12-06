package ipmgmt

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			var body struct {
				AssigneeType string `json:"assignee_type"`
				AssigneeID   int64  `json:"assignee_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			assert.Equal(t, "server", body.AssigneeType)
			assert.Equal(t, int64(5001), body.AssigneeID)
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
	require.NoError(t, err)
	assert.Equal(t, ProviderKindHetzner, prov.Kind())
	assert.True(t, prov.Capabilities().CanAllocateIP)
	assert.False(t, prov.Capabilities().CanManageDNS)

	hzProv, ok := prov.(*HetznerProvider)
	require.True(t, ok)
	assert.NotContains(t, hzProv.String(), testToken)

	ipProv, ok := prov.(IPProvider)
	require.True(t, ok)
	allocV4, err := ipProv.AllocateIP(context.Background(), AllocateRequest{
		Family: FamilyIPv4,
		Name:   "waygate-relay-v4",
	})
	require.NoError(t, err)
	assert.Equal(t, "101", allocV4.ID)
	assert.Equal(t, "198.51.100.42", allocV4.IP)
	assert.True(t, allocV4.Assigned)
	assert.Equal(t, "5001", allocV4.ServerID)

	allocV6, err := ipProv.AllocateIP(context.Background(), AllocateRequest{
		Family: FamilyIPv6,
		Name:   "waygate-relay-v6",
	})
	require.NoError(t, err)
	assert.Equal(t, "102", allocV6.ID)
	assert.Equal(t, "2001:db8:1::1", allocV6.IP)
	assert.False(t, allocV6.Assigned)

	require.NoError(t, ipProv.AssignIP(context.Background(), AssignRequest{IPID: "102", ServerID: "5001"}))
	require.NoError(t, ipProv.ReleaseIP(context.Background(), "101"))

	mu.Lock()
	defer mu.Unlock()
	wantReqs := []string{
		"POST /primary_ips",
		"POST /primary_ips",
		"POST /primary_ips/102/actions/assign",
		"POST /primary_ips/101/actions/unassign",
		"DELETE /primary_ips/101",
	}
	assert.Equal(t, wantReqs, requests)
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
	require.NoError(t, err)
	ipProv, ok := prov.(IPProvider)
	require.True(t, ok)

	alloc, err := ipProv.AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4})
	require.NoError(t, err)
	assert.Equal(t, "202", alloc.ID)
	assert.Equal(t, "203.0.113.77", alloc.IP)
	assert.Equal(t, HetznerIPTypeFloating, alloc.IPType)
	require.NoError(t, ipProv.AssignIP(context.Background(), AssignRequest{IPID: "202", ServerID: "5002"}))
	require.NoError(t, ipProv.ReleaseIP(context.Background(), "202"))

	// Token leak protection test.
	err = ipProv.ReleaseIP(context.Background(), "999")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
	assert.Contains(t, err.Error(), "[REDACTED]")

	// Redirect refusal test.
	err = ipProv.AssignIP(context.Background(), AssignRequest{IPID: "777", ServerID: "5002"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "redirect")

	// Path injection rejected fail-closed.
	err = ipProv.ReleaseIP(context.Background(), "101/../other")
	require.ErrorIs(t, err, ErrInvalidConfig)

	// Reject provider response returning RFC 1918 IP.
	badIPSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"primary_ip":{"id":301,"ip":"10.250.0.5","type":"ipv4"}}`))
	}))
	defer badIPSrv.Close()
	badProv, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token":  testToken,
		"datacenter": "fsn1-dc14",
	}, WithBaseURL(badIPSrv.URL))
	require.NoError(t, err)
	badIPProv, ok := badProv.(IPProvider)
	require.True(t, ok)
	_, err = badIPProv.AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4})
	require.ErrorIs(t, err, ErrInvalidIP)

	// Oversized response rejected fail-closed.
	bigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(strings.Repeat("a", 5000)))
	}))
	defer bigSrv.Close()
	bigProv, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token":  testToken,
		"datacenter": "fsn1-dc14",
	}, WithBaseURL(bigSrv.URL), WithMaxResponseBytes(1024))
	require.NoError(t, err)
	bigIPProv, ok := bigProv.(IPProvider)
	require.True(t, ok)
	_, err = bigIPProv.AllocateIP(context.Background(), AllocateRequest{Family: FamilyIPv4})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "limit")

	// Config validation failures.
	for _, cfg := range []map[string]string{
		{},
		{"api_token": "bad\ntoken"},
		{"api_token": testToken, "ip_type": "invalid"},
		{"api_token": testToken, "server_id": "abc"},
		{"api_token": testToken, "base_url": "http://api.hetzner.cloud/v1"},
		{"api_token": testToken, "extra_key": "nope"},
	} {
		_, err := NewProvider(ProviderKindHetzner, cfg)
		require.Error(t, err, "expected invalid hetzner config %v to be rejected", cfg)
	}
}

func TestHetznerProvider_CapabilitiesDynamic(t *testing.T) {
	t.Parallel()

	pPrimary, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token": "tok-primary",
		"ip_type":   HetznerIPTypePrimary,
	})
	require.NoError(t, err)
	capsPrimary := pPrimary.Capabilities()
	assert.True(t, capsPrimary.CanAllocateIP)
	assert.True(t, capsPrimary.CanRotateIP)
	assert.True(t, capsPrimary.CanRebootServer)
	assert.Equal(t, HetznerPrimaryRotationFlow(), capsPrimary.RotationFlow)

	// Mutating returned RotationFlow must not affect subsequent Capabilities calls.
	capsPrimary.RotationFlow[0] = "mutated"
	assert.Equal(t, HetznerPrimaryRotationFlow(), pPrimary.Capabilities().RotationFlow)

	pFloating, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token": "tok-floating",
		"ip_type":   HetznerIPTypeFloating,
	})
	require.NoError(t, err)
	capsFloating := pFloating.Capabilities()
	assert.True(t, capsFloating.CanAllocateIP)
	assert.False(t, capsFloating.CanRotateIP)
	assert.True(t, capsFloating.CanRebootServer)
	assert.Empty(t, capsFloating.RotationFlow)
}

func TestHetznerProvider_RotatePrimaryIP_SuccessIPv4AndIPv6(t *testing.T) {
	t.Parallel()

	const testToken = "test-token-hetzner-rotate"

	t.Run("ipv4 auto-discovery with action polling and explicit assign", func(t *testing.T) {
		t.Parallel()

		var (
			mu       sync.Mutex
			requests []string
			polls    = make(map[string]int)
		)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			mu.Lock()
			requests = append(requests, r.Method+" "+r.URL.Path)
			mu.Unlock()

			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/servers/5001":
				_, _ = w.Write([]byte(`{"server":{"id":5001,"status":"running","public_net":{"ipv4":{"id":101,"ip":"198.51.100.10"},"ipv6":{"id":102,"ip":"2001:db8:1::/64"}}}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/poweroff":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":10,"status":"running"}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/101/actions/unassign":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":11,"status":"running"}}`))
			case r.Method == http.MethodDelete && r.URL.Path == "/primary_ips/101":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
				var body struct {
					Type       string `json:"type"`
					AssigneeID int64  `json:"assignee_id"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				assert.Equal(t, "ipv4", body.Type)
				assert.Equal(t, int64(5001), body.AssigneeID)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"primary_ip":{"id":201,"ip":"203.0.113.200","type":"ipv4","assignee_id":null},"action":{"id":12,"status":"running"}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/201/actions/assign":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":13,"status":"running"}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/poweron":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":14,"status":"running"}}`))
			case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/actions/"):
				id := strings.TrimPrefix(r.URL.Path, "/actions/")
				mu.Lock()
				polls[id]++
				count := polls[id]
				mu.Unlock()
				status := "running"
				if count >= 2 {
					status = "success"
				}
				_, _ = w.Write([]byte(`{"action":{"id":` + id + `,"status":"` + status + `"}}`))
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"ip_type":   HetznerIPTypePrimary,
			"server_id": "5001",
		}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(2*time.Second))
		require.NoError(t, err)

		rotator, ok := prov.(PrimaryIPRotator)
		require.True(t, ok)

		res, err := rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{
			Name: "waygate-rot-v4",
		})
		require.NoError(t, err)
		assert.Equal(t, FamilyIPv4, res.Family)
		assert.Equal(t, "5001", res.ServerID)
		assert.Equal(t, "101", res.OldIPID)
		assert.Equal(t, "198.51.100.10", res.OldIP)
		assert.Equal(t, "201", res.NewIPID)
		assert.Equal(t, "203.0.113.200", res.NewIP)
		assert.Empty(t, res.FailedStep)
		assert.Equal(t, []string{
			"poweroff",
			"unassign_primary_ip",
			"delete_primary_ip",
			"create_primary_ip",
			"assign_primary_ip",
			"poweron",
		}, res.StepsCompleted)

		mu.Lock()
		defer mu.Unlock()
		assert.Equal(t, []string{
			"GET /servers/5001",
			"POST /servers/5001/actions/poweroff",
			"GET /actions/10",
			"GET /actions/10",
			"POST /primary_ips/101/actions/unassign",
			"GET /actions/11",
			"GET /actions/11",
			"DELETE /primary_ips/101",
			"POST /primary_ips",
			"GET /actions/12",
			"GET /actions/12",
			"POST /primary_ips/201/actions/assign",
			"GET /actions/13",
			"GET /actions/13",
			"POST /servers/5001/actions/poweron",
			"GET /actions/14",
			"GET /actions/14",
		}, requests)
	})

	t.Run("ipv6 explicit primary_ip_id already_off already_unassigned and inline assign", func(t *testing.T) {
		t.Parallel()

		var assignCalled atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/poweroff":
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":{"code":"server_already_off","message":"already off"}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/102/actions/unassign":
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"error":{"code":"already_unassigned","message":"not assigned"}}`))
			case r.Method == http.MethodDelete && r.URL.Path == "/primary_ips/102":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"primary_ip":{"id":202,"ip":"2001:db8:2::/64","type":"ipv6","assignee_id":5001}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/202/actions/assign":
				assignCalled.Store(true)
				w.WriteHeader(http.StatusCreated)
			case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/poweron":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":20,"status":"success"}}`))
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"ip_type":   HetznerIPTypePrimary,
		}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond))
		require.NoError(t, err)
		rotator, ok := prov.(PrimaryIPRotator)
		require.True(t, ok)

		res, err := rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{
			Family:      FamilyIPv6,
			ServerID:    "5001",
			PrimaryIPID: "primary:102",
		})
		require.NoError(t, err)
		assert.False(t, assignCalled.Load(), "extra assign call must be skipped when create already assigned")
		assert.Equal(t, "102", res.OldIPID)
		assert.Equal(t, "202", res.NewIPID)
		assert.Equal(t, "2001:db8:2::1", res.NewIP)
		assert.Len(t, res.StepsCompleted, 6)
	})
}

func TestHetznerProvider_RotatePrimaryIP_FailuresAndGuards(t *testing.T) {
	t.Parallel()

	const testToken = "secret-hetzner-tok-999"

	t.Run("rejects floating ip mode and invalid inputs with zero HTTP calls", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		pFloat, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"ip_type":   HetznerIPTypeFloating,
			"server_id": "5001",
		}, WithBaseURL(srv.URL))
		require.NoError(t, err)
		rotFloat, ok := pFloat.(PrimaryIPRotator)
		require.True(t, ok)
		_, err = rotFloat.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{Family: FamilyIPv4})
		require.ErrorIs(t, err, ErrUnsupported)
		require.ErrorIs(t, err, ErrInvalidConfig)

		pPrimary, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"ip_type":   HetznerIPTypePrimary,
		}, WithBaseURL(srv.URL))
		require.NoError(t, err)
		rotPrim, ok := pPrimary.(PrimaryIPRotator)
		require.True(t, ok)

		_, err = rotPrim.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{Family: FamilyIPv4})
		require.ErrorIs(t, err, ErrInvalidConfig)

		_, err = rotPrim.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{Family: "ipv5", ServerID: "5001"})
		require.ErrorIs(t, err, ErrInvalidConfig)

		_, err = rotPrim.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{
			ServerID:    "5001",
			PrimaryIPID: "floating:101",
		})
		require.ErrorIs(t, err, ErrUnsupported)

		_, err = rotPrim.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{
			ServerID:    "5001",
			PrimaryIPID: "floating :101",
		})
		require.ErrorIs(t, err, ErrUnsupported)
		require.ErrorIs(t, err, ErrInvalidConfig)

		for _, badPrefixID := range []string{"bogus:101", ":101", "secondary:101"} {
			_, err = rotPrim.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{
				ServerID:    "5001",
				PrimaryIPID: badPrefixID,
			})
			require.ErrorIs(t, err, ErrInvalidConfig, "primary_ip_id %q should fail closed", badPrefixID)
		}
		assert.Equal(t, int32(0), calls.Load())
	})

	t.Run("missing primary IP on server returns ErrNotFound", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/servers/5001" {
				_, _ = w.Write([]byte(`{"server":{"id":5001,"status":"running","public_net":{"ipv4":null,"ipv6":null}}}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"server_id": "5001",
		}, WithBaseURL(srv.URL))
		require.NoError(t, err)
		rotator, ok := prov.(PrimaryIPRotator)
		require.True(t, ok)

		_, err = rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{Family: FamilyIPv4})
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("action error status scrubs token and records failed step", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/poweroff":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":10,"status":"success"}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/101/actions/unassign":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":11,"status":"running"}}`))
			case r.Method == http.MethodGet && r.URL.Path == "/actions/11":
				_, _ = w.Write([]byte(`{"action":{"id":11,"status":"error","error":{"code":"locked","message":"token ` + testToken + ` failed"}}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"server_id": "5001",
		}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond))
		require.NoError(t, err)
		rotator, ok := prov.(PrimaryIPRotator)
		require.True(t, ok)

		res, err := rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{PrimaryIPID: "101"})
		require.Error(t, err)
		assert.NotContains(t, err.Error(), testToken)
		assert.Contains(t, err.Error(), "[REDACTED]")
		assert.Equal(t, "unassign_primary_ip", res.FailedStep)
		assert.Equal(t, []string{"poweroff"}, res.StepsCompleted)
	})

	t.Run("delete failure and private IP from create fail closed", func(t *testing.T) {
		t.Parallel()

		var failDelete atomic.Bool
		failDelete.Store(true)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/poweroff":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":10,"status":"success"}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/101/actions/unassign":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":11,"status":"success"}}`))
			case r.Method == http.MethodDelete && r.URL.Path == "/primary_ips/101":
				if failDelete.Load() {
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte(`{"error":{"code":"server_error","message":"boom ` + testToken + `"}}`))
					return
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"primary_ip":{"id":201,"ip":"10.250.0.5","type":"ipv4"}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"server_id": "5001",
		}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond))
		require.NoError(t, err)
		rotator, ok := prov.(PrimaryIPRotator)
		require.True(t, ok)

		resDel, err := rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{PrimaryIPID: "101"})
		require.Error(t, err)
		assert.NotContains(t, err.Error(), testToken)
		assert.Equal(t, "delete_primary_ip", resDel.FailedStep)
		assert.Equal(t, []string{"poweroff", "unassign_primary_ip"}, resDel.StepsCompleted)

		failDelete.Store(false)
		resPriv, err := rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{PrimaryIPID: "101"})
		require.ErrorIs(t, err, ErrInvalidIP)
		assert.Equal(t, "create_primary_ip", resPriv.FailedStep)
		assert.Equal(t, []string{"poweroff", "unassign_primary_ip", "delete_primary_ip"}, resPriv.StepsCompleted)
	})

	t.Run("action timeout and redirect refusal fail closed", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/poweroff":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"action":{"id":10,"status":"running"}}`))
			case r.Method == http.MethodGet && r.URL.Path == "/actions/10":
				_, _ = w.Write([]byte(`{"action":{"id":10,"status":"running"}}`))
			case r.Method == http.MethodGet && r.URL.Path == "/servers/5002":
				w.Header().Set("Location", "https://evil.example.com/steal")
				w.WriteHeader(http.StatusFound)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"server_id": "5001",
		}, WithBaseURL(srv.URL), WithPollInterval(2*time.Millisecond), WithActionTimeout(25*time.Millisecond))
		require.NoError(t, err)
		rotator, ok := prov.(PrimaryIPRotator)
		require.True(t, ok)

		resTimeout, err := rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{PrimaryIPID: "101"})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, "poweroff", resTimeout.FailedStep)

		// Caller context with a longer deadline (10s) must still be bounded by WithActionTimeout(25ms).
		longCtx, longCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer longCancel()
		start := time.Now()
		resBounded, err := rotator.RotatePrimaryIP(longCtx, RotatePrimaryIPRequest{PrimaryIPID: "101"})
		elapsed := time.Since(start)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, "poweroff", resBounded.FailedStep)
		assert.Less(t, elapsed, 2*time.Second, "action timeout must bound waitAction even when caller ctx has a longer deadline")

		_, err = rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{ServerID: "5002"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "redirect")
	})
}

func TestHetznerProvider_RebootServer(t *testing.T) {
	t.Parallel()

	const testToken = "test-token-hetzner-reboot"

	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/servers/5001/actions/reboot":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"action":{"id":91,"status":"running"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/actions/91":
			if polls.Add(1) >= 2 {
				_, _ = w.Write([]byte(`{"action":{"id":91,"status":"success"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"action":{"id":91,"status":"running"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/servers/4040/actions/reboot":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"missing ` + testToken + `"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/servers/4010/actions/reboot":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bad token ` + testToken + `"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/servers/3020/actions/reboot":
			w.Header().Set("Location", "https://evil.example.com/reboot")
			w.WriteHeader(http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL), WithPollInterval(time.Millisecond), WithActionTimeout(2*time.Second))
	require.NoError(t, err)

	rebooter, ok := prov.(ServerRebooter)
	require.True(t, ok)

	// Invalid/missing server_id makes 0 HTTP calls.
	for _, badID := range []string{"", "0", "abc", "../5001"} {
		_, err := rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: badID})
		require.ErrorIs(t, err, ErrInvalidConfig)
	}

	// Successful reboot with action polling.
	res, err := rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "5001"})
	require.NoError(t, err)
	assert.True(t, res.Rebooted)
	assert.Equal(t, "5001", res.ServerID)
	assert.Equal(t, "91", res.ActionID)
	assert.Equal(t, "success", res.Status)

	// 404 maps to ErrNotFound and scrubs token.
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "4040"})
	require.ErrorIs(t, err, ErrNotFound)
	assert.NotContains(t, err.Error(), testToken)
	assert.Contains(t, err.Error(), "[REDACTED]")

	// 401 scrubs token.
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "4010"})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
	assert.Contains(t, err.Error(), "[REDACTED]")

	// Redirect refused.
	_, err = rebooter.RebootServer(context.Background(), RebootServerRequest{ServerID: "3020"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "redirect")
}

func TestHetznerProvider_RotatePrimaryIP_RejectsFloatingIPType(t *testing.T) {
	t.Parallel()

	prov, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token": "test-token-hetzner",
	})
	require.NoError(t, err)

	rotator, ok := prov.(PrimaryIPRotator)
	require.True(t, ok)

	_, err = rotator.RotatePrimaryIP(context.Background(), RotatePrimaryIPRequest{
		Family:   FamilyIPv4,
		ServerID: "5001",
		IPType:   HetznerIPTypeFloating,
	})
	require.Error(t, err)
	require.ErrorIs(t, err, ErrUnsupported)
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestHetznerProvider_ServerDiscovery(t *testing.T) {
	t.Parallel()

	const testToken = "hetzner-discovery-secret-token"

	t.Run("paginated list, single get, /64 IPv6 normalization, and 200 cap", func(t *testing.T) {
		t.Parallel()

		var (
			mu          sync.Mutex
			requested   []string
			exceedLimit atomic.Bool
		)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bad token ` + testToken + `"}}`))
				return
			}
			mu.Lock()
			requested = append(requested, r.Method+" "+r.URL.RequestURI())
			mu.Unlock()

			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/servers" && !exceedLimit.Load():
				page := r.URL.Query().Get("page")
				switch page {
				case "1":
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{
						"servers": [
							{
								"id": 101,
								"name": "eu-edge-1",
								"status": "running",
								"datacenter": {"name": "fsn1-dc14", "location": {"name": "fsn1"}},
								"server_type": {"name": "cpx11"},
								"public_net": {
									"ipv4": {"id": 501, "ip": "198.51.100.10"},
									"ipv6": {"id": 502, "ip": "2001:db8:1::/64"}
								}
							}
						],
						"meta": {"pagination": {"page": 1, "per_page": 50, "next_page": 2}}
					}`))
				case "2":
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{
						"servers": [
							{
								"id": 102,
								"name": "us-v6-only",
								"status": "off",
								"datacenter": {"name": "ash-dc1", "location": {"name": "ash"}},
								"server_type": {"name": "cx22"},
								"public_net": {
									"ipv4": null,
									"ipv6": {"id": 602, "ip": "2001:db8:2::/64"}
								}
							}
						],
						"meta": {"pagination": {"page": 2, "per_page": 50, "next_page": null}}
					}`))
				default:
					t.Fatalf("unexpected page query %q", page)
				}
			case r.Method == http.MethodGet && r.URL.Path == "/servers" && exceedLimit.Load():
				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				items := make([]string, 0, 50)
				for i := 0; i < 50; i++ {
					id := (page-1)*50 + i + 1
					items = append(items, fmt.Sprintf(
						`{"id":%d,"name":"bulk-%d","status":"running","public_net":{"ipv4":{"id":%d,"ip":"198.51.100.%d"}}}`,
						id, id, 1000+id, (i%200)+1,
					))
				}
				nextPage := "null"
				if page < 6 {
					nextPage = strconv.Itoa(page + 1)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"servers":[%s],"meta":{"pagination":{"page":%d,"per_page":50,"next_page":%s}}}`, strings.Join(items, ","), page, nextPage)
			case r.Method == http.MethodGet && r.URL.Path == "/servers/101":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"server": {
						"id": 101,
						"name": "eu-edge-1",
						"status": "running",
						"datacenter": {"name": "fsn1-dc14", "location": {"name": "fsn1"}},
						"server_type": {"name": "cpx11"},
						"public_net": {
							"ipv4": {"id": 501, "ip": "198.51.100.10"},
							"ipv6": {"id": 502, "ip": "2001:db8:1::/64"}
						}
					}
				}`))
			case r.Method == http.MethodGet && r.URL.Path == "/servers/404":
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"missing with ` + testToken + `"}}`))
			case r.Method == http.MethodGet && r.URL.Path == "/servers/302":
				w.Header().Set("Location", "https://example.com/evil")
				w.WriteHeader(http.StatusFound)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{
			"api_token": testToken,
			"ip_type":   HetznerIPTypeFloating,
		}, WithBaseURL(srv.URL))
		require.NoError(t, err)
		assert.True(t, prov.Capabilities().CanDiscoverServers)

		discoverer, ok := prov.(ServerDiscoverer)
		require.True(t, ok)

		servers, err := discoverer.ListServers(context.Background())
		require.NoError(t, err)
		require.Len(t, servers, 2)
		assert.Equal(t, CloudServer{
			ID:            "101",
			Name:          "eu-edge-1",
			Status:        "running",
			Datacenter:    "fsn1-dc14",
			Location:      "fsn1",
			ServerType:    "cpx11",
			PublicIPv4:    "198.51.100.10",
			PublicIPv6:    "2001:db8:1::1",
			PrimaryIPv4ID: "501",
			PrimaryIPv6ID: "502",
		}, servers[0])
		assert.Equal(t, "us-v6-only", servers[1].Name)
		assert.Equal(t, "off", servers[1].Status)
		assert.Empty(t, servers[1].PublicIPv4)
		assert.Equal(t, "2001:db8:2::1", servers[1].PublicIPv6)

		single, err := discoverer.GetServer(context.Background(), " 101 ")
		require.NoError(t, err)
		assert.Equal(t, servers[0], *single)

		_, err = discoverer.GetServer(context.Background(), "not-a-number")
		require.ErrorIs(t, err, ErrInvalidConfig)

		_, err = discoverer.GetServer(context.Background(), "404")
		require.ErrorIs(t, err, ErrNotFound)
		assert.NotContains(t, err.Error(), testToken)
		assert.Contains(t, err.Error(), "[REDACTED]")

		_, err = discoverer.GetServer(context.Background(), "302")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "redirect")

		// Cap at 200 servers across pages.
		exceedLimit.Store(true)
		capped, err := discoverer.ListServers(context.Background())
		require.NoError(t, err)
		assert.Len(t, capped, 200)
		mu.Lock()
		assert.Contains(t, requested, "GET /servers?per_page=50&page=1")
		assert.Contains(t, requested, "GET /servers?per_page=50&page=2")
		mu.Unlock()
	})

	t.Run("fails closed on private or malicious public IPs and scrubs token", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/servers":
				_, _ = w.Write([]byte(`{
					"servers": [
						{"id": 1, "name": "evil", "status": "running", "public_net": {"ipv4": {"id": 1, "ip": "10.250.0.5"}}}
					]
				}`))
			case "/servers/77":
				_, _ = w.Write([]byte(`{
					"server": {"id": 77, "name": "evil-v6", "status": "running", "public_net": {"ipv6": {"id": 2, "ip": "127.0.0.1"}}}
				}`))
			}
		}))
		defer srv.Close()

		prov, err := NewProvider(ProviderKindHetzner, map[string]string{"api_token": testToken}, WithBaseURL(srv.URL))
		require.NoError(t, err)
		discoverer, ok := prov.(ServerDiscoverer)
		require.True(t, ok)

		_, err = discoverer.ListServers(context.Background())
		require.ErrorIs(t, err, ErrInvalidIP)
		assert.NotContains(t, err.Error(), testToken)

		_, err = discoverer.GetServer(context.Background(), "77")
		require.ErrorIs(t, err, ErrInvalidIP)
		assert.NotContains(t, err.Error(), testToken)
	})
}

func TestHetznerProvider_TestConnection(t *testing.T) {
	t.Parallel()

	const testToken = "test-hetzner-conn-secret"
	var failStatus int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer "+testToken, r.Header.Get("Authorization"))
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/servers", r.URL.Path)
		assert.Equal(t, "1", r.URL.Query().Get("per_page"))

		if failStatus != 0 {
			w.WriteHeader(failStatus)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"invalid token ` + testToken + `"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"servers":[{"id":1}],"meta":{"pagination":{"total_entries":3}}}`))
	}))
	defer srv.Close()

	prov, err := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token": testToken,
	}, WithBaseURL(srv.URL))
	require.NoError(t, err)

	tester, ok := prov.(ConnectionTester)
	require.True(t, ok)

	res, err := tester.TestConnection(context.Background())
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.GreaterOrEqual(t, res.LatencyMs, int64(0))
	assert.Equal(t, "3 servers", res.AccountHint)
	assert.NotEmpty(t, res.Detail)

	failStatus = http.StatusUnauthorized
	failRes, err := tester.TestConnection(context.Background())
	require.Error(t, err)
	assert.False(t, failRes.OK)
	assert.NotContains(t, err.Error(), testToken)
	assert.NotContains(t, failRes.Detail, testToken)
	assert.Contains(t, failRes.Detail, "[REDACTED]")
}
