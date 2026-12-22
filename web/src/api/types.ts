import type { components } from './schema.generated';

type Schemas = components['schemas'];

// Shared Enumerations (26)
export type TimeseriesRange = Schemas['TimeseriesRange'];
export type TransitFamily = Schemas['TransitFamily'];
export type ChainHopKind = Schemas['ChainHopKind'];
export type ChainHopTransitFamily = Schemas['ChainHopTransitFamily'];
export type ChainEgressMode = Schemas['ChainEgressMode'];
export type RealityMode = Schemas['RealityMode'];
export type ClientTransport = Schemas['ClientTransport'];
export type NodeConfigMode = Schemas['NodeConfigMode'];
export type NodeConnectionMode = Schemas['NodeConnectionMode'];
export type TransitTransport = Schemas['TransitTransport'];
export type UserStatus = Schemas['UserStatus'];
export type SubscriptionStatus = Schemas['SubscriptionStatus'];
export type TrafficResetStrategy = Schemas['TrafficResetStrategy'];
export type UpstreamProtocol = Schemas['UpstreamProtocol'];
export type AlertMetric = Schemas['AlertMetric'];
export type AlertOperator = Schemas['AlertOperator'];
export type AlertSeverity = Schemas['AlertSeverity'];
export type AlertEventState = Schemas['AlertEventState'];
export type AlertEventSource = Schemas['AlertEventSource'];
export type AlertMuteMode = Schemas['AlertMuteMode'];
export type AlertMutePreset = Schemas['AlertMutePreset'];
export type ProviderKind = Schemas['ProviderKind'];
export type ProviderCategory = Schemas['ProviderCategory'];
export type ProviderSource = Schemas['ProviderSource'];
export type ProviderFieldType = Schemas['ProviderFieldType'];
export type IPFamily = Schemas['IPFamily'];
export type IPRotationState = Schemas['IPRotationState'];
export type ReconcileStage = Schemas['ReconcileStage'];

// Common Envelopes (3)
export type ErrorEnvelope = Schemas['ErrorEnvelope'];
export type OKResponse = Schemas['OKResponse'];
export type EmptyObject = Schemas['EmptyObject'];

// Health & Auth (17)
export type HealthResponse = Schemas['HealthResponse'];
export type ReadyResponse = Schemas['ReadyResponse'];
export type AdminIdentity = Schemas['AdminIdentity'];
export type LoginRequest = Schemas['LoginRequest'];
export type LoginResponse = Schemas['LoginResponse'];
export type TOTPVerifyRequest = Schemas['TOTPVerifyRequest'];
export type MeResponse = Schemas['MeResponse'];
export type StepUpRequest = Schemas['StepUpRequest'];
export type StepUpResponse = Schemas['StepUpResponse'];
export type TOTPSetupResponse = Schemas['TOTPSetupResponse'];
export type TOTPEnableRequest = Schemas['TOTPEnableRequest'];
export type TOTPEnableResponse = Schemas['TOTPEnableResponse'];
export type TOTPDisableRequest = Schemas['TOTPDisableRequest'];
export type TOTPDisableResponse = Schemas['TOTPDisableResponse'];
export type SessionInfoDTO = Schemas['SessionInfoDTO'];
export type SessionListResponse = Schemas['SessionListResponse'];
export type RevokeOtherSessionsResponse = Schemas['RevokeOtherSessionsResponse'];
export type ChangePasswordRequest = Schemas['ChangePasswordRequest'];
export type ChangePasswordResponse = Schemas['ChangePasswordResponse'];

// Nodes & Cores (41)
export type AgentCapabilitiesDTO = Schemas['AgentCapabilitiesDTO'];
export type InstalledCoreInfoDTO = Schemas['InstalledCoreInfoDTO'];
export type InstalledCoreDTO = Schemas['InstalledCoreInfoDTO'];
export type ProbeAgentRequest = Schemas['ProbeAgentRequest'];
export type AgentProbeResponse = Schemas['AgentProbeResponse'];
export type ProbeAgentResponse = Schemas['AgentProbeResponse'];
export type SwitchNodeCoreRequest = Schemas['SwitchNodeCoreRequest'];
export type NodeCoreSwitchResponse = Schemas['NodeCoreSwitchResponse'];
export type SwitchNodeCoreResponse = Schemas['NodeCoreSwitchResponse'];
export type InstallNodeCoreRequest = Schemas['InstallNodeCoreRequest'];
export type InstallNodeCoreResponseDTO = Schemas['InstallNodeCoreResponseDTO'];
export type InstallNodeCoreResponse = Schemas['InstallNodeCoreResponseDTO'];
export type CoreInstallStatusDTO = Schemas['CoreInstallStatusDTO'];
export type CoreInstallState = CoreInstallStatusDTO['state'];
export type CoreInstallDelivery = InstallNodeCoreRequest['delivery'];
export type CoreReleaseItemDTO = Schemas['CoreReleaseItemDTO'];
export type CoreReleaseCatalogDTO = Schemas['CoreReleaseCatalogDTO'];
export type CoreCapabilities = Schemas['CoreCapabilities'];
export type CoreFieldOptionDTO = Schemas['CoreFieldOptionDTO'];
export type CoreFieldMetadataDTO = Schemas['CoreFieldMetadataDTO'];
export type CoreSpecDTO = Schemas['CoreSpecDTO'];
export type CoreSpecListResponse = Schemas['CoreSpecListResponse'];
export type RealityKeypairDTO = Schemas['RealityKeypairDTO'];
export type NodeTunnelStatusDTO = Schemas['NodeTunnelStatusDTO'];
export type NodeJoinTokenDTO = Schemas['NodeJoinTokenDTO'];
export type CreateNodeJoinTokenRequest = Schemas['CreateNodeJoinTokenRequest'];
export type CreateNodeJoinTokenResponse = Schemas['CreateNodeJoinTokenResponse'];
export type ListNodeJoinTokensResponse = Schemas['ListNodeJoinTokensResponse'];
export type NodeDTO = Schemas['NodeDTO'];
export type NodeListResponse = Schemas['NodeListResponse'];
export type CreateNodeRequest = Schemas['CreateNodeRequest'];
export type PatchNodeRequest = Schemas['PatchNodeRequest'];
export type NodeSyncResponse = Schemas['NodeSyncResponse'];
export type NodeRestartResponse = Schemas['NodeRestartResponse'];
export type NodeRotateIPRequest = Schemas['NodeRotateIPRequest'];
export type NodeRotateIPResponse = Schemas['NodeRotateIPResponse'];
export type NodeRebootResponse = Schemas['NodeRebootResponse'];
export type NodeDNSRecordChangeAction = Schemas['NodeDNSRecordChangeAction'];
export type NodeDNSRecordChangeDTO = Schemas['NodeDNSRecordChangeDTO'];
export type NodeDNSSyncResponse = Schemas['NodeDNSSyncResponse'];
export type HostCPUInfoDTO = Schemas['HostCPUInfoDTO'];
export type HostMemoryInfoDTO = Schemas['HostMemoryInfoDTO'];
export type HostDiskInfoDTO = Schemas['HostDiskInfoDTO'];
export type HostInterfaceInfoDTO = Schemas['HostInterfaceInfoDTO'];
export type HostConnectionsInfoDTO = Schemas['HostConnectionsInfoDTO'];
export type NodeHostInfoDTO = Schemas['NodeHostInfoDTO'];
export type NodeBoundProviderDTO = Schemas['NodeBoundProviderDTO'];
export type NodeProviderInfoDTO = Schemas['NodeProviderInfoDTO'];
export type NodeXrayStatusDTO = Schemas['NodeXrayStatusDTO'];
export type NodeMTLSCertStatus = Schemas['NodeMTLSCertStatus'];
export type NodeMTLSCertDTO = Schemas['NodeMTLSCertDTO'];
export type NodeTLSCertStatus = Schemas['NodeTLSCertStatus'];
export type NodeTLSChallengeType = Schemas['NodeTLSChallengeType'];
export type NodeTLSCertDTO = Schemas['NodeTLSCertDTO'];
export type ListNodeTLSCertsResponse = Schemas['ListNodeTLSCertsResponse'];
export type NodeLatestMetricsDTO = Schemas['NodeLatestMetricsDTO'];
export type NodeDetailDTO = Schemas['NodeDetailDTO'];
export type NodeConfigSnapshotDTO = Schemas['NodeConfigSnapshotDTO'];
export type NodeConfigPreviewRequest = Schemas['NodeConfigPreviewRequest'];
export type NodeConfigPreviewDTO = Schemas['NodeConfigPreviewDTO'];
export type NodeSubscriptionPreviewsDTO = Schemas['NodeSubscriptionPreviewsDTO'];
export type XraySecurityMode = Schemas['XraySecurityMode'];
export type XrayTLSCertSource = Schemas['XrayTLSCertSource'];
export type XrayTLSACMEChallenge = Schemas['XrayTLSACMEChallenge'];
export type XrayXHTTPDownloadTargetMode = Schemas['XrayXHTTPDownloadTargetMode'];
export type XrayXHTTPDownloadConfig = Schemas['XrayXHTTPDownloadConfig'];
export type ClientInboundDescriptor = Schemas['ClientInboundDescriptor'];
export type XrayClientInboundConfig = Schemas['XrayClientInboundConfig'];
export type TransitInboundDescriptor = Schemas['TransitInboundDescriptor'];
export type XrayTransitInboundConfig = Schemas['XrayTransitInboundConfig'];
export type SingboxCoreConfig = Schemas['SingboxCoreConfig'];
export type SingboxInboundConfig = Schemas['SingboxInboundConfig'];
export type SingboxMasquerade = Schemas['SingboxMasquerade'];
export type SingboxMasqueradeFile = Schemas['SingboxMasqueradeFile'];
export type SingboxMasqueradeProxy = Schemas['SingboxMasqueradeProxy'];
export type SingboxMasqueradeString = Schemas['SingboxMasqueradeString'];
export type SingboxTransitInboundConfig = Schemas['SingboxTransitInboundConfig'];
export type NodeConfigValidateRequest = Schemas['NodeConfigValidateRequest'];
export type NodeConfigValidationDTO = Schemas['NodeConfigValidationDTO'];
export type NodeConfigUpdateRequest = Schemas['NodeConfigUpdateRequest'];
export type NodeConfigResetRequest = Schemas['NodeConfigResetRequest'];
export type NodeConfigUpdateResponse = Schemas['NodeConfigUpdateResponse'];

// Users & Subscriptions (13)
export type UserDTO = Schemas['UserDTO'];
export type UserDetailDTO = Schemas['UserDetailDTO'];
export type UserListResponse = Schemas['UserListResponse'];
export type InitialSubscriptionRequest = Schemas['InitialSubscriptionRequest'];
export type CreateUserRequest = Schemas['CreateUserRequest'];
export type PatchUserRequest = Schemas['PatchUserRequest'];
export type SubscriptionChainDTO = Schemas['SubscriptionChainDTO'];
export type SubscriptionDTO = Schemas['SubscriptionDTO'];
export type SubscriptionListResponse = Schemas['SubscriptionListResponse'];
export type CreateSubscriptionRequest = Schemas['CreateSubscriptionRequest'];
export type PatchSubscriptionRequest = Schemas['PatchSubscriptionRequest'];
export type SubscriptionFormatsDTO = Schemas['SubscriptionFormatsDTO'];
export type SubscriptionMirrorPreviewDTO = Schemas['SubscriptionMirrorPreviewDTO'];
export type SubscriptionPreviewDTO = Schemas['SubscriptionPreviewDTO'];

// Metrics & SSE (7)
export type NodeMetricSummaryDTO = Schemas['NodeMetricSummaryDTO'];
export type MetricsSummaryResponse = Schemas['MetricsSummaryResponse'];
export type MetricPointDTO = Schemas['MetricPointDTO'];
export type MetricsTimeseriesResponse = Schemas['MetricsTimeseriesResponse'];
export type SSEMetricTickEvent = Schemas['SSEMetricTickEvent'];
export type SSENodeStatusEvent = Schemas['SSENodeStatusEvent'];
export type SSEAlertTransitionEvent = Schemas['SSEAlertTransitionEvent'];
export type SSEMirrorsUpdatedEvent = Schemas['SSEMirrorsUpdatedEvent'];

// Managed Subscription Mirrors (11)
export type MirrorListenMode = Schemas['MirrorListenMode'];
export type MirrorTLSMode = Schemas['MirrorTLSMode'];
export type MirrorACMEProvider = Schemas['MirrorACMEProvider'];
export type MirrorStatus = Schemas['MirrorStatus'];
export type MirrorDTO = Schemas['MirrorDTO'];
export type MirrorListResponse = Schemas['MirrorListResponse'];
export type MirrorPreflightRequest = Schemas['MirrorPreflightRequest'];
export type MirrorPreflightHint = Schemas['MirrorPreflightHint'];
export type MirrorPreflightResult = Schemas['MirrorPreflightResult'];
export type CreateMirrorRequest = Schemas['CreateMirrorRequest'];
export type UpdateMirrorRequest = Schemas['UpdateMirrorRequest'];

// Alerts, Mutes & Webhook (12)
export type AlertRuleDTO = Schemas['AlertRuleDTO'];
export type AlertRuleListResponse = Schemas['AlertRuleListResponse'];
export type CreateAlertRuleRequest = Schemas['CreateAlertRuleRequest'];
export type PatchAlertRuleRequest = Schemas['PatchAlertRuleRequest'];
export type AlertEventDTO = Schemas['AlertEventDTO'];
export type AlertEventListResponse = Schemas['AlertEventListResponse'];
export type AlertMuteDTO = Schemas['AlertMuteDTO'];
export type AlertMuteListResponse = Schemas['AlertMuteListResponse'];
export type CreateAlertMuteRequest = Schemas['CreateAlertMuteRequest'];
export type SecurityWebhookEventRequest = Schemas['SecurityWebhookEventRequest'];
export type SecurityWebhookEventResponse = Schemas['SecurityWebhookEventResponse'];
export type SecurityWebhookStatusDTO = Schemas['SecurityWebhookStatusDTO'];

// Gateways & Chains (17)
export type UpstreamSummaryDTO = Schemas['UpstreamSummaryDTO'];
export type ProbeResultDTO = Schemas['ProbeResultDTO'];
export type GatewayDTO = Schemas['GatewayDTO'];
export type GatewayListResponse = Schemas['GatewayListResponse'];
export type CreateGatewayRequest = Schemas['CreateGatewayRequest'];
export type PatchGatewayRequest = Schemas['PatchGatewayRequest'];
export type ProbeGatewayRequest = Schemas['ProbeGatewayRequest'];
export type ProbeRawGatewayRequest = Schemas['ProbeRawGatewayRequest'];
export type ChainHopDTO = Schemas['ChainHopDTO'];
export type ChainHopInput = Schemas['ChainHopInput'];
export type ChainDTO = Schemas['ChainDTO'];
export type ChainListResponse = Schemas['ChainListResponse'];
export type CreateChainRequest = Schemas['CreateChainRequest'];
export type PatchChainRequest = Schemas['PatchChainRequest'];
export type ProbeChainRequest = Schemas['ProbeChainRequest'];
export type ChainHopProbeResultDTO = Schemas['ChainHopProbeResultDTO'];
export type ChainProbeResultDTO = Schemas['ChainProbeResultDTO'];

// IP Checks, Providers & Rotations (16)
export type IPCheckDTO = Schemas['IPCheckDTO'];
export type IPCheckListResponse = Schemas['IPCheckListResponse'];
export type RunIPChecksRequest = Schemas['RunIPChecksRequest'];
export type ProviderDTO = Schemas['ProviderDTO'];
export type ProviderListResponse = Schemas['ProviderListResponse'];
export type ProviderFieldDTO = Schemas['ProviderFieldDTO'];
export type ProviderCapabilitiesDTO = Schemas['ProviderCapabilitiesDTO'];
export type ProviderDescriptorDTO = Schemas['ProviderDescriptorDTO'];
export type ProviderCatalogResponse = Schemas['ProviderCatalogResponse'];
export type CloudServerDTO = Schemas['CloudServerDTO'];
export type ProviderServersResponse = Schemas['ProviderServersResponse'];
export type CreateProviderRequest = Schemas['CreateProviderRequest'];
export type PatchProviderRequest = Schemas['PatchProviderRequest'];
export type TestProviderRequest = Schemas['TestProviderRequest'];
export type ProviderTestResponse = Schemas['ProviderTestResponse'];
export type ListProviderZonesRequest = Schemas['ListProviderZonesRequest'];
export type ProviderZoneDTO = Schemas['ProviderZoneDTO'];
export type ProviderZonesResponse = Schemas['ProviderZonesResponse'];
export type IPRotationDTO = Schemas['IPRotationDTO'];
export type IPRotationListResponse = Schemas['IPRotationListResponse'];
export type PlanRotationRequest = Schemas['PlanRotationRequest'];

// Audit, Notify, System & Admins (9)
export type AuditDTO = Schemas['AuditDTO'];
export type AuditListResponse = Schemas['AuditListResponse'];
export type NotifyTestResponse = Schemas['NotifyTestResponse'];
export type SystemDatabasePool = Schemas['SystemDatabasePool'];
export type SystemDatabaseResponse = Schemas['SystemDatabaseResponse'];
export type ClusterPendingNodeDTO = Schemas['ClusterPendingNodeDTO'];
export type ClusterPendingChangesResponse = Schemas['ClusterPendingChangesResponse'];
export type ClusterApplyResponse = Schemas['ClusterApplyResponse'];
export type SSEClusterPendingEvent = Schemas['SSEClusterPendingEvent'];
export type SSENodeTLSCertsUpdatedEvent = Schemas['SSENodeTLSCertsUpdatedEvent'];
export type AdminDTO = Schemas['AdminDTO'];
export type AdminListResponse = Schemas['AdminListResponse'];
export type CreateAdminRequest = Schemas['CreateAdminRequest'];
export type ResetAdminPasswordRequest = Schemas['ResetAdminPasswordRequest'];

// Settings (16)
export type CoreSettingsDTO = Schemas['CoreSettingsDTO'];
export type UpdateCoreSettingsRequest = Schemas['UpdateCoreSettingsRequest'];
export type GeneralSettingsDTO = Schemas['GeneralSettingsDTO'];
export type UpdateGeneralSettingsRequest = Schemas['UpdateGeneralSettingsRequest'];
export type MirrorSubdomainStrategy = Schemas['MirrorSubdomainStrategy'];
export type MirrorDefaultTLSMode = Schemas['MirrorDefaultTLSMode'];
export type BoundMirrorZoneInput = Schemas['BoundMirrorZoneInput'];
export type BoundMirrorZoneDTO = Schemas['BoundMirrorZoneDTO'];
export type MirrorSettingsDTO = Schemas['MirrorSettingsDTO'];
export type UpdateMirrorSettingsRequest = Schemas['UpdateMirrorSettingsRequest'];
export type TelegramSettingsDTO = Schemas['TelegramSettingsDTO'];
export type UpdateTelegramSettingsRequest = Schemas['UpdateTelegramSettingsRequest'];
export type SubPageAppId = Schemas['SubPageAppId'];
export type SubscriptionPageSettingsDTO = Schemas['SubscriptionPageSettingsDTO'];
export type UpdateSubscriptionPageSettingsRequest = Schemas['UpdateSubscriptionPageSettingsRequest'];
export type SubscriptionPagePreviewResponse = Schemas['SubscriptionPagePreviewResponse'];

// UI Helper Types
export type SSEEventType =
  | 'metric_tick'
  | 'node_status'
  | 'alert_transition'
  | 'mirrors.updated'
  | 'node_tls_certs.updated'
  | 'cluster_pending';

export type SSEEventMap = {
  metric_tick: SSEMetricTickEvent;
  node_status: SSENodeStatusEvent;
  alert_transition: SSEAlertTransitionEvent;
  'mirrors.updated': SSEMirrorsUpdatedEvent;
  'node_tls_certs.updated': SSENodeTLSCertsUpdatedEvent;
  cluster_pending: SSEClusterPendingEvent;
};

export type TriState<T> = T | null | undefined;
export type TriStatePatch<T extends Record<string, unknown>> = {
  [K in keyof T]?: T[K];
};
