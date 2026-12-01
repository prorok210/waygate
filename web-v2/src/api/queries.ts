// Frozen WP1 compatibility shim — delegates to domain query factories under src/modules/*/api/.
// Deleted in WP6 once all legacy src/features/ callers migrate to module barrels.
import { adminsApi, adminsKeys } from '@/modules/admins';
import { alertsApi, alertsKeys } from '@/modules/alerts';
import { auditApi, auditKeys } from '@/modules/audit';
import { authApi, authKeys } from '@/modules/auth';
import { chainsApi, chainsKeys } from '@/modules/chains';
import { coresKeys } from '@/modules/cores';
import { gatewaysApi, gatewaysKeys } from '@/modules/gateways';
import { ipApi, ipKeys } from '@/modules/ip';
import { nodesApi, nodesKeys } from '@/modules/nodes';
import { metricsApi, metricsKeys } from '@/modules/overview';
import { providersApi, providersKeys } from '@/modules/providers';
import { settingsApi, settingsKeys, systemApi } from '@/modules/settings';
import { subscriptionsApi, subscriptionsKeys } from '@/modules/subscriptions';
import { usersApi, usersKeys } from '@/modules/users';

export const queryKeys = {
  health: authKeys.health,
  auth: {
    me: authKeys.me,
    sessions: authKeys.sessions,
  },
  cores: coresKeys.all,
  nodes: nodesKeys,
  gateways: gatewaysKeys,
  chains: chainsKeys,
  users: usersKeys,
  subscriptions: {
    list: subscriptionsKeys.list,
    detail: subscriptionsKeys.detail,
    links: subscriptionsKeys.links,
  },
  metrics: {
    summary: metricsKeys.summary,
    timeseries: metricsKeys.timeseries,
  },
  alerts: {
    rules: alertsKeys.rules,
    events: alertsKeys.events,
    mutes: alertsKeys.mutes,
    webhookStatus: alertsKeys.webhookStatus,
  },
  providers: {
    catalog: providersKeys.catalog,
    list: providersKeys.list,
  },
  ip: {
    checks: ipKeys.checks,
    rotations: ipKeys.rotations,
  },
  audit: auditKeys.list,
  admins: adminsKeys.all,
  settings: {
    core: settingsKeys.core,
    general: settingsKeys.general,
    telegram: settingsKeys.telegram,
    subscriptionPage: settingsKeys.subscriptionPage,
  },
};

export {
  adminsApi,
  alertsApi,
  auditApi,
  authApi,
  chainsApi,
  gatewaysApi,
  ipApi,
  metricsApi,
  nodesApi,
  providersApi,
  settingsApi,
  subscriptionsApi,
  systemApi,
  usersApi,
};
