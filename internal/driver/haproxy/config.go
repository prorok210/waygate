package haproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	// SNIRoutingAuto enables SNI inspection only when >1 chain shares (node, port).
	SNIRoutingAuto = "auto"
	// SNIRoutingAlways always emits SNI inspection even for a single chain on a port.
	SNIRoutingAlways = "always"
	// SNIRoutingOff disables SNI routing (fails closed if multiple chains share a port).
	SNIRoutingOff = "off"

	defaultHAProxyListenPort       = 443
	defaultHAProxyMaxConn          = 4096
	defaultHAProxyTimeoutConnectMS = 5000
	defaultHAProxyTimeoutClientSec = 300
	defaultHAProxyTimeoutServerSec = 300
	defaultHAProxyTimeoutTunnelSec = 3600
)

// HAProxyCoreConfig represents the structured JSON configuration for HAProxy L4 nodes.
//
//nolint:revive // exported name preserved from internal/core schema extraction.
type HAProxyCoreConfig struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
}

// HAProxyTemplateOverrides defines the allowlisted JSON template overrides supported in template mode.
//
//nolint:revive // exported name preserved from internal/core schema extraction.
type HAProxyTemplateOverrides struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
	NbThread          int    `json:"nbthread,omitempty"`
	Retries           *int   `json:"retries,omitempty"`
	Balance           string `json:"balance,omitempty"`
	OptionRedispatch  *bool  `json:"option_redispatch,omitempty"`
}

// EffectiveBindIPv4 returns whether IPv4 frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv4() bool { return boolOrDefault(c.BindIPv4, true) }

// EffectiveBindIPv6 returns whether IPv6 v6only frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv6() bool { return boolOrDefault(c.BindIPv6, true) }

// EffectiveDefaultListenPort returns the default frontend listen port (default 443).
func (c HAProxyCoreConfig) EffectiveDefaultListenPort() int {
	return intOrDefault(c.DefaultListenPort, defaultHAProxyListenPort)
}

// EffectiveSNIRoutingMode returns the normalized SNI routing mode (default "auto").
func (c HAProxyCoreConfig) EffectiveSNIRoutingMode() string {
	if c.SNIRoutingMode == "" {
		return SNIRoutingAuto
	}
	return c.SNIRoutingMode
}

// EffectiveSendProxyV2 returns whether backend server lines emit send-proxy-v2 (default false).
func (c HAProxyCoreConfig) EffectiveSendProxyV2() bool { return boolOrDefault(c.SendProxyV2, false) }

// EffectiveTCPKA returns whether option tcpka is emitted (default true).
func (c HAProxyCoreConfig) EffectiveTCPKA() bool { return boolOrDefault(c.TCPKA, true) }

// EffectiveSpliceAuto returns whether option splice-auto is emitted (default true).
func (c HAProxyCoreConfig) EffectiveSpliceAuto() bool { return boolOrDefault(c.SpliceAuto, true) }

// EffectiveDontLogNull returns whether option dontlognull is emitted (default true).
func (c HAProxyCoreConfig) EffectiveDontLogNull() bool { return boolOrDefault(c.DontLogNull, true) }

// EffectiveTCPLog returns whether option tcplog is emitted (default false).
func (c HAProxyCoreConfig) EffectiveTCPLog() bool { return boolOrDefault(c.TCPLog, false) }

// EffectiveMaxConn returns global maxconn (default 4096).
func (c HAProxyCoreConfig) EffectiveMaxConn() int {
	return intOrDefault(c.MaxConn, defaultHAProxyMaxConn)
}

// EffectiveTimeoutConnectMS returns timeout connect in ms (default 5000).
func (c HAProxyCoreConfig) EffectiveTimeoutConnectMS() int {
	return intOrDefault(c.TimeoutConnectMS, defaultHAProxyTimeoutConnectMS)
}

// EffectiveTimeoutClientSec returns timeout client in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutClientSec() int {
	return intOrDefault(c.TimeoutClientSec, defaultHAProxyTimeoutClientSec)
}

// EffectiveTimeoutServerSec returns timeout server in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutServerSec() int {
	return intOrDefault(c.TimeoutServerSec, defaultHAProxyTimeoutServerSec)
}

// EffectiveTimeoutTunnelSec returns timeout tunnel in seconds (default 3600).
func (c HAProxyCoreConfig) EffectiveTimeoutTunnelSec() int {
	return intOrDefault(c.TimeoutTunnelSec, defaultHAProxyTimeoutTunnelSec)
}

// ParseHAProxyCoreConfig parses and validates HAProxyCoreConfig JSON.
func ParseHAProxyCoreConfig(rawJSON string) (HAProxyCoreConfig, error) {
	var cfg HAProxyCoreConfig
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed != "" && trimmed != "{}" {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return HAProxyCoreConfig{}, fmt.Errorf("core: invalid haproxy core_config_json: %w", err)
		}
		var trailing any
		if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
			return HAProxyCoreConfig{}, errors.New("core: haproxy core_config_json must be a single JSON object")
		}
	}
	if err := ValidateHAProxyCoreConfig(&cfg); err != nil {
		return HAProxyCoreConfig{}, err
	}
	return cfg, nil
}

// ValidateHAProxyCoreConfig validates and normalizes HAProxyCoreConfig bounds and modes.
func ValidateHAProxyCoreConfig(cfg *HAProxyCoreConfig) error {
	if !cfg.EffectiveBindIPv4() && !cfg.EffectiveBindIPv6() {
		return errors.New("core: haproxy must enable at least one of bind_ipv4 or bind_ipv6")
	}
	if cfg.DefaultListenPort < 0 || cfg.DefaultListenPort > 65535 {
		return fmt.Errorf("core: haproxy invalid default_listen_port %d", cfg.DefaultListenPort)
	}
	switch strings.ToLower(strings.TrimSpace(cfg.SNIRoutingMode)) {
	case "", SNIRoutingAuto:
		cfg.SNIRoutingMode = SNIRoutingAuto
	case SNIRoutingAlways:
		cfg.SNIRoutingMode = SNIRoutingAlways
	case SNIRoutingOff:
		cfg.SNIRoutingMode = SNIRoutingOff
	default:
		return fmt.Errorf("core: haproxy unsupported sni_routing_mode %q", cfg.SNIRoutingMode)
	}
	return ValidateHAProxyLimitsAndTimeouts(cfg)
}

// ValidateHAProxyLimitsAndTimeouts checks numeric bounds on HAProxy connection and timeout fields.
func ValidateHAProxyLimitsAndTimeouts(cfg *HAProxyCoreConfig) error {
	bounds := []struct {
		name string
		val  int
		max  int
	}{
		{"maxconn", cfg.MaxConn, 1_000_000},
		{"timeout_connect_ms", cfg.TimeoutConnectMS, 600_000},
		{"timeout_client_sec", cfg.TimeoutClientSec, 86_400},
		{"timeout_server_sec", cfg.TimeoutServerSec, 86_400},
		{"timeout_tunnel_sec", cfg.TimeoutTunnelSec, 86_400},
	}
	for _, b := range bounds {
		if b.val < 0 || b.val > b.max {
			return fmt.Errorf("core: haproxy invalid %s %d", b.name, b.val)
		}
	}
	return nil
}

func boolOrDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func intOrDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}
