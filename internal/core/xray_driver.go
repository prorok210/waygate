package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

// XrayXMuxConfig configures XHTTP stream/connection multiplexing in XrayCoreConfig.
type XrayXMuxConfig struct {
	MaxConcurrency   string `json:"max_concurrency,omitempty"`
	MaxConnections   string `json:"max_connections,omitempty"`
	CMaxReuseTimes   string `json:"c_max_reuse_times,omitempty"`
	HMaxRequestTimes string `json:"h_max_request_times,omitempty"`
	HMaxReusableSecs string `json:"h_max_reusable_secs,omitempty"`
	HKeepAlivePeriod int64  `json:"h_keep_alive_period,omitempty"`
}

// XraySockoptConfig configures low-level socket options in XrayCoreConfig.
type XraySockoptConfig struct {
	TCPKeepAliveInterval *int  `json:"tcp_keep_alive_interval,omitempty"`
	TCPKeepAliveIdle     *int  `json:"tcp_keep_alive_idle,omitempty"`
	TCPFastOpen          *bool `json:"tcp_fast_open,omitempty"`
	AcceptProxyProtocol  *bool `json:"accept_proxy_protocol,omitempty"`
}

// XraySniffingConfig configures inbound sniffing in XrayCoreConfig.
type XraySniffingConfig struct {
	Enabled      string   `json:"enabled,omitempty"` // "auto" | "true" | "false"
	DestOverride []string `json:"dest_override,omitempty"`
	RouteOnly    *bool    `json:"route_only,omitempty"`
}

// XrayCoreConfig represents the structured JSON configuration schema for Xray nodes.
type XrayCoreConfig struct {
	ClientTransport         string                     `json:"client_transport,omitempty"`
	TransitTransport        string                     `json:"transit_transport,omitempty"`
	TransitSecurityMode     string                     `json:"transit_security_mode,omitempty"`
	TransitTLSCertSource    string                     `json:"transit_tls_cert_source,omitempty"`
	TransitTLSACMEChallenge string                     `json:"transit_tls_acme_challenge,omitempty"`
	TransitTLSCertFile      string                     `json:"transit_tls_cert_file,omitempty"`
	TransitTLSKeyFile       string                     `json:"transit_tls_key_file,omitempty"`
	TransitSNI              string                     `json:"transit_sni,omitempty"`
	TransitALPN             []string                   `json:"transit_alpn,omitempty"`
	TransitNoneListenAddr   string                     `json:"transit_none_listen_addr,omitempty"`
	TransitCDNHost          string                     `json:"transit_cdn_host,omitempty"`
	TransitCDNPort          int                        `json:"transit_cdn_port,omitempty"`
	TransitXHTTPPath        string                     `json:"transit_xhttp_path,omitempty"`
	TransitXHTTPMode        string                     `json:"transit_xhttp_mode,omitempty"`
	TransitXHTTPHost        string                     `json:"transit_xhttp_host,omitempty"`
	TransitWSPath           string                     `json:"transit_ws_path,omitempty"`
	TransitWSHost           string                     `json:"transit_ws_host,omitempty"`
	TransitGRPCServiceName  string                     `json:"transit_grpc_service_name,omitempty"`
	TransitHTTPUpgradePath  string                     `json:"transit_httpupgrade_path,omitempty"`
	TransitHTTPUpgradeHost  string                     `json:"transit_httpupgrade_host,omitempty"`
	SecurityMode            string                     `json:"security_mode,omitempty"`
	TLSCertSource           string                     `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge        string                     `json:"tls_acme_challenge,omitempty"`
	TLSCertFile             string                     `json:"tls_cert_file,omitempty"`
	TLSKeyFile              string                     `json:"tls_key_file,omitempty"`
	TLSSNI                  string                     `json:"tls_sni,omitempty"`
	TLSALPN                 []string                   `json:"tls_alpn,omitempty"`
	TLSRejectUnknownSNI     *bool                      `json:"tls_reject_unknown_sni,omitempty"`
	NoneListenAddr          string                     `json:"none_listen_addr,omitempty"`
	CDNHost                 string                     `json:"cdn_host,omitempty"`
	CDNPort                 int                        `json:"cdn_port,omitempty"`
	RealityMode             string                     `json:"reality_mode,omitempty"`
	RealitySNI              string                     `json:"reality_sni,omitempty"`
	RealityDest             string                     `json:"reality_dest,omitempty"`
	CoverTLSPort            int                        `json:"cover_tls_port,omitempty"`
	ExitSNIMux              *bool                      `json:"exit_sni_mux,omitempty"`
	DirectPort              int                        `json:"direct_port,omitempty"`
	TransitPort             int                        `json:"transit_port,omitempty"`
	ShortIDs                []string                   `json:"short_ids,omitempty"`
	ClientFingerprint       string                     `json:"client_fingerprint,omitempty"`
	SpiderX                 string                     `json:"spider_x,omitempty"`
	XHTTPPath               string                     `json:"xhttp_path,omitempty"`
	XHTTPMode               string                     `json:"xhttp_mode,omitempty"`
	XHTTPHost               string                     `json:"xhttp_host,omitempty"`
	XPaddingBytes           string                     `json:"x_padding_bytes,omitempty"`
	XHTTPDownload           *XrayXHTTPDownloadConfig   `json:"xhttp_download,omitempty"`
	XMux                    *XrayXMuxConfig            `json:"xmux,omitempty"`
	TransitXMux             *XrayXMuxConfig            `json:"transit_xmux,omitempty"`
	Sockopt                 *XraySockoptConfig         `json:"sockopt,omitempty"`
	DomainStrategy          string                     `json:"domain_strategy,omitempty"`
	Sniffing                *XraySniffingConfig        `json:"sniffing,omitempty"`
	BlockPrivateIPs         string                     `json:"block_private_ips,omitempty"`
	WSPath                  string                     `json:"ws_path,omitempty"`
	WSHost                  string                     `json:"ws_host,omitempty"`
	GRPCServiceName         string                     `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath         string                     `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost         string                     `json:"httpupgrade_host,omitempty"`
	PrimaryInboundEnabled   *bool                      `json:"primary_inbound_enabled,omitempty"`
	ClientInbounds          []XrayClientInboundConfig  `json:"client_inbounds,omitempty"`
	TransitInbounds         []XrayTransitInboundConfig `json:"transit_inbounds,omitempty"`
}

// EffectivePrimaryInboundEnabled reports whether the node's primary client inbound is enabled (nil defaults to true).
func (c XrayCoreConfig) EffectivePrimaryInboundEnabled() bool {
	return c.PrimaryInboundEnabled == nil || *c.PrimaryInboundEnabled
}

// XrayDriver implements CoreDriver for Xray-core VLESS/REALITY nodes.
type XrayDriver struct{}

// NewXrayDriver constructs an XrayDriver.
func NewXrayDriver() *XrayDriver {
	return &XrayDriver{}
}

// Spec returns the static CoreSpec for XrayDriver.
func (d *XrayDriver) Spec() CoreSpec {
	return CoreSpec{
		Type:           CoreTypeXray,
		DisplayName:    "Xray (VLESS)",
		ConfigFormat:   FormatJSON,
		TemplateFormat: FormatJSON,
		Capabilities: CoreCapabilities{
			SupportsClientTermination: true,
			SupportsL4Passthrough:     false,
			SupportsLiveUserSync:      true,
			SupportsTrafficStats:      true,
			SupportsGracefulReload:    false,
			SupportsRawTemplate:       true,
		},
	}
}

// NormalizeCoreConfig parses, validates, and canonically serializes XrayCoreConfig JSON.
func (d *XrayDriver) NormalizeCoreConfig(rawJSON string) (string, error) {
	cfg, err := parseAndValidateXrayCoreConfig(rawJSON)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("core: marshal xray core config: %w", err)
	}
	return string(b), nil
}

// ValidateNode validates a NodeContext configured with core_type "xray".
func (d *XrayDriver) ValidateNode(nc NodeContext) error {
	if nc.EffectiveCoreType() != CoreTypeXray {
		return fmt.Errorf("core: xray driver cannot validate core_type %q", nc.EffectiveCoreType())
	}
	mode, err := normalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return err
	}
	n := nc.NormalizedNode()
	if _, err := XrayCoreConfigFromNode(n); err != nil {
		return err
	}
	if _, err := xray.ExtractNodeManagedTLSSpecs(n); err != nil {
		return err
	}
	if mode == ConfigModeTemplate {
		if _, err := parseJSONObjectStrict(nc.EffectiveConfigTemplate(), MaxTemplateBytes, ErrInvalidTemplate); err != nil {
			return err
		}
	}
	if mode == ConfigModeRaw {
		if err := d.ValidateWireConfig([]byte(nc.EffectiveConfigTemplate())); err != nil {
			return err
		}
	}
	return nil
}

// ManagedTLSSpecs returns deduplicated managed ACME TLS certificate specs declared on an Xray node.
func (d *XrayDriver) ManagedTLSSpecs(nc NodeContext) ([]ManagedTLSCertSpec, error) {
	if nc.EffectiveCoreType() != CoreTypeXray {
		return nil, fmt.Errorf("core: xray driver cannot inspect core_type %q", nc.EffectiveCoreType())
	}
	specs, err := xray.ExtractNodeManagedTLSSpecs(nc.NormalizedNode())
	if err != nil {
		return nil, err
	}
	out := make([]ManagedTLSCertSpec, 0, len(specs))
	for _, spec := range specs {
		out = append(out, ManagedTLSCertSpec{
			Domain:        spec.Domain,
			ChallengeType: spec.ChallengeType,
			CDNPort:       spec.CDNPort,
		})
	}
	return out, nil
}

// ValidateWireConfig validates raw Xray JSON bytes fail-closed (size, JSON syntax, api inbound, dialerProxy graph).
func (d *XrayDriver) ValidateWireConfig(raw []byte) error {
	obj, err := parseJSONObjectStrict(string(raw), MaxRawConfigBytes, ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	return validateRawXrayStructure(obj)
}

// Render builds Xray wire configuration in managed, template, or raw mode with redaction and hashes.
func (d *XrayDriver) Render(ctx RenderContext) (RenderedConfig, error) {
	state, nc, err := prepareXrayRenderState(ctx)
	if err != nil {
		return RenderedConfig{}, err
	}
	mode, err := normalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return RenderedConfig{}, err
	}

	if mode == ConfigModeRaw {
		return d.renderRawMode(nc.EffectiveConfigTemplate())
	}

	managedCfg, err := xray.BuildNodeConfig(state, nc.Node.Name)
	if err != nil {
		return RenderedConfig{}, err
	}

	var wire []byte
	var structHash string
	if mode == ConfigModeTemplate {
		wire, structHash, err = renderXrayTemplateMode(managedCfg, nc.EffectiveConfigTemplate())
	} else {
		wire, structHash, err = renderXrayManagedMode(managedCfg)
	}
	if err != nil {
		return RenderedConfig{}, err
	}

	redacted, err := RedactXrayConfig(wire)
	if err != nil {
		return RenderedConfig{}, err
	}
	return RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           sha256Hex(wire),
		StructuralHash:     structHash,
		Format:             FormatJSON,
	}, nil
}

func (d *XrayDriver) renderRawMode(rawText string) (RenderedConfig, error) {
	if err := d.ValidateWireConfig([]byte(rawText)); err != nil {
		return RenderedConfig{}, err
	}
	var canonical any
	if err := json.Unmarshal([]byte(rawText), &canonical); err != nil {
		return RenderedConfig{}, fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
	}
	wire, err := json.MarshalIndent(canonical, "", "  ")
	if err != nil {
		return RenderedConfig{}, fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
	}
	wire = append(wire, '\n')
	redacted, err := RedactXrayConfig(wire)
	if err != nil {
		return RenderedConfig{}, err
	}
	structHash := computeRawXrayStructuralHash(wire)
	return RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           sha256Hex(wire),
		StructuralHash:     structHash,
		Format:             FormatJSON,
	}, nil
}

func prepareXrayRenderState(ctx RenderContext) (xray.ClusterState, NodeContext, error) {
	state := ctx.State
	nodes := make([]xray.NodeConfig, len(state.Nodes))
	copy(nodes, state.Nodes)
	var targetNC NodeContext
	found := false

	for i := range nodes {
		nc := NodeContextFromNode(nodes[i])
		if ctx.Nodes != nil {
			if override, ok := ctx.Nodes[nodes[i].ID]; ok {
				nc = override
			}
		}
		n := nc.NormalizedNode()
		if n.CoreType == CoreTypeXray {
			cfg, err := XrayCoreConfigFromNode(n)
			if err != nil {
				return xray.ClusterState{}, NodeContext{}, err
			}
			if err := ApplyXrayCoreConfigToNode(cfg, &n); err != nil {
				return xray.ClusterState{}, NodeContext{}, err
			}
		}
		nodes[i] = n
		if n.Name == ctx.NodeName {
			targetNC = nc
			targetNC.Node = n
			found = true
		}
	}
	if !found {
		return xray.ClusterState{}, NodeContext{}, fmt.Errorf("core: node %q not found in cluster state", ctx.NodeName)
	}
	if targetNC.EffectiveCoreType() != CoreTypeXray {
		return xray.ClusterState{}, NodeContext{}, fmt.Errorf("core: xray driver cannot render core_type %q", targetNC.EffectiveCoreType())
	}
	state.Nodes = nodes
	return state, targetNC, nil
}

// XrayCoreConfigFromNode builds a normalized XrayCoreConfig by merging legacy xray.NodeConfig
// fields with any explicit settings in n.CoreConfigJSON.
func XrayCoreConfigFromNode(n xray.NodeConfig) (XrayCoreConfig, error) {
	cfg, err := parseAndValidateXrayCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return XrayCoreConfig{}, err
	}
	if err := syncCoreTransportsAndReality(&cfg, n); err != nil {
		return XrayCoreConfig{}, err
	}
	if err := syncCorePolicyAndTuning(&cfg, n); err != nil {
		return XrayCoreConfig{}, err
	}
	if err := validateXrayInboundPortConflicts(&cfg); err != nil {
		return XrayCoreConfig{}, err
	}
	if err := validateXrayTransitInboundPortConflictsPostMerge(&cfg); err != nil {
		return XrayCoreConfig{}, err
	}
	return cfg, nil
}

func syncCoreTransportsAndReality(cfg *XrayCoreConfig, n xray.NodeConfig) error {
	if cfg.ClientTransport == "" {
		if n.ClientTransport != "" {
			ct, err := xray.NormalizeCoreClientTransport(n.ClientTransport)
			if err != nil {
				return err
			}
			cfg.ClientTransport = ct
		} else {
			cfg.ClientTransport = xray.ClientTransportXHTTP
		}
	}
	if cfg.TransitTransport == "" {
		if n.TransitTransport != "" {
			tt, err := xray.NormalizeCoreTransitTransport(n.TransitTransport)
			if err != nil {
				return err
			}
			cfg.TransitTransport = tt
		} else {
			cfg.TransitTransport = xray.TransitTransportXHTTP
		}
	}
	if err := syncCoreSecurityDefaults(cfg); err != nil {
		return err
	}
	cfg.RealityMode = firstNonEmpty(cfg.RealityMode, n.RealityMode, xray.RealityModeSelfSteal)
	cfg.RealitySNI = firstNonEmpty(cfg.RealitySNI, n.RealitySNI, "")
	cfg.RealityDest = firstNonEmpty(cfg.RealityDest, n.RealityDest, "")
	if cfg.CoverTLSPort == 0 {
		cfg.CoverTLSPort = n.CoverTLSPort
	}
	if cfg.ExitSNIMux == nil {
		v := n.ExitSNIMux
		cfg.ExitSNIMux = &v
	}
	if cfg.DirectPort == 0 {
		cfg.DirectPort = n.DirectPort
	}
	if cfg.TransitPort == 0 {
		cfg.TransitPort = n.TransitPort
	}
	if len(cfg.ShortIDs) == 0 && n.RealityShortID != "" {
		cfg.ShortIDs = []string{n.RealityShortID}
	}
	cfg.ClientFingerprint = firstNonEmpty(cfg.ClientFingerprint, strings.ToLower(n.Fingerprint), xray.DefaultFingerprint)
	cfg.SpiderX = firstNonEmpty(cfg.SpiderX, n.SpiderX, xray.DefaultSpiderX)
	cfg.XHTTPPath = firstNonEmpty(cfg.XHTTPPath, xray.DefaultXHTTPPath, "")
	cfg.XHTTPMode = firstNonEmpty(cfg.XHTTPMode, xray.DefaultXHTTPMode, "")
	cfg.XPaddingBytes = firstNonEmpty(cfg.XPaddingBytes, xray.DefaultXPaddingBytes, "")
	return nil
}

func syncCorePolicyAndTuning(cfg *XrayCoreConfig, n xray.NodeConfig) error {
	if cfg.DomainStrategy == "" {
		ds, err := xray.NormalizeDomainStrategy(n.DomainStrategy)
		if err != nil {
			return err
		}
		cfg.DomainStrategy = ds
	}
	syncSniffingFromLegacy(cfg, n)
	if cfg.BlockPrivateIPs == "" {
		bpi, err := normalizeCoreToggle(n.BlockPrivateIPs, "block_private_ips")
		if err != nil {
			return err
		}
		cfg.BlockPrivateIPs = bpi
	}
	if cfg.TransitXMux == nil && n.TransitXHTTPXMux != nil {
		cfg.TransitXMux = toCoreXMux(n.TransitXHTTPXMux)
	}
	if n.TransitTCPKeepAliveInterval != nil {
		if cfg.Sockopt == nil {
			cfg.Sockopt = &XraySockoptConfig{}
		}
		if cfg.Sockopt.TCPKeepAliveInterval == nil {
			v := *n.TransitTCPKeepAliveInterval
			cfg.Sockopt.TCPKeepAliveInterval = &v
		}
	}
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func syncSniffingFromLegacy(cfg *XrayCoreConfig, n xray.NodeConfig) {
	if cfg.Sniffing == nil {
		cfg.Sniffing = &XraySniffingConfig{}
	}
	if cfg.Sniffing.Enabled == "" {
		sm, err := normalizeCoreToggle(n.SniffingMode, "sniffing.enabled")
		if err == nil {
			cfg.Sniffing.Enabled = sm
		} else {
			cfg.Sniffing.Enabled = xray.SniffingModeAuto
		}
	}
	if len(cfg.Sniffing.DestOverride) == 0 && len(n.SniffingDestOverride) > 0 {
		cfg.Sniffing.DestOverride = append([]string(nil), n.SniffingDestOverride...)
	}
	if cfg.Sniffing.RouteOnly == nil && n.SniffingRouteOnly {
		v := true
		cfg.Sniffing.RouteOnly = &v
	}
}

// ApplyXrayCoreConfigToNode writes XrayCoreConfig values back onto legacy xray.NodeConfig
// fields and updates n.CoreConfigJSON canonically.
func ApplyXrayCoreConfigToNode(cfg XrayCoreConfig, n *xray.NodeConfig) error {
	if n == nil {
		return errors.New("core: target node is nil")
	}
	if err := validateXrayCoreConfig(&cfg); err != nil {
		return err
	}
	applyBasicXrayFields(cfg, n)
	applyAdvancedXrayFields(cfg, n)

	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("core: marshal xray core config: %w", err)
	}
	n.CoreConfigJSON = string(raw)
	return nil
}

func applyBasicXrayFields(cfg XrayCoreConfig, n *xray.NodeConfig) {
	n.CoreType = CoreTypeXray
	switch cfg.ClientTransport {
	case "", xray.ClientTransportXHTTP:
		n.ClientTransport = xray.ClientTransportXHTTP
	case xray.ClientTransportVision:
		n.ClientTransport = xray.ClientTransportVision
	default:
		n.ClientTransport = xray.ClientTransportXHTTP
	}
	switch cfg.TransitTransport {
	case "":
		if n.TransitTransport == "" {
			n.TransitTransport = xray.TransitTransportXHTTP
		}
	case xray.TransitTransportVision:
		n.TransitTransport = xray.TransitTransportVision
	default:
		n.TransitTransport = xray.TransitTransportXHTTP
	}
	n.RealityMode = firstNonEmpty(cfg.RealityMode, n.RealityMode)
	n.RealitySNI = firstNonEmpty(cfg.RealitySNI, n.RealitySNI)
	n.RealityDest = firstNonEmpty(cfg.RealityDest, n.RealityDest)
	if cfg.CoverTLSPort > 0 {
		n.CoverTLSPort = cfg.CoverTLSPort
	}
	if cfg.ExitSNIMux != nil {
		n.ExitSNIMux = *cfg.ExitSNIMux
	}
	if cfg.DirectPort > 0 {
		n.DirectPort = cfg.DirectPort
	}
	if cfg.TransitPort > 0 {
		n.TransitPort = cfg.TransitPort
	}
	if len(cfg.ShortIDs) > 0 {
		n.RealityShortID = cfg.ShortIDs[0]
	}
}

func applyAdvancedXrayFields(cfg XrayCoreConfig, n *xray.NodeConfig) {
	n.Fingerprint = firstNonEmpty(cfg.ClientFingerprint, n.Fingerprint)
	n.SpiderX = firstNonEmpty(cfg.SpiderX, n.SpiderX)
	n.DomainStrategy = firstNonEmpty(cfg.DomainStrategy, n.DomainStrategy)
	n.BlockPrivateIPs = firstNonEmpty(cfg.BlockPrivateIPs, n.BlockPrivateIPs)
	if cfg.Sniffing != nil {
		n.SniffingMode = firstNonEmpty(cfg.Sniffing.Enabled, n.SniffingMode)
		if len(cfg.Sniffing.DestOverride) > 0 {
			n.SniffingDestOverride = append([]string(nil), cfg.Sniffing.DestOverride...)
		}
		if cfg.Sniffing.RouteOnly != nil {
			n.SniffingRouteOnly = *cfg.Sniffing.RouteOnly
		}
	}
	if cfg.TransitXMux != nil {
		n.TransitXHTTPXMux = fromCoreXMux(cfg.TransitXMux)
	}
	if cfg.Sockopt != nil && cfg.Sockopt.TCPKeepAliveInterval != nil {
		v := *cfg.Sockopt.TCPKeepAliveInterval
		n.TransitTCPKeepAliveInterval = &v
	}
}

// SyncXrayNodeConfig performs a bidirectional sync between n's legacy fields and n.CoreConfigJSON.
func SyncXrayNodeConfig(n *xray.NodeConfig) (XrayCoreConfig, error) {
	if n == nil {
		return XrayCoreConfig{}, errors.New("core: target node is nil")
	}
	cfg, err := XrayCoreConfigFromNode(*n)
	if err != nil {
		return XrayCoreConfig{}, err
	}
	if err := ApplyXrayCoreConfigToNode(cfg, n); err != nil {
		return XrayCoreConfig{}, err
	}
	return cfg, nil
}

func parseAndValidateXrayCoreConfig(rawJSON string) (XrayCoreConfig, error) {
	var cfg XrayCoreConfig
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed != "" && trimmed != "{}" {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return XrayCoreConfig{}, fmt.Errorf("core: invalid xray core_config_json: %w", err)
		}
		var trailing any
		if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
			return XrayCoreConfig{}, errors.New("core: xray core_config_json must be a single JSON object")
		}
	}
	if err := validateXrayCoreConfig(&cfg); err != nil {
		return XrayCoreConfig{}, err
	}
	return cfg, nil
}

func validateXrayCoreConfig(cfg *XrayCoreConfig) error {
	if err := validateXrayCoreTransportAndReality(cfg); err != nil {
		return err
	}
	if err := validateXrayCoreSecurityAndDownload(cfg); err != nil {
		return err
	}
	if err := validateXrayCoreClientInbounds(cfg); err != nil {
		return err
	}
	if err := validateXrayCoreTransitInbounds(cfg); err != nil {
		return err
	}
	return validateXrayCoreTuning(cfg)
}

func validateXrayCoreTransportAndReality(cfg *XrayCoreConfig) error {
	if cfg.ClientTransport != "" {
		ct, err := xray.NormalizeCoreClientTransport(cfg.ClientTransport)
		if err != nil {
			return err
		}
		cfg.ClientTransport = ct
	}
	if cfg.TransitTransport != "" {
		tt, err := xray.NormalizeCoreTransitTransport(cfg.TransitTransport)
		if err != nil {
			return err
		}
		cfg.TransitTransport = tt
	}
	if cfg.RealityMode != "" && cfg.RealityMode != xray.RealityModeSelfSteal && cfg.RealityMode != xray.RealityModeExternal {
		return fmt.Errorf("core: invalid reality_mode %q", cfg.RealityMode)
	}
	if cfg.RealitySNI != "" {
		if err := xray.ValidateSNI(cfg.RealitySNI); err != nil {
			return err
		}
	}
	if cfg.RealityDest != "" {
		if err := xray.ValidateExternalDest(cfg.RealityDest, nil); err != nil {
			return err
		}
	}
	return validateXrayCorePortsAndShortIDs(cfg)
}

func validateXrayCorePortsAndShortIDs(cfg *XrayCoreConfig) error {
	for _, port := range []struct {
		name string
		val  int
	}{
		{"cover_tls_port", cfg.CoverTLSPort},
		{"direct_port", cfg.DirectPort},
		{"transit_port", cfg.TransitPort},
	} {
		if port.val < 0 || port.val > 65535 {
			return fmt.Errorf("core: invalid %s %d", port.name, port.val)
		}
	}
	for _, sid := range cfg.ShortIDs {
		if err := xray.ValidateShortID(sid); err != nil {
			return err
		}
	}
	return nil
}

func validateXrayCoreTuning(cfg *XrayCoreConfig) error {
	if cfg.ClientFingerprint != "" {
		fp, err := xray.NormalizeFingerprint(cfg.ClientFingerprint)
		if err != nil {
			return err
		}
		cfg.ClientFingerprint = fp
	}
	if cfg.SpiderX != "" {
		spx, err := xray.NormalizeSpiderX(cfg.SpiderX)
		if err != nil {
			return err
		}
		cfg.SpiderX = spx
	}
	if cfg.XMux != nil {
		if _, err := xray.NormalizeXHTTPXMux(fromCoreXMux(cfg.XMux)); err != nil {
			return err
		}
	}
	if cfg.TransitXMux != nil {
		if _, err := xray.NormalizeXHTTPXMux(fromCoreXMux(cfg.TransitXMux)); err != nil {
			return err
		}
	}
	if cfg.Sockopt != nil {
		if err := xray.ValidateTransitTCPKeepAliveInterval(cfg.Sockopt.TCPKeepAliveInterval); err != nil {
			return err
		}
		if cfg.Sockopt.TCPKeepAliveIdle != nil && (*cfg.Sockopt.TCPKeepAliveIdle < 0 || *cfg.Sockopt.TCPKeepAliveIdle > 86_400) {
			return fmt.Errorf("core: invalid tcp_keep_alive_idle %d", *cfg.Sockopt.TCPKeepAliveIdle)
		}
	}
	return validateXrayCorePolicy(cfg)
}

func validateXrayCorePolicy(cfg *XrayCoreConfig) error {
	if cfg.DomainStrategy != "" {
		ds, err := xray.NormalizeDomainStrategy(cfg.DomainStrategy)
		if err != nil {
			return err
		}
		cfg.DomainStrategy = ds
	}
	if cfg.Sniffing != nil {
		if cfg.Sniffing.Enabled != "" {
			sm, err := normalizeCoreToggle(cfg.Sniffing.Enabled, "sniffing.enabled")
			if err != nil {
				return err
			}
			cfg.Sniffing.Enabled = sm
		}
		if len(cfg.Sniffing.DestOverride) > 0 {
			sdo, err := xray.NormalizeSniffingDestOverride(cfg.Sniffing.DestOverride)
			if err != nil {
				return err
			}
			cfg.Sniffing.DestOverride = sdo
		}
	}
	if cfg.BlockPrivateIPs != "" {
		bpi, err := normalizeCoreToggle(cfg.BlockPrivateIPs, "block_private_ips")
		if err != nil {
			return err
		}
		cfg.BlockPrivateIPs = bpi
	}
	return nil
}

func normalizeCoreToggle(val, fieldName string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", xray.SniffingModeAuto:
		return xray.SniffingModeAuto, nil
	case xray.SniffingModeTrue, xray.SniffingModeOn:
		return xray.SniffingModeTrue, nil
	case xray.SniffingModeFalse, xray.SniffingModeOff:
		return xray.SniffingModeFalse, nil
	default:
		return "", fmt.Errorf("core: unsupported %s %q (allowed: auto, true, false)", fieldName, val)
	}
}

func toCoreXMux(s *xray.XHTTPXMuxSettings) *XrayXMuxConfig {
	if s == nil {
		return nil
	}
	return &XrayXMuxConfig{
		MaxConcurrency:   s.MaxConcurrency,
		MaxConnections:   s.MaxConnections,
		CMaxReuseTimes:   s.CMaxReuseTimes,
		HMaxRequestTimes: s.HMaxRequestTimes,
		HMaxReusableSecs: s.HMaxReusableSecs,
		HKeepAlivePeriod: s.HKeepAlivePeriod,
	}
}

func fromCoreXMux(c *XrayXMuxConfig) *xray.XHTTPXMuxSettings {
	if c == nil {
		return nil
	}
	return &xray.XHTTPXMuxSettings{
		MaxConcurrency:   c.MaxConcurrency,
		MaxConnections:   c.MaxConnections,
		CMaxReuseTimes:   c.CMaxReuseTimes,
		HMaxRequestTimes: c.HMaxRequestTimes,
		HMaxReusableSecs: c.HMaxReusableSecs,
		HKeepAlivePeriod: c.HKeepAlivePeriod,
	}
}

func renderXrayManagedMode(cfg *xray.Config) ([]byte, string, error) {
	wire, err := xray.MarshalDeterministic(cfg)
	if err != nil {
		return nil, "", err
	}
	structCfg := *cfg
	structCfg.Inbounds = stripLiveClientsFromInbounds(cfg.Inbounds)
	structRaw, err := xray.MarshalDeterministic(&structCfg)
	if err != nil {
		return nil, "", err
	}
	return wire, sha256Hex(structRaw), nil
}

func stripLiveClientsFromInbounds(inbounds []xray.InboundConfig) []xray.InboundConfig {
	out := make([]xray.InboundConfig, len(inbounds))
	for i, inb := range inbounds {
		if isLiveClientInboundTag(inb.Tag) {
			switch st := inb.Settings.(type) {
			case xray.VLESSInboundSettings:
				st.Clients = []xray.VLESSClient{}
				inb.Settings = st
			case *xray.VLESSInboundSettings:
				if st != nil {
					copied := *st
					copied.Clients = []xray.VLESSClient{}
					inb.Settings = &copied
				}
			}
		}
		out[i] = inb
	}
	return out
}

func isLiveClientInboundTag(tag string) bool {
	lower := strings.ToLower(strings.TrimSpace(tag))
	if lower == "api" || lower == "transit" || strings.HasPrefix(lower, "transit-") {
		return false
	}
	return lower == "client" || strings.HasPrefix(lower, "client-")
}

func renderXrayTemplateMode(managed *xray.Config, templateText string) ([]byte, string, error) {
	tmplObj, err := parseJSONObjectStrict(templateText, MaxTemplateBytes, ErrInvalidTemplate)
	if err != nil {
		return nil, "", err
	}
	managedBytes, err := xray.MarshalDeterministic(managed)
	if err != nil {
		return nil, "", err
	}
	var managedObj map[string]any
	if err := json.Unmarshal(managedBytes, &managedObj); err != nil {
		return nil, "", err
	}

	if err := validateXrayTemplateSafety(tmplObj, managed); err != nil {
		return nil, "", err
	}

	merged := mergeXrayTemplateObjects(tmplObj, managedObj, managed)
	allowedWGListen := collectManagedWGTransitListens(managed)
	for _, inb := range sliceOfMaps(merged["inbounds"]) {
		if err := validateNonLoopbackDangerousXrayInbound(inb, ErrInvalidTemplate); err != nil {
			return nil, "", err
		}
		if err := validatePlaintextVLESSInboundLoopback(inb, true, allowedWGListen, ErrInvalidTemplate); err != nil {
			return nil, "", err
		}
		if err := validateXrayInboundTLSCertPaths(inb, ErrInvalidTemplate); err != nil {
			return nil, "", err
		}
	}
	if err := validateMergedTemplateInboundBinds(merged); err != nil {
		return nil, "", err
	}
	if err := validateMergedOutboundsGraph(merged); err != nil {
		return nil, "", err
	}

	wire, err := marshalJSONDeterministic(merged)
	if err != nil {
		return nil, "", err
	}

	structObj := cloneJSONMap(merged)
	stripLiveClientsInMap(structObj)
	structRaw, err := marshalJSONDeterministic(structObj)
	if err != nil {
		return nil, "", err
	}
	return wire, sha256Hex(structRaw), nil
}

func validateXrayTemplateSafety(tmplObj map[string]any, managed *xray.Config) error {
	if err := validateXrayLogSection(tmplObj, ErrInvalidTemplate); err != nil {
		return err
	}
	if err := validateTemplateAPISection(tmplObj); err != nil {
		return err
	}
	if inbVal, hasInb := tmplObj["inbounds"]; hasInb {
		inbList, ok := inbVal.([]any)
		if !ok || len(inbList) == 0 {
			return fmt.Errorf("%w: template inbounds cannot be empty or remove api inbound", ErrInvalidTemplate)
		}
		if err := validateTemplateInbounds(inbList, managed); err != nil {
			return err
		}
	}
	if err := validateTemplateObservatorySection(tmplObj, managed); err != nil {
		return err
	}
	return validateTemplateRoutingSection(tmplObj)
}

func validateTemplateObservatorySection(tmplObj map[string]any, managed *xray.Config) error {
	if burstVal, hasBurst := tmplObj["burstObservatory"]; hasBurst {
		burstMap, ok := burstVal.(map[string]any)
		if !ok || burstMap == nil {
			return fmt.Errorf("%w: burstObservatory must be a JSON object", ErrInvalidTemplate)
		}
		if managed != nil && managed.Observatory != nil {
			return fmt.Errorf("%w: template burstObservatory conflicts with managed observatory required by prefer transit", ErrInvalidTemplate)
		}
		if err := validateBurstObservatoryFields(burstMap, ErrInvalidTemplate); err != nil {
			return err
		}
	}
	obsVal, hasObs := tmplObj["observatory"]
	if !hasObs {
		return nil
	}
	obsMap, ok := obsVal.(map[string]any)
	if !ok || obsMap == nil {
		return fmt.Errorf("%w: observatory must be a JSON object", ErrInvalidTemplate)
	}
	return validateObservatoryFields(obsMap, ErrInvalidTemplate)
}

func validateObservatoryFields(obsMap map[string]any, sentinel error) error {
	if rawURLVal, exists := obsMap["probeURL"]; exists {
		rawURL, ok := rawURLVal.(string)
		if !ok {
			return fmt.Errorf("%w: observatory.probeURL must be a string", sentinel)
		}
		if _, err := upstream.ValidateProbeURL(rawURL, upstream.ValidateOptions{}); err != nil {
			return fmt.Errorf("%w: invalid observatory.probeURL: %w", sentinel, err)
		}
	}
	if intervalVal, exists := obsMap["probeInterval"]; exists {
		interval, ok := intervalVal.(string)
		if !ok || strings.TrimSpace(interval) == "" || strings.ContainsAny(interval, "\r\n\t") {
			return fmt.Errorf("%w: observatory.probeInterval must be a non-empty string", sentinel)
		}
	}
	if concVal, exists := obsMap["enableConcurrency"]; exists {
		if _, ok := concVal.(bool); !ok {
			return fmt.Errorf("%w: observatory.enableConcurrency must be a boolean", sentinel)
		}
	}
	if selVal, exists := obsMap["subjectSelector"]; exists {
		selList, ok := selVal.([]any)
		if !ok {
			return fmt.Errorf("%w: observatory.subjectSelector must be an array", sentinel)
		}
		for _, item := range selList {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return fmt.Errorf("%w: observatory.subjectSelector entries must be non-empty strings", sentinel)
			}
		}
	}
	return nil
}

func validateTemplateAPISection(tmplObj map[string]any) error {
	apiVal, hasAPI := tmplObj["api"]
	if !hasAPI {
		return nil
	}
	apiMap, ok := apiVal.(map[string]any)
	if !ok || apiMap == nil {
		return fmt.Errorf("%w: api section must be a JSON object", ErrInvalidTemplate)
	}
	if tag, _ := apiMap["tag"].(string); tag != "api" {
		return fmt.Errorf("%w: api.tag must remain \"api\"", ErrInvalidTemplate)
	}
	return validateAPIServices(apiMap["services"], ErrInvalidTemplate)
}

func validateTemplateRoutingSection(tmplObj map[string]any) error {
	routingVal, hasRouting := tmplObj["routing"]
	if !hasRouting {
		return nil
	}
	routingMap, ok := routingVal.(map[string]any)
	if !ok || routingMap == nil {
		return fmt.Errorf("%w: routing must be a JSON object", ErrInvalidTemplate)
	}
	if balancersVal, hasBalancers := routingMap["balancers"]; hasBalancers {
		if err := validateTemplateBalancers(balancersVal); err != nil {
			return err
		}
	}
	rulesVal, hasRules := routingMap["rules"]
	if !hasRules {
		return nil
	}
	rulesList, ok := rulesVal.([]any)
	if !ok {
		return fmt.Errorf("%w: routing.rules must be an array", ErrInvalidTemplate)
	}
	if hasBrokenAPIRoutingRule(rulesList) {
		return fmt.Errorf("%w: template breaks required api routing rule", ErrInvalidTemplate)
	}
	return nil
}

func validateTemplateBalancers(val any) error {
	list, ok := val.([]any)
	if !ok {
		return fmt.Errorf("%w: routing.balancers must be an array", ErrInvalidTemplate)
	}
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: routing.balancers entries must be JSON objects", ErrInvalidTemplate)
		}
		tag, _ := m["tag"].(string)
		if strings.TrimSpace(tag) == "" {
			return fmt.Errorf("%w: routing.balancers entries must have a non-empty string tag", ErrInvalidTemplate)
		}
	}
	return nil
}

func validateTemplateInbounds(inbList []any, managed *xray.Config) error {
	managedByTag := make(map[string]xray.InboundConfig, len(managed.Inbounds))
	for _, inb := range managed.Inbounds {
		managedByTag[inb.Tag] = inb
	}

	foundAPI := false
	for _, raw := range inbList {
		m, ok := raw.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: inbound entry must be a JSON object", ErrInvalidTemplate)
		}
		tag, _ := m["tag"].(string)
		if tag == "api" {
			if err := validateAPIInboundMap(m, ErrInvalidTemplate); err != nil {
				return err
			}
			foundAPI = true
			continue
		}
		if err := validateNonLoopbackDangerousXrayInbound(m, ErrInvalidTemplate); err != nil {
			return err
		}
		if err := validatePlaintextVLESSInboundLoopback(m, false, collectManagedWGTransitListens(managed), ErrInvalidTemplate); err != nil {
			return err
		}
		if err := validateXrayInboundTLSCertPaths(m, ErrInvalidTemplate); err != nil {
			return err
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(tag)), "client-in-") {
			return fmt.Errorf("%w: template must not define reserved managed inbound tag %q", ErrInvalidTemplate, tag)
		}
		if managedInb, isManaged := managedByTag[tag]; isManaged {
			if err := validateManagedInboundAccountsPreserved(m, managedInb); err != nil {
				return err
			}
		}
	}
	if !foundAPI {
		return fmt.Errorf("%w: template removes required \"api\" inbound", ErrInvalidTemplate)
	}
	return nil
}

func validateManagedInboundAccountsPreserved(tmplInb map[string]any, managedInb xray.InboundConfig) error {
	vless, ok := managedInb.Settings.(xray.VLESSInboundSettings)
	if !ok {
		return nil
	}
	settingsVal, hasSettings := tmplInb["settings"]
	if !hasSettings {
		return nil
	}
	settingsMap, ok := settingsVal.(map[string]any)
	if !ok || settingsMap == nil {
		return fmt.Errorf("%w: managed inbound %q settings must be an object", ErrInvalidTemplate, managedInb.Tag)
	}
	clientsVal, hasClients := settingsMap["clients"]
	if !hasClients {
		return nil
	}
	clientList, ok := clientsVal.([]any)
	if !ok {
		return fmt.Errorf("%w: managed inbound %q settings.clients must be an array", ErrInvalidTemplate, managedInb.Tag)
	}
	present := make(map[string]string, len(clientList))
	for _, c := range clientList {
		cm, ok := c.(map[string]any)
		if !ok || cm == nil {
			continue
		}
		email, _ := cm["email"].(string)
		id, _ := cm["id"].(string)
		if email != "" {
			present[email] = id
		}
	}
	for _, expected := range vless.Clients {
		gotID, exists := present[expected.Email]
		if !exists || gotID != expected.ID {
			return fmt.Errorf("%w: template removes or alters managed chain account %q on inbound %q", ErrInvalidTemplate, expected.Email, managedInb.Tag)
		}
	}
	return nil
}

func mergeXrayTemplateObjects(tmplObj, managedObj map[string]any, _ *xray.Config) map[string]any {
	out := cloneJSONMap(tmplObj)
	// Always ensure core telemetry/api/policy are present if omitted, and merge managed inbounds/outbounds/routing/observatory.
	for _, key := range []string{"log", "api", "stats", "policy"} {
		if _, exists := out[key]; !exists {
			out[key] = managedObj[key]
		}
	}
	if managedObs := mapVal(managedObj["observatory"]); len(managedObs) > 0 {
		out["observatory"] = mergeObservatorySection(mapVal(out["observatory"]), managedObs)
	}
	out["inbounds"] = mergeByTag(sliceOfMaps(out["inbounds"]), sliceOfMaps(managedObj["inbounds"]))
	out["outbounds"] = mergeOutboundsPreserveBlockLast(sliceOfMaps(out["outbounds"]), sliceOfMaps(managedObj["outbounds"]))
	out["routing"] = mergeRoutingSection(mapVal(out["routing"]), mapVal(managedObj["routing"]))
	return out
}

func mergeObservatorySection(tmplObs, managedObs map[string]any) map[string]any {
	out := cloneJSONMap(managedObs)
	if len(tmplObs) == 0 {
		return out
	}
	for _, key := range []string{"probeURL", "probeInterval", "enableConcurrency"} {
		if v, exists := tmplObs[key]; exists {
			out[key] = v
		}
	}
	seen := make(map[string]struct{})
	var merged []any
	for _, raw := range anySlice(managedObs["subjectSelector"]) {
		if s, ok := raw.(string); ok && s != "" {
			if _, dup := seen[s]; !dup {
				seen[s] = struct{}{}
				merged = append(merged, s)
			}
		}
	}
	for _, raw := range anySlice(tmplObs["subjectSelector"]) {
		if s, ok := raw.(string); ok && s != "" {
			if _, dup := seen[s]; !dup {
				seen[s] = struct{}{}
				merged = append(merged, s)
			}
		}
	}
	if len(merged) > 0 {
		out["subjectSelector"] = merged
	}
	return out
}

func mergeByTag(tmplItems, managedItems []map[string]any) []any {
	managedMap := make(map[string]map[string]any, len(managedItems))
	managedOrder := make([]string, 0, len(managedItems))
	for _, m := range managedItems {
		tag, _ := m["tag"].(string)
		managedMap[tag] = m
		managedOrder = append(managedOrder, tag)
	}

	seen := make(map[string]struct{}, len(managedItems))
	out := make([]any, 0, len(tmplItems)+len(managedItems))
	for _, m := range managedItems {
		tag, _ := m["tag"].(string)
		seen[tag] = struct{}{}
		out = append(out, m)
	}
	for _, m := range tmplItems {
		tag, _ := m["tag"].(string)
		if _, isManaged := seen[tag]; isManaged {
			continue
		}
		if _, isManaged := managedMap[tag]; !isManaged {
			out = append(out, m)
		}
	}
	_ = managedOrder
	return out
}

func mergeOutboundsPreserveBlockLast(tmplItems, managedItems []map[string]any) []any {
	managedTags := make(map[string]struct{}, len(managedItems))
	var blockItem map[string]any
	nonBlockManaged := make([]any, 0, len(managedItems))
	for _, m := range managedItems {
		tag, _ := m["tag"].(string)
		managedTags[tag] = struct{}{}
		if tag == "block" {
			blockItem = m
			continue
		}
		nonBlockManaged = append(nonBlockManaged, m)
	}
	out := make([]any, 0, len(tmplItems)+len(managedItems))
	out = append(out, nonBlockManaged...)
	for _, m := range tmplItems {
		tag, _ := m["tag"].(string)
		if _, isManaged := managedTags[tag]; isManaged {
			continue
		}
		out = append(out, m)
	}
	if blockItem != nil {
		out = append(out, blockItem)
	}
	return out
}

func mergeRoutingSection(tmplRouting, managedRouting map[string]any) map[string]any {
	out := cloneJSONMap(managedRouting)
	if tmplRouting == nil {
		return out
	}
	if ds, ok := tmplRouting["domainStrategy"].(string); ok && ds != "" {
		out["domainStrategy"] = ds
	}
	managedBalancers := sliceOfMaps(managedRouting["balancers"])
	tmplBalancers := sliceOfMaps(tmplRouting["balancers"])
	if len(managedBalancers) > 0 || len(tmplBalancers) > 0 {
		out["balancers"] = mergeByTag(tmplBalancers, managedBalancers)
	}
	tmplRules := sliceOfMaps(tmplRouting["rules"])
	managedRules := sliceOfMaps(managedRouting["rules"])
	if len(tmplRules) == 0 {
		return out
	}

	var prefix []any
	var catchAll any
	if len(managedRules) > 0 {
		last := managedRules[len(managedRules)-1]
		if isCatchAllBlockRule(last) {
			catchAll = last
			managedRules = managedRules[:len(managedRules)-1]
		}
	}
	for _, r := range managedRules {
		prefix = append(prefix, r)
	}
	for _, r := range tmplRules {
		if isManagedRuleDuplicate(r) {
			continue
		}
		prefix = append(prefix, r)
	}
	if catchAll != nil {
		prefix = append(prefix, catchAll)
	}
	out["rules"] = prefix
	return out
}

func isCatchAllBlockRule(r map[string]any) bool {
	ob, _ := r["outboundTag"].(string)
	if ob != "block" {
		return false
	}
	return len(anySlice(r["domain"])) == 0 && len(anySlice(r["ip"])) == 0 && len(anySlice(r["protocol"])) == 0
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func isManagedRuleDuplicate(r map[string]any) bool {
	ob, _ := r["outboundTag"].(string)
	if ob == "api" {
		return true
	}
	return isCatchAllBlockRule(r)
}

func validateMergedOutboundsGraph(merged map[string]any) error {
	obs := sliceOfMaps(merged["outbounds"])
	rawObs := make([]json.RawMessage, 0, len(obs))
	for _, m := range obs {
		b, err := json.Marshal(m)
		if err != nil {
			return err
		}
		rawObs = append(rawObs, b)
	}
	return xray.ValidateDialerProxyGraph(rawObs)
}

func validateRawXrayStructure(obj map[string]any) error {
	if err := validateXrayLogSection(obj, ErrInvalidRawConfig); err != nil {
		return err
	}
	if err := validateRawXrayInbounds(obj); err != nil {
		return err
	}
	if err := validateRawXrayObservatory(obj); err != nil {
		return err
	}
	return validateRawXrayOutbounds(obj)
}

func validateRawXrayObservatory(obj map[string]any) error {
	if obsVal, hasObs := obj["observatory"]; hasObs && obsVal != nil {
		obsMap, ok := obsVal.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: observatory must be a JSON object", ErrInvalidRawConfig)
		}
		if err := validateObservatoryFields(obsMap, ErrInvalidRawConfig); err != nil {
			return err
		}
	}
	if burstVal, hasBurst := obj["burstObservatory"]; hasBurst && burstVal != nil {
		burstMap, ok := burstVal.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: burstObservatory must be a JSON object", ErrInvalidRawConfig)
		}
		if err := validateBurstObservatoryFields(burstMap, ErrInvalidRawConfig); err != nil {
			return err
		}
	}
	return nil
}

func validateRawXrayInbounds(obj map[string]any) error {
	inbVal, hasInb := obj["inbounds"]
	if !hasInb {
		return fmt.Errorf("%w: missing inbounds array", ErrInvalidRawConfig)
	}
	inbList, ok := inbVal.([]any)
	if !ok || len(inbList) == 0 {
		return fmt.Errorf("%w: inbounds must be a non-empty array", ErrInvalidRawConfig)
	}
	foundAPI := false
	for _, item := range inbList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: inbound must be a JSON object", ErrInvalidRawConfig)
		}
		if tag, _ := m["tag"].(string); tag == "api" {
			if err := validateAPIInboundMap(m, ErrInvalidRawConfig); err != nil {
				return err
			}
			foundAPI = true
			continue
		}
		if err := validateNonLoopbackDangerousXrayInbound(m, ErrInvalidRawConfig); err != nil {
			return err
		}
		if err := validatePlaintextVLESSInboundLoopback(m, true, nil, ErrInvalidRawConfig); err != nil {
			return err
		}
		if err := validateXrayInboundTLSCertPaths(m, ErrInvalidRawConfig); err != nil {
			return err
		}
	}
	if !foundAPI {
		return fmt.Errorf("%w: missing required \"api\" inbound", ErrInvalidRawConfig)
	}
	return nil
}

func validateRawXrayOutbounds(obj map[string]any) error {
	obsVal, hasObs := obj["outbounds"]
	if !hasObs {
		return nil
	}
	obsList, ok := obsVal.([]any)
	if !ok {
		return fmt.Errorf("%w: outbounds must be an array", ErrInvalidRawConfig)
	}
	rawObs := make([]json.RawMessage, 0, len(obsList))
	for _, item := range obsList {
		b, err := json.Marshal(item)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
		}
		rawObs = append(rawObs, b)
	}
	if err := xray.ValidateDialerProxyGraph(rawObs); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
	}
	return nil
}

func validateAPIInboundMap(m map[string]any, sentinel error) error {
	proto, _ := m["protocol"].(string)
	if proto != "dokodemo-door" {
		return fmt.Errorf("%w: api inbound protocol must be \"dokodemo-door\"", sentinel)
	}
	listen, _ := m["listen"].(string)
	if listen != "127.0.0.1" && listen != "::1" {
		return fmt.Errorf("%w: api inbound listen must be loopback (127.0.0.1 or ::1)", sentinel)
	}
	return nil
}

func validateAPIServices(v any, sentinel error) error {
	arr, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%w: api.services must be an array", sentinel)
	}
	svcs := make([]string, 0, len(arr))
	for _, s := range arr {
		if str, ok := s.(string); ok {
			svcs = append(svcs, str)
		}
	}
	if !slices.Contains(svcs, "HandlerService") || !slices.Contains(svcs, "StatsService") {
		return fmt.Errorf("%w: api.services must include HandlerService and StatsService", sentinel)
	}
	return nil
}

func hasBrokenAPIRoutingRule(rules []any) bool {
	for _, item := range rules {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			continue
		}
		inTags, ok := m["inboundTag"].([]any)
		if !ok {
			continue
		}
		for _, t := range inTags {
			if ts, _ := t.(string); ts == "api" {
				ob, _ := m["outboundTag"].(string)
				if ob != "api" {
					return true
				}
			}
		}
	}
	return false
}

// RedactXrayConfig returns a JSON copy of raw with private keys, passwords, and user UUIDs masked.
func RedactXrayConfig(raw []byte) ([]byte, error) {
	var doc any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("core: redact xray config: %w", err)
	}
	redactXrayValue(doc, "")
	return marshalJSONDeterministic(doc)
}

func redactXrayValue(v any, parentKey string) {
	switch cur := v.(type) {
	case map[string]any:
		redactXrayMap(cur, parentKey)
	case []any:
		for _, elem := range cur {
			redactXrayValue(elem, parentKey)
		}
	}
}

func redactXrayMap(cur map[string]any, parentKey string) {
	for k, val := range cur {
		lower := strings.ToLower(k)
		if isSecretField(lower) || (k == "id" && (parentKey == "clients" || parentKey == "users")) {
			if s, ok := val.(string); ok && s != "" {
				cur[k] = redactedSecretValue
				continue
			}
		}
		if parentKey == "certificates" && lower == "key" {
			switch kv := val.(type) {
			case string:
				if kv != "" {
					cur[k] = redactedSecretValue
					continue
				}
			case []any:
				if len(kv) > 0 {
					cur[k] = []any{redactedSecretValue}
					continue
				}
			}
		}
		redactXrayValue(val, lower)
	}
}

func isSecretField(lower string) bool {
	return lower == "privatekey" || lower == "private_key" || lower == "secretkey" || lower == "password"
}

func computeRawXrayStructuralHash(wire []byte) string {
	var obj map[string]any
	if err := json.Unmarshal(wire, &obj); err != nil || obj == nil {
		return sha256Hex(wire)
	}
	stripLiveClientsInMap(obj)
	b, err := marshalJSONDeterministic(obj)
	if err != nil {
		return sha256Hex(wire)
	}
	return sha256Hex(b)
}

func stripLiveClientsInMap(obj map[string]any) {
	for _, rawInb := range sliceOfMaps(obj["inbounds"]) {
		tag, _ := rawInb["tag"].(string)
		if !isLiveClientInboundTag(tag) {
			continue
		}
		settings, ok := rawInb["settings"].(map[string]any)
		if !ok || settings == nil {
			continue
		}
		settings["clients"] = []any{}
	}
}

//nolint:unparam // Callers pass distinct semantic limit constants (MaxTemplateBytes vs MaxRawConfigBytes).
func parseJSONObjectStrict(raw string, maxBytes int, sentinel error) (map[string]any, error) {
	if len(raw) > maxBytes {
		return nil, fmt.Errorf("%w: %d bytes > limit %d", ErrConfigTooLarge, len(raw), maxBytes)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: config payload is empty", sentinel)
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, fmt.Errorf("%w: must be a valid JSON object", sentinel)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: trailing tokens after JSON object", sentinel)
	}
	return obj, nil
}

func marshalJSONDeterministic(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func cloneJSONMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return map[string]any{}
	}
	var cp map[string]any
	if err := json.Unmarshal(b, &cp); err != nil || cp == nil {
		return map[string]any{}
	}
	return cp
}

func sliceOfMaps(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok && m != nil {
			out = append(out, m)
		}
	}
	return out
}

func mapVal(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}
