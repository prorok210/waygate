package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
)

func TestAppNodeCardRotateIPAndRebootEndToEnd(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	nodeCertDir := filepath.Join(pkiDir, "nodes")

	const (
		hetznerToken = "hcloud-node-ops-secret-token-123"
		cfToken      = "cf-node-ops-secret-token-456"
	)

	var (
		cloudMu       sync.Mutex
		hetznerSteps  []string
		rebootCalls   int
		cfFailUpdate  bool
		cfUpdatedIPv4 string
		primaryIPSeq  = 500
		currentIPID   = "500"
	)

	mockCloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/servers/101":
			cloudMu.Lock()
			pid, _ := strconv.Atoi(currentIPID)
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"server": map[string]any{
					"id": 101,
					"datacenter": map[string]any{
						"name": "fsn1-dc14",
					},
					"public_net": map[string]any{
						"ipv4": map[string]any{
							"id": pid,
							"ip": "198.51.100.10",
						},
					},
				},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/servers/101/actions/poweroff":
			cloudMu.Lock()
			hetznerSteps = append(hetznerSteps, "poweroff")
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1001, "status": "success"},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/servers/101/actions/poweron":
			cloudMu.Lock()
			hetznerSteps = append(hetznerSteps, "poweron")
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1002, "status": "success"},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/servers/101/actions/reboot":
			cloudMu.Lock()
			rebootCalls++
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1003, "status": "running"},
			})

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/actions/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1001, "status": "success"},
			})

		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/primary_ips/") && strings.HasSuffix(r.URL.Path, "/actions/unassign"):
			cloudMu.Lock()
			hetznerSteps = append(hetznerSteps, "unassign")
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1004, "status": "success"},
			})

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/primary_ips/"):
			cloudMu.Lock()
			hetznerSteps = append(hetznerSteps, "delete")
			cloudMu.Unlock()
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
			cloudMu.Lock()
			primaryIPSeq++
			currentIPID = strconv.Itoa(primaryIPSeq)
			hetznerSteps = append(hetznerSteps, "create")
			newIP := "203.0.113." + strconv.Itoa(70+primaryIPSeq-500)
			pid := primaryIPSeq
			cloudMu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"primary_ip": map[string]any{
					"id":          pid,
					"ip":          newIP,
					"type":        "ipv4",
					"assignee_id": 0,
				},
			})

		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/primary_ips/") && strings.HasSuffix(r.URL.Path, "/actions/assign"):
			cloudMu.Lock()
			hetznerSteps = append(hetznerSteps, "assign")
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1005, "status": "success"},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/zones/zone-example-01/dns_records":
			cloudMu.Lock()
			fail := cfFailUpdate
			cloudMu.Unlock()
			if fail {
				http.Error(w, `{"success":false,"errors":[{"message":"upstream failed for `+cfToken+`"}]}`, http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result": []map[string]any{{
					"id":      "rec-a-1",
					"type":    "A",
					"name":    "exit.example.com",
					"content": "198.51.100.10",
					"ttl":     120,
					"proxied": false,
				}},
			})

		case r.Method == http.MethodPut && r.URL.Path == "/zones/zone-example-01/dns_records/rec-a-1":
			var body struct {
				Content string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			cloudMu.Lock()
			cfUpdatedIPv4 = body.Content
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result": map[string]any{
					"id":      "rec-a-1",
					"type":    "A",
					"name":    "exit.example.com",
					"content": body.Content,
					"ttl":     120,
					"proxied": false,
				},
			})

		default:
			http.Error(w, "not found: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(mockCloudSrv.Close)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":     dataDir,
		"sub_base_url": "https://sub.example.com",
		"sub_prefix":   "sub",
		"probe_url":    "http://198.51.100.99/ip",
	})
	noEnv := func(string) (string, bool) { return "", false }

	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv))
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"pki", "issue-node",
		"--config", cfgPath,
		"--name", "exit-1",
		"--ip", "127.0.0.1,10.250.0.1",
		"--dns", "exit-1.example.com",
		"--out-dir", nodeCertDir,
	}, nil, &out, &errBuf, noEnv))

	probeTargetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("203.0.113.50\n"))
	}))
	t.Cleanup(probeTargetSrv.Close)

	exitAgent := startE2EAgent(
		t, "exit",
		filepath.Join(pkiDir, "ca.crt"),
		filepath.Join(nodeCertDir, "exit-1.crt"),
		filepath.Join(nodeCertDir, "exit-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"0.50",
	)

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
	tlsIPProber := startTLSProbeTarget(t)
	app, err := NewApp(
		cfg,
		WithClock(func() time.Time { return now }),
		WithListeners(adminLn, subLn),
		WithIPProber(tlsIPProber),
		WithProviderOptions(
			ipmgmt.WithBaseURL(mockCloudSrv.URL),
			ipmgmt.WithHTTPClient(mockCloudSrv.Client()),
			ipmgmt.WithPollInterval(time.Millisecond),
		),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	require.NoError(t, err)
	admin, _ := seedCachedTestAdmin(t, app.Store(), now)

	appCtx, appCancel := context.WithCancel(context.Background())
	require.NoError(t, app.Start(appCtx))
	t.Cleanup(func() {
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx))
	})

	api := seedFastAPISession(t, app, admin.ID, now)

	// 1. Create Hetzner primary, Cloudflare DNS, and Sprintbox VM providers (manual creation is rejected with 400).
	var hzProv, cfProv, sbProv server.ProviderDTO
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "hz-primary",
		"kind": "hetzner",
		"config": map[string]any{
			"api_token": hetznerToken,
		},
	}, http.StatusCreated, &hzProv)
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "cf-dns",
		"kind": "cloudflare",
		"config": map[string]any{
			"api_token": cfToken,
			"zone_id":   "zone-example-01",
		},
	}, http.StatusCreated, &cfProv)
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "sb-vm",
		"kind": "sprintbox",
		"config": map[string]any{
			"api_token": "sprintbox-token-value",
		},
	}, http.StatusCreated, &sbProv)
	recManualErr, _ := api.do(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "manual-vm",
		"kind": "manual",
	}, true)
	assert.Equal(t, http.StatusBadRequest, recManualErr.StatusCode)

	// 2. Create exit-1 bound to Hetzner primary + Cloudflare DNS, sb-node bound to Sprintbox, and hz-floating-node with node-level ip_type=floating.
	priv, pub, sid := generateTestRealityKeyPair(t)
	var exitNode, sbNode, floatingNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
		"agent_addr":          exitAgent.addr,
		"public_ipv4":         "198.51.100.10",
		"public_domain":       "exit.example.com",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"reality_private_key": priv,
		"reality_public_key":  pub,
		"reality_short_id":    sid,
		"ip_provider_id":      hzProv.ID,
		"ip_provider_meta":    map[string]any{"server_id": "101", "ip_type": "primary", "location": "fsn1"},
		"dns_provider_id":     cfProv.ID,
		"dns_provider_meta":   map[string]any{"zone_id": "zone-example-01"},
		"enabled":             true,
	}, http.StatusCreated, &exitNode)
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":           "sb-node",
		"agent_addr":     "10.250.0.99:9223",
		"public_ipv4":    "198.51.100.99",
		"ip_provider_id": sbProv.ID,
		"enabled":        false,
	}, http.StatusCreated, &sbNode)
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "hz-floating-node",
		"agent_addr":       "10.250.0.100:9223",
		"public_ipv4":      "198.51.100.100",
		"ip_provider_id":   hzProv.ID,
		"ip_provider_meta": map[string]any{"server_id": "102", "ip_type": "floating"},
		"enabled":          false,
	}, http.StatusCreated, &floatingNode)

	// 3. GET /api/v1/nodes/{id}/hostinfo & /detail.
	var hostInfo server.NodeHostInfoDTO
	api.mustJSON(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(exitNode.ID, 10)+"/hostinfo", nil, http.StatusOK, &hostInfo)
	assert.Equal(t, exitNode.ID, hostInfo.NodeID)
	assert.NotEmpty(t, hostInfo.OS)

	var detail server.NodeDetailDTO
	api.mustJSON(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(exitNode.ID, 10)+"/detail", nil, http.StatusOK, &detail)
	assert.Equal(t, "valid", detail.MTLSCert.Status)
	require.NotNil(t, detail.IPProvider)
	assert.True(t, detail.IPProvider.Capabilities.CanRotateIP)
	assert.True(t, detail.IPProvider.Capabilities.CanRebootServer)
	require.NotNil(t, detail.DNSProvider)
	assert.True(t, detail.DNSProvider.Capabilities.CanManageDNS)

	// 4. POST /api/v1/nodes/{id}/rotate-ip -> rotates Hetzner primary IP, updates DNS, reconciles, writes audit.
	var rotResp server.NodeRotateIPResponse
	api.mustJSON(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(exitNode.ID, 10)+"/rotate-ip", map[string]any{"family": "ipv4"}, http.StatusOK, &rotResp)
	assert.True(t, rotResp.OK)
	assert.Equal(t, "198.51.100.10", rotResp.OldIP)
	assert.Equal(t, "203.0.113.71", rotResp.NewIP)
	assert.True(t, rotResp.DNSUpdated)
	assert.Equal(t, "exit.example.com", rotResp.DNSDomain)
	assert.True(t, rotResp.Reconciled)
	assert.Equal(t, "203.0.113.71", rotResp.Node.PublicIPv4)
	cloudMu.Lock()
	assert.Equal(t, []string{"poweroff", "unassign", "delete", "create", "assign", "poweron"}, hetznerSteps)
	assert.Equal(t, "203.0.113.71", cfUpdatedIPv4)
	cloudMu.Unlock()

	// 5. Partial DNS failure preserves rotated IP and scrubs cfToken from dns_error + audit_log.
	cloudMu.Lock()
	cfFailUpdate = true
	cloudMu.Unlock()
	var rotResp2 server.NodeRotateIPResponse
	api.mustJSON(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(exitNode.ID, 10)+"/rotate-ip", nil, http.StatusOK, &rotResp2)
	assert.True(t, rotResp2.OK)
	assert.Equal(t, "203.0.113.72", rotResp2.NewIP)
	assert.False(t, rotResp2.DNSUpdated)
	assert.NotEmpty(t, rotResp2.DNSError)
	assert.NotContains(t, rotResp2.DNSError, cfToken)
	assert.NotContains(t, rotResp2.DNSError, hetznerToken)

	// 6. POST /api/v1/nodes/{id}/reboot.
	var rebootResp server.NodeRebootResponse
	api.mustJSON(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(exitNode.ID, 10)+"/reboot", nil, http.StatusOK, &rebootResp)
	assert.True(t, rebootResp.OK)
	assert.True(t, rebootResp.Rebooted)
	assert.Equal(t, "101", rebootResp.ServerID)
	cloudMu.Lock()
	assert.Equal(t, 1, rebootCalls)
	cloudMu.Unlock()

	// 7. Sprintbox VM and Hetzner Floating IP nodes reject rotate-ip (and Sprintbox rejects reboot) with 400.
	recRotUnsupported, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(sbNode.ID, 10)+"/rotate-ip", nil, true)
	assert.Equal(t, http.StatusBadRequest, recRotUnsupported.StatusCode)

	recRebUnsupported, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(sbNode.ID, 10)+"/reboot", nil, true)
	assert.Equal(t, http.StatusBadRequest, recRebUnsupported.StatusCode)

	var floatDetail server.NodeDetailDTO
	api.mustJSON(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(floatingNode.ID, 10)+"/detail", nil, http.StatusOK, &floatDetail)
	require.NotNil(t, floatDetail.IPProvider)
	assert.False(t, floatDetail.IPProvider.Capabilities.CanRotateIP)
	assert.Empty(t, floatDetail.IPProvider.Capabilities.RotationFlow)
	assert.True(t, floatDetail.IPProvider.Capabilities.CanRebootServer)

	recFloatRot, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(floatingNode.ID, 10)+"/rotate-ip", nil, true)
	assert.Equal(t, http.StatusBadRequest, recFloatRot.StatusCode)

	// 8. Active resumable IP rotation in DB causes POST /nodes/{id}/rotate-ip to return 409 conflict.
	require.NoError(t, app.Store().CreateIPRotation(t.Context(), &store.IPRotation{
		NodeID:     exitNode.ID,
		ProviderID: &hzProv.ID,
		State:      "planned",
		OldIPv4:    "203.0.113.72",
		NewIPv4:    "203.0.113.99",
	}))
	recConflict, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(exitNode.ID, 10)+"/rotate-ip", nil, true)
	assert.Equal(t, http.StatusConflict, recConflict.StatusCode)

	// 9. Audit log contains node.rotate_ip & node.reboot without leaking tokens.
	audits, err := app.Store().ListAuditLogs(t.Context(), store.AuditLogFilter{
		TargetKind: "node",
		TargetID:   strconv.FormatInt(exitNode.ID, 10),
		Limit:      50,
	})
	require.NoError(t, err)
	var sawRotate, sawReboot bool
	for _, a := range audits {
		assert.NotContains(t, a.MetaJSON, hetznerToken)
		assert.NotContains(t, a.MetaJSON, cfToken)
		if a.Action == "node.rotate_ip" {
			sawRotate = true
		}
		if a.Action == "node.reboot" {
			sawReboot = true
		}
	}
	assert.True(t, sawRotate, "expected node.rotate_ip audit log entry")
	assert.True(t, sawReboot, "expected node.reboot audit log entry")
}

func TestAppNodeCardRotateIPAndRebootConcurrency(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	nodeCertDir := filepath.Join(pkiDir, "nodes")

	const hetznerToken = "hcloud-concurrency-secret-token"

	var (
		cloudMu         sync.Mutex
		rebootCalls     int
		poweroffStarted = make(chan struct{})
		poweroffOnce    sync.Once
		releasePoweroff = make(chan struct{})
		rebootStarted   = make(chan struct{})
		rebootOnce      sync.Once
		releaseReboot   = make(chan struct{})
	)

	mockCloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/servers/101":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"server": map[string]any{
					"id":         101,
					"datacenter": map[string]any{"name": "fsn1-dc14"},
					"public_net": map[string]any{
						"ipv4": map[string]any{"id": 500, "ip": "198.51.100.10"},
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/servers/101/actions/poweroff":
			poweroffOnce.Do(func() { close(poweroffStarted) })
			select {
			case <-releasePoweroff:
			case <-r.Context().Done():
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1001, "status": "success"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/servers/101/actions/poweron":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1002, "status": "success"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/servers/101/actions/reboot":
			cloudMu.Lock()
			rebootCalls++
			cloudMu.Unlock()
			rebootOnce.Do(func() { close(rebootStarted) })
			select {
			case <-releaseReboot:
			case <-r.Context().Done():
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1003, "status": "running"},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/actions/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1001, "status": "success"},
			})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/primary_ips/") && strings.HasSuffix(r.URL.Path, "/actions/unassign"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1004, "status": "success"},
			})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/primary_ips/"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"primary_ip": map[string]any{
					"id":          501,
					"ip":          "203.0.113.81",
					"type":        "ipv4",
					"assignee_id": 0,
				},
			})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/primary_ips/") && strings.HasSuffix(r.URL.Path, "/actions/assign"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"action": map[string]any{"id": 1005, "status": "success"},
			})
		default:
			http.Error(w, "not found: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(mockCloudSrv.Close)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":     dataDir,
		"sub_base_url": "https://sub.example.com",
		"sub_prefix":   "sub",
		"probe_url":    "http://198.51.100.99/ip",
	})
	noEnv := func(string) (string, bool) { return "", false }

	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv))
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"pki", "issue-node",
		"--config", cfgPath,
		"--name", "exit-1",
		"--ip", "127.0.0.1,10.250.0.1",
		"--dns", "exit-1.example.com",
		"--out-dir", nodeCertDir,
	}, nil, &out, &errBuf, noEnv))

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
			ipmgmt.WithBaseURL(mockCloudSrv.URL),
			ipmgmt.WithHTTPClient(mockCloudSrv.Client()),
			ipmgmt.WithPollInterval(time.Millisecond),
		),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	require.NoError(t, err)
	admin, _ := seedCachedTestAdmin(t, app.Store(), now)

	appCtx, appCancel := context.WithCancel(context.Background())
	require.NoError(t, app.Start(appCtx))
	t.Cleanup(func() {
		select {
		case <-releasePoweroff:
		default:
			close(releasePoweroff)
		}
		select {
		case <-releaseReboot:
		default:
			close(releaseReboot)
		}
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx))
	})

	api := seedFastAPISession(t, app, admin.ID, now)

	var hzProv server.ProviderDTO
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "hz-primary",
		"kind": "hetzner",
		"config": map[string]any{
			"api_token": hetznerToken,
			"ip_type":   "primary",
			"server_id": "101",
		},
	}, http.StatusCreated, &hzProv)

	priv, pub, sid := generateTestRealityKeyPair(t)
	var exitNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
		"agent_addr":          "10.250.0.10:9223",
		"public_ipv4":         "198.51.100.10",
		"public_domain":       "exit.example.com",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"reality_private_key": priv,
		"reality_public_key":  pub,
		"reality_short_id":    sid,
		"ip_provider_id":      hzProv.ID,
		"ip_provider_meta":    map[string]any{"server_id": "101", "location": "fsn1"},
		"enabled":             false,
	}, http.StatusCreated, &exitNode)

	nodeIDStr := strconv.FormatInt(exitNode.ID, 10)
	csrfTok := api.csrfToken
	userAgent := api.userAgent
	baseURL := api.baseURL
	httpClient := api.http
	doConcurrentPost := func(path string, body any) (int, []byte, error) {
		var bodyReader io.Reader
		if body != nil {
			raw, mErr := json.Marshal(body)
			if mErr != nil {
				return 0, nil, mErr
			}
			bodyReader = bytes.NewReader(raw)
		}
		req, rErr := http.NewRequest(http.MethodPost, baseURL+path, bodyReader)
		if rErr != nil {
			return 0, nil, rErr
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if userAgent != "" {
			req.Header.Set("User-Agent", userAgent)
		}
		if csrfTok != "" {
			req.Header.Set(auth.CSRFHeaderName, csrfTok)
		}
		resp, dErr := httpClient.Do(req)
		if dErr != nil {
			return 0, nil, dErr
		}
		defer func() { _ = resp.Body.Close() }()
		rawResp, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return 0, nil, readErr
		}
		return resp.StatusCode, rawResp, nil
	}

	// 1. Concurrent RotateNodeIP vs RotateNodeIP and RotateNodeIP vs RebootNode both return 409 conflict.
	type respResult struct {
		status int
		body   []byte
		err    error
	}
	rotDone := make(chan respResult, 1)
	go func() {
		status, body, doErr := doConcurrentPost("/api/v1/nodes/"+nodeIDStr+"/rotate-ip", map[string]any{"family": "ipv4"})
		rotDone <- respResult{status: status, body: body, err: doErr}
	}()

	select {
	case <-poweroffStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for in-flight RotateNodeIP to reach poweroff")
	}

	rotConflictResp, _ := api.do(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/rotate-ip", nil, true)
	assert.Equal(t, http.StatusConflict, rotConflictResp.StatusCode)

	rebootConflictResp, _ := api.do(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/reboot", nil, true)
	assert.Equal(t, http.StatusConflict, rebootConflictResp.StatusCode)

	cloudMu.Lock()
	assert.Equal(t, 0, rebootCalls, "concurrent reboot must fail closed before calling provider API")
	cloudMu.Unlock()

	close(releasePoweroff)
	rotRes := <-rotDone
	require.NoError(t, rotRes.err)
	assert.Equal(t, http.StatusOK, rotRes.status, string(rotRes.body))

	// 2. Concurrent RebootNode vs RotateNodeIP and RebootNode vs RebootNode both return 409 conflict.
	rebootDone := make(chan respResult, 1)
	go func() {
		status, body, doErr := doConcurrentPost("/api/v1/nodes/"+nodeIDStr+"/reboot", nil)
		rebootDone <- respResult{status: status, body: body, err: doErr}
	}()

	select {
	case <-rebootStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for in-flight RebootNode to reach provider reboot")
	}

	rotDuringRebootResp, _ := api.do(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/rotate-ip", nil, true)
	assert.Equal(t, http.StatusConflict, rotDuringRebootResp.StatusCode)

	rebootDuringRebootResp, _ := api.do(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/reboot", nil, true)
	assert.Equal(t, http.StatusConflict, rebootDuringRebootResp.StatusCode)

	close(releaseReboot)
	rebRes := <-rebootDone
	require.NoError(t, rebRes.err)
	assert.Equal(t, http.StatusOK, rebRes.status, string(rebRes.body))

	cloudMu.Lock()
	assert.Equal(t, 1, rebootCalls)
	cloudMu.Unlock()

	// 3. RebootNode during an active planned ip_rotations row returns 409 conflict.
	require.NoError(t, app.Store().CreateIPRotation(t.Context(), &store.IPRotation{
		NodeID:     exitNode.ID,
		ProviderID: &hzProv.ID,
		State:      "planned",
		OldIPv4:    "203.0.113.81",
		NewIPv4:    "203.0.113.99",
	}))
	rebootPlannedConflict, _ := api.do(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/reboot", nil, true)
	assert.Equal(t, http.StatusConflict, rebootPlannedConflict.StatusCode)

	cloudMu.Lock()
	assert.Equal(t, 1, rebootCalls, "reboot during planned rotation must fail closed before calling provider API")
	cloudMu.Unlock()
}
