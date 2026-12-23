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

type NodeHints struct {
	CoreType                string
	ClientTransport         string
	SecurityMode            string
	TLSCertSource           string
	TLSACMEChallenge        string
	TLSCertFile             string
	TLSKeyFile              string
	TLSSNI                  string
	TLSALPN                 []string
	TLSRejectUnknownSNI     bool
	NoneListenAddr          string
	CDNHost                 string
	CDNHostIsIP             bool
	CDNPort                 int
	ShortIDs                []string
	Fingerprint             string
	SpiderX                 string
	XHTTPPath               string
	XHTTPMode               string
	XHTTPHost               string
	XPaddingBytes           string
	XHTTPDownload           *ParsedXHTTPDownload
	ClientXMux              *XHTTPXMuxSettings
	TransitXMux             *XHTTPXMuxSettings
	TCPKeepAlive            *int
	TCPKeepAliveIdle        *int
	TCPFastOpen             *bool
	AcceptProxyProtocol     *bool
	WSPath                  string
	WSHost                  string
	GRPCServiceName         string
	HTTPUpgradePath         string
	HTTPUpgradeHost         string
	ClientInbounds          []ParsedClientInbound
	TransitInbounds         []ParsedTransitInbound
	HADefaultPort           int
	HASendProxyV2           bool
	HASNIRoutingMode        string
	ExitSNIMux              *bool
	DirectPort              int
	RealitySNI              string
	TransitPort             int
	TransitTransport        string
	TransitSecurityMode     string
	TransitTLSCertSource    string
	TransitTLSACMEChallenge string
	TransitTLSCertFile      string
	TransitTLSKeyFile       string
	TransitSNI              string
	TransitALPN             []string
	TransitNoneListenAddr   string
	TransitCDNHost          string
	TransitCDNHostIsIP      bool
	TransitCDNPort          int
	TransitXHTTPPath        string
	TransitXHTTPMode        string
	TransitXHTTPHost        string
	TransitWSPath           string
	TransitWSHost           string
	TransitGRPCServiceName  string
	TransitHTTPUpgradePath  string
	TransitHTTPUpgradeHost  string
	DomainStrategy          string
	BlockPrivateIPs         string
	Sniff                   *bool
	PrimaryInboundEnabled   bool
	SingboxExplicitInb      bool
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
		TransitSecurityMode:   SecurityModeReality,
		HADefaultPort:         DefaultPublicPort,
		HASNIRoutingMode:      SNIRoutingAuto,
		PrimaryInboundEnabled: true,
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
	if hints.PrimaryInboundEnabled && hints.SecurityMode == SecurityModeTLS && hints.TLSCertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.TLSSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("topology: node %q: %w", n.Name, err)
		}
		hints.TLSCertFile = certPath
		hints.TLSKeyFile = keyPath
		hints.TLSSNI = domain
	}
	if hints.TransitSecurityMode == SecurityModeTLS && hints.TransitTLSCertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.TransitSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("topology: node %q transit: %w", n.Name, err)
		}
		hints.TransitTLSCertFile = certPath
		hints.TransitTLSKeyFile = keyPath
		hints.TransitSNI = domain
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
		effSrc := EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, hints.TLSCertSource)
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
		effSrc := EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, hints.TransitTLSCertSource)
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
