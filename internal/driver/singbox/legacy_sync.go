package singbox

import (
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

var _ core.LegacyNodeSynchronizer = (*Driver)(nil)

// SyncNodeWithLegacyMask synchronizes normalized sing-box core_config_json with legacy NodeConfig
// fields while respecting explicitly submitted create/patch field masks.
func (d *Driver) SyncNodeWithLegacyMask(
	n *topology.NodeConfig,
	rawSubmittedJSON string,
	coreConfigExplicit bool,
	mask core.LegacyNodeFieldMask,
) error {
	if n == nil {
		return nil
	}
	var rawMerge string
	if coreConfigExplicit {
		rawMerge = rawSubmittedJSON
	}
	merged, err := MergeSingboxCoreConfigFromNode(*n, rawMerge)
	if err != nil {
		return err
	}
	applySingboxLegacyMask(n, &merged, mask)
	return ApplySingboxCoreConfigToNode(merged, n)
}

func applySingboxLegacyMask(n *topology.NodeConfig, cfg *CoreConfig, mask core.LegacyNodeFieldMask) {
	if mask.RealityMode {
		cfg.RealityMode = strings.ToLower(strings.TrimSpace(n.RealityMode))
	}
	if mask.RealitySNI {
		cfg.RealitySNI = n.RealitySNI
	}
	if mask.RealityDest {
		cfg.RealityDest = n.RealityDest
	} else if mask.RealityMode && cfg.RealityMode == topology.RealityModeSelfSteal {
		cfg.RealityDest = ""
	}
	if mask.CoverTLSPort {
		cfg.CoverTLSPort = n.CoverTLSPort
	} else if mask.RealityMode && cfg.RealityMode == topology.RealityModeExternal {
		cfg.CoverTLSPort = 0
	}
}
