export type TimeseriesRange = "1h" | "6h" | "24h" | "7d";
export type NodeRole = "exit" | "relay";
export type RealityMode = "self_steal" | "external";
export type ClientTransport = "xhttp" | "vision";
export type UserStatus = "active" | "disabled" | "expired" | "limited";
export type TrafficResetStrategy = "none" | "day" | "week" | "month";
export type SlotMode = "direct" | "upstream" | "blackhole";
export type UpstreamProtocol =
  "vless" | "vmess" | "trojan" | "shadowsocks" | "socks" | "http" | "wireguard";
export type AlertMetric =
  | "cpu_pct"
  | "mem_used_pct"
  | "net_rx_bps"
  | "net_tx_bps"
  | "disk_used_pct"
  | "load1"
  | "node_down"
  | "xray_down"
  | "transit_down"
  | "ip_unhealthy"
  | "cert_expiry_days";
export type AlertOperator = ">" | ">=" | "<" | "<=" | "==";
export type AlertSeverity = "info" | "warning" | "critical";
export type AlertEventState = "firing" | "resolved";
export type ProviderKind = "manual" | "hetzner" | "cloudflare" | "sprintbox";
export type IPFamily = "ipv4" | "ipv6";
export type IPRotationState =
  | "planned"
  | "gated"
  | "cutting_over"
  | "verifying"
  | "completed"
  | "rolling_back"
  | "rolled_back"
  | "failed";

export interface ErrorEnvelope {
  code: string;
  error: string;
}

export interface ListEnvelope<T> {
  items: T[];
}

export interface OkResponse {
  ok: boolean;
}

export interface HealthResponse {
  status: string;
  version: string;
  commit: string;
  web_embedded: boolean;
}

export interface AdminDTO {
  id: number;
  username: string;
  totp_enabled: boolean;
}

export interface LoginResponse {
  authenticated: boolean;
  totp_required: boolean;
  challenge_token?: string;
  admin?: AdminDTO;
  csrf_token?: string;
}

export interface MeResponse {
  admin: AdminDTO;
  csrf_token: string;
}

export interface TOTPSetupResponse {
  secret: string;
  otpauth_uri: string;
  qr_svg?: string;
}

export interface TOTPEnableResponse {
  totp_enabled: boolean;
  recovery_codes: string[];
  csrf_token?: string;
}

export interface TOTPDisableResponse {
  totp_enabled: boolean;
  csrf_token?: string;
}

export interface SessionInfoDTO {
  id: number;
  current: boolean;
  user_agent: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
}

export interface RevokeOtherSessionsResponse {
  revoked: number;
}

export interface ChangePasswordInput {
  current_password: string;
  new_password: string;
  totp_code?: string;
}

export interface ChangePasswordResponse {
  ok: boolean;
  csrf_token?: string;
}

export interface NotifyTestResponse {
  ok: boolean;
  sent_to: number;
}

export interface RealityKeypairDTO {
  private_key: string;
  public_key: string;
  short_id: string;
}

export interface NodeDTO {
  id: number;
  name: string;
  role: NodeRole;
  agent_addr: string;
  public_ipv4: string;
  public_ipv6: string;
  reality_mode: RealityMode;
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: number;
  exit_sni_mux: boolean;
  direct_port: number;
  transit_port: number;
  relay_slot_ports: Record<string, number>;
  reality_public_key: string;
  reality_short_id: string;
  host_label_base: string;
  client_transport: ClientTransport;
  target_exit_node_id: number | null;
  enabled: boolean;
  last_seen_at: string | null;
  last_xray_version: string;
  last_config_hash: string;
  last_error: string;
  created_at: string;
  updated_at: string;
}

export interface NodeCreateInput {
  name: string;
  role: NodeRole;
  agent_addr: string;
  public_ipv4?: string;
  public_ipv6?: string;
  reality_mode?: RealityMode;
  reality_sni?: string;
  reality_dest?: string;
  cover_tls_port?: number;
  exit_sni_mux?: boolean;
  direct_port?: number;
  transit_port?: number;
  relay_slot_ports?: Record<string, number>;
  reality_private_key?: string;
  reality_public_key?: string;
  reality_short_id?: string;
  host_label_base?: string;
  client_transport?: ClientTransport;
  target_exit_node_id?: number | null;
  enabled?: boolean;
}

export type NodePatchInput = Partial<NodeCreateInput>;

export interface NodeSyncResponse {
  ok: boolean;
  node_id: number;
  config_hash: string;
}

export interface NodeRestartResponse {
  ok: boolean;
  node_id: number;
  xray_version: string;
}

export interface UserDTO {
  id: number;
  username: string;
  vless_uuid: string;
  sub_token: string;
  sub_url: string;
  status: UserStatus;
  traffic_limit_bytes: number;
  traffic_used_bytes: number;
  traffic_reset_strategy: TrafficResetStrategy;
  last_reset_at: string | null;
  expire_at: string | null;
  assigned_slot: number;
  allow_direct: boolean;
  note: string;
  created_at: string;
  updated_at: string;
}

export interface UserCreateInput {
  username: string;
  status?: UserStatus;
  traffic_limit_bytes?: number;
  traffic_reset_strategy?: TrafficResetStrategy;
  expire_at?: string | null;
  assigned_slot?: number;
  allow_direct?: boolean;
  note?: string;
}

export interface UserPatchInput {
  username?: string;
  status?: UserStatus;
  traffic_limit_bytes?: number;
  reset_traffic?: boolean;
  traffic_reset_strategy?: TrafficResetStrategy;
  expire_at?: string | null;
  assigned_slot?: number;
  allow_direct?: boolean;
  note?: string;
}

export interface UserSubscriptionDTO {
  sub_url: string;
  formats: {
    vless: string;
    singbox: string;
    clash: string;
    html: string;
  };
  qr_svg: string;
}

export interface NodeSummaryMetric {
  node_id: number;
  name: string;
  role: NodeRole;
  enabled: boolean;
  xray_up: boolean;
  active_users: number;
  cpu_pct: number;
  mem_used_bytes: number;
  mem_total_bytes: number;
  net_rx_bps: number;
  net_tx_bps: number;
  disk_used_pct: number;
  load1: number;
  last_seen_at: string | null;
  last_xray_version: string;
  last_error: string;
}

export interface MetricsSummaryDTO {
  nodes: NodeSummaryMetric[];
  active_alerts_count: number;
  total_users: number;
  active_users: number;
}

export interface TimeseriesPointDTO {
  ts: number;
  cpu_pct: number;
  mem_used_bytes: number;
  mem_total_bytes: number;
  net_rx_bps: number;
  net_tx_bps: number;
  disk_used_pct: number;
  load1: number;
  xray_up_ratio: number;
  active_users: number;
}

export interface MetricsTimeseriesDTO {
  node_id: number;
  range: TimeseriesRange;
  points: TimeseriesPointDTO[];
}

export interface AlertRuleDTO {
  id: number;
  name: string;
  metric: AlertMetric;
  operator: AlertOperator;
  threshold: number;
  duration_sec: number;
  severity: AlertSeverity;
  enabled: boolean;
  muted_until: string | null;
}

export interface AlertRuleInput {
  name: string;
  metric: AlertMetric;
  operator: AlertOperator;
  threshold: number;
  duration_sec?: number;
  severity?: AlertSeverity;
  enabled?: boolean;
  muted_until?: string | null;
}

export interface AlertEventDTO {
  id: number;
  rule_id: number;
  rule_name: string;
  node_id: number | null;
  node_name: string;
  state: AlertEventState;
  severity: AlertSeverity;
  value: number;
  message: string;
  fired_at: string;
  resolved_at: string | null;
}

export interface UpstreamSummaryDTO {
  protocol?: string;
  host?: string;
  port?: number;
  transport?: string;
  security?: string;
  sni?: string;
  [key: string]: unknown;
}

export interface UpstreamDTO {
  id: number;
  slot: number;
  name: string;
  protocol: UpstreamProtocol;
  summary: UpstreamSummaryDTO | null;
  last_probe_ok: boolean | null;
  last_probe_rtt_ms: number;
  last_probe_egress_ip: string;
  last_probe_at: string | null;
  last_probe_error: string;
  created_at: string;
}

export interface UpstreamHistoryDTO {
  id: number;
  slot: number;
  upstream_id: number | null;
  mode: SlotMode;
  applied_by: string;
  applied_at: string;
}

export interface SlotDTO {
  slot: number;
  mode: SlotMode;
  active_upstream_id: number | null;
  transit_uuid: string;
  label: string;
  updated_at: string;
  upstreams: UpstreamDTO[];
  history: UpstreamHistoryDTO[];
}

export interface UpstreamCreateInput {
  name?: string;
  raw_config: string;
}

export interface SlotApplyInput {
  mode?: SlotMode;
  upstream_id?: number | null;
  run_probe?: boolean;
  probe_url?: string;
  label?: string | null;
}

export interface ProbeResultDTO {
  ok: boolean;
  rtt_ms: number;
  egress_ip?: string;
  error?: string;
  probed_at?: string;
}

export interface IPCheckDTO {
  id: number;
  node_id: number;
  node_name: string;
  ip: string;
  family: IPFamily;
  port: number;
  ok: boolean;
  rtt_ms: number;
  detail: string;
  checked_at: string;
}

export interface ProviderDTO {
  id: number;
  name: string;
  kind: ProviderKind;
  configured_keys: string[];
  created_at: string;
  updated_at: string;
}

export interface ProviderCreateInput {
  name: string;
  kind: ProviderKind;
  config?: Record<string, string>;
}

export interface IPRotationDTO {
  id: number;
  node_id: number;
  node_name: string;
  provider_id: number | null;
  state: IPRotationState;
  old_ipv4: string;
  new_ipv4: string;
  old_ipv6: string;
  new_ipv6: string;
  plan: Record<string, unknown> | null;
  rollback: Record<string, unknown> | null;
  error: string;
  created_at: string;
  updated_at: string;
}

export interface IPRotationPlanInput {
  node_id: number;
  provider_id?: number | null;
  dns_provider_id?: number | null;
  new_ipv4?: string;
  new_ipv6?: string;
  allocate_ipv4?: boolean;
  allocate_ipv6?: boolean;
  domain?: string;
}

export interface AuditLogDTO {
  id: number;
  actor: string;
  action: string;
  target_kind: string;
  target_id: string;
  meta: Record<string, unknown> | null;
  created_at: string;
}

export interface AuditFilterParams {
  actor?: string;
  action?: string;
  target_kind?: string;
  target_id?: string;
  limit?: number;
  offset?: number;
}
