import {
  MAX_JSON_BODY_BYTES,
  MAX_TEMPLATE_BYTES,
  apiClient,
  assertByteBudget,
  triStatePatch,
} from './client';
import type {
  AdminDTO,
  AdminListResponse,
  AlertEventListResponse,
  AlertMuteDTO,
  AlertMuteListResponse,
  AlertRuleDTO,
  AlertRuleListResponse,
  AuditListResponse,
  ChainDTO,
  ChainListResponse,
  ChainProbeResultDTO,
  ChangePasswordRequest,
  ChangePasswordResponse,
  CoreSettingsDTO,
  CoreSpecListResponse,
  CreateAdminRequest,
  CreateAlertMuteRequest,
  CreateAlertRuleRequest,
  CreateChainRequest,
  CreateGatewayRequest,
  CreateNodeRequest,
  CreateProviderRequest,
  CreateSubscriptionRequest,
  CreateUserRequest,
  GatewayDTO,
  GatewayListResponse,
  GeneralSettingsDTO,
  HealthResponse,
  IPCheckListResponse,
  IPRotationDTO,
  IPRotationListResponse,
  LoginRequest,
  LoginResponse,
  MeResponse,
  MetricsSummaryResponse,
  MetricsTimeseriesResponse,
  NodeConfigPreviewDTO,
  NodeConfigPreviewRequest,
  NodeConfigResetRequest,
  NodeConfigSnapshotDTO,
  NodeConfigUpdateRequest,
  NodeConfigUpdateResponse,
  NodeConfigValidateRequest,
  NodeConfigValidationDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  NodeListResponse,
  NodeRebootResponse,
  NodeRestartResponse,
  NodeRotateIPRequest,
  NodeRotateIPResponse,
  NodeSyncResponse,
  NotifyTestResponse,
  OKResponse,
  PatchAlertRuleRequest,
  PatchChainRequest,
  PatchGatewayRequest,
  PatchNodeRequest,
  PatchSubscriptionRequest,
  PatchUserRequest,
  PlanRotationRequest,
  ProbeChainRequest,
  ProbeGatewayRequest,
  ProbeResultDTO,
  ProviderCatalogResponse,
  ProviderCategory,
  ProviderDTO,
  ProviderListResponse,
  RealityKeypairDTO,
  ResetAdminPasswordRequest,
  RevokeOtherSessionsResponse,
  RunIPChecksRequest,
  SecurityWebhookStatusDTO,
  SessionListResponse,
  SubscriptionDTO,
  SubscriptionListResponse,
  SubscriptionPagePreviewResponse,
  SubscriptionPageSettingsDTO,
  SubscriptionPreviewDTO,
  TOTPDisableRequest,
  TOTPDisableResponse,
  TOTPEnableRequest,
  TOTPEnableResponse,
  TOTPSetupResponse,
  TOTPVerifyRequest,
  TelegramSettingsDTO,
  TimeseriesRange,
  UpdateCoreSettingsRequest,
  UpdateGeneralSettingsRequest,
  UpdateSubscriptionPageSettingsRequest,
  UpdateTelegramSettingsRequest,
  UserDTO,
  UserDetailDTO,
  UserListResponse,
} from './types';

function toQueryString(params: Record<string, string | number | boolean | undefined>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') {
      search.set(key, String(value));
    }
  }
  const encoded = search.toString();
  return encoded ? `?${encoded}` : '';
}

export const queryKeys = {
  health: () => ['health'] as const,
  auth: {
    me: () => ['auth', 'me'] as const,
    sessions: () => ['auth', 'sessions'] as const,
  },
  cores: () => ['cores'] as const,
  nodes: {
    all: () => ['nodes'] as const,
    list: (enabled?: boolean) => ['nodes', 'list', { enabled }] as const,
    detail: (id: number) => ['nodes', 'detail', id] as const,
    hostinfo: (id: number) => ['nodes', 'hostinfo', id] as const,
    config: (id: number, revealSecrets: boolean) => ['nodes', 'config', id, { revealSecrets }] as const,
  },
  gateways: {
    all: () => ['gateways'] as const,
    detail: (id: number) => ['gateways', id] as const,
  },
  chains: {
    all: () => ['chains'] as const,
    detail: (id: number) => ['chains', id] as const,
  },
  users: {
    all: (params?: { status?: string; search?: string }) => ['users', params ?? {}] as const,
    detail: (id: number) => ['users', id] as const,
  },
  subscriptions: {
    list: (params?: { user_id?: number; status?: string }) => ['subscriptions', params ?? {}] as const,
    detail: (id: number) => ['subscriptions', id] as const,
    links: (id: number) => ['subscriptions', id, 'links'] as const,
  },
  metrics: {
    summary: () => ['metrics', 'summary'] as const,
    timeseries: (nodeId: number, range: TimeseriesRange) => ['metrics', 'timeseries', nodeId, range] as const,
  },
  alerts: {
    rules: () => ['alerts', 'rules'] as const,
    events: (params?: { state?: string; source?: string; limit?: number }) =>
      ['alerts', 'events', params ?? {}] as const,
    mutes: () => ['alerts', 'mutes'] as const,
    webhookStatus: () => ['alerts', 'webhook-status'] as const,
  },
  providers: {
    catalog: (category?: ProviderCategory) => ['providers', 'catalog', category ?? 'all'] as const,
    list: (category?: ProviderCategory) => ['providers', 'list', category ?? 'all'] as const,
  },
  ip: {
    checks: (params?: { node_id?: number; limit?: number }) => ['ip', 'checks', params ?? {}] as const,
    rotations: (params?: { node_id?: number; limit?: number }) => ['ip', 'rotations', params ?? {}] as const,
  },
  audit: (params?: {
    actor?: string;
    action?: string;
    target_kind?: string;
    target_id?: string;
    limit?: number;
    offset?: number;
  }) => ['audit', params ?? {}] as const,
  admins: () => ['admins'] as const,
  settings: {
    core: () => ['settings', 'core'] as const,
    general: () => ['settings', 'general'] as const,
    telegram: () => ['settings', 'telegram'] as const,
    subscriptionPage: () => ['settings', 'subscription-page'] as const,
  },
};

export const authApi = {
  health: () => apiClient.get<HealthResponse>('/api/v1/health'),
  me: () => apiClient.get<MeResponse>('/api/v1/auth/me'),
  login: (body: LoginRequest) => apiClient.post<LoginResponse>('/api/v1/auth/login', body),
  verifyTotp: (body: TOTPVerifyRequest) => apiClient.post<LoginResponse>('/api/v1/auth/totp', body),
  logout: () => apiClient.post<OKResponse>('/api/v1/auth/logout'),
  setupTotp: () => apiClient.post<TOTPSetupResponse>('/api/v1/auth/totp/setup'),
  enableTotp: (body: TOTPEnableRequest) =>
    apiClient.post<TOTPEnableResponse>('/api/v1/auth/totp/enable', body),
  disableTotp: (body: TOTPDisableRequest) =>
    apiClient.post<TOTPDisableResponse>('/api/v1/auth/totp/disable', body),
  changePassword: (body: ChangePasswordRequest) =>
    apiClient.post<ChangePasswordResponse>('/api/v1/auth/change-password', body),
  listSessions: () => apiClient.get<SessionListResponse>('/api/v1/auth/sessions'),
  revokeSession: (id: string) =>
    apiClient.delete<OKResponse>(`/api/v1/auth/sessions/${encodeURIComponent(id)}`),
  revokeOtherSessions: () =>
    apiClient.post<RevokeOtherSessionsResponse>('/api/v1/auth/sessions/revoke-others'),
};

export const nodesApi = {
  listCores: () => apiClient.get<CoreSpecListResponse>('/api/v1/cores'),
  realityKeygen: () => apiClient.post<RealityKeypairDTO>('/api/v1/nodes/reality-keygen'),
  list: (enabled?: boolean) => apiClient.get<NodeListResponse>(`/api/v1/nodes${toQueryString({ enabled })}`),
  create: (body: CreateNodeRequest) => apiClient.post<NodeDTO>('/api/v1/nodes', body),
  patch: (id: number, patch: PatchNodeRequest) =>
    apiClient.patch<NodeDTO>(`/api/v1/nodes/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/nodes/${id}`),
  detail: (id: number) => apiClient.get<NodeDetailDTO>(`/api/v1/nodes/${id}/detail`),
  hostinfo: (id: number) => apiClient.get<NodeHostInfoDTO>(`/api/v1/nodes/${id}/hostinfo`),
  sync: (id: number) => apiClient.post<NodeSyncResponse>(`/api/v1/nodes/${id}/sync`),
  restart: (id: number) => apiClient.post<NodeRestartResponse>(`/api/v1/nodes/${id}/restart`),
  reboot: (id: number) => apiClient.post<NodeRebootResponse>(`/api/v1/nodes/${id}/reboot`),
  rotateIp: (id: number, body: NodeRotateIPRequest) =>
    apiClient.post<NodeRotateIPResponse>(`/api/v1/nodes/${id}/rotate-ip`, body),
  getConfig: (id: number, revealSecrets = false) =>
    apiClient.get<NodeConfigSnapshotDTO>(
      `/api/v1/nodes/${id}/config${toQueryString({ reveal_secrets: revealSecrets ? true : undefined })}`,
    ),
  previewConfig: (id: number, body: NodeConfigPreviewRequest) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return apiClient.post<NodeConfigPreviewDTO>(`/api/v1/nodes/${id}/config/preview`, body);
  },
  validateConfig: (id: number, body: NodeConfigValidateRequest, dryRunAgent = false) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return apiClient.post<NodeConfigValidationDTO>(
      `/api/v1/nodes/${id}/config/validate${toQueryString({ dry_run_agent: dryRunAgent ? true : undefined })}`,
      body,
    );
  },
  updateConfig: (id: number, body: NodeConfigUpdateRequest) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return apiClient.put<NodeConfigUpdateResponse>(`/api/v1/nodes/${id}/config`, body);
  },
  resetConfig: (id: number, body?: NodeConfigResetRequest) =>
    apiClient.post<NodeConfigUpdateResponse>(`/api/v1/nodes/${id}/config/reset`, body),
};

export const gatewaysApi = {
  list: () => apiClient.get<GatewayListResponse>('/api/v1/gateways'),
  get: (id: number) => apiClient.get<GatewayDTO>(`/api/v1/gateways/${id}`),
  create: (body: CreateGatewayRequest) => apiClient.post<GatewayDTO>('/api/v1/gateways', body),
  patch: (id: number, patch: PatchGatewayRequest) =>
    apiClient.patch<GatewayDTO>(`/api/v1/gateways/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/gateways/${id}`),
  probe: (id: number, body?: ProbeGatewayRequest) =>
    apiClient.post<ProbeResultDTO>(`/api/v1/gateways/${id}/probe`, body ?? {}),
};

export const chainsApi = {
  list: () => apiClient.get<ChainListResponse>('/api/v1/chains'),
  get: (id: number) => apiClient.get<ChainDTO>(`/api/v1/chains/${id}`),
  create: (body: CreateChainRequest) => apiClient.post<ChainDTO>('/api/v1/chains', body),
  patch: (id: number, patch: PatchChainRequest) =>
    apiClient.patch<ChainDTO>(`/api/v1/chains/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/chains/${id}`),
  probe: (id: number, body?: ProbeChainRequest) =>
    apiClient.post<ChainProbeResultDTO>(`/api/v1/chains/${id}/probe`, body ?? {}),
};

export const usersApi = {
  list: (params?: { status?: string; search?: string }) =>
    apiClient.get<UserListResponse>(`/api/v1/users${toQueryString(params ?? {})}`),
  get: (id: number) => apiClient.get<UserDetailDTO>(`/api/v1/users/${id}`),
  create: (body: CreateUserRequest) => apiClient.post<UserDTO>('/api/v1/users', body),
  patch: (id: number, patch: PatchUserRequest) =>
    apiClient.patch<UserDTO>(`/api/v1/users/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/users/${id}`),
};

export const subscriptionsApi = {
  list: (params?: { user_id?: number; status?: string }) =>
    apiClient.get<SubscriptionListResponse>(`/api/v1/subscriptions${toQueryString(params ?? {})}`),
  get: (id: number) => apiClient.get<SubscriptionDTO>(`/api/v1/subscriptions/${id}`),
  create: (body: CreateSubscriptionRequest) => apiClient.post<SubscriptionDTO>('/api/v1/subscriptions', body),
  patch: (id: number, patch: PatchSubscriptionRequest) =>
    apiClient.patch<SubscriptionDTO>(`/api/v1/subscriptions/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/subscriptions/${id}`),
  rotateToken: (id: number) => apiClient.post<SubscriptionDTO>(`/api/v1/subscriptions/${id}/rotate-token`),
  links: (id: number) => apiClient.get<SubscriptionPreviewDTO>(`/api/v1/subscriptions/${id}/subscription`),
};

export const metricsApi = {
  summary: () => apiClient.get<MetricsSummaryResponse>('/api/v1/metrics/summary'),
  timeseries: (nodeId: number, range: TimeseriesRange = '24h') =>
    apiClient.get<MetricsTimeseriesResponse>(
      `/api/v1/metrics/timeseries${toQueryString({ node_id: nodeId, range })}`,
    ),
};

export const alertsApi = {
  listRules: () => apiClient.get<AlertRuleListResponse>('/api/v1/alerts/rules'),
  createRule: (body: CreateAlertRuleRequest) => apiClient.post<AlertRuleDTO>('/api/v1/alerts/rules', body),
  patchRule: (id: number, patch: PatchAlertRuleRequest) =>
    apiClient.patch<AlertRuleDTO>(`/api/v1/alerts/rules/${id}`, triStatePatch(patch)),
  removeRule: (id: number) => apiClient.delete<OKResponse>(`/api/v1/alerts/rules/${id}`),
  listEvents: (params?: { state?: string; source?: string; limit?: number }) =>
    apiClient.get<AlertEventListResponse>(`/api/v1/alerts/events${toQueryString(params ?? {})}`),
  listMutes: () => apiClient.get<AlertMuteListResponse>('/api/v1/alerts/mutes'),
  createMute: (body: CreateAlertMuteRequest) => apiClient.post<AlertMuteDTO>('/api/v1/alerts/mutes', body),
  removeMute: (id: number) => apiClient.delete<OKResponse>(`/api/v1/alerts/mutes/${id}`),
  webhookStatus: () => apiClient.get<SecurityWebhookStatusDTO>('/api/v1/alerts/webhook/security/status'),
};

export const providersApi = {
  catalog: (category?: ProviderCategory) =>
    apiClient.get<ProviderCatalogResponse>(`/api/v1/providers/catalog${toQueryString({ category })}`),
  list: (category?: ProviderCategory) =>
    apiClient.get<ProviderListResponse>(`/api/v1/providers${toQueryString({ category })}`),
  create: (body: CreateProviderRequest) => apiClient.post<ProviderDTO>('/api/v1/providers', body),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/providers/${id}`),
};

export const ipApi = {
  listChecks: (params?: { node_id?: number; limit?: number }) =>
    apiClient.get<IPCheckListResponse>(`/api/v1/ip/checks${toQueryString(params ?? {})}`),
  runChecks: (body?: RunIPChecksRequest) =>
    apiClient.post<IPCheckListResponse>('/api/v1/ip/checks/run', body ?? {}),
  listRotations: (params?: { node_id?: number; limit?: number }) =>
    apiClient.get<IPRotationListResponse>(`/api/v1/ip/rotations${toQueryString(params ?? {})}`),
  planRotation: (body: PlanRotationRequest) =>
    apiClient.post<IPRotationDTO>('/api/v1/ip/rotations/plan', body),
  gateRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/gate`),
  cutoverRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/cutover`),
  verifyRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/verify`),
  rollbackRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/rollback`),
};

export const auditApi = {
  list: (params?: {
    actor?: string;
    action?: string;
    target_kind?: string;
    target_id?: string;
    limit?: number;
    offset?: number;
  }) => apiClient.get<AuditListResponse>(`/api/v1/audit${toQueryString(params ?? {})}`),
};

export const adminsApi = {
  list: () => apiClient.get<AdminListResponse>('/api/v1/admins'),
  create: (body: CreateAdminRequest) => apiClient.post<AdminDTO>('/api/v1/admins', body),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/admins/${id}`),
  resetPassword: (id: number, body: ResetAdminPasswordRequest) =>
    apiClient.post<OKResponse>(`/api/v1/admins/${id}/reset-password`, body),
};

export const settingsApi = {
  getCore: () => apiClient.get<CoreSettingsDTO>('/api/v1/settings'),
  updateCore: (body: UpdateCoreSettingsRequest) => {
    if (body.xray_json_template) {
      assertByteBudget(body.xray_json_template, MAX_TEMPLATE_BYTES, 'Xray JSON template');
    }
    if (body.singbox_template) {
      assertByteBudget(body.singbox_template, MAX_TEMPLATE_BYTES, 'sing-box template');
    }
    if (body.clash_template) {
      assertByteBudget(body.clash_template, MAX_TEMPLATE_BYTES, 'Clash template');
    }
    return apiClient.put<CoreSettingsDTO>('/api/v1/settings', body);
  },
  getGeneral: () => apiClient.get<GeneralSettingsDTO>('/api/v1/settings/general'),
  updateGeneral: (body: UpdateGeneralSettingsRequest) =>
    apiClient.put<GeneralSettingsDTO>('/api/v1/settings/general', body),
  getTelegram: () => apiClient.get<TelegramSettingsDTO>('/api/v1/settings/telegram'),
  updateTelegram: (body: UpdateTelegramSettingsRequest) =>
    apiClient.put<TelegramSettingsDTO>('/api/v1/settings/telegram', body),
  testNotify: () => apiClient.post<NotifyTestResponse>('/api/v1/notify/test'),
  getSubPage: () => apiClient.get<SubscriptionPageSettingsDTO>('/api/v1/settings/subscription-page'),
  updateSubPage: (body: UpdateSubscriptionPageSettingsRequest) => {
    if (body.custom_template_html) {
      assertByteBudget(body.custom_template_html, MAX_TEMPLATE_BYTES, 'Custom HTML template');
    }
    return apiClient.put<SubscriptionPageSettingsDTO>('/api/v1/settings/subscription-page', body);
  },
  previewSubPage: (body: UpdateSubscriptionPageSettingsRequest) => {
    if (body.custom_template_html) {
      assertByteBudget(body.custom_template_html, MAX_TEMPLATE_BYTES, 'Custom HTML template');
    }
    return apiClient.post<SubscriptionPagePreviewResponse>(
      '/api/v1/settings/subscription-page/preview',
      body,
    );
  },
  resetSubPage: () => apiClient.post<SubscriptionPageSettingsDTO>('/api/v1/settings/subscription-page/reset'),
};

export const systemApi = {
  backup: () =>
    apiClient.downloadBlob('/api/v1/system/backup', {
      method: 'POST',
      defaultFilename: 'waygate-backup.db',
    }),
};
