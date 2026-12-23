package xray_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func testXrayNode(t *testing.T, id int64, name, ipv4, ipv6, wgip string) topology.NodeConfig {
	t.Helper()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	priv, pub := kp.PrivateKey, kp.PublicKey
	return topology.NodeConfig{
		ID:                id,
		Name:              name,
		PublicIPv4:        ipv4,
		PublicIPv6:        ipv6,
		WGIP:              wgip,
		RealityMode:       topology.RealityModeExternal,
		RealitySNI:        name + ".example.com",
		RealityDest:       "www.example.com:443",
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    "a1b2c3d4",
		CoreType:          core.CoreTypeXray,
		Enabled:           true,
	}
}

func testCompileOpts(requireGateways bool) topology.CompileOptions {
	return topology.CompileOptions{
		RequireGatewayConfig: requireGateways,
		ResolveNodeParser:    driver.DefaultRegistry().NodeParserResolver(),
	}
}

func BuildNodeConfig(state topology.ClusterState, nodeName string) (*xray.Config, error) {
	return xray.BuildNodeConfigWithOptions(state, nodeName, testCompileOpts(true))
}

func BuildNodeConfigWithOptions(state topology.ClusterState, nodeName string, opts topology.CompileOptions) (*xray.Config, error) {
	if opts.ResolveNodeParser == nil {
		opts.ResolveNodeParser = driver.DefaultRegistry().NodeParserResolver()
	}
	return xray.BuildNodeConfigWithOptions(state, nodeName, opts)
}

func BuildInboundUsers(state topology.ClusterState, nodeName string) ([]topology.InboundUserList, error) {
	return xray.BuildInboundUsersWithOptions(state, nodeName, testCompileOpts(false))
}

func GenerateNodeConfig(state topology.ClusterState, nodeName string) ([]byte, string, error) {
	return xray.GenerateNodeConfigWithOptions(state, nodeName, testCompileOpts(true))
}

func extractNodeManagedTLSSpecs(n topology.NodeConfig) ([]topology.ManagedTLSSpec, error) {
	return topology.ExtractNodeManagedTLSSpecsWithResolver(n, driver.DefaultRegistry().NodeParserResolver())
}

func nodeHasEnabledRealityInbound(n topology.NodeConfig) bool {
	return topology.NodeHasEnabledRealityInboundWithResolver(n, driver.DefaultRegistry().NodeParserResolver())
}

func collectNodeExternalRealityDests(n topology.NodeConfig) []string {
	return topology.CollectNodeExternalRealityDestsWithResolver(n, driver.DefaultRegistry().NodeParserResolver())
}

func computeNodeChainRoutingSig(state topology.ClusterState, nodeName string) string {
	return topology.ComputeNodeChainRoutingSigWithOptions(state, nodeName, testCompileOpts(false))
}

func buildSubscriptionEndpointsFromChains(
	nodes []topology.NodeConfig,
	chains []topology.ChainConfig,
	bindings []topology.SubscriptionBinding,
	opts topology.SubscriptionOptions,
) []topology.SubscriptionEndpoint {
	return topology.BuildSubscriptionEndpointsFromChainsWithResolver(nodes, chains, bindings, opts, driver.DefaultRegistry().NodeParserResolver())
}

func makeUniversalNode(t *testing.T, id int64, name, v4, v6 string) topology.NodeConfig {
	t.Helper()
	return topology.NodeConfig{
		ID:                id,
		Name:              name,
		PublicIPv4:        v4,
		PublicIPv6:        v6,
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        name + ".example.com",
		CoverTLSPort:      9443,
		DirectPort:        8443,
		TransitPort:       8444,
		RealityPrivateKey: genRealityKey(t),
		RealityPublicKey:  genRealityKey(t),
		RealityShortID:    "01020304",
		Enabled:           true,
	}
}

func inboundMap(cfg *xray.Config) map[string]xray.InboundConfig {
	out := make(map[string]xray.InboundConfig, len(cfg.Inbounds))
	for _, inb := range cfg.Inbounds {
		out[inb.Tag] = inb
	}
	return out
}

func outboundJSONMap(t *testing.T, cfg *xray.Config) map[string]map[string]any {
	t.Helper()
	out := make(map[string]map[string]any, len(cfg.Outbounds))
	for _, raw := range cfg.Outbounds {
		var m map[string]any
		require.NoError(t, json.Unmarshal(raw, &m))
		out[requireString(t, m["tag"])] = m
	}
	return out
}

func makeHAProxyTestNode(id int64, name, v4, v6, wgip string) topology.NodeConfig {
	return topology.NodeConfig{
		ID:             id,
		Name:           name,
		PublicIPv4:     v4,
		PublicIPv6:     v6,
		WGIP:           wgip,
		CoreType:       topology.CoreTypeHAProxy,
		CoreConfigJSON: `{"send_proxy_v2":true}`,
		Enabled:        true,
	}
}
