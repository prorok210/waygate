package cluster

import (
	"encoding/json"
	"net/netip"
	"reflect"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// NormalizeNodeTransportForDiff normalizes a node transport string for structural diffing.
func NormalizeNodeTransportForDiff(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		return topology.ClientTransportXHTTP
	}
	return t
}

// NormalizeRealityModeForDiff normalizes a REALITY mode string for structural diffing.
func NormalizeRealityModeForDiff(raw string) string {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return topology.RealityModeSelfSteal
	}
	return m
}

// NormalizeCoreTypeForDiff normalizes a node core_type string (empty defaults to xray).
func NormalizeCoreTypeForDiff(raw string) string {
	ct := strings.ToLower(strings.TrimSpace(raw))
	if ct == "" {
		return core.CoreTypeXray
	}
	return ct
}

// NormalizeConfigModeForDiff normalizes a node config_mode string (empty defaults to managed).
func NormalizeConfigModeForDiff(raw string) string {
	cm := strings.ToLower(strings.TrimSpace(raw))
	if cm == "" {
		return core.ConfigModeManaged
	}
	return cm
}

// CanonicalMonitorIP normalizes a literal IP string to its unmapped canonical form.
func CanonicalMonitorIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return ""
	}
	return addr.Unmap().String()
}

// JSONStringsEqual reports whether two JSON object strings are structurally equal.
func JSONStringsEqual(a, b string) bool {
	ta := strings.TrimSpace(a)
	tb := strings.TrimSpace(b)
	if ta == tb {
		return true
	}
	if ta == "" {
		ta = "{}"
	}
	if tb == "" {
		tb = "{}"
	}
	var va, vb any
	if err := json.Unmarshal([]byte(ta), &va); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(tb), &vb); err != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// NodeStructuralConfigChanged compares prev and cur node configurations and reports whether
// any structural config changed and whether transit-facing fields changed.
func NodeStructuralConfigChanged(prev, cur store.Node) (changed bool, transitFacingChanged bool) {
	transitFacingChanged = nodeTransitConfigChanged(prev, cur)
	changed = transitFacingChanged || nodeLocalConfigChanged(prev, cur)
	return changed, transitFacingChanged
}

func nodeTransitConfigChanged(prev, cur store.Node) bool {
	prevCore := NormalizeCoreTypeForDiff(prev.CoreType)
	curCore := NormalizeCoreTypeForDiff(cur.CoreType)
	if prevCore != curCore {
		return true
	}
	if prevCore != core.CoreTypeXray && !JSONStringsEqual(prev.CoreConfigJSON, cur.CoreConfigJSON) {
		return true
	}
	if prevCore == core.CoreTypeXray && XrayCoreTransitFieldsChanged(prev.CoreConfigJSON, cur.CoreConfigJSON) {
		return true
	}
	return nodeTransitIPOrTransportChanged(prev, cur) || nodeTransitKeysOrMuxChanged(prev, cur)
}

func nodeTransitIPOrTransportChanged(prev, cur store.Node) bool {
	return prev.TransitPort != cur.TransitPort ||
		NormalizeNodeTransportForDiff(prev.TransitTransport) != NormalizeNodeTransportForDiff(cur.TransitTransport) ||
		CanonicalMonitorIP(prev.PublicIPv4) != CanonicalMonitorIP(cur.PublicIPv4) ||
		CanonicalMonitorIP(prev.PublicIPv6) != CanonicalMonitorIP(cur.PublicIPv6) ||
		strings.TrimSpace(prev.PublicDomain) != strings.TrimSpace(cur.PublicDomain) ||
		CanonicalMonitorIP(prev.WGIP) != CanonicalMonitorIP(cur.WGIP)
}

func nodeTransitKeysOrMuxChanged(prev, cur store.Node) bool {
	return strings.TrimSpace(prev.RealitySNI) != strings.TrimSpace(cur.RealitySNI) ||
		strings.TrimSpace(prev.RealityPublicKey) != strings.TrimSpace(cur.RealityPublicKey) ||
		strings.TrimSpace(prev.RealityShortID) != strings.TrimSpace(cur.RealityShortID) ||
		prev.ExitSNIMux != cur.ExitSNIMux ||
		prev.DirectPort != cur.DirectPort
}

// XrayCoreTransitFieldsChanged reports whether transit-relevant Xray core_config fields differ.
func XrayCoreTransitFieldsChanged(prevJSON, curJSON string) bool {
	if strings.TrimSpace(prevJSON) == strings.TrimSpace(curJSON) {
		return false
	}
	var prevCfg, curCfg driverxray.XrayCoreConfig
	_ = json.Unmarshal([]byte(prevJSON), &prevCfg)
	_ = json.Unmarshal([]byte(curJSON), &curCfg)
	return string(projectXrayTransitConfigForDiff(prevCfg)) != string(projectXrayTransitConfigForDiff(curCfg))
}

func projectXrayTransitConfigForDiff(cfg driverxray.XrayCoreConfig) []byte {
	normSec := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			return topology.SecurityModeReality
		}
		return s
	}
	normTransitTransport := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return topology.TransitTransportXHTTP
		}
		return s
	}
	b, _ := json.Marshal(struct {
		SecurityMode           string                               `json:"security_mode"`
		TLSSNI                 string                               `json:"tls_sni,omitempty"`
		TransitTransport       string                               `json:"transit_transport"`
		TransitPort            int                                  `json:"transit_port,omitempty"`
		TransitSecurityMode    string                               `json:"transit_security_mode"`
		TransitTLSCertSource   string                               `json:"transit_tls_cert_source,omitempty"`
		TransitTLSChallenge    string                               `json:"transit_tls_acme_challenge,omitempty"`
		TransitTLSCertFile     string                               `json:"transit_tls_cert_file,omitempty"`
		TransitTLSKeyFile      string                               `json:"transit_tls_key_file,omitempty"`
		TransitSNI             string                               `json:"transit_sni,omitempty"`
		TransitALPN            []string                             `json:"transit_alpn,omitempty"`
		TransitNoneListenAddr  string                               `json:"transit_none_listen_addr,omitempty"`
		TransitCDNHost         string                               `json:"transit_cdn_host,omitempty"`
		TransitCDNPort         int                                  `json:"transit_cdn_port,omitempty"`
		TransitXHTTPPath       string                               `json:"transit_xhttp_path,omitempty"`
		TransitXHTTPMode       string                               `json:"transit_xhttp_mode,omitempty"`
		TransitXHTTPHost       string                               `json:"transit_xhttp_host,omitempty"`
		TransitWSPath          string                               `json:"transit_ws_path,omitempty"`
		TransitWSHost          string                               `json:"transit_ws_host,omitempty"`
		TransitGRPCServiceName string                               `json:"transit_grpc_service_name,omitempty"`
		TransitHTTPUpgradePath string                               `json:"transit_httpupgrade_path,omitempty"`
		TransitHTTPUpgradeHost string                               `json:"transit_httpupgrade_host,omitempty"`
		ShortIDs               []string                             `json:"short_ids,omitempty"`
		TransitXMux            *driverxray.XrayXMuxConfig           `json:"transit_xmux,omitempty"`
		Sockopt                *driverxray.XraySockoptConfig        `json:"sockopt,omitempty"`
		ClientInbounds         []driverxray.XrayClientInboundConfig `json:"client_inbounds,omitempty"`
	}{
		SecurityMode:           normSec(cfg.SecurityMode),
		TLSSNI:                 strings.ToLower(strings.TrimSpace(cfg.TLSSNI)),
		TransitTransport:       normTransitTransport(cfg.TransitTransport),
		TransitPort:            cfg.TransitPort,
		TransitSecurityMode:    normSec(cfg.TransitSecurityMode),
		TransitTLSCertSource:   strings.ToLower(strings.TrimSpace(cfg.TransitTLSCertSource)),
		TransitTLSChallenge:    strings.ToLower(strings.TrimSpace(cfg.TransitTLSACMEChallenge)),
		TransitTLSCertFile:     strings.TrimSpace(cfg.TransitTLSCertFile),
		TransitTLSKeyFile:      strings.TrimSpace(cfg.TransitTLSKeyFile),
		TransitSNI:             strings.ToLower(strings.TrimSpace(cfg.TransitSNI)),
		TransitALPN:            cfg.TransitALPN,
		TransitNoneListenAddr:  strings.TrimSpace(cfg.TransitNoneListenAddr),
		TransitCDNHost:         strings.ToLower(strings.TrimSpace(cfg.TransitCDNHost)),
		TransitCDNPort:         cfg.TransitCDNPort,
		TransitXHTTPPath:       cfg.TransitXHTTPPath,
		TransitXHTTPMode:       strings.ToLower(strings.TrimSpace(cfg.TransitXHTTPMode)),
		TransitXHTTPHost:       strings.ToLower(strings.TrimSpace(cfg.TransitXHTTPHost)),
		TransitWSPath:          cfg.TransitWSPath,
		TransitWSHost:          strings.ToLower(strings.TrimSpace(cfg.TransitWSHost)),
		TransitGRPCServiceName: strings.TrimSpace(cfg.TransitGRPCServiceName),
		TransitHTTPUpgradePath: cfg.TransitHTTPUpgradePath,
		TransitHTTPUpgradeHost: strings.ToLower(strings.TrimSpace(cfg.TransitHTTPUpgradeHost)),
		ShortIDs:               cfg.ShortIDs,
		TransitXMux:            cfg.TransitXMux,
		Sockopt:                cfg.Sockopt,
		ClientInbounds:         cfg.ClientInbounds,
	})
	return b
}

func nodeLocalConfigChanged(prev, cur store.Node) bool {
	return NormalizeConfigModeForDiff(prev.ConfigMode) != NormalizeConfigModeForDiff(cur.ConfigMode) ||
		!JSONStringsEqual(prev.CoreConfigJSON, cur.CoreConfigJSON) ||
		NormalizeNodeTransportForDiff(prev.ClientTransport) != NormalizeNodeTransportForDiff(cur.ClientTransport) ||
		NormalizeRealityModeForDiff(prev.RealityMode) != NormalizeRealityModeForDiff(cur.RealityMode) ||
		strings.TrimSpace(prev.RealityDest) != strings.TrimSpace(cur.RealityDest) ||
		prev.CoverTLSPort != cur.CoverTLSPort ||
		prev.DirectPort != cur.DirectPort ||
		prev.ExitSNIMux != cur.ExitSNIMux ||
		prev.RealityPrivateKeyEnc != cur.RealityPrivateKeyEnc ||
		prev.Enabled != cur.Enabled
}
