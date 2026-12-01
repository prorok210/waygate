import type { ComponentType } from 'react';
import type { IconProps } from '../icons';
import {
  NavAccount,
  NavAdmins,
  NavAlerts,
  NavAudit,
  NavChains,
  NavGateways,
  NavIPLifecycle,
  NavNodes,
  NavOverview,
  NavProviders,
  NavSettings,
  NavUsers,
} from '../icons';

export type NavGroupId = 'overview' | 'infrastructure' | 'chains' | 'users' | 'operations' | 'system';

export interface NavItemDef {
  id: string;
  label: string;
  shortLabel?: string;
  sectionLabel: string;
  to: string;
  group: NavGroupId;
  icon: ComponentType<IconProps>;
  matchPrefixes?: string[];
  exact?: boolean;
}

export const NAV_ITEMS: NavItemDef[] = [
  {
    id: 'overview',
    label: 'Overview',
    sectionLabel: 'Overview · Cluster Overview',
    to: '/',
    group: 'overview',
    icon: NavOverview,
    exact: true,
  },
  {
    id: 'nodes',
    label: 'Nodes',
    sectionLabel: 'Infrastructure · Nodes',
    to: '/nodes',
    group: 'infrastructure',
    icon: NavNodes,
    matchPrefixes: ['/nodes'],
  },
  {
    id: 'gateways',
    label: 'Gateways',
    sectionLabel: 'Infrastructure · Gateways',
    to: '/gateways',
    group: 'infrastructure',
    icon: NavGateways,
    matchPrefixes: ['/gateways'],
  },
  {
    id: 'providers',
    label: 'Providers',
    sectionLabel: 'Infrastructure · Providers',
    to: '/providers',
    group: 'infrastructure',
    icon: NavProviders,
    matchPrefixes: ['/providers'],
  },
  {
    id: 'chains',
    label: 'Chains',
    sectionLabel: 'Chains · Transit Topology',
    to: '/chains',
    group: 'chains',
    icon: NavChains,
    matchPrefixes: ['/chains'],
  },
  {
    id: 'users',
    label: 'Users & Subscriptions',
    shortLabel: 'Users',
    sectionLabel: 'Users · Users & Subscriptions',
    to: '/users',
    group: 'users',
    icon: NavUsers,
    matchPrefixes: ['/users', '/subscriptions'],
  },
  {
    id: 'alerts',
    label: 'Alerts',
    sectionLabel: 'Operations · Alerts & Triage',
    to: '/alerts',
    group: 'operations',
    icon: NavAlerts,
    matchPrefixes: ['/alerts'],
  },
  {
    id: 'ip-lifecycle',
    label: 'IP Lifecycle',
    sectionLabel: 'Operations · IP Lifecycle',
    to: '/ip-lifecycle',
    group: 'operations',
    icon: NavIPLifecycle,
    matchPrefixes: ['/ip-lifecycle'],
  },
  {
    id: 'audit',
    label: 'Audit Log',
    sectionLabel: 'Operations · Audit Log',
    to: '/audit',
    group: 'operations',
    icon: NavAudit,
    matchPrefixes: ['/audit'],
  },
  {
    id: 'settings',
    label: 'System Settings',
    sectionLabel: 'System · Settings',
    to: '/settings',
    group: 'system',
    icon: NavSettings,
    exact: true,
  },
  {
    id: 'admins',
    label: 'Admin Accounts',
    sectionLabel: 'System · Admin Accounts',
    to: '/settings/admins',
    group: 'system',
    icon: NavAdmins,
    matchPrefixes: ['/settings/admins'],
  },
  {
    id: 'account',
    label: 'Account Security',
    sectionLabel: 'System · Account Security',
    to: '/account',
    group: 'system',
    icon: NavAccount,
    matchPrefixes: ['/account'],
  },
];

export const MAIN_NAV_GROUPS: Array<{ id: Exclude<NavGroupId, 'system'>; label: string }> = [
  { id: 'overview', label: 'Overview' },
  { id: 'infrastructure', label: 'Infrastructure' },
  { id: 'chains', label: 'Chains' },
  { id: 'users', label: 'Users' },
  { id: 'operations', label: 'Operations' },
];

export const MOBILE_QUICK_IDS = new Set(['overview', 'nodes', 'users', 'alerts']);

export function normalizePath(pathname: string): string {
  if (!pathname) return '/';
  const trimmed = pathname.replace(/\/+$/, '');
  return trimmed === '' ? '/' : trimmed;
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

  // Check exact/specific routes first (e.g. /settings/admins before /settings)
  const adminsItem = NAV_ITEMS.find((i) => i.id === 'admins');
  if (adminsItem && isNavItemActive(adminsItem, norm)) {
    return adminsItem.sectionLabel;
  }

  for (const item of NAV_ITEMS) {
    if (isNavItemActive(item, norm)) {
      return item.sectionLabel;
    }
  }
  return 'Waygate · Page Not Found';
}
