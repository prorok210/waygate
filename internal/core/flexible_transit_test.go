package core_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestXrayDriverFlexibleTransitProjectionAndValidation(t *testing.T) {
	t.Parallel()

	drv := driverxray.NewXrayDriver()
	n := topology.NodeConfig{
		ID: 1, Name: "node-1", Enabled: true, CoreType: core.CoreTypeXray,
		PublicIPv4: "198.51.100.10", PublicDomain: "node1.example.com",
		CoreConfigJSON: `{
			"transit_transport":"grpc",
			"transit_grpc_service_name":"EdgeTransit",
			"transit_security_mode":"tls",
			"transit_tls_cert_source":"managed_acme",
			"transit_tls_acme_challenge":"dns01",
			"transit_sni":"tr.node1.example.com",
			"transit_alpn":["h2"],
			"transit_cdn_host":"cdn.node1.example.com",
			"transit_cdn_port":8443
		}`,
	}
	require.NoError(t, drv.ValidateNode(core.NodeContext{Node: n}))

	cfg, err := driverxray.CoreConfigFromNode(n)
	require.NoError(t, err)
	assert.Equal(t, topology.TransitTransportGRPC, cfg.TransitTransport)
	assert.Equal(t, topology.SecurityModeTLS, cfg.TransitSecurityMode)

	target := n
	require.NoError(t, driverxray.ApplyXrayCoreConfigToNode(cfg, &target))
	assert.Equal(t, topology.TransitTransportXHTTP, target.TransitTransport, "DB transit_transport must project to DB-compatible value")

	// Reject port collision between transit_port and primary inbound port 443.
	badPort := n
	badPort.CoreConfigJSON = `{"transit_port":443,"transit_transport":"ws"}`
	err = drv.ValidateNode(core.NodeContext{Node: badPort})
	require.Error(t, err)
}

func TestSingboxXrayFlexibleTransitRenderInterop(t *testing.T) {
	t.Parallel()

	reg := driver.DefaultRegistry()
	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-entry", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.1", PublicDomain: "sb.example.com",
		RealitySNI: "sni.example.com", RealityDest: "cover.example.com:443",
		RealityPrivateKey: "sb-priv", RealityPublicKey: "sb-pub", RealityShortID: "01ab",
		CoverTLSPort:   9443,
		CoreConfigJSON: `{"client_inbounds":[{"tag":"vl-in","protocol":"vless","port":443,"transport":"vision","security_mode":"reality","reality_sni":"sni.example.com","reality_dest":"cover.example.com:443"}]}`,
	}
	xrayExit := topology.NodeConfig{
		ID: 2, Name: "xray-exit", Enabled: true, CoreType: core.CoreTypeXray,
		PublicDomain: "exit.example.com",
		CoreConfigJSON: `{
			"transit_transport":"ws",
			"transit_ws_path":"/tr-ws",
			"transit_ws_host":"ws.exit.example.com",
			"transit_security_mode":"none",
			"transit_cdn_host":"cdn.exit.example.com",
			"transit_cdn_port":443,
			"transit_sni":"cdn.exit.example.com",
			"transit_alpn":["http/1.1"]
		}`,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayExit},
		Chains: []topology.ChainConfig{{
			ID: 77, Name: "sb-ws-cdn", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "vl-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "77777777-7777-4777-8777-777777777777"},
			},
		}},
	}
	compiled, err := core.CompileCluster(reg, state, false)
	require.NoError(t, err)

	sbRendered, err := driversingbox.NewSingboxDriver().Render(core.RenderContext{State: state, NodeName: "sb-entry", Compiled: compiled, Registry: reg})
	require.NoError(t, err)
	wire := string(sbRendered.WireConfig)
	assert.Contains(t, wire, `"server": "cdn.exit.example.com"`)
	assert.Contains(t, wire, `"server_port": 443`)
	assert.Contains(t, wire, `"type": "ws"`)
	assert.Contains(t, wire, `"Host": "ws.exit.example.com"`)
	assert.Contains(t, wire, `"ipv4_only"`)

	xrayRendered, err := driverxray.NewXrayDriver().Render(core.RenderContext{State: state, NodeName: "xray-exit", Compiled: compiled, Registry: reg})
	require.NoError(t, err)
	assert.Contains(t, string(xrayRendered.WireConfig), `"listen": "127.0.0.1"`)
	assert.Contains(t, string(xrayRendered.WireConfig), `"security": "none"`)
}
