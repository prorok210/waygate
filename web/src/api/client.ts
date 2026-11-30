import type {
  AdminAccountDTO,
  AdminCreateInput,
  AdminResetPasswordInput,
  AlertEventDTO,
  AlertEventSource,
  AlertEventState,
  AlertMuteDTO,
  AlertRuleDTO,
  AlertRuleInput,
  AuditFilterParams,
  AuditLogDTO,
  ChainCreateInput,
  ChainDTO,
  ChainPatchInput,
  ChainProbeInput,
  ChainProbeResultDTO,
  ChangePasswordInput,
  ChangePasswordResponse,
  CoreSettingsDTO,
  CoreSettingsInput,
  CoreSpecDTO,
  CreateAlertMuteRequest,
  ErrorEnvelope,
  GatewayCreateInput,
  GatewayDTO,
  GatewayPatchInput,
  GatewayProbeInput,
  GeneralSettingsDTO,
  GeneralSettingsInput,
  HealthResponse,
  IPCheckDTO,
  IPRotationDTO,
  IPRotationPlanInput,
  ListEnvelope,
  LoginResponse,
  MeResponse,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeConfigPreviewDTO,
  NodeConfigPreviewInput,
  NodeConfigResetInput,
  NodeConfigSnapshotDTO,
  NodeConfigUpdateInput,
  NodeConfigUpdateResponse,
  NodeConfigValidateInput,
  NodeConfigValidationDTO,
  NodeCreateInput,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  NodePatchInput,
  NodeRebootResponse,
  NodeRestartResponse,
  NodeRotateIPInput,
  NodeRotateIPResponse,
  NodeSyncResponse,
  NotifyTestResponse,
  OkResponse,
  ProbeResultDTO,
  ProviderCategory,
  ProviderCreateInput,
  ProviderDTO,
  ProviderDescriptorDTO,
  RealityKeypairDTO,
  RevokeOtherSessionsResponse,
  SecurityWebhookStatusDTO,
  SessionInfoDTO,
  SubscriptionCreateInput,
  SubscriptionDTO,
  SubscriptionPagePreviewDTO,
  SubscriptionPageSettingsDTO,
  SubscriptionPageSettingsInput,
  SubscriptionPatchInput,
  TOTPDisableResponse,
  TOTPEnableResponse,
  TOTPSetupResponse,
  TelegramSettingsDTO,
  TelegramSettingsInput,
  TimeseriesRange,
  UserCreateInput,
  UserDTO,
  UserDetailDTO,
  UserPatchInput,
  UserSubscriptionDTO
} from "./types";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export interface ApiClientOptions {
  baseUrl?: string;
  fetchImpl?: typeof fetch;
  onUnauthorized?: () => void;
  onSyncWarning?: (warning: string) => void;
}

export interface ApiRequestOptions {
  skipAuthRedirect?: boolean;
  onSyncWarning?: (warning: string) => void;
}

export interface ApiMutationResult<T> {
  data: T;
  syncWarning: string | null;
}

const UNSAFE_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);
const JSON_BODY_METHODS = new Set(["POST", "PUT", "PATCH"]);
const CSRF_COOKIE_NAME = "waygate_csrf";
const CSRF_HEADER_NAME = "X-Waygate-CSRF";
const DEFAULT_BACKUP_FILENAME = "waygate-backup.db";
export const EVENTS_STREAM_PATH = "/api/v1/events/stream";

function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code <= 0x1f || code === 0x7f) {
      return true;
    }
  }
  return false;
}

function parseRawContentDispositionFilename(contentDisposition: string): string | null {
  const extMatch = contentDisposition.match(/filename\*\s*=\s*([^;\r\n]+)/i);
  if (extMatch?.[1]) {
    const stripped = extMatch[1].trim().replace(/^"(.*)"$/, "$1");
    const rfc5987 = stripped.match(/^[^']*'[^']*'(.*)$/);
    const encoded = rfc5987 ? rfc5987[1] : stripped;
    try {
      return decodeURIComponent(encoded);
    } catch {
      return encoded;
    }
  }

  const plainMatch = contentDisposition.match(
    /filename\s*=\s*(?:"([^"\\]*(?:\\.[^"\\]*)*)"|([^;\s\r\n]+))/i
  );
  if (plainMatch?.[1] !== undefined) {
    return plainMatch[1].replace(/\\(.)/g, "$1");
  }
  if (plainMatch?.[2] !== undefined) {
    return plainMatch[2];
  }
  return null;
}

function isUnsafeRawFilename(trimmed: string): boolean {
  return (
    !trimmed ||
    trimmed.length > 128 ||
    trimmed.startsWith(".") ||
    trimmed.includes("/") ||
    trimmed.includes("\\") ||
    trimmed.includes("..") ||
    hasControlChars(trimmed)
  );
}

export function extractSafeDownloadFilename(
  contentDisposition: string | null | undefined,
  fallback: string = DEFAULT_BACKUP_FILENAME
): string {
  if (!contentDisposition) {
    return fallback;
  }

  const rawCandidate = parseRawContentDispositionFilename(contentDisposition);
  if (!rawCandidate) {
    return fallback;
  }

  const trimmed = rawCandidate.trim();
  if (isUnsafeRawFilename(trimmed)) {
    return fallback;
  }

  const sanitized = trimmed
    .replace(/[^A-Za-z0-9._ -]/g, "_")
    .replace(/\s+/g, " ")
    .trim();

  if (
    !sanitized ||
    sanitized.startsWith(".") ||
    sanitized.includes("..") ||
    !/[A-Za-z0-9]/.test(sanitized)
  ) {
    return fallback;
  }

  return sanitized;
}

export function readCookie(name: string, cookieSource?: string): string | null {
  const raw = cookieSource ?? (typeof document !== "undefined" ? document.cookie : "");
  if (!raw) {
    return null;
  }
  const pairs = raw.split(";");
  for (const pair of pairs) {
    const idx = pair.indexOf("=");
    if (idx <= 0) {
      continue;
    }
    const key = pair.slice(0, idx).trim();
    if (key === name) {
      const value = pair.slice(idx + 1).trim();
      try {
        return decodeURIComponent(value);
      } catch {
        return value;
      }
    }
  }
  return null;
}

function buildQuery(
  params: Record<string, string | number | boolean | undefined | null>
): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== "") {
      qs.set(k, String(v));
    }
  }
  const encoded = qs.toString();
  return encoded ? `?${encoded}` : "";
}

export class WaygateApiClient {
  private readonly baseUrl: string;
  private readonly fetchImpl: typeof fetch;
  private onUnauthorized?: () => void;
  private onSyncWarning?: (warning: string) => void;
  private syncWarningHandlers: Array<(warning: string) => void> = [];
  private csrfToken: string | null = null;

  constructor(options: ApiClientOptions = {}) {
    this.baseUrl = (options.baseUrl ?? "").replace(/\/$/, "");
    this.fetchImpl = options.fetchImpl ?? ((...args) => globalThis.fetch(...args));
    this.onUnauthorized = options.onUnauthorized;
    this.onSyncWarning = options.onSyncWarning;
  }

  setUnauthorizedHandler(handler?: () => void): void {
    this.onUnauthorized = handler;
  }

  setSyncWarningHandler(handler?: (warning: string) => void): void {
    this.onSyncWarning = handler;
  }

  registerSyncWarningHandler(handler: (warning: string) => void): () => void {
    this.syncWarningHandlers.push(handler);
    return () => {
      const idx = this.syncWarningHandlers.lastIndexOf(handler);
      if (idx >= 0) {
        this.syncWarningHandlers.splice(idx, 1);
      }
    };
  }

  getEventStreamUrl(): string {
    return `${this.baseUrl}${EVENTS_STREAM_PATH}`;
  }

  setCsrfToken(token: string | null): void {
    this.csrfToken = token && token.trim() ? token.trim() : null;
  }

  getCsrfToken(): string | null {
    return this.csrfToken ?? readCookie(CSRF_COOKIE_NAME);
  }

  private syncRotatedCsrfToken(token?: string): void {
    if (token) {
      this.setCsrfToken(token);
      return;
    }
    const rotatedCsrf = readCookie(CSRF_COOKIE_NAME);
    if (rotatedCsrf) {
      this.setCsrfToken(rotatedCsrf);
    }
  }

  private async parseErrorResponse(
    response: Response
  ): Promise<{ code: string; message: string }> {
    const contentType = response.headers.get("content-type") ?? "";
    const isJson = contentType.includes("application/json");
    let payload: unknown = null;
    if (isJson) {
      try {
        payload = await response.json();
      } catch {
        payload = null;
      }
    } else {
      const text = await response.text();
      payload = text ? { error: text } : null;
    }
    const env = (payload ?? {}) as Partial<ErrorEnvelope>;
    const code =
      typeof env.code === "string" && env.code ? env.code : `http_${response.status}`;
    const message =
      typeof env.error === "string" && env.error ? env.error : `HTTP ${response.status}`;
    return { code, message };
  }

  private extractSyncWarning(response: Response, opts?: ApiRequestOptions): string | null {
    const rawSyncWarning = response.headers?.get?.("X-Waygate-Sync-Warning")?.trim() ?? "";
    const syncWarning = rawSyncWarning || null;
    if (syncWarning) {
      opts?.onSyncWarning?.(syncWarning);
      const activeHandler =
        this.syncWarningHandlers[this.syncWarningHandlers.length - 1] ?? this.onSyncWarning;
      activeHandler?.(syncWarning);
    }
    return syncWarning;
  }

  private async readResponsePayload(response: Response): Promise<unknown> {
    const contentType = response.headers.get("content-type") ?? "";
    if (contentType.includes("application/json")) {
      try {
        return await response.json();
      } catch {
        return null;
      }
    }
    const text = await response.text();
    return text ? { error: text } : null;
  }

  private async requestWithMeta<T>(
    method: string,
    path: string,
    body?: unknown,
    opts?: ApiRequestOptions
  ): Promise<ApiMutationResult<T>> {
    const upperMethod = method.toUpperCase();
    const headers: Record<string, string> = { Accept: "application/json" };
    if (body !== undefined || JSON_BODY_METHODS.has(upperMethod)) {
      headers["Content-Type"] = "application/json";
    }
    if (UNSAFE_METHODS.has(upperMethod)) {
      const csrf = this.getCsrfToken();
      if (csrf) {
        headers[CSRF_HEADER_NAME] = csrf;
      }
    }

    const response = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method: upperMethod,
      credentials: "same-origin",
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined
    });

    if (!response.ok) {
      const { code, message } = await this.parseErrorResponse(response);
      if (response.status === 401 && !opts?.skipAuthRedirect) {
        this.csrfToken = null;
        this.onUnauthorized?.();
      }
      throw new ApiError(response.status, code, message);
    }

    const syncWarning = this.extractSyncWarning(response, opts);
    if (response.status === 204) {
      return { data: undefined as T, syncWarning };
    }
    const payload = await this.readResponsePayload(response);
    return { data: payload as T, syncWarning };
  }

  private async request<T>(
    method: string,
    path: string,
    body?: unknown,
    opts?: ApiRequestOptions
  ): Promise<T> {
    const res = await this.requestWithMeta<T>(method, path, body, opts);
    return res.data;
  }

  // Health & Auth
  health(): Promise<HealthResponse> {
    return this.request<HealthResponse>("GET", "/api/v1/health", undefined, {
      skipAuthRedirect: true
    });
  }

  async me(): Promise<MeResponse> {
    const data = await this.request<MeResponse>("GET", "/api/v1/auth/me", undefined, {
      skipAuthRedirect: true
    });
    if (data.csrf_token) {
      this.setCsrfToken(data.csrf_token);
    }
    return data;
  }

  async login(username: string, password: string): Promise<LoginResponse> {
    const data = await this.request<LoginResponse>(
      "POST",
      "/api/v1/auth/login",
      { username, password },
      { skipAuthRedirect: true }
    );
    if (data.csrf_token) {
      this.setCsrfToken(data.csrf_token);
    }
    return data;
  }

  async verifyTotp(challengeToken: string, code: string): Promise<LoginResponse> {
    const data = await this.request<LoginResponse>(
      "POST",
      "/api/v1/auth/totp",
      { challenge_token: challengeToken, code },
      { skipAuthRedirect: true }
    );
    if (data.csrf_token) {
      this.setCsrfToken(data.csrf_token);
    }
    return data;
  }

  async logout(): Promise<OkResponse> {
    try {
      return await this.request<OkResponse>("POST", "/api/v1/auth/logout", {});
    } finally {
      this.csrfToken = null;
    }
  }

  totpSetup(): Promise<TOTPSetupResponse> {
    return this.request<TOTPSetupResponse>("POST", "/api/v1/auth/totp/setup", {});
  }

  async totpEnable(code: string): Promise<TOTPEnableResponse> {
    const data = await this.request<TOTPEnableResponse>("POST", "/api/v1/auth/totp/enable", {
      code
    });
    this.syncRotatedCsrfToken(data.csrf_token);
    return data;
  }

  async totpDisable(password: string, code: string): Promise<TOTPDisableResponse> {
    const data = await this.request<TOTPDisableResponse>("POST", "/api/v1/auth/totp/disable", {
      password,
      code
    });
    this.syncRotatedCsrfToken(data.csrf_token);
    return data;
  }

  listSessions(): Promise<ListEnvelope<SessionInfoDTO>> {
    return this.request<ListEnvelope<SessionInfoDTO>>("GET", "/api/v1/auth/sessions");
  }

  revokeSession(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/auth/sessions/${id}`);
  }

  revokeOtherSessions(): Promise<RevokeOtherSessionsResponse> {
    return this.request<RevokeOtherSessionsResponse>(
      "POST",
      "/api/v1/auth/sessions/revoke-others",
      {}
    );
  }

  async changePassword(input: ChangePasswordInput): Promise<ChangePasswordResponse> {
    const data = await this.request<ChangePasswordResponse>(
      "POST",
      "/api/v1/auth/change-password",
      input
    );
    this.syncRotatedCsrfToken(data.csrf_token);
    return data;
  }

  // Metrics & Alerts
  getMetricsSummary(): Promise<MetricsSummaryDTO> {
    return this.request<MetricsSummaryDTO>("GET", "/api/v1/metrics/summary");
  }

  getMetricsTimeseries(nodeId: number, range: TimeseriesRange): Promise<MetricsTimeseriesDTO> {
    return this.request<MetricsTimeseriesDTO>(
      "GET",
      `/api/v1/metrics/timeseries${buildQuery({ node_id: nodeId, range })}`
    );
  }

  listAlertRules(): Promise<ListEnvelope<AlertRuleDTO>> {
    return this.request<ListEnvelope<AlertRuleDTO>>("GET", "/api/v1/alerts/rules");
  }

  createAlertRule(input: AlertRuleInput): Promise<AlertRuleDTO> {
    return this.request<AlertRuleDTO>("POST", "/api/v1/alerts/rules", input);
  }

  updateAlertRule(id: number, input: Partial<AlertRuleInput>): Promise<AlertRuleDTO> {
    return this.request<AlertRuleDTO>("PATCH", `/api/v1/alerts/rules/${id}`, input);
  }

  deleteAlertRule(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/alerts/rules/${id}`);
  }

  listAlertEvents(params?: {
    state?: AlertEventState;
    source?: AlertEventSource;
    limit?: number;
  }): Promise<ListEnvelope<AlertEventDTO>> {
    return this.request<ListEnvelope<AlertEventDTO>>(
      "GET",
      `/api/v1/alerts/events${buildQuery({
        state: params?.state,
        source: params?.source,
        limit: params?.limit
      })}`
    );
  }

  listAlertMutes(): Promise<ListEnvelope<AlertMuteDTO>> {
    return this.request<ListEnvelope<AlertMuteDTO>>("GET", "/api/v1/alerts/mutes");
  }

  createAlertMute(input: CreateAlertMuteRequest): Promise<AlertMuteDTO> {
    return this.request<AlertMuteDTO>("POST", "/api/v1/alerts/mutes", input);
  }

  deleteAlertMute(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/alerts/mutes/${id}`);
  }

  getSecurityWebhookStatus(): Promise<SecurityWebhookStatusDTO> {
    return this.request<SecurityWebhookStatusDTO>(
      "GET",
      "/api/v1/alerts/webhook/security/status"
    );
  }

  // Users & Subscriptions
  listUsers(params?: { status?: string; search?: string }): Promise<ListEnvelope<UserDTO>> {
    return this.request<ListEnvelope<UserDTO>>(
      "GET",
      `/api/v1/users${buildQuery({
        status: params?.status,
        search: params?.search
      })}`
    );
  }

  getUser(id: number): Promise<UserDetailDTO> {
    return this.request<UserDetailDTO>("GET", `/api/v1/users/${id}`);
  }

  createUser(
    input: UserCreateInput,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<UserDetailDTO> {
    return this.request<UserDetailDTO>("POST", "/api/v1/users", input, opts);
  }

  createUserWithMeta(input: UserCreateInput): Promise<ApiMutationResult<UserDetailDTO>> {
    return this.requestWithMeta<UserDetailDTO>("POST", "/api/v1/users", input);
  }

  updateUser(
    id: number,
    input: UserPatchInput,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<UserDetailDTO> {
    return this.request<UserDetailDTO>("PATCH", `/api/v1/users/${id}`, input, opts);
  }

  updateUserWithMeta(
    id: number,
    input: UserPatchInput
  ): Promise<ApiMutationResult<UserDetailDTO>> {
    return this.requestWithMeta<UserDetailDTO>("PATCH", `/api/v1/users/${id}`, input);
  }

  deleteUser(
    id: number,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/users/${id}`, undefined, opts);
  }

  deleteUserWithMeta(id: number): Promise<ApiMutationResult<OkResponse>> {
    return this.requestWithMeta<OkResponse>("DELETE", `/api/v1/users/${id}`);
  }

  listSubscriptions(params?: {
    user_id?: number;
    status?: string;
  }): Promise<ListEnvelope<SubscriptionDTO>> {
    return this.request<ListEnvelope<SubscriptionDTO>>(
      "GET",
      `/api/v1/subscriptions${buildQuery({
        user_id: params?.user_id,
        status: params?.status
      })}`
    );
  }

  getSubscription(id: number): Promise<SubscriptionDTO> {
    return this.request<SubscriptionDTO>("GET", `/api/v1/subscriptions/${id}`);
  }

  createSubscription(
    input: SubscriptionCreateInput,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<SubscriptionDTO> {
    return this.request<SubscriptionDTO>("POST", "/api/v1/subscriptions", input, opts);
  }

  createSubscriptionWithMeta(
    input: SubscriptionCreateInput
  ): Promise<ApiMutationResult<SubscriptionDTO>> {
    return this.requestWithMeta<SubscriptionDTO>("POST", "/api/v1/subscriptions", input);
  }

  updateSubscription(
    id: number,
    input: SubscriptionPatchInput,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<SubscriptionDTO> {
    return this.request<SubscriptionDTO>("PATCH", `/api/v1/subscriptions/${id}`, input, opts);
  }

  updateSubscriptionWithMeta(
    id: number,
    input: SubscriptionPatchInput
  ): Promise<ApiMutationResult<SubscriptionDTO>> {
    return this.requestWithMeta<SubscriptionDTO>(
      "PATCH",
      `/api/v1/subscriptions/${id}`,
      input
    );
  }

  deleteSubscription(
    id: number,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/subscriptions/${id}`, undefined, opts);
  }

  deleteSubscriptionWithMeta(id: number): Promise<ApiMutationResult<OkResponse>> {
    return this.requestWithMeta<OkResponse>("DELETE", `/api/v1/subscriptions/${id}`);
  }

  rotateSubscriptionToken(id: number): Promise<SubscriptionDTO> {
    return this.request<SubscriptionDTO>(
      "POST",
      `/api/v1/subscriptions/${id}/rotate-token`,
      {}
    );
  }

  getSubscriptionLinks(id: number): Promise<UserSubscriptionDTO> {
    return this.request<UserSubscriptionDTO>(
      "GET",
      `/api/v1/subscriptions/${id}/subscription`
    );
  }

  // External Gateways
  listGateways(): Promise<ListEnvelope<GatewayDTO>> {
    return this.request<ListEnvelope<GatewayDTO>>("GET", "/api/v1/gateways");
  }

  getGateway(id: number): Promise<GatewayDTO> {
    return this.request<GatewayDTO>("GET", `/api/v1/gateways/${id}`);
  }

  createGateway(input: GatewayCreateInput): Promise<GatewayDTO> {
    return this.request<GatewayDTO>("POST", "/api/v1/gateways", input);
  }

  updateGateway(id: number, input: GatewayPatchInput): Promise<GatewayDTO> {
    return this.request<GatewayDTO>("PATCH", `/api/v1/gateways/${id}`, input);
  }

  deleteGateway(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/gateways/${id}`);
  }

  probeGateway(id: number, input?: GatewayProbeInput): Promise<ProbeResultDTO> {
    return this.request<ProbeResultDTO>("POST", `/api/v1/gateways/${id}/probe`, input ?? {});
  }

  // Multi-Hop Chains
  listChains(): Promise<ListEnvelope<ChainDTO>> {
    return this.request<ListEnvelope<ChainDTO>>("GET", "/api/v1/chains");
  }

  getChain(id: number): Promise<ChainDTO> {
    return this.request<ChainDTO>("GET", `/api/v1/chains/${id}`);
  }

  createChain(input: ChainCreateInput): Promise<ChainDTO> {
    return this.request<ChainDTO>("POST", "/api/v1/chains", input);
  }

  updateChain(id: number, input: ChainPatchInput): Promise<ChainDTO> {
    return this.request<ChainDTO>("PATCH", `/api/v1/chains/${id}`, input);
  }

  deleteChain(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/chains/${id}`);
  }

  probeChain(id: number, input?: ChainProbeInput): Promise<ChainProbeResultDTO> {
    return this.request<ChainProbeResultDTO>(
      "POST",
      `/api/v1/chains/${id}/probe`,
      input ?? {}
    );
  }

  // Cores & Nodes
  listCores(): Promise<ListEnvelope<CoreSpecDTO>> {
    return this.request<ListEnvelope<CoreSpecDTO>>("GET", "/api/v1/cores");
  }

  listNodes(params?: { enabled?: boolean }): Promise<ListEnvelope<NodeDTO>> {
    return this.request<ListEnvelope<NodeDTO>>(
      "GET",
      `/api/v1/nodes${buildQuery({
        enabled: params?.enabled
      })}`
    );
  }

  getNode(id: number): Promise<NodeDTO> {
    return this.request<NodeDTO>("GET", `/api/v1/nodes/${id}`);
  }

  getNodeHostInfo(id: number): Promise<NodeHostInfoDTO> {
    return this.request<NodeHostInfoDTO>("GET", `/api/v1/nodes/${id}/hostinfo`);
  }

  getNodeDetail(id: number): Promise<NodeDetailDTO> {
    return this.request<NodeDetailDTO>("GET", `/api/v1/nodes/${id}/detail`);
  }

  getNodeConfig(
    id: number,
    params?: { reveal_secrets?: boolean }
  ): Promise<NodeConfigSnapshotDTO> {
    return this.request<NodeConfigSnapshotDTO>(
      "GET",
      `/api/v1/nodes/${id}/config${buildQuery({
        reveal_secrets: params?.reveal_secrets
      })}`
    );
  }

  updateNodeConfig(
    id: number,
    input: NodeConfigUpdateInput,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<NodeConfigUpdateResponse> {
    return this.request<NodeConfigUpdateResponse>(
      "PUT",
      `/api/v1/nodes/${id}/config`,
      input,
      opts
    );
  }

  previewNodeConfig(
    id: number,
    input?: NodeConfigPreviewInput
  ): Promise<NodeConfigPreviewDTO> {
    return this.request<NodeConfigPreviewDTO>(
      "POST",
      `/api/v1/nodes/${id}/config/preview`,
      input ?? {}
    );
  }

  validateNodeConfig(
    id: number,
    input?: NodeConfigValidateInput
  ): Promise<NodeConfigValidationDTO> {
    return this.request<NodeConfigValidationDTO>(
      "POST",
      `/api/v1/nodes/${id}/config/validate`,
      input ?? {}
    );
  }

  resetNodeConfig(
    id: number,
    input?: NodeConfigResetInput,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<NodeConfigUpdateResponse> {
    return this.request<NodeConfigUpdateResponse>(
      "POST",
      `/api/v1/nodes/${id}/config/reset`,
      input ?? {},
      opts
    );
  }

  rotateNodeIP(id: number, input?: NodeRotateIPInput): Promise<NodeRotateIPResponse> {
    return this.request<NodeRotateIPResponse>(
      "POST",
      `/api/v1/nodes/${id}/rotate-ip`,
      input ?? {}
    );
  }

  rebootNode(id: number): Promise<NodeRebootResponse> {
    return this.request<NodeRebootResponse>("POST", `/api/v1/nodes/${id}/reboot`, {});
  }

  createNode(input: NodeCreateInput): Promise<NodeDTO> {
    return this.request<NodeDTO>("POST", "/api/v1/nodes", input);
  }

  updateNode(
    id: number,
    input: NodePatchInput,
    opts?: { onSyncWarning?: (warning: string) => void }
  ): Promise<NodeDTO> {
    return this.request<NodeDTO>("PATCH", `/api/v1/nodes/${id}`, input, opts);
  }

  deleteNode(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/nodes/${id}`);
  }

  syncNode(id: number): Promise<NodeSyncResponse> {
    return this.request<NodeSyncResponse>("POST", `/api/v1/nodes/${id}/sync`, {});
  }

  restartNode(id: number): Promise<NodeRestartResponse> {
    return this.request<NodeRestartResponse>("POST", `/api/v1/nodes/${id}/restart`, {});
  }

  generateRealityKeypair(): Promise<RealityKeypairDTO> {
    return this.request<RealityKeypairDTO>("POST", "/api/v1/nodes/reality-keygen", {});
  }

  sendTestNotification(): Promise<NotifyTestResponse> {
    return this.request<NotifyTestResponse>("POST", "/api/v1/notify/test", {});
  }

  async downloadSystemBackup(): Promise<{ blob: Blob; filename: string }> {
    const headers: Record<string, string> = {
      Accept: "application/octet-stream, application/json"
    };
    const csrf = this.getCsrfToken();
    if (csrf) {
      headers[CSRF_HEADER_NAME] = csrf;
    }

    const response = await this.fetchImpl(`${this.baseUrl}/api/v1/system/backup`, {
      method: "POST",
      credentials: "same-origin",
      headers
    });

    if (!response.ok) {
      const { code, message } = await this.parseErrorResponse(response);
      if (response.status === 401) {
        this.csrfToken = null;
        this.onUnauthorized?.();
      }
      throw new ApiError(response.status, code, message);
    }

    const blob = await response.blob();
    const filename = extractSafeDownloadFilename(
      response.headers.get("content-disposition"),
      DEFAULT_BACKUP_FILENAME
    );
    return { blob, filename };
  }

  listAudit(params?: AuditFilterParams): Promise<ListEnvelope<AuditLogDTO>> {
    return this.request<ListEnvelope<AuditLogDTO>>(
      "GET",
      `/api/v1/audit${buildQuery({
        actor: params?.actor,
        action: params?.action,
        target_kind: params?.target_kind,
        target_id: params?.target_id,
        limit: params?.limit,
        offset: params?.offset
      })}`
    );
  }

  // IP Health, Providers, Rotations
  listIpChecks(params?: {
    node_id?: number;
    limit?: number;
  }): Promise<ListEnvelope<IPCheckDTO>> {
    return this.request<ListEnvelope<IPCheckDTO>>(
      "GET",
      `/api/v1/ip/checks${buildQuery({
        node_id: params?.node_id,
        limit: params?.limit
      })}`
    );
  }

  runIpChecks(nodeId?: number): Promise<ListEnvelope<IPCheckDTO>> {
    return this.request<ListEnvelope<IPCheckDTO>>(
      "POST",
      "/api/v1/ip/checks/run",
      nodeId !== undefined ? { node_id: nodeId } : {}
    );
  }

  getProviderCatalog(params?: {
    category?: ProviderCategory;
  }): Promise<ListEnvelope<ProviderDescriptorDTO>> {
    return this.request<ListEnvelope<ProviderDescriptorDTO>>(
      "GET",
      `/api/v1/providers/catalog${buildQuery({ category: params?.category })}`
    );
  }

  listProviders(params?: { category?: ProviderCategory }): Promise<ListEnvelope<ProviderDTO>> {
    return this.request<ListEnvelope<ProviderDTO>>(
      "GET",
      `/api/v1/providers${buildQuery({ category: params?.category })}`
    );
  }

  createProvider(input: ProviderCreateInput): Promise<ProviderDTO> {
    return this.request<ProviderDTO>("POST", "/api/v1/providers", input);
  }

  deleteProvider(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/providers/${id}`);
  }

  listIpRotations(params?: {
    node_id?: number;
    limit?: number;
  }): Promise<ListEnvelope<IPRotationDTO>> {
    return this.request<ListEnvelope<IPRotationDTO>>(
      "GET",
      `/api/v1/ip/rotations${buildQuery({
        node_id: params?.node_id,
        limit: params?.limit
      })}`
    );
  }

  planIpRotation(input: IPRotationPlanInput): Promise<IPRotationDTO> {
    return this.request<IPRotationDTO>("POST", "/api/v1/ip/rotations/plan", input);
  }

  gateIpRotation(id: number): Promise<IPRotationDTO> {
    return this.request<IPRotationDTO>("POST", `/api/v1/ip/rotations/${id}/gate`, {});
  }

  cutoverIpRotation(id: number): Promise<IPRotationDTO> {
    return this.request<IPRotationDTO>("POST", `/api/v1/ip/rotations/${id}/cutover`, {});
  }

  verifyIpRotation(id: number): Promise<IPRotationDTO> {
    return this.request<IPRotationDTO>("POST", `/api/v1/ip/rotations/${id}/verify`, {});
  }

  rollbackIpRotation(id: number): Promise<IPRotationDTO> {
    return this.request<IPRotationDTO>("POST", `/api/v1/ip/rotations/${id}/rollback`, {});
  }

  // Admins
  listAdmins(): Promise<ListEnvelope<AdminAccountDTO>> {
    return this.request<ListEnvelope<AdminAccountDTO>>("GET", "/api/v1/admins");
  }

  createAdmin(input: AdminCreateInput): Promise<AdminAccountDTO> {
    return this.request<AdminAccountDTO>("POST", "/api/v1/admins", input);
  }

  deleteAdmin(id: number): Promise<OkResponse> {
    return this.request<OkResponse>("DELETE", `/api/v1/admins/${id}`);
  }

  resetAdminPassword(id: number, input: AdminResetPasswordInput): Promise<OkResponse> {
    return this.request<OkResponse>("POST", `/api/v1/admins/${id}/reset-password`, input);
  }

  // Settings
  getCoreSettings(): Promise<CoreSettingsDTO> {
    return this.request<CoreSettingsDTO>("GET", "/api/v1/settings");
  }

  updateCoreSettings(input: CoreSettingsInput): Promise<CoreSettingsDTO> {
    return this.request<CoreSettingsDTO>("PUT", "/api/v1/settings", input);
  }

  getGeneralSettings(): Promise<GeneralSettingsDTO> {
    return this.request<GeneralSettingsDTO>("GET", "/api/v1/settings/general");
  }

  updateGeneralSettings(input: GeneralSettingsInput): Promise<GeneralSettingsDTO> {
    return this.request<GeneralSettingsDTO>("PUT", "/api/v1/settings/general", input);
  }

  getTelegramSettings(): Promise<TelegramSettingsDTO> {
    return this.request<TelegramSettingsDTO>("GET", "/api/v1/settings/telegram");
  }

  updateTelegramSettings(input: TelegramSettingsInput): Promise<TelegramSettingsDTO> {
    return this.request<TelegramSettingsDTO>("PUT", "/api/v1/settings/telegram", input);
  }

  getSubscriptionPageSettings(): Promise<SubscriptionPageSettingsDTO> {
    return this.request<SubscriptionPageSettingsDTO>(
      "GET",
      "/api/v1/settings/subscription-page"
    );
  }

  updateSubscriptionPageSettings(
    input: SubscriptionPageSettingsInput
  ): Promise<SubscriptionPageSettingsDTO> {
    return this.request<SubscriptionPageSettingsDTO>(
      "PUT",
      "/api/v1/settings/subscription-page",
      input
    );
  }

  previewSubscriptionPage(
    input?: SubscriptionPageSettingsInput
  ): Promise<SubscriptionPagePreviewDTO> {
    return this.request<SubscriptionPagePreviewDTO>(
      "POST",
      "/api/v1/settings/subscription-page/preview",
      input ?? {}
    );
  }

  resetSubscriptionPageSettings(): Promise<SubscriptionPageSettingsDTO> {
    return this.request<SubscriptionPageSettingsDTO>(
      "POST",
      "/api/v1/settings/subscription-page/reset",
      {}
    );
  }
}

export const defaultApiClient = new WaygateApiClient();
