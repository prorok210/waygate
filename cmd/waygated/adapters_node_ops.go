package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
)

func (s *ipServiceAdapter) acquireNodeOp(nodeID int64) (func(), error) {
	if nodeID <= 0 {
		return func() {}, nil
	}
	s.nodeOpsMu.Lock()
	if s.nodeBusy == nil {
		s.nodeBusy = make(map[int64]bool)
	}
	if s.nodeBusy[nodeID] {
		s.nodeOpsMu.Unlock()
		return nil, ipmgmt.ErrRotationBusy
	}
	s.nodeBusy[nodeID] = true
	s.nodeOpsMu.Unlock()
	return func() {
		s.nodeOpsMu.Lock()
		delete(s.nodeBusy, nodeID)
		s.nodeOpsMu.Unlock()
	}, nil
}

func (s *ipServiceAdapter) acquireRotationNodeOp(ctx context.Context, rotationID int64) (func(), error) {
	if s.store == nil || rotationID <= 0 {
		return func() {}, nil
	}
	rot, err := s.store.GetIPRotationByID(ctx, rotationID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return func() {}, nil
		}
		return nil, err
	}
	if rot == nil || rot.NodeID <= 0 {
		return func() {}, nil
	}
	return s.acquireNodeOp(rot.NodeID)
}

func isNonTerminalStoreRotationState(state string) bool {
	switch ipmgmt.RotationState(state) {
	case ipmgmt.StateCompleted, ipmgmt.StateRolledBack, ipmgmt.StateFailed:
		return false
	default:
		return true
	}
}

func (s *ipServiceAdapter) RotateNodeIP(ctx context.Context, actor string, nodeID int64, family string) (*server.NodeRotateIPResponse, error) {
	normFamily, err := s.validateRotateNodeIPInput(nodeID, family)
	if err != nil {
		return nil, err
	}

	release, err := s.acquireNodeOp(nodeID)
	if err != nil {
		return nil, err
	}
	defer release()

	node, ipMeta, prov, ipSecrets, err := s.prepareNodeIPRotation(ctx, actor, nodeID, normFamily)
	if err != nil {
		return nil, err
	}

	oldIP := strings.TrimSpace(node.PublicIPv4)
	if normFamily == ipmgmt.FamilyIPv6 {
		oldIP = strings.TrimSpace(node.PublicIPv6)
	}

	newIP, newIPID, stepsCompleted, err := executeProviderIPRotation(ctx, prov, *node, ipMeta, normFamily)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.rotate_ip.failed", nodeID, map[string]any{
			"family":          normFamily,
			"provider_kind":   prov.Kind(),
			"steps_completed": stepsCompleted,
			"error":           sanitizeProviderMessage(err, ipSecrets...),
		})
		return nil, err
	}

	updatedNode, nextV4, nextV6, err := s.persistRotatedNodeIP(ctx, actor, *node, ipMeta, normFamily, newIP, newIPID, prov.Kind(), stepsCompleted)
	if err != nil {
		return nil, err
	}

	dnsUpdated, dnsDomain, dnsErrMsg, dnsSecrets := s.maybeUpdateRotatedNodeDNS(ctx, *updatedNode, nextV4, nextV6, ipSecrets)
	allSecrets := make([]string, 0, len(ipSecrets)+len(dnsSecrets))
	allSecrets = append(allSecrets, ipSecrets...)
	allSecrets = append(allSecrets, dnsSecrets...)

	mirrorDNSUpdated, mirrorDNSErrors, mirrorSecrets := s.maybeUpdateRotatedMirrorDNS(ctx, nodeID, nextV4, nextV6, allSecrets)
	allSecrets = append(allSecrets, mirrorSecrets...)

	reconciled, reconcileErrMsg := s.maybeReconcileAfterIPRotation(ctx, allSecrets)
	if stepsCompleted == nil {
		stepsCompleted = []string{}
	}
	s.recordNodeAudit(ctx, actor, "node.rotate_ip", nodeID, map[string]any{
		"family":             normFamily,
		"provider_kind":      prov.Kind(),
		"old_ip":             oldIP,
		"new_ip":             nextIPForFamily(normFamily, nextV4, nextV6),
		"steps_completed":    stepsCompleted,
		"dns_updated":        dnsUpdated,
		"dns_domain":         dnsDomain,
		"dns_error":          dnsErrMsg,
		"mirror_dns_updated": mirrorDNSUpdated,
		"mirror_dns_errors":  mirrorDNSErrors,
		"reconciled":         reconciled,
		"reconcile_error":    reconcileErrMsg,
	})

	return &server.NodeRotateIPResponse{
		OK:             true,
		NodeID:         nodeID,
		Family:         normFamily,
		OldIP:          oldIP,
		NewIP:          nextIPForFamily(normFamily, nextV4, nextV6),
		StepsCompleted: stepsCompleted,
		DNSUpdated:     dnsUpdated,
		DNSDomain:      dnsDomain,
		DNSError:       dnsErrMsg,
		Reconciled:     reconciled,
		ReconcileError: reconcileErrMsg,
		Node:           server.NodeToDTO(*updatedNode),
	}, nil
}

func nextIPForFamily(family, v4, v6 string) string {
	if family == ipmgmt.FamilyIPv6 {
		return v6
	}
	return v4
}

func (s *ipServiceAdapter) validateRotateNodeIPInput(nodeID int64, family string) (string, error) {
	if s == nil || s.store == nil || s.providers == nil {
		return "", fmt.Errorf("%w: IP service is not configured", ipmgmt.ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return "", fmt.Errorf("%w: node_id must be positive", ipmgmt.ErrInvalidConfig)
	}
	normFamily := strings.ToLower(strings.TrimSpace(family))
	if normFamily == "" {
		normFamily = ipmgmt.FamilyIPv4
	}
	if normFamily != ipmgmt.FamilyIPv4 && normFamily != ipmgmt.FamilyIPv6 {
		return "", fmt.Errorf("%w: family must be 'ipv4' or 'ipv6'", ipmgmt.ErrInvalidConfig)
	}
	return normFamily, nil
}

func (s *ipServiceAdapter) prepareNodeIPRotation(
	ctx context.Context,
	actor string,
	nodeID int64,
	normFamily string,
) (*store.Node, map[string]string, ipmgmt.Provider, []string, error) {
	activeRots, err := s.store.ListIPRotations(ctx, &nodeID, 100)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, r := range activeRots {
		if isNonTerminalStoreRotationState(r.State) {
			return nil, nil, nil, nil, fmt.Errorf("%w: node %d has active IP rotation %d (%s)", ipmgmt.ErrRotationBusy, nodeID, r.ID, r.State)
		}
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, nil, nil, ipmgmt.ErrNotFound
		}
		return nil, nil, nil, nil, err
	}
	if node.IPProviderID == nil || *node.IPProviderID <= 0 {
		s.recordNodeAudit(ctx, actor, "node.rotate_ip.failed", nodeID, map[string]any{
			"family": normFamily,
			"error":  "node has no bound IP provider",
		})
		return nil, nil, nil, nil, fmt.Errorf("%w: node %q has no bound ip_provider_id", ipmgmt.ErrInvalidConfig, node.Name)
	}

	ipMeta, err := ipmgmt.ParseProviderMetaJSON(node.IPProviderMetaJSON)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.rotate_ip.failed", nodeID, map[string]any{
			"family": normFamily,
			"error":  "invalid ip_provider_meta_json",
		})
		return nil, nil, nil, nil, err
	}

	ipSecrets := s.collectProviderSecrets(ctx, *node.IPProviderID)
	prov, err := s.providers.ResolveProvider(ctx, *node.IPProviderID)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.rotate_ip.failed", nodeID, map[string]any{
			"family": normFamily,
			"error":  sanitizeProviderMessage(err, ipSecrets...),
		})
		return nil, nil, nil, nil, err
	}
	if ok, reason := providerSupportsRotation(prov, ipMeta); !ok {
		s.recordNodeAudit(ctx, actor, "node.rotate_ip.failed", nodeID, map[string]any{
			"family":        normFamily,
			"provider_kind": prov.Kind(),
			"error":         reason,
		})
		return nil, nil, nil, nil, fmt.Errorf("%w: %s", ipmgmt.ErrUnsupported, reason)
	}
	return node, ipMeta, prov, ipSecrets, nil
}

func providerSupportsRotation(prov ipmgmt.Provider, ipMeta map[string]string) (bool, string) {
	if prov.Kind() == ipmgmt.ProviderKindHetzner {
		switch strings.ToLower(strings.TrimSpace(ipMeta["ip_type"])) {
		case ipmgmt.HetznerIPTypeFloating:
			return false, "hetzner floating ip_type does not support primary IP rotation"
		case ipmgmt.HetznerIPTypePrimary:
			return true, ""
		}
	}
	if !prov.Capabilities().CanRotateIP {
		return false, fmt.Sprintf("provider %q does not support IP rotation", prov.Kind())
	}
	return true, ""
}

func (s *ipServiceAdapter) persistRotatedNodeIP(
	ctx context.Context,
	actor string,
	node store.Node,
	ipMeta map[string]string,
	normFamily string,
	rawNewIP string,
	newIPID string,
	provKind string,
	stepsCompleted []string,
) (*store.Node, string, string, error) {
	addr, err := ipmgmt.ValidatePublicIPFamily(rawNewIP, normFamily)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.rotate_ip.failed", node.ID, map[string]any{
			"family":          normFamily,
			"provider_kind":   provKind,
			"steps_completed": stepsCompleted,
			"error":           "provider returned invalid IP address",
		})
		return nil, "", "", err
	}
	newIP := addr.String()

	nextV4 := strings.TrimSpace(node.PublicIPv4)
	nextV6 := strings.TrimSpace(node.PublicIPv6)
	if normFamily == ipmgmt.FamilyIPv4 {
		nextV4 = newIP
	} else {
		nextV6 = newIP
	}

	if err := s.store.UpdateNodeIPs(ctx, node.ID, nextV4, nextV6); err != nil {
		return nil, "", "", err
	}
	resetRetiredMonitorTargets(s.monitor, node.ID, node.PublicIPv4, nextV4, node.PublicIPv6, nextV6)

	if err := s.maybeUpdateRotatedPrimaryIPMeta(ctx, node.ID, ipMeta, normFamily, newIPID); err != nil {
		return nil, "", "", err
	}
	updatedNode, err := s.store.GetNodeByID(ctx, node.ID)
	if err != nil {
		return nil, "", "", err
	}
	return updatedNode, nextV4, nextV6, nil
}

func executeProviderIPRotation(
	ctx context.Context,
	prov ipmgmt.Provider,
	node store.Node,
	ipMeta map[string]string,
	family string,
) (newIP string, newIPID string, steps []string, err error) {
	datacenter := firstNonEmptyString(ipMeta["datacenter"], ipMeta["location"])
	serverID := strings.TrimSpace(ipMeta["server_id"])
	ipName := "waygate-" + node.Name + "-" + family

	if rotator, ok := prov.(ipmgmt.PrimaryIPRotator); ok {
		primaryIPID := strings.TrimSpace(ipMeta["primary_ip_id_"+family])
		if primaryIPID == "" {
			primaryIPID = strings.TrimSpace(ipMeta["primary_ip_id"])
		}
		res, rErr := rotator.RotatePrimaryIP(ctx, ipmgmt.RotatePrimaryIPRequest{
			Family:      family,
			IPType:      strings.TrimSpace(ipMeta["ip_type"]),
			ServerID:    serverID,
			PrimaryIPID: primaryIPID,
			Datacenter:  datacenter,
			Name:        ipName,
		})
		return res.NewIP, res.NewIPID, res.StepsCompleted, rErr
	}

	if ipProv, ok := prov.(ipmgmt.IPProvider); ok {
		alloc, aErr := ipProv.AllocateIP(ctx, ipmgmt.AllocateRequest{
			Family:     family,
			Name:       ipName,
			ServerID:   serverID,
			Datacenter: datacenter,
			IPType:     strings.TrimSpace(ipMeta["ip_type"]),
		})
		if aErr != nil {
			return "", "", nil, aErr
		}
		steps = append(steps, "allocate_ip")
		if !alloc.Assigned && serverID != "" {
			if err := ipProv.AssignIP(ctx, ipmgmt.AssignRequest{
				IPID:     alloc.ID,
				IP:       alloc.IP,
				IPType:   alloc.IPType,
				ServerID: serverID,
			}); err != nil {
				_ = ipProv.ReleaseIP(ctx, alloc.ID)
				return "", "", steps, err
			}
			steps = append(steps, "assign_ip")
		}
		oldIPID := firstNonEmptyString(ipMeta["primary_ip_id_"+family], ipMeta["primary_ip_id"], ipMeta["ip_id"])
		if oldIPID != "" && oldIPID != alloc.ID {
			if rErr := ipProv.ReleaseIP(ctx, oldIPID); rErr == nil {
				steps = append(steps, "release_ip")
			}
		}
		return alloc.IP, alloc.ID, steps, nil
	}

	return "", "", nil, fmt.Errorf("%w: provider %q does not implement IP rotation", ipmgmt.ErrUnsupported, prov.Kind())
}

func (s *ipServiceAdapter) maybeUpdateRotatedPrimaryIPMeta(
	ctx context.Context,
	nodeID int64,
	ipMeta map[string]string,
	family string,
	newIPID string,
) error {
	if strings.TrimSpace(newIPID) == "" {
		return nil
	}
	familyKey := "primary_ip_id_" + family
	changed := false
	switch {
	case strings.TrimSpace(ipMeta[familyKey]) != "":
		ipMeta[familyKey] = newIPID
		changed = true
	case strings.TrimSpace(ipMeta["primary_ip_id"]) != "":
		ipMeta["primary_ip_id"] = newIPID
		changed = true
	}
	if !changed {
		return nil
	}
	rawMeta, err := json.Marshal(ipMeta)
	if err != nil {
		return err
	}
	return s.store.UpdateNodeIPProviderMeta(ctx, nodeID, string(rawMeta))
}

func (s *ipServiceAdapter) maybeUpdateRotatedNodeDNS(
	ctx context.Context,
	node store.Node,
	nextV4 string,
	nextV6 string,
	existingSecrets []string,
) (updated bool, domain string, errMsg string, dnsSecrets []string) {
	if node.DNSProviderID == nil || *node.DNSProviderID <= 0 {
		return false, "", "", nil
	}
	dnsMeta, err := ipmgmt.ParseProviderMetaJSON(node.DNSProviderMetaJSON)
	if err != nil {
		return false, strings.TrimSpace(node.PublicDomain), sanitizeProviderMessage(err, existingSecrets...), nil
	}
	targetDomain := firstNonEmptyString(dnsMeta["record_name"], node.PublicDomain)
	if targetDomain == "" {
		return false, "", "", nil
	}

	dnsSecrets = s.collectProviderSecrets(ctx, *node.DNSProviderID)
	allSecrets := make([]string, 0, len(existingSecrets)+len(dnsSecrets))
	allSecrets = append(allSecrets, existingSecrets...)
	allSecrets = append(allSecrets, dnsSecrets...)

	prov, err := s.providers.ResolveProvider(ctx, *node.DNSProviderID)
	if err != nil {
		return false, targetDomain, sanitizeProviderMessage(err, allSecrets...), dnsSecrets
	}
	dnsProv, ok := prov.(ipmgmt.DNSProvider)
	if !ok {
		return false, targetDomain, "bound DNS provider does not support DNS updates", dnsSecrets
	}

	res, err := ipmgmt.UpdateNodeDNSRecords(ctx, dnsProv, ipmgmt.NodeDNSUpdateRequest{
		PublicDomain: node.PublicDomain,
		DNSMeta:      dnsMeta,
		IPv4:         nextV4,
		IPv6:         nextV6,
		Secrets:      allSecrets,
	})
	if res != nil && res.Domain != "" {
		targetDomain = res.Domain
	}
	if err != nil {
		return false, targetDomain, sanitizeProviderMessage(err, allSecrets...), dnsSecrets
	}
	return true, targetDomain, "", dnsSecrets
}

func (s *ipServiceAdapter) maybeUpdateRotatedMirrorDNS(
	ctx context.Context,
	nodeID int64,
	nextV4 string,
	nextV6 string,
	existingSecrets []string,
) (updated int, errs []string, mirrorSecrets []string) {
	mirrors, err := s.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &nodeID})
	if err != nil {
		return 0, []string{sanitizeProviderMessage(err, existingSecrets...)}, nil
	}
	for _, mir := range mirrors {
		if !mir.AutoDNS || mir.DNSProviderID == nil || *mir.DNSProviderID <= 0 {
			continue
		}
		sec := s.collectProviderSecrets(ctx, *mir.DNSProviderID)
		mirrorSecrets = append(mirrorSecrets, sec...)
		allSec := append([]string(nil), existingSecrets...)
		allSec = append(allSec, mirrorSecrets...)

		prov, perr := s.providers.ResolveProvider(ctx, *mir.DNSProviderID)
		if perr != nil {
			errs = append(errs, mir.Domain+": "+sanitizeProviderMessage(perr, allSec...))
			continue
		}
		dnsProv, ok := prov.(ipmgmt.DNSProvider)
		if !ok {
			errs = append(errs, mir.Domain+": bound DNS provider does not support DNS updates")
			continue
		}
		proxied := mir.DNSProxied && dnsProv.Kind() == "cloudflare"
		if _, uerr := ipmgmt.UpdateNodeDNSRecords(ctx, dnsProv, ipmgmt.NodeDNSUpdateRequest{
			PublicDomain: mir.Domain,
			ZoneID:       strings.TrimSpace(mir.DNSZoneID),
			IPv4:         nextV4,
			IPv6:         nextV6,
			Proxied:      &proxied,
			Secrets:      allSec,
		}); uerr != nil {
			errs = append(errs, mir.Domain+": "+sanitizeProviderMessage(uerr, allSec...))
			continue
		}
		updated++
	}
	return updated, errs, mirrorSecrets
}

func (s *ipServiceAdapter) maybeReconcileAfterIPRotation(ctx context.Context, secrets []string) (bool, string) {
	if s.syncer == nil {
		return false, ""
	}
	if err := s.syncer.ReconcileCluster(ctx); err != nil {
		return false, sanitizeProviderMessage(err, secrets...)
	}
	return true, ""
}

func (s *ipServiceAdapter) RebootNode(ctx context.Context, actor string, nodeID int64) (*server.NodeRebootResponse, error) {
	if s == nil || s.store == nil || s.providers == nil {
		return nil, fmt.Errorf("%w: IP service is not configured", ipmgmt.ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be positive", ipmgmt.ErrInvalidConfig)
	}

	release, err := s.acquireNodeOp(nodeID)
	if err != nil {
		return nil, err
	}
	defer release()

	prov, rebooter, serverID, ipSecrets, err := s.prepareNodeReboot(ctx, actor, nodeID)
	if err != nil {
		return nil, err
	}

	res, err := rebooter.RebootServer(ctx, ipmgmt.RebootServerRequest{
		ServerID: serverID,
	})
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.reboot.failed", nodeID, map[string]any{
			"provider_kind": prov.Kind(),
			"server_id":     serverID,
			"error":         sanitizeProviderMessage(err, ipSecrets...),
		})
		return nil, err
	}

	s.recordNodeAudit(ctx, actor, "node.reboot", nodeID, map[string]any{
		"provider_kind": prov.Kind(),
		"server_id":     res.ServerID,
		"action_id":     res.ActionID,
		"status":        res.Status,
		"rebooted":      res.Rebooted,
	})
	return &server.NodeRebootResponse{
		OK:       res.Rebooted,
		NodeID:   nodeID,
		ServerID: res.ServerID,
		ActionID: res.ActionID,
		Status:   res.Status,
		Rebooted: res.Rebooted,
	}, nil
}

func (s *ipServiceAdapter) prepareNodeReboot(
	ctx context.Context,
	actor string,
	nodeID int64,
) (ipmgmt.Provider, ipmgmt.ServerRebooter, string, []string, error) {
	activeRots, err := s.store.ListIPRotations(ctx, &nodeID, 100)
	if err != nil {
		return nil, nil, "", nil, err
	}
	for _, r := range activeRots {
		if isNonTerminalStoreRotationState(r.State) {
			return nil, nil, "", nil, fmt.Errorf("%w: node %d has active IP rotation %d (%s)", ipmgmt.ErrRotationBusy, nodeID, r.ID, r.State)
		}
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, "", nil, ipmgmt.ErrNotFound
		}
		return nil, nil, "", nil, err
	}
	if node.IPProviderID == nil || *node.IPProviderID <= 0 {
		s.recordNodeAudit(ctx, actor, "node.reboot.failed", nodeID, map[string]any{
			"error": "node has no bound IP provider",
		})
		return nil, nil, "", nil, fmt.Errorf("%w: node %q has no bound ip_provider_id", ipmgmt.ErrInvalidConfig, node.Name)
	}

	ipMeta, err := ipmgmt.ParseProviderMetaJSON(node.IPProviderMetaJSON)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.reboot.failed", nodeID, map[string]any{
			"error": "invalid ip_provider_meta_json",
		})
		return nil, nil, "", nil, err
	}

	ipSecrets := s.collectProviderSecrets(ctx, *node.IPProviderID)
	prov, err := s.providers.ResolveProvider(ctx, *node.IPProviderID)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.reboot.failed", nodeID, map[string]any{
			"error": sanitizeProviderMessage(err, ipSecrets...),
		})
		return nil, nil, "", nil, err
	}
	rebooter, ok := prov.(ipmgmt.ServerRebooter)
	if !prov.Capabilities().CanRebootServer || !ok {
		s.recordNodeAudit(ctx, actor, "node.reboot.failed", nodeID, map[string]any{
			"provider_kind": prov.Kind(),
			"error":         "provider does not support server reboot",
		})
		return nil, nil, "", nil, fmt.Errorf("%w: provider %q does not support server reboot", ipmgmt.ErrUnsupported, prov.Kind())
	}
	return prov, rebooter, strings.TrimSpace(ipMeta["server_id"]), ipSecrets, nil
}

type preparedNodeDNSSync struct {
	node         *store.Node
	provider     *store.Provider
	dnsProv      ipmgmt.DNSProvider
	dnsMeta      map[string]string
	targetDomain string
	ipv4         string
	ipv6         string
	secrets      []string
}

func (s *ipServiceAdapter) SyncNodeDNS(ctx context.Context, actor string, nodeID int64) (*server.NodeDNSSyncResponse, error) {
	if s == nil || s.store == nil || s.providers == nil {
		return nil, fmt.Errorf("%w: IP service is not configured", ipmgmt.ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be positive", ipmgmt.ErrInvalidConfig)
	}

	release, err := s.acquireNodeOp(nodeID)
	if err != nil {
		return nil, err
	}
	defer release()

	prep, err := s.prepareNodeDNSSync(ctx, actor, nodeID)
	if err != nil {
		return nil, err
	}

	res, err := ipmgmt.UpdateNodeDNSRecords(ctx, prep.dnsProv, buildNodeDNSUpdateRequest(prep))
	if err != nil {
		s.recordNodeDNSSyncFailure(ctx, actor, nodeID, prep, res, err)
		return nil, err
	}

	changes, zoneID := mapNodeDNSChanges(res)
	s.recordNodeAudit(ctx, actor, "node.dns.sync", nodeID, map[string]any{
		"provider_id":   prep.provider.ID,
		"provider_kind": prep.provider.Kind,
		"domain":        res.Domain,
		"zone_id":       zoneID,
		"changes":       changes,
	})
	return &server.NodeDNSSyncResponse{
		OK:           true,
		NodeID:       nodeID,
		ProviderID:   prep.provider.ID,
		ProviderName: prep.provider.Name,
		ProviderKind: prep.provider.Kind,
		Domain:       res.Domain,
		ZoneID:       zoneID,
		Changes:      changes,
	}, nil
}

func buildNodeDNSUpdateRequest(prep *preparedNodeDNSSync) ipmgmt.NodeDNSUpdateRequest {
	var proxiedOverride *bool
	if prep.dnsProv.Kind() == ipmgmt.ProviderKindCloudflare && strings.TrimSpace(prep.dnsMeta["proxied"]) == "" {
		falseVal := false
		proxiedOverride = &falseVal
	}
	return ipmgmt.NodeDNSUpdateRequest{
		PublicDomain: prep.node.PublicDomain,
		DNSMeta:      prep.dnsMeta,
		IPv4:         prep.ipv4,
		IPv6:         prep.ipv6,
		Proxied:      proxiedOverride,
		Secrets:      prep.secrets,
	}
}

func (s *ipServiceAdapter) recordNodeDNSSyncFailure(
	ctx context.Context,
	actor string,
	nodeID int64,
	prep *preparedNodeDNSSync,
	res *ipmgmt.NodeDNSUpdateResult,
	err error,
) {
	domain := prep.targetDomain
	rolledBack := false
	if res != nil {
		if res.Domain != "" {
			domain = res.Domain
		}
		rolledBack = res.RolledBack
	}
	s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
		"provider_id":   prep.provider.ID,
		"provider_kind": prep.provider.Kind,
		"domain":        domain,
		"rolled_back":   rolledBack,
		"error":         sanitizeProviderMessage(err, prep.secrets...),
	})
}

func mapNodeDNSChanges(res *ipmgmt.NodeDNSUpdateResult) ([]server.NodeDNSRecordChangeDTO, string) {
	changes := make([]server.NodeDNSRecordChangeDTO, 0, len(res.Changes))
	zoneID := res.ZoneID
	for _, ch := range res.Changes {
		if zoneID == "" && ch.ZoneID != "" {
			zoneID = ch.ZoneID
		}
		changes = append(changes, server.NodeDNSRecordChangeDTO{
			Type:            ch.Type,
			Name:            ch.Name,
			Action:          ipmgmt.DNSRecordChangeAction(ch),
			ZoneID:          ch.ZoneID,
			RecordID:        ch.RecordID,
			PreviousContent: ch.PreviousContent,
			Content:         ch.NewContent,
			TTL:             ch.NewTTL,
			Proxied:         ch.NewProxied,
		})
	}
	return changes, zoneID
}

func (s *ipServiceAdapter) prepareNodeDNSSync(ctx context.Context, actor string, nodeID int64) (*preparedNodeDNSSync, error) {
	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	if node.DNSProviderID == nil || *node.DNSProviderID <= 0 {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"error": "node has no bound DNS provider",
		})
		return nil, fmt.Errorf("%w: node %q has no bound dns_provider_id", ipmgmt.ErrInvalidConfig, node.Name)
	}
	dnsMeta, err := ipmgmt.ParseProviderMetaJSON(node.DNSProviderMetaJSON)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"error": "invalid dns_provider_meta_json",
		})
		return nil, err
	}
	targetDomain := firstNonEmptyString(dnsMeta["record_name"], node.PublicDomain)
	if targetDomain == "" {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"error": "node has no target DNS domain",
		})
		return nil, fmt.Errorf("%w: node %q has no public_domain or dns_meta record_name", ipmgmt.ErrInvalidConfig, node.Name)
	}
	ipv4, ipv6, err := resolveNodeDNSSyncIPs(node)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"domain": targetDomain,
			"error":  sanitizeProviderMessage(err),
		})
		return nil, err
	}
	provRec, err := s.store.GetProviderByID(ctx, *node.DNSProviderID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	dnsSecrets := s.collectProviderSecrets(ctx, provRec.ID)
	prov, err := s.providers.ResolveProvider(ctx, provRec.ID)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"provider_id":   provRec.ID,
			"provider_kind": provRec.Kind,
			"domain":        targetDomain,
			"error":         sanitizeProviderMessage(err, dnsSecrets...),
		})
		return nil, err
	}
	dnsProv, ok := prov.(ipmgmt.DNSProvider)
	if !prov.Capabilities().CanManageDNS || !ok {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"provider_id":   provRec.ID,
			"provider_kind": provRec.Kind,
			"domain":        targetDomain,
			"error":         "provider does not support DNS management",
		})
		return nil, fmt.Errorf("%w: provider %q does not support DNS management", ipmgmt.ErrUnsupported, prov.Kind())
	}
	return &preparedNodeDNSSync{
		node:         node,
		provider:     provRec,
		dnsProv:      dnsProv,
		dnsMeta:      dnsMeta,
		targetDomain: targetDomain,
		ipv4:         ipv4,
		ipv6:         ipv6,
		secrets:      dnsSecrets,
	}, nil
}

func resolveNodeDNSSyncIPs(node *store.Node) (ipv4, ipv6 string, err error) {
	ipv4 = strings.TrimSpace(node.PublicIPv4)
	if node.PublishIPv6 {
		ipv6 = strings.TrimSpace(node.PublicIPv6)
	}
	if ipv4 == "" && ipv6 == "" {
		if strings.TrimSpace(node.PublicIPv6) != "" && !node.PublishIPv6 {
			return "", "", fmt.Errorf("%w: node has no publishable IP (enable publish_ipv6 or set public_ipv4)", ipmgmt.ErrInvalidConfig)
		}
		return "", "", fmt.Errorf("%w: node has no public_ipv4 or publishable public_ipv6", ipmgmt.ErrInvalidConfig)
	}
	return ipv4, ipv6, nil
}

func (s *ipServiceAdapter) collectProviderSecrets(ctx context.Context, providerID int64) []string {
	if s.store == nil || s.box == nil || providerID <= 0 {
		return nil
	}
	p, err := s.store.GetProviderByID(ctx, providerID)
	if err != nil || p == nil || p.ConfigEnc == "" {
		return nil
	}
	plain, err := s.box.DecryptString(p.ConfigEnc)
	if err != nil {
		return nil
	}
	buf := []byte(plain)
	defer crypto.SecureZero(buf)

	var cfg map[string]string
	if err := json.Unmarshal(buf, &cfg); err != nil {
		return nil
	}
	var secrets []string
	for k, v := range cfg {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" && isSensitiveConfigKey(k) {
			secrets = append(secrets, trimmed)
		}
	}
	return secrets
}

func isSensitiveConfigKey(key string) bool {
	lowerKey := strings.ToLower(key)
	if lowerKey == "auth_scheme" || lowerKey == "auth_login" {
		return false
	}
	for _, frag := range []string{"token", "secret", "password", "key", "auth"} {
		if strings.Contains(lowerKey, frag) {
			return true
		}
	}
	return false
}

func sanitizeProviderMessage(err error, secrets ...string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	for _, sec := range secrets {
		if sec != "" {
			msg = strings.ReplaceAll(msg, sec, "[REDACTED]")
		}
	}
	if len(msg) > 256 {
		msg = msg[:256]
	}
	return msg
}

func (s *ipServiceAdapter) recordNodeAudit(ctx context.Context, actor, action string, nodeID int64, meta map[string]any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, actor, action, "node", strconv.FormatInt(nodeID, 10), meta)
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
