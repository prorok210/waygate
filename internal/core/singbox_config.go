package core

import "github.com/prorok210/waygate/internal/xray"

// SingboxCoreConfig represents the structured JSON configuration schema for sing-box nodes.
type SingboxCoreConfig = xray.SingboxCoreConfig

// SingboxInboundConfig configures a single client-facing sing-box inbound listener.
type SingboxInboundConfig = xray.SingboxInboundConfig

// ParseSingboxCoreConfig strictly decodes, normalizes, and validates a sing-box core_config_json payload.
func ParseSingboxCoreConfig(rawJSON string) (SingboxCoreConfig, error) {
	return xray.ParseSingboxCoreConfig(rawJSON)
}
