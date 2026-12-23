package topology

import (
	"fmt"
	"strings"
)

func ValidateNodeXHTTPDownload(vn CompiledNode, nodesByID map[int64]CompiledNode, td TransportDefaults) error {
	opts := SubscriptionOptions{
		XHTTPPath:     td.XHTTPPath,
		XHTTPMode:     td.XHTTPMode,
		XPaddingBytes: td.XPadding,
		Fingerprint:   td.FP,
		SpiderX:       td.SpiderX,
	}
	if vn.CoreType != CoreTypeXray || vn.Hints.PrimaryInboundEnabled {
		primary, err := ResolvePrimaryClientInbound(vn, td)
		if err != nil {
			return err
		}
		if _, err := ResolveInboundXHTTPDownloadSettings(vn, primary, nodesByID, opts); err != nil {
			return err
		}
	}
	for _, item := range vn.Hints.ClientInbounds {
		if !item.Enabled || item.XHTTPDownload == nil || !item.XHTTPDownload.Enabled {
			continue
		}
		inb, err := resolveNamedClientInbound(vn, item, td)
		if err != nil {
			return err
		}
		if _, err := ResolveInboundXHTTPDownloadSettings(vn, inb, nodesByID, opts); err != nil {
			return err
		}
	}
	return nil
}

type resolvedDownloadTarget struct {
	Address   string
	isIP      bool
	Port      int
	Security  string
	SNI       string
	ALPN      []string
	FP        string
	pubKey    string
	shortID   string
	SpiderX   string
	XHTTPHost string
	XHTTPPath string
	XHTTPMode string
}

func ResolveInboundXHTTPDownloadSettings(
	termVN CompiledNode,
	inb ResolvedClientInbound,
	nodesByID map[int64]CompiledNode,
	opts SubscriptionOptions,
) (map[string]any, error) {
	dl := inb.XHTTPDownload
	if dl == nil || !dl.Enabled {
		return nil, nil
	}
	if inb.Transport != ClientTransportXHTTP {
		return nil, fmt.Errorf("xray: node %q inbound %q xhttp_download requires client_transport %q", termVN.Cfg.Name, FormatInboundScope(inb.Tag), ClientTransportXHTTP)
	}
	effectiveVN := termVN
	effectiveVN.SecurityMode = inb.SecurityMode
	effectiveVN.ClientTransport = inb.Transport
	effectiveVN.Fingerprint = inb.Fingerprint
	effectiveVN.SpiderX = inb.SpiderX
	effectiveVN.Cfg.RealitySNI = inb.RealitySNI
	effectiveVN.Hints.Transport.XHTTPPath = inb.XHTTPPath
	effectiveVN.Hints.Transport.XHTTPHost = inb.XHTTPHost
	effectiveVN.Hints.TLS.SNI = inb.TLSSNI
	effectiveVN.Hints.TLS.ALPN = inb.TLSALPN
	effectiveVN.Hints.ShortIDs = inb.ShortIDs

	var target resolvedDownloadTarget
	var err error
	if dl.TargetMode == XHTTPDownloadTargetNode {
		target, err = resolveNodeDownloadTarget(effectiveVN, dl, nodesByID, opts)
	} else {
		target, err = resolveExplicitDownloadTarget(effectiveVN, dl, opts)
	}
	if err != nil {
		return nil, err
	}

	return buildDownloadSettingsMap(target), nil
}

func resolveExplicitDownloadTarget(
	termVN CompiledNode,
	dl *ParsedXHTTPDownload,
	opts SubscriptionOptions,
) (resolvedDownloadTarget, error) {
	port := dl.Port
	if port <= 0 {
		port = DefaultPublicPort
	}
	fp := FirstNonEmpty(dl.Fingerprint, termVN.Fingerprint, opts.Fingerprint, DefaultFingerprint)
	xhttpPath := FirstNonEmpty(dl.XHTTPPath, termVN.Hints.Transport.XHTTPPath, opts.XHTTPPath, DefaultXHTTPPath)
	xhttpMode := FirstNonEmpty(dl.XHTTPMode, "auto")
	out := resolvedDownloadTarget{
		Address:   dl.Address,
		isIP:      dl.AddressIsIP,
		Port:      port,
		Security:  dl.Security,
		FP:        fp,
		XHTTPHost: dl.XHTTPHost,
		XHTTPPath: xhttpPath,
		XHTTPMode: xhttpMode,
	}

	if out.Security == SecurityModeTLS {
		sni := dl.SNI
		if sni == "" && !dl.AddressIsIP {
			sni = dl.Address
		}
		if sni == "" {
			sni = dl.XHTTPHost
		}
		if sni == "" {
			return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download tls mode requires sni or domain address", termVN.Cfg.Name)
		}
		out.SNI = sni
		if len(dl.ALPN) > 0 {
			out.ALPN = append([]string(nil), dl.ALPN...)
		}
		return out, nil
	}

	// REALITY download target: only inherit terminating node's REALITY keys when terminating node itself runs REALITY.
	if termVN.SecurityMode == SecurityModeReality {
		out.SNI = FirstNonEmpty(dl.SNI, termVN.Cfg.RealitySNI)
		out.pubKey = FirstNonEmpty(dl.RealityPublicKey, termVN.Cfg.RealityPublicKey)
		out.shortID = FirstNonEmpty(dl.RealityShortID, termVN.Cfg.RealityShortID, firstSliceElem(termVN.Hints.ShortIDs))
		out.SpiderX = FirstNonEmpty(dl.RealitySpiderX, termVN.SpiderX, opts.SpiderX, DefaultSpiderX)
	} else {
		out.SNI = dl.SNI
		out.pubKey = dl.RealityPublicKey
		out.shortID = dl.RealityShortID
		out.SpiderX = FirstNonEmpty(dl.RealitySpiderX, opts.SpiderX, DefaultSpiderX)
	}
	if out.SNI == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality mode requires sni", termVN.Cfg.Name)
	}
	if out.pubKey == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality mode requires reality_public_key", termVN.Cfg.Name)
	}
	return out, nil
}

func resolveNodeDownloadTarget(
	termVN CompiledNode,
	dl *ParsedXHTTPDownload,
	nodesByID map[int64]CompiledNode,
	opts SubscriptionOptions,
) (resolvedDownloadTarget, error) {
	targetVN, ok := nodesByID[dl.NodeID]
	if !ok {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download target node_id %d not found", termVN.Cfg.Name, dl.NodeID)
	}
	if !targetVN.Cfg.Enabled || targetVN.CoreType == CoreTypeNone {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download target node %q is disabled or has no active core", termVN.Cfg.Name, targetVN.Cfg.Name)
	}

	rawAddr := FirstNonEmpty(
		targetVN.Hints.TLS.CDNHost,
		strings.TrimSpace(targetVN.Cfg.PublicDomain),
		strings.TrimSpace(targetVN.Cfg.PublicIPv4),
		strings.TrimSpace(targetVN.Cfg.PublicIPv6),
	)
	addr, isIP, err := ValidatePublicEndpointAddress(rawAddr, "xhttp_download target node address")
	if err != nil {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q: %w", termVN.Cfg.Name, err)
	}

	port := resolveNodeDownloadPort(dl, targetVN)
	security := resolveNodeDownloadSecurity(dl, targetVN, termVN)
	out := resolvedDownloadTarget{
		Address:   addr,
		isIP:      isIP,
		Port:      port,
		Security:  security,
		FP:        FirstNonEmpty(dl.Fingerprint, targetVN.Fingerprint, termVN.Fingerprint, opts.Fingerprint, DefaultFingerprint),
		XHTTPHost: FirstNonEmpty(dl.XHTTPHost, targetVN.Hints.Transport.XHTTPHost, termVN.Hints.Transport.XHTTPHost),
		XHTTPPath: FirstNonEmpty(dl.XHTTPPath, targetVN.Hints.Transport.XHTTPPath, termVN.Hints.Transport.XHTTPPath, opts.XHTTPPath, DefaultXHTTPPath),
		XHTTPMode: FirstNonEmpty(dl.XHTTPMode, "auto"),
	}

	if security == SecurityModeTLS {
		return populateNodeDownloadTLS(termVN, targetVN, dl, out)
	}
	return populateNodeDownloadReality(termVN, targetVN, dl, opts, out)
}

func resolveNodeDownloadPort(dl *ParsedXHTTPDownload, targetVN CompiledNode) int {
	if dl.Port > 0 {
		return dl.Port
	}
	if targetVN.Hints.TLS.CDNPort > 0 {
		return targetVN.Hints.TLS.CDNPort
	}
	if targetVN.CoreType == CoreTypeHAProxy && targetVN.Hints.HAProxy.DefaultPort > 0 {
		return targetVN.Hints.HAProxy.DefaultPort
	}
	return DefaultPublicPort
}

func resolveNodeDownloadSecurity(dl *ParsedXHTTPDownload, targetVN, termVN CompiledNode) string {
	if dl.Security != "" {
		return dl.Security
	}
	if targetVN.CoreType == CoreTypeHAProxy {
		if termVN.SecurityMode == SecurityModeTLS || termVN.SecurityMode == SecurityModeNone {
			return SecurityModeTLS
		}
		return SecurityModeReality
	}
	if targetVN.SecurityMode == SecurityModeTLS || targetVN.SecurityMode == SecurityModeNone {
		return SecurityModeTLS
	}
	return SecurityModeReality
}

func populateNodeDownloadTLS(
	termVN, targetVN CompiledNode,
	dl *ParsedXHTTPDownload,
	out resolvedDownloadTarget,
) (resolvedDownloadTarget, error) {
	isHAProxyTarget := targetVN.CoreType == CoreTypeHAProxy
	sniCandidates := []string{
		dl.SNI,
		targetVN.Hints.TLS.SNI,
		strings.ToLower(strings.TrimSpace(targetVN.Cfg.PublicDomain)),
	}
	if isHAProxyTarget {
		sniCandidates = append(sniCandidates, termVN.Hints.TLS.SNI, strings.ToLower(strings.TrimSpace(termVN.Cfg.PublicDomain)))
	}
	sni := FirstNonEmpty(sniCandidates...)
	if sni == "" && !out.isIP {
		sni = out.Address
	}
	if sni == "" {
		sni = out.XHTTPHost
	}
	if sni == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download target node %q requires tls_sni or public_domain for TLS", termVN.Cfg.Name, targetVN.Cfg.Name)
	}
	out.SNI = sni
	switch {
	case len(dl.ALPN) > 0:
		out.ALPN = append([]string(nil), dl.ALPN...)
	case len(targetVN.Hints.TLS.ALPN) > 0:
		out.ALPN = append([]string(nil), targetVN.Hints.TLS.ALPN...)
	case isHAProxyTarget && len(termVN.Hints.TLS.ALPN) > 0:
		out.ALPN = append([]string(nil), termVN.Hints.TLS.ALPN...)
	}
	return out, nil
}

func populateNodeDownloadReality(
	termVN, targetVN CompiledNode,
	dl *ParsedXHTTPDownload,
	opts SubscriptionOptions,
	out resolvedDownloadTarget,
) (resolvedDownloadTarget, error) {
	keySource := targetVN
	if targetVN.CoreType == CoreTypeHAProxy {
		if termVN.SecurityMode == SecurityModeReality {
			keySource = termVN
		} else {
			keySource = CompiledNode{}
		}
	}
	out.SNI = FirstNonEmpty(dl.SNI, keySource.Cfg.RealitySNI)
	out.pubKey = FirstNonEmpty(dl.RealityPublicKey, keySource.Cfg.RealityPublicKey)
	out.shortID = FirstNonEmpty(
		dl.RealityShortID,
		keySource.Cfg.RealityShortID,
		firstSliceElem(keySource.Hints.ShortIDs),
	)
	out.SpiderX = FirstNonEmpty(dl.RealitySpiderX, keySource.SpiderX, opts.SpiderX, DefaultSpiderX)
	if out.SNI == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality target node %q missing reality_sni", termVN.Cfg.Name, targetVN.Cfg.Name)
	}
	if out.pubKey == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality target node %q missing reality_public_key", termVN.Cfg.Name, targetVN.Cfg.Name)
	}
	return out, nil
}

func buildDownloadSettingsMap(t resolvedDownloadTarget) map[string]any {
	xhttpSettings := map[string]any{
		"path": t.XHTTPPath,
		"mode": t.XHTTPMode,
	}
	if t.XHTTPHost != "" {
		xhttpSettings["host"] = t.XHTTPHost
	}
	ds := map[string]any{
		"address":       t.Address,
		"port":          t.Port,
		"network":       "xhttp",
		"security":      t.Security,
		"xhttpSettings": xhttpSettings,
	}
	if t.Security == SecurityModeTLS {
		tlsSettings := map[string]any{
			"serverName":  t.SNI,
			"fingerprint": t.FP,
		}
		if len(t.ALPN) > 0 {
			tlsSettings["alpn"] = append([]string(nil), t.ALPN...)
		}
		ds["tlsSettings"] = tlsSettings
		return ds
	}
	ds["realitySettings"] = map[string]any{
		"show":        false,
		"serverName":  t.SNI,
		"fingerprint": t.FP,
		"publicKey":   t.pubKey,
		"shortId":     t.shortID,
		"spiderX":     t.SpiderX,
	}
	return ds
}

func firstSliceElem(vals []string) string {
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

type RawXHTTPDownloadHints struct {
	Enabled          bool     `json:"enabled"`
	TargetMode       string   `json:"target_mode"`
	NodeID           int64    `json:"node_id"`
	Address          string   `json:"address"`
	Port             int      `json:"port"`
	Security         string   `json:"security"`
	SNI              string   `json:"sni"`
	ALPN             []string `json:"alpn"`
	Fingerprint      string   `json:"fingerprint"`
	RealityPublicKey string   `json:"reality_public_key"`
	RealityShortID   string   `json:"reality_short_id"`
	RealitySpiderX   string   `json:"reality_spider_x"`
	XHTTPHost        string   `json:"xhttp_host"`
	XHTTPPath        string   `json:"xhttp_path"`
	XHTTPMode        string   `json:"xhttp_mode"`
}

type ParsedXHTTPDownload struct {
	Enabled          bool
	TargetMode       string
	NodeID           int64
	Address          string
	AddressIsIP      bool
	Port             int
	Security         string
	SNI              string
	ALPN             []string
	Fingerprint      string
	RealityPublicKey string
	RealityShortID   string
	RealitySpiderX   string
	XHTTPHost        string
	XHTTPPath        string
	XHTTPMode        string
}

func ParseXHTTPDownloadHints(raw *RawXHTTPDownloadHints) (*ParsedXHTTPDownload, error) {
	return parseXHTTPDownloadHints(raw)
}

func parseXHTTPDownloadHints(raw *RawXHTTPDownloadHints) (*ParsedXHTTPDownload, error) {
	targetMode, err := NormalizeXHTTPDownloadTargetMode(raw.TargetMode)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateExplicitPort(raw.Port, "xhttp_download.port"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	alpn, err := NormalizeTLSALPN(raw.ALPN)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	fp, err := NormalizeFingerprint(raw.Fingerprint)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateTLSSNI(raw.SNI, "xhttp_download.sni"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateHTTPHostHeader(raw.XHTTPHost, "xhttp_download.xhttp_host"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateXHTTPPath(raw.XHTTPPath, "xhttp_download.xhttp_path"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	xmode, err := NormalizeXHTTPMode(raw.XHTTPMode)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	out := &ParsedXHTTPDownload{
		Enabled:     true,
		TargetMode:  targetMode,
		NodeID:      raw.NodeID,
		Port:        raw.Port,
		SNI:         strings.ToLower(raw.SNI),
		ALPN:        alpn,
		Fingerprint: fp,
		XHTTPHost:   strings.ToLower(raw.XHTTPHost),
		XHTTPPath:   raw.XHTTPPath,
		XHTTPMode:   xmode,
	}
	if err := validateXHTTPDownloadTargetAndSecurity(out, raw); err != nil {
		return nil, err
	}
	return out, nil
}

func validateXHTTPDownloadTargetAndSecurity(out *ParsedXHTTPDownload, raw *RawXHTTPDownloadHints) error {
	if err := validateXHTTPDownloadSecurityParams(out, raw); err != nil {
		return err
	}
	if out.TargetMode == XHTTPDownloadTargetNode {
		if out.NodeID <= 0 {
			return fmt.Errorf("%w: node_id must be positive when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetNode)
		}
		if strings.TrimSpace(raw.Address) != "" {
			return fmt.Errorf("%w: address must be empty when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetNode)
		}
		return nil
	}
	if out.NodeID != 0 {
		return fmt.Errorf("%w: node_id must be omitted when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetExplicit)
	}
	addr, isIP, err := ValidatePublicEndpointAddress(raw.Address, "xhttp_download.address")
	if err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	out.Address = addr
	out.AddressIsIP = isIP
	if out.Security == SecurityModeTLS && isIP && out.SNI == "" && out.XHTTPHost == "" {
		return fmt.Errorf("%w: tls downloadSettings with an IP address requires explicit sni or xhttp_host", errInvalidXHTTPDownload)
	}
	return nil
}

func validateXHTTPDownloadSecurityParams(out *ParsedXHTTPDownload, raw *RawXHTTPDownloadHints) error {
	if raw.Security != "" || out.TargetMode == XHTTPDownloadTargetExplicit {
		sec, err := NormalizeXHTTPDownloadSecurity(raw.Security)
		if err != nil {
			return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
		}
		out.Security = sec
	}
	if err := ValidateRealityPublicKey(raw.RealityPublicKey, "xhttp_download.reality_public_key"); err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateShortID(raw.RealityShortID); err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	spx, err := NormalizeSpiderX(raw.RealitySpiderX)
	if err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	out.RealityPublicKey = raw.RealityPublicKey
	out.RealityShortID = raw.RealityShortID
	out.RealitySpiderX = spx
	return nil
}
