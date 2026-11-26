import { describe, expect, expectTypeOf, it } from "vitest";
import type { components } from "./schema";
import type {
  AdminDTO,
  AlertEventDTO,
  AlertEventState,
  AlertMetric,
  AlertOperator,
  AlertRuleDTO,
  AlertRuleInput,
  AlertSeverity,
  AuditLogDTO,
  ChangePasswordInput,
  ChangePasswordResponse,
  ClientTransport,
  ErrorEnvelope,
  HealthResponse,
  IPCheckDTO,
  IPFamily,
  IPRotationDTO,
  IPRotationPlanInput,
  IPRotationState,
  ListEnvelope,
  LoginResponse,
  MeResponse,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeCreateInput,
  NodeDTO,
  NodePatchInput,
  NodeRestartResponse,
  NodeRole,
  NodeSummaryMetric,
  NodeSyncResponse,
  NotifyTestResponse,
  OkResponse,
  ProbeResultDTO,
  ProviderCreateInput,
  ProviderDTO,
  ProviderKind,
  RealityKeypairDTO,
  RealityMode,
  RevokeOtherSessionsResponse,
  SessionInfoDTO,
  SlotApplyInput,
  SlotDTO,
  SlotMode,
  TOTPDisableResponse,
  TOTPEnableResponse,
  TOTPSetupResponse,
  TimeseriesPointDTO,
  TimeseriesRange,
  TrafficResetStrategy,
  UpstreamCreateInput,
  UpstreamDTO,
  UpstreamHistoryDTO,
  UpstreamProtocol,
  UpstreamSummaryDTO,
  UserCreateInput,
  UserDTO,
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
  AssertParity<NodeRole, Schemas["NodeRole"], "NodeRole">,
  AssertParity<RealityMode, Schemas["RealityMode"], "RealityMode">,
  AssertParity<ClientTransport, Schemas["ClientTransport"], "ClientTransport">,
  AssertParity<UserStatus, Schemas["UserStatus"], "UserStatus">,
  AssertParity<TrafficResetStrategy, Schemas["TrafficResetStrategy"], "TrafficResetStrategy">,
  AssertParity<SlotMode, Schemas["SlotMode"], "SlotMode">,
  AssertParity<UpstreamProtocol, Schemas["UpstreamProtocol"], "UpstreamProtocol">,
  AssertParity<AlertMetric, Schemas["AlertMetric"], "AlertMetric">,
  AssertParity<AlertOperator, Schemas["AlertOperator"], "AlertOperator">,
  AssertParity<AlertSeverity, Schemas["AlertSeverity"], "AlertSeverity">,
  AssertParity<AlertEventState, Schemas["AlertEventState"], "AlertEventState">,
  AssertParity<ProviderKind, Schemas["ProviderKind"], "ProviderKind">,
  AssertParity<IPFamily, Schemas["IPFamily"], "IPFamily">,
  AssertParity<IPRotationState, Schemas["IPRotationState"], "IPRotationState">,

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

  // Users & Subscriptions DTOs
  AssertParity<UserDTO, Schemas["UserDTO"], "UserDTO">,
  AssertParity<ListEnvelope<UserDTO>, Schemas["UserListResponse"], "UserListResponse">,
  AssertParity<UserCreateInput, Schemas["CreateUserRequest"], "CreateUserRequest">,
  AssertParity<UserPatchInput, Schemas["PatchUserRequest"], "PatchUserRequest">,
  AssertParity<
    UserSubscriptionDTO,
    Schemas["SubscriptionPreviewDTO"],
    "SubscriptionPreviewDTO"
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

  // Slots & Upstreams DTOs
  AssertParity<UpstreamSummaryDTO | null, Schemas["UpstreamSummaryDTO"], "UpstreamSummaryDTO">,
  AssertParity<UpstreamDTO, Schemas["UpstreamDTO"], "UpstreamDTO">,
  AssertParity<UpstreamHistoryDTO, Schemas["UpstreamHistoryDTO"], "UpstreamHistoryDTO">,
  AssertParity<SlotDTO, Schemas["SlotDTO"], "SlotDTO">,
  AssertParity<ListEnvelope<SlotDTO>, Schemas["SlotListResponse"], "SlotListResponse">,
  AssertParity<UpstreamCreateInput, Schemas["CreateUpstreamRequest"], "CreateUpstreamRequest">,
  AssertParity<SlotApplyInput, Schemas["ApplySlotRequest"], "ApplySlotRequest">,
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
  AssertParity<IPRotationDTO, Schemas["IPRotationDTO"], "IPRotationDTO">,
  AssertParity<
    ListEnvelope<IPRotationDTO>,
    Schemas["IPRotationListResponse"],
    "IPRotationListResponse"
  >,
  AssertParity<IPRotationPlanInput, Schemas["PlanRotationRequest"], "PlanRotationRequest">,

  // Audit DTOs
  AssertParity<AuditLogDTO, Schemas["AuditDTO"], "AuditDTO">,
  AssertParity<ListEnvelope<AuditLogDTO>, Schemas["AuditListResponse"], "AuditListResponse">
];

const ALL_PARITY_CHECKS_VERIFIED: AssertAllTrue<ParityChecks> = true;

describe("OpenAPI TypeScript schema parity", () => {
  it("matches all frontend DTOs and request inputs against docs/openapi.yaml components.schemas", () => {
    expect(ALL_PARITY_CHECKS_VERIFIED).toBe(true);

    expectTypeOf<Normalize<NodeDTO>>().toEqualTypeOf<Normalize<Schemas["NodeDTO"]>>();
    expectTypeOf<Normalize<UserDTO>>().toEqualTypeOf<Normalize<Schemas["UserDTO"]>>();
    expectTypeOf<Normalize<SlotDTO>>().toEqualTypeOf<Normalize<Schemas["SlotDTO"]>>();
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
    expectTypeOf<Normalize<IPCheckDTO>>().toEqualTypeOf<Normalize<Schemas["IPCheckDTO"]>>();
    expectTypeOf<Normalize<ProviderDTO>>().toEqualTypeOf<Normalize<Schemas["ProviderDTO"]>>();
    expectTypeOf<Normalize<IPRotationDTO>>().toEqualTypeOf<
      Normalize<Schemas["IPRotationDTO"]>
    >();
    expectTypeOf<Normalize<AuditLogDTO>>().toEqualTypeOf<Normalize<Schemas["AuditDTO"]>>();
    expectTypeOf<Normalize<MetricsSummaryDTO>>().toEqualTypeOf<
      Normalize<Schemas["MetricsSummaryResponse"]>
    >();
  });
});
