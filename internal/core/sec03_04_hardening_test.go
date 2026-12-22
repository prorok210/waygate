package core_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	driverhaproxy "github.com/prorok210/waygate/internal/driver/haproxy"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestHAProxyRawAllowlistBlocksExploitsAndAllowsValidTCP(t *testing.T) {
	t.Parallel()
	drv := driverhaproxy.New()

	valid := `
global
    maxconn 4096
    nbthread 2

defaults
    mode tcp
    option tcpka
    option splice-auto
    option dontlognull
    option redispatch
    retries 2
    timeout connect 5000ms
    timeout client 300s
    timeout server 300s
    timeout tunnel 3600s

frontend ft_443
    bind 0.0.0.0:443 accept-proxy
    bind :::443 v6only accept-proxy
    mode tcp
    tcp-request inspect-delay 5s
    tcp-request content accept if { req_ssl_hello_type 1 }
    acl sni_ok req.ssl_sni -i edge.example.com
    use_backend bk_main if sni_ok nbsrv(bk_main)
    default_backend bk_main

backend bk_main
    mode tcp
    balance leastconn
    server s1 198.51.100.20:443 check inter 5s fall 2 rise 2 send-proxy-v2
    server s2 [2001:db8::20]:443 check inter 5s fall 2 rise 2 backup
    server s3 10.250.0.2:8444 check
`
	require.NoError(t, drv.ValidateWireConfig([]byte(valid)))

	exploits := []struct {
		name string
		cfg  string
	}{
		{"program section RCE", "program pwn\n    command /bin/sh -c id\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"module-load", "global\n    module-load /tmp/evil.so\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"setenv", "global\n    setenv LD_PRELOAD /tmp/evil.so\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"mode http", "defaults\n    mode http\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"errorfile exfil", "frontend ft\n    bind 0.0.0.0:443\n    errorfile 503 /etc/waygate-agent/pki/node.key\n"},
		{"http-request return", "frontend ft\n    bind 0.0.0.0:443\n    http-request return status 200 file /etc/waygate-agent/pki/node.key\n"},
		{"stats double space bypass", "global\n    stats   socket /tmp/h.sock\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"backslash escape bypass", "global\n    l\\ua-load /tmp/pwn.lua\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"env expansion", "global\n    maxconn ${MAXCONN}\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"acl -f file read", "frontend ft\n    bind 0.0.0.0:443\n    acl leak req.ssl_sni -f /etc/waygate-agent/pki/node.key\n"},
		{"acl -f attached path", "frontend ft\n    bind 0.0.0.0:443\n    acl leak req.ssl_sni -f/etc/waygate-agent/pki/node.key\n"},
		{"acl map converter file read", "frontend ft\n    bind 0.0.0.0:443\n    acl leak req.ssl_sni,map(/etc/waygate-agent/pki/agent.key) -m found\n"},
		{"acl map_str converter file read", "frontend ft\n    bind 0.0.0.0:443\n    acl leak req.ssl_sni,map_str(/etc/waygate-agent/agent.json) -m found\n"},
		{"use_backend inline map file read", "frontend ft\n    bind 0.0.0.0:443\n    use_backend bk if { req.ssl_sni,map(/etc/waygate-agent/pki/agent.key) -m found }\nbackend bk\n    server s1 198.51.100.20:443\n"},
		{"nbsrv traversal", "frontend ft\n    bind 0.0.0.0:443\n    use_backend bk if nbsrv(../etc/passwd)\nbackend bk\n    server s1 198.51.100.20:443\n"},
		{"unix bind socket", "frontend ft\n    bind unix@/tmp/haproxy.sock\n"},
		{"bind ssl crt", "frontend ft\n    bind 0.0.0.0:443 ssl crt /etc/waygate-agent/pki/node.crt\n"},
		{"server loopback SSRF", "frontend ft\n    bind 0.0.0.0:443\n    default_backend bk\nbackend bk\n    server api 127.0.0.1:10085\n"},
		{"server IMDS SSRF", "frontend ft\n    bind 0.0.0.0:443\n    default_backend bk\nbackend bk\n    server imds 169.254.169.254:80\n"},
		{"server unix socket", "frontend ft\n    bind 0.0.0.0:443\n    default_backend bk\nbackend bk\n    server u unix@/run/sock\n"},
		{"option external-check", "defaults\n    option external-check\nfrontend ft\n    bind 0.0.0.0:443\n"},
		{"tcp-request lua", "frontend ft\n    bind 0.0.0.0:443\n    tcp-request content lua.pwn\n"},
		{"directive outside section", "maxconn 100\nfrontend ft\n    bind 0.0.0.0:443\n"},
	}

	for _, tc := range exploits {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.cfg)), core.ErrInvalidRawConfig)
		})
	}
}

func TestXrayHardeningBlocksDangerousInboundsObservatoryAndPKIPaths(t *testing.T) {
	t.Parallel()
	drv := driverxray.NewXrayDriver()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	rawBad := []struct {
		name string
		cfg  string
	}{
		{
			"non-loopback dokodemo-door",
			`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"doko","listen":"0.0.0.0","port":9999,"protocol":"dokodemo-door","settings":{"address":"127.0.0.1","port":10085}}]}`,
		},
		{
			"non-loopback socks",
			`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"s","listen":"0.0.0.0","port":1080,"protocol":"socks"}]}`,
		},
		{
			"non-loopback http",
			`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"h","listen":"::","port":8080,"protocol":"http"}]}`,
		},
		{
			"raw burstObservatory SSRF loopback",
			`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}],"burstObservatory":{"subjectSelector":["a"],"pingConfig":{"destination":"http://127.0.0.1:8090/api/v1/health","interval":"10s"}}}`,
		},
		{
			"raw burstObservatory SSRF IMDS",
			`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}],"burstObservatory":{"subjectSelector":["a"],"pingConfig":{"destination":"http://169.254.169.254/latest/meta-data/","interval":"10s"}}}`,
		},
		{
			"raw observatory SSRF",
			`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}],"observatory":{"probeURL":"http://127.0.0.1:8090/"}}`,
		},
		{
			"raw TLS certFile in agent PKI",
			`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"client","listen":"0.0.0.0","port":443,"protocol":"vless","streamSettings":{"security":"tls","tlsSettings":{"certificates":[{"certificateFile":"/etc/waygate-agent/pki/node.crt","keyFile":"/etc/waygate-agent/pki/node.key"}]}}}]}`,
		},
		{
			"raw log.access clobbers agent.json",
			`{"log":{"access":"/etc/waygate-agent/agent.json"},"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}]}`,
		},
		{
			"raw log.error clobbers agent PKI key",
			`{"log":{"error":"/etc/waygate-agent/pki/agent.key"},"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}]}`,
		},
		{
			"raw log.access clobbers state.json",
			`{"log":{"access":"/var/lib/waygate-agent/state.json"},"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}]}`,
		},
		{
			"raw log.error clobbers managed ACME cert",
			`{"log":{"error":"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem"},"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}]}`,
		},
		{
			"raw log.access non-string",
			`{"log":{"access":123},"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}]}`,
		},
	}

	for _, tc := range rawBad {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.cfg)), core.ErrInvalidRawConfig)
		})
	}

	// Valid public burstObservatory destination and safe log paths pass in raw mode.
	validBurstRaw := `{"log":{"access":"none","error":""},"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}],"burstObservatory":{"subjectSelector":["a"],"pingConfig":{"destination":"https://example.com/generate_204","interval":"30s"}}}`
	require.NoError(t, drv.ValidateWireConfig([]byte(validBurstRaw)))

	// Template mode rejects burstObservatory SSRF, PKI certFile, log path clobber, and spoofed transit-wg on 0.0.0.0.
	baseNode := topology.NodeConfig{
		ID: 1, Name: "xr-hard", PublicIPv4: "198.51.100.5", WGIP: "10.250.0.5",
		RealityMode: topology.RealityModeSelfSteal, RealitySNI: "hard.example.com", CoverTLSPort: 9443,
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
		CoreType: core.CoreTypeXray, ConfigMode: core.ConfigModeTemplate, Enabled: true,
	}
	for _, tmpl := range []string{
		`{"burstObservatory":{"subjectSelector":["a"],"pingConfig":{"destination":"http://169.254.169.254/latest/meta-data"}}}`,
		`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"transit-wg","listen":"0.0.0.0","port":8444,"protocol":"vless","streamSettings":{"security":"none"}}]}`,
		`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"t","listen":"0.0.0.0","port":9444,"protocol":"vless","streamSettings":{"security":"tls","tlsSettings":{"certificates":[{"certificateFile":"/etc/waygate-agent/pki/node.crt","keyFile":"/etc/waygate-agent/pki/node.key"}]}}}]}`,
		`{"log":{"access":"/etc/waygate-agent/agent.json"}}`,
		`{"log":{"error":"/var/lib/waygate-agent/state.json"}}`,
		`{"log":{"error":"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem"}}`,
	} {
		n := baseNode
		n.ConfigTemplate = tmpl
		_, rerr := drv.Render(core.RenderContext{
			State:    topology.ClusterState{Nodes: []topology.NodeConfig{n}},
			NodeName: n.Name,
		})
		require.ErrorIs(t, rerr, core.ErrInvalidTemplate, "template %s should fail", tmpl)
	}

	// RFC 6598 CGNAT (100.64.0.0/10) wg_ip transit-wg inbound MUST stay valid in Xray template mode
	// while raw mode continues rejecting plaintext transit-wg.
	cgnatEntry := topology.NodeConfig{
		ID: 10, Name: "xr-cgnat-entry", PublicIPv4: "198.51.100.10", WGIP: "100.64.0.10",
		RealityMode: topology.RealityModeSelfSteal, RealitySNI: "entry.example.com", CoverTLSPort: 9443,
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
		CoreType: core.CoreTypeXray, ConfigMode: core.ConfigModeManaged, Enabled: true,
	}
	cgnatExit := topology.NodeConfig{
		ID: 11, Name: "xr-cgnat-exit", PublicIPv4: "198.51.100.11", WGIP: "100.64.0.11",
		RealityMode: topology.RealityModeSelfSteal, RealitySNI: "exit.example.com", CoverTLSPort: 9443,
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
		CoreType: core.CoreTypeXray, ConfigMode: core.ConfigModeManaged, Enabled: true,
	}
	cgnatChain := topology.ChainConfig{
		ID: 1, Name: "cgnat-wg-chain", Enabled: true, EgressMode: "direct",
		Hops: []topology.ChainHopConfig{
			{HopOrder: 0, Kind: "node", NodeID: cgnatEntry.ID},
			{HopOrder: 1, Kind: "node", NodeID: cgnatExit.ID, TransitFamily: "wg0", TransitUUID: "11111111-1111-4111-8111-111111111111"},
		},
	}
	managedRes, err := drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{cgnatEntry, cgnatExit}, Chains: []topology.ChainConfig{cgnatChain}},
		NodeName: cgnatExit.Name,
	})
	require.NoError(t, err)
	cgnatExitTmpl := cgnatExit
	cgnatExitTmpl.ConfigMode = core.ConfigModeTemplate
	cgnatExitTmpl.ConfigTemplate = string(managedRes.WireConfig)
	_, err = drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{cgnatEntry, cgnatExitTmpl}, Chains: []topology.ChainConfig{cgnatChain}},
		NodeName: cgnatExitTmpl.Name,
	})
	require.NoError(t, err, "CGNAT 100.64.0.11 managed transit-wg must remain valid in Xray template mode")
	// Raw mode still rejects plaintext transit-wg on CGNAT.
	rawCGNATPlain := `{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"transit-wg","listen":"100.64.0.11","port":8444,"protocol":"vless","streamSettings":{"security":"none"}}]}`
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(rawCGNATPlain)), core.ErrInvalidRawConfig)
}

func TestSingboxHardeningBlocksTransitWGBypassClashUIAndPKIPaths(t *testing.T) {
	t.Parallel()
	drv := driversingbox.NewSingboxDriver()

	rawBad := []struct {
		name string
		cfg  string
	}{
		{"transit-wg plaintext on wildcard", `{"inbounds":[{"type":"vless","tag":"transit-wg","listen":"0.0.0.0","listen_port":8444}]}`},
		{"transit-wg with xhttp", `{"inbounds":[{"type":"vless","tag":"transit-wg","listen":"127.0.0.1","listen_port":8444,"transport":{"type":"xhttp"}}]}`},
		{"non-loopback socks", `{"inbounds":[{"type":"socks","tag":"s","listen":"0.0.0.0","listen_port":1080}]}`},
		{"non-loopback http", `{"inbounds":[{"type":"http","tag":"h","listen":"::","listen_port":8080}]}`},
		{"non-loopback mixed", `{"inbounds":[{"type":"mixed","tag":"m","listen":"0.0.0.0","listen_port":7890}]}`},
		{"non-loopback direct", `{"inbounds":[{"type":"direct","tag":"d","listen":"0.0.0.0","listen_port":5353}]}`},
		{"clash_api external_ui_download_url", `{"inbounds":[{"type":"vless","tag":"c","listen":"127.0.0.1","listen_port":8443}],"experimental":{"clash_api":{"external_controller":"127.0.0.1:9090","external_ui_download_url":"https://example.com/evil.zip"}}}`},
		{"clash_api external_ui", `{"inbounds":[{"type":"vless","tag":"c","listen":"127.0.0.1","listen_port":8443}],"experimental":{"clash_api":{"external_controller":"127.0.0.1:9090","external_ui":"/var/lib/waygate-agent/ui"}}}`},
		{"cache_file path traversal", `{"inbounds":[{"type":"vless","tag":"c","listen":"127.0.0.1","listen_port":8443}],"experimental":{"cache_file":{"enabled":true,"path":"/etc/waygate-agent/pki/cache.db"}}}`},
		{"tls key_path in agent PKI", `{"inbounds":[{"type":"anytls","tag":"at","listen":"::","listen_port":443,"tls":{"enabled":true,"certificate_path":"/etc/waygate-agent/pki/node.crt","key_path":"/etc/waygate-agent/pki/node.key"}}]}`},
		{"log.output clobbers agent.json", `{"log":{"output":"/etc/waygate-agent/agent.json"},"inbounds":[{"type":"socks","tag":"s","listen":"127.0.0.1","listen_port":1080}]}`},
		{"log.output clobbers agent PKI key", `{"log":{"output":"/etc/waygate-agent/pki/agent.key"},"inbounds":[{"type":"socks","tag":"s","listen":"127.0.0.1","listen_port":1080}]}`},
		{"log.output clobbers state.json", `{"log":{"output":"/var/lib/waygate-agent/state.json"},"inbounds":[{"type":"socks","tag":"s","listen":"127.0.0.1","listen_port":1080}]}`},
		{"log.output clobbers managed ACME cert", `{"log":{"output":"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem"},"inbounds":[{"type":"socks","tag":"s","listen":"127.0.0.1","listen_port":1080}]}`},
		{"log.output non-string", `{"log":{"output":42},"inbounds":[{"type":"socks","tag":"s","listen":"127.0.0.1","listen_port":1080}]}`},
	}

	for _, tc := range rawBad {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.cfg)), core.ErrInvalidRawConfig)
		})
	}

	// Valid loopback socks + safe runtime cache_file path + managed ACME tls-certs path + stdout log pass.
	validRaw := `{
		"log": {"level": "warn", "output": "stdout"},
		"inbounds": [
			{"type":"socks","tag":"local-socks","listen":"127.0.0.1","listen_port":1080},
			{"type":"anytls","tag":"at","listen":"::","listen_port":443,"tls":{"enabled":true,"certificate_path":"/var/lib/waygate-agent/tls-certs/example.com/fullchain.pem","key_path":"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem"}}
		],
		"experimental": {
			"cache_file": {"enabled": true, "path": "/var/lib/waygate-agent/runtime/singbox/cache.db"}
		}
	}`
	require.NoError(t, drv.ValidateWireConfig([]byte(validRaw)))

	// Template mode also rejects log.output clobber paths while allowing stdout/stderr/safe log paths.
	managedDoc := map[string]any{
		"log":      map[string]any{"level": "warn"},
		"inbounds": []any{map[string]any{"type": "socks", "tag": "s", "listen": "127.0.0.1", "listen_port": 1080}},
	}
	for _, badTmpl := range []string{
		`{"log":{"output":"/etc/waygate-agent/agent.json"}}`,
		`{"log":{"output":"/etc/waygate-agent/pki/agent.key"}}`,
		`{"log":{"output":"/var/lib/waygate-agent/state.json"}}`,
		`{"log":{"output":"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem"}}`,
	} {
		_, err := driversingbox.MergeSingboxTemplateDoc(managedDoc, badTmpl, nil)
		require.ErrorIs(t, err, core.ErrInvalidTemplate, "singbox template %s must fail", badTmpl)
	}
	_, err := driversingbox.MergeSingboxTemplateDoc(managedDoc, `{"log":{"output":"stderr"}}`, nil)
	require.NoError(t, err)
	_, err = driversingbox.MergeSingboxTemplateDoc(managedDoc, `{"log":{"output":"/var/log/sing-box.log"}}`, nil)
	require.NoError(t, err)
}

func TestValidateLocalFilePathBlocksWaygatePKIAndAllowsManagedACME(t *testing.T) {
	t.Parallel()

	for _, blocked := range []string{
		"/etc/waygate-agent/pki/node.key",
		"/etc/waygate-agent/pki/node.crt",
		"/etc/waygate-agent/agent.json",
		"/etc/waygate/waygated.json",
		"/var/lib/waygate/master.key",
		"/var/lib/waygate-agent/state.json",
		"/var/lib/waygate-agent/runtime/xray/config.json",
		"/proc/self/environ",
		"/etc/shadow",
		"/root/.ssh/id_rsa",
	} {
		require.Error(t, topology.ValidateLocalFilePath(blocked, "tls_key_file"), "path %q must be blocked", blocked)
	}

	for _, allowed := range []string{
		"/var/lib/waygate-agent/tls-certs/example.com/fullchain.pem",
		"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem",
		"/etc/letsencrypt/live/example.com/fullchain.pem",
		"/etc/ssl/certs/node.pem",
	} {
		require.NoError(t, topology.ValidateLocalFilePath(allowed, "tls_cert_file"), "path %q must be allowed", allowed)
	}
}
