package topology_test

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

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

func computeNodeChainRoutingSig(state topology.ClusterState, nodeName string) string {
	return topology.ComputeNodeChainRoutingSigWithOptions(state, nodeName, testCompileOpts(false))
}

func buildSubscriptionEndpointsFromChains(
	nodes []topology.NodeConfig,
	chains []topology.ChainConfig,
	bindings []topology.SubscriptionBinding,
) []topology.SubscriptionEndpoint {
	return topology.BuildSubscriptionEndpointsFromChainsWithResolver(nodes, chains, bindings, topology.SubscriptionOptions{}, driver.DefaultRegistry().NodeParserResolver())
}

func parseNodeCoreHints(n topology.NodeConfig) (topology.NodeHints, error) {
	return topology.ParseNodeCoreHintsWithResolver(n, driver.DefaultRegistry().NodeParserResolver())
}

func extractNodeManagedTLSSpecs(n topology.NodeConfig) ([]topology.ManagedTLSSpec, error) {
	return topology.ExtractNodeManagedTLSSpecsWithResolver(n, driver.DefaultRegistry().NodeParserResolver())
}

func genUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err, "rand.Read")
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func genRealityKey(t *testing.T) string {
	t.Helper()
	var b [32]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err, "rand.Read")
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func requireVLESSClients(t *testing.T, inb xray.InboundConfig) []topology.VLESSClient {
	t.Helper()
	settings, ok := inb.Settings.(xray.VLESSInboundSettings)
	require.Truef(t, ok, "inbound %q settings type = %T, want xray.VLESSInboundSettings", inb.Tag, inb.Settings)
	return settings.Clients
}

func requireMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.Truef(t, ok, "expected map[string]any, got %T", v)
	return m
}

func requireSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	require.Truef(t, ok, "expected []any, got %T", v)
	return s
}

func requireString(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	require.Truef(t, ok, "expected string, got %T", v)
	return s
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
