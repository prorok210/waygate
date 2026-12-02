import type { ComponentType } from 'react';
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
  NavSubs,
  NavUsers,
} from '@/common/ui';
import type { IconProps } from '@/common/ui';
import type { NavIconId } from '../model/navConfig';

const NAV_ICON_MAP: Record<NavIconId, ComponentType<IconProps>> = {
  overview: NavOverview,
  nodes: NavNodes,
  gateways: NavGateways,
  providers: NavProviders,
  chains: NavChains,
  users: NavUsers,
  subscriptions: NavSubs,
  alerts: NavAlerts,
  'ip-lifecycle': NavIPLifecycle,
  audit: NavAudit,
  settings: NavSettings,
  admins: NavAdmins,
  account: NavAccount,
};

export interface NavIconProps extends IconProps {
  id: NavIconId;
}

export function NavIcon({ id, ...props }: NavIconProps) {
  const Component = NAV_ICON_MAP[id];
  return <Component {...props} />;
}
