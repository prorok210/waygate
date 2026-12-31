package chains

import (
	"errors"
	"time"

	"github.com/prorok210/waygate/internal/upstream"
)

// ErrChainReconcileFailed indicates cluster reconciliation failed after a chain mutation (and DB state was rolled back).
var ErrChainReconcileFailed = errors.New("server: chain reconcile failed")

// ErrChainRevertFailed indicates both cluster reconciliation and automatic DB rollback failed.
var ErrChainRevertFailed = errors.New("server: chain reconcile and rollback failed")

// UpdateGatewayRequest carries optional mutable fields for GatewayService.UpdateGateway.
type UpdateGatewayRequest struct {
	Name      *string
	RawConfig *string
}

// ChainHopProbeResult captures the probe outcome for a single inter-hop transit edge.
type ChainHopProbeResult struct {
	HopOrder                  int     `json:"hop_order"`
	FromKind                  string  `json:"from_kind"`
	ToKind                    string  `json:"to_kind"`
	FromNodeID                *int64  `json:"from_node_id"`
	FromGatewayID             *int64  `json:"from_gateway_id"`
	FromNodeName              *string `json:"from_node_name"`
	FromGatewayName           *string `json:"from_gateway_name"`
	ToNodeID                  *int64  `json:"to_node_id"`
	ToGatewayID               *int64  `json:"to_gateway_id"`
	ToNodeName                *string `json:"to_node_name"`
	ToGatewayName             *string `json:"to_gateway_name"`
	ViaGatewayID              *int64  `json:"via_gateway_id,omitempty"`
	ViaGatewayName            string  `json:"via_gateway_name,omitempty"`
	TransitFamily             string  `json:"transit_family"`
	ActiveFamily              string  `json:"active_family,omitempty"`
	TransitInboundTag         string  `json:"transit_inbound_tag,omitempty"`
	FallbackTransitInboundTag string  `json:"fallback_transit_inbound_tag,omitempty"`
	ActiveTransitInboundTag   string  `json:"active_transit_inbound_tag,omitempty"`
	Target                    string  `json:"target"`
	OK                        bool    `json:"ok"`
	Status                    string  `json:"status,omitempty"`
	Degraded                  bool    `json:"degraded,omitempty"`
	RTTMs                     int64   `json:"rtt_ms"`
	Skipped                   bool    `json:"skipped,omitempty"`
	Error                     string  `json:"error,omitempty"`
	FailureStage              string  `json:"failure_stage,omitempty"`
	BytesRead                 int64   `json:"bytes_read,omitempty"`
	PayloadStall              bool    `json:"payload_stall,omitempty"`
	PrimaryTarget             string  `json:"primary_target,omitempty"`
	PrimaryOK                 *bool   `json:"primary_ok,omitempty"`
	PrimaryRTTMs              int64   `json:"primary_rtt_ms,omitempty"`
	PrimaryError              string  `json:"primary_error,omitempty"`
	PrimaryFailureStage       string  `json:"primary_failure_stage,omitempty"`
	PrimaryBytesRead          int64   `json:"primary_bytes_read,omitempty"`
	PrimaryPayloadStall       bool    `json:"primary_payload_stall,omitempty"`
	FallbackTarget            string  `json:"fallback_target,omitempty"`
	FallbackOK                *bool   `json:"fallback_ok,omitempty"`
	FallbackRTTMs             int64   `json:"fallback_rtt_ms,omitempty"`
	FallbackError             string  `json:"fallback_error,omitempty"`
	FallbackFailureStage      string  `json:"fallback_failure_stage,omitempty"`
	FallbackBytesRead         int64   `json:"fallback_bytes_read,omitempty"`
	FallbackPayloadStall      bool    `json:"fallback_payload_stall,omitempty"`
}

// ChainProbeResult captures the full probe result across chain hops and optional final gateway.
type ChainProbeResult struct {
	ChainID      int64                 `json:"chain_id"`
	OK           bool                  `json:"ok"`
	Status       string                `json:"status,omitempty"`
	Degraded     bool                  `json:"degraded,omitempty"`
	PayloadProbe bool                  `json:"payload_probe,omitempty"`
	PayloadBytes int                   `json:"payload_bytes,omitempty"`
	Hops         []ChainHopProbeResult `json:"hops"`
	GatewayProbe *upstream.ProbeResult `json:"gateway_probe,omitempty"`
	ProbedAt     *time.Time            `json:"probed_at,omitempty"`
	Error        string                `json:"error,omitempty"`
}

// ChainProbeOptions configures an on-demand chain probe request.
type ChainProbeOptions struct {
	ProbeURL     string
	PayloadProbe bool
	PayloadBytes int
	PayloadURL   string
}
