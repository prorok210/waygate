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
		sbLogin      = "a123456"
		sbKey        = "sprintbox-e2e-secret-key-789"
		sbVNCPass    = "sprintbox-e2e-vnc-secret"
		sbTaskID     = "a7890c4b-7a75-480f-b7fd-014272728ac0"
	)

	var (
		cloudMu       sync.Mutex
		hetznerSteps  []string
		rebootCalls   int
		sbRebootCalls int
		sbStatusPolls int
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

		case r.Method == http.MethodPost && r.URL.Path == "/boxes/list":
			if r.Header.Get("AUTH-LOGIN") != sbLogin || r.Header.Get("AUTH-KEY") != sbKey {
				http.Error(w, `{"data":null,"error":{"code":40003,"description":"Access denies"}}`, http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"box-4869": map[string]any{
						"name":              "box-4869",
						"description":       "sb-edge-1",
						"cpu_count":         1,
						"memory":            2048,
						"state_description": "running",
						"ipv4":              []string{"198.51.100.99"},
						"ipv6":              []string{},
						"vnc_password":      sbVNCPass,
						"services":          []map[string]any{{"name": "box32_2gb_1core", "count": 1}},
					},
				},
				"error": nil,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/box/show":
			_ = r.ParseForm()
			if r.FormValue("box_name") != "box-4869" {
				http.Error(w, `{"data":null,"error":{"code":41006,"description":"Box not found"}}`, http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"name":              "box-4869",
					"description":       "sb-edge-1",
					"cpu_count":         1,
					"memory":            2048,
					"state_description": "running",
					"ipv4":              []string{"198.51.100.99"},
					"ipv6":              []string{},
					"vnc_password":      sbVNCPass,
					"services":          []map[string]any{{"name": "box32_2gb_1core", "count": 1}},
				},
				"error": nil,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/box/restart":
			_ = r.ParseForm()
			if r.Header.Get("AUTH-LOGIN") != sbLogin || r.Header.Get("AUTH-KEY") != sbKey || r.FormValue("box_name") != "box-4869" {
				http.Error(w, `{"data":null,"error":{"code":41006,"description":"Box not found"}}`, http.StatusBadRequest)
				return
			}
			cloudMu.Lock()
			sbRebootCalls++
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data":  map[string]any{"id": sbTaskID},
				"error": nil,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/status/show":
			_ = r.ParseForm()
			cloudMu.Lock()
			sbStatusPolls++
			pollNum := sbStatusPolls
			cloudMu.Unlock()
			st := "finished"
			if pollNum == 1 {
				st = "started"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data":  map[string]any{"id": r.FormValue("id"), "status": st},
				"error": nil,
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
			"auth_login": sbLogin,
			"auth_key":   sbKey,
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
		"name":             "sb-node",
		"agent_addr":       "10.250.0.99:9223",
		"public_ipv4":      "198.51.100.99",
		"ip_provider_id":   sbProv.ID,
		"ip_provider_meta": map[string]any{"server_id": "box-4869"},
		"enabled":          false,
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

	// 7. Sprintbox VM supports server discovery, provider-info, reboot, and manual IP rotation, while rejecting auto rotate-ip / allocate_ipv4 with 400.
	var sbDetail server.NodeDetailDTO
	api.mustJSON(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(sbNode.ID, 10)+"/detail", nil, http.StatusOK, &sbDetail)
	require.NotNil(t, sbDetail.IPProvider)
	assert.True(t, sbDetail.IPProvider.Capabilities.CanDiscoverServers)
	assert.True(t, sbDetail.IPProvider.Capabilities.CanRebootServer)
	assert.True(t, sbDetail.IPProvider.Capabilities.RequiresManualIP)
	assert.False(t, sbDetail.IPProvider.Capabilities.CanAllocateIP)
	assert.False(t, sbDetail.IPProvider.Capabilities.CanRotateIP)

	var sbServers server.ProviderServersResponse
	api.mustJSON(http.MethodGet, "/api/v1/providers/"+strconv.FormatInt(sbProv.ID, 10)+"/servers", nil, http.StatusOK, &sbServers)
	require.Len(t, sbServers.Items, 1)
	assert.Equal(t, "box-4869", sbServers.Items[0].ID)
	assert.Equal(t, "sb-edge-1", sbServers.Items[0].Name)

	var sbInfo server.NodeProviderInfoDTO
	api.mustJSON(http.MethodGet, "/api/v1/nodes/"+strconv.FormatInt(sbNode.ID, 10)+"/provider-info", nil, http.StatusOK, &sbInfo)
	assert.True(t, sbInfo.Supported)
	assert.False(t, sbInfo.IPv4Drift)
	require.NotNil(t, sbInfo.Server)
	assert.Equal(t, "box-4869", sbInfo.Server.ID)

	recRotUnsupported, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(sbNode.ID, 10)+"/rotate-ip", nil, true)
	assert.Equal(t, http.StatusBadRequest, recRotUnsupported.StatusCode)

	recAllocUnsupported, _ := api.do(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":       sbNode.ID,
		"provider_id":   sbProv.ID,
		"allocate_ipv4": true,
	}, true)
	assert.Equal(t, http.StatusBadRequest, recAllocUnsupported.StatusCode)

	var sbRebootResp server.NodeRebootResponse
	api.mustJSON(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(sbNode.ID, 10)+"/reboot", nil, http.StatusOK, &sbRebootResp)
	assert.True(t, sbRebootResp.OK)
	assert.True(t, sbRebootResp.Rebooted)
	assert.Equal(t, "box-4869", sbRebootResp.ServerID)
	assert.Equal(t, sbTaskID, sbRebootResp.ActionID)
	assert.Equal(t, "finished", sbRebootResp.Status)
	cloudMu.Lock()
	assert.Equal(t, 1, sbRebootCalls)
	assert.GreaterOrEqual(t, sbStatusPolls, 2)
	cloudMu.Unlock()

	var sbManualPlan server.IPRotationDTO
	api.mustJSON(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":     sbNode.ID,
		"provider_id": sbProv.ID,
		"new_ipv4":    "203.0.113.199",
	}, http.StatusCreated, &sbManualPlan)
	assert.Equal(t, "planned", sbManualPlan.State)
	assert.Equal(t, "203.0.113.199", sbManualPlan.NewIPv4)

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

	sbAudits, err := app.Store().ListAuditLogs(t.Context(), store.AuditLogFilter{
		TargetKind: "node",
		TargetID:   strconv.FormatInt(sbNode.ID, 10),
		Limit:      20,
	})
	require.NoError(t, err)
	var sawSBReboot bool
	for _, a := range sbAudits {
		assert.NotContains(t, a.MetaJSON, sbKey)
		assert.NotContains(t, a.MetaJSON, sbVNCPass)
		if a.Action == "node.reboot" {
			assert.Contains(t, a.MetaJSON, `"provider_kind":"sprintbox"`)
			assert.Contains(t, a.MetaJSON, `"server_id":"box-4869"`)
			sawSBReboot = true
		}
	}
	assert.True(t, sawSBReboot, "expected sprintbox node.reboot audit log entry")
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

func TestAppWebdockNodeRebootAndAuditEndToEnd(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")

	const (
		wdToken      = "webdock-e2e-secret-token-999"
		wdCallbackID = "cb-webdock-reboot-e2e"
	)

	var (
		cloudMu       sync.Mutex
		wdRebootCalls int
		wdEventPolls  int
	)

	mockCloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer "+wdToken, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/servers/wd-dk-01/actions/reboot":
			cloudMu.Lock()
			wdRebootCalls++
			cloudMu.Unlock()
			w.Header().Set("X-Callback-ID", wdCallbackID)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"slug":"wd-dk-01","status":"rebooting"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/events":
			assert.Equal(t, wdCallbackID, r.URL.Query().Get("callbackId"))
			cloudMu.Lock()
			wdEventPolls++
			n := wdEventPolls
			cloudMu.Unlock()
			if n < 2 {
				_, _ = w.Write([]byte(`[{"id":1,"callbackId":"` + wdCallbackID + `","status":"working","message":"rebooting"}]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":1,"callbackId":"` + wdCallbackID + `","status":"finished","message":"reboot complete"}]`))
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
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx))
	})

	api := seedFastAPISession(t, app, admin.ID, now)

	var wdProv server.ProviderDTO
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "wd-vm",
		"kind": "webdock",
		"config": map[string]any{
			"api_token": wdToken,
		},
	}, http.StatusCreated, &wdProv)

	var wdNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "wd-node",
		"agent_addr":       "10.250.0.109:9223",
		"public_ipv4":      "198.51.100.109",
		"ip_provider_id":   wdProv.ID,
		"ip_provider_meta": map[string]any{"server_id": "wd-dk-01"},
		"enabled":          false,
	}, http.StatusCreated, &wdNode)

	// Rotate IP is unsupported for Webdock (manual IP only).
	recRot, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(wdNode.ID, 10)+"/rotate-ip", nil, true)
	assert.Equal(t, http.StatusBadRequest, recRot.StatusCode)

	// Automated allocate_ipv4 rotation plan is rejected with 400.
	recAutoPlan, _ := api.do(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":       wdNode.ID,
		"provider_id":   wdProv.ID,
		"allocate_ipv4": true,
	}, true)
	assert.Equal(t, http.StatusBadRequest, recAutoPlan.StatusCode)

	// Reboot node via Webdock API and verify callback polling + audit log without secret leakage.
	var wdRebootResp server.NodeRebootResponse
	api.mustJSON(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(wdNode.ID, 10)+"/reboot", nil, http.StatusOK, &wdRebootResp)
	assert.True(t, wdRebootResp.OK)
	assert.True(t, wdRebootResp.Rebooted)
	assert.Equal(t, "wd-dk-01", wdRebootResp.ServerID)
	assert.Equal(t, wdCallbackID, wdRebootResp.ActionID)
	assert.Equal(t, "finished", wdRebootResp.Status)

	cloudMu.Lock()
	assert.Equal(t, 1, wdRebootCalls)
	assert.GreaterOrEqual(t, wdEventPolls, 2)
	cloudMu.Unlock()

	// Manual IP rotation plan succeeds.
	var wdManualPlan server.IPRotationDTO
	api.mustJSON(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":     wdNode.ID,
		"provider_id": wdProv.ID,
		"new_ipv4":    "203.0.113.209",
	}, http.StatusCreated, &wdManualPlan)
	assert.Equal(t, "planned", wdManualPlan.State)
	assert.Equal(t, "203.0.113.209", wdManualPlan.NewIPv4)

	audits, err := app.Store().ListAuditLogs(t.Context(), store.AuditLogFilter{
		TargetKind: "node",
		TargetID:   strconv.FormatInt(wdNode.ID, 10),
		Limit:      20,
	})
	require.NoError(t, err)
	var sawReboot bool
	for _, a := range audits {
		assert.NotContains(t, a.MetaJSON, wdToken)
		if a.Action == "node.reboot" {
			assert.Contains(t, a.MetaJSON, `"provider_kind":"webdock"`)
			assert.Contains(t, a.MetaJSON, `"server_id":"wd-dk-01"`)
			sawReboot = true
		}
	}
	assert.True(t, sawReboot, "expected webdock node.reboot audit log entry")
}

func TestAppNodeDNSSyncEndToEnd(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	const (
		cfToken = "cf-dns-sync-secret-token-316"
		zoneID  = "zone-example-316"
	)

	type cfRec struct {
		ID      string `json:"id,omitempty"`
		Type    string `json:"type"`
		Name    string `json:"name"`
		Content string `json:"content"`
		TTL     int    `json:"ttl"`
		Proxied bool   `json:"proxied"`
	}

	var (
		mu       sync.Mutex
		records  = make(map[string]cfRec)
		putCalls int
		failAAAA bool
	)

	mockCF := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+cfToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"bad token ` + cfToken + `"}]}`))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			key := r.URL.Query().Get("type") + "|" + r.URL.Query().Get("name")
			var list []cfRec
			if rec, ok := records[key]; ok {
				list = append(list, rec)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": list})
		case r.Method == http.MethodPost && r.URL.Path == prefix:
			var body cfRec
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body.Type == "AAAA" && failAAAA {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"aaaa boom ` + cfToken + `"}]}`))
				return
			}
			body.ID = "rec-" + strings.ToLower(body.Type) + "-1"
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, prefix+"/"):
			putCalls++
			var body cfRec
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body.ID = strings.TrimPrefix(r.URL.Path, prefix+"/")
			if body.Type == "AAAA" && failAAAA {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":500,"message":"aaaa put boom ` + cfToken + `"}]}`))
				return
			}
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix+"/"):
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			for k, rec := range records {
				if rec.ID == id {
					delete(records, k)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": map[string]string{"id": id}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(mockCF.Close)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":     dataDir,
		"sub_base_url": "https://sub.example.com",
		"sub_prefix":   "sub",
		"probe_url":    "http://198.51.100.99/ip",
	})
	noEnv := func(string) (string, bool) { return "", false }
	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv))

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
			ipmgmt.WithBaseURL(mockCF.URL),
			ipmgmt.WithHTTPClient(mockCF.Client()),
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

	var cfProv server.ProviderDTO
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-sync",
		"kind":   "cloudflare",
		"config": map[string]any{"api_token": cfToken, "zone_id": zoneID},
	}, http.StatusCreated, &cfProv)

	// 1. Node with publish_ipv6=false omits AAAA and creates A with ttl/proxied honored.
	var node server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":              "sync-node",
		"agent_addr":        "10.250.0.120:9223",
		"public_ipv4":       "198.51.100.120",
		"public_ipv6":       "2001:db8::120",
		"publish_ipv6":      false,
		"public_domain":     "sync.example.com",
		"dns_provider_id":   cfProv.ID,
		"dns_provider_meta": map[string]any{"zone_id": zoneID, "ttl": "120", "proxied": "true"},
		"enabled":           false,
	}, http.StatusCreated, &node)

	nodeSyncPath := "/api/v1/nodes/" + strconv.FormatInt(node.ID, 10) + "/dns/sync"
	var resp1 server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, nodeSyncPath, nil, http.StatusOK, &resp1)
	assert.True(t, resp1.OK)
	assert.Equal(t, cfProv.ID, resp1.ProviderID)
	assert.Equal(t, "cf-sync", resp1.ProviderName)
	assert.Equal(t, "cloudflare", resp1.ProviderKind)
	assert.Equal(t, "sync.example.com", resp1.Domain)
	assert.Equal(t, zoneID, resp1.ZoneID)
	require.Len(t, resp1.Changes, 1)
	assert.Equal(t, "A", resp1.Changes[0].Type)
	assert.Equal(t, "created", resp1.Changes[0].Action)
	assert.Equal(t, "198.51.100.120", resp1.Changes[0].Content)
	assert.Equal(t, 120, resp1.Changes[0].TTL)
	assert.True(t, resp1.Changes[0].Proxied)

	// 2. Re-syncing identical state returns unchanged and issues zero PUTs.
	var resp2 server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, nodeSyncPath, map[string]any{}, http.StatusOK, &resp2)
	require.Len(t, resp2.Changes, 1)
	assert.Equal(t, "unchanged", resp2.Changes[0].Action)
	mu.Lock()
	assert.Equal(t, 0, putCalls)
	mu.Unlock()

	// 3. Enable publish_ipv6 -> A unchanged, AAAA created.
	api.mustJSON(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"publish_ipv6": true,
	}, http.StatusOK, &node)
	var resp3 server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, nodeSyncPath, nil, http.StatusOK, &resp3)
	require.Len(t, resp3.Changes, 2)
	assert.Equal(t, "unchanged", resp3.Changes[0].Action)
	assert.Equal(t, "created", resp3.Changes[1].Action)
	assert.Equal(t, "AAAA", resp3.Changes[1].Type)
	assert.Equal(t, "2001:db8::120", resp3.Changes[1].Content)

	// 4. Partial failure updating AAAA rolls back A and scrubs token.
	api.mustJSON(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"public_ipv4": "203.0.113.121",
		"public_ipv6": "2001:db8::121",
	}, http.StatusOK, &node)
	mu.Lock()
	failAAAA = true
	mu.Unlock()
	failRec, failBody := api.do(http.MethodPost, nodeSyncPath, nil, true)
	assert.Equal(t, http.StatusBadGateway, failRec.StatusCode)
	assert.NotContains(t, string(failBody), cfToken)
	mu.Lock()
	assert.Equal(t, "198.51.100.120", records["A|sync.example.com"].Content, "partial failure must roll back A record")
	mu.Unlock()

	// 5. Missing publishable IP (IPv6 set, publish_ipv6=false) -> 400.
	var noIPv4Node server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "v6-hidden-node",
		"agent_addr":      "10.250.0.122:9223",
		"public_ipv6":     "2001:db8::122",
		"publish_ipv6":    false,
		"public_domain":   "v6.example.com",
		"dns_provider_id": cfProv.ID,
		"enabled":         false,
	}, http.StatusCreated, &noIPv4Node)
	recNoIP, _ := api.do(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(noIPv4Node.ID, 10)+"/dns/sync", nil, true)
	assert.Equal(t, http.StatusBadRequest, recNoIP.StatusCode)

	// 6. Audit logs contain node.dns.sync & node.dns.sync.failed without secrets.
	audits, err := app.Store().ListAuditLogs(t.Context(), store.AuditLogFilter{
		TargetKind: "node",
		TargetID:   strconv.FormatInt(node.ID, 10),
		Limit:      20,
	})
	require.NoError(t, err)
	var sawSyncOK, sawSyncFail bool
	for _, a := range audits {
		assert.NotContains(t, a.MetaJSON, cfToken)
		if a.Action == "node.dns.sync" {
			sawSyncOK = true
		}
		if a.Action == "node.dns.sync.failed" {
			sawSyncFail = true
			assert.Contains(t, a.MetaJSON, `"rolled_back":true`)
		}
	}
	assert.True(t, sawSyncOK, "expected node.dns.sync audit entry")
	assert.True(t, sawSyncFail, "expected node.dns.sync.failed audit entry")

	// 7. Omitting dns_provider_meta.proxied on Cloudflare explicitly un-proxies an existing proxied record.
	var unproxyNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":              "unproxy-node",
		"agent_addr":        "10.250.0.123:9223",
		"public_ipv4":       "198.51.100.123",
		"publish_ipv6":      false,
		"public_domain":     "unproxy.example.com",
		"dns_provider_id":   cfProv.ID,
		"dns_provider_meta": map[string]any{"zone_id": zoneID, "ttl": "120"},
		"enabled":           false,
	}, http.StatusCreated, &unproxyNode)
	mu.Lock()
	failAAAA = false
	records["A|unproxy.example.com"] = cfRec{
		ID:      "rec-a-unproxy",
		Type:    "A",
		Name:    "unproxy.example.com",
		Content: "198.51.100.123",
		TTL:     1,
		Proxied: true,
	}
	mu.Unlock()
	var unproxyResp server.NodeDNSSyncResponse
	api.mustJSON(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(unproxyNode.ID, 10)+"/dns/sync", nil, http.StatusOK, &unproxyResp)
	require.Len(t, unproxyResp.Changes, 1)
	assert.Equal(t, "updated", unproxyResp.Changes[0].Action)
	assert.False(t, unproxyResp.Changes[0].Proxied)
	assert.Equal(t, 120, unproxyResp.Changes[0].TTL)
	mu.Lock()
	assert.False(t, records["A|unproxy.example.com"].Proxied)
	assert.Equal(t, 120, records["A|unproxy.example.com"].TTL)
	mu.Unlock()
}
