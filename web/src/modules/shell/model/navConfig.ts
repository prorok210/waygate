import type { Schemas } from '@/api/types';
import { normalizePath } from '@/common/router';
import type { I18nKey } from '@/i18n';

export { normalizePath };

export type NavGroupId = 'overview' | 'infrastructure' | 'chains' | 'users' | 'operations' | 'system';

export type NavIconId =
  | 'overview'
  | 'nodes'
  | 'gateways'
  | 'chains'
  | 'users'
  | 'subscriptions'
  | 'alerts'
  | 'audit'
  | 'settings'
  | 'admins'
  | 'account';

export interface NavItemDef {
  id: string;
  label: string;
  labelKey: I18nKey;
  shortLabel?: string;
  shortLabelKey?: I18nKey;
  sectionLabel: string;
  sectionLabelKey: I18nKey;
  to: string;
  group: NavGroupId;
  iconId: NavIconId;
  requiredRole?: Schemas['AdminRole'];
  matchPrefixes?: string[];
  exact?: boolean;
}

export const NAV_ITEMS: NavItemDef[] = [
  {
    id: 'overview',
    label: 'Overview',
    labelKey: 'nav.overview',
    sectionLabel: 'Overview · Cluster Overview',
    sectionLabelKey: 'nav.sectionOverview',
    to: '/',
    group: 'overview',
    iconId: 'overview',
    exact: true,
  },
  {
    id: 'nodes',
    label: 'Nodes',
    labelKey: 'nav.nodes',
    sectionLabel: 'Infrastructure · Nodes',
    sectionLabelKey: 'nav.sectionNodes',
    to: '/nodes',
    group: 'infrastructure',
    iconId: 'nodes',
    matchPrefixes: ['/nodes'],
  },
  {
    id: 'gateways',
    label: 'Gateways',
    labelKey: 'nav.gateways',
    sectionLabel: 'Infrastructure · Gateways',
    sectionLabelKey: 'nav.sectionGateways',
    to: '/gateways',
    group: 'infrastructure',
    iconId: 'gateways',
    matchPrefixes: ['/gateways'],
  },
  {
    id: 'chains',
    label: 'Chains',
    labelKey: 'nav.chains',
    sectionLabel: 'Chains · Transit Topology',
    sectionLabelKey: 'nav.sectionChains',
    to: '/chains',
    group: 'chains',
    iconId: 'chains',
    matchPrefixes: ['/chains'],
  },
  {
    id: 'users',
    label: 'Users',
    labelKey: 'nav.usersShort',
    shortLabel: 'Users',
    shortLabelKey: 'nav.usersMobileShort',
    sectionLabel: 'Users · Users & Subscriptions',
    sectionLabelKey: 'nav.sectionUsers',
    to: '/users',
    group: 'users',
    iconId: 'users',
    matchPrefixes: ['/users'],
  },
  {
    id: 'subscriptions',
    label: 'Subscriptions',
    labelKey: 'nav.subscriptions',
    sectionLabel: 'Users · Subscriptions',
    sectionLabelKey: 'nav.sectionSubscriptions',
    to: '/subscriptions',
    group: 'users',
    iconId: 'subscriptions',
    matchPrefixes: ['/subscriptions'],
  },
  {
    id: 'alerts',
    label: 'Alerts',
    labelKey: 'nav.alerts',
    sectionLabel: 'Operations · Alerts & Triage',
    sectionLabelKey: 'nav.sectionAlerts',
    to: '/alerts',
    group: 'operations',
    iconId: 'alerts',
    matchPrefixes: ['/alerts'],
  },
  {
    id: 'audit',
    label: 'Audit Log',
    labelKey: 'nav.audit',
    sectionLabel: 'Operations · Audit Log',
    sectionLabelKey: 'nav.sectionAudit',
    to: '/audit',
    group: 'operations',
    iconId: 'audit',
    matchPrefixes: ['/audit'],
  },
  {
    id: 'settings',
    label: 'System Settings',
    labelKey: 'nav.settings',
    sectionLabel: 'System · Settings',
    sectionLabelKey: 'nav.sectionSettings',
    to: '/settings',
    group: 'system',
    iconId: 'settings',
    exact: true,
  },
];

export const MAIN_NAV_GROUPS: Array<{
  id: Exclude<NavGroupId, 'system'>;
  label: string;
  labelKey: I18nKey;
}> = [
  { id: 'overview', label: 'Overview', labelKey: 'nav.overview' },
  { id: 'infrastructure', label: 'Infrastructure', labelKey: 'nav.infrastructure' },
  { id: 'chains', label: 'Chains', labelKey: 'nav.chains' },
  { id: 'users', label: 'Users', labelKey: 'nav.usersShort' },
  { id: 'operations', label: 'Operations', labelKey: 'nav.operations' },
];

// 4 direct route slots + 5th "More" drawer trigger in FloatingIconRail
export const MOBILE_QUICK_IDS = new Set(['overview', 'nodes', 'chains', 'users']);

const NAV_ROLE_RANK: Record<Schemas['AdminRole'], number> = {
  viewer: 1,
  operator: 2,
  owner: 3,
};

export function shouldShowNavGroupHeader(
  group: { labelKey: I18nKey },
  items: readonly NavItemDef[],
): boolean {
  if (items.length === 0) return false;
  if (items.length === 1 && items[0]?.labelKey === group.labelKey) {
    return false;
  }
  return true;
}

export function isNavItemVisible(item: NavItemDef, role?: Schemas['AdminRole'] | null): boolean {
  if (!item.requiredRole) return true;
  if (!role) return false;
  return NAV_ROLE_RANK[role] >= NAV_ROLE_RANK[item.requiredRole];
}

export function isNavItemActive(item: NavItemDef, pathname: string): boolean {
  const norm = normalizePath(pathname);
  if (item.exact) {
    return norm === item.to;
  }
  if (item.id === 'settings') {
    return norm === '/settings';
  }
  if (item.matchPrefixes) {
    return item.matchPrefixes.some((prefix) => norm === prefix || norm.startsWith(`${prefix}/`));
  }
  return norm === item.to;
}

export function resolveActiveSectionKey(pathname: string): I18nKey {
  const norm = normalizePath(pathname);

  if (norm.startsWith('/nodes/')) {
    return 'nav.sectionNodeDetail';
  }
  if (norm.startsWith('/users/')) {
    return 'nav.sectionUserDetail';
  }
  if (norm === '/subscriptions' || norm.startsWith('/subscriptions/')) {
    return 'nav.sectionSubscriptions';
  }
  if (norm === '/chains/new') {
    return 'nav.sectionCreateChain';
  }

  if (norm === '/settings/admins' || norm === '/admins') {
    return 'nav.sectionAdmins';
  }
  if (norm === '/account' || norm.startsWith('/account/')) {
    return 'nav.sectionAccount';
  }

  for (const item of NAV_ITEMS) {
    if (isNavItemActive(item, norm)) {
      return item.sectionLabelKey;
    }
  }
  return 'nav.sectionNotFound';
}

export function resolveActiveSectionLabel(pathname: string): string {
  const norm = normalizePath(pathname);

  if (norm.startsWith('/nodes/')) {
    return 'Infrastructure · Node Detail';
  }
  if (norm.startsWith('/users/')) {
    return 'Users · User Detail';
  }
  if (norm === '/subscriptions' || norm.startsWith('/subscriptions/')) {
    return 'Users · Subscriptions';
  }
  if (norm === '/chains/new') {
    return 'Chains · Create Chain';
  }

  if (norm === '/settings/admins' || norm === '/admins') {
    return 'System · Admin Accounts';
  }
  if (norm === '/account' || norm.startsWith('/account/')) {
    return 'System · Account Security';
  }

  for (const item of NAV_ITEMS) {
    if (isNavItemActive(item, norm)) {
      return item.sectionLabel;
    }
  }
  return 'Waygate · Page Not Found';
}
