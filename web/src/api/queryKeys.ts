import type { Schemas } from './types';

export function createQueryKeys<const Scope extends string>(scope: Scope) {
  return {
    all: [scope] as const,
    of: <const Parts extends readonly unknown[]>(...parts: Parts) => [scope, ...parts] as const,
  };
}

export interface AlertEventsListParams {
  state?: string;
  source?: string;
  limit?: number;
}

export interface AuditListParams {
  actor?: string;
  action?: string;
  target_kind?: string;
  target_id?: string;
  limit?: number;
  offset?: number;
}

export interface IPListParams {
  node_id?: number;
  limit?: number;
}

export interface IPHistoryListParams {
  limit?: number;
  offset?: number;
}

export interface SubscriptionsListParams {
  user_id?: number;
  status?: string;
  q?: string;
  limit?: number;
  offset?: number;
}

export interface UsersListParams {
  status?: string;
  q?: string;
  search?: string;
  limit?: number;
  offset?: number;
}

export type InstallableCoreKeyType = 'xray' | 'singbox';

const healthScope = createQueryKeys('health');
const authScope = createQueryKeys('auth');
const apiTokensScope = createQueryKeys('api-tokens');
const accessGroupsScope = createQueryKeys('accessGroups');
const adminsScope = createQueryKeys('admins');
const alertsScope = createQueryKeys('alerts');
const auditScope = createQueryKeys('audit');
const chainsScope = createQueryKeys('chains');
const clusterScope = createQueryKeys('cluster');
const coresScope = createQueryKeys('cores');
const gatewaysScope = createQueryKeys('gateways');
const ipScope = createQueryKeys('ip');
const metricsScope = createQueryKeys('metrics');
const mirrorsScope = createQueryKeys('mirrors');
const nodesScope = createQueryKeys('nodes');
const providersScope = createQueryKeys('providers');
const routingProfilesScope = createQueryKeys('routing-profiles');
const searchScope = createQueryKeys('search');
const settingsScope = createQueryKeys('settings');
const subscriptionsScope = createQueryKeys('subscriptions');
const usersScope = createQueryKeys('users');
const webhooksScope = createQueryKeys('webhooks');

export const authKeys = {
  health: () => healthScope.all,
  me: () => authScope.of('me'),
  sessions: () => authScope.of('sessions'),
  passkeys: () => authScope.of('passkeys'),
};

export const accountKeys = {
  sessions: () => authScope.of('sessions'),
  passkeys: () => authScope.of('passkeys'),
};

export const apiTokensKeys = {
  all: () => apiTokensScope.all,
};

export const accessGroupsKeys = {
  all: () => accessGroupsScope.all,
  detail: (id: number) => accessGroupsScope.of(id),
};

export const searchKeys = {
  all: () => searchScope.all,
  query: (q: string, limit: number) => searchScope.of({ q, limit }),
};

export const adminsKeys = {
  all: () => adminsScope.all,
};

export const alertsKeys = {
  all: () => alertsScope.all,
  rules: () => alertsScope.of('rules'),
  eventsAll: () => alertsScope.of('events'),
  events: (params?: AlertEventsListParams) => alertsScope.of('events', params ?? {}),
  mutes: () => alertsScope.of('mutes'),
  webhookStatus: () => alertsScope.of('webhook-status'),
};

export const auditKeys = {
  all: () => auditScope.all,
  list: (params?: AuditListParams) => auditScope.of(params ?? {}),
};

export const chainsKeys = {
  all: () => chainsScope.all,
  detail: (id: number) => chainsScope.of(id),
};

export const clusterKeys = {
  all: () => clusterScope.all,
  pending: () => [...clusterScope.all, 'pending'] as const,
};

export const coresKeys = {
  all: () => coresScope.all,
};

export const gatewaysKeys = {
  all: () => gatewaysScope.all,
  detail: (id: number) => gatewaysScope.of(id),
};

export const routingProfilesKeys = {
  all: () => routingProfilesScope.all,
  nodeBindings: (nodeId: number) => routingProfilesScope.of('node', nodeId),
};

export const ipKeys = {
  all: () => ipScope.all,
  checks: (params?: IPListParams) => ipScope.of('checks', params ?? {}),
};

export const metricsKeys = {
  all: metricsScope.all,
  summary: () => metricsScope.of('summary'),
  timeseries: (nodeId: number, range: Schemas['TimeseriesRange']) =>
    metricsScope.of('timeseries', nodeId, range),
};

export const mirrorsKeys = {
  all: () => mirrorsScope.all,
  list: (nodeId?: number) =>
    nodeId !== undefined ? ([...mirrorsScope.all, 'node', nodeId] as const) : mirrorsScope.all,
  detail: (id: number) => mirrorsScope.of(id),
  settings: () => [...mirrorsScope.all, 'settings'] as const,
};

export const nodesKeys = {
  all: () => nodesScope.all,
  lists: () => nodesScope.of('list'),
  list: (enabled?: boolean) => nodesScope.of('list', { enabled }),
  detail: (id: number) => nodesScope.of('detail', id),
  hostinfo: (id: number) => nodesScope.of('hostinfo', id),
  configAll: (id: number) => nodesScope.of('config', id),
  config: (id: number, revealSecrets: boolean) => nodesScope.of('config', id, { revealSecrets }),
  tlsCertsAll: () => nodesScope.of('tlsCerts'),
  tlsCerts: (id: number) => nodesScope.of('tlsCerts', id),
  coreInstallStatus: (id: number) => nodesScope.of('coreInstallStatus', id),
  coreReleases: (id: number, coreType: InstallableCoreKeyType, includePrerelease: boolean) =>
    nodesScope.of('coreReleases', id, coreType, { includePrerelease }),
  joinTokens: () => nodesScope.of('joinTokens'),
};

export const providersKeys = {
  all: () => providersScope.all,
  catalog: (category?: Schemas['ProviderCategory']) => providersScope.of('catalog', category ?? 'all'),
  lists: () => providersScope.of('list'),
  list: (category?: Schemas['ProviderCategory']) => providersScope.of('list', category ?? 'all'),
};

export const settingsKeys = {
  all: () => settingsScope.all,
  core: () => settingsScope.of('core'),
  general: () => settingsScope.of('general'),
  telegram: () => settingsScope.of('telegram'),
  subscriptionPage: () => settingsScope.of('subscription-page'),
  database: () => settingsScope.of('system-database'),
  proxyCheck: () => settingsScope.of('system-proxy-check'),
  encryptionHealth: () => settingsScope.of('system-encryption-health'),
};

export const subscriptionsKeys = {
  all: () => subscriptionsScope.all,
  list: (params?: SubscriptionsListParams) => subscriptionsScope.of(params ?? {}),
  detail: (id: number) => subscriptionsScope.of(id),
  links: (id: number) => subscriptionsScope.of(id, 'links'),
  devices: (id: number) => subscriptionsScope.of(id, 'devices'),
  ipHistory: (id: number, params?: IPHistoryListParams) =>
    subscriptionsScope.of(id, 'ip-history', params ?? {}),
};

export const usersKeys = {
  all: (params?: UsersListParams) => usersScope.of(params ?? {}),
  root: () => usersScope.all,
  detail: (id: number) => usersScope.of(id),
  ipHistory: (id: number, params?: IPHistoryListParams) => usersScope.of(id, 'ip-history', params ?? {}),
};

export interface WebhookDeliveriesListParams {
  status?: Schemas['EventWebhookDeliveryStatus'];
  limit?: number;
  offset?: number;
}

export const webhooksKeys = {
  all: () => webhooksScope.all,
  detail: (id: number) => webhooksScope.of('detail', id),
  deliveriesRoot: (id: number) => webhooksScope.of('deliveries', id),
  deliveries: (id: number, params?: WebhookDeliveriesListParams) =>
    webhooksScope.of('deliveries', id, params ?? {}),
};

export const queryKeys = {
  accessGroups: accessGroupsKeys,
  auth: authKeys,
  search: searchKeys,
  account: accountKeys,
  apiTokens: apiTokensKeys,
  admins: adminsKeys,
  alerts: alertsKeys,
  audit: auditKeys,
  chains: chainsKeys,
  cluster: clusterKeys,
  cores: coresKeys,
  gateways: gatewaysKeys,
  ip: ipKeys,
  metrics: metricsKeys,
  mirrors: mirrorsKeys,
  nodes: nodesKeys,
  providers: providersKeys,
  settings: settingsKeys,
  subscriptions: subscriptionsKeys,
  users: usersKeys,
  webhooks: webhooksKeys,
} as const;
