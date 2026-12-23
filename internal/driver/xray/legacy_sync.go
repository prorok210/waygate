package xray

import (
	"encoding/json"
	"fmt"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

var _ core.LegacyNodeSynchronizer = (*Driver)(nil)

// SyncNodeWithLegacyMask synchronizes normalized Xray core_config_json with legacy NodeConfig
// fields while respecting explicitly submitted create/patch field masks.
func (d *Driver) SyncNodeWithLegacyMask(
	n *topology.NodeConfig,
	_ string,
	coreConfigExplicit bool,
	mask core.LegacyNodeFieldMask,
) error {
	if n == nil {
		return nil
	}
	var parsedCfg XrayCoreConfig
	if err := json.Unmarshal([]byte(n.CoreConfigJSON), &parsedCfg); err != nil {
		return fmt.Errorf("decode xray core_config: %w", err)
	}
	origShortID := n.RealityShortID
	if coreConfigExplicit {
		applyCoreConfigToNodeFields(n, parsedCfg, mask)
	}
	if err := applyLegacyMaskToCoreConfig(n, &parsedCfg, mask); err != nil {
		return err
	}
	updatedRaw, err := json.Marshal(parsedCfg)
	if err != nil {
		return fmt.Errorf("marshal xray core_config: %w", err)
	}
	n.CoreConfigJSON = string(updatedRaw)
	if _, err := SyncXrayNodeConfig(n); err != nil {
		return fmt.Errorf("sync xray node config: %w", err)
	}
	if n.ClientTransport != topology.ClientTransportXHTTP && n.ClientTransport != topology.ClientTransportVision {
		n.ClientTransport = topology.ClientTransportXHTTP
	}
	if !coreConfigExplicit || mask.RealityShortID {
		n.RealityShortID = origShortID
	}
	return nil
}

func applyCoreConfigToNodeFields(n *topology.NodeConfig, parsedCfg XrayCoreConfig, mask core.LegacyNodeFieldMask) {
	applyCoreConfigTransportAndPorts(n, parsedCfg, mask)
	applyCoreConfigRealityFields(n, parsedCfg, mask)
}

func applyCoreConfigTransportAndPorts(n *topology.NodeConfig, parsedCfg XrayCoreConfig, mask core.LegacyNodeFieldMask) {
	if !mask.ClientTransport && (parsedCfg.ClientTransport == topology.ClientTransportXHTTP || parsedCfg.ClientTransport == topology.ClientTransportVision) {
		n.ClientTransport = parsedCfg.ClientTransport
	}
	if !mask.TransitTransport && parsedCfg.TransitTransport != "" {
		if parsedCfg.TransitTransport == topology.TransitTransportVision {
			n.TransitTransport = topology.TransitTransportVision
		} else {
			n.TransitTransport = topology.TransitTransportXHTTP
		}
	}
	if !mask.DirectPort && parsedCfg.DirectPort > 0 {
		n.DirectPort = parsedCfg.DirectPort
	}
	if !mask.TransitPort && parsedCfg.TransitPort > 0 {
		n.TransitPort = parsedCfg.TransitPort
	}
}

func applyCoreConfigRealityFields(n *topology.NodeConfig, parsedCfg XrayCoreConfig, mask core.LegacyNodeFieldMask) {
	if !mask.RealityMode && parsedCfg.RealityMode != "" {
		n.RealityMode = parsedCfg.RealityMode
	}
	if !mask.RealitySNI && parsedCfg.RealitySNI != "" {
		n.RealitySNI = parsedCfg.RealitySNI
	}
	if !mask.RealityDest && parsedCfg.RealityDest != "" {
		n.RealityDest = parsedCfg.RealityDest
	}
	if !mask.CoverTLSPort && parsedCfg.CoverTLSPort > 0 {
		n.CoverTLSPort = parsedCfg.CoverTLSPort
	}
	if !mask.ExitSNIMux && parsedCfg.ExitSNIMux != nil {
		n.ExitSNIMux = *parsedCfg.ExitSNIMux
	}
	if !mask.RealityShortID && len(parsedCfg.ShortIDs) > 0 {
		n.RealityShortID = parsedCfg.ShortIDs[0]
	}
}

func applyLegacyMaskToCoreConfig(n *topology.NodeConfig, parsedCfg *XrayCoreConfig, mask core.LegacyNodeFieldMask) error {
	if mask.ClientTransport {
		ct, err := topology.NormalizeClientTransport(n.ClientTransport)
		if err != nil {
			return fmt.Errorf("client_transport must be 'xhttp' or 'vision': %w", err)
		}
		n.ClientTransport = ct
		parsedCfg.ClientTransport = ct
	}
	if mask.TransitTransport {
		tt, err := topology.NormalizeTransitTransport(n.TransitTransport)
		if err != nil {
			return fmt.Errorf("transit_transport must be 'xhttp' or 'vision': %w", err)
		}
		n.TransitTransport = tt
		parsedCfg.TransitTransport = tt
	}
	if mask.RealityMode {
		parsedCfg.RealityMode = n.RealityMode
	}
	if mask.RealitySNI {
		parsedCfg.RealitySNI = n.RealitySNI
	}
	if mask.RealityDest {
		parsedCfg.RealityDest = n.RealityDest
	}
	if mask.CoverTLSPort {
		parsedCfg.CoverTLSPort = n.CoverTLSPort
	}
	if mask.ExitSNIMux {
		v := n.ExitSNIMux
		parsedCfg.ExitSNIMux = &v
	}
	if mask.DirectPort {
		parsedCfg.DirectPort = n.DirectPort
	}
	if mask.TransitPort {
		parsedCfg.TransitPort = n.TransitPort
	}
	if mask.RealityShortID {
		if n.RealityShortID == "" {
			parsedCfg.ShortIDs = nil
		} else {
			parsedCfg.ShortIDs = []string{n.RealityShortID}
		}
	}
	return nil
}
