export type TimeseriesRange = "1h" | "6h" | "24h" | "7d";
export type TransitFamily = "ipv4" | "ipv6" | "wg0";
export type ChainHopKind = "node" | "gateway";
export type ChainHopTransitFamily = "ipv4" | "ipv6" | "wg0" | "auto";
export type ChainEgressMode = "direct" | "gateway" | "blackhole";
export type RealityMode = "self_steal" | "external";
export type ClientTransport = "xhttp" | "vision" | "ws" | "grpc" | "httpupgrade";
export type NodeConfigMode = "managed" | "template" | "raw";
export type TransitTransport = "xhttp" | "vision";
export type UserStatus = "active" | "disabled";
export type SubscriptionStatus = "active" | "disabled" | "expired" | "limited";
export type TrafficResetStrategy = "none" | "day" | "week" | "month";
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
export type AlertEventSource = "rule" | "webhook";
export type AlertMuteMode = "duration" | "until_resolved";
export type AlertMutePreset = "15m" | "1h" | "8h" | "24h" | "until_resolved" | "custom";
export type ProviderKind = string;
export type BuiltinProviderKind = "manual" | "hetzner" | "cloudflare" | "sprintbox";
export type ProviderCategory = "vm" | "dns";
export type ProviderSource = "builtin" | "plugin";
export type ProviderFieldType = "text" | "password" | "select";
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
export type SubPageAppId =
  "happ" | "v2rayng" | "hiddify" | "streisand" | "shadowrocket" | "clash";
export type SSEEventName = "metric_tick" | "node_status" | "alert_transition";
export type SSEStreamStatus = "live" | "paused" | "reconnecting";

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
  agent_addr: string;
  core_type?: string;
  core_config?: Record<string, unknown>;
  config_mode?: NodeConfigMode;
  public_ipv4: string;
  public_ipv6: string;
  public_domain: string;
  publish_ipv6: boolean;
  wg_ip: string;
  reality_mode: RealityMode;
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: number;
  exit_sni_mux: boolean;
  behind_sni_mux: boolean;
  direct_port: number;
  transit_port: number;
  reality_public_key: string;
  reality_short_id: string;
  host_label_base: string;
  client_transport: ClientTransport;
  transit_transport: TransitTransport;
  ip_provider_id: number | null;
  ip_provider_meta: Record<string, string>;
  dns_provider_id: number | null;
  dns_provider_meta: Record<string, string>;
  enabled: boolean;
  last_seen_at: string | null;
  last_xray_version: string;
  last_core_version?: string;
  last_config_hash: string;
  last_error: string;
  created_at: string;
  updated_at: string;
}

export interface NodeCreateInput {
  name: string;
  agent_addr: string;
  core_type?: string;
  core_config?: Record<string, unknown> | null;
  config_mode?: NodeConfigMode;
  public_ipv4?: string;
  public_ipv6?: string;
  public_domain?: string;
  publish_ipv6?: boolean;
  wg_ip?: string;
  reality_mode?: RealityMode;
  reality_sni?: string;
  reality_dest?: string;
  cover_tls_port?: number;
  exit_sni_mux?: boolean;
  behind_sni_mux?: boolean;
  direct_port?: number;
  transit_port?: number;
  reality_private_key?: string;
  reality_public_key?: string;
  reality_short_id?: string;
  host_label_base?: string;
  client_transport?: ClientTransport;
  transit_transport?: TransitTransport;
  ip_provider_id?: number | null;
  ip_provider_meta?: Record<string, string>;
  dns_provider_id?: number | null;
  dns_provider_meta?: Record<string, string>;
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

export interface HostCPUInfoDTO {
  model: string;
  cores: number;
}

export interface HostMemoryInfoDTO {
  ram_total_bytes: number;
  ram_used_bytes: number;
  ram_avail_bytes: number;
  swap_total_bytes: number;
  swap_avail_bytes: number;
  swap_used_bytes: number;
}

export interface HostDiskInfoDTO {
  mountpoint: string;
  device: string;
  fs_type: string;
  total_bytes: number;
  used_bytes: number;
  avail_bytes: number;
  used_pct: number;
}

export interface HostInterfaceInfoDTO {
  name: string;
  ipv4: string[];
  ipv6: string[];
  mtu: number;
  state: string;
  mac?: string;
}

export interface HostConnectionsInfoDTO {
  tcp: number;
  udp: number;
  tcp_time_wait?: number;
  total: number;
}

export interface NodeHostInfoDTO {
  node_id: number;
  timestamp: number;
  hostname: string;
  os: string;
  distro: string;
  distro_id?: string;
  kernel: string;
  arch: string;
  uptime_sec: number;
  cpu: HostCPUInfoDTO;
  memory: HostMemoryInfoDTO;
  disks: HostDiskInfoDTO[];
  interfaces: HostInterfaceInfoDTO[];
  tcp_congestion: string;
  connections: HostConnectionsInfoDTO;
}

export interface NodeBoundProviderDTO {
  id: number;
  name: string;
  kind: ProviderKind;
  category: ProviderCategory;
  configured_keys: string[];
  capabilities: ProviderCapabilitiesDTO;
  meta: Record<string, string>;
}

export interface NodeXrayStatusDTO {
  xray_up: boolean;
  last_seen_at: string | null;
  last_xray_version: string;
  last_config_hash: string;
  last_error: string;
  active_users: number;
}

export type NodeMTLSCertStatus = "valid" | "expiring_soon" | "expired" | "unavailable";

export interface NodeMTLSCertDTO {
  status: NodeMTLSCertStatus;
  subject_cn?: string;
  serial?: string;
  not_before?: string;
  not_after?: string;
  days_left?: number;
}

export interface NodeLatestMetricsDTO {
  ts: number;
  cpu_pct: number;
  mem_used_bytes: number;
  mem_total_bytes: number;
  net_rx_bps: number;
  net_tx_bps: number;
  disk_used_pct: number;
  load1: number;
  xray_up: boolean;
  active_users: number;
}

export interface NodeDetailDTO {
  node: NodeDTO;
  ip_provider: NodeBoundProviderDTO | null;
  dns_provider: NodeBoundProviderDTO | null;
  xray_status: NodeXrayStatusDTO;
  mtls_cert: NodeMTLSCertDTO;
  chains: ChainDTO[];
  latest_metrics: NodeLatestMetricsDTO | null;
  latest_ip_checks: IPCheckDTO[];
}

export interface NodeRotateIPInput {
  family?: IPFamily;
}

export interface NodeRotateIPResponse {
  ok: boolean;
  node_id: number;
  family: IPFamily;
  old_ip: string;
  new_ip: string;
  steps_completed: string[];
  dns_updated: boolean;
  dns_domain?: string;
  dns_error?: string;
  reconciled: boolean;
  reconcile_error?: string;
  node: NodeDTO;
}

export interface NodeRebootResponse {
  ok: boolean;
  node_id: number;
  server_id: string;
  action_id?: string;
  status?: string;
  rebooted: boolean;
}

export interface UserDTO {
  id: number;
  username: string;
  display_name: string;
  telegram_id: string;
  status: UserStatus;
  note: string;
  subscriptions_count: number;
  active_subscriptions_count: number;
  total_traffic_used_bytes: number;
  total_traffic_limit_bytes: number;
  connected_ip?: string | null;
  created_at: string;
  updated_at: string;
}

export interface SubscriptionChainDTO {
  chain_id: number;
  chain_name: string;
  chain_label: string;
  client_uuid: string;
}

export interface SubscriptionDTO {
  id: number;
  user_id: number;
  username: string;
  user_display_name: string;
  user_status: UserStatus;
  name: string;
  xray_email: string;
  vless_uuid: string;
  sub_token: string;
  sub_url: string;
  status: SubscriptionStatus;
  traffic_limit_bytes: number;
  traffic_used_bytes: number;
  traffic_reset_strategy: TrafficResetStrategy;
  last_reset_at: string | null;
  expire_at: string | null;
  chain_ids: number[];
  chains: SubscriptionChainDTO[];
  connected_ip?: string | null;
  note: string;
  created_at: string;
  updated_at: string;
}

export interface UserDetailDTO extends UserDTO {
  subscriptions: SubscriptionDTO[];
}

export interface InitialSubscriptionInput {
  name?: string;
  status?: SubscriptionStatus;
  traffic_limit_bytes?: number;
  traffic_reset_strategy?: TrafficResetStrategy;
  expire_at?: string | null;
  chain_ids?: number[];
  note?: string;
}

export interface UserCreateInput {
  username: string;
  display_name?: string;
  telegram_id?: string;
  status?: UserStatus;
  note?: string;
  initial_subscription?: InitialSubscriptionInput;
}

export interface UserPatchInput {
  username?: string;
  display_name?: string;
  telegram_id?: string;
  status?: UserStatus;
  note?: string;
}

export interface SubscriptionCreateInput {
  user_id: number;
  name?: string;
  status?: SubscriptionStatus;
  traffic_limit_bytes?: number;
  traffic_reset_strategy?: TrafficResetStrategy;
  expire_at?: string | null;
  chain_ids?: number[];
  note?: string;
}

export interface SubscriptionPatchInput {
  name?: string;
  status?: SubscriptionStatus;
  traffic_limit_bytes?: number;
  traffic_reset_strategy?: TrafficResetStrategy;
  expire_at?: string | null;
  chain_ids?: number[];
  note?: string;
  reset_traffic?: boolean;
}

export interface UserSubscriptionDTO {
  sub_url: string;
  formats: {
    vless: string;
    singbox: string;
    clash: string;
    html: string;
    json: string;
  };
  qr_svg: string;
}

export interface AdminAccountDTO {
  id: number;
  username: string;
  totp_enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface AdminCreateInput {
  username: string;
  password: string;
}

export interface AdminResetPasswordInput {
  new_password: string;
  current_password: string;
  totp_code?: string;
}

export interface GeneralSettingsDTO {
  profile_title: string;
  profile_update_hours: number;
  sub_base_url: string;
  sub_base_url_placeholder: boolean;
  sub_prefix: string;
}

export interface GeneralSettingsInput {
  profile_title: string;
  profile_update_hours: number;
  sub_base_url: string;
  sub_prefix: string;
}

export interface TelegramSettingsDTO {
  enabled: boolean;
  bot_token_configured: boolean;
  allowed_chat_ids: number[];
  api_base_url: string;
}

export interface TelegramSettingsInput {
  enabled: boolean;
  bot_token?: string;
  clear_token?: boolean;
  allowed_chat_ids: number[];
  api_base_url: string;
}

export interface SubscriptionPageSettingsDTO {
  title: string;
  subtitle: string;
  support_url: string;
  announcement: string;
  default_lang: "en" | "ru";
  default_theme: "system" | "dark" | "light";
  enabled_apps: SubPageAppId[];
  custom_template_enabled: boolean;
  custom_template_html: string;
  using_template_file: boolean;
}

export interface SubscriptionPageSettingsInput {
  title?: string;
  subtitle?: string;
  support_url?: string;
  announcement?: string;
  default_lang?: "" | "en" | "ru";
  default_theme?: "" | "system" | "dark" | "light";
  enabled_apps?: SubPageAppId[];
  custom_template_enabled?: boolean;
  custom_template_html?: string;
}

export interface SubscriptionPagePreviewDTO {
  html: string;
  csp: string;
}

export interface NodeSummaryMetric {
  node_id: number;
  name: string;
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
  total_subscriptions: number;
  active_subscriptions: number;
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
  is_builtin: boolean;
  builtin_key: string | null;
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
  rule_id: number | null;
  rule_name: string;
  node_id: number | null;
  node_name: string;
  source: AlertEventSource;
  state: AlertEventState;
  severity: AlertSeverity;
  value: number;
  message: string;
  meta: Record<string, string>;
  fired_at: string;
  resolved_at: string | null;
}

export interface SSEMetricTickEvent {
  ts: number;
  active_alerts_count: number;
  nodes: NodeSummaryMetric[];
}

export interface SSENodeStatusEvent {
  ts: number;
  action: string;
  node_id: number;
  name: string;
  enabled: boolean;
  xray_up: boolean;
  last_seen_at: string | null;
  last_xray_version: string;
  last_error: string;
}

export interface SSEAlertTransitionEvent {
  ts: number;
  active_alerts_count: number;
  event: AlertEventDTO;
}

export interface AlertMuteDTO {
  id: number;
  rule_id: number | null;
  rule_name: string;
  node_id: number | null;
  node_name: string;
  mode: AlertMuteMode;
  muted_until: string | null;
  reason: string;
  created_by: string;
  created_at: string;
}

export interface CreateAlertMuteRequest {
  rule_id?: number | null;
  node_id?: number | null;
  preset: AlertMutePreset;
  duration_sec?: number | null;
  until?: string | null;
  reason?: string;
}

export interface SecurityWebhookEventRequest {
  event_type: string;
  host?: string;
  node?: string;
  username?: string;
  remote_ip?: string;
  severity?: AlertSeverity;
  message?: string;
  meta?: Record<string, string>;
}

export interface SecurityWebhookEventResponse {
  ok: boolean;
  event_id: number;
  muted: boolean;
}

export interface SecurityWebhookStatusDTO {
  enabled: boolean;
  endpoint_path: string;
  auth_header: string;
  rate_limit_per_min: number;
  max_body_bytes: number;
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
  category: ProviderCategory;
  configured_keys: string[];
  created_at: string;
  updated_at: string;
}

export interface ProviderCreateInput {
  name: string;
  kind: ProviderKind;
  config?: Record<string, string>;
}

export interface ProviderFieldDTO {
  key: string;
  label: string;
  type: ProviderFieldType;
  secret: boolean;
  required: boolean;
  placeholder?: string;
  options?: string[];
}

export interface ProviderCapabilitiesDTO {
  can_allocate_ip: boolean;
  can_manage_dns: boolean;
  requires_manual_ip: boolean;
  can_rotate_ip: boolean;
  can_reboot_server: boolean;
  rotation_flow?: string[];
}

export interface ProviderDescriptorDTO {
  kind: string;
  category: ProviderCategory;
  display_name: string;
  description: string;
  source: ProviderSource;
  capabilities: ProviderCapabilitiesDTO;
  fields: ProviderFieldDTO[];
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

export interface GatewayDTO {
  id: number;
  name: string;
  protocol: UpstreamProtocol;
  summary: UpstreamSummaryDTO | null;
  last_probe_ok: boolean | null;
  last_probe_rtt_ms: number;
  last_probe_egress_ip: string;
  last_probe_at: string | null;
  last_probe_error: string;
  created_at: string;
  updated_at: string;
}

export interface GatewayCreateInput {
  name?: string;
  raw_config: string;
}

export interface GatewayPatchInput {
  name?: string;
  raw_config?: string;
}

export interface GatewayProbeInput {
  node_id?: number;
  probe_url?: string;
}

export interface ChainHopDTO {
  id: number;
  hop_order: number;
  kind: ChainHopKind;
  node_id: number | null;
  node_name: string;
  gateway_id: number | null;
  gateway_name: string;
  transit_family: ChainHopTransitFamily;
  transit_uuid: string;
}

export interface ChainHopInput {
  hop_order?: number;
  kind?: ChainHopKind;
  node_id?: number | null;
  gateway_id?: number | null;
  transit_family?: ChainHopTransitFamily;
  transit_uuid?: string;
}

export interface ChainDTO {
  id: number;
  name: string;
  label: string;
  entry_port: number;
  egress_mode: ChainEgressMode;
  gateway_id: number | null;
  enabled: boolean;
  hops: ChainHopDTO[];
  created_at: string;
  updated_at: string;
}

export interface ChainCreateInput {
  name: string;
  label?: string;
  entry_port?: number;
  egress_mode?: ChainEgressMode;
  gateway_id?: number | null;
  enabled?: boolean;
  hops: ChainHopInput[];
}

export interface ChainPatchInput {
  name?: string;
  label?: string;
  entry_port?: number;
  egress_mode?: ChainEgressMode;
  gateway_id?: number | null;
  enabled?: boolean;
  hops?: ChainHopInput[];
}

export interface ChainProbeInput {
  probe_url?: string;
}

export interface ChainHopProbeResultDTO {
  hop_order: number;
  from_kind: ChainHopKind;
  to_kind: ChainHopKind;
  from_node_id: number | null;
  from_gateway_id: number | null;
  from_node_name: string | null;
  from_gateway_name: string | null;
  to_node_id: number | null;
  to_gateway_id: number | null;
  to_node_name: string | null;
  to_gateway_name: string | null;
  via_gateway_id?: number;
  via_gateway_name?: string;
  transit_family: ChainHopTransitFamily;
  target: string;
  ok: boolean;
  rtt_ms: number;
  skipped?: boolean;
  error?: string;
}

export interface ChainProbeResultDTO {
  chain_id: number;
  ok: boolean;
  hops: ChainHopProbeResultDTO[];
  gateway_probe?: ProbeResultDTO;
  error?: string;
}

export interface CoreCapabilities {
  supports_client_termination: boolean;
  supports_l4_passthrough: boolean;
  supports_live_user_sync: boolean;
  supports_traffic_stats: boolean;
  supports_graceful_reload: boolean;
  supports_raw_template: boolean;
}

export interface CoreFieldOptionDTO {
  value: string;
  label: string;
}

export interface CoreFieldMetadataDTO {
  name: string;
  label: string;
  type: "string" | "integer" | "boolean" | "string_array" | "object";
  default?: unknown;
  description?: string;
  options?: CoreFieldOptionDTO[];
}

export interface CoreSpecDTO {
  type: string;
  display_name: string;
  config_format: string;
  template_format: string;
  capabilities: CoreCapabilities;
  default_config: Record<string, unknown>;
  fields: CoreFieldMetadataDTO[];
}

export interface NodeConfigSnapshotDTO {
  node_id: number;
  core_type: string;
  config_mode: NodeConfigMode;
  core_config: Record<string, unknown>;
  config_template: string;
  rendered_config: string;
  deployed_config: string;
  deployed_fetch_error?: string;
  rendered_hash: string;
  deployed_hash: string;
  in_sync: boolean;
  secrets_masked: boolean;
}

export interface NodeConfigPreviewInput {
  core_type?: string;
  core_config?: Record<string, unknown> | null;
  config_mode?: NodeConfigMode;
  config_template?: string;
  reveal_secrets?: boolean;
}

export interface NodeConfigPreviewDTO {
  node_id: number;
  core_type: string;
  config_mode: NodeConfigMode;
  core_config: Record<string, unknown>;
  rendered_config: string;
  rendered_hash: string;
  structural_hash: string;
  config_format: string;
  secrets_masked: boolean;
}

export interface NodeConfigValidateInput {
  core_type?: string;
  core_config?: Record<string, unknown> | null;
  config_mode?: NodeConfigMode;
  config_template?: string;
  dry_run_agent?: boolean;
}

export interface NodeConfigValidationDTO {
  valid: boolean;
  core_type: string;
  config_mode: NodeConfigMode;
  errors?: string[];
  warnings?: string[];
  rendered_hash?: string;
  agent_checked: boolean;
  agent_valid?: boolean | null;
  agent_error?: string;
}

export interface NodeConfigUpdateInput {
  core_type?: string;
  core_config?: Record<string, unknown> | null;
  config_mode?: NodeConfigMode;
  config_template?: string;
  apply?: boolean;
}

export interface NodeConfigResetInput {
  apply?: boolean;
}

export interface NodeConfigUpdateResponse {
  core_type: string;
  config_mode: NodeConfigMode;
  core_config: Record<string, unknown>;
  rendered_hash: string;
  applied: boolean;
  applied_hash?: string;
  apply_error?: string;
  node: NodeDTO;
}

export interface CoreSettingsDTO {
  default_fingerprint: string;
  xhttp_path: string;
  xhttp_mode: string;
  x_padding_bytes: string;
  clash_template: string;
  singbox_template: string;
  xray_json_template: string;
}

export interface CoreSettingsInput {
  default_fingerprint?: string;
  xhttp_path?: string;
  xhttp_mode?: string;
  x_padding_bytes?: string;
  clash_template?: string;
  singbox_template?: string;
  xray_json_template?: string;
}
