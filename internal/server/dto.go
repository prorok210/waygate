package server

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

// HealthResponse is returned by GET /api/v1/health.
type HealthResponse struct {
	Status      string `json:"status"`
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	WebEmbedded bool   `json:"web_embedded"`
}

// LoginResponse is returned by POST /api/v1/auth/login and POST /api/v1/auth/totp.
type LoginResponse struct {
	Authenticated  bool                `json:"authenticated"`
	TOTPRequired   bool                `json:"totp_required"`
	ChallengeToken string              `json:"challenge_token,omitempty"`
	Admin          *auth.AdminIdentity `json:"admin,omitempty"`
	CSRFToken      string              `json:"csrf_token,omitempty"`
}

// MeResponse is returned by GET /api/v1/auth/me.
type MeResponse struct {
	Admin     auth.AdminIdentity `json:"admin"`
	CSRFToken string             `json:"csrf_token"`
}

// TOTPSetupResponse is returned by POST /api/v1/auth/totp/setup.
type TOTPSetupResponse struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
	QRSVG      string `json:"qr_svg,omitempty"`
}

// TOTPEnableResponse is returned by POST /api/v1/auth/totp/enable.
type TOTPEnableResponse struct {
	TOTPEnabled   bool     `json:"totp_enabled"`
	RecoveryCodes []string `json:"recovery_codes"`
	CSRFToken     string   `json:"csrf_token,omitempty"`
}

// TOTPDisableResponse is returned by POST /api/v1/auth/totp/disable.
type TOTPDisableResponse struct {
	TOTPEnabled bool   `json:"totp_enabled"`
	CSRFToken   string `json:"csrf_token,omitempty"`
}

// RevokeOtherSessionsResponse is returned by POST /api/v1/auth/sessions/revoke-others.
type RevokeOtherSessionsResponse struct {
	Revoked int64 `json:"revoked"`
}

// ChangePasswordResponse is returned by POST /api/v1/auth/change-password.
type ChangePasswordResponse struct {
	OK        bool   `json:"ok"`
	CSRFToken string `json:"csrf_token,omitempty"`
}

// NotifyTestResponse is returned by POST /api/v1/notify/test.
type NotifyTestResponse struct {
	OK     bool `json:"ok"`
	SentTo int  `json:"sent_to"`
}

// RealityKeypairDTO is returned by POST /api/v1/nodes/reality-keygen.
type RealityKeypairDTO = xray.RealityKeypair

// NodeDTO represents a cluster node without any encrypted private keys.
type NodeDTO struct {
	ID               int64       `json:"id"`
	Name             string      `json:"name"`
	Role             string      `json:"role"`
	AgentAddr        string      `json:"agent_addr"`
	PublicIPv4       string      `json:"public_ipv4"`
	PublicIPv6       string      `json:"public_ipv6"`
	RealityMode      string      `json:"reality_mode"`
	RealitySNI       string      `json:"reality_sni"`
	RealityDest      string      `json:"reality_dest"`
	CoverTLSPort     int         `json:"cover_tls_port"`
	ExitSNIMux       bool        `json:"exit_sni_mux"`
	DirectPort       int         `json:"direct_port"`
	TransitPort      int         `json:"transit_port"`
	RelaySlotPorts   map[int]int `json:"relay_slot_ports"`
	RealityPublicKey string      `json:"reality_public_key"`
	RealityShortID   string      `json:"reality_short_id"`
	HostLabelBase    string      `json:"host_label_base"`
	ClientTransport  string      `json:"client_transport"`
	TargetExitNodeID *int64      `json:"target_exit_node_id"`
	Enabled          bool        `json:"enabled"`
	LastSeenAt       *time.Time  `json:"last_seen_at"`
	LastXrayVersion  string      `json:"last_xray_version"`
	LastConfigHash   string      `json:"last_config_hash"`
	LastError        string      `json:"last_error"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

// NodeSyncResponse is returned by POST /api/v1/nodes/{id}/sync.
type NodeSyncResponse struct {
	OK         bool   `json:"ok"`
	NodeID     int64  `json:"node_id"`
	ConfigHash string `json:"config_hash"`
}

// NodeRestartResponse is returned by POST /api/v1/nodes/{id}/restart.
type NodeRestartResponse struct {
	OK          bool   `json:"ok"`
	NodeID      int64  `json:"node_id"`
	XrayVersion string `json:"xray_version"`
}

// UserDTO represents a VPN user with canonical subscription URL.
type UserDTO struct {
	ID                   int64      `json:"id"`
	Username             string     `json:"username"`
	VLESSUUID            string     `json:"vless_uuid"`
	SubToken             string     `json:"sub_token"`
	SubURL               string     `json:"sub_url"`
	Status               string     `json:"status"`
	TrafficLimitBytes    int64      `json:"traffic_limit_bytes"`
	TrafficUsedBytes     int64      `json:"traffic_used_bytes"`
	TrafficResetStrategy string     `json:"traffic_reset_strategy"`
	LastResetAt          *time.Time `json:"last_reset_at"`
	ExpireAt             *time.Time `json:"expire_at"`
	AssignedSlot         int        `json:"assigned_slot"`
	AllowDirect          bool       `json:"allow_direct"`
	Note                 string     `json:"note"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// SubscriptionFormatsDTO lists direct format-specific subscription links.
type SubscriptionFormatsDTO struct {
	VLESS   string `json:"vless"`
	SingBox string `json:"singbox"`
	Clash   string `json:"clash"`
	HTML    string `json:"html"`
}

// SubscriptionPreviewDTO is returned by GET /api/v1/users/{id}/subscription.
type SubscriptionPreviewDTO struct {
	SubURL  string                 `json:"sub_url"`
	Formats SubscriptionFormatsDTO `json:"formats"`
	QRSVG   string                 `json:"qr_svg"`
}

// NodeMetricSummaryDTO summarizes current health and metrics for a single node.
type NodeMetricSummaryDTO struct {
	NodeID          int64      `json:"node_id"`
	Name            string     `json:"name"`
	Role            string     `json:"role"`
	Enabled         bool       `json:"enabled"`
	XrayUp          bool       `json:"xray_up"`
	ActiveUsers     int        `json:"active_users"`
	CPUPct          float64    `json:"cpu_pct"`
	MemUsedBytes    int64      `json:"mem_used_bytes"`
	MemTotalBytes   int64      `json:"mem_total_bytes"`
	NetRxBps        int64      `json:"net_rx_bps"`
	NetTxBps        int64      `json:"net_tx_bps"`
	DiskUsedPct     float64    `json:"disk_used_pct"`
	Load1           float64    `json:"load1"`
	LastSeenAt      *time.Time `json:"last_seen_at"`
	LastXrayVersion string     `json:"last_xray_version"`
	LastError       string     `json:"last_error"`
}

// MetricsSummaryResponse is returned by GET /api/v1/metrics/summary.
type MetricsSummaryResponse struct {
	Nodes             []NodeMetricSummaryDTO `json:"nodes"`
	ActiveAlertsCount int                    `json:"active_alerts_count"`
	TotalUsers        int                    `json:"total_users"`
	ActiveUsers       int                    `json:"active_users"`
}

// MetricPointDTO is one bucketed point returned by GET /api/v1/metrics/timeseries.
type MetricPointDTO struct {
	TS            int64   `json:"ts"`
	CPUPct        float64 `json:"cpu_pct"`
	MemUsedBytes  int64   `json:"mem_used_bytes"`
	MemTotalBytes int64   `json:"mem_total_bytes"`
	NetRxBps      int64   `json:"net_rx_bps"`
	NetTxBps      int64   `json:"net_tx_bps"`
	DiskUsedPct   float64 `json:"disk_used_pct"`
	Load1         float64 `json:"load1"`
	XrayUpRatio   float64 `json:"xray_up_ratio"`
	ActiveUsers   int     `json:"active_users"`
}

// MetricsTimeseriesResponse is returned by GET /api/v1/metrics/timeseries.
type MetricsTimeseriesResponse struct {
	NodeID int64            `json:"node_id"`
	Range  string           `json:"range"`
	Points []MetricPointDTO `json:"points"`
}

// AlertRuleDTO represents an alert rule.
type AlertRuleDTO struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Metric      string     `json:"metric"`
	Operator    string     `json:"operator"`
	Threshold   float64    `json:"threshold"`
	DurationSec int        `json:"duration_sec"`
	Severity    string     `json:"severity"`
	Enabled     bool       `json:"enabled"`
	MutedUntil  *time.Time `json:"muted_until"`
}

// AlertEventDTO represents a firing or resolved alert event enriched with rule/node metadata.
type AlertEventDTO struct {
	ID         int64      `json:"id"`
	RuleID     int64      `json:"rule_id"`
	RuleName   string     `json:"rule_name"`
	NodeID     *int64     `json:"node_id"`
	NodeName   string     `json:"node_name"`
	State      string     `json:"state"`
	Severity   string     `json:"severity"`
	Value      float64    `json:"value"`
	Message    string     `json:"message"`
	FiredAt    time.Time  `json:"fired_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
}

// UpstreamDTO represents an upstream candidate without encrypted config or credentials.
type UpstreamDTO struct {
	ID                int64           `json:"id"`
	Slot              int             `json:"slot"`
	Name              string          `json:"name"`
	Protocol          string          `json:"protocol"`
	Summary           json.RawMessage `json:"summary"`
	LastProbeOK       *bool           `json:"last_probe_ok"`
	LastProbeRTTMs    int64           `json:"last_probe_rtt_ms"`
	LastProbeEgressIP string          `json:"last_probe_egress_ip"`
	LastProbeAt       *time.Time      `json:"last_probe_at"`
	LastProbeError    string          `json:"last_probe_error"`
	CreatedAt         time.Time       `json:"created_at"`
}

// UpstreamHistoryDTO represents one historical slot transition.
type UpstreamHistoryDTO struct {
	ID         int64     `json:"id"`
	Slot       int       `json:"slot"`
	UpstreamID *int64    `json:"upstream_id"`
	Mode       string    `json:"mode"`
	AppliedBy  string    `json:"applied_by"`
	AppliedAt  time.Time `json:"applied_at"`
}

// SlotDTO represents an egress slot along with its candidate upstreams and rollback history.
type SlotDTO struct {
	Slot             int                  `json:"slot"`
	Mode             string               `json:"mode"`
	ActiveUpstreamID *int64               `json:"active_upstream_id"`
	TransitUUID      string               `json:"transit_uuid"`
	Label            string               `json:"label"`
	UpdatedAt        time.Time            `json:"updated_at"`
	Upstreams        []UpstreamDTO        `json:"upstreams"`
	History          []UpstreamHistoryDTO `json:"history"`
}

// IPCheckDTO represents one IPv4/IPv6 health probe record enriched with node name.
type IPCheckDTO struct {
	ID        int64     `json:"id"`
	NodeID    int64     `json:"node_id"`
	NodeName  string    `json:"node_name"`
	IP        string    `json:"ip"`
	Family    string    `json:"family"`
	Port      int       `json:"port"`
	OK        bool      `json:"ok"`
	RTTMs     int64     `json:"rtt_ms"`
	Detail    string    `json:"detail"`
	CheckedAt time.Time `json:"checked_at"`
}

// ProviderDTO represents a cloud/DNS provider exposing ONLY configured_keys, never secret values.
type ProviderDTO struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Kind           string    `json:"kind"`
	ConfiguredKeys []string  `json:"configured_keys"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// IPRotationDTO represents a resumable IP rotation state machine record.
type IPRotationDTO struct {
	ID         int64           `json:"id"`
	NodeID     int64           `json:"node_id"`
	NodeName   string          `json:"node_name"`
	ProviderID *int64          `json:"provider_id"`
	State      string          `json:"state"`
	OldIPv4    string          `json:"old_ipv4"`
	NewIPv4    string          `json:"new_ipv4"`
	OldIPv6    string          `json:"old_ipv6"`
	NewIPv6    string          `json:"new_ipv6"`
	Plan       json.RawMessage `json:"plan"`
	Rollback   json.RawMessage `json:"rollback"`
	Error      string          `json:"error"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// AuditDTO represents an immutable sanitized audit log entry.
type AuditDTO struct {
	ID         int64           `json:"id"`
	Actor      string          `json:"actor"`
	Action     string          `json:"action"`
	TargetKind string          `json:"target_kind"`
	TargetID   string          `json:"target_id"`
	Meta       json.RawMessage `json:"meta"`
	CreatedAt  time.Time       `json:"created_at"`
}

func nodeToDTO(n store.Node) NodeDTO {
	ports := make(map[int]int)
	if n.RelaySlotPortsJSON != "" && n.RelaySlotPortsJSON != "{}" {
		_ = json.Unmarshal([]byte(n.RelaySlotPortsJSON), &ports)
	}
	clientTransport := n.ClientTransport
	if clientTransport == "" {
		clientTransport = xray.ClientTransportXHTTP
	}
	var targetExitNodeID *int64
	if n.TargetExitNodeID != nil {
		v := *n.TargetExitNodeID
		targetExitNodeID = &v
	}
	return NodeDTO{
		ID:               n.ID,
		Name:             n.Name,
		Role:             n.Role,
		AgentAddr:        n.AgentAddr,
		PublicIPv4:       n.PublicIPv4,
		PublicIPv6:       n.PublicIPv6,
		RealityMode:      n.RealityMode,
		RealitySNI:       n.RealitySNI,
		RealityDest:      n.RealityDest,
		CoverTLSPort:     n.CoverTLSPort,
		ExitSNIMux:       n.ExitSNIMux,
		DirectPort:       n.DirectPort,
		TransitPort:      n.TransitPort,
		RelaySlotPorts:   ports,
		RealityPublicKey: n.RealityPublicKey,
		RealityShortID:   n.RealityShortID,
		HostLabelBase:    n.HostLabelBase,
		ClientTransport:  clientTransport,
		TargetExitNodeID: targetExitNodeID,
		Enabled:          n.Enabled,
		LastSeenAt:       n.LastSeenAt,
		LastXrayVersion:  n.LastXrayVersion,
		LastConfigHash:   n.LastConfigHash,
		LastError:        n.LastError,
		CreatedAt:        n.CreatedAt,
		UpdatedAt:        n.UpdatedAt,
	}
}

func userToDTO(u store.User, subPreviewer SubPreviewer) UserDTO {
	subURL := ""
	if subPreviewer != nil && u.SubToken != "" {
		subURL = subPreviewer.BuildSubURL(u.SubToken)
	}
	return UserDTO{
		ID:                   u.ID,
		Username:             u.Username,
		VLESSUUID:            u.VLESSUUID,
		SubToken:             u.SubToken,
		SubURL:               subURL,
		Status:               u.Status,
		TrafficLimitBytes:    u.TrafficLimitBytes,
		TrafficUsedBytes:     u.TrafficUsedBytes,
		TrafficResetStrategy: u.TrafficResetStrategy,
		LastResetAt:          u.LastResetAt,
		ExpireAt:             u.ExpireAt,
		AssignedSlot:         u.AssignedSlot,
		AllowDirect:          u.AllowDirect,
		Note:                 u.Note,
		CreatedAt:            u.CreatedAt,
		UpdatedAt:            u.UpdatedAt,
	}
}

func alertRuleToDTO(r store.AlertRule) AlertRuleDTO {
	return AlertRuleDTO{
		ID:          r.ID,
		Name:        r.Name,
		Metric:      r.Metric,
		Operator:    r.Operator,
		Threshold:   r.Threshold,
		DurationSec: r.DurationSec,
		Severity:    r.Severity,
		Enabled:     r.Enabled,
		MutedUntil:  r.MutedUntil,
	}
}

func upstreamToDTO(u store.Upstream) UpstreamDTO {
	return UpstreamDTO{
		ID:                u.ID,
		Slot:              u.Slot,
		Name:              u.Name,
		Protocol:          u.Protocol,
		Summary:           rawJSONObjectOrEmpty(u.SummaryJSON),
		LastProbeOK:       u.LastProbeOK,
		LastProbeRTTMs:    u.LastProbeRTTMs,
		LastProbeEgressIP: u.LastProbeEgressIP,
		LastProbeAt:       u.LastProbeAt,
		LastProbeError:    u.LastProbeError,
		CreatedAt:         u.CreatedAt,
	}
}

func upstreamHistoryToDTO(h store.UpstreamHistory) UpstreamHistoryDTO {
	return UpstreamHistoryDTO{
		ID:         h.ID,
		Slot:       h.Slot,
		UpstreamID: h.UpstreamID,
		Mode:       h.Mode,
		AppliedBy:  h.AppliedBy,
		AppliedAt:  h.AppliedAt,
	}
}

func ipCheckToDTO(c store.IPCheck, nodeNames map[int64]string) IPCheckDTO {
	return IPCheckDTO{
		ID:        c.ID,
		NodeID:    c.NodeID,
		NodeName:  nodeNames[c.NodeID],
		IP:        c.IP,
		Family:    c.Family,
		Port:      c.Port,
		OK:        c.OK,
		RTTMs:     c.RTTMs,
		Detail:    c.Detail,
		CheckedAt: c.CheckedAt,
	}
}

func ipRotationToDTO(r store.IPRotation, nodeNames map[int64]string) IPRotationDTO {
	return IPRotationDTO{
		ID:         r.ID,
		NodeID:     r.NodeID,
		NodeName:   nodeNames[r.NodeID],
		ProviderID: r.ProviderID,
		State:      r.State,
		OldIPv4:    r.OldIPv4,
		NewIPv4:    r.NewIPv4,
		OldIPv6:    r.OldIPv6,
		NewIPv6:    r.NewIPv6,
		Plan:       rawJSONObjectOrEmpty(r.PlanJSON),
		Rollback:   rawJSONObjectOrEmpty(r.RollbackJSON),
		Error:      r.Error,
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
	}
}

func auditToDTO(a store.AuditLog) AuditDTO {
	return AuditDTO{
		ID:         a.ID,
		Actor:      a.Actor,
		Action:     a.Action,
		TargetKind: a.TargetKind,
		TargetID:   a.TargetID,
		Meta:       rawJSONObjectOrEmpty(a.MetaJSON),
		CreatedAt:  a.CreatedAt,
	}
}

// providerToDTO extracts ONLY sorted key names from encrypted config without ever
// exposing secret config values.
func providerToDTO(p store.Provider, cipher auth.Cipher) ProviderDTO {
	keys := []string{}
	if p.ConfigEnc != "" && cipher != nil {
		if plain, err := cipher.DecryptString(p.ConfigEnc); err == nil {
			buf := []byte(plain)
			var cfg map[string]string
			if uErr := json.Unmarshal(buf, &cfg); uErr == nil && len(cfg) > 0 {
				keys = make([]string, 0, len(cfg))
				for k := range cfg {
					keys = append(keys, k)
				}
				sort.Strings(keys)
			}
			crypto.SecureZero(buf)
		}
	}
	return ProviderDTO{
		ID:             p.ID,
		Name:           p.Name,
		Kind:           p.Kind,
		ConfiguredKeys: keys,
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      p.UpdatedAt,
	}
}
