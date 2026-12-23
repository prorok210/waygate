import type { I18nMessages } from '../en';
import { accountRu } from './account';
import { adminsRu } from './admins';
import { alertsRu } from './alerts';
import { apiTokensRu } from './apiTokens';
import { auditRu } from './audit';
import { authRu } from './auth';
import { chainsRu } from './chains';
import { clusterRu } from './cluster';
import { commonRu } from './common';
import { coresRu } from './cores';
import { gatewaysRu } from './gateways';
import { ipRu } from './ip';
import { liveRu } from './live';
import { mirrorsRu } from './mirrors';
import { navRu } from './nav';
import { nodesRu } from './nodes';
import { overviewRu } from './overview';
import { providersRu } from './providers';
import { routingProfilesRu } from './routingProfiles';
import { settingsRu } from './settings';
import { subscriptionsRu } from './subscriptions';
import { transitInboundsRu } from './transitInbounds';
import { usersRu } from './users';
import { webhooksRu } from './webhooks';

export const ru = {
  common: commonRu,
  cluster: clusterRu,
  nav: navRu,
  live: liveRu,
  auth: authRu,
  overview: overviewRu,
  nodes: nodesRu,
  cores: coresRu,
  gateways: gatewaysRu,
  providers: providersRu,
  routingProfiles: routingProfilesRu,
  chains: chainsRu,
  users: usersRu,
  subscriptions: subscriptionsRu,
  transitInbounds: transitInboundsRu,
  alerts: alertsRu,
  ip: ipRu,
  audit: auditRu,
  settings: settingsRu,
  mirrors: mirrorsRu,
  admins: adminsRu,
  apiTokens: apiTokensRu,
  webhooks: webhooksRu,
  account: accountRu,
} as const satisfies I18nMessages;
