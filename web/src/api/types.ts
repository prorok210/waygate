import type { components } from './schema.generated';

export type Schemas = components['schemas'];

// Derived field types not exposed as standalone OpenAPI schemas
export type CoreInstallState = Schemas['CoreInstallStatusDTO']['state'];
export type CoreInstallDelivery = Schemas['InstallNodeCoreRequest']['delivery'];

// UI helper types
export type SSEEventType =
  | 'metric_tick'
  | 'node_status'
  | 'alert_transition'
  | 'mirrors.updated'
  | 'node_tls_certs.updated'
  | 'cluster_pending'
  | 'session_expired';

export type SSEEventMap = {
  metric_tick: Schemas['SSEMetricTickEvent'];
  node_status: Schemas['SSENodeStatusEvent'];
  alert_transition: Schemas['SSEAlertTransitionEvent'];
  'mirrors.updated': Schemas['SSEMirrorsUpdatedEvent'];
  'node_tls_certs.updated': Schemas['SSENodeTLSCertsUpdatedEvent'];
  cluster_pending: Schemas['SSEClusterPendingEvent'];
  session_expired: Schemas['SSESessionExpiredEvent'];
};

export type TriState<T> = T | null | undefined;
export type TriStatePatch<T extends Record<string, unknown>> = {
  [K in keyof T]?: T[K];
};
