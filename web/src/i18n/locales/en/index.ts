import type { DeepStringify } from '../../types';
import { accountEn } from './account';
import { adminsEn } from './admins';
import { alertsEn } from './alerts';
import { apiTokensEn } from './apiTokens';
import { auditEn } from './audit';
import { authEn } from './auth';
import { chainsEn } from './chains';
import { clusterEn } from './cluster';
import { commonEn } from './common';
import { coresEn } from './cores';
import { gatewaysEn } from './gateways';
import { ipEn } from './ip';
import { liveEn } from './live';
import { mirrorsEn } from './mirrors';
import { navEn } from './nav';
import { nodesEn } from './nodes';
import { overviewEn } from './overview';
import { providersEn } from './providers';
import { routingProfilesEn } from './routingProfiles';
import { settingsEn } from './settings';
import { subscriptionsEn } from './subscriptions';
import { transitInboundsEn } from './transitInbounds';
import { usersEn } from './users';
import { webhooksEn } from './webhooks';

export const en = {
  common: commonEn,
  cluster: clusterEn,
  nav: navEn,
  live: liveEn,
  auth: authEn,
  overview: overviewEn,
  nodes: nodesEn,
  cores: coresEn,
  gateways: gatewaysEn,
  providers: providersEn,
  routingProfiles: routingProfilesEn,
  chains: chainsEn,
  users: usersEn,
  subscriptions: subscriptionsEn,
  transitInbounds: transitInboundsEn,
  alerts: alertsEn,
  ip: ipEn,
  audit: auditEn,
  settings: settingsEn,
  mirrors: mirrorsEn,
  admins: adminsEn,
  apiTokens: apiTokensEn,
  webhooks: webhooksEn,
  account: accountEn,
} as const;

export type I18nMessages = DeepStringify<typeof en>;
