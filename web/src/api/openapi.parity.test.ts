import { describe, expect, expectTypeOf, it } from "vitest";
import type { components } from "./schema";
import type {
  AdminAccountDTO,
  AdminCreateInput,
  AdminDTO,
  AdminResetPasswordInput,
  AlertEventDTO,
  AlertEventSource,
  AlertEventState,
  AlertMetric,
  AlertMuteDTO,
  AlertMuteMode,
  AlertMutePreset,
  AlertOperator,
  AlertRuleDTO,
  AlertRuleInput,
  AlertSeverity,
  AuditLogDTO,
  ChainCreateInput,
  ChainDTO,
  ChainEgressMode,
  ChainHopDTO,
  ChainHopInput,
  ChainHopKind,
  ChainHopProbeResultDTO,
  ChainHopTransitFamily,
  ChainPatchInput,
  ChainProbeInput,
  ChainProbeResultDTO,
  ChangePasswordInput,
  ChangePasswordResponse,
  ClientTransport,
  CoreCapabilities,
  CoreFieldMetadataDTO,
  CoreFieldOptionDTO,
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
  HostCPUInfoDTO,
  HostConnectionsInfoDTO,
  HostDiskInfoDTO,
  HostInterfaceInfoDTO,
  HostMemoryInfoDTO,
  IPCheckDTO,
  IPFamily,
  IPRotationDTO,
  IPRotationPlanInput,
  IPRotationState,
  InitialSubscriptionInput,
  ListEnvelope,
  LoginResponse,
  MeResponse,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeBoundProviderDTO,
  NodeConfigMode,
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
  NodeLatestMetricsDTO,
  NodeMTLSCertDTO,
  NodeMTLSCertStatus,
  NodePatchInput,
  NodeRebootResponse,
  NodeRestartResponse,
  NodeRotateIPInput,
  NodeRotateIPResponse,
  NodeSummaryMetric,
  NodeSyncResponse,
  NodeXrayStatusDTO,
  NotifyTestResponse,
  OkResponse,
  ProbeResultDTO,
  ProviderCapabilitiesDTO,
  ProviderCategory,
  ProviderCreateInput,
  ProviderDTO,
  ProviderDescriptorDTO,
  ProviderFieldDTO,
  ProviderFieldType,
  ProviderKind,
  ProviderSource,
  RealityKeypairDTO,
  RealityMode,
  RevokeOtherSessionsResponse,
  SSEAlertTransitionEvent,
  SSEMetricTickEvent,
  SSENodeStatusEvent,
  SecurityWebhookEventRequest,
  SecurityWebhookEventResponse,
  SecurityWebhookStatusDTO,
  SessionInfoDTO,
  SubPageAppId,
  SubscriptionCreateInput,
  SubscriptionChainDTO,
  SubscriptionDTO,
  SubscriptionPagePreviewDTO,
  SubscriptionPageSettingsDTO,
  SubscriptionPageSettingsInput,
  SubscriptionPatchInput,
  SubscriptionStatus,
  TOTPDisableResponse,
  TOTPEnableResponse,
  TOTPSetupResponse,
  TelegramSettingsDTO,
  TelegramSettingsInput,
  TimeseriesPointDTO,
  TimeseriesRange,
  TrafficResetStrategy,
  TransitFamily,
  TransitTransport,
  UpstreamProtocol,
  UpstreamSummaryDTO,
  UserCreateInput,
  UserDTO,
  UserDetailDTO,
  UserPatchInput,
  UserStatus,
  UserSubscriptionDTO
} from "./types";

type Schemas = components["schemas"];

type Normalize<T> = T extends (...args: never[]) => unknown
  ? T
  : T extends readonly (infer U)[]
    ? Normalize<U>[]
    : T extends object
      ? { [K in keyof T]: Normalize<T[K]> }
      : T;

type ExactEqual<A, B> =
  (<T>() => T extends Normalize<A> ? 1 : 2) extends <T>() => T extends Normalize<B> ? 1 : 2
    ? true
    : false;

type AssertParity<A, B, Label extends string> =
  ExactEqual<A, B> extends true ? true : ["MISMATCH", Label];

type AssertAllTrue<T extends readonly true[]> = T[number];

// Compile-time strict bidirectional parity assertions against docs/openapi.yaml -> schema.d.ts.
type ParityChecks = [
  // Shared Enums
  AssertParity<TimeseriesRange, Schemas["TimeseriesRange"], "TimeseriesRange">,
  AssertParity<RealityMode, Schemas["RealityMode"], "RealityMode">,
  AssertParity<ClientTransport, Schemas["ClientTransport"], "ClientTransport">,
  AssertParity<TransitTransport, Schemas["TransitTransport"], "TransitTransport">,
  AssertParity<UserStatus, Schemas["UserStatus"], "UserStatus">,
  AssertParity<SubscriptionStatus, Schemas["SubscriptionStatus"], "SubscriptionStatus">,
  AssertParity<TrafficResetStrategy, Schemas["TrafficResetStrategy"], "TrafficResetStrategy">,
  AssertParity<UpstreamProtocol, Schemas["UpstreamProtocol"], "UpstreamProtocol">,
  AssertParity<AlertMetric, Schemas["AlertMetric"], "AlertMetric">,
  AssertParity<AlertOperator, Schemas["AlertOperator"], "AlertOperator">,
  AssertParity<AlertSeverity, Schemas["AlertSeverity"], "AlertSeverity">,
  AssertParity<AlertEventState, Schemas["AlertEventState"], "AlertEventState">,
  AssertParity<AlertEventSource, Schemas["AlertEventSource"], "AlertEventSource">,
  AssertParity<AlertMuteMode, Schemas["AlertMuteMode"], "AlertMuteMode">,
  AssertParity<AlertMutePreset, Schemas["AlertMutePreset"], "AlertMutePreset">,
  AssertParity<ProviderKind, Schemas["ProviderKind"], "ProviderKind">,
  AssertParity<ProviderCategory, Schemas["ProviderCategory"], "ProviderCategory">,
  AssertParity<ProviderSource, Schemas["ProviderSource"], "ProviderSource">,
  AssertParity<ProviderFieldType, Schemas["ProviderFieldType"], "ProviderFieldType">,
  AssertParity<IPFamily, Schemas["IPFamily"], "IPFamily">,
  AssertParity<IPRotationState, Schemas["IPRotationState"], "IPRotationState">,
  AssertParity<SubPageAppId, Schemas["SubPageAppId"], "SubPageAppId">,

  // Common & Auth DTOs
  AssertParity<ErrorEnvelope, Schemas["ErrorEnvelope"], "ErrorEnvelope">,
  AssertParity<OkResponse, Schemas["OKResponse"], "OKResponse">,
  AssertParity<HealthResponse, Schemas["HealthResponse"], "HealthResponse">,
  AssertParity<AdminDTO, Schemas["AdminIdentity"], "AdminIdentity">,
  AssertParity<LoginResponse, Schemas["LoginResponse"], "LoginResponse">,
  AssertParity<MeResponse, Schemas["MeResponse"], "MeResponse">,
  AssertParity<TOTPSetupResponse, Schemas["TOTPSetupResponse"], "TOTPSetupResponse">,
  AssertParity<TOTPEnableResponse, Schemas["TOTPEnableResponse"], "TOTPEnableResponse">,
  AssertParity<TOTPDisableResponse, Schemas["TOTPDisableResponse"], "TOTPDisableResponse">,
  AssertParity<SessionInfoDTO, Schemas["SessionInfoDTO"], "SessionInfoDTO">,
  AssertParity<
    ListEnvelope<SessionInfoDTO>,
    Schemas["SessionListResponse"],
    "SessionListResponse"
  >,
  AssertParity<
    RevokeOtherSessionsResponse,
    Schemas["RevokeOtherSessionsResponse"],
    "RevokeOtherSessionsResponse"
  >,
  AssertParity<ChangePasswordInput, Schemas["ChangePasswordRequest"], "ChangePasswordRequest">,
  AssertParity<
    ChangePasswordResponse,
    Schemas["ChangePasswordResponse"],
    "ChangePasswordResponse"
  >,
  AssertParity<NotifyTestResponse, Schemas["NotifyTestResponse"], "NotifyTestResponse">,

  // Nodes DTOs
  AssertParity<RealityKeypairDTO, Schemas["RealityKeypairDTO"], "RealityKeypairDTO">,
  AssertParity<NodeDTO, Schemas["NodeDTO"], "NodeDTO">,
  AssertParity<ListEnvelope<NodeDTO>, Schemas["NodeListResponse"], "NodeListResponse">,
  AssertParity<NodeCreateInput, Schemas["CreateNodeRequest"], "CreateNodeRequest">,
  AssertParity<NodePatchInput, Schemas["PatchNodeRequest"], "PatchNodeRequest">,
  AssertParity<NodeSyncResponse, Schemas["NodeSyncResponse"], "NodeSyncResponse">,
  AssertParity<NodeRestartResponse, Schemas["NodeRestartResponse"], "NodeRestartResponse">,
  AssertParity<HostCPUInfoDTO, Schemas["HostCPUInfoDTO"], "HostCPUInfoDTO">,
  AssertParity<HostMemoryInfoDTO, Schemas["HostMemoryInfoDTO"], "HostMemoryInfoDTO">,
  AssertParity<HostDiskInfoDTO, Schemas["HostDiskInfoDTO"], "HostDiskInfoDTO">,
  AssertParity<HostInterfaceInfoDTO, Schemas["HostInterfaceInfoDTO"], "HostInterfaceInfoDTO">,
  AssertParity<
    HostConnectionsInfoDTO,
    Schemas["HostConnectionsInfoDTO"],
    "HostConnectionsInfoDTO"
  >,
  AssertParity<NodeHostInfoDTO, Schemas["NodeHostInfoDTO"], "NodeHostInfoDTO">,
  AssertParity<NodeBoundProviderDTO, Schemas["NodeBoundProviderDTO"], "NodeBoundProviderDTO">,
  AssertParity<NodeXrayStatusDTO, Schemas["NodeXrayStatusDTO"], "NodeXrayStatusDTO">,
  AssertParity<NodeMTLSCertStatus, Schemas["NodeMTLSCertStatus"], "NodeMTLSCertStatus">,
  AssertParity<NodeMTLSCertDTO, Schemas["NodeMTLSCertDTO"], "NodeMTLSCertDTO">,
  AssertParity<NodeLatestMetricsDTO, Schemas["NodeLatestMetricsDTO"], "NodeLatestMetricsDTO">,
  AssertParity<NodeDetailDTO, Schemas["NodeDetailDTO"], "NodeDetailDTO">,
  AssertParity<NodeRotateIPInput, Schemas["NodeRotateIPRequest"], "NodeRotateIPRequest">,
  AssertParity<NodeRotateIPResponse, Schemas["NodeRotateIPResponse"], "NodeRotateIPResponse">,
  AssertParity<NodeRebootResponse, Schemas["NodeRebootResponse"], "NodeRebootResponse">,

  // Users & Subscriptions DTOs
  AssertParity<UserDTO, Schemas["UserDTO"], "UserDTO">,
  AssertParity<UserDetailDTO, Schemas["UserDetailDTO"], "UserDetailDTO">,
  AssertParity<ListEnvelope<UserDTO>, Schemas["UserListResponse"], "UserListResponse">,
  AssertParity<
    InitialSubscriptionInput,
    Schemas["InitialSubscriptionRequest"],
    "InitialSubscriptionRequest"
  >,
  AssertParity<UserCreateInput, Schemas["CreateUserRequest"], "CreateUserRequest">,
  AssertParity<UserPatchInput, Schemas["PatchUserRequest"], "PatchUserRequest">,
  AssertParity<SubscriptionDTO, Schemas["SubscriptionDTO"], "SubscriptionDTO">,
  AssertParity<
    ListEnvelope<SubscriptionDTO>,
    Schemas["SubscriptionListResponse"],
    "SubscriptionListResponse"
  >,
  AssertParity<
    SubscriptionCreateInput,
    Schemas["CreateSubscriptionRequest"],
    "CreateSubscriptionRequest"
  >,
  AssertParity<
    SubscriptionPatchInput,
    Schemas["PatchSubscriptionRequest"],
    "PatchSubscriptionRequest"
  >,
  AssertParity<
    UserSubscriptionDTO,
    Schemas["SubscriptionPreviewDTO"],
    "SubscriptionPreviewDTO"
  >,

  // Admins & Settings DTOs
  AssertParity<AdminAccountDTO, Schemas["AdminDTO"], "AdminDTO">,
  AssertParity<
    ListEnvelope<AdminAccountDTO>,
    Schemas["AdminListResponse"],
    "AdminListResponse"
  >,
  AssertParity<AdminCreateInput, Schemas["CreateAdminRequest"], "CreateAdminRequest">,
  AssertParity<
    AdminResetPasswordInput,
    Schemas["ResetAdminPasswordRequest"],
    "ResetAdminPasswordRequest"
  >,
  AssertParity<GeneralSettingsDTO, Schemas["GeneralSettingsDTO"], "GeneralSettingsDTO">,
  AssertParity<
    GeneralSettingsInput,
    Schemas["UpdateGeneralSettingsRequest"],
    "UpdateGeneralSettingsRequest"
  >,
  AssertParity<TelegramSettingsDTO, Schemas["TelegramSettingsDTO"], "TelegramSettingsDTO">,
  AssertParity<
    TelegramSettingsInput,
    Schemas["UpdateTelegramSettingsRequest"],
    "UpdateTelegramSettingsRequest"
  >,
  AssertParity<
    SubscriptionPageSettingsDTO,
    Schemas["SubscriptionPageSettingsDTO"],
    "SubscriptionPageSettingsDTO"
  >,
  AssertParity<
    SubscriptionPageSettingsInput,
    Schemas["UpdateSubscriptionPageSettingsRequest"],
    "UpdateSubscriptionPageSettingsRequest"
  >,
  AssertParity<
    SubscriptionPagePreviewDTO,
    Schemas["SubscriptionPagePreviewResponse"],
    "SubscriptionPagePreviewResponse"
  >,

  // Metrics & Alerts DTOs
  AssertParity<NodeSummaryMetric, Schemas["NodeMetricSummaryDTO"], "NodeMetricSummaryDTO">,
  AssertParity<MetricsSummaryDTO, Schemas["MetricsSummaryResponse"], "MetricsSummaryResponse">,
  AssertParity<TimeseriesPointDTO, Schemas["MetricPointDTO"], "MetricPointDTO">,
  AssertParity<
    MetricsTimeseriesDTO,
    Schemas["MetricsTimeseriesResponse"],
    "MetricsTimeseriesResponse"
  >,
  AssertParity<AlertRuleDTO, Schemas["AlertRuleDTO"], "AlertRuleDTO">,
  AssertParity<
    ListEnvelope<AlertRuleDTO>,
    Schemas["AlertRuleListResponse"],
    "AlertRuleListResponse"
  >,
  AssertParity<AlertRuleInput, Schemas["CreateAlertRuleRequest"], "CreateAlertRuleRequest">,
  AssertParity<
    Partial<AlertRuleInput>,
    Schemas["PatchAlertRuleRequest"],
    "PatchAlertRuleRequest"
  >,
  AssertParity<AlertEventDTO, Schemas["AlertEventDTO"], "AlertEventDTO">,
  AssertParity<
    ListEnvelope<AlertEventDTO>,
    Schemas["AlertEventListResponse"],
    "AlertEventListResponse"
  >,
  AssertParity<AlertMuteDTO, Schemas["AlertMuteDTO"], "AlertMuteDTO">,
  AssertParity<
    ListEnvelope<AlertMuteDTO>,
    Schemas["AlertMuteListResponse"],
    "AlertMuteListResponse"
  >,
  AssertParity<
    CreateAlertMuteRequest,
    Schemas["CreateAlertMuteRequest"],
    "CreateAlertMuteRequest"
  >,
  AssertParity<
    SecurityWebhookEventRequest,
    Schemas["SecurityWebhookEventRequest"],
    "SecurityWebhookEventRequest"
  >,
  AssertParity<
    SecurityWebhookEventResponse,
    Schemas["SecurityWebhookEventResponse"],
    "SecurityWebhookEventResponse"
  >,
  AssertParity<
    SecurityWebhookStatusDTO,
    Schemas["SecurityWebhookStatusDTO"],
    "SecurityWebhookStatusDTO"
  >,
  AssertParity<SSEMetricTickEvent, Schemas["SSEMetricTickEvent"], "SSEMetricTickEvent">,
  AssertParity<SSENodeStatusEvent, Schemas["SSENodeStatusEvent"], "SSENodeStatusEvent">,
  AssertParity<
    SSEAlertTransitionEvent,
    Schemas["SSEAlertTransitionEvent"],
    "SSEAlertTransitionEvent"
  >,

  // Shared Gateway / Probe DTOs
  AssertParity<UpstreamSummaryDTO | null, Schemas["UpstreamSummaryDTO"], "UpstreamSummaryDTO">,
  AssertParity<ProbeResultDTO, Schemas["ProbeResultDTO"], "ProbeResultDTO">,

  // IP Health, Providers & Rotations DTOs
  AssertParity<IPCheckDTO, Schemas["IPCheckDTO"], "IPCheckDTO">,
  AssertParity<
    ListEnvelope<IPCheckDTO>,
    Schemas["IPCheckListResponse"],
    "IPCheckListResponse"
  >,
  AssertParity<ProviderDTO, Schemas["ProviderDTO"], "ProviderDTO">,
  AssertParity<
    ListEnvelope<ProviderDTO>,
    Schemas["ProviderListResponse"],
    "ProviderListResponse"
  >,
  AssertParity<ProviderCreateInput, Schemas["CreateProviderRequest"], "CreateProviderRequest">,
  AssertParity<ProviderFieldDTO, Schemas["ProviderFieldDTO"], "ProviderFieldDTO">,
  AssertParity<
    ProviderCapabilitiesDTO,
    Schemas["ProviderCapabilitiesDTO"],
    "ProviderCapabilitiesDTO"
  >,
  AssertParity<
    ProviderDescriptorDTO,
    Schemas["ProviderDescriptorDTO"],
    "ProviderDescriptorDTO"
  >,
  AssertParity<
    ListEnvelope<ProviderDescriptorDTO>,
    Schemas["ProviderCatalogResponse"],
    "ProviderCatalogResponse"
  >,
  AssertParity<IPRotationDTO, Schemas["IPRotationDTO"], "IPRotationDTO">,
  AssertParity<
    ListEnvelope<IPRotationDTO>,
    Schemas["IPRotationListResponse"],
    "IPRotationListResponse"
  >,
  AssertParity<IPRotationPlanInput, Schemas["PlanRotationRequest"], "PlanRotationRequest">,

  // Audit DTOs
  AssertParity<AuditLogDTO, Schemas["AuditDTO"], "AuditDTO">,
  AssertParity<ListEnvelope<AuditLogDTO>, Schemas["AuditListResponse"], "AuditListResponse">,

  // Gateways & Chains DTOs
  AssertParity<TransitFamily, Schemas["TransitFamily"], "TransitFamily">,
  AssertParity<ChainHopKind, Schemas["ChainHopKind"], "ChainHopKind">,
  AssertParity<
    ChainHopTransitFamily,
    Schemas["ChainHopTransitFamily"],
    "ChainHopTransitFamily"
  >,
  AssertParity<ChainEgressMode, Schemas["ChainEgressMode"], "ChainEgressMode">,
  AssertParity<SubscriptionChainDTO, Schemas["SubscriptionChainDTO"], "SubscriptionChainDTO">,
  AssertParity<GatewayDTO, Schemas["GatewayDTO"], "GatewayDTO">,
  AssertParity<
    ListEnvelope<GatewayDTO>,
    Schemas["GatewayListResponse"],
    "GatewayListResponse"
  >,
  AssertParity<GatewayCreateInput, Schemas["CreateGatewayRequest"], "CreateGatewayRequest">,
  AssertParity<GatewayPatchInput, Schemas["PatchGatewayRequest"], "PatchGatewayRequest">,
  AssertParity<GatewayProbeInput, Schemas["ProbeGatewayRequest"], "ProbeGatewayRequest">,
  AssertParity<ChainHopDTO, Schemas["ChainHopDTO"], "ChainHopDTO">,
  AssertParity<ChainHopInput, Schemas["ChainHopInput"], "ChainHopInput">,
  AssertParity<ChainDTO, Schemas["ChainDTO"], "ChainDTO">,
  AssertParity<ListEnvelope<ChainDTO>, Schemas["ChainListResponse"], "ChainListResponse">,
  AssertParity<ChainCreateInput, Schemas["CreateChainRequest"], "CreateChainRequest">,
  AssertParity<ChainPatchInput, Schemas["PatchChainRequest"], "PatchChainRequest">,
  AssertParity<ChainProbeInput, Schemas["ProbeChainRequest"], "ProbeChainRequest">,
  AssertParity<
    ChainHopProbeResultDTO,
    Schemas["ChainHopProbeResultDTO"],
    "ChainHopProbeResultDTO"
  >,
  AssertParity<ChainProbeResultDTO, Schemas["ChainProbeResultDTO"], "ChainProbeResultDTO">,
  AssertParity<ClientTransport, Schemas["ClientTransport"], "ClientTransport">,
  AssertParity<NodeConfigMode, Schemas["NodeConfigMode"], "NodeConfigMode">,
  AssertParity<CoreCapabilities, Schemas["CoreCapabilities"], "CoreCapabilities">,
  AssertParity<CoreFieldOptionDTO, Schemas["CoreFieldOptionDTO"], "CoreFieldOptionDTO">,
  AssertParity<CoreFieldMetadataDTO, Schemas["CoreFieldMetadataDTO"], "CoreFieldMetadataDTO">,
  AssertParity<CoreSpecDTO, Schemas["CoreSpecDTO"], "CoreSpecDTO">,
  AssertParity<
    ListEnvelope<CoreSpecDTO>,
    Schemas["CoreSpecListResponse"],
    "CoreSpecListResponse"
  >,
  AssertParity<
    NodeConfigSnapshotDTO,
    Schemas["NodeConfigSnapshotDTO"],
    "NodeConfigSnapshotDTO"
  >,
  AssertParity<
    NodeConfigPreviewInput,
    Schemas["NodeConfigPreviewRequest"],
    "NodeConfigPreviewRequest"
  >,
  AssertParity<NodeConfigPreviewDTO, Schemas["NodeConfigPreviewDTO"], "NodeConfigPreviewDTO">,
  AssertParity<
    NodeConfigValidateInput,
    Schemas["NodeConfigValidateRequest"],
    "NodeConfigValidateRequest"
  >,
  AssertParity<
    NodeConfigValidationDTO,
    Schemas["NodeConfigValidationDTO"],
    "NodeConfigValidationDTO"
  >,
  AssertParity<
    NodeConfigUpdateInput,
    Schemas["NodeConfigUpdateRequest"],
    "NodeConfigUpdateRequest"
  >,
  AssertParity<
    NodeConfigResetInput,
    Schemas["NodeConfigResetRequest"],
    "NodeConfigResetRequest"
  >,
  AssertParity<
    NodeConfigUpdateResponse,
    Schemas["NodeConfigUpdateResponse"],
    "NodeConfigUpdateResponse"
  >,
  AssertParity<CoreSettingsDTO, Schemas["CoreSettingsDTO"], "CoreSettingsDTO">,
  AssertParity<
    CoreSettingsInput,
    Schemas["UpdateCoreSettingsRequest"],
    "UpdateCoreSettingsRequest"
  >
];

const ALL_PARITY_CHECKS_VERIFIED: AssertAllTrue<ParityChecks> = true;

describe("OpenAPI TypeScript schema parity", () => {
  it("matches all frontend DTOs and request inputs against docs/openapi.yaml components.schemas", () => {
    expect(ALL_PARITY_CHECKS_VERIFIED).toBe(true);

    expectTypeOf<Normalize<NodeDTO>>().toEqualTypeOf<Normalize<Schemas["NodeDTO"]>>();
    expectTypeOf<Normalize<NodeCreateInput>>().toEqualTypeOf<
      Normalize<Schemas["CreateNodeRequest"]>
    >();
    expectTypeOf<Normalize<NodePatchInput>>().toEqualTypeOf<
      Normalize<Schemas["PatchNodeRequest"]>
    >();
    expectTypeOf<TransitTransport>().toEqualTypeOf<Schemas["TransitTransport"]>();
    expectTypeOf<Normalize<UserDTO>>().toEqualTypeOf<Normalize<Schemas["UserDTO"]>>();
    expectTypeOf<Normalize<SessionInfoDTO>>().toEqualTypeOf<
      Normalize<Schemas["SessionInfoDTO"]>
    >();
    expectTypeOf<Normalize<RealityKeypairDTO>>().toEqualTypeOf<
      Normalize<Schemas["RealityKeypairDTO"]>
    >();
    expectTypeOf<Normalize<AlertRuleDTO>>().toEqualTypeOf<
      Normalize<Schemas["AlertRuleDTO"]>
    >();
    expectTypeOf<Normalize<AlertEventDTO>>().toEqualTypeOf<
      Normalize<Schemas["AlertEventDTO"]>
    >();
    expectTypeOf<Normalize<AlertMuteDTO>>().toEqualTypeOf<
      Normalize<Schemas["AlertMuteDTO"]>
    >();
    expectTypeOf<Normalize<SecurityWebhookStatusDTO>>().toEqualTypeOf<
      Normalize<Schemas["SecurityWebhookStatusDTO"]>
    >();
    expectTypeOf<Normalize<IPCheckDTO>>().toEqualTypeOf<Normalize<Schemas["IPCheckDTO"]>>();
    expectTypeOf<Normalize<ProviderDTO>>().toEqualTypeOf<Normalize<Schemas["ProviderDTO"]>>();
    expectTypeOf<Normalize<ProviderDescriptorDTO>>().toEqualTypeOf<
      Normalize<Schemas["ProviderDescriptorDTO"]>
    >();
    expectTypeOf<Normalize<IPRotationDTO>>().toEqualTypeOf<
      Normalize<Schemas["IPRotationDTO"]>
    >();
    expectTypeOf<Normalize<AuditLogDTO>>().toEqualTypeOf<Normalize<Schemas["AuditDTO"]>>();
    expectTypeOf<Normalize<MetricsSummaryDTO>>().toEqualTypeOf<
      Normalize<Schemas["MetricsSummaryResponse"]>
    >();
    expectTypeOf<Normalize<SSEMetricTickEvent>>().toEqualTypeOf<
      Normalize<Schemas["SSEMetricTickEvent"]>
    >();
    expectTypeOf<Normalize<SSENodeStatusEvent>>().toEqualTypeOf<
      Normalize<Schemas["SSENodeStatusEvent"]>
    >();
    expectTypeOf<Normalize<SSEAlertTransitionEvent>>().toEqualTypeOf<
      Normalize<Schemas["SSEAlertTransitionEvent"]>
    >();
  });
});
