package sync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
)

const (
	defaultMirrorRenewBefore      = 30 * 24 * time.Hour
	defaultMirrorRenewCheckEvery  = 15 * time.Minute
	defaultMirrorRenewMinBackoff  = 5 * time.Minute
	defaultMirrorRenewMaxBackoff  = 6 * time.Hour
	defaultMirrorACMEIssueTimeout = 150 * time.Second
	defaultMirrorFailureWriteWait = 5 * time.Second
)

// MirrorProviderResolver resolves configured DNS providers by database ID.
type MirrorProviderResolver = certs.DNSProviderResolver

// ACMEIssuer issues and renews X.509 certificates for ACME-enabled subscription mirrors and nodes.
type ACMEIssuer = certs.Issuer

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
// ACME certificate issuance/renewal via internal/certs, persists the rotated TLS bundle,
// pushes it to the node agent, and re-probes health.
func (m *MirrorManager) RenewMirror(ctx context.Context, id int64) (*store.SubscriptionMirror, error) {
	if _, _, err := m.validateRenewPreconditions(ctx, id); err != nil {
		return nil, err
	}

	slot, releaseSlot := m.acquireMirrorSlot(id)
	defer releaseSlot()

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

// RunRenewalLoop runs the dedicated ACME certificate renewal worker independently from
// RunHealthLoop so slow ACME renewals never block or blind mirror health monitoring.
func (m *MirrorManager) RunRenewalLoop(ctx context.Context) {
	ticker := time.NewTicker(m.renewCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.runRenewalPass(ctx)
		}
	}
}

func (m *MirrorManager) runRenewalPass(ctx context.Context) {
	if m == nil || m.acme == nil {
		return
	}
	allMirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return
	}
	m.pruneStaleStateForLiveMirrors(allMirrors)

	now := m.clock()
	renewedAny := false
	for _, mir := range allMirrors {
		if ctx.Err() != nil {
			return
		}
		if !mir.Enabled || m.isProvisioningInFlight(mir.ID) || !m.shouldAttemptScheduledRenew(mir, now) {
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
	slot, releaseSlot := m.acquireMirrorSlot(mirrorID)
	defer releaseSlot()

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
			m.renewBackoff.RecordFailure(mir.ID, now)
			m.logger.Warn("scheduled ACME mirror renewal failed", "mirror_id", mir.ID, "domain", mir.Domain, "err", SanitizeReconcileText(err.Error()))
		}
		return false
	}
	m.renewBackoff.Reset(mir.ID)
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
	return m.renewBackoff.Allow(mir.ID, now)
}

func (m *MirrorManager) issueAndPersistCertLocked(
	ctx context.Context,
	node store.Node,
	mir store.SubscriptionMirror,
	gen uint64,
	persistFailureOnCtxDone bool,
) error {
	issueIn, err := m.prepareMirrorACMEIssueInput(ctx, node, mir)
	if err != nil {
		if persistFailureOnCtxDone || ctx.Err() == nil {
			m.recordACMEFailureForGen(ctx, mir.ID, gen, SanitizeReconcileText(err.Error()))
		}
		return err
	}

	sealed, err := certs.IssueAndSealMirrorCert(ctx, m.acme, m.box, issueIn)
	if err != nil {
		if persistFailureOnCtxDone || ctx.Err() == nil {
			m.recordACMEFailureForGen(ctx, mir.ID, gen, SanitizeReconcileText(err.Error()))
		}
		return err
	}

	slot, releaseSlot := m.acquireMirrorSlot(mir.ID)
	defer releaseSlot()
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
	fresh.CertPEM = sealed.CertPEM
	fresh.KeyPEMEnc = sealed.KeyPEMEnc
	fresh.CertNotAfter = &sealed.NotAfter
	fresh.CertIssuer = sealed.Issuer
	fresh.CertFingerprint = sealed.Fingerprint
	fresh.ACMELastRenewAt = &now
	fresh.ACMELastError = ""
	if fresh.Enabled && fresh.Status != store.MirrorStatusActive {
		fresh.Status = store.MirrorStatusProvisioning
	}
	if _, err := m.store.UpdateMirror(ctx, fresh); err != nil {
		return err
	}
	m.renewBackoff.Reset(mir.ID)
	return nil
}

func (m *MirrorManager) prepareMirrorACMEIssueInput(
	ctx context.Context,
	node store.Node,
	mir store.SubscriptionMirror,
) (certs.MirrorIssueInput, error) {
	in := certs.MirrorIssueInput{
		Mirror:            mir,
		HAProxyMirrorPort: m.effectiveHAProxyMirrorPort(),
		IssueTimeout:      m.acmeIssueTimeout,
	}
	switch mir.TLSMode {
	case store.MirrorTLSModeACMEDNS01:
		txtProv, _, err := m.resolveTXTProvider(ctx, mir.DNSProviderID)
		if err != nil {
			return certs.MirrorIssueInput{}, err
		}
		in.TXTProvider = txtProv
		return in, nil
	case store.MirrorTLSModeACMEALPN01:
		if mir.ListenPort != 443 {
			return certs.MirrorIssueInput{}, fmt.Errorf("%w: tls_mode %q requires listen_port 443", ErrMirrorInvalid, mir.TLSMode)
		}
		mirrorCli, err := m.resolveMirrorClient(node)
		if err != nil {
			return certs.MirrorIssueInput{}, err
		}
		in.ALPNClient = mirrorCli
		return in, nil
	default:
		return certs.MirrorIssueInput{}, fmt.Errorf("%w: mirror %d does not use ACME TLS", ErrMirrorInvalid, mir.ID)
	}
}

func (m *MirrorManager) recordACMEFailureForGen(ctx context.Context, mirrorID int64, gen uint64, reason string) {
	slot, releaseSlot := m.acquireMirrorSlot(mirrorID)
	defer releaseSlot()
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
