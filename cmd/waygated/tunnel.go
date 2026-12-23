package main

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/tunnel"
	"github.com/prorok210/waygate/internal/webhooks"
)

type tunnelStatusAdapter struct {
	reg *tunnel.Registry
}

func (t tunnelStatusAdapter) GetTunnelSession(nodeID int64) (server.TunnelSessionSnapshot, bool) {
	if t.reg == nil {
		return server.TunnelSessionSnapshot{}, false
	}
	info, ok := t.reg.GetSessionInfo(nodeID)
	if !ok {
		return server.TunnelSessionSnapshot{}, false
	}
	return server.TunnelSessionSnapshot{
		Connected:         info.Connected,
		Transport:         info.Transport,
		RemoteAddr:        info.RemoteAddr,
		PeerCertSerial:    info.PeerCertSerial,
		PeerCertExpiresAt: info.PeerCertExpiresAt,
		ConnectedAt:       info.ConnectedAt,
		UptimeSec:         info.UptimeSec,
	}, true
}

func (t tunnelStatusAdapter) CloseNodeTunnel(nodeID int64) {
	if t.reg != nil {
		t.reg.CloseNode(nodeID)
	}
}

func (t tunnelStatusAdapter) CloseNodeOrSerial(nodeID int64, serialHex string) int {
	if t.reg == nil {
		return 0
	}
	return t.reg.CloseNodeOrSerial(nodeID, serialHex)
}

func (a *App) initReverseTunnel(o *appOptions) error {
	a.tunnelRegistry = tunnel.NewRegistry(a.clock, a.handleTunnelSessionChange)

	listenAddr := strings.TrimSpace(a.cfg.AgentTunnelListen)
	if o.tunnelLn != nil {
		listenAddr = o.tunnelLn.Addr().String()
	}
	if listenAddr == "" {
		return nil
	}

	caPath := filepath.Join(a.cfg.PKIDir, "ca.crt")
	if _, err := os.Lstat(caPath); errors.Is(err, os.ErrNotExist) {
		a.logger.Warn("mTLS PKI not initialized; reverse tunnel listener disabled until 'waygated pki init' is run", "pki_dir", a.cfg.PKIDir)
		return nil
	}

	ipSANs, dnsSANs := deriveTunnelCertSANs(listenAddr, a.cfg.AgentTunnelPublicURL)
	certPath, keyPath, err := pki.EnsureTunnelServerCert(a.cfg.PKIDir, ipSANs, dnsSANs)
	if err != nil {
		return fmt.Errorf("waygated: ensure reverse-tunnel server cert: %w", err)
	}

	caPEM, err := pki.LoadCertPEM(caPath)
	if err != nil {
		return fmt.Errorf("waygated: load CA cert for tunnel listener: %w", err)
	}
	certPEM, err := pki.LoadCertPEM(certPath)
	if err != nil {
		return fmt.Errorf("waygated: load tunnel server cert: %w", err)
	}
	keyPEM, err := pki.LoadKeyPEM(keyPath)
	if err != nil {
		return fmt.Errorf("waygated: load tunnel server key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)

	subProxyFactory, err := a.buildMirrorSubProxyFactory(o)
	if err != nil {
		return err
	}

	trustedProxies, err := a.cfg.ParsedTrustedProxies()
	if err != nil {
		return fmt.Errorf("waygated: parse trusted_proxies for tunnel listener: %w", err)
	}

	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		ListenAddr:       listenAddr,
		CACertPEM:        caPEM,
		ServerCertPEM:    certPEM,
		ServerKeyPEM:     keyPEM,
		Registry:         a.tunnelRegistry,
		ResolveNode:      a.resolveTunnelNode,
		EnrollHandler:    a.handleAgentEnroll,
		SubProxyHandler:  subProxyFactory,
		CertRenewHandler: a.handleTunnelCertRenew,
		IsCertRevoked:    a.store.IsCertSerialRevoked,
		TrustProxyClient: a.cfg.TrustProxyClient,
		TrustedProxies:   trustedProxies,
		Clock:            a.clock,
		Logger:           a.logger,
	})
	if err != nil {
		return fmt.Errorf("waygated: init reverse-tunnel server: %w", err)
	}
	a.tunnelServer = srv
	a.preTunnelLn = o.tunnelLn
	return nil
}

func (a *App) initPKIRevocationWatcher() {
	if a.store == nil {
		return
	}
	a.revocationWatcher = pki.NewRevocationWatcher(pki.RevocationWatcherConfig{
		ListRevoked:  a.listRevokedCertSerials,
		Watch:        a.store.WatchRevokedCertSerials,
		SyncInterval: a.revocationSyncInterval,
		QueryTimeout: pki.DefaultRevocationQueryTimeout,
		OnSyncSet:    a.closeRevokedSessionsFromSet,
		OnRevoked: func(norm string) {
			a.closeTunnelByCertSerial(norm)
			a.handleLiveCertRevoked(norm)
		},
	})
}

func (a *App) listRevokedCertSerials(ctx context.Context) ([]string, error) {
	rows, err := a.store.ListRevokedCertSerials(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.SerialHex != "" {
			out = append(out, r.SerialHex)
		}
	}
	return out, nil
}

func (a *App) closeRevokedSessionsFromSet(revokedSet map[string]struct{}) {
	if a.tunnelRegistry == nil || len(revokedSet) == 0 {
		return
	}
	for _, info := range a.tunnelRegistry.ListSessions() {
		if info.PeerCertSerial == "" {
			continue
		}
		if _, revoked := revokedSet[info.PeerCertSerial]; revoked {
			a.closeTunnelByCertSerial(info.PeerCertSerial)
		}
	}
}

func (a *App) closeTunnelByCertSerial(norm string) {
	if a.tunnelRegistry == nil || norm == "" {
		return
	}
	if closed := a.tunnelRegistry.CloseByCertSerial(norm); closed > 0 && a.logger != nil {
		a.logger.Warn("reverse tunnel closed by live certificate revocation",
			"cert_serial", norm,
			"sessions_closed", closed,
		)
	}
}

func (a *App) handleLiveCertRevoked(_ string) {
	if a.pkiFactory != nil {
		a.pkiFactory.Reset()
	}
}

func (a *App) handleDirectPeerCertObserved(nodeID int64, serialHex string, expiresAt time.Time) {
	if a == nil || a.store == nil || nodeID <= 0 || strings.TrimSpace(serialHex) == "" {
		return
	}
	norm := pki.NormalizeCertSerialHex(serialHex)
	if norm == "" {
		return
	}
	a.observedCertMu.Lock()
	if a.observedCertSerials == nil {
		a.observedCertSerials = make(map[int64]string)
	}
	if a.observedCertSerials[nodeID] == norm {
		a.observedCertMu.Unlock()
		return
	}
	a.observedCertSerials[nodeID] = norm
	a.observedCertMu.Unlock()

	var expPtr *time.Time
	if !expiresAt.IsZero() {
		ts := expiresAt.UTC()
		expPtr = &ts
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := a.store.UpdateNodeCertMetadata(ctx, nodeID, norm, expPtr); err != nil {
		a.observedCertMu.Lock()
		if a.observedCertSerials[nodeID] == norm {
			delete(a.observedCertSerials, nodeID)
		}
		a.observedCertMu.Unlock()
	}
}

func (a *App) evictNodeMTLSClient(node store.Node, _ string) {
	if a.hybridFactory != nil {
		a.hybridFactory.EvictNode(node.ID)
	}
	if a.pkiFactory != nil {
		if strings.TrimSpace(node.AgentAddr) != "" {
			a.pkiFactory.Evict(node.AgentAddr)
		} else {
			a.pkiFactory.Reset()
		}
	}
}

func deriveTunnelCertSANs(listenAddr, publicURL string) ([]netip.Addr, []string) {
	ipSANs := []netip.Addr{
		netip.MustParseAddr("127.0.0.1"),
		netip.MustParseAddr("::1"),
	}
	dnsSANs := []string{pki.DefaultTunnelServerCN, "localhost"}

	if host, _, err := net.SplitHostPort(listenAddr); err == nil && host != "" {
		if ip, perr := netip.ParseAddr(host); perr == nil && !ip.IsUnspecified() {
			ipSANs = append(ipSANs, ip.Unmap())
		}
	}
	if strings.TrimSpace(publicURL) != "" {
		if u, err := url.Parse(publicURL); err == nil {
			h := u.Hostname()
			if ip, perr := netip.ParseAddr(h); perr == nil && !ip.IsUnspecified() {
				ipSANs = append(ipSANs, ip.Unmap())
			} else if h != "" {
				dnsSANs = append(dnsSANs, strings.ToLower(h))
			}
		}
	}
	return ipSANs, dnsSANs
}

func (a *App) resolveTunnelNode(ctx context.Context, agentIdentity string) (int64, error) {
	node, err := a.store.GetNodeByAgentID(ctx, agentIdentity)
	if err != nil {
		return 0, err
	}
	if node.ConnectionMode != store.NodeConnectionModeReverse {
		return 0, errors.New("node is not configured for reverse tunnel")
	}
	if !node.Enabled {
		return 0, tunnel.ErrNodeDisabled
	}
	return node.ID, nil
}

func remoteAddrHost(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var host string
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		host = h
	} else {
		host = strings.TrimPrefix(strings.TrimSuffix(trimmed, "]"), "[")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	return host
}

func (a *App) tunnelPeerIPForNode(nodeID int64) string {
	if a == nil || a.tunnelRegistry == nil || nodeID <= 0 {
		return ""
	}
	info, ok := a.tunnelRegistry.GetSessionInfo(nodeID)
	if !ok || !info.Connected {
		return ""
	}
	return remoteAddrHost(info.RemoteAddr)
}

func (a *App) handleTunnelSessionChange(nodeID int64, connected bool, info tunnel.SessionInfo) {
	if a.hybridFactory != nil {
		a.hybridFactory.EvictNode(nodeID)
	}
	if a.mirrorMgr != nil {
		a.mirrorMgr.OnNodeTunnelChange(nodeID, connected)
	}
	if a.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	node, err := a.store.GetNodeByID(ctx, nodeID)
	if err != nil || node == nil {
		return
	}
	now := a.clock().UTC()
	var lastSeen *time.Time
	if connected {
		lastSeen = &now
		status := store.NodeRuntimeStatus{
			LastSeenAt:         now,
			AgentVersion:       node.AgentVersion,
			LastXrayVersion:    node.LastXrayVersion,
			LastCoreVersion:    node.LastCoreVersion,
			ObservedConfigHash: node.ObservedConfigHash,
			CoreRunning:        node.CoreRunning,
		}
		applyTunnelPeerDetectedIP(&status, node, info.RemoteAddr)
		autoFill := status.HasDetectedIPs &&
			((strings.TrimSpace(node.PublicIPv4) == "" && strings.TrimSpace(status.DetectedIPv4) != "") ||
				(strings.TrimSpace(node.PublicIPv6) == "" && strings.TrimSpace(status.DetectedIPv6) != ""))
		if err := a.store.UpdateNodeAgentRuntimeStatus(ctx, nodeID, status); err == nil && autoFill {
			a.invalidateSubTopologyCache()
		}
		a.persistTunnelPeerCertIfNeeded(ctx, node, info)
	} else {
		lastSeen = node.LastSeenAt
	}
	if a.sseHub == nil {
		return
	}
	a.sseHub.PublishNodeStatus(server.SSENodeStatusEvent{
		TS:              now.Unix(),
		Action:          "updated",
		NodeID:          node.ID,
		Name:            node.Name,
		Enabled:         node.Enabled,
		XrayUp:          node.CoreRunning,
		LastSeenAt:      lastSeen,
		LastXrayVersion: node.LastXrayVersion,
		LastError:       server.SanitizeSSEText(node.LastError, 256),
	})
}

func (a *App) persistTunnelPeerCertIfNeeded(ctx context.Context, node *store.Node, info tunnel.SessionInfo) {
	if a == nil || a.store == nil || node == nil {
		return
	}
	norm := pki.NormalizeCertSerialHex(info.PeerCertSerial)
	if norm == "" {
		return
	}
	var expPtr *time.Time
	if !info.PeerCertExpiresAt.IsZero() {
		ts := info.PeerCertExpiresAt.UTC()
		expPtr = &ts
	}
	sameSerial := strings.EqualFold(node.LastCertSerialHex, norm)
	sameExpiry := (node.LastCertExpiresAt == nil && expPtr == nil) ||
		(node.LastCertExpiresAt != nil && expPtr != nil && node.LastCertExpiresAt.UTC().Equal(*expPtr))
	if !sameSerial || !sameExpiry {
		if err := a.store.UpdateNodeCertMetadata(ctx, node.ID, norm, expPtr); err != nil {
			a.warnLog("failed to persist reverse tunnel peer certificate metadata",
				"node_id", node.ID, "cert_serial", norm, "error", err.Error())
			return
		}
	}
	a.revokeSupersededNodeCerts(ctx, node, norm)
}

func (a *App) revokeSupersededNodeCerts(ctx context.Context, node *store.Node, norm string) {
	revokedSerials, err := a.store.RevokeOlderActiveNodeCertificates(ctx, node.ID, node.AgentID, norm, a.clock().UTC())
	if err != nil {
		a.warnLog("failed to revoke superseded node certificates",
			"node_id", node.ID, "cert_serial", norm, "error", err.Error())
		return
	}
	for _, oldSerial := range revokedSerials {
		a.closeTunnelByCertSerial(oldSerial)
		a.handleLiveCertRevoked(oldSerial)
	}
}

func (a *App) warnLog(msg string, args ...any) {
	if a != nil && a.logger != nil {
		a.logger.Warn(msg, args...)
	}
}

func applyTunnelPeerDetectedIP(status *store.NodeRuntimeStatus, node *store.Node, remoteAddr string) {
	peerIP := remoteAddrHost(remoteAddr)
	if peerIP == "" {
		return
	}
	addr, fam, err := ipmgmt.ValidatePublicIP(peerIP)
	if err != nil {
		return
	}
	hostAuthoritative := node.DetectedIPSource == store.NodeDetectedIPSourceHostInterface
	switch fam {
	case ipmgmt.FamilyIPv4:
		if hostAuthoritative && node.DetectedIPv4 != "" {
			return
		}
		status.DetectedIPv4 = addr.String()
	case ipmgmt.FamilyIPv6:
		if hostAuthoritative && node.DetectedIPv6 != "" {
			return
		}
		status.DetectedIPv6 = addr.String()
	default:
		return
	}
	status.HasDetectedIPs = true
	status.DetectedIPSource = store.NodeDetectedIPSourceTunnelPeer
}

var errEnrollPKIUnavailable = errors.New("internal CA is not available")

func extractSignedCertMeta(signedCert *x509.Certificate) (string, time.Time, *time.Time) {
	if signedCert == nil {
		return "", time.Time{}, nil
	}
	var serialHex string
	if signedCert.SerialNumber != nil {
		if norm, nerr := store.NormalizeCertSerialHex(signedCert.SerialNumber.Text(16)); nerr == nil {
			serialHex = norm
		}
	}
	var notAfter time.Time
	var notAfterPtr *time.Time
	if !signedCert.NotAfter.IsZero() {
		notAfter = signedCert.NotAfter.UTC()
		notAfterPtr = &notAfter
	}
	return serialHex, notAfter, notAfterPtr
}

func (a *App) auditCertRenewDenied(ctx context.Context, nodeID int64, agentIdentity, reason string, extra map[string]any) {
	if a == nil || a.authMgr == nil {
		return
	}
	meta := map[string]any{
		"reason":   reason,
		"agent_id": agentIdentity,
	}
	for k, v := range extra {
		meta[k] = v
	}
	auditCtx := ctx
	var cancel context.CancelFunc
	if auditCtx == nil || auditCtx.Err() != nil {
		auditCtx, cancel = context.WithTimeout(context.WithoutCancel(context.Background()), 3*time.Second)
		defer cancel()
	}
	_ = a.authMgr.Audit().Record(auditCtx, "agent:"+agentIdentity, "node.cert.renew.denied", "node", strconv.FormatInt(nodeID, 10), meta)
}

func (a *App) checkCertRenewPeerRevoked(ctx context.Context, nodeID int64, agentIdentity, peerSerial string) (int, string, error) {
	normSerial := pki.NormalizeCertSerialHex(peerSerial)
	if normSerial == "" {
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "missing_peer_serial", nil)
		return http.StatusForbidden, "cert_revoked", errors.New("missing peer certificate serial")
	}
	revoked, revErr := a.store.IsCertSerialRevoked(ctx, normSerial)
	if revErr != nil {
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "revocation_check_failed", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return http.StatusForbidden, "revocation_check_failed", errors.New("unable to verify peer certificate revocation status")
	}
	if revoked {
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "cert_revoked", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return http.StatusForbidden, "cert_revoked", errors.New("peer certificate has been revoked")
	}
	return 0, "", nil
}

func (a *App) resolveCertRenewExpiry(node *store.Node, certRec *store.NodeCertificate, normSerial string) (time.Time, bool) {
	if certRec != nil && !certRec.ExpiresAt.IsZero() {
		return certRec.ExpiresAt.UTC(), true
	}
	if strings.EqualFold(node.LastCertSerialHex, normSerial) && node.LastCertExpiresAt != nil && !node.LastCertExpiresAt.IsZero() {
		return node.LastCertExpiresAt.UTC(), true
	}
	if a.tunnelRegistry != nil {
		if info, ok := a.tunnelRegistry.GetSessionInfo(node.ID); ok &&
			strings.EqualFold(info.PeerCertSerial, normSerial) &&
			!info.PeerCertExpiresAt.IsZero() {
			return info.PeerCertExpiresAt.UTC(), true
		}
	}
	return time.Time{}, false
}

func (a *App) checkCertRenewLedger(ctx context.Context, node *store.Node, agentIdentity, normSerial string) (*store.NodeCertificate, int, string, error) {
	certRec, certErr := a.store.GetNodeCertificate(ctx, normSerial)
	if certErr != nil && !errors.Is(certErr, store.ErrNotFound) {
		a.auditCertRenewDenied(ctx, node.ID, agentIdentity, "ledger_check_failed", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return nil, http.StatusForbidden, "revocation_check_failed", errors.New("unable to verify peer certificate record")
	}
	if certRec != nil {
		if certRec.NodeID != node.ID {
			a.auditCertRenewDenied(ctx, node.ID, agentIdentity, "cert_node_mismatch", map[string]any{
				"peer_cert_serial": normSerial,
			})
			return nil, http.StatusForbidden, "forbidden", errors.New("peer certificate does not belong to this node")
		}
		if certRec.RevokedAt != nil {
			a.auditCertRenewDenied(ctx, node.ID, agentIdentity, "cert_revoked", map[string]any{
				"peer_cert_serial": normSerial,
			})
			return nil, http.StatusForbidden, "cert_revoked", errors.New("peer certificate has been revoked")
		}
	}
	hasNewer, newerCert, newerErr := a.store.HasNewerActiveNodeCertificate(ctx, node.ID, normSerial)
	if newerErr != nil {
		a.auditCertRenewDenied(ctx, node.ID, agentIdentity, "ledger_check_failed", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return nil, http.StatusForbidden, "revocation_check_failed", errors.New("unable to verify active certificate state")
	}
	if hasNewer {
		extra := map[string]any{"peer_cert_serial": normSerial}
		if newerCert != nil {
			extra["newer_cert_serial"] = newerCert.SerialHex
		}
		a.auditCertRenewDenied(ctx, node.ID, agentIdentity, "cert_superseded", extra)
		return nil, http.StatusForbidden, "cert_superseded", errors.New("a newer active certificate already exists for this node")
	}
	return certRec, 0, "", nil
}

func (a *App) checkCertRenewEligibility(ctx context.Context, nodeID int64, agentIdentity, normSerial string) (*store.Node, int, string, error) {
	node, err := a.store.GetNodeByID(ctx, nodeID)
	if err != nil || node == nil || node.ConnectionMode != store.NodeConnectionModeReverse || !node.Enabled || node.AgentID != agentIdentity {
		return nil, http.StatusForbidden, "forbidden", errors.New("node is not eligible for certificate renewal")
	}
	certRec, statusCode, errCode, err := a.checkCertRenewLedger(ctx, node, agentIdentity, normSerial)
	if err != nil {
		return nil, statusCode, errCode, err
	}
	expiresAt, hasExpiry := a.resolveCertRenewExpiry(node, certRec, normSerial)
	if !hasExpiry {
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "missing_cert_expiry", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return nil, http.StatusForbidden, "renew_not_eligible", errors.New("current certificate expiry is unknown")
	}
	remaining := expiresAt.Sub(a.clock().UTC())
	if remaining >= tunnel.DefaultCertRenewMaxRemainingValidity {
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "too_early", map[string]any{
			"peer_cert_serial": normSerial,
			"remaining_days":   int(remaining.Hours() / 24),
		})
		return nil, http.StatusForbidden, "renew_too_early", errors.New("certificate is not within the renewal window")
	}
	return node, 0, "", nil
}

func (a *App) handleTunnelCertRenew(ctx context.Context, nodeID int64, agentIdentity, peerSerial string, req tunnel.CertRenewRequest) (*tunnel.CertRenewResponse, int, string, error) {
	if a.certRenewLimiter != nil {
		if allowed, _ := a.certRenewLimiter.Allow("node:" + strconv.FormatInt(nodeID, 10)); !allowed {
			a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "rate_limited", nil)
			return nil, http.StatusTooManyRequests, "rate_limited", errors.New("certificate renewal rate limit exceeded")
		}
	}
	if statusCode, errCode, err := a.checkCertRenewPeerRevoked(ctx, nodeID, agentIdentity, peerSerial); err != nil {
		return nil, statusCode, errCode, err
	}
	csrPEM := []byte(strings.TrimSpace(req.CSRPEM))
	if len(csrPEM) == 0 {
		return nil, http.StatusBadRequest, "bad_request", errors.New("csr_pem is required")
	}
	csrCN, err := tunnel.ParseAndVerifyCSRSubject(csrPEM)
	if err != nil {
		return nil, http.StatusBadRequest, "invalid_csr", errors.New("invalid ECDSA P-256 CSR")
	}
	if csrCN != agentIdentity {
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "cn_mismatch", map[string]any{
			"csr_cn": csrCN,
		})
		return nil, http.StatusForbidden, "cn_mismatch", errors.New("CSR common name does not match authenticated node identity")
	}
	normSerial := pki.NormalizeCertSerialHex(peerSerial)
	node, statusCode, errCode, err := a.checkCertRenewEligibility(ctx, nodeID, agentIdentity, normSerial)
	if err != nil {
		return nil, statusCode, errCode, err
	}
	ca, err := pki.LoadCA(filepath.Join(a.cfg.PKIDir, "ca.crt"), filepath.Join(a.cfg.PKIDir, "ca.key"))
	if err != nil {
		return nil, http.StatusServiceUnavailable, "pki_unavailable", errors.New("internal CA is not available")
	}
	defer crypto.SecureZero(ca.KeyPEM)

	certPEM, signedCert, err := pki.SignNodeClientCSR(
		ca,
		csrPEM,
		agentIdentity,
		pki.WithValidity(tunnel.DefaultRenewedCertValidity),
		pki.WithClock(a.clock),
	)
	if err != nil {
		return nil, http.StatusInternalServerError, "sign_failed", errors.New("failed to sign renewed certificate")
	}
	serialHex, notAfter, _ := extractSignedCertMeta(signedCert)
	var notBefore time.Time
	if signedCert != nil && !signedCert.NotBefore.IsZero() {
		notBefore = signedCert.NotBefore.UTC()
	}
	if err := a.store.RecordRenewedNodeCert(ctx, node.ID, normSerial, serialHex, notBefore, notAfter); err != nil {
		statusCode, errCode, mappedErr := a.mapRenewPersistError(ctx, node.ID, agentIdentity, normSerial, err)
		return nil, statusCode, errCode, mappedErr
	}
	_ = a.authMgr.Audit().Record(ctx, "agent:"+agentIdentity, "node.cert.renewed", "node", strconv.FormatInt(node.ID, 10), map[string]any{
		"agent_id":             agentIdentity,
		"cert_serial":          serialHex,
		"previous_cert_serial": normSerial,
		"not_after":            notAfter.Format(time.RFC3339),
	})
	if a.webhookDisp != nil {
		a.webhookDisp.Emit(webhooks.EventNodeCertRotated, map[string]any{
			"node_id":              node.ID,
			"node_name":            node.Name,
			"agent_id":             agentIdentity,
			"cert_serial":          serialHex,
			"previous_cert_serial": normSerial,
			"not_after":            notAfter.Format(time.RFC3339),
		})
	}
	return &tunnel.CertRenewResponse{
		NodeCertPEM: string(certPEM),
		SerialHex:   serialHex,
		NotAfter:    notAfter,
	}, http.StatusOK, "", nil
}

func (a *App) mapRenewPersistError(ctx context.Context, nodeID int64, agentIdentity, normSerial string, err error) (int, string, error) {
	switch {
	case errors.Is(err, store.ErrNodeCertSuperseded):
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "cert_superseded", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return http.StatusForbidden, "cert_superseded", errors.New("a newer active certificate already exists for this node")
	case errors.Is(err, store.ErrNodeCertRevoked):
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "cert_revoked", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return http.StatusForbidden, "cert_revoked", errors.New("peer certificate has been revoked")
	case errors.Is(err, store.ErrConflict):
		a.auditCertRenewDenied(ctx, nodeID, agentIdentity, "cert_node_mismatch", map[string]any{
			"peer_cert_serial": normSerial,
		})
		return http.StatusForbidden, "forbidden", errors.New("peer certificate conflict")
	default:
		return http.StatusInternalServerError, "metadata_update_failed", errors.New("failed to persist renewed certificate metadata")
	}
}

func (a *App) handleAgentEnroll(ctx context.Context, req tunnel.EnrollRequest, remoteIP string) (*tunnel.EnrollResponse, int, string, error) {
	rawToken := strings.TrimSpace(req.Token)
	csrPEM := []byte(req.CSRPEM)
	if rawToken == "" || len(csrPEM) == 0 {
		return nil, http.StatusBadRequest, "bad_request", errors.New("token and csr_pem are required")
	}

	// Validate CSR syntax, signature, and P-256 curve BEFORE touching PostgreSQL or loading ca.key.
	if err := pki.ValidateECDSACSR(csrPEM); err != nil {
		return nil, http.StatusBadRequest, "invalid_csr", errors.New("invalid ECDSA P-256 CSR")
	}

	agentID, err := generateAgentID()
	if err != nil {
		return nil, http.StatusInternalServerError, "internal_error", errors.New("failed to generate agent identity")
	}

	tokenHash := server.HashJoinToken(rawToken)
	now := a.clock().UTC()
	reqName := sanitizeEnrolledNodeName(req.NodeName)
	agentVer, verErr := validateEnrolledAgentVersion(req.AgentVersion)
	if verErr != nil {
		return nil, http.StatusBadRequest, "bad_request", verErr
	}

	detected := resolveEnrolledDetectedIPs(req.DetectedIPv4, req.DetectedIPv6, remoteIP)

	var (
		caCertPEM   []byte
		nodeCertPEM []byte
	)
	node, err := a.store.ConsumeNodeJoinTokenAndCreateNode(ctx, tokenHash, now, func(tok store.NodeJoinToken) (*store.Node, error) {
		ca, caErr := pki.LoadCA(filepath.Join(a.cfg.PKIDir, "ca.crt"), filepath.Join(a.cfg.PKIDir, "ca.key"))
		if caErr != nil {
			return nil, errEnrollPKIUnavailable
		}
		defer crypto.SecureZero(ca.KeyPEM)

		signedPEM, signedCert, signErr := pki.SignNodeClientCSR(ca, csrPEM, agentID)
		if signErr != nil {
			return nil, signErr
		}
		caCertPEM = append([]byte(nil), ca.CertPEM...)
		nodeCertPEM = signedPEM

		var (
			certSerial    string
			certExpiresAt *time.Time
		)
		if signedCert != nil {
			if signedCert.SerialNumber != nil {
				if norm, normErr := store.NormalizeCertSerialHex(signedCert.SerialNumber.Text(16)); normErr == nil {
					certSerial = norm
				}
			}
			if !signedCert.NotAfter.IsZero() {
				exp := signedCert.NotAfter.UTC()
				certExpiresAt = &exp
			}
		}

		nodeName := resolveEnrolledNodeName(tok.NodeName, reqName, agentID)
		enrolled := buildEnrolledNodeFromToken(tok, nodeName, agentID, agentVer, detected, now)
		enrolled.LastCertSerialHex = certSerial
		enrolled.LastCertExpiresAt = certExpiresAt
		return enrolled, nil
	})
	if err != nil {
		return mapEnrollError(err)
	}

	_ = a.authMgr.Audit().Record(ctx, "agent-enroll", "node.enroll", "node", strconv.FormatInt(node.ID, 10), enrolledNodeAuditMeta(node, remoteIP))
	a.publishEnrolledNodeEvent(node, now)

	return &tunnel.EnrollResponse{
		NodeID:      node.ID,
		NodeName:    node.Name,
		AgentID:     node.AgentID,
		CACertPEM:   string(caCertPEM),
		NodeCertPEM: string(nodeCertPEM),
	}, http.StatusCreated, "", nil
}

type enrolledDetectedIPs struct {
	ipv4   string
	ipv6   string
	source string
}

func resolveEnrolledDetectedIPs(reqV4, reqV6, remoteIP string) enrolledDetectedIPs {
	var out enrolledDetectedIPs
	if addr, err := ipmgmt.ValidatePublicIPFamily(reqV4, ipmgmt.FamilyIPv4); err == nil {
		out.ipv4 = addr.String()
		out.source = store.NodeDetectedIPSourceHostInterface
	}
	if addr, err := ipmgmt.ValidatePublicIPFamily(reqV6, ipmgmt.FamilyIPv6); err == nil {
		out.ipv6 = addr.String()
		out.source = store.NodeDetectedIPSourceHostInterface
	}
	if peerHost := remoteAddrHost(remoteIP); peerHost != "" {
		if addr, fam, err := ipmgmt.ValidatePublicIP(peerHost); err == nil {
			if fam == ipmgmt.FamilyIPv4 && out.ipv4 == "" {
				out.ipv4 = addr.String()
				if out.source == "" {
					out.source = store.NodeDetectedIPSourceTunnelPeer
				}
			} else if fam == ipmgmt.FamilyIPv6 && out.ipv6 == "" {
				out.ipv6 = addr.String()
				if out.source == "" {
					out.source = store.NodeDetectedIPSourceTunnelPeer
				}
			}
		}
	}
	return out
}

func buildEnrolledNodeFromToken(
	tok store.NodeJoinToken,
	nodeName, agentID, agentVer string,
	detected enrolledDetectedIPs,
	now time.Time,
) *store.Node {
	dnsMetaJSON := "{}"
	if tok.DNSProviderID != nil {
		dnsMetaJSON = tok.DNSProviderMetaJSON
	}
	pubV4 := strings.TrimSpace(tok.PublicIPv4)
	if pubV4 == "" {
		pubV4 = detected.ipv4
	}
	pubV6 := strings.TrimSpace(tok.PublicIPv6)
	if pubV6 == "" {
		pubV6 = detected.ipv6
	}
	var detectedAt *time.Time
	if detected.ipv4 != "" || detected.ipv6 != "" {
		ts := now.UTC()
		detectedAt = &ts
	}
	return &store.Node{
		Name:                nodeName,
		ConnectionMode:      store.NodeConnectionModeReverse,
		AgentID:             agentID,
		AgentAddr:           "",
		PublicIPv4:          pubV4,
		PublicIPv6:          pubV6,
		DetectedIPv4:        detected.ipv4,
		DetectedIPv6:        detected.ipv6,
		DetectedIPSource:    detected.source,
		DetectedIPAt:        detectedAt,
		PublicDomain:        tok.PublicDomain,
		HostLabelBase:       tok.HostLabelBase,
		DNSProviderID:       cloneOptionalInt64(tok.DNSProviderID),
		DNSProviderMetaJSON: dnsMetaJSON,
		CoreType:            core.CoreTypeNone,
		CoreConfigJSON:      "{}",
		ConfigMode:          core.ConfigModeManaged,
		AgentVersion:        agentVer,
		InstalledCoresJSON:  "[]",
		CoreRunning:         false,
		Enabled:             tok.EffectiveEnabled(),
	}
}

func enrolledNodeAuditMeta(node *store.Node, remoteIP string) map[string]any {
	meta := map[string]any{
		"name":            node.Name,
		"agent_id":        node.AgentID,
		"connection_mode": node.ConnectionMode,
		"enabled":         node.Enabled,
		"remote_ip":       remoteIP,
	}
	if node.DetectedIPv4 != "" {
		meta["detected_ipv4"] = node.DetectedIPv4
	}
	if node.DetectedIPv6 != "" {
		meta["detected_ipv6"] = node.DetectedIPv6
	}
	if node.DetectedIPSource != "" {
		meta["detected_ip_source"] = node.DetectedIPSource
	}
	if node.DNSProviderID != nil {
		meta["dns_provider_id"] = *node.DNSProviderID
	}
	return meta
}

func (a *App) publishEnrolledNodeEvent(node *store.Node, now time.Time) {
	if a.sseHub == nil || node == nil {
		return
	}
	a.sseHub.PublishNodeStatus(server.SSENodeStatusEvent{
		TS:      now.Unix(),
		Action:  "created",
		NodeID:  node.ID,
		Name:    node.Name,
		Enabled: node.Enabled,
		XrayUp:  false,
	})
}

func cloneOptionalInt64(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func mapEnrollError(err error) (*tunnel.EnrollResponse, int, string, error) {
	switch {
	case errors.Is(err, store.ErrInvalidJoinToken):
		return nil, http.StatusUnauthorized, "invalid_token", errors.New("invalid or expired join token")
	case errors.Is(err, store.ErrConflict):
		return nil, http.StatusConflict, "conflict", errors.New("a node with this name already exists")
	case errors.Is(err, errEnrollPKIUnavailable):
		return nil, http.StatusServiceUnavailable, "pki_unavailable", errors.New("internal CA is not available")
	default:
		return nil, http.StatusInternalServerError, "enroll_failed", errors.New("failed to enroll node")
	}
}

func generateAgentID() (string, error) {
	var buf [12]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "agent-" + hex.EncodeToString(buf[:]), nil
}

func resolveEnrolledNodeName(tokenName, reqName, agentID string) string {
	if s := strings.TrimSpace(tokenName); s != "" {
		return s
	}
	if reqName != "" {
		return reqName
	}
	return "node-" + strings.TrimPrefix(agentID, "agent-")[:8]
}

func sanitizeEnrolledNodeName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
		if b.Len() >= 64 {
			break
		}
	}
	return strings.Trim(b.String(), ".-_")
}

func validateEnrolledAgentVersion(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 64 {
		return "", errors.New("agent_version exceeds 64 characters")
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return "", errors.New("agent_version must contain printable ASCII characters only")
		}
	}
	return s, nil
}
