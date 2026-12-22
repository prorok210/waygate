package core

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"
)

func TestHAProxyRawAllowlistBlocksExploitsAndAllowsValidTCP(t *testing.T) {
	t.Parallel()
	drv := NewHAProxyDriver()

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
    use_backend bk_main if sni_ok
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
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.cfg)), ErrInvalidRawConfig)
		})
	}
}

func TestXrayHardeningBlocksDangerousInboundsObservatoryAndPKIPaths(t *testing.T) {
	t.Parallel()
	drv := NewXrayDriver()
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
	}

	for _, tc := range rawBad {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.cfg)), ErrInvalidRawConfig)
		})
	}

	// Valid public burstObservatory destination passes in raw mode.
	validBurstRaw := `{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}],"burstObservatory":{"subjectSelector":["a"],"pingConfig":{"destination":"https://example.com/generate_204","interval":"30s"}}}`
	require.NoError(t, drv.ValidateWireConfig([]byte(validBurstRaw)))

	// Template mode rejects burstObservatory SSRF and PKI certFile, and rejects spoofed transit-wg on 0.0.0.0.
	baseNode := xray.NodeConfig{
		ID: 1, Name: "xr-hard", PublicIPv4: "198.51.100.5", WGIP: "10.250.0.5",
		RealityMode: xray.RealityModeSelfSteal, RealitySNI: "hard.example.com", CoverTLSPort: 9443,
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
		CoreType: CoreTypeXray, ConfigMode: ConfigModeTemplate, Enabled: true,
	}
	for _, tmpl := range []string{
		`{"burstObservatory":{"subjectSelector":["a"],"pingConfig":{"destination":"http://169.254.169.254/latest/meta-data"}}}`,
		`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"transit-wg","listen":"0.0.0.0","port":8444,"protocol":"vless","streamSettings":{"security":"none"}}]}`,
		`{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"},{"tag":"t","listen":"0.0.0.0","port":9444,"protocol":"vless","streamSettings":{"security":"tls","tlsSettings":{"certificates":[{"certificateFile":"/etc/waygate-agent/pki/node.crt","keyFile":"/etc/waygate-agent/pki/node.key"}]}}}]}`,
	} {
		n := baseNode
		n.ConfigTemplate = tmpl
		_, rerr := drv.Render(RenderContext{
			State:    xray.ClusterState{Nodes: []xray.NodeConfig{n}},
			NodeName: n.Name,
		})
		require.ErrorIs(t, rerr, ErrInvalidTemplate, "template %s should fail", tmpl)
	}
}

func TestSingboxHardeningBlocksTransitWGBypassClashUIAndPKIPaths(t *testing.T) {
	t.Parallel()
	drv := NewSingboxDriver()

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
	}

	for _, tc := range rawBad {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.cfg)), ErrInvalidRawConfig)
		})
	}

	// Valid loopback socks + safe runtime cache_file path + managed ACME tls-certs path pass.
	validRaw := `{
		"inbounds": [
			{"type":"socks","tag":"local-socks","listen":"127.0.0.1","listen_port":1080},
			{"type":"anytls","tag":"at","listen":"::","listen_port":443,"tls":{"enabled":true,"certificate_path":"/var/lib/waygate-agent/tls-certs/example.com/fullchain.pem","key_path":"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem"}}
		],
		"experimental": {
			"cache_file": {"enabled": true, "path": "/var/lib/waygate-agent/runtime/singbox/cache.db"}
		}
	}`
	require.NoError(t, drv.ValidateWireConfig([]byte(validRaw)))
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
		require.Error(t, xray.ValidateLocalFilePath(blocked, "tls_key_file"), "path %q must be blocked", blocked)
	}

	for _, allowed := range []string{
		"/var/lib/waygate-agent/tls-certs/example.com/fullchain.pem",
		"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem",
		"/etc/letsencrypt/live/example.com/fullchain.pem",
		"/etc/ssl/certs/node.pem",
	} {
		require.NoError(t, xray.ValidateLocalFilePath(allowed, "tls_cert_file"), "path %q must be allowed", allowed)
	}
}
