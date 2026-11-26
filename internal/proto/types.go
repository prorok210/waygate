package proto

import "encoding/json"

// Agent HTTP API v1 endpoint paths (served strictly over mTLS HTTPS).
const (
	PathHealth        = "/agent/v1/health"
	PathMetrics       = "/agent/v1/metrics"
	PathXrayConfig    = "/agent/v1/xray/config"
	PathXrayUsersSync = "/agent/v1/xray/users/sync"
	PathProbeUpstream = "/agent/v1/probe/upstream"
	PathProbeTransit  = "/agent/v1/probe/transit"
	PathXrayRestart   = "/agent/v1/xray/restart"
)

// HealthResponse is returned by GET /agent/v1/health.
type HealthResponse struct {
	AgentVersion   string   `json:"agent_version"`
	XrayVersion    string   `json:"xray_version"`
	XrayRunning    bool     `json:"xray_running"`
	ConfigHash     string   `json:"config_hash"`
	UptimeSec      int64    `json:"uptime_sec"`
	ActiveInbounds []string `json:"active_inbounds"`
	Role           string   `json:"role"`
	CertExpiryDays *float64 `json:"cert_expiry_days,omitempty"`
}

// MetricsResponse is returned by GET /agent/v1/metrics.
type MetricsResponse struct {
	Timestamp   int64              `json:"timestamp"`
	System      SystemMetrics      `json:"system"`
	UserTraffic []UserTrafficDelta `json:"user_traffic"`
}

// SystemMetrics captures host telemetry collected from /proc and /sys.
type SystemMetrics struct {
	CPUPct         float64 `json:"cpu_pct"`
	MemUsedBytes   uint64  `json:"mem_used_bytes"`
	MemTotalBytes  uint64  `json:"mem_total_bytes"`
	MemAvailBytes  uint64  `json:"mem_avail_bytes"`
	NetRxBytes     uint64  `json:"net_rx_bytes"`
	NetTxBytes     uint64  `json:"net_tx_bytes"`
	NetRxBps       uint64  `json:"net_rx_bps"`
	NetTxBps       uint64  `json:"net_tx_bps"`
	DiskUsedBytes  uint64  `json:"disk_used_bytes"`
	DiskTotalBytes uint64  `json:"disk_total_bytes"`
	DiskUsedPct    float64 `json:"disk_used_pct"`
	Load1          float64 `json:"load1"`
	Load5          float64 `json:"load5"`
	Load15         float64 `json:"load15"`
	UptimeSec      uint64  `json:"uptime_sec"`
}

// UserTrafficDelta holds per-user Xray traffic deltas collected since the previous poll.
type UserTrafficDelta struct {
	Email         string `json:"email"`
	UplinkBytes   int64  `json:"uplink_bytes"`
	DownlinkBytes int64  `json:"downlink_bytes"`
}

// ApplyConfigRequest is sent to PUT /agent/v1/xray/config.
type ApplyConfigRequest struct {
	ConfigJSON   json.RawMessage `json:"config_json"`
	ExpectedHash string          `json:"expected_hash"`
	NoRestart    bool            `json:"no_restart,omitempty"`
}

// ApplyConfigResponse is returned by PUT /agent/v1/xray/config.
type ApplyConfigResponse struct {
	Applied     bool   `json:"applied"`
	ConfigHash  string `json:"config_hash"`
	XrayVersion string `json:"xray_version,omitempty"`
	RolledBack  bool   `json:"rolled_back,omitempty"`
	Error       string `json:"error,omitempty"`
}

// SyncUsersRequest is sent to POST /agent/v1/xray/users/sync.
type SyncUsersRequest struct {
	Inbounds []InboundUsers `json:"inbounds"`
}

// InboundUsers groups desired Xray users for a single inbound tag.
type InboundUsers struct {
	Tag   string     `json:"tag"`
	Users []XrayUser `json:"users"`
}

// XrayUser describes a single VLESS client account for live HandlerService sync.
type XrayUser struct {
	UUID  string `json:"uuid"`
	Email string `json:"email"`
	Flow  string `json:"flow,omitempty"`
}

// SyncUsersResponse is returned by POST /agent/v1/xray/users/sync.
type SyncUsersResponse struct {
	Added     int      `json:"added"`
	Removed   int      `json:"removed"`
	Unchanged int      `json:"unchanged"`
	Errors    []string `json:"errors,omitempty"`
}

// ProbeUpstreamRequest is sent to POST /agent/v1/probe/upstream.
type ProbeUpstreamRequest struct {
	OutboundJSON json.RawMessage `json:"outbound_json"`
	ProbeURL     string          `json:"probe_url,omitempty"`
	TimeoutSec   int             `json:"timeout_sec,omitempty"`
}

// ProbeUpstreamResponse is returned by POST /agent/v1/probe/upstream.
type ProbeUpstreamResponse struct {
	OK         bool   `json:"ok"`
	RTTMs      int64  `json:"rtt_ms"`
	EgressIP   string `json:"egress_ip,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	Error      string `json:"error,omitempty"`
}

// ProbeTransitRequest is sent to POST /agent/v1/probe/transit.
type ProbeTransitRequest struct {
	TargetIP   string `json:"target_ip"`
	Port       int    `json:"port"`
	SNI        string `json:"sni"`
	TimeoutSec int    `json:"timeout_sec,omitempty"`
}

// ProbeTransitResponse is returned by POST /agent/v1/probe/transit.
type ProbeTransitResponse struct {
	OK    bool   `json:"ok"`
	RTTMs int64  `json:"rtt_ms"`
	Error string `json:"error,omitempty"`
}

// RestartResponse is returned by POST /agent/v1/xray/restart.
type RestartResponse struct {
	Restarted   bool   `json:"restarted"`
	XrayVersion string `json:"xray_version,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ErrorResponse is the standard sanitized error envelope returned by agent endpoints.
type ErrorResponse struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}
