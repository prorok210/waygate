package cluster

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// LegacyNodeFieldMask tracks which legacy node fields were explicitly supplied on create/patch.
type LegacyNodeFieldMask struct {
	ClientTransport  bool
	TransitTransport bool
	RealityMode      bool
	RealitySNI       bool
	RealityDest      bool
	CoverTLSPort     bool
	ExitSNIMux       bool
	DirectPort       bool
	TransitPort      bool
	RealityShortID   bool
}

func effectiveRegistry(reg *core.Registry) *core.Registry {
	if reg != nil {
		return reg
	}
	return driver.DefaultRegistry()
}

// SyncNodeCoreAndLegacy normalizes node.CoreConfigJSON via the registered driver and
// synchronizes structured core_config fields with legacy store.Node columns.
func SyncNodeCoreAndLegacy(reg *core.Registry, node *store.Node, coreConfigExplicit bool, mask LegacyNodeFieldMask) error {
	if node == nil {
		return nil
	}
	reg = effectiveRegistry(reg)
	coreType := NormalizeCoreTypeForDiff(node.CoreType)
	node.CoreType = coreType
	if coreType == core.CoreTypeNone {
		if err := EnsureEmptyCoreConfigForNone(node.CoreConfigJSON); err != nil {
			return err
		}
		node.CoreConfigJSON = "{}"
		return nil
	}
	drv, ok := reg.Get(coreType)
	if !ok {
		return fmt.Errorf("unsupported core_type %q", coreType)
	}
	rawSubmittedJSON := node.CoreConfigJSON
	normJSON, err := drv.NormalizeCoreConfig(node.CoreConfigJSON)
	if err != nil {
		return err
	}
	node.CoreConfigJSON = normJSON

	if coreType == core.CoreTypeSingbox {
		return syncSingboxNodeCoreAndLegacy(node, normJSON, rawSubmittedJSON, coreConfigExplicit, mask)
	}
	if coreType != core.CoreTypeXray {
		return nil
	}

	var parsedCfg core.XrayCoreConfig
	if err := json.Unmarshal([]byte(normJSON), &parsedCfg); err != nil {
		return fmt.Errorf("decode xray core_config: %w", err)
	}
	if coreConfigExplicit {
		applyCoreConfigToNodeFields(node, parsedCfg, mask)
	}
	if err := applyLegacyMaskToCoreConfig(node, &parsedCfg, mask); err != nil {
		return err
	}

	updatedRaw, err := json.Marshal(parsedCfg)
	if err != nil {
		return err
	}
	tempNC := StoreNodeToGraphConfig(*node)
	tempNC.CoreConfigJSON = string(updatedRaw)
	if _, err := driverxray.SyncXrayNodeConfig(&tempNC); err != nil {
		return err
	}
	copySyncedXrayFieldsToStoreNode(node, tempNC)
	return nil
}

func syncSingboxNodeCoreAndLegacy(node *store.Node, normJSON, rawSubmittedJSON string, coreConfigExplicit bool, mask LegacyNodeFieldMask) error {
	var rawMerge string
	if coreConfigExplicit {
		rawMerge = rawSubmittedJSON
	}
	tempNC := StoreNodeToGraphConfig(*node)
	tempNC.CoreConfigJSON = normJSON
	merged, err := driversingbox.MergeSingboxCoreConfigFromNode(tempNC, rawMerge)
	if err != nil {
		return err
	}
	applySingboxLegacyMask(node, &merged, mask)
	if err := driversingbox.ApplySingboxCoreConfigToNode(merged, &tempNC); err != nil {
		return err
	}
	node.CoreConfigJSON = tempNC.CoreConfigJSON
	node.RealityMode = tempNC.RealityMode
	node.RealitySNI = tempNC.RealitySNI
	node.RealityDest = tempNC.RealityDest
	node.CoverTLSPort = tempNC.CoverTLSPort
	return nil
}

func applySingboxLegacyMask(node *store.Node, cfg *driversingbox.CoreConfig, mask LegacyNodeFieldMask) {
	if mask.RealityMode {
		cfg.RealityMode = strings.ToLower(strings.TrimSpace(node.RealityMode))
	}
	if mask.RealitySNI {
		cfg.RealitySNI = node.RealitySNI
	}
	if mask.RealityDest {
		cfg.RealityDest = node.RealityDest
	} else if mask.RealityMode && cfg.RealityMode == topology.RealityModeSelfSteal {
		cfg.RealityDest = ""
	}
	if mask.CoverTLSPort {
		cfg.CoverTLSPort = node.CoverTLSPort
	} else if mask.RealityMode && cfg.RealityMode == topology.RealityModeExternal {
		cfg.CoverTLSPort = 0
	}
}

func applyCoreConfigToNodeFields(node *store.Node, parsedCfg core.XrayCoreConfig, mask LegacyNodeFieldMask) {
	applyCoreConfigTransportAndPorts(node, parsedCfg, mask)
	applyCoreConfigRealityFields(node, parsedCfg, mask)
}

func applyCoreConfigTransportAndPorts(node *store.Node, parsedCfg core.XrayCoreConfig, mask LegacyNodeFieldMask) {
	if !mask.ClientTransport && (parsedCfg.ClientTransport == topology.ClientTransportXHTTP || parsedCfg.ClientTransport == topology.ClientTransportVision) {
		node.ClientTransport = parsedCfg.ClientTransport
	}
	if !mask.TransitTransport && parsedCfg.TransitTransport != "" {
		if parsedCfg.TransitTransport == topology.TransitTransportVision {
			node.TransitTransport = topology.TransitTransportVision
		} else {
			node.TransitTransport = topology.TransitTransportXHTTP
		}
	}
	if !mask.DirectPort && parsedCfg.DirectPort > 0 {
		node.DirectPort = parsedCfg.DirectPort
	}
	if !mask.TransitPort && parsedCfg.TransitPort > 0 {
		node.TransitPort = parsedCfg.TransitPort
	}
}

func applyCoreConfigRealityFields(node *store.Node, parsedCfg core.XrayCoreConfig, mask LegacyNodeFieldMask) {
	if !mask.RealityMode && parsedCfg.RealityMode != "" {
		node.RealityMode = parsedCfg.RealityMode
	}
	if !mask.RealitySNI && parsedCfg.RealitySNI != "" {
		node.RealitySNI = parsedCfg.RealitySNI
	}
	if !mask.RealityDest && parsedCfg.RealityDest != "" {
		node.RealityDest = parsedCfg.RealityDest
	}
	if !mask.CoverTLSPort && parsedCfg.CoverTLSPort > 0 {
		node.CoverTLSPort = parsedCfg.CoverTLSPort
	}
	if !mask.ExitSNIMux && parsedCfg.ExitSNIMux != nil {
		node.ExitSNIMux = *parsedCfg.ExitSNIMux
	}
	if !mask.RealityShortID && len(parsedCfg.ShortIDs) > 0 {
		node.RealityShortID = parsedCfg.ShortIDs[0]
	}
}

func applyLegacyMaskToCoreConfig(node *store.Node, parsedCfg *core.XrayCoreConfig, mask LegacyNodeFieldMask) error {
	if mask.ClientTransport {
		ct, err := topology.NormalizeClientTransport(node.ClientTransport)
		if err != nil {
			return errors.New("client_transport must be 'xhttp' or 'vision'")
		}
		node.ClientTransport = ct
		parsedCfg.ClientTransport = ct
	}
	if mask.TransitTransport {
		tt, err := topology.NormalizeTransitTransport(node.TransitTransport)
		if err != nil {
			return errors.New("transit_transport must be 'xhttp' or 'vision'")
		}
		node.TransitTransport = tt
		parsedCfg.TransitTransport = tt
	}
	if mask.RealityMode {
		parsedCfg.RealityMode = node.RealityMode
	}
	if mask.RealitySNI {
		parsedCfg.RealitySNI = node.RealitySNI
	}
	if mask.RealityDest {
		parsedCfg.RealityDest = node.RealityDest
	}
	if mask.CoverTLSPort {
		parsedCfg.CoverTLSPort = node.CoverTLSPort
	}
	if mask.ExitSNIMux {
		v := node.ExitSNIMux
		parsedCfg.ExitSNIMux = &v
	}
	if mask.DirectPort {
		parsedCfg.DirectPort = node.DirectPort
	}
	if mask.TransitPort {
		parsedCfg.TransitPort = node.TransitPort
	}
	if mask.RealityShortID {
		if node.RealityShortID == "" {
			parsedCfg.ShortIDs = nil
		} else {
			parsedCfg.ShortIDs = []string{node.RealityShortID}
		}
	}
	return nil
}

func copySyncedXrayFieldsToStoreNode(node *store.Node, tempNC topology.NodeConfig) {
	node.CoreConfigJSON = tempNC.CoreConfigJSON
	if tempNC.ClientTransport == topology.ClientTransportXHTTP || tempNC.ClientTransport == topology.ClientTransportVision {
		node.ClientTransport = tempNC.ClientTransport
	} else if node.ClientTransport == "" {
		node.ClientTransport = topology.ClientTransportXHTTP
	}
	node.TransitTransport = tempNC.TransitTransport
	node.RealityMode = tempNC.RealityMode
	node.RealitySNI = tempNC.RealitySNI
	node.RealityDest = tempNC.RealityDest
	node.CoverTLSPort = tempNC.CoverTLSPort
	node.ExitSNIMux = tempNC.ExitSNIMux
	node.DirectPort = tempNC.DirectPort
	node.TransitPort = tempNC.TransitPort
}
