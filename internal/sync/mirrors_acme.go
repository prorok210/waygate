package sync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/acme"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

const (
	defaultMirrorRenewBefore      = 30 * 24 * time.Hour
	defaultMirrorRenewMinBackoff  = 5 * time.Minute
	defaultMirrorRenewMaxBackoff  = 6 * time.Hour
	defaultMirrorACMEIssueTimeout = 150 * time.Second
	defaultMirrorFailureWriteWait = 5 * time.Second
)

type renewBackoffState struct {
	failures    int
	nextAttempt time.Time
}

// MirrorProviderResolver resolves configured DNS providers by database ID.
type MirrorProviderResolver interface {
	ResolveDNSProvider(ctx context.Context, providerID int64) (ipmgmt.DNSProvider, error)
}

// ACMEIssuer issues and renews X.509 certificates for ACME-enabled subscription mirrors.
type ACMEIssuer interface {
	Issue(ctx context.Context, req acme.IssueRequest) (*acme.IssuedCert, error)
}

func (m *MirrorManager) validateRenewPreconditions(ctx context.Context, id int64) (*store.SubscriptionMirror, *store.Node, error) {
	mir, err := m.store.GetMirror(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if !IsACMETLSMode(mir.TLSMode) {
		return nil, nil, fmt.Errorf("%w: mirror %d uses tls_mode %q which does not support ACME renewal", ErrMirrorInvalid, id, mir.TLSMode)
	}
	node, err := m.requireReverseNode(ctx, mir.NodeID)
	if err != nil {
		return nil, nil, err
	}
	if !node.Enabled {
		return nil, nil, fmt.Errorf("%w: node %q is disabled", ErrMirrorInvalid, node.Name)
	}
	if m.acme == nil {
		return nil, nil, fmt.Errorf("%w: ACME manager is not configured", ErrMirrorInvalid)
	}
	return mir, node, nil
}

// RenewMirror cancels any superseded in-flight provisioning for mirror id, manually triggers
// ACME certificate issuance/renewal, persists the rotated TLS bundle, pushes it to the node agent,
// and re-probes health.
func (m *MirrorManager) RenewMirror(ctx context.Context, id int64) (*store.SubscriptionMirror, error) {
	if _, _, err := m.validateRenewPreconditions(ctx, id); err != nil {
		return nil, err
	}

	slot := m.mirrorSlot(id)
	slot.writeMu.Lock()
	gen, prevDone := m.supersedeMirrorJob(id)
	slot.writeMu.Unlock()

	if prevDone != nil {
		select {
		case <-prevDone:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	slot.execMu.Lock()
	defer slot.execMu.Unlock()

	if !m.isCurrentGeneration(id, gen) {
		return m.store.GetMirror(ctx, id)
	}
	mir, node, err := m.validateRenewPreconditions(ctx, id)
	if err != nil {
		return nil, err
	}

	if mir.AutoDNS && mir.DNSProviderID != nil {
		if dnsErr := m.syncMirrorAutoDNS(ctx, node, *mir); dnsErr != nil {
			errText := SanitizeReconcileText(dnsErr.Error())
			m.recordACMEFailureForGen(ctx, id, gen, errText)
			m.notifyDetached(ctx)
			return nil, fmt.Errorf("sync auto_dns before ACME renew: %w", dnsErr)
		}
	}

	if issueErr := m.issueAndPersistCertLocked(ctx, *node, *mir, gen, true); issueErr != nil {
		m.notifyDetached(ctx)
		return nil, issueErr
	}

	updated, err := m.store.GetMirror(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.isCurrentGeneration(id, gen) {
		_ = m.reconcileAndProbeForGen(ctx, updated, gen, true)
	}
	if fresh, gerr := m.store.GetMirror(ctx, id); gerr == nil {
		updated = fresh
	}
	m.notifyAll(ctx)
	return updated, nil
}

func (m *MirrorManager) notifyDetached(ctx context.Context) {
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultMirrorFailureWriteWait)
	defer cancel()
	m.notifyAll(notifyCtx)
}

func (m *MirrorManager) runRenewalPass(ctx context.Context) {
	if m == nil || m.acme == nil {
		return
	}
	enabled := true
	mirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{Enabled: &enabled})
	if err != nil {
		return
	}

	now := m.clock()
	renewedAny := false
	for _, mir := range mirrors {
		if ctx.Err() != nil {
			return
		}
		if m.isProvisioningInFlight(mir.ID) || !m.shouldAttemptScheduledRenew(mir, now) {
			continue
		}
		if m.attemptScheduledRenewOne(ctx, mir.ID, now) {
			renewedAny = true
		}
	}
	if renewedAny {
		m.notifyAll(ctx)
	}
}

func (m *MirrorManager) attemptScheduledRenewOne(ctx context.Context, mirrorID int64, now time.Time) bool {
	slot := m.mirrorSlot(mirrorID)
	if !slot.execMu.TryLock() {
		return false
	}
	defer slot.execMu.Unlock()

	if m.isProvisioningInFlight(mirrorID) {
		return false
	}
	gen := m.currentGeneration(mirrorID)
	mir, err := m.store.GetMirror(ctx, mirrorID)
	if err != nil || !m.shouldAttemptScheduledRenew(*mir, now) {
		return false
	}
	node, nerr := m.store.GetNodeByID(ctx, mir.NodeID)
	if nerr != nil || !node.Enabled || node.ConnectionMode != store.NodeConnectionModeReverse {
		return false
	}
	if err := m.issueAndPersistCertLocked(ctx, *node, *mir, gen, false); err != nil {
		if ctx.Err() == nil && m.isCurrentGeneration(mirrorID, gen) {
			m.recordRenewFailureBackoff(mir.ID, now)
			m.logger.Warn("scheduled ACME mirror renewal failed", "mirror_id", mir.ID, "domain", mir.Domain, "err", SanitizeReconcileText(err.Error()))
		}
		return false
	}
	m.resetRenewBackoff(mir.ID)
	if updated, gerr := m.store.GetMirror(ctx, mir.ID); gerr == nil && m.isCurrentGeneration(mirrorID, gen) {
		_ = m.reconcileAndProbeForGen(ctx, updated, gen, true)
	}
	return true
}

func (m *MirrorManager) shouldAttemptScheduledRenew(mir store.SubscriptionMirror, now time.Time) bool {
	if !mir.Enabled || !mir.NodeEnabled || mir.NodeConnectionMode != store.NodeConnectionModeReverse {
		return false
	}
	if !IsACMETLSMode(mir.TLSMode) {
		return false
	}
	due := strings.TrimSpace(mir.CertPEM) == "" || len(mir.KeyPEMEnc) == 0 ||
		mir.CertNotAfter == nil || mir.CertNotAfter.Sub(now) <= m.renewBefore
	if !due {
		return false
	}

	m.renewMu.Lock()
	defer m.renewMu.Unlock()
	if st, ok := m.renewBackoff[mir.ID]; ok && now.Before(st.nextAttempt) {
		return false
	}
	return true
}

func (m *MirrorManager) recordRenewFailureBackoff(mirrorID int64, now time.Time) {
	m.renewMu.Lock()
	defer m.renewMu.Unlock()

	st := m.renewBackoff[mirrorID]
	st.failures++
	delay := m.renewBackoffMin
	for i := 1; i < st.failures; i++ {
		if delay >= m.renewBackoffMax/2 {
			delay = m.renewBackoffMax
			break
		}
		delay *= 2
	}
	if delay > m.renewBackoffMax {
		delay = m.renewBackoffMax
	}
	st.nextAttempt = now.Add(delay)
	m.renewBackoff[mirrorID] = st
}

func (m *MirrorManager) resetRenewBackoff(mirrorID int64) {
	m.renewMu.Lock()
	delete(m.renewBackoff, mirrorID)
	m.renewMu.Unlock()
}

func (m *MirrorManager) issueAndPersistCertLocked(
	ctx context.Context,
	node store.Node,
	mir store.SubscriptionMirror,
	gen uint64,
	persistFailureOnCtxDone bool,
) error {
	req, err := m.buildACMEIssueRequest(ctx, node, mir)
	if err != nil {
		if persistFailureOnCtxDone || ctx.Err() == nil {
			m.recordACMEFailureForGen(ctx, mir.ID, gen, SanitizeReconcileText(err.Error()))
		}
		return err
	}

	issueCtx, cancelIssue := context.WithTimeout(ctx, m.acmeIssueTimeout)
	defer cancelIssue()

	issued, err := m.acme.Issue(issueCtx, req)
	if err != nil {
		if persistFailureOnCtxDone || ctx.Err() == nil {
			errText := SanitizeReconcileText(err.Error())
			m.recordACMEFailureForGen(ctx, mir.ID, gen, errText)
		}
		return err
	}

	encKey, err := m.box.EncryptWithAAD([]byte(issued.KeyPEM), []byte(mirrorKeyAAD))
	if err != nil {
		return fmt.Errorf("encrypt renewed mirror key: %w", err)
	}
	// Clear plaintext key material once sealed into AES-256-GCM.
	issuedKeyBytes := []byte(issued.KeyPEM)
	crypto.SecureZero(issuedKeyBytes)

	slot := m.mirrorSlot(mir.ID)
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if !m.isCurrentGeneration(mir.ID, gen) {
		return nil
	}
	fresh, err := m.store.GetMirror(ctx, mir.ID)
	if err != nil {
		return err
	}
	now := m.clock()
	fresh.CertPEM = issued.CertPEM
	fresh.KeyPEMEnc = encKey
	fresh.CertNotAfter = &issued.NotAfter
	fresh.CertIssuer = issued.Issuer
	fresh.CertFingerprint = issued.Fingerprint
	fresh.ACMELastRenewAt = &now
	fresh.ACMELastError = ""
	if fresh.Enabled && fresh.Status != store.MirrorStatusActive {
		fresh.Status = store.MirrorStatusProvisioning
	}
	if _, err := m.store.UpdateMirror(ctx, fresh); err != nil {
		return err
	}
	m.resetRenewBackoff(mir.ID)
	return nil
}

func (m *MirrorManager) buildACMEIssueRequest(ctx context.Context, node store.Node, mir store.SubscriptionMirror) (acme.IssueRequest, error) {
	req := acme.IssueRequest{
		Domain:   mir.Domain,
		Provider: mir.ACMEProvider,
		Email:    mir.ACMEEmail,
	}
	switch mir.TLSMode {
	case store.MirrorTLSModeACMEDNS01:
		txtProv, _, err := m.resolveTXTProvider(ctx, mir.DNSProviderID)
		if err != nil {
			return acme.IssueRequest{}, err
		}
		req.Mode = acme.ModeDNS01
		req.DNSProvider = txtProv
		req.DNSZoneID = strings.TrimSpace(mir.DNSZoneID)
		return req, nil
	case store.MirrorTLSModeACMEALPN01:
		if mir.ListenPort != 443 {
			return acme.IssueRequest{}, fmt.Errorf("%w: tls_mode %q requires listen_port 443", ErrMirrorInvalid, mir.TLSMode)
		}
		mirrorCli, err := m.resolveMirrorClient(node)
		if err != nil {
			return acme.IssueRequest{}, err
		}
		sniMux := buildNodeSNIMuxTarget(node)
		haPort := m.effectiveHAProxyMirrorPort()
		req.Mode = acme.ModeTLSALPN01
		req.InstallALPNChallenge = func(callCtx context.Context, domain, certPEM, keyPEM string, ttlSec int) error {
			_, cerr := mirrorCli.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
				Domain:            domain,
				Action:            proto.ACMEChallengeActionSet,
				ListenMode:        mir.ListenMode,
				ListenPort:        mir.ListenPort,
				CertPEM:           certPEM,
				KeyPEM:            keyPEM,
				TTLSec:            ttlSec,
				SNIMux:            sniMux,
				HAProxyMirrorPort: haPort,
			})
			return cerr
		}
		req.ClearALPNChallenge = func(callCtx context.Context, domain string) error {
			_, cerr := mirrorCli.SetMirrorACMEChallenge(callCtx, &proto.MirrorACMEChallengeRequest{
				Domain:            domain,
				Action:            proto.ACMEChallengeActionClear,
				ListenMode:        mir.ListenMode,
				ListenPort:        mir.ListenPort,
				SNIMux:            sniMux,
				HAProxyMirrorPort: haPort,
			})
			return cerr
		}
		return req, nil
	default:
		return acme.IssueRequest{}, fmt.Errorf("%w: mirror %d does not use ACME TLS", ErrMirrorInvalid, mir.ID)
	}
}

func (m *MirrorManager) recordACMEFailureForGen(ctx context.Context, mirrorID int64, gen uint64, reason string) {
	slot := m.mirrorSlot(mirrorID)
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if !m.isCurrentGeneration(mirrorID, gen) {
		return
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultMirrorFailureWriteWait)
	defer cancel()
	fresh, err := m.store.GetMirror(writeCtx, mirrorID)
	if err != nil {
		return
	}
	fresh.ACMELastError = reason
	now := m.clock()
	// Keep an already valid cert serving during transient proactive renewal outages.
	hasValidCert := strings.TrimSpace(fresh.CertPEM) != "" && len(fresh.KeyPEMEnc) > 0 &&
		fresh.CertNotAfter != nil && fresh.CertNotAfter.After(now)
	if !hasValidCert && fresh.Enabled {
		fresh.Status = store.MirrorStatusError
		fresh.LastError = reason
	}
	_, _ = m.store.UpdateMirror(writeCtx, fresh)
}

func (m *MirrorManager) resolveMirrorClient(node store.Node) (MirrorAgentClient, error) {
	if m.hasTunnelSession != nil && !m.hasTunnelSession(node.ID) {
		return nil, errors.New("node reverse tunnel is offline")
	}
	client, err := m.clients.ClientForNode(node)
	if err != nil {
		return nil, err
	}
	mirrorCli, ok := client.(MirrorAgentClient)
	if !ok {
		return nil, errors.New("agent client does not implement MirrorAgentClient")
	}
	return mirrorCli, nil
}

func (m *MirrorManager) resolveDNSProvider(ctx context.Context, providerID *int64) (ipmgmt.DNSProvider, error) {
	if providerID == nil || *providerID <= 0 {
		return nil, fmt.Errorf("%w: dns_provider_id is required", ErrMirrorInvalid)
	}
	if m.providers == nil {
		return nil, fmt.Errorf("%w: DNS provider resolver is not configured", ErrMirrorInvalid)
	}
	prov, err := m.providers.ResolveDNSProvider(ctx, *providerID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, ipmgmt.ErrNotFound) {
			return nil, fmt.Errorf("%w: dns_provider_id %d not found", ErrMirrorInvalid, *providerID)
		}
		return nil, err
	}
	if prov == nil || !prov.Capabilities().CanManageDNS {
		return nil, fmt.Errorf("%w: provider %d does not support DNS record management", ErrMirrorInvalid, *providerID)
	}
	return prov, nil
}

func (m *MirrorManager) resolveTXTProvider(ctx context.Context, providerID *int64) (ipmgmt.TXTRecordProvider, ipmgmt.DNSProvider, error) {
	dnsProv, err := m.resolveDNSProvider(ctx, providerID)
	if err != nil {
		return nil, nil, err
	}
	txtProv, ok := dnsProv.(ipmgmt.TXTRecordProvider)
	if !ok || !dnsProv.Capabilities().CanManageTXT {
		return nil, nil, fmt.Errorf("%w: DNS provider %d (%s) does not support automated TXT records for ACME DNS-01", ErrMirrorInvalid, *providerID, dnsProv.Kind())
	}
	return txtProv, dnsProv, nil
}

func (m *MirrorManager) validateMirrorDNSOptions(
	ctx context.Context,
	node *store.Node,
	tlsMode string,
	dnsProviderID *int64,
	autoDNS bool,
) (string, error) {
	if tlsMode != store.MirrorTLSModeACMEDNS01 && !autoDNS {
		if dnsProviderID == nil || *dnsProviderID <= 0 {
			return "", nil
		}
		prov, err := m.resolveDNSProvider(ctx, dnsProviderID)
		if err != nil {
			return "", err
		}
		return prov.Kind(), nil
	}
	if tlsMode == store.MirrorTLSModeACMEDNS01 {
		_, prov, err := m.resolveTXTProvider(ctx, dnsProviderID)
		if err != nil {
			return "", err
		}
		if autoDNS && strings.TrimSpace(node.PublicIPv4) == "" && strings.TrimSpace(node.PublicIPv6) == "" {
			return "", fmt.Errorf("%w: auto_dns requires node to have public_ipv4 or public_ipv6", ErrMirrorInvalid)
		}
		return prov.Kind(), nil
	}
	prov, err := m.resolveDNSProvider(ctx, dnsProviderID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(node.PublicIPv4) == "" && strings.TrimSpace(node.PublicIPv6) == "" {
		return "", fmt.Errorf("%w: auto_dns requires node to have public_ipv4 or public_ipv6", ErrMirrorInvalid)
	}
	return prov.Kind(), nil
}

func (m *MirrorManager) syncMirrorAutoDNS(ctx context.Context, node *store.Node, mir store.SubscriptionMirror) error {
	if !mir.AutoDNS || mir.DNSProviderID == nil {
		return nil
	}
	dnsProv, err := m.resolveDNSProvider(ctx, mir.DNSProviderID)
	if err != nil {
		return err
	}
	proxied := mir.DNSProxied && dnsProv.Kind() == "cloudflare"
	_, err = ipmgmt.UpdateNodeDNSRecords(ctx, dnsProv, ipmgmt.NodeDNSUpdateRequest{
		PublicDomain: mir.Domain,
		ZoneID:       strings.TrimSpace(mir.DNSZoneID),
		IPv4:         node.PublicIPv4,
		IPv6:         node.PublicIPv6,
		Proxied:      &proxied,
	})
	return err
}

func (m *MirrorManager) cleanupMirrorAutoDNS(ctx context.Context, mir store.SubscriptionMirror) error {
	if !mir.AutoDNS || mir.DNSProviderID == nil {
		return nil
	}
	dnsProv, err := m.resolveDNSProvider(ctx, mir.DNSProviderID)
	if err != nil {
		return err
	}
	node, _ := m.store.GetNodeByID(ctx, mir.NodeID)
	var records []ipmgmt.DNSRecord
	if node == nil || strings.TrimSpace(node.PublicIPv4) != "" {
		records = append(records, ipmgmt.DNSRecord{Type: "A", Name: mir.Domain, Delete: true})
	}
	if node == nil || strings.TrimSpace(node.PublicIPv6) != "" {
		records = append(records, ipmgmt.DNSRecord{Type: "AAAA", Name: mir.Domain, Delete: true})
	}
	if len(records) == 0 {
		records = []ipmgmt.DNSRecord{
			{Type: "A", Name: mir.Domain, Delete: true},
			{Type: "AAAA", Name: mir.Domain, Delete: true},
		}
	}
	_, err = dnsProv.UpdateRecords(ctx, ipmgmt.DNSUpdateRequest{
		ZoneID:  strings.TrimSpace(mir.DNSZoneID),
		Records: records,
	})
	if errors.Is(err, ipmgmt.ErrNotFound) {
		return nil
	}
	return err
}
