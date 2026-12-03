package notify

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFormatNodesTransitDegraded(t *testing.T) {
	text := formatNodes([]NodeSummary{
		{
			NodeID:          1,
			Name:            "edge-ru",
			Reachable:       true,
			XrayUp:          true,
			TransitOK:       true,
			TransitDegraded: true,
			IPHealthy:       true,
		},
	})
	assert.Contains(t, text, "[<b>DEGRADED</b>]")
	assert.Contains(t, text, "Transit: <code>degraded</code>")
	assert.Equal(t, "DEGRADED", nodeHealthLabel(NodeSummary{
		Reachable:       true,
		XrayUp:          true,
		TransitOK:       true,
		TransitDegraded: true,
		IPHealthy:       true,
	}))

	detailText := formatNodeDetail(NodeDetail{
		Summary: NodeSummary{
			NodeID:          1,
			Name:            "edge-ru",
			Reachable:       true,
			XrayUp:          true,
			TransitOK:       true,
			TransitDegraded: true,
			IPHealthy:       true,
		},
		Enabled:       true,
		TransitDetail: "primary ipv6 transit failed to exit-nl; using fallback ipv4",
	})
	assert.Contains(t, detailText, "[<b>DEGRADED</b>]")
	assert.Contains(t, detailText, "Transit: <code>degraded</code>")
	assert.Contains(t, detailText, "Transit detail: <code>primary ipv6 transit failed to exit-nl; using fallback ipv4</code>")
}
