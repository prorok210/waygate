package singbox

import (
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

const MaxSingboxMasqueradeContentBytes = maxSingboxMasqueradeContentBytes

func PrepareSingboxRenderStateForTest(ctx core.RenderContext) (topology.ClusterState, core.NodeContext, error) {
	return prepareSingboxRenderState(ctx)
}

func ValidateSingboxMasqueradeForTest(inb *InboundConfig) error {
	return validateSingboxMasquerade(inb)
}
