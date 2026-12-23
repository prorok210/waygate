package cluster

import (
	"fmt"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// LegacyNodeFieldMask tracks which legacy node fields were explicitly supplied on create/patch.
type LegacyNodeFieldMask = core.LegacyNodeFieldMask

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

	syncer, ok := drv.(core.LegacyNodeSynchronizer)
	if !ok {
		return nil
	}
	tempNC := StoreNodeToGraphConfig(*node)
	tempNC.CoreConfigJSON = normJSON
	if err := syncer.SyncNodeWithLegacyMask(&tempNC, rawSubmittedJSON, coreConfigExplicit, mask); err != nil {
		return err
	}
	copySyncedFieldsToStoreNode(node, tempNC)
	return nil
}

func copySyncedFieldsToStoreNode(node *store.Node, tempNC topology.NodeConfig) {
	node.CoreConfigJSON = tempNC.CoreConfigJSON
	node.ClientTransport = tempNC.ClientTransport
	node.TransitTransport = tempNC.TransitTransport
	node.RealityMode = tempNC.RealityMode
	node.RealitySNI = tempNC.RealitySNI
	node.RealityDest = tempNC.RealityDest
	node.CoverTLSPort = tempNC.CoverTLSPort
	node.ExitSNIMux = tempNC.ExitSNIMux
	node.DirectPort = tempNC.DirectPort
	node.TransitPort = tempNC.TransitPort
	node.RealityShortID = tempNC.RealityShortID
}
