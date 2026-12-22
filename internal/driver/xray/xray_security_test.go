package xray_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestXrayDriverSecurityModesAndDownloadValidation(t *testing.T) {
	drv := driverxray.NewXrayDriver()

	// 1. Valid TLS + CDN + explicit XHTTP Split config normalizes cleanly.
	rawTLS := `{
		"security_mode": "TLS",
		"tls_cert_file": "/etc/ssl/certs/node.pem",
		"tls_key_file": "/etc/ssl/private/node.key",
		"tls_sni": "Origin.Example.COM",
		"tls_alpn": ["H2", "http/1.1", "h2"],
		"tls_reject_unknown_sni": true,
		"cdn_host": "Edge.Example.COM",
		"cdn_port": 443,
		"xhttp_host": "Origin.Example.COM",
		"xhttp_download": {
			"enabled": true,
			"target_mode": "explicit",
			"address": "DL.Example.COM",
			"port": 443,
			"security": "tls",
			"alpn": ["h2"]
		}
	}`
	norm, err := drv.NormalizeCoreConfig(rawTLS)
	require.NoError(t, err)
	var parsed core.XrayCoreConfig
	require.NoError(t, json.Unmarshal([]byte(norm), &parsed))
	assert.Equal(t, topology.SecurityModeTLS, parsed.SecurityMode)
	assert.Equal(t, "origin.example.com", parsed.TLSSNI)
	assert.Equal(t, []string{"h2", "http/1.1"}, parsed.TLSALPN)
	assert.Equal(t, "edge.example.com", parsed.CDNHost)
	assert.Equal(t, "origin.example.com", parsed.XHTTPHost)
	require.NotNil(t, parsed.XHTTPDownload)
	assert.Equal(t, "dl.example.com", parsed.XHTTPDownload.Address)

	// 2. Valid security_mode: "none" defaults none_listen_addr to 127.0.0.1.
	normNone, err := drv.NormalizeCoreConfig(`{"security_mode":"none","cdn_host":"edge.example.com"}`)
	require.NoError(t, err)
	var parsedNone core.XrayCoreConfig
	require.NoError(t, json.Unmarshal([]byte(normNone), &parsedNone))
	assert.Equal(t, topology.DefaultNoneListenAddr, parsedNone.NoneListenAddr)

	// 3. Invalid configs fail closed.
	bad := []string{
		`{"security_mode":"tls"}`,
		`{"security_mode":"tls","tls_cert_file":"relative.pem","tls_key_file":"/etc/a.key"}`,
		`{"security_mode":"none","none_listen_addr":"0.0.0.0"}`,
		`{"security_mode":"none","client_transport":"vision"}`,
		`{"cdn_host":"10.250.0.1"}`,
		`{"cdn_host":"100.64.0.1"}`,
		`{"cdn_host":"fd00:db8::1"}`,
		`{"client_transport":"ws","xhttp_download":{"enabled":true,"address":"dl.example.com","port":443,"security":"tls"}}`,
		`{"xhttp_download":{"enabled":true,"address":"127.0.0.1","port":443,"security":"tls","sni":"dl.example.com"}}`,
		`{"xhttp_download":{"enabled":true,"target_mode":"node","node_id":0}}`,
		`{"xhttp_download":{"enabled":true,"target_mode":"node","node_id":2,"address":"dl.example.com"}}`,
	}
	for _, cfg := range bad {
		_, normErr := drv.NormalizeCoreConfig(cfg)
		require.Errorf(t, normErr, "expected failure for %s", cfg)
	}
}

func TestXrayDriverPlaintextLoopbackAndInlineKeyRedaction(t *testing.T) {
	drv := driverxray.NewXrayDriver()

	// Public plaintext VLESS inbound (explicit security: "none") fails closed in raw mode.
	badRawPublicNone := `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door"},
			{"tag": "client", "listen": "0.0.0.0", "port": 80, "protocol": "vless", "streamSettings": {"network": "ws", "security": "none"}}
		]
	}`
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(badRawPublicNone)), core.ErrInvalidRawConfig)

	// Raw VLESS inbound without security on public bind fails closed even when empty tlsSettings is present.
	badRawOmittedSec := `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door"},
			{"tag": "client", "listen": "0.0.0.0", "port": 8080, "protocol": "vless"}
		]
	}`
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(badRawOmittedSec)), core.ErrInvalidRawConfig)

	badRawEmptyTLSSettings := `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door"},
			{"tag": "client", "listen": "0.0.0.0", "port": 8080, "protocol": "vless", "streamSettings": {"tlsSettings": {}}}
		]
	}`
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(badRawEmptyTLSSettings)), core.ErrInvalidRawConfig)

	// Template mode adding an unencrypted VLESS inbound on 0.0.0.0 without explicit security fails closed after merge.
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	tmplNode := topology.NodeConfig{
		ID:                1,
		Name:              "tmpl-guard",
		PublicIPv4:        "198.51.100.55",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "tmpl.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoreType:          core.CoreTypeXray,
		ConfigMode:        core.ConfigModeTemplate,
		ConfigTemplate: `{
			"inbounds": [
				{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door", "settings": {"address": "127.0.0.1"}},
				{"tag": "extra-plain", "listen": "0.0.0.0", "port": 8080, "protocol": "vless", "settings": {"clients": [], "decryption": "none"}}
			]
		}`,
		Enabled: true,
	}
	_, tmplErr := drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{tmplNode}},
		NodeName: tmplNode.Name,
	})
	require.ErrorIs(t, tmplErr, core.ErrInvalidTemplate)

	// Loopback plaintext VLESS inbound is allowed in raw mode; non-loopback transit-wg bypass is rejected.
	goodRaw := `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door"},
			{"tag": "client", "listen": "127.0.0.1", "port": 8443, "protocol": "vless", "streamSettings": {"network": "xhttp", "security": "none"}}
		]
	}`
	require.NoError(t, drv.ValidateWireConfig([]byte(goodRaw)))

	for _, badWGListen := range []string{"0.0.0.0", "::", "", "198.51.100.10", "10.250.0.2"} {
		badRawWG := `{
			"inbounds": [
				{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door"},
				{"tag": "transit-wg", "listen": "` + badWGListen + `", "port": 8444, "protocol": "vless", "streamSettings": {"network": "xhttp", "security": "none"}}
			]
		}`
		require.ErrorIs(t, drv.ValidateWireConfig([]byte(badRawWG)), core.ErrInvalidRawConfig, "transit-wg listen=%q must be rejected in raw mode", badWGListen)
	}

	// Inline TLS private key PEM lines are redacted while file paths stay readable.
	withInlineKey := `{
		"inbounds": [{
			"tag": "client",
			"streamSettings": {
				"security": "tls",
				"tlsSettings": {
					"certificates": [
						{"certificateFile": "/etc/ssl/a.crt", "keyFile": "/etc/ssl/a.key"},
						{"certificate": ["-----BEGIN CERTIFICATE-----"], "key": ["-----BEGIN PRIVATE KEY-----", "TOPSECRETKEYDATA"]}
					]
				}
			}
		}]
	}`
	redacted, err := driverxray.RedactXrayConfig([]byte(withInlineKey))
	require.NoError(t, err)
	assert.Contains(t, string(redacted), "/etc/ssl/a.key")
	assert.NotContains(t, string(redacted), "TOPSECRETKEYDATA")
	assert.Contains(t, string(redacted), core.RedactedSecretValue)
}

func TestCompileClusterHAProxyToTLSAndNone(t *testing.T) {
	reg := core.DefaultRegistry()

	haNode := topology.NodeConfig{
		ID:         1,
		Name:       "ha-edge",
		CoreType:   core.CoreTypeHAProxy,
		PublicIPv4: "198.51.100.1",
		Enabled:    true,
	}
	tlsNode := topology.NodeConfig{
		ID:             2,
		Name:           "xray-tls",
		CoreType:       core.CoreTypeXray,
		PublicIPv4:     "198.51.100.2",
		PublicDomain:   "fallback.example.com",
		CoreConfigJSON: `{"security_mode":"tls","tls_cert_file":"/etc/ssl/a.crt","tls_key_file":"/etc/ssl/a.key","tls_sni":"tls-sni.example.com"}`,
		Enabled:        true,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, tlsNode},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "ha-tls",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
	}

	g, err := core.CompileCluster(reg, state, false)
	require.NoError(t, err)
	edges := g.HAProxyEdgesByNodeID[1]
	require.Len(t, edges, 1)
	assert.Equal(t, "tls-sni.example.com", edges[0].DownstreamSNI)

	// HAProxy -> security_mode: "none" is rejected fail-closed.
	noneNode := tlsNode
	noneNode.CoreConfigJSON = `{"security_mode":"none"}`
	state.Nodes[1] = noneNode
	_, err = core.CompileCluster(reg, state, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `security_mode "none"`)
}
