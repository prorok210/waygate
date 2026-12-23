package haproxy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

type rawHAProxyHints struct {
	DefaultListenPort int    `json:"default_listen_port"`
	SendProxyV2       *bool  `json:"send_proxy_v2"`
	SNIRoutingMode    string `json:"sni_routing_mode"`
}

func parseHAProxyCoreHints(n topology.NodeConfig) (topology.NodeHints, error) {
	hints := topology.NodeHints{
		CoreType:              topology.CoreTypeHAProxy,
		SecurityMode:          topology.SecurityModeReality,
		PrimaryInboundEnabled: true,
		Transit: topology.NodeTransitHints{
			SecurityMode: topology.SecurityModeReality,
		},
		HAProxy: topology.HAProxyNodeHints{
			DefaultPort:    topology.DefaultPublicPort,
			SNIRoutingMode: topology.SNIRoutingAuto,
		},
	}
	raw := strings.TrimSpace(n.CoreConfigJSON)
	if raw == "" || raw == "{}" {
		return hints, nil
	}
	var ha rawHAProxyHints
	if err := json.Unmarshal([]byte(raw), &ha); err != nil {
		return topology.NodeHints{}, fmt.Errorf("haproxy: node %q invalid haproxy core_config_json: %w", n.Name, err)
	}
	if ha.DefaultListenPort < 0 || ha.DefaultListenPort > 65535 {
		return topology.NodeHints{}, fmt.Errorf("haproxy: node %q invalid default_listen_port %d", n.Name, ha.DefaultListenPort)
	}
	if ha.DefaultListenPort > 0 {
		hints.HAProxy.DefaultPort = ha.DefaultListenPort
	}
	if ha.SendProxyV2 != nil {
		hints.HAProxy.SendProxyV2 = *ha.SendProxyV2
	}
	switch strings.ToLower(strings.TrimSpace(ha.SNIRoutingMode)) {
	case "", topology.SNIRoutingAuto:
		hints.HAProxy.SNIRoutingMode = topology.SNIRoutingAuto
	case topology.SNIRoutingAlways:
		hints.HAProxy.SNIRoutingMode = topology.SNIRoutingAlways
	case topology.SNIRoutingOff:
		hints.HAProxy.SNIRoutingMode = topology.SNIRoutingOff
	default:
		return topology.NodeHints{}, fmt.Errorf("haproxy: node %q unsupported sni_routing_mode %q", n.Name, ha.SNIRoutingMode)
	}
	return hints, nil
}

type topologyNodeParser struct{}

func (topologyNodeParser) ParseHints(n topology.NodeConfig) (topology.NodeHints, error) {
	return parseHAProxyCoreHints(n)
}

func (topologyNodeParser) ValidateNode(vn topology.CompiledNode) (topology.CompiledNode, error) {
	return vn, nil
}

// NewTopologyNodeParser returns the HAProxy CoreNodeParser for explicit injection
// into topology compilation without package init() registration.
func NewTopologyNodeParser() topology.CoreNodeParser {
	return topologyNodeParser{}
}

// NewParserResolver returns a topology.CoreNodeParserResolver resolving only CoreTypeHAProxy.
func NewParserResolver() topology.CoreNodeParserResolver {
	return func(coreType string) (topology.CoreNodeParser, bool) {
		if strings.EqualFold(strings.TrimSpace(coreType), topology.CoreTypeHAProxy) {
			return topologyNodeParser{}, true
		}
		return nil, false
	}
}

// TopologyNodeParser supplies the HAProxy CoreNodeParser via core.TopologyNodeParserProvider.
func (d *Driver) TopologyNodeParser() topology.CoreNodeParser {
	return topologyNodeParser{}
}
