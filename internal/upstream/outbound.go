package upstream

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
)

// Typed Xray-core outbound structs guarantee deterministic JSON field ordering
// and prevent any nested proxySettings / dialerProxy fields from being emitted.

type xrayOutbound struct {
	Tag            string              `json:"tag"`
	Protocol       string              `json:"protocol"`
	Settings       any                 `json:"settings"`
	StreamSettings *xrayStreamSettings `json:"streamSettings,omitempty"`
}

type xrayStreamSettings struct {
	Network         string               `json:"network"`
	Security        string               `json:"security"`
	TLSSettings     *xrayTLSSettings     `json:"tlsSettings,omitempty"`
	RealitySettings *xrayRealitySettings `json:"realitySettings,omitempty"`
	XHTTPSettings   *xrayXHTTPSettings   `json:"xhttpSettings,omitempty"`
	WSSettings      *xrayWSSettings      `json:"wsSettings,omitempty"`
	GRPCSettings    *xrayGRPCSettings    `json:"grpcSettings,omitempty"`
}

type xrayTLSSettings struct {
	ServerName  string   `json:"serverName,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	ALPN        []string `json:"alpn,omitempty"`
}

type xrayRealitySettings struct {
	ServerName  string `json:"serverName"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	ShortID     string `json:"shortId,omitempty"`
	SpiderX     string `json:"spiderX,omitempty"`
}

type xrayXHTTPSettings struct {
	Path                 string                 `json:"path,omitempty"`
	Host                 string                 `json:"host,omitempty"`
	Mode                 string                 `json:"mode,omitempty"`
	XPaddingBytes        string                 `json:"xPaddingBytes,omitempty"`
	ScMaxEachPostBytes   string                 `json:"scMaxEachPostBytes,omitempty"`
	ScMinPostsIntervalMs string                 `json:"scMinPostsIntervalMs,omitempty"`
	ScMaxBufferedPosts   int64                  `json:"scMaxBufferedPosts,omitempty"`
	NoGRPCHeader         bool                   `json:"noGRPCHeader,omitempty"`
	NoSSEHeader          bool                   `json:"noSSEHeader,omitempty"`
	XMux                 *xrayXHTTPXMuxSettings `json:"xmux,omitempty"`
}

type xrayXHTTPXMuxSettings struct {
	MaxConcurrency   string `json:"maxConcurrency,omitempty"`
	MaxConnections   string `json:"maxConnections,omitempty"`
	CMaxReuseTimes   string `json:"cMaxReuseTimes,omitempty"`
	HMaxRequestTimes string `json:"hMaxRequestTimes,omitempty"`
	HMaxReusableSecs string `json:"hMaxReusableSecs,omitempty"`
	HKeepAlivePeriod int64  `json:"hKeepAlivePeriod,omitempty"`
}

type xrayWSSettings struct {
	Path string `json:"path,omitempty"`
	Host string `json:"host,omitempty"`
}

type xrayGRPCSettings struct {
	ServiceName string `json:"serviceName,omitempty"`
	Authority   string `json:"authority,omitempty"`
	MultiMode   bool   `json:"multiMode,omitempty"`
}

type xrayVLESSSettings struct {
	Vnext []xrayVLESSVnext `json:"vnext"`
}

type xrayVLESSVnext struct {
	Address string          `json:"address"`
	Port    int             `json:"port"`
	Users   []xrayVLESSUser `json:"users"`
}

type xrayVLESSUser struct {
	ID         string `json:"id"`
	Encryption string `json:"encryption"`
	Flow       string `json:"flow,omitempty"`
}

type xrayVMessSettings struct {
	Vnext []xrayVMessVnext `json:"vnext"`
}

type xrayVMessVnext struct {
	Address string          `json:"address"`
	Port    int             `json:"port"`
	Users   []xrayVMessUser `json:"users"`
}

type xrayVMessUser struct {
	ID       string `json:"id"`
	AlterID  int    `json:"alterId"`
	Security string `json:"security"`
}

type xrayTrojanSettings struct {
	Servers []xrayTrojanServer `json:"servers"`
}

type xrayTrojanServer struct {
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Password string `json:"password"`
}

type xraySSSettings struct {
	Servers []xraySSServer `json:"servers"`
}

type xraySSServer struct {
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Method   string `json:"method"`
	Password string `json:"password"`
}

type xrayProxySettings struct {
	Servers []xrayProxyServer `json:"servers"`
}

type xrayProxyServer struct {
	Address string          `json:"address"`
	Port    int             `json:"port"`
	Users   []xrayProxyUser `json:"users,omitempty"`
}

type xrayProxyUser struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

type xrayWireGuardSettings struct {
	SecretKey   string              `json:"secretKey"`
	Address     []string            `json:"address"`
	Peers       []xrayWireGuardPeer `json:"peers"`
	MTU         int                 `json:"mtu"`
	Reserved    []int               `json:"reserved,omitempty"`
	NoKernelTun bool                `json:"noKernelTun"`
}

type xrayWireGuardPeer struct {
	PublicKey    string   `json:"publicKey"`
	PreSharedKey string   `json:"preSharedKey,omitempty"`
	AllowedIPs   []string `json:"allowedIPs"`
	Endpoint     string   `json:"endpoint"`
	KeepAlive    int      `json:"keepAlive,omitempty"`
}

// Spec returns a defensive copy of the validated core-agnostic NormalizedConfig.
func (p *ParsedUpstream) Spec() (*NormalizedConfig, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: nil parsed upstream", ErrInvalidConfig)
	}
	spec, err := p.resolveSpec()
	if err != nil {
		return nil, err
	}
	return cloneNormalizedConfig(spec)
}

// ParseNormalizedSpec parses and validates a canonical NormalizedConfig JSON string
// and returns the typed core-agnostic NormalizedConfig.
func ParseNormalizedSpec(normalized string, opts ValidateOptions) (*NormalizedConfig, error) {
	parsed, err := ParseNormalized(normalized, opts)
	if err != nil {
		return nil, err
	}
	return parsed.Spec()
}

// Validate validates and canonicalizes c fail-closed without mutating the receiver,
// returning a fresh normalized copy.
func (c *NormalizedConfig) Validate(opts ValidateOptions) (*NormalizedConfig, error) {
	if c == nil {
		return nil, fmt.Errorf("%w: nil normalized gateway config", ErrInvalidConfig)
	}
	cp, err := cloneNormalizedConfig(c)
	if err != nil {
		return nil, err
	}
	if cp.Version == 0 {
		cp.Version = normalizedSpecVersion
	} else if cp.Version != normalizedSpecVersion {
		return nil, fmt.Errorf("%w: unsupported normalized config version", ErrInvalidConfig)
	}
	parsed, err := finalizeSpec(cp, "", opts)
	if err != nil {
		return nil, err
	}
	return parsed.spec, nil
}

// CanonicalJSON validates c fail-closed and returns its deterministic canonical JSON encoding.
func (c *NormalizedConfig) CanonicalJSON() ([]byte, error) {
	norm, err := c.Validate(ValidateOptions{})
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(norm)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to serialize normalized config", ErrInvalidConfig)
	}
	return raw, nil
}

// BuildXrayOutbound validates c and generates deterministic Xray-core outbound JSON
// with the exact specified tag.
func (c *NormalizedConfig) BuildXrayOutbound(tag string) (json.RawMessage, error) {
	if c == nil {
		return nil, fmt.Errorf("%w: nil normalized gateway config", ErrInvalidConfig)
	}
	if err := validateTag(tag); err != nil {
		return nil, err
	}
	spec, err := c.Validate(ValidateOptions{})
	if err != nil {
		return nil, err
	}
	return marshalXrayOutbound(tag, spec)
}

func cloneNormalizedConfig(c *NormalizedConfig) (*NormalizedConfig, error) {
	if c == nil {
		return nil, fmt.Errorf("%w: nil normalized gateway config", ErrInvalidConfig)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to clone normalized config", ErrInvalidConfig)
	}
	var cp NormalizedConfig
	if err := json.Unmarshal(raw, &cp); err != nil {
		return nil, fmt.Errorf("%w: failed to decode cloned normalized config", ErrInvalidConfig)
	}
	return &cp, nil
}

// BuildXrayOutbound generates deterministic Xray-core outbound JSON with the
// exact specified tag (for example, "egress-1").
func (p *ParsedUpstream) BuildXrayOutbound(tag string) (json.RawMessage, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: nil parsed upstream", ErrInvalidConfig)
	}
	if err := validateTag(tag); err != nil {
		return nil, err
	}

	spec, err := p.resolveSpec()
	if err != nil {
		return nil, err
	}
	return marshalXrayOutbound(tag, spec)
}

func marshalXrayOutbound(tag string, spec *normalizedSpec) (json.RawMessage, error) {
	out := xrayOutbound{
		Tag:      tag,
		Protocol: spec.Protocol,
	}
	if err := populateOutboundSettings(&out, spec); err != nil {
		return nil, err
	}

	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to serialize outbound JSON", ErrInvalidConfig)
	}
	return json.RawMessage(raw), nil
}

func (p *ParsedUpstream) resolveSpec() (*normalizedSpec, error) {
	if p.spec != nil {
		return p.spec, nil
	}
	if p.NormalizedConfig == "" {
		return nil, fmt.Errorf("%w: missing normalized upstream config", ErrInvalidConfig)
	}
	reparsed, err := ParseNormalized(p.NormalizedConfig, ValidateOptions{})
	if err != nil {
		return nil, err
	}
	return reparsed.spec, nil
}

func populateOutboundSettings(out *xrayOutbound, spec *normalizedSpec) error {
	switch spec.Protocol {
	case ProtocolVLESS:
		out.Settings = buildVLESSOutboundSettings(spec)
		out.StreamSettings = buildStreamSettings(spec.VLESS.Stream)
	case ProtocolVMess:
		out.Settings = buildVMessOutboundSettings(spec)
		out.StreamSettings = buildStreamSettings(spec.VMess.Stream)
	case ProtocolTrojan:
		out.Settings = xrayTrojanSettings{
			Servers: []xrayTrojanServer{{
				Address:  spec.Host,
				Port:     spec.Port,
				Password: spec.Trojan.Password,
			}},
		}
		out.StreamSettings = buildStreamSettings(spec.Trojan.Stream)
	case ProtocolShadowsocks:
		out.Settings = xraySSSettings{
			Servers: []xraySSServer{{
				Address:  spec.Host,
				Port:     spec.Port,
				Method:   spec.SS.Method,
				Password: spec.SS.Password,
			}},
		}
	case ProtocolSOCKS:
		out.Settings = buildProxyOutboundSettings(spec.Host, spec.Port, spec.SOCKS.Username, spec.SOCKS.Password)
	case ProtocolHTTP:
		out.Settings = buildProxyOutboundSettings(spec.Host, spec.Port, spec.HTTP.Username, spec.HTTP.Password)
		if spec.HTTP.TLS {
			st := streamSpec{Network: "tcp", Security: "tls"}
			if spec.HTTP.Stream != nil {
				st = *spec.HTTP.Stream
			}
			out.StreamSettings = buildStreamSettings(st)
		}
	case ProtocolWireGuard:
		out.Settings = buildWireGuardOutboundSettings(spec)
	default:
		return fmt.Errorf("%w: unsupported outbound protocol", ErrUnsupportedProtocol)
	}
	return nil
}

func buildVLESSOutboundSettings(spec *normalizedSpec) xrayVLESSSettings {
	return xrayVLESSSettings{
		Vnext: []xrayVLESSVnext{{
			Address: spec.Host,
			Port:    spec.Port,
			Users: []xrayVLESSUser{{
				ID:         spec.VLESS.UUID,
				Encryption: "none",
				Flow:       spec.VLESS.Flow,
			}},
		}},
	}
}

func buildVMessOutboundSettings(spec *normalizedSpec) xrayVMessSettings {
	return xrayVMessSettings{
		Vnext: []xrayVMessVnext{{
			Address: spec.Host,
			Port:    spec.Port,
			Users: []xrayVMessUser{{
				ID:       spec.VMess.UUID,
				AlterID:  spec.VMess.AlterID,
				Security: spec.VMess.Security,
			}},
		}},
	}
}

func buildProxyOutboundSettings(host string, port int, username, password string) xrayProxySettings {
	srv := xrayProxyServer{
		Address: host,
		Port:    port,
	}
	if username != "" {
		srv.Users = []xrayProxyUser{{
			User: username,
			Pass: password,
		}}
	}
	return xrayProxySettings{Servers: []xrayProxyServer{srv}}
}

func buildWireGuardOutboundSettings(spec *normalizedSpec) xrayWireGuardSettings {
	wg := spec.WireGuard
	return xrayWireGuardSettings{
		SecretKey: wg.PrivateKey,
		Address:   append([]string(nil), wg.Addresses...),
		Peers: []xrayWireGuardPeer{{
			PublicKey:    wg.PublicKey,
			PreSharedKey: wg.PresharedKey,
			AllowedIPs:   append([]string(nil), wg.AllowedIPs...),
			Endpoint:     net.JoinHostPort(spec.Host, strconv.Itoa(spec.Port)),
			KeepAlive:    wg.KeepAlive,
		}},
		MTU:         wg.MTU,
		Reserved:    append([]int(nil), wg.Reserved...),
		NoKernelTun: true,
	}
}

func buildStreamSettings(st streamSpec) *xrayStreamSettings {
	xs := &xrayStreamSettings{
		Network:  st.Network,
		Security: st.Security,
	}

	switch st.Security {
	case "tls":
		tlsCfg := &xrayTLSSettings{
			ServerName:  st.SNI,
			Fingerprint: st.Fingerprint,
		}
		if len(st.ALPN) > 0 {
			tlsCfg.ALPN = append([]string(nil), st.ALPN...)
		}
		xs.TLSSettings = tlsCfg
	case "reality":
		xs.RealitySettings = &xrayRealitySettings{
			ServerName:  st.SNI,
			Fingerprint: st.Fingerprint,
			PublicKey:   st.PublicKey,
			ShortID:     st.ShortID,
			SpiderX:     st.SpiderX,
		}
	}

	switch st.Network {
	case "xhttp":
		xh := &xrayXHTTPSettings{
			Path: st.Path,
			Host: st.Host,
			Mode: st.Mode,
		}
		if st.XHTTPExtra != nil {
			xh.XPaddingBytes = st.XHTTPExtra.XPaddingBytes
			xh.ScMaxEachPostBytes = st.XHTTPExtra.ScMaxEachPostBytes
			xh.ScMinPostsIntervalMs = st.XHTTPExtra.ScMinPostsIntervalMs
			xh.ScMaxBufferedPosts = st.XHTTPExtra.ScMaxBufferedPosts
			xh.NoGRPCHeader = st.XHTTPExtra.NoGRPCHeader
			xh.NoSSEHeader = st.XHTTPExtra.NoSSEHeader
			if st.XHTTPExtra.XMux != nil {
				xh.XMux = &xrayXHTTPXMuxSettings{
					MaxConcurrency:   st.XHTTPExtra.XMux.MaxConcurrency,
					MaxConnections:   st.XHTTPExtra.XMux.MaxConnections,
					CMaxReuseTimes:   st.XHTTPExtra.XMux.CMaxReuseTimes,
					HMaxRequestTimes: st.XHTTPExtra.XMux.HMaxRequestTimes,
					HMaxReusableSecs: st.XHTTPExtra.XMux.HMaxReusableSecs,
					HKeepAlivePeriod: st.XHTTPExtra.XMux.HKeepAlivePeriod,
				}
			}
		}
		xs.XHTTPSettings = xh
	case "ws":
		xs.WSSettings = &xrayWSSettings{
			Path: st.Path,
			Host: st.Host,
		}
	case "grpc":
		xs.GRPCSettings = &xrayGRPCSettings{
			ServiceName: st.ServiceName,
			Authority:   st.Authority,
			MultiMode:   st.Mode == "multi",
		}
	}

	return xs
}
