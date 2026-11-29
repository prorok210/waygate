package proto

import "encoding/json"

// Agent HTTP API v1 endpoint paths (served strictly over mTLS HTTPS).
const (
	PathHealth        = "/agent/v1/health"
	PathMetrics       = "/agent/v1/metrics"
	PathHostInfo      = "/agent/v1/hostinfo"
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
	Timestamp     int64              `json:"timestamp"`
	System        SystemMetrics      `json:"system"`
	UserTraffic   []UserTrafficDelta `json:"user_traffic"`
	UserOnlineIPs []UserOnlineIP     `json:"user_online_ips,omitempty"`
}

// UserOnlineIP holds the most recently observed active client IP for an Xray user email.
type UserOnlineIP struct {
	Email    string `json:"email"`
	IP       string `json:"ip"`
	LastSeen int64  `json:"last_seen,omitempty"`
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
	OutboundJSON    json.RawMessage   `json:"outbound_json"`
	DialerChainJSON []json.RawMessage `json:"dialer_chain_json,omitempty"`
	ProbeURL        string            `json:"probe_url,omitempty"`
	TimeoutSec      int               `json:"timeout_sec,omitempty"`
}

// ProbeUpstreamResponse is returned by POST /agent/v1/probe/upstream.
type ProbeUpstreamResponse struct {
	OK         bool   `json:"ok"`
	RTTMs      int64  `json:"rtt_ms"`
	EgressIP   string `json:"egress_ip,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Transit probe mode values for ProbeTransitRequest.Mode.
const (
	TransitProbeModeTLS = "tls"
	TransitProbeModeTCP = "tcp"
)

// ProbeTransitRequest is sent to POST /agent/v1/probe/transit.
type ProbeTransitRequest struct {
	TargetIP           string            `json:"target_ip"`
	Port               int               `json:"port"`
	SNI                string            `json:"sni"`
	Mode               string            `json:"mode,omitempty"`
	TimeoutSec         int               `json:"timeout_sec,omitempty"`
	DialerOutboundJSON json.RawMessage   `json:"dialer_outbound_json,omitempty"`
	DialerChainJSON    []json.RawMessage `json:"dialer_chain_json,omitempty"`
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

// HostInfoResponse is returned by GET /agent/v1/hostinfo.
type HostInfoResponse struct {
	Timestamp     int64               `json:"timestamp"`
	Hostname      string              `json:"hostname"`
	OS            string              `json:"os"`
	Distro        string              `json:"distro"`
	DistroID      string              `json:"distro_id,omitempty"`
	Kernel        string              `json:"kernel"`
	Arch          string              `json:"arch"`
	UptimeSec     uint64              `json:"uptime_sec"`
	CPU           HostCPUInfo         `json:"cpu"`
	Memory        HostMemoryInfo      `json:"memory"`
	Disks         []HostDiskInfo      `json:"disks"`
	Interfaces    []HostInterfaceInfo `json:"interfaces"`
	TCPCongestion string              `json:"tcp_congestion"`
	Connections   HostConnectionsInfo `json:"connections"`
}

// HostCPUInfo describes the host processor model and logical core count.
type HostCPUInfo struct {
	Model string `json:"model"`
	Cores int    `json:"cores"`
}

// HostMemoryInfo captures host RAM and swap capacity and usage in bytes.
type HostMemoryInfo struct {
	RAMTotalBytes  uint64 `json:"ram_total_bytes"`
	RAMUsedBytes   uint64 `json:"ram_used_bytes"`
	RAMAvailBytes  uint64 `json:"ram_avail_bytes"`
	SwapTotalBytes uint64 `json:"swap_total_bytes"`
	SwapAvailBytes uint64 `json:"swap_avail_bytes"`
	SwapUsedBytes  uint64 `json:"swap_used_bytes"`
}

// HostDiskInfo describes a mounted filesystem's capacity and usage in bytes.
type HostDiskInfo struct {
	Mountpoint string  `json:"mountpoint"`
	Device     string  `json:"device"`
	FSType     string  `json:"fs_type"`
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	AvailBytes uint64  `json:"avail_bytes"`
	UsedPct    float64 `json:"used_pct"`
}

// HostInterfaceInfo describes a host network interface, its addresses, MTU, and link state.
type HostInterfaceInfo struct {
	Name  string   `json:"name"`
	IPv4  []string `json:"ipv4"`
	IPv6  []string `json:"ipv6"`
	MTU   int      `json:"mtu"`
	State string   `json:"state"`
	MAC   string   `json:"mac,omitempty"`
}

// HostConnectionsInfo reports active kernel TCP and UDP socket counts.
type HostConnectionsInfo struct {
	TCP         int `json:"tcp"`
	UDP         int `json:"udp"`
	TCPTimeWait int `json:"tcp_time_wait,omitempty"`
	Total       int `json:"total"`
}
