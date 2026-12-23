package xray_test

import (
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/xray"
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

func parseNodeCoreHints(n topology.NodeConfig) (topology.NodeHints, error) {
	return topology.ParseNodeCoreHintsWithResolver(n, driver.DefaultRegistry().NodeParserResolver())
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
