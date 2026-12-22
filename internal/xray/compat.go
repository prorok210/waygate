package xray

import (
	"context"
	"encoding/json"
	"net/netip"

	"github.com/prorok210/waygate/internal/topology"
)

// Core-agnostic topology constants aliased for compatibility with existing callers.
const (
	TransitFamilyIPv4       = topology.TransitFamilyIPv4
	TransitFamilyIPv6       = topology.TransitFamilyIPv6
	TransitFamilyIPv6Prefer = topology.TransitFamilyIPv6Prefer
	TransitFamilyIPv4Prefer = topology.TransitFamilyIPv4Prefer
	TransitFamilyWG0        = topology.TransitFamilyWG0
	TransitFamilyAuto       = topology.TransitFamilyAuto

	ChainHopKindNode    = topology.ChainHopKindNode
	ChainHopKindGateway = topology.ChainHopKindGateway

	MaxChainHops              = topology.MaxChainHops
	MaxClientInboundsPerNode  = topology.MaxClientInboundsPerNode
	MaxTransitInboundsPerNode = topology.MaxTransitInboundsPerNode

	ChainModeDirect    = topology.ChainModeDirect
	ChainModeGateway   = topology.ChainModeGateway
	ChainModeBlackhole = topology.ChainModeBlackhole

	CoreTypeNone    = topology.CoreTypeNone
	CoreTypeXray    = topology.CoreTypeXray
	CoreTypeHAProxy = topology.CoreTypeHAProxy
	CoreTypeSingbox = topology.CoreTypeSingbox

	ClientProtocolVLESS     = topology.ClientProtocolVLESS
	ClientProtocolHysteria2 = topology.ClientProtocolHysteria2
	ClientProtocolTUIC      = topology.ClientProtocolTUIC
	ClientProtocolAnyTLS    = topology.ClientProtocolAnyTLS

	ConfigModeManaged  = topology.ConfigModeManaged
	ConfigModeTemplate = topology.ConfigModeTemplate
	ConfigModeRaw      = topology.ConfigModeRaw

	RealityModeSelfSteal = topology.RealityModeSelfSteal
	RealityModeExternal  = topology.RealityModeExternal

	SecurityModeReality = topology.SecurityModeReality
	SecurityModeTLS     = topology.SecurityModeTLS
	SecurityModeNone    = topology.SecurityModeNone

	TLSCertSourceCustom      = topology.TLSCertSourceCustom
	TLSCertSourceManagedACME = topology.TLSCertSourceManagedACME

	TLSACMEChallengeDNS01     = topology.TLSACMEChallengeDNS01
	TLSACMEChallengeTLSALPN01 = topology.TLSACMEChallengeTLSALPN01

	DefaultNoneListenAddr = topology.DefaultNoneListenAddr

	XHTTPDownloadTargetExplicit = topology.XHTTPDownloadTargetExplicit
	XHTTPDownloadTargetNode     = topology.XHTTPDownloadTargetNode

	ClientTransportXHTTP        = topology.ClientTransportXHTTP
	ClientTransportVision       = topology.ClientTransportVision
	ClientTransportWS           = topology.ClientTransportWS
	ClientTransportGRPC         = topology.ClientTransportGRPC
	ClientTransportHTTPUpgrade  = topology.ClientTransportHTTPUpgrade
	TransitTransportXHTTP       = topology.TransitTransportXHTTP
	TransitTransportVision      = topology.TransitTransportVision
	TransitTransportWS          = topology.TransitTransportWS
	TransitTransportGRPC        = topology.TransitTransportGRPC
	TransitTransportHTTPUpgrade = topology.TransitTransportHTTPUpgrade
	VLESSFlowVision             = topology.VLESSFlowVision

	UserStatusActive   = topology.UserStatusActive
	UserStatusDisabled = topology.UserStatusDisabled
	UserStatusExpired  = topology.UserStatusExpired
	UserStatusLimited  = topology.UserStatusLimited

	DefaultPublicPort                  = topology.DefaultPublicPort
	DefaultDirectPort                  = topology.DefaultDirectPort
	DefaultTransitPort                 = topology.DefaultTransitPort
	DefaultAPIPort                     = topology.DefaultAPIPort
	DefaultSingboxClashAPIPort         = topology.DefaultSingboxClashAPIPort
	DefaultXHTTPPath                   = topology.DefaultXHTTPPath
	DefaultXHTTPMode                   = topology.DefaultXHTTPMode
	DefaultXPaddingBytes               = topology.DefaultXPaddingBytes
	DefaultWSPath                      = topology.DefaultWSPath
	DefaultGRPCServiceName             = topology.DefaultGRPCServiceName
	DefaultHTTPUpgradePath             = topology.DefaultHTTPUpgradePath
	DefaultFingerprint                 = topology.DefaultFingerprint
	DefaultSpiderX                     = topology.DefaultSpiderX
	DefaultTransitHKeepAlivePeriod     = topology.DefaultTransitHKeepAlivePeriod
	DefaultTransitTCPKeepAliveInterval = topology.DefaultTransitTCPKeepAliveInterval
	DefaultObservatoryProbeURL         = topology.DefaultObservatoryProbeURL
	DefaultObservatoryProbeInterval    = topology.DefaultObservatoryProbeInterval

	DomainStrategyAuto         = topology.DomainStrategyAuto
	DomainStrategyAsIs         = topology.DomainStrategyAsIs
	DomainStrategyIPIfNonMatch = topology.DomainStrategyIPIfNonMatch
	DomainStrategyIPOnDemand   = topology.DomainStrategyIPOnDemand

	SniffingModeAuto  = topology.SniffingModeAuto
	SniffingModeOn    = topology.SniffingModeOn
	SniffingModeTrue  = topology.SniffingModeTrue
	SniffingModeOff   = topology.SniffingModeOff
	SniffingModeFalse = topology.SniffingModeFalse

	BlockPrivateIPsAuto  = topology.BlockPrivateIPsAuto
	BlockPrivateIPsOn    = topology.BlockPrivateIPsOn
	BlockPrivateIPsTrue  = topology.BlockPrivateIPsTrue
	BlockPrivateIPsOff   = topology.BlockPrivateIPsOff
	BlockPrivateIPsFalse = topology.BlockPrivateIPsFalse
)

var ErrInvalidExternalDest = topology.ErrInvalidExternalDest

// Core-agnostic topology domain types aliased from internal/topology.
type (
	NodeConfig             = topology.NodeConfig
	ChainHopConfig         = topology.ChainHopConfig
	ChainConfig            = topology.ChainConfig
	SubscriptionBinding    = topology.SubscriptionBinding
	ClusterState           = topology.ClusterState
	SubscriptionXHTTPExtra = topology.SubscriptionXHTTPExtra
	SubscriptionEndpoint   = topology.SubscriptionEndpoint
	SubscriptionOptions    = topology.SubscriptionOptions
	InboundUser            = topology.InboundUser
	InboundUserList        = topology.InboundUserList
	VLESSClient            = topology.VLESSClient
	XHTTPXMuxSettings      = topology.XHTTPXMuxSettings
	SockoptSettings        = topology.SockoptSettings
	ManagedTLSSpec         = topology.ManagedTLSSpec
	CompiledCluster        = topology.CompiledCluster
	IPResolver             = topology.IPResolver
)

// Thin delegation wrappers preserving existing internal/xray callers.

func IsPreferTransitFamily(family string) bool   { return topology.IsPreferTransitFamily(family) }
func PrimaryTransitFamily(family string) string  { return topology.PrimaryTransitFamily(family) }
func FallbackTransitFamily(family string) string { return topology.FallbackTransitFamily(family) }
func HopUsesBalancer(h ChainHopConfig) bool      { return topology.HopUsesBalancer(h) }
func FormatChainUserEmail(email string, id int64) string {
	return topology.FormatChainUserEmail(email, id)
}
func ParseChainUserEmail(email string) (string, int64, bool) {
	return topology.ParseChainUserEmail(email)
}
func TopologicalNodeOrder(nodes []NodeConfig, chains []ChainConfig) []NodeConfig {
	return topology.TopologicalNodeOrder(nodes, chains)
}
func ComputeNodeChainRoutingSig(state ClusterState, nodeName string) string {
	return topology.ComputeNodeChainRoutingSig(state, nodeName)
}
func BuildGraphInboundUsers(state ClusterState, nodeName string) ([]InboundUserList, error) {
	return topology.BuildGraphInboundUsers(state, nodeName)
}
func BuildSubscriptionEndpointsFromChains(
	nodes []NodeConfig,
	chains []ChainConfig,
	bindings []SubscriptionBinding,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	return topology.BuildSubscriptionEndpointsFromChains(nodes, chains, bindings, opts)
}
func CollectClusterIPs(nodes []NodeConfig) []netip.Addr {
	return topology.CollectClusterIPs(nodes)
}
func EffectiveChainL4TargetPort(termNode NodeConfig, chain ChainConfig) (int, error) {
	return topology.EffectiveChainL4TargetPort(termNode, chain)
}
func ValidateExternalDest(dest string, clusterIPs []netip.Addr) error {
	return topology.ValidateExternalDest(dest, clusterIPs)
}
func ValidateExternalDestWithResolver(ctx context.Context, dest string, clusterIPs []netip.Addr, resolver IPResolver) error {
	return topology.ValidateExternalDestWithResolver(ctx, dest, clusterIPs, resolver)
}
func ValidateWGIP(raw string) error                   { return topology.ValidateWGIP(raw) }
func ValidateSNI(sni string) error                    { return topology.ValidateSNI(sni) }
func ValidatePublicDomain(raw string) (string, error) { return topology.ValidatePublicDomain(raw) }
func ValidateClientInboundTag(raw string) (string, error) {
	return topology.ValidateClientInboundTag(raw)
}
func ValidateTransitInboundTag(raw string) (string, error) {
	return topology.ValidateTransitInboundTag(raw)
}
func ValidateXPaddingBytes(raw string) error { return topology.ValidateXPaddingBytes(raw) }
func ValidateTransitTCPKeepAliveInterval(v *int) error {
	return topology.ValidateTransitTCPKeepAliveInterval(v)
}
func ValidateDialerProxyGraph(outbounds []json.RawMessage) error {
	return topology.ValidateDialerProxyGraph(outbounds)
}
func ValidatePublicEndpointAddress(raw, fieldName string) (string, bool, error) {
	return topology.ValidatePublicEndpointAddress(raw, fieldName)
}
func ValidateLocalFilePath(raw, fieldName string) error {
	return topology.ValidateLocalFilePath(raw, fieldName)
}
func ValidateHTTPHostHeader(raw, fieldName string) error {
	return topology.ValidateHTTPHostHeader(raw, fieldName)
}
func ValidateXHTTPPath(raw, fieldName string) error {
	return topology.ValidateXHTTPPath(raw, fieldName)
}
func ValidateRealityPublicKey(raw, fieldName string) error {
	return topology.ValidateRealityPublicKey(raw, fieldName)
}
func ValidateTLSSNI(raw, fieldName string) error {
	return topology.ValidateTLSSNI(raw, fieldName)
}
func ValidateExplicitPort(port int, fieldName string) error {
	return topology.ValidateExplicitPort(port, fieldName)
}
func ValidateShortID(raw string) error { return topology.ValidateShortID(raw) }
func NormalizeCoreType(ct string) (string, error) {
	return topology.NormalizeCoreType(ct)
}
func NormalizeConfigMode(mode string) (string, error) {
	return topology.NormalizeConfigMode(mode)
}
func NormalizeClientTransport(t string) (string, error) {
	return topology.NormalizeClientTransport(t)
}
func NormalizeCoreClientTransport(t string) (string, error) {
	return topology.NormalizeCoreClientTransport(t)
}
func NormalizeTransitTransport(t string) (string, error) {
	return topology.NormalizeTransitTransport(t)
}
func NormalizeCoreTransitTransport(t string) (string, error) {
	return topology.NormalizeCoreTransitTransport(t)
}
func NormalizeSingboxTransitTransport(t string) (string, error) {
	return topology.NormalizeSingboxTransitTransport(t)
}
func NormalizeFingerprint(fp string) (string, error) {
	return topology.NormalizeFingerprint(fp)
}
func NormalizeSpiderX(spx string) (string, error) {
	return topology.NormalizeSpiderX(spx)
}
func NormalizeDomainStrategy(ds string) (string, error) {
	return topology.NormalizeDomainStrategy(ds)
}
func NormalizeSniffingMode(mode string) (string, error) {
	return topology.NormalizeSniffingMode(mode)
}
func NormalizeBlockPrivateIPs(mode string) (string, error) {
	return topology.NormalizeBlockPrivateIPs(mode)
}
func NormalizeSniffingDestOverride(vals []string) ([]string, error) {
	return topology.NormalizeSniffingDestOverride(vals)
}
func NormalizeXHTTPXMux(xm *XHTTPXMuxSettings) (*XHTTPXMuxSettings, error) {
	return topology.NormalizeXHTTPXMux(xm)
}
func NormalizeSecurityMode(raw string) (string, error) {
	return topology.NormalizeSecurityMode(raw)
}
func NormalizeNoneListenAddr(raw string) (string, error) {
	return topology.NormalizeNoneListenAddr(raw)
}
func NormalizeTLSALPN(raw []string) ([]string, error) {
	return topology.NormalizeTLSALPN(raw)
}
func NormalizeXHTTPMode(raw string) (string, error) {
	return topology.NormalizeXHTTPMode(raw)
}
func NormalizeXHTTPDownloadTargetMode(raw string) (string, error) {
	return topology.NormalizeXHTTPDownloadTargetMode(raw)
}
func NormalizeXHTTPDownloadSecurity(raw string) (string, error) {
	return topology.NormalizeXHTTPDownloadSecurity(raw)
}
func NormalizeTLSCertSource(raw string) (string, error) {
	return topology.NormalizeTLSCertSource(raw)
}
func NormalizeTLSACMEChallenge(raw string) (string, error) {
	return topology.NormalizeTLSACMEChallenge(raw)
}
func IsPublicEndpointIP(raw string) bool { return topology.IsPublicEndpointIP(raw) }
func ResolveManagedTLSDomain(tlsSNI, publicDomain string) (string, error) {
	return topology.ResolveManagedTLSDomain(tlsSNI, publicDomain)
}
func ResolveManagedTLSCertPaths(certsDir, tlsSNI, publicDomain string) (string, string, string, error) {
	return topology.ResolveManagedTLSCertPaths(certsDir, tlsSNI, publicDomain)
}
func EffectiveInboundTLSCertSource(inbSource, inbCertFile, inbKeyFile, parentSource string) string {
	return topology.EffectiveInboundTLSCertSource(inbSource, inbCertFile, inbKeyFile, parentSource)
}
func ExtractNodeManagedTLSSpecs(n NodeConfig) ([]ManagedTLSSpec, error) {
	return topology.ExtractNodeManagedTLSSpecs(n)
}
func NodeHasEnabledRealityInbound(n NodeConfig) bool {
	return topology.NodeHasEnabledRealityInbound(n)
}
func CollectNodeExternalRealityDests(n NodeConfig) []string {
	return topology.CollectNodeExternalRealityDests(n)
}
func NamedInboundWireTagPrefix(tag string) string {
	return topology.NamedInboundWireTagPrefix(tag)
}
func NamedTransitInboundWireTagPrefix(tag string) string {
	return topology.NamedTransitInboundWireTagPrefix(tag)
}
func CoreSupportsClientTermination(ct string) bool {
	return topology.CoreSupportsClientTermination(ct)
}
func CoreSupportsL4Passthrough(ct string) bool {
	return topology.CoreSupportsL4Passthrough(ct)
}
func CompatibleSingboxToXrayTransitInboundPriority(proto, transport string) (int, bool) {
	return topology.CompatibleSingboxToXrayTransitInboundPriority(proto, transport)
}
func CanonicalizeUpstreamOutbound(tag string, raw json.RawMessage) (json.RawMessage, error) {
	return topology.CanonicalizeUpstreamOutbound(tag, raw)
}
func ParseCanonicalOutboundMap(raw json.RawMessage) (map[string]any, error) {
	return topology.ParseCanonicalOutboundMap(raw)
}
