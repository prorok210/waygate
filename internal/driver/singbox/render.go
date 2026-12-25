package singbox

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func buildSingboxWireConfig(plan *CompiledNodePlan, buildTags *proto.CoreBuildTags) (map[string]any, error) {
	doc := map[string]any{
		"log": map[string]any{
			"level":     plan.Config.EffectiveLogLevel(),
			"timestamp": true,
		},
		"dns": buildSingboxDNS(plan.Config.DomainStrategy),
	}

	inbounds := make([]any, 0, len(plan.ClientGroups)+len(plan.TransitInbounds))
	var rules []any
	if plan.Config.EffectiveSniff() {
		rules = append(rules, map[string]any{"action": "sniff"})
	}
	if plan.BlockPrivateIPs {
		rules = append(rules, map[string]any{"ip_is_private": true, "action": "reject"})
	}
	for _, rr := range plan.RoutingRules {
		rules = append(rules, rr)
	}

	_, includeClash := ResolveSingboxAPIFeatures(buildTags)
	for _, grp := range plan.ClientGroups {
		renderedInb, err := renderSingboxClientInbound(grp, plan.Node.TLSCertsDir, plan.Node.PublicDomain)
		if err != nil {
			return nil, err
		}
		inbounds = append(inbounds, renderedInb)
		rules = append(rules, renderSingboxClientRules(grp, includeClash)...)
	}
	for _, tin := range plan.TransitInbounds {
		renderedTin, err := renderSingboxTransitInbound(tin, plan.Node.TLSCertsDir, plan.Node.PublicDomain)
		if err != nil {
			return nil, err
		}
		inbounds = append(inbounds, renderedTin)
	}
	for _, tr := range plan.TransitRoutes {
		rules = append(rules, renderSingboxTransitRule(tr))
	}

	outbounds, endpoints, err := buildSingboxOutboundsAndEndpoints(plan)
	if err != nil {
		return nil, err
	}

	// Unmatched traffic is rejected fail-closed.
	rules = append(rules, map[string]any{"action": "reject"})

	doc["inbounds"] = inbounds
	if len(endpoints) > 0 {
		doc["endpoints"] = endpoints
	}
	doc["outbounds"] = outbounds
	doc["route"] = map[string]any{
		"rules":                   rules,
		"final":                   "direct",
		"auto_detect_interface":   true,
		"default_domain_resolver": "local",
	}
	if exp := buildSingboxExperimental(plan, buildTags); len(exp) > 0 {
		doc["experimental"] = exp
	}
	return doc, nil
}

// ResolveSingboxAPIFeatures determines whether managed sing-box configs should emit
// experimental.v2ray_api and experimental.clash_api based on inspected build tags.
// When build tags are unknown (before the first agent health check or on older agents),
// it defaults to omitting v2ray_api and keeping clash_api to match official SagerNet releases.
func ResolveSingboxAPIFeatures(tags *proto.CoreBuildTags) (includeV2Ray, includeClash bool) {
	if tags == nil || !tags.Known {
		return false, true
	}
	return tags.HasV2RayAPI, tags.HasClashAPI
}

func buildSingboxExperimental(plan *CompiledNodePlan, buildTags *proto.CoreBuildTags) map[string]any {
	includeV2Ray, includeClash := ResolveSingboxAPIFeatures(buildTags)
	if !includeV2Ray && !includeClash {
		return nil
	}
	exp := make(map[string]any, 2)
	if includeV2Ray {
		exp["v2ray_api"] = map[string]any{
			"listen": fmt.Sprintf("127.0.0.1:%d", topology.DefaultAPIPort),
			"stats": map[string]any{
				"enabled": true,
				"users":   collectSingboxStatsUsers(plan),
			},
		}
	}
	if includeClash {
		exp["clash_api"] = map[string]any{
			"external_controller": fmt.Sprintf("127.0.0.1:%d", topology.DefaultSingboxClashAPIPort),
		}
	}
	return exp
}

// collectSingboxStatsUsers collects sorted unique entry-hop client user emails
// (<xrayEmail>#c<chainID>) from ClientGroups only, excluding TransitInbounds so
// multi-hop transit traffic is never double-counted.
func collectSingboxStatsUsers(plan *CompiledNodePlan) []string {
	seen := make(map[string]struct{})
	for _, grp := range plan.ClientGroups {
		for _, u := range grp.Users {
			email := strings.TrimSpace(u.Email)
			if email == "" {
				continue
			}
			seen[email] = struct{}{}
		}
	}
	users := make([]string, 0, len(seen))
	for email := range seen {
		users = append(users, email)
	}
	sort.Strings(users)
	return users
}

func buildSingboxDNS(strategy string) map[string]any {
	dnsCfg := map[string]any{
		"servers": []any{
			map[string]any{"tag": "local", "type": "local"},
		},
		"final": "local",
	}
	if strategy != "" && strategy != SingboxDomainStrategyAuto {
		dnsCfg["strategy"] = strategy
	}
	return dnsCfg
}

func renderSingboxClientInbound(grp ClientGroupPlan, certsDir, publicDomain string) (map[string]any, error) {
	inb := grp.Inbound
	m := map[string]any{
		"type":        inb.Protocol,
		"tag":         grp.WireTag,
		"listen":      grp.Listen,
		"listen_port": grp.Port,
	}
	var err error
	switch inb.Protocol {
	case topology.ClientProtocolHysteria2:
		err = populateSingboxHysteria2Inbound(m, grp, certsDir, publicDomain)
	case topology.ClientProtocolTUIC:
		err = populateSingboxTUICInbound(m, grp, certsDir, publicDomain)
	case topology.ClientProtocolAnyTLS:
		err = populateSingboxAnyTLSInbound(m, grp, certsDir, publicDomain)
	default:
		err = populateSingboxVLESSInbound(m, grp, certsDir, publicDomain)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func populateSingboxHysteria2Inbound(m map[string]any, grp ClientGroupPlan, certsDir, publicDomain string) error {
	inb := grp.Inbound
	users := make([]any, 0, len(grp.Users))
	for _, u := range grp.Users {
		users = append(users, map[string]any{
			"name":     u.Email,
			"password": u.ID,
		})
	}
	m["users"] = users
	tlsCfg, err := buildSingboxServerTLS(inb, []string{"h3"}, certsDir, publicDomain)
	if err != nil {
		return err
	}
	m["tls"] = tlsCfg
	if inb.UpMbps > 0 {
		m["up_mbps"] = inb.UpMbps
	}
	if inb.DownMbps > 0 {
		m["down_mbps"] = inb.DownMbps
	}
	if inb.IgnoreClientBandwidth {
		m["ignore_client_bandwidth"] = true
	}
	if inb.Obfs == "salamander" {
		m["obfs"] = map[string]any{
			"type":     "salamander",
			"password": inb.ObfsPassword,
		}
	}
	if wireMasq := inb.Masquerade.ToWireValue(); wireMasq != nil {
		m["masquerade"] = wireMasq
	}
	return nil
}

func populateSingboxTUICInbound(m map[string]any, grp ClientGroupPlan, certsDir, publicDomain string) error {
	inb := grp.Inbound
	users := make([]any, 0, len(grp.Users))
	for _, u := range grp.Users {
		users = append(users, map[string]any{
			"name":     u.Email,
			"uuid":     u.ID,
			"password": u.ID,
		})
	}
	m["users"] = users
	cc := inb.CongestionControl
	if cc == "" {
		cc = SingboxDefaultCongestionCtrl
	}
	m["congestion_control"] = cc
	if inb.AuthTimeout != "" {
		m["auth_timeout"] = inb.AuthTimeout
	}
	if inb.ZeroRTTHandshake {
		m["zero_rtt_handshake"] = true
	}
	if inb.Heartbeat != "" {
		m["heartbeat"] = inb.Heartbeat
	}
	tlsCfg, err := buildSingboxServerTLS(inb, []string{"h3"}, certsDir, publicDomain)
	if err != nil {
		return err
	}
	m["tls"] = tlsCfg
	return nil
}

func populateSingboxAnyTLSInbound(m map[string]any, grp ClientGroupPlan, certsDir, publicDomain string) error {
	inb := grp.Inbound
	users := make([]any, 0, len(grp.Users))
	for _, u := range grp.Users {
		users = append(users, map[string]any{
			"name":     u.Email,
			"password": u.ID,
		})
	}
	m["users"] = users
	if len(inb.PaddingScheme) > 0 {
		m["padding_scheme"] = append([]string(nil), inb.PaddingScheme...)
	}
	if inb.Fallback != nil {
		m["fallback"] = map[string]any{
			"server":      inb.Fallback.Server,
			"server_port": inb.Fallback.ServerPort,
		}
	}
	tlsCfg, err := buildSingboxServerTLS(inb, nil, certsDir, publicDomain)
	if err != nil {
		return err
	}
	m["tls"] = tlsCfg
	return nil
}

func populateSingboxVLESSInbound(m map[string]any, grp ClientGroupPlan, certsDir, publicDomain string) error {
	inb := grp.Inbound
	users := make([]any, 0, len(grp.Users))
	for _, u := range grp.Users {
		uMap := map[string]any{
			"name": u.Email,
			"uuid": u.ID,
		}
		if u.Flow != "" {
			uMap["flow"] = u.Flow
		}
		users = append(users, uMap)
	}
	m["users"] = users

	switch inb.SecurityMode {
	case topology.SecurityModeReality:
		m["tls"] = map[string]any{
			"enabled":     true,
			"server_name": inb.RealitySNI,
			"reality": map[string]any{
				"enabled": true,
				"handshake": map[string]any{
					"server":      grp.RealityDestHost,
					"server_port": grp.RealityDestPort,
				},
				"private_key": grp.RealityPrivateKey,
				"short_id":    append([]string(nil), grp.RealityShortIDs...),
			},
		}
	case topology.SecurityModeTLS:
		tlsCfg, err := buildSingboxServerTLS(inb, nil, certsDir, publicDomain)
		if err != nil {
			return err
		}
		m["tls"] = tlsCfg
	}

	if tr := buildSingboxInboundTransport(inb.Transport, inb.WSPath, inb.WSHost, inb.GRPCServiceName); tr != nil {
		m["transport"] = tr
	}
	return nil
}

func buildSingboxServerTLS(inb InboundConfig, defaultALPN []string, certsDir, publicDomain string) (map[string]any, error) {
	certPath := inb.TLSCertFile
	keyPath := inb.TLSKeyFile
	serverName := inb.TLSSNI
	if inb.TLSCertSource == topology.TLSCertSourceManagedACME && (strings.TrimSpace(certPath) == "" || strings.TrimSpace(keyPath) == "") {
		resolvedCert, resolvedKey, domain, err := topology.ResolveManagedTLSCertPaths(certsDir, inb.TLSSNI, publicDomain)
		if err != nil {
			return nil, fmt.Errorf("core: singbox client_inbound %q: %w", inb.Tag, err)
		}
		certPath = resolvedCert
		keyPath = resolvedKey
		serverName = domain
	}
	tlsCfg := map[string]any{
		"enabled":          true,
		"certificate_path": certPath,
		"key_path":         keyPath,
	}
	if serverName != "" {
		tlsCfg["server_name"] = serverName
	}
	alpn := inb.TLSALPN
	if len(alpn) == 0 {
		alpn = defaultALPN
	}
	if len(alpn) > 0 {
		tlsCfg["alpn"] = append([]string(nil), alpn...)
	}
	return tlsCfg, nil
}

func buildSingboxInboundTransport(transport, wsPath, wsHost, grpcSvc string) map[string]any {
	switch transport {
	case topology.ClientTransportWS:
		ws := map[string]any{
			"type": "ws",
			"path": core.FirstNonEmpty(wsPath, topology.DefaultWSPath),
		}
		if wsHost != "" {
			ws["headers"] = map[string]any{"Host": wsHost}
		}
		return ws
	case topology.ClientTransportGRPC:
		return map[string]any{
			"type":         "grpc",
			"service_name": core.FirstNonEmpty(grpcSvc, topology.DefaultGRPCServiceName),
		}
	default:
		return nil
	}
}

// maxSingboxPerUserClashRules bounds per-user auth_user rule expansion on a single
// inbound so massive deployments stay within compact config sizes while typical
// clusters get exact per-user attribution in clash_api /connections.
const maxSingboxPerUserClashRules = 1024

func renderSingboxClientRules(grp ClientGroupPlan, perUserAuthRules bool) []any {
	rules, secondaryEmails := renderSingboxSecondaryUserRules(grp.WireTag, grp.SecondaryChainUserRoutes, perUserAuthRules)

	if perUserAuthRules && (grp.PrimaryIsBlackhole || grp.PrimaryOutboundTag != "") {
		primaryEmails := collectPrimarySingboxClientEmails(grp.Users, secondaryEmails)
		if len(primaryEmails) > 0 && len(primaryEmails) <= maxSingboxPerUserClashRules {
			for _, email := range primaryEmails {
				rules = append(rules, buildSingboxAuthUserRule(grp.WireTag, []string{email}, grp.PrimaryOutboundTag, grp.PrimaryIsBlackhole))
			}
		}
	}

	if grp.PrimaryIsBlackhole {
		rules = append(rules, map[string]any{
			"inbound": []string{grp.WireTag},
			"action":  "reject",
		})
	} else if grp.PrimaryOutboundTag != "" {
		rules = append(rules, map[string]any{
			"inbound":  []string{grp.WireTag},
			"outbound": grp.PrimaryOutboundTag,
		})
	}
	return rules
}

func renderSingboxSecondaryUserRules(wireTag string, routes []UserRoutePlan, perUserAuthRules bool) ([]any, map[string]struct{}) {
	var rules []any
	secondaryEmails := make(map[string]struct{})
	for _, sr := range routes {
		for _, email := range sr.Emails {
			if trimmed := strings.TrimSpace(email); trimmed != "" {
				secondaryEmails[trimmed] = struct{}{}
			}
		}
		if perUserAuthRules && len(sr.Emails) > 1 && len(sr.Emails) <= maxSingboxPerUserClashRules {
			for _, email := range sr.Emails {
				if trimmed := strings.TrimSpace(email); trimmed != "" {
					rules = append(rules, buildSingboxAuthUserRule(wireTag, []string{trimmed}, sr.OutboundTag, sr.IsBlackhole))
				}
			}
			continue
		}
		rules = append(rules, buildSingboxAuthUserRule(wireTag, append([]string(nil), sr.Emails...), sr.OutboundTag, sr.IsBlackhole))
	}
	return rules, secondaryEmails
}

func buildSingboxAuthUserRule(inboundTag string, emails []string, outboundTag string, isBlackhole bool) map[string]any {
	rule := map[string]any{
		"inbound":   []string{inboundTag},
		"auth_user": emails,
	}
	if isBlackhole {
		rule["action"] = "reject"
	} else {
		rule["outbound"] = outboundTag
	}
	return rule
}

func collectPrimarySingboxClientEmails(users []topology.VLESSClient, secondaryEmails map[string]struct{}) []string {
	if len(users) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(users))
	out := make([]string, 0, len(users))
	for _, u := range users {
		email := strings.TrimSpace(u.Email)
		if email == "" {
			continue
		}
		if _, isSec := secondaryEmails[email]; isSec {
			continue
		}
		if _, dup := seen[email]; dup {
			continue
		}
		seen[email] = struct{}{}
		out = append(out, email)
	}
	sort.Strings(out)
	return out
}

func renderSingboxTransitInbound(tin TransitInboundPlan, certsDir, publicDomain string) (map[string]any, error) {
	if !tin.IsWG0 {
		switch core.FirstNonEmpty(tin.Protocol, topology.ClientProtocolVLESS) {
		case topology.ClientProtocolAnyTLS:
			return renderSingboxAnyTLSTransitInbound(tin, certsDir, publicDomain)
		case topology.ClientProtocolHysteria2:
			return renderSingboxHysteria2TransitInbound(tin, certsDir, publicDomain)
		}
	}
	users := make([]any, 0, len(tin.Users))
	for _, u := range tin.Users {
		uMap := map[string]any{
			"name": u.Email,
			"uuid": u.ID,
		}
		if u.Flow != "" {
			uMap["flow"] = u.Flow
		}
		users = append(users, uMap)
	}
	m := map[string]any{
		"type":        "vless",
		"tag":         tin.Tag,
		"listen":      tin.Listen,
		"listen_port": tin.Port,
		"users":       users,
	}
	if tin.IsWG0 {
		return m, nil
	}
	secMode := core.FirstNonEmpty(tin.SecurityMode, topology.SecurityModeReality)
	switch secMode {
	case topology.SecurityModeTLS:
		tlsCfg, err := buildSingboxServerTLS(InboundConfig{
			Tag:           tin.Tag,
			TLSCertSource: tin.TLSCertSource,
			TLSCertFile:   tin.TLSCertFile,
			TLSKeyFile:    tin.TLSKeyFile,
			TLSSNI:        tin.TLSSNI,
			TLSALPN:       tin.TLSALPN,
		}, nil, certsDir, publicDomain)
		if err != nil {
			return nil, err
		}
		m["tls"] = tlsCfg
	case topology.SecurityModeNone:
		// Plaintext loopback-only listener behind an external TLS terminator / CDN.
	default:
		m["tls"] = map[string]any{
			"enabled":     true,
			"server_name": tin.RealitySNI,
			"reality": map[string]any{
				"enabled": true,
				"handshake": map[string]any{
					"server":      tin.RealityDestHost,
					"server_port": tin.RealityDestPort,
				},
				"private_key": tin.RealityPrivateKey,
				"short_id":    append([]string(nil), tin.RealityShortIDs...),
			},
		}
	}
	if tr := buildSingboxInboundTransport(tin.Transport, tin.WSPath, tin.WSHost, tin.GRPCServiceName); tr != nil {
		m["transport"] = tr
	}
	return m, nil
}

func renderSingboxAnyTLSTransitInbound(tin TransitInboundPlan, certsDir, publicDomain string) (map[string]any, error) {
	users := make([]any, 0, len(tin.Users))
	for _, u := range tin.Users {
		users = append(users, map[string]any{
			"name":     u.Email,
			"password": u.ID,
		})
	}
	tlsCfg, err := buildSingboxServerTLS(InboundConfig{
		Tag:           tin.Tag,
		TLSCertSource: tin.TLSCertSource,
		TLSCertFile:   tin.TLSCertFile,
		TLSKeyFile:    tin.TLSKeyFile,
		TLSSNI:        tin.TLSSNI,
		TLSALPN:       tin.TLSALPN,
	}, nil, certsDir, publicDomain)
	if err != nil {
		return nil, err
	}
	m := map[string]any{
		"type":        topology.ClientProtocolAnyTLS,
		"tag":         tin.Tag,
		"listen":      tin.Listen,
		"listen_port": tin.Port,
		"users":       users,
		"tls":         tlsCfg,
	}
	if len(tin.PaddingScheme) > 0 {
		m["padding_scheme"] = append([]string(nil), tin.PaddingScheme...)
	}
	if tin.Fallback != nil {
		m["fallback"] = map[string]any{
			"server":      tin.Fallback.Server,
			"server_port": tin.Fallback.ServerPort,
		}
	}
	return m, nil
}

func renderSingboxHysteria2TransitInbound(tin TransitInboundPlan, certsDir, publicDomain string) (map[string]any, error) {
	users := make([]any, 0, len(tin.Users))
	for _, u := range tin.Users {
		users = append(users, map[string]any{
			"name":     u.Email,
			"password": u.ID,
		})
	}
	tlsCfg, err := buildSingboxServerTLS(InboundConfig{
		Tag:           tin.Tag,
		TLSCertSource: tin.TLSCertSource,
		TLSCertFile:   tin.TLSCertFile,
		TLSKeyFile:    tin.TLSKeyFile,
		TLSSNI:        tin.TLSSNI,
		TLSALPN:       tin.TLSALPN,
	}, []string{"h3"}, certsDir, publicDomain)
	if err != nil {
		return nil, err
	}
	m := map[string]any{
		"type":        topology.ClientProtocolHysteria2,
		"tag":         tin.Tag,
		"listen":      tin.Listen,
		"listen_port": tin.Port,
		"users":       users,
		"tls":         tlsCfg,
	}
	if tin.UpMbps > 0 {
		m["up_mbps"] = tin.UpMbps
	}
	if tin.DownMbps > 0 {
		m["down_mbps"] = tin.DownMbps
	}
	if tin.Obfs == "salamander" && tin.ObfsPassword != "" {
		m["obfs"] = map[string]any{
			"type":     "salamander",
			"password": tin.ObfsPassword,
		}
	}
	return m, nil
}

func renderSingboxTransitRule(tr TransitRoutePlan) map[string]any {
	r := map[string]any{
		"inbound":   append([]string(nil), tr.InboundTags...),
		"auth_user": []string{tr.UserEmail},
	}
	if tr.IsBlackhole {
		r["action"] = "reject"
	} else {
		r["outbound"] = tr.OutboundTag
	}
	return r
}

func buildSingboxOutboundsAndEndpoints(plan *CompiledNodePlan) ([]any, []any, error) {
	var outbounds []any
	var endpoints []any

	defaultInterval := plan.Config.EffectiveURLTestInterval()
	defaultTolerance := plan.Config.EffectiveURLTestTolerance()
	for _, bal := range plan.PreferBalancers {
		interval := core.FirstNonEmpty(bal.Interval, defaultInterval)
		tolerance := bal.Tolerance
		if tolerance <= 0 {
			tolerance = defaultTolerance
		}
		outbounds = append(outbounds, map[string]any{
			"type":                        "urltest",
			"tag":                         bal.Tag,
			"outbounds":                   append([]string(nil), bal.Outbounds...),
			"url":                         topology.DefaultObservatoryProbeURL,
			"interval":                    interval,
			"tolerance":                   tolerance,
			"interrupt_exist_connections": false,
		})
	}
	for _, nh := range plan.NextHopOutbounds {
		outbounds = append(outbounds, renderSingboxNextHopOutbound(nh))
	}
	for _, gw := range plan.GatewayOutbounds {
		item, isEndpoint, err := renderSingboxGatewayOutbound(gw.Tag, gw.GatewayConfig)
		if err != nil {
			return nil, nil, err
		}
		if isEndpoint {
			endpoints = append(endpoints, item)
		} else {
			outbounds = append(outbounds, item)
		}
	}
	outbounds = append(outbounds, map[string]any{
		"type": "direct",
		"tag":  "direct",
	})
	return outbounds, endpoints, nil
}

func renderSingboxNextHopOutbound(nh NextHopOutboundPlan) map[string]any {
	if !nh.IsWG0 {
		switch core.FirstNonEmpty(nh.Protocol, topology.ClientProtocolVLESS) {
		case topology.ClientProtocolAnyTLS:
			return renderSingboxAnyTLSNextHopOutbound(nh)
		case topology.ClientProtocolHysteria2:
			return renderSingboxHysteria2NextHopOutbound(nh)
		}
	}
	ob := map[string]any{
		"type":            "vless",
		"tag":             nh.Tag,
		"server":          nh.Address,
		"server_port":     nh.Port,
		"uuid":            nh.UUID,
		"packet_encoding": "xudp",
	}
	if nh.IsWG0 {
		return ob
	}
	applySingboxNextHopDomainResolver(ob, nh.DomainStrategy)
	if nh.Transport == topology.TransitTransportVision {
		ob["flow"] = topology.VLESSFlowVision
	}
	ob["tls"] = buildSingboxNextHopTLS(nh)
	if tr := buildSingboxOutboundTransport(nh.Transport, nh.WSPath, nh.WSHost, nh.GRPCServiceName); tr != nil {
		ob["transport"] = tr
	}
	return ob
}

func renderSingboxAnyTLSNextHopOutbound(nh NextHopOutboundPlan) map[string]any {
	ob := map[string]any{
		"type":        topology.ClientProtocolAnyTLS,
		"tag":         nh.Tag,
		"server":      nh.Address,
		"server_port": nh.Port,
		"password":    nh.UUID,
		"tls":         buildSingboxNextHopTLS(nh),
	}
	applySingboxNextHopDomainResolver(ob, nh.DomainStrategy)
	if nh.IdleSessionCheckInterval != "" {
		ob["idle_session_check_interval"] = nh.IdleSessionCheckInterval
	}
	if nh.IdleSessionTimeout != "" {
		ob["idle_session_timeout"] = nh.IdleSessionTimeout
	}
	if nh.MinIdleSession > 0 {
		ob["min_idle_session"] = nh.MinIdleSession
	}
	return ob
}

func renderSingboxHysteria2NextHopOutbound(nh NextHopOutboundPlan) map[string]any {
	tlsCfg := map[string]any{
		"enabled":     true,
		"server_name": core.FirstNonEmpty(nh.TLSSNI, nh.Address),
		"alpn":        []string{"h3"},
	}
	ob := map[string]any{
		"type":        topology.ClientProtocolHysteria2,
		"tag":         nh.Tag,
		"server":      nh.Address,
		"server_port": nh.Port,
		"password":    nh.UUID,
		"tls":         tlsCfg,
	}
	applySingboxNextHopDomainResolver(ob, nh.DomainStrategy)
	if nh.UpMbps > 0 {
		ob["up_mbps"] = nh.UpMbps
	}
	if nh.DownMbps > 0 {
		ob["down_mbps"] = nh.DownMbps
	}
	if nh.Obfs == "salamander" && nh.ObfsPassword != "" {
		ob["obfs"] = map[string]any{
			"type":     "salamander",
			"password": nh.ObfsPassword,
		}
	}
	return ob
}

func applySingboxNextHopDomainResolver(ob map[string]any, domainStrategy string) {
	switch domainStrategy {
	case "UseIPv4":
		ob["domain_resolver"] = map[string]any{"server": "local", "strategy": "ipv4_only"}
	case "UseIPv6":
		ob["domain_resolver"] = map[string]any{"server": "local", "strategy": "ipv6_only"}
	}
}

func buildSingboxNextHopTLS(nh NextHopOutboundPlan) map[string]any {
	utls := map[string]any{
		"enabled":     true,
		"fingerprint": core.FirstNonEmpty(nh.Fingerprint, topology.DefaultFingerprint),
	}
	if nh.SecurityMode == topology.SecurityModeTLS || nh.SecurityMode == topology.SecurityModeNone {
		tlsCfg := map[string]any{
			"enabled":     true,
			"server_name": nh.TLSSNI,
			"utls":        utls,
		}
		if len(nh.TLSALPN) > 0 {
			tlsCfg["alpn"] = append([]string(nil), nh.TLSALPN...)
		}
		return tlsCfg
	}
	return map[string]any{
		"enabled":     true,
		"server_name": nh.RealitySNI,
		"utls":        utls,
		"reality": map[string]any{
			"enabled":    true,
			"public_key": nh.RealityPubKey,
			"short_id":   nh.RealityShortID,
		},
	}
}

func buildSingboxOutboundTransport(network, path, host, grpcSvc string) map[string]any {
	switch network {
	case topology.TransitTransportWS:
		ws := map[string]any{
			"type": "ws",
			"path": core.FirstNonEmpty(path, topology.DefaultWSPath),
		}
		if host != "" {
			ws["headers"] = map[string]any{"Host": host}
		}
		return ws
	case topology.TransitTransportGRPC:
		return map[string]any{
			"type":         "grpc",
			"service_name": core.FirstNonEmpty(grpcSvc, topology.DefaultGRPCServiceName),
		}
	default:
		return nil
	}
}

func renderSingboxGatewayOutbound(tag string, cfg *upstream.NormalizedConfig) (map[string]any, bool, error) {
	if cfg == nil {
		return nil, false, fmt.Errorf("core: missing normalized gateway config for %q", tag)
	}
	spec, err := cfg.Validate(upstream.ValidateOptions{})
	if err != nil {
		return nil, false, fmt.Errorf("core: invalid gateway config for %q: %w", tag, err)
	}
	if spec.Protocol == upstream.ProtocolWireGuard {
		ep, werr := renderSingboxWireGuardGateway(tag, spec)
		return ep, true, werr
	}
	ob, stream, err := renderSingboxProxyGateway(tag, spec)
	if err != nil {
		return nil, false, err
	}
	if stream != nil {
		if err := applySingboxGatewayStream(ob, *stream); err != nil {
			return nil, false, err
		}
	}
	return ob, false, nil
}

func renderSingboxProxyGateway(tag string, spec *upstream.NormalizedConfig) (map[string]any, *upstream.StreamSpec, error) {
	switch spec.Protocol {
	case upstream.ProtocolVLESS:
		return renderSingboxVLESSGateway(tag, spec)
	case upstream.ProtocolVMess:
		return renderSingboxVMessGateway(tag, spec)
	case upstream.ProtocolTrojan:
		if spec.Trojan == nil {
			return nil, nil, fmt.Errorf("core: trojan gateway missing settings")
		}
		st := spec.Trojan.Stream
		return map[string]any{
			"type":        "trojan",
			"tag":         tag,
			"server":      spec.Host,
			"server_port": spec.Port,
			"password":    spec.Trojan.Password,
		}, &st, nil
	case upstream.ProtocolShadowsocks:
		if spec.SS == nil {
			return nil, nil, fmt.Errorf("core: shadowsocks gateway missing settings")
		}
		return map[string]any{
			"type":        "shadowsocks",
			"tag":         tag,
			"server":      spec.Host,
			"server_port": spec.Port,
			"method":      spec.SS.Method,
			"password":    spec.SS.Password,
		}, nil, nil
	case upstream.ProtocolSOCKS, upstream.ProtocolHTTP:
		return renderSingboxSimpleProxyGateway(tag, spec)
	default:
		return nil, nil, fmt.Errorf("core: singbox does not support gateway protocol %q", spec.Protocol)
	}
}

func renderSingboxVLESSGateway(tag string, spec *upstream.NormalizedConfig) (map[string]any, *upstream.StreamSpec, error) {
	if spec.VLESS == nil {
		return nil, nil, fmt.Errorf("core: vless gateway missing settings")
	}
	ob := map[string]any{
		"type":            "vless",
		"tag":             tag,
		"server":          spec.Host,
		"server_port":     spec.Port,
		"uuid":            spec.VLESS.UUID,
		"packet_encoding": "xudp",
	}
	if spec.VLESS.Flow != "" {
		ob["flow"] = spec.VLESS.Flow
	}
	st := spec.VLESS.Stream
	return ob, &st, nil
}

func renderSingboxVMessGateway(tag string, spec *upstream.NormalizedConfig) (map[string]any, *upstream.StreamSpec, error) {
	if spec.VMess == nil {
		return nil, nil, fmt.Errorf("core: vmess gateway missing settings")
	}
	st := spec.VMess.Stream
	return map[string]any{
		"type":        "vmess",
		"tag":         tag,
		"server":      spec.Host,
		"server_port": spec.Port,
		"uuid":        spec.VMess.UUID,
		"security":    core.FirstNonEmpty(spec.VMess.Security, "auto"),
		"alter_id":    spec.VMess.AlterID,
	}, &st, nil
}

func renderSingboxSimpleProxyGateway(tag string, spec *upstream.NormalizedConfig) (map[string]any, *upstream.StreamSpec, error) {
	ob := map[string]any{
		"type":        spec.Protocol,
		"tag":         tag,
		"server":      spec.Host,
		"server_port": spec.Port,
	}
	if spec.Protocol == upstream.ProtocolSOCKS {
		if spec.SOCKS != nil && spec.SOCKS.Username != "" {
			ob["username"] = spec.SOCKS.Username
			ob["password"] = spec.SOCKS.Password
		}
		return ob, nil, nil
	}
	if spec.HTTP == nil {
		return ob, nil, nil
	}
	if spec.HTTP.Username != "" {
		ob["username"] = spec.HTTP.Username
		ob["password"] = spec.HTTP.Password
	}
	if !spec.HTTP.TLS {
		return ob, nil, nil
	}
	st := upstream.StreamSpec{Network: "tcp", Security: "tls"}
	if spec.HTTP.Stream != nil {
		st = *spec.HTTP.Stream
	}
	return ob, &st, nil
}

func renderSingboxWireGuardGateway(tag string, spec *upstream.NormalizedConfig) (map[string]any, error) {
	if spec.WireGuard == nil {
		return nil, fmt.Errorf("core: wireguard gateway missing settings")
	}
	wg := spec.WireGuard
	wgPeer := map[string]any{
		"address":     spec.Host,
		"port":        spec.Port,
		"public_key":  wg.PublicKey,
		"allowed_ips": append([]string(nil), wg.AllowedIPs...),
	}
	if wg.PresharedKey != "" {
		wgPeer["pre_shared_key"] = wg.PresharedKey
	}
	if wg.KeepAlive > 0 {
		wgPeer["persistent_keepalive_interval"] = wg.KeepAlive
	}
	if len(wg.Reserved) > 0 {
		wgPeer["reserved"] = append([]int(nil), wg.Reserved...)
	}
	ep := map[string]any{
		"type":        "wireguard",
		"tag":         tag,
		"address":     append([]string(nil), wg.Addresses...),
		"private_key": wg.PrivateKey,
		"peers":       []any{wgPeer},
	}
	if wg.MTU > 0 {
		ep["mtu"] = wg.MTU
	}
	return ep, nil
}

func applySingboxGatewayStream(ob map[string]any, st upstream.StreamSpec) error {
	netName := strings.ToLower(strings.TrimSpace(st.Network))
	if netName == topology.ClientTransportXHTTP {
		return fmt.Errorf("core: singbox does not support gateway transport %q", topology.ClientTransportXHTTP)
	}
	sec := strings.ToLower(strings.TrimSpace(st.Security))
	switch sec {
	case "tls":
		tlsObj := map[string]any{"enabled": true}
		if st.SNI != "" {
			tlsObj["server_name"] = st.SNI
		}
		if len(st.ALPN) > 0 {
			tlsObj["alpn"] = append([]string(nil), st.ALPN...)
		}
		if st.Fingerprint != "" {
			tlsObj["utls"] = map[string]any{"enabled": true, "fingerprint": st.Fingerprint}
		}
		ob["tls"] = tlsObj
	case "reality":
		tlsObj := map[string]any{
			"enabled":     true,
			"server_name": st.SNI,
			"reality": map[string]any{
				"enabled":    true,
				"public_key": st.PublicKey,
				"short_id":   st.ShortID,
			},
		}
		if st.Fingerprint != "" {
			tlsObj["utls"] = map[string]any{"enabled": true, "fingerprint": st.Fingerprint}
		}
		ob["tls"] = tlsObj
	}

	switch netName {
	case "", "tcp", "raw":
	case "ws":
		ob["transport"] = buildSingboxOutboundTransport("ws", st.Path, st.Host, "")
	case "grpc":
		ob["transport"] = buildSingboxOutboundTransport("grpc", "", "", st.ServiceName)
	case "httpupgrade":
		tr := map[string]any{"type": "httpupgrade", "path": core.FirstNonEmpty(st.Path, "/")}
		if st.Host != "" {
			tr["host"] = st.Host
		}
		ob["transport"] = tr
	default:
		return fmt.Errorf("core: singbox does not support gateway transport %q", netName)
	}
	return nil
}

func strVal(v any) string {
	s, _ := v.(string)
	return s
}

func intVal(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}

// BuildSingboxServerTLS builds a sing-box server TLS block for an inbound (exported for testing).
func BuildSingboxServerTLS(inb InboundConfig, defaultALPN []string, certsDir, publicDomain string) (map[string]any, error) {
	return buildSingboxServerTLS(inb, defaultALPN, certsDir, publicDomain)
}
