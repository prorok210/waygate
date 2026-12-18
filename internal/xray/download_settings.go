package xray

import (
	"fmt"
	"strings"
)

func validateNodeXHTTPDownload(vn validatedNode, nodesByID map[int64]validatedNode, td transportDefaults) error {
	opts := SubscriptionOptions{
		XHTTPPath:     td.xhttpPath,
		XHTTPMode:     td.xhttpMode,
		XPaddingBytes: td.xPadding,
		Fingerprint:   td.fp,
		SpiderX:       td.spiderX,
	}
	if vn.coreType != CoreTypeXray || vn.hints.primaryInboundEnabled {
		primary, err := resolvePrimaryClientInbound(vn, td)
		if err != nil {
			return err
		}
		if _, err := resolveInboundXHTTPDownloadSettings(vn, primary, nodesByID, opts); err != nil {
			return err
		}
	}
	for _, item := range vn.hints.clientInbounds {
		if !item.enabled || item.xhttpDownload == nil || !item.xhttpDownload.enabled {
			continue
		}
		inb, err := resolveNamedClientInbound(vn, item, td)
		if err != nil {
			return err
		}
		if _, err := resolveInboundXHTTPDownloadSettings(vn, inb, nodesByID, opts); err != nil {
			return err
		}
	}
	return nil
}

type resolvedDownloadTarget struct {
	address   string
	isIP      bool
	port      int
	security  string
	sni       string
	alpn      []string
	fp        string
	pubKey    string
	shortID   string
	spiderX   string
	xhttpHost string
	xhttpPath string
	xhttpMode string
}

func resolveInboundXHTTPDownloadSettings(
	termVN validatedNode,
	inb resolvedClientInbound,
	nodesByID map[int64]validatedNode,
	opts SubscriptionOptions,
) (map[string]any, error) {
	dl := inb.xhttpDownload
	if dl == nil || !dl.enabled {
		return nil, nil
	}
	if inb.transport != ClientTransportXHTTP {
		return nil, fmt.Errorf("xray: node %q inbound %q xhttp_download requires client_transport %q", termVN.cfg.Name, formatInboundScope(inb.tag), ClientTransportXHTTP)
	}
	effectiveVN := termVN
	effectiveVN.securityMode = inb.securityMode
	effectiveVN.clientTransport = inb.transport
	effectiveVN.fingerprint = inb.fingerprint
	effectiveVN.spiderX = inb.spiderX
	effectiveVN.cfg.RealitySNI = inb.realitySNI
	effectiveVN.hints.xhttpPath = inb.xhttpPath
	effectiveVN.hints.xhttpHost = inb.xhttpHost
	effectiveVN.hints.tlsSNI = inb.tlsSNI
	effectiveVN.hints.tlsALPN = inb.tlsALPN
	effectiveVN.hints.shortIDs = inb.shortIDs

	var target resolvedDownloadTarget
	var err error
	if dl.targetMode == XHTTPDownloadTargetNode {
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
	termVN validatedNode,
	dl *parsedXHTTPDownload,
	opts SubscriptionOptions,
) (resolvedDownloadTarget, error) {
	port := dl.port
	if port <= 0 {
		port = DefaultPublicPort
	}
	fp := firstSubNonEmpty(dl.fingerprint, termVN.fingerprint, opts.Fingerprint, DefaultFingerprint)
	xhttpPath := firstSubNonEmpty(dl.xhttpPath, termVN.hints.xhttpPath, opts.XHTTPPath, DefaultXHTTPPath)
	xhttpMode := firstSubNonEmpty(dl.xhttpMode, "auto")
	out := resolvedDownloadTarget{
		address:   dl.address,
		isIP:      dl.addressIsIP,
		port:      port,
		security:  dl.security,
		fp:        fp,
		xhttpHost: dl.xhttpHost,
		xhttpPath: xhttpPath,
		xhttpMode: xhttpMode,
	}

	if out.security == SecurityModeTLS {
		sni := dl.sni
		if sni == "" && !dl.addressIsIP {
			sni = dl.address
		}
		if sni == "" {
			sni = dl.xhttpHost
		}
		if sni == "" {
			return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download tls mode requires sni or domain address", termVN.cfg.Name)
		}
		out.sni = sni
		if len(dl.alpn) > 0 {
			out.alpn = append([]string(nil), dl.alpn...)
		}
		return out, nil
	}

	// REALITY download target: only inherit terminating node's REALITY keys when terminating node itself runs REALITY.
	if termVN.securityMode == SecurityModeReality {
		out.sni = firstSubNonEmpty(dl.sni, termVN.cfg.RealitySNI)
		out.pubKey = firstSubNonEmpty(dl.realityPublicKey, termVN.cfg.RealityPublicKey)
		out.shortID = firstSubNonEmpty(dl.realityShortID, termVN.cfg.RealityShortID, firstSliceElem(termVN.hints.shortIDs))
		out.spiderX = firstSubNonEmpty(dl.realitySpiderX, termVN.spiderX, opts.SpiderX, DefaultSpiderX)
	} else {
		out.sni = dl.sni
		out.pubKey = dl.realityPublicKey
		out.shortID = dl.realityShortID
		out.spiderX = firstSubNonEmpty(dl.realitySpiderX, opts.SpiderX, DefaultSpiderX)
	}
	if out.sni == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality mode requires sni", termVN.cfg.Name)
	}
	if out.pubKey == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality mode requires reality_public_key", termVN.cfg.Name)
	}
	return out, nil
}

func resolveNodeDownloadTarget(
	termVN validatedNode,
	dl *parsedXHTTPDownload,
	nodesByID map[int64]validatedNode,
	opts SubscriptionOptions,
) (resolvedDownloadTarget, error) {
	targetVN, ok := nodesByID[dl.nodeID]
	if !ok {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download target node_id %d not found", termVN.cfg.Name, dl.nodeID)
	}
	if !targetVN.cfg.Enabled || targetVN.coreType == CoreTypeNone {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download target node %q is disabled or has no active core", termVN.cfg.Name, targetVN.cfg.Name)
	}

	rawAddr := firstSubNonEmpty(
		targetVN.hints.cdnHost,
		strings.TrimSpace(targetVN.cfg.PublicDomain),
		strings.TrimSpace(targetVN.cfg.PublicIPv4),
		strings.TrimSpace(targetVN.cfg.PublicIPv6),
	)
	addr, isIP, err := ValidatePublicEndpointAddress(rawAddr, "xhttp_download target node address")
	if err != nil {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q: %w", termVN.cfg.Name, err)
	}

	port := resolveNodeDownloadPort(dl, targetVN)
	security := resolveNodeDownloadSecurity(dl, targetVN, termVN)
	out := resolvedDownloadTarget{
		address:   addr,
		isIP:      isIP,
		port:      port,
		security:  security,
		fp:        firstSubNonEmpty(dl.fingerprint, targetVN.fingerprint, termVN.fingerprint, opts.Fingerprint, DefaultFingerprint),
		xhttpHost: firstSubNonEmpty(dl.xhttpHost, targetVN.hints.xhttpHost, termVN.hints.xhttpHost),
		xhttpPath: firstSubNonEmpty(dl.xhttpPath, targetVN.hints.xhttpPath, termVN.hints.xhttpPath, opts.XHTTPPath, DefaultXHTTPPath),
		xhttpMode: firstSubNonEmpty(dl.xhttpMode, "auto"),
	}

	if security == SecurityModeTLS {
		return populateNodeDownloadTLS(termVN, targetVN, dl, out)
	}
	return populateNodeDownloadReality(termVN, targetVN, dl, opts, out)
}

func resolveNodeDownloadPort(dl *parsedXHTTPDownload, targetVN validatedNode) int {
	if dl.port > 0 {
		return dl.port
	}
	if targetVN.hints.cdnPort > 0 {
		return targetVN.hints.cdnPort
	}
	if targetVN.coreType == CoreTypeHAProxy && targetVN.hints.haDefaultPort > 0 {
		return targetVN.hints.haDefaultPort
	}
	return DefaultPublicPort
}

func resolveNodeDownloadSecurity(dl *parsedXHTTPDownload, targetVN, termVN validatedNode) string {
	if dl.security != "" {
		return dl.security
	}
	if targetVN.coreType == CoreTypeHAProxy {
		if termVN.securityMode == SecurityModeTLS || termVN.securityMode == SecurityModeNone {
			return SecurityModeTLS
		}
		return SecurityModeReality
	}
	if targetVN.securityMode == SecurityModeTLS || targetVN.securityMode == SecurityModeNone {
		return SecurityModeTLS
	}
	return SecurityModeReality
}

func populateNodeDownloadTLS(
	termVN, targetVN validatedNode,
	dl *parsedXHTTPDownload,
	out resolvedDownloadTarget,
) (resolvedDownloadTarget, error) {
	isHAProxyTarget := targetVN.coreType == CoreTypeHAProxy
	sniCandidates := []string{
		dl.sni,
		targetVN.hints.tlsSNI,
		strings.ToLower(strings.TrimSpace(targetVN.cfg.PublicDomain)),
	}
	if isHAProxyTarget {
		sniCandidates = append(sniCandidates, termVN.hints.tlsSNI, strings.ToLower(strings.TrimSpace(termVN.cfg.PublicDomain)))
	}
	sni := firstSubNonEmpty(sniCandidates...)
	if sni == "" && !out.isIP {
		sni = out.address
	}
	if sni == "" {
		sni = out.xhttpHost
	}
	if sni == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download target node %q requires tls_sni or public_domain for TLS", termVN.cfg.Name, targetVN.cfg.Name)
	}
	out.sni = sni
	switch {
	case len(dl.alpn) > 0:
		out.alpn = append([]string(nil), dl.alpn...)
	case len(targetVN.hints.tlsALPN) > 0:
		out.alpn = append([]string(nil), targetVN.hints.tlsALPN...)
	case isHAProxyTarget && len(termVN.hints.tlsALPN) > 0:
		out.alpn = append([]string(nil), termVN.hints.tlsALPN...)
	}
	return out, nil
}

func populateNodeDownloadReality(
	termVN, targetVN validatedNode,
	dl *parsedXHTTPDownload,
	opts SubscriptionOptions,
	out resolvedDownloadTarget,
) (resolvedDownloadTarget, error) {
	keySource := targetVN
	if targetVN.coreType == CoreTypeHAProxy {
		if termVN.securityMode == SecurityModeReality {
			keySource = termVN
		} else {
			keySource = validatedNode{}
		}
	}
	out.sni = firstSubNonEmpty(dl.sni, keySource.cfg.RealitySNI)
	out.pubKey = firstSubNonEmpty(dl.realityPublicKey, keySource.cfg.RealityPublicKey)
	out.shortID = firstSubNonEmpty(
		dl.realityShortID,
		keySource.cfg.RealityShortID,
		firstSliceElem(keySource.hints.shortIDs),
	)
	out.spiderX = firstSubNonEmpty(dl.realitySpiderX, keySource.spiderX, opts.SpiderX, DefaultSpiderX)
	if out.sni == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality target node %q missing reality_sni", termVN.cfg.Name, targetVN.cfg.Name)
	}
	if out.pubKey == "" {
		return resolvedDownloadTarget{}, fmt.Errorf("xray: node %q xhttp_download reality target node %q missing reality_public_key", termVN.cfg.Name, targetVN.cfg.Name)
	}
	return out, nil
}

func buildDownloadSettingsMap(t resolvedDownloadTarget) map[string]any {
	xhttpSettings := map[string]any{
		"path": t.xhttpPath,
		"mode": t.xhttpMode,
	}
	if t.xhttpHost != "" {
		xhttpSettings["host"] = t.xhttpHost
	}
	ds := map[string]any{
		"address":       t.address,
		"port":          t.port,
		"network":       "xhttp",
		"security":      t.security,
		"xhttpSettings": xhttpSettings,
	}
	if t.security == SecurityModeTLS {
		tlsSettings := map[string]any{
			"serverName":  t.sni,
			"fingerprint": t.fp,
		}
		if len(t.alpn) > 0 {
			tlsSettings["alpn"] = append([]string(nil), t.alpn...)
		}
		ds["tlsSettings"] = tlsSettings
		return ds
	}
	ds["realitySettings"] = map[string]any{
		"show":        false,
		"serverName":  t.sni,
		"fingerprint": t.fp,
		"publicKey":   t.pubKey,
		"shortId":     t.shortID,
		"spiderX":     t.spiderX,
	}
	return ds
}

func firstSliceElem(vals []string) string {
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}
