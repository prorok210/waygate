package topology

import "fmt"

const (
	DefaultWSPath          = "/ws"
	DefaultGRPCServiceName = "grpc"
	DefaultHTTPUpgradePath = "/httpupgrade"
)

type RawXMuxHints struct {
	MaxConcurrency   string `json:"max_concurrency"`
	MaxConnections   string `json:"max_connections"`
	CMaxReuseTimes   string `json:"c_max_reuse_times"`
	HMaxRequestTimes string `json:"h_max_request_times"`
	HMaxReusableSecs string `json:"h_max_reusable_secs"`
	HKeepAlivePeriod int64  `json:"h_keep_alive_period"`
}

func (h *RawXMuxHints) ToSettings() *XHTTPXMuxSettings {
	if h == nil {
		return nil
	}
	return &XHTTPXMuxSettings{
		MaxConcurrency:   h.MaxConcurrency,
		MaxConnections:   h.MaxConnections,
		CMaxReuseTimes:   h.CMaxReuseTimes,
		HMaxRequestTimes: h.HMaxRequestTimes,
		HMaxReusableSecs: h.HMaxReusableSecs,
		HKeepAlivePeriod: h.HKeepAlivePeriod,
	}
}

// NodeTLSHints groups TLS, plain-listener, and CDN edge parameters for a listener.
type NodeTLSHints struct {
	CertSource       string
	ACMEChallenge    string
	CertFile         string
	KeyFile          string
	SNI              string
	ALPN             []string
	RejectUnknownSNI bool
	NoneListenAddr   string
	CDNHost          string
	CDNHostIsIP      bool
	CDNPort          int
}

// NodeTransportHints groups client/transit transport-specific tuning parameters.
type NodeTransportHints struct {
	XHTTPPath       string
	XHTTPMode       string
	XHTTPHost       string
	XPaddingBytes   string
	XHTTPDownload   *ParsedXHTTPDownload
	ClientXMux      *XHTTPXMuxSettings
	TransitXMux     *XHTTPXMuxSettings
	WSPath          string
	WSHost          string
	GRPCServiceName string
	HTTPUpgradePath string
	HTTPUpgradeHost string
}

// NodeSockoptHints groups low-level TCP socket option overrides.
type NodeSockoptHints struct {
	TCPKeepAlive        *int
	TCPKeepAliveIdle    *int
	TCPFastOpen         *bool
	AcceptProxyProtocol *bool
}

// NodeTransitHints groups inter-node transit listener parameters.
type NodeTransitHints struct {
	Port            int
	Transport       string
	SecurityMode    string
	TLS             NodeTLSHints
	XHTTPPath       string
	XHTTPMode       string
	XHTTPHost       string
	WSPath          string
	WSHost          string
	GRPCServiceName string
	HTTPUpgradePath string
	HTTPUpgradeHost string
}

// HAProxyNodeHints groups HAProxy L4 relay hints.
type HAProxyNodeHints struct {
	DefaultPort    int
	SendProxyV2    bool
	SNIRoutingMode string
}

type NodeHints struct {
	CoreType              string
	ClientTransport       string
	SecurityMode          string
	ShortIDs              []string
	Fingerprint           string
	SpiderX               string
	ExitSNIMux            *bool
	DirectPort            int
	RealitySNI            string
	DomainStrategy        string
	BlockPrivateIPs       string
	Sniff                 *bool
	PrimaryInboundEnabled bool
	SingboxExplicitInb    bool

	TLS             NodeTLSHints
	Transport       NodeTransportHints
	Sockopt         NodeSockoptHints
	Transit         NodeTransitHints
	HAProxy         HAProxyNodeHints
	ClientInbounds  []ParsedClientInbound
	TransitInbounds []ParsedTransitInbound
}

func ParseNodeCoreHints(n NodeConfig) (NodeHints, error) {
	return ParseNodeCoreHintsWithResolver(n, nil)
}

func ParseNodeCoreHintsWithResolver(n NodeConfig, resolve CoreNodeParserResolver) (NodeHints, error) {
	ct, err := NormalizeCoreType(n.CoreType)
	if err != nil {
		return NodeHints{}, fmt.Errorf("topology: node %q: %w", n.Name, err)
	}
	hints := NodeHints{
		CoreType:              ct,
		SecurityMode:          SecurityModeReality,
		PrimaryInboundEnabled: true,
		Transit: NodeTransitHints{
			SecurityMode: SecurityModeReality,
		},
		HAProxy: HAProxyNodeHints{
			DefaultPort:    DefaultPublicPort,
			SNIRoutingMode: SNIRoutingAuto,
		},
	}
	if ct == CoreTypeNone {
		return hints, nil
	}
	if resolve == nil {
		return NodeHints{}, fmt.Errorf("topology: node %q: no core node parser registered for core_type %q", n.Name, ct)
	}
	parser, ok := resolve(ct)
	if !ok || parser == nil {
		return NodeHints{}, fmt.Errorf("topology: node %q: no core node parser registered for core_type %q", n.Name, ct)
	}
	return parser.ParseHints(n)
}

// ApplyNodeManagedTLSHints resolves managed ACME certificate paths for a node's primary,
// transit, client_inbounds, and transit_inbounds TLS configurations.
func ApplyNodeManagedTLSHints(n NodeConfig, hints *NodeHints) error {
	if hints.PrimaryInboundEnabled && hints.SecurityMode == SecurityModeTLS && hints.TLS.CertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.TLS.SNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("topology: node %q: %w", n.Name, err)
		}
		hints.TLS.CertFile = certPath
		hints.TLS.KeyFile = keyPath
		hints.TLS.SNI = domain
	}
	if hints.Transit.SecurityMode == SecurityModeTLS && hints.Transit.TLS.CertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.Transit.TLS.SNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("topology: node %q transit: %w", n.Name, err)
		}
		hints.Transit.TLS.CertFile = certPath
		hints.Transit.TLS.KeyFile = keyPath
		hints.Transit.TLS.SNI = domain
	}
	if err := applyClientInboundsManagedTLSHints(n, hints); err != nil {
		return err
	}
	return applyTransitInboundsManagedTLSHints(n, hints)
}

func applyClientInboundsManagedTLSHints(n NodeConfig, hints *NodeHints) error {
	for i := range hints.ClientInbounds {
		inb := &hints.ClientInbounds[i]
		if inb.SecurityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, hints.TLS.CertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, inb.TLSSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("topology: node %q client_inbound %q: %w", n.Name, inb.Tag, err)
		}
		inb.TLSCertSource = TLSCertSourceManagedACME
		inb.TLSCertFile = certPath
		inb.TLSKeyFile = keyPath
		inb.TLSSNI = domain
	}
	return nil
}

func applyTransitInboundsManagedTLSHints(n NodeConfig, hints *NodeHints) error {
	for i := range hints.TransitInbounds {
		tin := &hints.TransitInbounds[i]
		if tin.SecurityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, hints.Transit.TLS.CertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, tin.TLSSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("topology: node %q transit_inbound %q: %w", n.Name, tin.Tag, err)
		}
		tin.TLSCertSource = TLSCertSourceManagedACME
		tin.TLSCertFile = certPath
		tin.TLSKeyFile = keyPath
		tin.TLSSNI = domain
	}
	return nil
}

// CoreNodeParser parses core-specific JSON hints and validates core-specific node fields
// during single-pass cluster topology compilation. Callers inject a CoreNodeParserResolver
// explicitly (typically backed by core.Registry) so internal/topology remains decoupled
// from driver packages and free of global registration state.
type CoreNodeParser interface {
	ParseHints(n NodeConfig) (NodeHints, error)
	ValidateNode(vn CompiledNode) (CompiledNode, error)
}

// CoreNodeParserResolver resolves a core-specific topology node parser for coreType.
type CoreNodeParserResolver func(coreType string) (CoreNodeParser, bool)
